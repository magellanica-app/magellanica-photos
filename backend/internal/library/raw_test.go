package library

import (
	"context"
	"os"
	"testing"

	"github.com/magellanica-app/magellanica-photos/backend/internal/jobs"
	"github.com/magellanica-app/magellanica-photos/backend/internal/store"
)

// A RAW deleted from a folder, with its JPEG kept, leaves the JPEG as a photo of its own until the
// RAW is back.
func TestScanRAWGoneFromUnderItsJPEG(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	e.put("b.jpg", "landscape.jpg")
	e.put("b.dng", "rotated.dng")
	e.putBytes("b.xmp", xmp("Sea", "sea"))
	e.scan()
	jpeg, raw := e.photoAt("b.jpg").ID, e.photoAt("b.dng").ID
	e.sql("UPDATE photos SET status = 'ready'")
	if n, err := e.queries.LinkPhotoVersion(ctx, store.LinkPhotoVersionParams{Kind: "raw", HiddenID: raw, ShownID: jpeg}); err != nil || n != 1 {
		t.Fatalf("link = %d, %v", n, err)
	}
	e.tag(jpeg, "mine")
	check := func(when string, there bool) {
		t.Helper()
		p := e.photoAt("b.jpg")
		if p.DeletedAt != nil {
			t.Errorf("%s: the JPEG is in the trash", when)
		}
		if p.HasRaw != there {
			t.Errorf("%s: has_raw = %v, want %v", when, p.HasRaw, there)
		}
		versions, err := e.queries.ListPhotoVersions(ctx, jpeg)
		if err != nil {
			t.Fatal(err)
		}
		exported, err := e.queries.ExportPhotos(ctx, store.ExportPhotosParams{OwnerID: e.owner})
		if err != nil {
			t.Fatal(err)
		}
		sums, err := e.queries.SummarizeLibraryFolders(ctx)
		if err != nil || len(sums) != 1 {
			t.Fatalf("summaries = %v, %v", sums, err)
		}
		photos := 1
		if there {
			photos = 2
		}
		if len(versions) != photos-1 || len(exported) != photos || sums[0].Photos != int64(photos) || sums[0].Missing != 0 {
			t.Errorf("%s: %d versions, %d exported, folder %+v, want %d photos and none missing", when, len(versions), len(exported), sums[0], photos)
		}
	}
	check("paired", true)

	for _, name := range []string{"b.dng", "b.xmp"} {
		if err := os.Remove(e.path(name)); err != nil {
			t.Fatal(err)
		}
	}
	if res := e.scan(); res.Missing != 1 {
		t.Errorf("first scan = %+v, want the RAW missed", res)
	}
	check("after one scan", true)
	if res := e.scan(); res.Trashed != 0 {
		t.Errorf("second scan = %+v, want nothing trashed", res)
	}
	check("gone", false)
	e.want(jpeg, "Sea", "sea", "mine")
	if res := e.scan(); res.Missing != 0 {
		t.Errorf("third scan = %+v, want the RAW not reported again", res)
	}

	e.put("b.dng", "rotated.dng")
	if res := e.scan(); res.Returned != 1 {
		t.Errorf("scan = %+v, want the RAW back", res)
	}
	check("back", true)

	// Back under another name.
	if err := os.Remove(e.path("b.dng")); err != nil {
		t.Fatal(err)
	}
	e.scan()
	e.scan()
	check("gone again", false)
	e.put("c.dng", "rotated.dng")
	if res := e.scan(); res.Moved != 1 {
		t.Errorf("scan = %+v, want the RAW moved", res)
	}
	check("back under another name", true)

	// Both go: the JPEG takes the pair to the trash, and out of it when both are back.
	for _, name := range []string{"b.jpg", "c.dng"} {
		if err := os.Remove(e.path(name)); err != nil {
			t.Fatal(err)
		}
	}
	e.putBytes("other.txt", []byte("the folder is not empty"))
	e.scan()
	e.scan()
	if e.photoAt("b.jpg").DeletedAt == nil || e.photoAt("c.dng").DeletedAt == nil {
		t.Error("the pair is not in the trash")
	}
	e.put("b.jpg", "landscape.jpg")
	e.put("c.dng", "rotated.dng")
	e.scan()
	check("both back", true)
	if e.photoAt("c.dng").DeletedAt != nil {
		t.Error("the RAW stayed in the trash")
	}
}

// Deleting the JPEG for good works when its RAW went before.
func TestPurgeOfAJPEGWhoseRAWIsGone(t *testing.T) {
	e := setup(t)
	e.deleteFiles(true)
	e.put("b.jpg", "landscape.jpg")
	e.put("b.dng", "rotated.dng")
	e.scan()
	jpeg, raw := e.photoAt("b.jpg").ID, e.photoAt("b.dng").ID
	e.pair(jpeg, raw)
	if err := os.Remove(e.path("b.dng")); err != nil {
		t.Fatal(err)
	}
	e.scan()
	e.scan()
	e.trash(jpeg)
	files, _ := e.listed(jpeg)
	if err := e.purge(jpeg, files); err != nil {
		t.Fatal(err)
	}
	if e.exists("b.jpg") {
		t.Error("the JPEG is still in the folder")
	}
}

