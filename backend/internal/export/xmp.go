package export

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"math"
	"time"
)

// hasSidecar tells whether there is something to say about the photo that its file does not.
func (p *Photo) hasSidecar() bool {
	return p.Description != "" || len(p.Tags) > 0 || p.DateAdded || p.PlaceAdded
}

// xmp describes the photo for other programs. The date and the place are left out when they are
// the file's own: a date without a time zone would be given a wrong one here.
func (p *Photo) xmp() []byte {
	var b bytes.Buffer
	text := func(s string) string {
		var escaped bytes.Buffer
		xml.EscapeText(&escaped, []byte(s)) // It replaces what XML cannot hold; a buffer does not fail.
		return escaped.String()
	}
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>
<x:xmpmeta xmlns:x="adobe:ns:meta/">
 <rdf:RDF xmlns:rdf="http://www.w3.org/1999/02/22-rdf-syntax-ns#">
  <rdf:Description rdf:about=""
    xmlns:dc="http://purl.org/dc/elements/1.1/"
    xmlns:digiKam="http://www.digikam.org/ns/1.0/"
    xmlns:lr="http://ns.adobe.com/lightroom/1.0/"
    xmlns:exif="http://ns.adobe.com/exif/1.0/"
    xmlns:photoshop="http://ns.adobe.com/photoshop/1.0/">
`)
	if p.Description != "" {
		fmt.Fprintf(&b, "   <dc:description><rdf:Alt><rdf:li xml:lang=\"x-default\">%s</rdf:li></rdf:Alt></dc:description>\n", text(p.Description))
	}
	if len(p.Tags) > 0 {
		// Three times, as no one field is read by all: Immich does not look at dc:subject.
		for _, field := range [][2]string{{"dc:subject", "Bag"}, {"lr:hierarchicalSubject", "Bag"}, {"digiKam:TagsList", "Seq"}} {
			fmt.Fprintf(&b, "   <%s><rdf:%s>\n", field[0], field[1])
			for _, tag := range p.Tags {
				fmt.Fprintf(&b, "    <rdf:li>%s</rdf:li>\n", text(tag))
			}
			fmt.Fprintf(&b, "   </rdf:%s></%s>\n", field[1], field[0])
		}
	}
	if p.DateAdded {
		at := p.TakenAt.UTC().Format(time.RFC3339)
		fmt.Fprintf(&b, "   <photoshop:DateCreated>%s</photoshop:DateCreated>\n   <exif:DateTimeOriginal>%s</exif:DateTimeOriginal>\n", at, at)
	}
	if p.PlaceAdded {
		fmt.Fprintf(&b, "   <exif:GPSLatitude>%s</exif:GPSLatitude>\n   <exif:GPSLongitude>%s</exif:GPSLongitude>\n",
			coordinate(*p.Latitude, "N", "S"), coordinate(*p.Longitude, "E", "W"))
	}
	b.WriteString("  </rdf:Description>\n </rdf:RDF>\n</x:xmpmeta>\n")
	return b.Bytes()
}

// coordinate writes degrees as XMP does: degrees, minutes and the side.
func coordinate(degrees float64, positive, negative string) string {
	side := positive
	if degrees < 0 {
		side = negative
	}
	// In millionths of a minute, so that rounding cannot give 60 minutes.
	units := int64(math.Round(math.Abs(degrees) * 60 * 1e6))
	return fmt.Sprintf("%d,%d.%06d%s", units/60e6, units%60e6/1e6, units%1e6, side)
}
