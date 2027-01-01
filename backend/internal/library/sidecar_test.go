package library

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/magellanica-app/magellanica-photos/backend/internal/jobs"
	"github.com/magellanica-app/magellanica-photos/backend/internal/store"
)

func xmp(description string, tags ...string) []byte {
	return []byte(`<x:xmpmeta xmlns:x="adobe:ns:meta/"><rdf:RDF xmlns:rdf="http://www.w3.org/1999/02/22-rdf-syntax-ns#">
<rdf:Description rdf:about="" xmlns:dc="http://purl.org/dc/elements/1.1/" xmlns:exif="http://ns.adobe.com/exif/1.0/"
 exif:DateTimeOriginal="2020-02-03T04:05:06" exif:GPSLatitude="10,30N" exif:GPSLongitude="20,0E">
<dc:description><rdf:Alt><rdf:li xml:lang="x-default">` + description + `</rdf:li></rdf:Alt></dc:description>
<dc:subject><rdf:Bag><rdf:li>` + strings.Join(tags, "</rdf:li><rdf:li>") + `</rdf:li></rdf:Bag></dc:subject>
</rdf:Description></rdf:RDF></x:xmpmeta>`)
}

func (e *env) sql(query string, args ...any) {
	e.t.Helper()
	if _, err := e.service.Ingest.Pool.Exec(context.Background(), query, args...); err != nil {
		e.t.Fatal(err)
	}
}

func (e *env) want(photo int64, description string, tags ...string) {
	e.t.Helper()
	ctx := context.Background()
	rows, err := e.queries.ListPhotoTags(ctx, store.ListPhotoTagsParams{PhotoID: photo, OwnerID: e.owner})
	if err != nil {
		e.t.Fatal(err)
	}
	var got []string
	for _, row := range rows {
		got = append(got, row.Name)
	}
	slices.Sort(tags)
	slices.Sort(got)
	if !slices.Equal(got, tags) {
		e.t.Errorf("tags of photo %d = %q, want %q", photo, got, tags)
	}
	p, err := e.queries.GetPhoto(ctx, photo)
	if err != nil {
		e.t.Fatal(err)
	}
	if p.Description != description {
		e.t.Errorf("description of photo %d = %q, want %q", photo, p.Description, description)
	}
}

func (e *env) tag(photo int64, names ...string) {
	e.t.Helper()
	ctx := context.Background()
	if err := e.queries.CreateTags(ctx, store.CreateTagsParams{OwnerID: e.owner, Names: names}); err != nil {
		e.t.Fatal(err)
	}
	for _, name := range names {
		tag, err := e.queries.GetTagByName(ctx, store.GetTagByNameParams{OwnerID: e.owner, Name: name})
		if err != nil {
			e.t.Fatal(err)
		}
		if err := e.queries.AddPhotoTags(ctx, store.AddPhotoTagsParams{OwnerID: e.owner, TagIds: []int64{tag.ID}, PhotoIds: []int64{photo}}); err != nil {
			e.t.Fatal(err)
		}
	}
}

