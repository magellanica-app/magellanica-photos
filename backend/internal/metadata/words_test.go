package metadata

import (
	"reflect"
	"testing"
)

func TestEmbeddedWords(t *testing.T) {
	for name, tt := range map[string]struct {
		tags string
		want Words
	}{
		"as Lightroom writes it": {
			`{"Subject":["sea","Sea"," sun "],"HierarchicalSubject":["places|sea"],"Keywords":["sea","cut"],"Description":"At sea","Caption-Abstract":"cut","ImageDescription":"At sea"}`,
			Words{[]string{"sea", "sun"}, "At sea"},
		},
		"one keyword":                {`{"Subject":"sea"}`, Words{[]string{"sea"}, ""}},
		"numbers and booleans":       {`{"Subject":[2024,true,"a"],"Description":2024}`, Words{[]string{"2024", "true", "a"}, "2024"}},
		"digiKam's list alone":       {`{"TagsList":["places/beach","sea"]}`, Words{[]string{"beach", "sea"}, ""}},
		"levels of Lightroom alone":  {`{"HierarchicalSubject":"places|beach"}`, Words{[]string{"beach"}, ""}},
		"IPTC alone":                 {`{"Keywords":["sea"],"Caption-Abstract":"At sea"}`, Words{[]string{"sea"}, "At sea"}},
		"a camera's own description": {`{"ImageDescription":"OLYMPUS DIGITAL CAMERA"}`, Words{[]string{}, ""}},
		"other shapes":               {`{"Subject":null,"Description":{"a":1},"Keywords":[["b"],"a\tb"]}`, Words{[]string{}, ""}},
	} {
		if got, err := EmbeddedWords([]byte(tt.tags)); err != nil || !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s: %+v, %v, want %+v", name, got, err, tt.want)
		}
	}
}