// A JPEG deleted from a folder, with its RAW kept, leaves the RAW in its place, with what the user
// did to the photo. The two are one photo again when the JPEG is back.
func TestScanJPEGGoneFromOverItsRAW(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	e.put("b.jpg", "landscape.jpg")
	e.put("b.dng", "rotated.dng")
	e.putBytes("b.xmp", xmp("Sea", "sea", "boat"))
	e.scan()
	jpeg, raw := e.photoAt("b.jpg").ID, e.photoAt("b.dng").ID
	e.sql(`UPDATE photos SET status = 'ready', exif = '{"DateTimeOriginal": "2024:01:02 03:04:05", "Make": "Canon", "Model": "R5"}'`)
	link := func() {
		t.Helper()
		if n, err := jobs.LinkVersions(ctx, e.service.Ingest.Pool, &e.owner, nil); err != nil || n != 1 {
			t.Fatalf("linked %d, %v", n, err)
		}
	}
	e.sql(`INSERT INTO albums (owner_id, name) VALUES ($1, 'before'), ($1, 'trip')`, e.owner)
	e.sql(`INSERT INTO album_photos (album_id, photo_id) SELECT id, $1 FROM albums WHERE name = 'before'`, raw)
	link()
	// What the user does to the pair is kept on the JPEG.
	e.tag(jpeg, "mine")
	e.sql(`DELETE FROM photo_tags pt USING tags t WHERE t.id = pt.tag_id AND t.name = 'boat' AND pt.photo_id = $1`, jpeg)
	e.sql(`UPDATE photos SET description = 'My words' WHERE id = $1`, jpeg)
	e.sql(`DELETE FROM album_photos WHERE photo_id = $1`, jpeg)
	e.sql(`INSERT INTO album_photos (album_id, photo_id) SELECT id, $1 FROM albums WHERE name = 'trip'`, jpeg)
	e.sql(`UPDATE albums SET cover_photo_id = $1 WHERE name = 'trip'`, jpeg)
	e.sql(`INSERT INTO photo_favorites (user_id, photo_id) VALUES ($1, $2)`, e.owner, jpeg)

	count := func(query string, args ...any) (n int) {
		t.Helper()
		if err := e.service.Ingest.Pool.QueryRow(ctx, query, args...).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	links := func() int { t.Helper(); return count(`SELECT count(*) FROM photo_links`) }

	if err := os.Remove(e.path("b.jpg")); err != nil {
		t.Fatal(err)
	}
	e.scan()
	if links() != 1 || e.photoAt("b.jpg").DeletedAt != nil {
		t.Error("one scan is enough to part the pair")
	}
	if res := e.scan(); res.Trashed != 1 {
		t.Errorf("second scan = %+v, want the JPEG trashed", res)
	}
	if links() != 0 || e.photoAt("b.jpg").DeletedAt == nil || e.photoAt("b.dng").DeletedAt != nil {
		t.Fatal("want the JPEG alone in the trash")
	}
	e.want(raw, "My words", "sea", "mine")
	if n := count(`SELECT count(*) FROM album_photos ap JOIN albums a ON a.id = ap.album_id WHERE ap.photo_id = $1 AND a.name = 'trip' AND a.cover_photo_id = $1`, raw); n != 1 {
		t.Error("the RAW is not in the album as its cover")
	}
	if n := count(`SELECT count(*) FROM album_photos WHERE photo_id = $1`, raw); n != 1 {
		t.Errorf("the RAW is in %d albums, want 1", n)
	}
	if n := count(`SELECT count(*) FROM photo_favorites WHERE photo_id = $1`, raw); n != 1 {
		t.Error("the RAW is not a favorite")
	}

	e.tag(raw, "later")
	e.put("b.jpg", "landscape.jpg")
	e.scan()
	if links() != 1 || e.photoAt("b.jpg").DeletedAt != nil || !e.photoAt("b.jpg").HasRaw {
		t.Error("the two are not one photo again")
	}
	e.want(jpeg, "My words", "sea", "mine", "later")
}

// The RAW kept from a pair stays when the trash is emptied, with its file.
func TestPurgeOfAJPEGKeepsItsRAW(t *testing.T) {
	e := setup(t)
	e.deleteFiles(true)
	e.put("b.jpg", "landscape.jpg")
	e.put("b.dng", "rotated.dng")
	e.scan()
	jpeg, raw := e.photoAt("b.jpg").ID, e.photoAt("b.dng").ID
	e.pair(jpeg, raw)
	if err := os.Remove(e.path("b.jpg")); err != nil {
		t.Fatal(err)
	}
	e.scan()
	e.scan()
	files, _ := e.listed(jpeg)
	if files["lightroom/b.dng"] {
		t.Errorf("the RAW is listed: %v", files)
	}
	if err := e.purge(jpeg, files); err != nil {
		t.Fatal(err)
	}
	if !e.exists("b.dng") || e.photoAt("b.dng").PurgedAt != nil {
		t.Error("the RAW went with the JPEG")
	}
}
