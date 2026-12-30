// Package sidecar reads the XMP files that Lightroom, digiKam, darktable or Immich keep next to
// photos: which photo a file belongs to, what it says, and what that changes in the library.
package sidecar

import (
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	// maxSize is far above what Lightroom writes for a photo with many masks.
	maxSize = 16 << 20
	maxTags = 1000
	// maxTag is the longest name the application gives a tag.
	maxTag = 100

	nsRDF       = "http://www.w3.org/1999/02/22-rdf-syntax-ns#"
	nsXML       = "http://www.w3.org/XML/1998/namespace"
	nsDC        = "http://purl.org/dc/elements/1.1/"
	nsEXIF      = "http://ns.adobe.com/exif/1.0/"
	nsPhotoshop = "http://ns.adobe.com/photoshop/1.0/"
	nsLightroom = "http://ns.adobe.com/lightroom/1.0/"
	nsDigiKam   = "http://www.digikam.org/ns/1.0/"
)

// Data is what a sidecar says about its photo.
type Data struct {
	Tags                []string
	Description         string
	TakenAt             *time.Time
	Latitude, Longitude *float64
	// Extension is that of the file the sidecar was written for, if it says so.
	Extension string
}

// Parse reads an XMP file. It reads all of it, so that a file still being written is an error.
func Parse(r io.Reader) (Data, error) {
	limited := &io.LimitedReader{R: r, N: maxSize + 1}
	fields, err := readFields(xml.NewDecoder(limited))
	if limited.N <= 0 {
		return Data{}, fmt.Errorf("the XMP file is larger than %d MB", maxSize>>20)
	}
	if err != nil {
		return Data{}, fmt.Errorf("not a complete XMP file: %w", err)
	}
	return fields.data(), nil
}

// fields are the properties of the photo by their full names. A list has several values.
type fields map[xml.Name][]string

// readFields collects the properties of the topmost descriptions. A simple property is an
// attribute, as Lightroom writes it, or an element, and a list is an element with rdf:li in it.
func readFields(d *xml.Decoder) (fields, error) {
	found := fields{}
	inRDF := false
	var stack []xml.Name
	var text strings.Builder
	collecting, first := false, false // Inside a value, and whether it goes before the others.
	for {
		token, err := d.Token()
		if err == io.EOF {
			if !inRDF {
				return nil, errors.New("it holds no description")
			}
			return found, nil
		}
		if err != nil {
			return nil, err
		}
		switch t := token.(type) {
		case xml.StartElement:
			stack = append(stack, t.Name)
			at := slices.Index(stack, xml.Name{Space: nsRDF, Local: "RDF"})
			if at < 0 {
				continue
			}
			inRDF = true
			switch depth := len(stack) - at; {
			case depth == 2 && t.Name == xml.Name{Space: nsRDF, Local: "Description"}:
				for _, a := range t.Attr {
					found[a.Name] = append(found[a.Name], a.Value)
				}
			case depth == 3, depth == 5 && t.Name == xml.Name{Space: nsRDF, Local: "li"}:
				collecting = true
				text.Reset()
				first = slices.ContainsFunc(t.Attr, func(a xml.Attr) bool {
					return a.Name == xml.Name{Space: nsXML, Local: "lang"} && a.Value == "x-default"
				})
			default:
				collecting = false
			}
		case xml.CharData:
			if collecting {
				text.Write(t)
			}
		case xml.EndElement:
			if collecting {
				property := stack[slices.Index(stack, xml.Name{Space: nsRDF, Local: "RDF"})+2]
				if value := strings.TrimSpace(text.String()); value != "" && first {
					found[property] = slices.Insert(found[property], 0, value)
				} else if value != "" {
					found[property] = append(found[property], value)
				}
			}
			collecting = false
			stack = stack[:len(stack)-1]
		}
	}
}

func (f fields) one(space, local string) string {
	if values := f[xml.Name{Space: space, Local: local}]; len(values) > 0 {
		return values[0]
	}
	return ""
}

func (f fields) data() Data {
	data := Data{
		Tags:        f.tags(),
		Description: f.one(nsDC, "description"),
		Extension:   f.one(nsPhotoshop, "SidecarForExtension"),
	}
	for _, value := range []string{f.one(nsEXIF, "DateTimeOriginal"), f.one(nsPhotoshop, "DateCreated")} {
		if at := parseDate(value); at != nil {
			data.TakenAt = at
			break
		}
	}
	lat, okLat := parseCoordinate(f.one(nsEXIF, "GPSLatitude"), "N", "S", 90)
	lon, okLon := parseCoordinate(f.one(nsEXIF, "GPSLongitude"), "E", "W", 180)
	if okLat && okLon && (lat != 0 || lon != 0) { // Zeros stand for no place.
		data.Latitude, data.Longitude = &lat, &lon
	}
	return data
}

// tags gives the keywords without the levels above them, as dc:subject has them. digiKam's list
// is the only one Immich writes.
func (f fields) tags() []string {
	names := f[xml.Name{Space: nsDC, Local: "subject"}]
	last := func(list []string, separator string) (names []string) {
		for _, name := range list {
			names = append(names, name[strings.LastIndex(name, separator)+1:])
		}
		return names
	}
	if len(names) == 0 {
		names = last(f[xml.Name{Space: nsDigiKam, Local: "TagsList"}], "/")
	}
	if len(names) == 0 {
		names = last(f[xml.Name{Space: nsLightroom, Local: "hierarchicalSubject"}], "|")
	}
	tags := []string{}
	for _, name := range names {
		name = strings.TrimSpace(name)
		// The rules for a name given in the application.
		if name == "" || utf8.RuneCountInString(name) > maxTag || strings.ContainsFunc(name, unicode.IsControl) || contains(tags, name) {
			continue
		}
		if tags = append(tags, name); len(tags) == maxTags {
			break
		}
	}
	return tags
}

func contains(tags []string, name string) bool {
	return slices.ContainsFunc(tags, func(tag string) bool { return strings.ToLower(tag) == strings.ToLower(name) })
}

// parseDate reads a date with at least a day. One without a time zone is taken as UTC, like a
// date in EXIF.
func parseDate(value string) *time.Time {
	for _, layout := range []string{"2006-01-02T15:04:05Z07:00", "2006-01-02T15:04:05", "2006-01-02T15:04Z07:00", "2006-01-02T15:04", "2006-01-02"} {
		// A fraction of a second is read after the seconds of any layout.
		if t, err := time.Parse(layout, value); err == nil {
			if t.Year() < 1800 {
				return nil // Zeros of a camera whose clock was not set.
			}
			t = t.UTC()
			return &t
		}
	}
	return nil
}

// parseCoordinate reads "55,45.35N" or "55,45,21N".
func parseCoordinate(value, positive, negative string, limit float64) (float64, bool) {
	sign := 1.0
	number, ok := strings.CutSuffix(value, positive)
	if !ok {
		if number, ok = strings.CutSuffix(value, negative); !ok {
			return 0, false
		}
		sign = -1
	}
	parts := strings.Split(number, ",")
	if len(parts) < 2 || len(parts) > 3 {
		return 0, false
	}
	var degrees float64
	for i, part := range parts {
		n, err := strconv.ParseFloat(part, 64)
		if err != nil || math.IsNaN(n) || n < 0 || (i > 0 && n >= 60) {
			return 0, false
		}
		degrees += n / math.Pow(60, float64(i))
	}
	return sign * degrees, degrees <= limit
}
