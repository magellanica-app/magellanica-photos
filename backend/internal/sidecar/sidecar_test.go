package sidecar

import (
	"reflect"
	"strings"
	"testing"
	"time"
)

func document(attributes, elements string) string {
	return `<?xpacket begin="` + "\ufeff" + `" id="W5M0MpCehiHzreSzNTczkc9d"?>
<x:xmpmeta xmlns:x="adobe:ns:meta/">
 <rdf:RDF xmlns:rdf="http://www.w3.org/1999/02/22-rdf-syntax-ns#">
  <rdf:Description rdf:about=""
    xmlns:dc="http://purl.org/dc/elements/1.1/" xmlns:e="http://ns.adobe.com/exif/1.0/"
    xmlns:photoshop="http://ns.adobe.com/photoshop/1.0/" xmlns:lr="http://ns.adobe.com/lightroom/1.0/"
    xmlns:digiKam="http://www.digikam.org/ns/1.0/" xmlns:crs="http://ns.adobe.com/camera-raw-settings/1.0/"
    ` + attributes + `>` + elements + `</rdf:Description>
 </rdf:RDF>
</x:xmpmeta>
<?xpacket end="w"?>`
}

func list(name, kind string, items ...string) string {
	return "<" + name + "><rdf:" + kind + "><rdf:li>" + strings.Join(items, "</rdf:li><rdf:li>") + "</rdf:li></rdf:" + kind + "></" + name + ">"
}

func TestParse(t *testing.T) {
	number := func(f float64) *float64 { return &f }
	at := func(value string) *time.Time {
		parsed, err := time.Parse(time.RFC3339Nano, value)
		if err != nil {
			t.Fatal(err)
		}
		return &parsed
	}
	nested := `<crs:Look><rdf:Description crs:Name="Adobe Color"><dc:subject><rdf:Bag><rdf:li>not a keyword</rdf:li></rdf:Bag></dc:subject></rdf:Description></crs:Look>`
	for name, tt := range map[string]struct {
		text string
		want Data
	}{
		"as Lightroom writes it": {
			document(`e:DateTimeOriginal="2023-04-30T11:00:29.90" photoshop:SidecarForExtension="CR2"`,
				nested+list("dc:subject", "Bag", "print", " sea &amp; sun ", "Print", "")+list("lr:hierarchicalSubject", "Bag", "a|print")),
			Data{Tags: []string{"print", "sea & sun"}, TakenAt: at("2023-04-30T11:00:29.90Z"), Extension: "CR2"},
		},
		"as Immich writes it": {
			document("", `<dc:description><rdf:Alt><rdf:li xml:lang="ru">Море</rdf:li><rdf:li xml:lang="x-default">Sea</rdf:li></rdf:Alt></dc:description>`+
				`<e:DateTimeOriginal>2024-05-01T12:00:00+03:00</e:DateTimeOriginal><e:GPSLatitude>33,30.6S</e:GPSLatitude><e:GPSLongitude>151,15,36E</e:GPSLongitude>`+
				list("digiKam:TagsList", "Seq", "places/beach", "sea")),
			Data{Tags: []string{"beach", "sea"}, Description: "Sea", TakenAt: at("2024-05-01T09:00:00Z"), Latitude: number(-33.51), Longitude: number(151.26)},
		},
		"levels of Lightroom alone":    {document("", list("lr:hierarchicalSubject", "Bag", "places|beach")), Data{Tags: []string{"beach"}}},
		"a day":                        {document(`photoshop:DateCreated="2001-02-03"`, ""), Data{Tags: []string{}, TakenAt: at("2001-02-03T00:00:00Z")}},
		"a year, zeros and nonsense":   {document(`photoshop:DateCreated="2001" e:DateTimeOriginal="0000-00-00T00:00:00" e:GPSLatitude="0,0N" e:GPSLongitude="0,0E"`, ""), Data{Tags: []string{}}},
		"a place out of range":         {document(`e:GPSLatitude="91,0N" e:GPSLongitude="10,0E"`, ""), Data{Tags: []string{}}},
		"tags the application has not": {document("", list("dc:subject", "Bag", strings.Repeat("x", 101), "a\tb", "ok")), Data{Tags: []string{"ok"}}},
	} {
		got, err := Parse(strings.NewReader(tt.text))
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if got.Latitude != nil && tt.want.Latitude != nil && abs(*got.Latitude-*tt.want.Latitude) < 1e-9 && abs(*got.Longitude-*tt.want.Longitude) < 1e-9 {
			got.Latitude, got.Longitude = tt.want.Latitude, tt.want.Longitude
		}
		if !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s: %+v, want %+v", name, got, tt.want)
		}
	}

	whole := document("", list("dc:subject", "Bag", "a"))
	for name, text := range map[string]string{
		"cut short": whole[:len(whole)/2+200], "cut after the tags": whole[:strings.Index(whole, "</rdf:RDF>")],
		"empty": "", "no XMP": "<x/>", "not XML": "\xff\xd8\xff\xe0 JPEG", "too large": whole + strings.Repeat(" ", maxSize),
	} {
		if got, err := Parse(strings.NewReader(text)); err == nil {
			t.Errorf("%s: read as %+v", name, got)
		}
	}
}

func abs(f float64) float64 { return max(f, -f) }

func TestMatch(t *testing.T) {
	for name, tt := range map[string]struct {
		sidecars, photos []string
		want             map[string][]string
	}{
		"the RAW of a pair":     {[]string{"a/IMG.xmp"}, []string{"a/IMG.CR2", "a/IMG.JPG", "b/IMG.NEF"}, map[string][]string{"a/IMG.xmp": {"a/IMG.CR2"}}},
		"the full name":         {[]string{"IMG.jpg.XMP", "img.xmp"}, []string{"IMG.CR2", "IMG.JPG"}, map[string][]string{"IMG.jpg.XMP": {"IMG.JPG"}, "img.xmp": {"IMG.CR2"}}},
		"the full name first":   {[]string{"IMG.xmp", "IMG.JPG.xmp"}, []string{"IMG.JPG"}, map[string][]string{"IMG.JPG.xmp": {"IMG.JPG"}}},
		"a Live Photo":          {[]string{"IMG.xmp"}, []string{"IMG.MOV", "IMG.HEIC"}, map[string][]string{"IMG.xmp": {"IMG.HEIC"}}},
		"a video":               {[]string{"IMG.xmp"}, []string{"IMG.MOV", "IMG.txt"}, map[string][]string{"IMG.xmp": {"IMG.MOV"}}},
		"two pictures":          {[]string{"IMG.xmp"}, []string{"IMG.PNG", "IMG.JPG"}, map[string][]string{}},
		"two RAWs":              {[]string{"IMG.xmp"}, []string{"IMG.CR2", "IMG.DNG"}, map[string][]string{"IMG.xmp": {"IMG.CR2", "IMG.DNG"}}},
		"no photo of that name": {[]string{"IMG.xmp"}, []string{"IMG_1.JPG", "IMG.txt"}, map[string][]string{}},
	} {
		if got := Match(tt.sidecars, tt.photos); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s: %v, want %v", name, got, tt.want)
		}
	}
	raws := []string{"IMG.DNG", "IMG.CR2"}
	if got, ok := (Data{Extension: "cr2"}).Pick(raws); !ok || got != "IMG.CR2" {
		t.Errorf("picked %q", got)
	}
	if got, ok := (Data{}).Pick(raws); ok {
		t.Errorf("picked %q without knowing", got)
	}
}
