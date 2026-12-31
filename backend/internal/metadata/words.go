package metadata

import (
	"bytes"
	"encoding/json"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	maxTags = 1000
	// maxTag is the longest name the application gives a tag.
	maxTag = 100
)

// Words are the keywords and the description that a photo's file, or the XMP file next to it,
// holds.
type Words struct {
	Tags        []string
	Description string
}

// EmbeddedWords returns the words in the stored tags of a photo. IPTC comes after XMP, as its
// keywords are cut at 64 bytes and often do not say in which encoding they are. EXIF's
// ImageDescription is left out, because cameras write their own name there.
func EmbeddedWords(tags []byte) (Words, error) {
	var fields struct {
		Subject, TagsList, HierarchicalSubject, Keywords words
		Description                                      words
		Caption                                          words `json:"Caption-Abstract"`
	}
	if err := json.Unmarshal(tags, &fields); err != nil {
		return Words{}, err
	}
	found := Words{Tags: TagNames(fields.Subject, fields.TagsList, fields.HierarchicalSubject)}
	if len(found.Tags) == 0 {
		found.Tags = TagNames(fields.Keywords, nil, nil)
	}
	for _, values := range []words{fields.Description, fields.Caption} {
		if len(values) > 0 && strings.TrimSpace(values[0]) != "" {
			found.Description = values[0]
			break
		}
	}
	return found, nil
}

// words is a text or a list of texts. ExifTool gives a keyword like 2024 as a number and one like
// true as a boolean, and a list of one as its only value.
type words []string

func (w *words) UnmarshalJSON(data []byte) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		return err
	}
	list, ok := value.([]any)
	if !ok {
		list = []any{value}
	}
	*w = nil
	for _, item := range list {
		switch item := item.(type) {
		case string:
			*w = append(*w, item)
		case json.Number:
			*w = append(*w, item.String())
		case bool:
			if item {
				*w = append(*w, "true")
			} else {
				*w = append(*w, "false")
			}
		}
	}
	return nil
}

// TagNames gives the names of the tags for the keywords of dc:subject, or without them for those
// of digiKam's or Lightroom's list without the levels above them, as dc:subject has them.
// digiKam's list is the only one Immich writes.
func TagNames(subject, digiKam, lightroom []string) []string {
	last := func(list []string, separator string) (names []string) {
		for _, name := range list {
			names = append(names, name[strings.LastIndex(name, separator)+1:])
		}
		return names
	}
	names := subject
	if len(names) == 0 {
		names = last(digiKam, "/")
	}
	if len(names) == 0 {
		names = last(lightroom, "|")
	}
	tags := []string{}
	for _, name := range names {
		name = strings.TrimSpace(name)
		// The rules for a name given in the application.
		if name == "" || utf8.RuneCountInString(name) > maxTag || strings.ContainsFunc(name, unicode.IsControl) || HasTag(tags, name) {
			continue
		}
		if tags = append(tags, name); len(tags) == maxTags {
			break
		}
	}
	return tags
}

// HasTag tells whether name is among tags. Case does not count.
func HasTag(tags []string, name string) bool {
	return slices.ContainsFunc(tags, func(tag string) bool { return strings.ToLower(tag) == strings.ToLower(name) })
}
