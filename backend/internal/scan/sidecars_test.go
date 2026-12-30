package scan

import (
	"context"
	"testing"

	"github.com/magellanica-app/magellanica-photos/backend/internal/store"
)

func TestImportWithSidecars(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	describe := func(tag string) []byte {
		return []byte(`<x:xmpmeta xmlns:x="adobe:ns:meta/"><rdf:RDF xmlns:rdf="http://www.w3.org/1999/02/22-rdf-syntax-ns#"><rdf:Description xmlns:dc="http://purl.org/dc/elements/1.1/"><dc:subject><rdf:Bag><rdf:li>` + tag + `</rdf:li></rdf:Bag></dc:subject></rdf:Description></rdf:RDF></x:xmpmeta>`)
	}
	e.copyFixture("landscape.jpg", "a/one.jpg")
	e.write("a/one.jpg.xmp", describe("sea"))
	e.copyFixture("rotated.jpg", "b/two.jpg")
	e.write("b/two.xmp", []byte("<broken"))
	e.write("b/alone.xmp", describe("nobody"))

	tags := func(want string) {
		t.Helper()
		var got string
		err := e.service.Ingest.Pool.QueryRow(ctx, `SELECT coalesce(string_agg(p.original_name || ':' || t.name, ' '), '')
			FROM photo_tags pt JOIN tags t ON t.id = pt.tag_id JOIN photos p ON p.id = pt.photo_id`).Scan(&got)
		if err != nil || got != want {
			t.Errorf("tags = %q, %v, want %q", got, err, want)
		}
	}
	finish := func() store.ImportRun {
		t.Helper()
		run := e.start("")
		for range 10 {
			_, more, err := e.service.step(ctx, run.ID, workSlice)
			if err != nil {
				t.Fatal(err)
			}
			if !more {
				break
			}
		}
		run, err := e.queries.GetImportRun(ctx, run.ID)
		if err != nil {
			t.Fatal(err)
		}
		return run
	}
	run := finish()
	if run.Added != 2 || run.Unsupported != 0 || run.Failed != 1 {
		t.Errorf("run = %+v", run)
	}
	tags("one.jpg:sea")

	// The photo is there already, and its sidecar has changed.
	e.write("a/one.jpg.xmp", describe("sand"))
	if run := finish(); run.Duplicates != 2 {
		t.Errorf("second run = %+v", run)
	}
	tags("one.jpg:sand")
}