func TestSidecar(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	e.put("a.jpg", "landscape.jpg")
	e.tagsBefore()
	e.putBytes("a.xmp", xmp("Sea", "sea", "Mine", "gone", "off"))
	res := e.scan()
	if res.Listed != 1 || res.Added != 1 || res.Failed != 0 {
		t.Fatalf("scan = %+v", res)
	}
	id := e.photoAt("a.jpg").ID
	e.want(id, "Sea", "sea", "mine", "gone", "off")

	// The date and the place wait until the photo is processed, and stay when it is again.
	for range 2 {
		e.sql("UPDATE photos SET status = 'ready', exif = '{}', taken_at = NULL WHERE id = $1", id)
		if err := jobs.ApplyImportedMetadata(ctx, e.queries, []int64{id}); err != nil {
			t.Fatal(err)
		}
		p := e.photoAt("a.jpg")
		if p.TakenAt == nil || !p.TakenAt.Equal(time.Date(2020, 2, 3, 4, 5, 6, 0, time.UTC)) || p.Latitude == nil || *p.Latitude != 10.5 {
			t.Errorf("taken at %v, latitude %v", p.TakenAt, p.Latitude)
		}
	}

	// What the user does in the application stays: a tag of the sidecar taken off, and one added
	// that the sidecar never held. One that it held goes with it, though the user added it too.
	e.sql("DELETE FROM photo_tags USING tags t WHERE t.id = tag_id AND t.name = 'off'")
	e.tag(id, "mine", "added")
	e.scan() // Nothing changed in the sidecar.
	e.want(id, "Sea", "sea", "mine", "gone", "added")
	e.putBytes("a.xmp", xmp("Seaside", "sea", "off", "new"))
	if res := e.scan(); res.Changed != 0 {
		t.Errorf("the photo itself counts as changed: %+v", res)
	}
	e.want(id, "Seaside", "sea", "added", "new")

	// A description written in the application, or cleared there, stays when something else in the
	// file changes, and gives way to another one in the file.
	inFile := "Seaside"
	for i, own := range []string{"My words", ""} {
		e.sql("UPDATE photos SET description = $1 WHERE id = $2", own, id)
		e.putBytes("a.xmp", append(xmp(inFile, "sea", "off", "new"), bytes.Repeat([]byte("\n"), i+1)...))
		e.scan()
		e.want(id, own, "sea", "added", "new")
		inFile = "Instead of: " + own + "."
		e.putBytes("a.xmp", xmp(inFile, "sea", "off", "new"))
		e.scan()
		e.want(id, inFile, "sea", "added", "new")
	}

	// A sidecar still being written is a problem of its own, until it is whole.
	whole := xmp("", "sea", "whole")
	e.putBytes("a.xmp", whole[:len(whole)-30])
	for range 2 {
		if res := e.scan(); res.Failed != 1 {
			t.Errorf("scan with a broken sidecar = %+v", res)
		}
	}
	files, err := e.queries.ListLibraryFiles(ctx, store.ListLibraryFilesParams{FolderID: e.folder.ID, Kind: "problems", MaxRows: 10})
	if err != nil || len(files) != 1 || files[0].Path != "a.xmp" {
		t.Errorf("problems = %+v, %v", files, err)
	}
	e.want(id, inFile, "sea", "added", "new")
	e.putBytes("a.xmp", append(whole, '\n'))
	if res := e.scan(); res.Failed != 0 {
		t.Errorf("scan with the sidecar whole = %+v", res)
	}
	e.want(id, "", "sea", "added", "whole")

	// A sidecar that is gone changes nothing, and a purge forgets it.
	if err := os.Remove(filepath.Join(e.layout.Folders, "lightroom", "a.xmp")); err != nil {
		t.Fatal(err)
	}
	e.scan()
	e.want(id, "", "sea", "added", "whole")
	if err := e.queries.DeletePhotoMemberships(ctx, id); err != nil {
		t.Fatal(err)
	}
	if _, err := e.queries.GetPhotoSidecar(ctx, id); err == nil {
		t.Error("the sidecar of a purged photo is kept")
	}
}

// tagsBefore makes a tag whose name differs in case from the sidecar's.
func (e *env) tagsBefore() {
	e.t.Helper()
	if err := e.queries.CreateTags(context.Background(), store.CreateTagsParams{OwnerID: e.owner, Names: []string{"mine"}}); err != nil {
		e.t.Fatal(err)
	}
}

