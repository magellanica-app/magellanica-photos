package api

import (
	"context"
	"net/http"
	"net/url"
	"reflect"
	"testing"
	"time"

	"github.com/magellanica-app/magellanica-photos/backend/internal/store"
)

func TestFolderFilter(t *testing.T) {
	s := setupSharing(t)
	ctx := context.Background()
	add := func(b *browser, fixture string) int64 {
		id := b.addPhoto(fixture)
		withExif(t, s.e, id, `{"Model":"iPhone 8"}`)
		return id
	}
	stored, june, july, shown, raw := add(s.anna, "landscape.jpg"), add(s.anna, "landscape.png"), add(s.anna, "landscape.webp"), add(s.anna, "rotated.jpg"), add(s.anna, "large.jpg")
	boris := add(s.boris, "landscape.jpg")
	owner := func(id int64) int64 {
		photo, err := s.e.queries.GetPhoto(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		return photo.OwnerID
	}
	folder := func(path string, owner int64, files map[string]int64) {
		f, err := s.e.queries.CreateLibraryFolder(ctx, store.CreateLibraryFolderParams{Path: path, OwnerID: owner, ScanInterval: 600})
		if err != nil {
			t.Fatal(err)
		}
		for path, id := range files {
			if _, err := s.e.queries.InsertPhotoFile(ctx, store.InsertPhotoFileParams{FolderID: f.ID, Path: path, PhotoID: &id, State: "source", Size: 1, Mtime: time.Now()}); err != nil {
				t.Fatal(err)
			}
		}
	}
	folder("work/lightroom", owner(stored), map[string]int64{"2026/06/a.png": june, "2026/07/b.webp": july, "raw/c.cr2": raw})
	folder("work/lightroom-old", owner(boris), map[string]int64{"d.jpg": boris})
	// The JPEG was uploaded; its RAW, hidden under it, is in the folder.
	if _, err := s.e.pool.Exec(ctx, `INSERT INTO photo_links (hidden_id, shown_id, kind) VALUES ($1, $2, 'raw')`, raw, shown); err != nil {
		t.Fatal(err)
	}

	list := func(b *browser, query string) []nameCountJSON {
		res := b.get("/api/v1/photos/cameras" + query)
		wantStatus(t, res, http.StatusOK)
		return decode[struct{ Folders []nameCountJSON }](t, res).Folders
	}
	want := []nameCountJSON{{"work/lightroom", 3}, {"work/lightroom/2026", 2}, {"work/lightroom/2026/06", 1}, {"work/lightroom/2026/07", 1}, {"work/lightroom/raw", 1}}
	if got := list(s.anna, "?withShared=true&folder=work/lightroom/raw"); !reflect.DeepEqual(got, want) {
		t.Errorf("folders = %v, want %v", got, want)
	}
	if got := list(s.anna, "?camera=other"); len(got) != 0 {
		t.Errorf("folders of another camera = %v", got)
	}

	at := func(folders ...string) string { return "?withShared=true&" + url.Values{"folder": folders}.Encode() }
	wantIDs(t, s.anna.photoIDs("/api/v1/photos"+at("work/lightroom")), shown, july, june)
	wantIDs(t, s.anna.photoIDs("/api/v1/photos"+at("work/lightroom/2026")), july, june)
	wantIDs(t, s.anna.photoIDs("/api/v1/photos"+at("work/lightroom/raw", "work/lightroom/2026/06")), shown, june)
	wantIDs(t, s.anna.photoIDs("/api/v1/photos"+at("work/light")))
	wantIDs(t, s.anna.photoIDs("/api/v1/photos"+at("work/lightroom-old")))
	wantMonths(t, s.anna.months("/api/v1/photos/months"+at("work/lightroom")+"&tz=UTC"), monthJSON{"2024-05", 3})
}
