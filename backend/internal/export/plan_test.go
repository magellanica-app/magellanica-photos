package export

import (
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestSafe(t *testing.T) {
	long := strings.Repeat("я", 200)
	for name, want := range map[string]string{
		"IMG_1234": "IMG_1234", "Отпуск 2024": "Отпуск 2024", "a/b\\c:d": "a_b_c_d", "..": "none", ".": "none", "": "none",
		" . ": "none", ".hidden": "_hidden", "end. ": "end", "CON": "_CON", "com1.x": "_com1.x", "console": "console",
		"e\u0301te\u0301": "\u00e9t\u00e9", "a\nb": "a_b", "../../etc": "_._.._etc", long: strings.Repeat("я", 90),
	} {
		if got := safe(name, "none"); got != want {
			t.Errorf("safe(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestSplit(t *testing.T) {
	for name, want := range map[string][2]string{
		"IMG.JPG": {"IMG", ".JPG"}, "IMG": {"IMG", ".heic"}, "trip.2024": {"trip.2024", ".heic"}, "": {"photo", ".heic"},
		"a.tar.gz": {"a.tar", ".gz"}, "Mr. Smith": {"Mr. Smith", ".heic"}, "clip.mp4": {"clip", ".mp4"},
	} {
		if stem, ext := split(name, "photo", ".heic"); stem != want[0] || ext != want[1] {
			t.Errorf("split(%q) = %q, %q, want %q", name, stem, ext, want)
		}
	}
}

func TestPlan(t *testing.T) {
	at := time.Date(2026, 12, 31, 23, 30, 0, 0, time.UTC)
	photo := func(id int64, name, mime string, under int64, kind string) *Photo {
		return &Photo{ID: id, Name: name, MIME: mime, Path: "/x/y.jpg", TakenAt: &at, ShownID: under, Kind: kind}
	}
	library := Library{
		Photos: []*Photo{
			photo(1, "IMG.JPG", "image/jpeg", 0, ""),
			photo(2, "img.jpg", "image/jpeg", 0, ""), // One name with 1 where case does not count.
			photo(3, "IMG.CR2", "image/x-canon-cr2", 2, "raw"),
			photo(4, "LIVE.MOV", "video/quicktime", 5, "live"),
			photo(5, "LIVE.HEIC", "image/heic", 6, "edited"),
			photo(6, "LIVE.HEIC", "image/heic", 0, ""), // An edited copy named like its original.
			photo(7, "IMG_1.JPG", "image/jpeg", 0, ""),
			{ID: 8, Name: "scan", MIME: "image/jpeg", Path: "/x/y.jpg"},
		},
		Albums: []Album{
			{Name: "Trip", Photos: []int64{1, 2, 7}},
			{Name: "trip", Photos: []int64{1, 4}}, // Only the video at the end of a chain of links.
			{Name: "../..", Photos: nil},
		},
	}
	library.Photos[1].Tags = []string{"sea"}
	library.inherit()

	entries, folders := plan(library)
	if want := []string{"Albums/Trip", "Albums/trip_1", "Albums/_._.."}; !reflect.DeepEqual(folders[:2], want[:2]) || strings.Contains(folders[2][len("Albums/"):], "/") {
		t.Errorf("album folders %q, want %q", folders, want)
	}
	want := map[int64][]string{
		1: {"Albums/Trip/IMG.JPG", "Albums/trip_1/IMG.JPG"},
		2: {"Albums/Trip/img_1.jpg"},
		3: {"Albums/Trip/IMG_1.CR2"},
		4: {"Albums/trip_1/LIVE.MOV"},
		5: {"Albums/trip_1/LIVE_1.HEIC"},
		6: {"Albums/trip_1/LIVE.HEIC"},
		7: {"Albums/Trip/IMG_1_1.JPG"},
		8: {"No album/No date/scan.jpg"},
	}
	for _, e := range entries {
		if !reflect.DeepEqual(e.files, want[e.ID]) {
			t.Errorf("photo %d goes to %q, want %q", e.ID, e.files, want[e.ID])
		}
	}
	if got := entries[1].sidecars; !reflect.DeepEqual(got, []string{"Albums/Trip/img_1.jpg.xmp"}) {
		t.Errorf("sidecar of the JPEG: %q", got)
	}
	if got := entries[2].sidecars; !reflect.DeepEqual(got, []string{"Albums/Trip/IMG_1.xmp"}) {
		t.Errorf("sidecar of the RAW: %q", got)
	}
	if entries[0].sidecars != nil {
		t.Errorf("a photo with nothing to add has a sidecar: %q", entries[0].sidecars)
	}
	again, _ := plan(library)
	if !reflect.DeepEqual(entries, again) {
		t.Error("a second plan differs")
	}

	library.Albums = nil
	entries, _ = plan(library)
	if got := entries[0].files[0]; got != "No album/2026/12/IMG.JPG" {
		t.Errorf("a photo in no album goes to %q", got)
	}
}

func TestCoordinate(t *testing.T) {
	for degrees, want := range map[float64]string{55.75: "55,45.000000N", -0.5: "0,30.000000S", 9.9999999999: "10,0.000000N"} {
		if got := coordinate(degrees, "N", "S"); got != want {
			t.Errorf("coordinate(%v) = %q, want %q", degrees, got, want)
		}
	}
}