// The sidecar of a RAW, which is hidden under its JPEG, shows on the JPEG, also when it changes
// after the two were linked.
func TestSidecarOfPair(t *testing.T) {
	e := setup(t)
	e.put("b.jpg", "landscape.jpg")
	e.put("b.dng", "rotated.dng")
	e.putBytes("b.xmp", xmp("Sea", "sea", "gone"))
	e.scan()
	jpeg, raw := e.photoAt("b.jpg").ID, e.photoAt("b.dng").ID
	e.want(raw, "Sea", "sea", "gone")
	e.want(jpeg, "")

	e.sql("UPDATE photos SET status = 'ready'")
	if n, err := e.queries.LinkPhotoVersion(context.Background(), store.LinkPhotoVersionParams{Kind: "raw", HiddenID: raw, ShownID: jpeg}); err != nil || n != 1 {
		t.Fatalf("link = %d, %v", n, err)
	}
	e.want(jpeg, "Sea", "sea", "gone")
	e.tag(jpeg, "mine")

	e.putBytes("b.xmp", xmp("Seaside", "sea", "new"))
	e.scan()
	e.want(raw, "Seaside", "sea", "new")
	e.want(jpeg, "Seaside", "sea", "new", "mine")
}

// A tag added in the application that a program such as Lightroom took over comes back in the
// file. Removed there later, it goes here too.
func TestTagBackFromSidecar(t *testing.T) {
	e := setup(t)
	e.put("a.jpg", "landscape.jpg")
	e.putBytes("a.xmp", xmp("", "sea"))
	e.scan()
	id := e.photoAt("a.jpg").ID
	e.tag(id, "boat", "here")
	e.putBytes("a.xmp", xmp("", "sea", "Boat"))
	e.scan()
	e.want(id, "", "sea", "boat", "here")
	e.putBytes("a.xmp", xmp("", "sea", "Boat", "sun"))
	e.scan()
	e.want(id, "", "sea", "boat", "here", "sun")
	e.putBytes("a.xmp", xmp("", "sea"))
	e.scan()
	e.want(id, "", "sea", "here")
}

// The same for a RAW under its JPEG, where the program writes only the RAW's sidecar.
func TestTagBackFromSidecarOfPair(t *testing.T) {
	e := setup(t)
	e.put("b.jpg", "landscape.jpg")
	e.put("b.dng", "rotated.dng")
	e.putBytes("b.xmp", xmp("", "sea"))
	e.scan()
	jpeg, raw := e.photoAt("b.jpg").ID, e.photoAt("b.dng").ID
	e.sql("UPDATE photos SET status = 'ready'")
	if n, err := e.queries.LinkPhotoVersion(context.Background(), store.LinkPhotoVersionParams{Kind: "raw", HiddenID: raw, ShownID: jpeg}); err != nil || n != 1 {
		t.Fatalf("link = %d, %v", n, err)
	}
	e.tag(jpeg, "boat", "here")
	e.putBytes("b.xmp", xmp("", "sea", "boat"))
	e.scan()
	e.want(jpeg, "", "sea", "boat", "here")
	e.putBytes("b.xmp", xmp("", "sea"))
	e.scan()
	e.want(raw, "", "sea")
	e.want(jpeg, "", "sea", "here")
}

// An edited copy keeps a tag that its own file holds when the original under it loses it.
func TestTagLeavesOriginalUnderCopy(t *testing.T) {
	e := setup(t)
	e.put("o.jpg", "landscape.jpg")
	e.put("c.jpg", "rotated.jpg")
	e.putBytes("o.xmp", xmp("", "both", "original"))
	e.putBytes("c.xmp", xmp("", "both"))
	e.scan()
	original, edited := e.photoAt("o.jpg").ID, e.photoAt("c.jpg").ID
	e.sql("UPDATE photos SET status = 'ready'")
	if n, err := e.queries.LinkPhotoVersion(context.Background(), store.LinkPhotoVersionParams{Kind: "edited", HiddenID: original, ShownID: edited}); err != nil || n != 1 {
		t.Fatalf("link = %d, %v", n, err)
	}
	e.want(edited, "", "both", "original")
	e.putBytes("o.xmp", xmp("", "other"))
	e.scan()
	e.want(original, "", "other")
	e.want(edited, "", "both", "other")
}
