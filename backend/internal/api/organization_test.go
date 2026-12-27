package api

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/magellanica-app/magellanica-photos/backend/internal/auth"
	"github.com/magellanica-app/magellanica-photos/backend/internal/store"
)

type page struct {
	Items      []photoJSON `json:"items"`
	NextCursor *string     `json:"nextCursor"`
}

func (b *browser) addPhoto(fixture string) int64 {
	b.e.t.Helper()
	res := b.upload(fixture)
	wantStatus(b.e.t, res, http.StatusCreated)
	return decode[uploadResult](b.e.t, res).Photo.ID
}

func (b *browser) photoIDs(path string) []int64 {
	b.e.t.Helper()
	res := b.get(path)
	wantStatus(b.e.t, res, http.StatusOK)
	items := decode[page](b.e.t, res).Items
	ids := make([]int64, len(items))
	for i, p := range items {
		ids[i] = p.ID
	}
	return ids
}

func wantIDs(t *testing.T, got []int64, want ...int64) {
	t.Helper()
	if len(got) != len(want) {
		t.Errorf("ids = %v, want %v", got, want)
		return
	}
	for i := range got {
		if got[i] != want[i] {
			t.Errorf("ids = %v, want %v", got, want)
			return
		}
	}
}

func ids(values ...int64) map[string][]int64 {
	return map[string][]int64{"ids": values}
}

func TestTrash(t *testing.T) {
	e := setup(t)
	e.addUser("anna", auth.RoleUser)
	e.addUser("boris", auth.RoleUser)
	e.addUser("root", auth.RoleAdmin)
	anna, boris, root := e.loggedIn("anna"), e.loggedIn("boris"), e.loggedIn("root")

	kept := anna.addPhoto("landscape.jpg")
	trashed := anna.addPhoto("landscape.png")
	markReady(t, e, kept)
	markReady(t, e, trashed)

	wantStatus(t, boris.json(http.MethodPost, "/api/v1/photos/trash", ids(trashed)), http.StatusNoContent)
	wantIDs(t, anna.photoIDs("/api/v1/photos"), trashed, kept) // Another user's request changed nothing.

	wantStatus(t, anna.json(http.MethodPost, "/api/v1/photos/trash", ids(trashed)), http.StatusNoContent)
	wantIDs(t, anna.photoIDs("/api/v1/photos"), kept)
	wantIDs(t, anna.photoIDs("/api/v1/photos/trash"), trashed)
	wantIDs(t, boris.photoIDs("/api/v1/photos/trash"))

	t.Run("only the owner can see a photo in the trash", func(t *testing.T) {
		wantStatus(t, anna.get("/api/v1/photos/"+itoa(trashed)+"/previews/grid"), http.StatusOK)
		wantStatus(t, boris.get("/api/v1/photos/"+itoa(trashed)), http.StatusNotFound)
		wantStatus(t, root.get("/api/v1/photos/"+itoa(trashed)), http.StatusNotFound)
	})

	t.Run("other pages learn about it through events", func(t *testing.T) {
		changed, err := e.queries.ListChangedPhotos(context.Background(), store.ListChangedPhotosParams{
			OwnerID: 1, Since: time.Now().Add(-time.Hour), MaxRows: 10,
		})
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for _, p := range changed {
			found = found || (p.Photo.ID == trashed && p.Photo.DeletedAt != nil)
		}
		if !found {
			t.Errorf("changed photos %+v do not report the trashed photo", changed)
		}
	})

	t.Run("restore", func(t *testing.T) {
		wantStatus(t, boris.json(http.MethodPost, "/api/v1/photos/restore", ids(trashed)), http.StatusNoContent)
		wantIDs(t, anna.photoIDs("/api/v1/photos/trash"), trashed)

		wantStatus(t, anna.json(http.MethodPost, "/api/v1/photos/restore", ids(trashed)), http.StatusNoContent)
		wantIDs(t, anna.photoIDs("/api/v1/photos"), trashed, kept)
		wantIDs(t, anna.photoIDs("/api/v1/photos/trash"))
	})

	wantStatus(t, anna.json(http.MethodPost, "/api/v1/photos/trash", ids()), http.StatusBadRequest)
	tooMany := make([]int64, maxBulkPhotos+1)
	wantStatus(t, anna.json(http.MethodPost, "/api/v1/photos/trash", ids(tooMany...)), http.StatusBadRequest)
}

func TestTrashPagination(t *testing.T) {
	e := setup(t)
	e.addUser("anna", auth.RoleUser)
	anna := e.loggedIn("anna")
	all := []int64{anna.addPhoto("landscape.jpg"), anna.addPhoto("landscape.png"), anna.addPhoto("landscape.webp")}
	wantStatus(t, anna.json(http.MethodPost, "/api/v1/photos/trash", ids(all...)), http.StatusNoContent)

	first := decode[page](t, anna.get("/api/v1/photos/trash?limit=2"))
	if len(first.Items) != 2 || first.NextCursor == nil {
		t.Fatalf("first page = %+v", first)
	}
	second := decode[page](t, anna.get("/api/v1/photos/trash?limit=2&cursor="+*first.NextCursor))
	if len(second.Items) != 1 || second.NextCursor != nil {
		t.Errorf("second page = %+v", second)
	}
}

func TestPurge(t *testing.T) {
	e := setup(t)
	e.addUser("anna", auth.RoleUser)
	e.addUser("boris", auth.RoleUser)
	anna, boris := e.loggedIn("anna"), e.loggedIn("boris")

	id := anna.addPhoto("landscape.jpg")
	markReady(t, e, id)
	photo, err := e.queries.GetPhoto(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	original := e.layout.Original(photo.OwnerID, photo.Sha256, photo.Mime)
	preview := e.layout.Preview(id, "grid", "webp")

	exists := func(path string) bool {
		_, err := os.Stat(path)
		return err == nil
	}

	wantStatus(t, anna.json(http.MethodPost, "/api/v1/photos/purge", ids(id)), http.StatusNoContent)
	if !exists(original) {
		t.Fatal("a photo outside the trash was purged")
	}

	wantStatus(t, anna.json(http.MethodPost, "/api/v1/photos/trash", ids(id)), http.StatusNoContent)
	wantStatus(t, boris.json(http.MethodPost, "/api/v1/photos/purge", ids(id)), http.StatusNoContent)
	if !exists(original) {
		t.Fatal("another user purged the photo")
	}

	wantStatus(t, anna.json(http.MethodPost, "/api/v1/photos/purge", ids(id)), http.StatusNoContent)
	if exists(original) || exists(preview) {
		t.Error("the files of a purged photo are still there")
	}
	wantStatus(t, anna.get("/api/v1/photos/"+itoa(id)), http.StatusNotFound)

	t.Run("nothing but the hash remains", func(t *testing.T) {
		purged, err := e.queries.GetPhoto(context.Background(), id)
		if err != nil {
			t.Fatal(err)
		}
		if purged.PurgedAt == nil || purged.OriginalName != "" || purged.Exif != nil || purged.TakenAt != nil || purged.PreviewFormat != nil {
			t.Errorf("purged photo = %+v", purged)
		}
		wantIDs(t, anna.photoIDs("/api/v1/photos/trash"))
		wantStatus(t, anna.json(http.MethodPost, "/api/v1/photos/restore", ids(id)), http.StatusNoContent)
		wantIDs(t, anna.photoIDs("/api/v1/photos"))
	})

	// An upload shows that the owner wants it, so the same file becomes a new photo.
	again := anna.addPhoto("landscape.jpg")
	if again == id {
		t.Errorf("a purged id came back: %d", again)
	}
	if !exists(original) {
		t.Error("the new upload has no original")
	}
}

// An original that cannot be removed keeps the others, such as the JPEG of a RAW pair.
func TestPurgeKeepsAllOriginalsWhenOneStays(t *testing.T) {
	e := setup(t)
	e.addUser("anna", auth.RoleUser)
	anna := e.loggedIn("anna")
	first, second := anna.addPhoto("landscape.jpg"), anna.addPhoto("landscape.png")
	markReady(t, e, first)
	markReady(t, e, second)
	wantStatus(t, anna.json(http.MethodPost, "/api/v1/photos/trash", ids(first, second)), http.StatusNoContent)
	if _, err := e.pool.Exec(context.Background(),
		"INSERT INTO photo_links (hidden_id, shown_id, kind) VALUES ($1, $2, 'raw')", second, first); err != nil {
		t.Fatal(err)
	}
	path := func(id int64) string {
		photo, err := e.queries.GetPhoto(context.Background(), id)
		if err != nil {
			t.Fatal(err)
		}
		return e.layout.Original(photo.OwnerID, photo.Sha256, photo.Mime)
	}
	shown, hidden := path(first), path(second)

	// A file where the folder of the second original was: tests run as root, which no mode stops.
	folder := filepath.Dir(hidden)
	if folder == filepath.Dir(shown) {
		t.Fatal("the two originals share a folder")
	}
	if err := os.Rename(folder, folder+".away"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(folder, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	wantStatus(t, anna.json(http.MethodPost, "/api/v1/photos/purge", ids(first)), http.StatusInternalServerError)
	if _, err := os.Stat(shown); err != nil {
		t.Errorf("the first original is gone: %v", err)
	}
	for _, id := range []int64{first, second} {
		if photo, err := e.queries.GetPhoto(context.Background(), id); err != nil || photo.PurgedAt != nil {
			t.Errorf("photo %d was purged: %v", id, err)
		}
	}

	if err := os.Remove(folder); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(folder+".away", folder); err != nil {
		t.Fatal(err)
	}
	wantStatus(t, anna.json(http.MethodPost, "/api/v1/photos/purge", ids(first)), http.StatusNoContent)
	for _, file := range []string{shown, hidden} {
		if _, err := os.Stat(file); !os.IsNotExist(err) {
			t.Errorf("%s is still there: %v", file, err)
		}
	}
	if left, _ := filepath.Glob(filepath.Join(e.layout.TempDir(), "purge-*")); len(left) != 0 {
		t.Errorf("left aside: %v", left)
	}
}

func TestEmptyTrash(t *testing.T) {
	e := setup(t)
	e.addUser("anna", auth.RoleUser)
	e.addUser("boris", auth.RoleUser)
	anna, boris := e.loggedIn("anna"), e.loggedIn("boris")

	kept := anna.addPhoto("landscape.jpg")
	first, second := anna.addPhoto("landscape.png"), anna.addPhoto("landscape.webp")
	wantStatus(t, anna.json(http.MethodPost, "/api/v1/photos/trash", ids(first, second)), http.StatusNoContent)
	other := boris.addPhoto("landscape.png")
	for _, id := range []int64{kept, first, second, other} {
		markReady(t, e, id)
	}
	wantStatus(t, boris.json(http.MethodPost, "/api/v1/photos/trash", ids(other)), http.StatusNoContent)

	wantStatus(t, anna.json(http.MethodPost, "/api/v1/photos/trash/empty", nil), http.StatusNoContent)

	wantIDs(t, anna.photoIDs("/api/v1/photos/trash"))
	wantIDs(t, anna.photoIDs("/api/v1/photos"), kept)
	wantIDs(t, boris.photoIDs("/api/v1/photos/trash"), other)
}

func TestUploadRestoresFromTrash(t *testing.T) {
	e := setup(t)
	e.addUser("anna", auth.RoleUser)
	anna := e.loggedIn("anna")

	id := anna.addPhoto("landscape.jpg")
	markReady(t, e, id)
	album := decode[albumJSON](t, anna.json(http.MethodPost, "/api/v1/albums", map[string]string{"name": "Trip"}))
	wantStatus(t, anna.json(http.MethodPost, "/api/v1/albums/"+itoa(album.ID)+"/photos", ids(id)), http.StatusNoContent)
	wantStatus(t, anna.json(http.MethodPost, "/api/v1/photos/trash", ids(id)), http.StatusNoContent)

	type result struct {
		Photo     photoJSON `json:"photo"`
		Duplicate bool      `json:"duplicate"`
		Restored  bool      `json:"restored"`
	}
	res := anna.upload("landscape.jpg")
	wantStatus(t, res, http.StatusOK)
	first := decode[result](t, res)
	if first.Photo.ID != id || !first.Duplicate || !first.Restored || first.Photo.DeletedAt != nil {
		t.Errorf("upload = %+v", first)
	}
	wantIDs(t, anna.photoIDs("/api/v1/photos/trash"))
	wantIDs(t, anna.photoIDs("/api/v1/photos?album="+itoa(album.ID)), id)

	if again := decode[result](t, anna.upload("landscape.jpg")); again.Restored {
		t.Errorf("a duplicate outside the trash was reported as restored: %+v", again)
	}
}

func TestUploadIntoAlbum(t *testing.T) {
	e := setup(t)
	e.addUser("anna", auth.RoleUser)
	e.addUser("boris", auth.RoleUser)
	anna, boris := e.loggedIn("anna"), e.loggedIn("boris")

	landscape, err := os.ReadFile(filepath.Join("..", "media", "testdata", "landscape.jpg"))
	if err != nil {
		t.Fatal(err)
	}
	trip := anna.newAlbum(t, "Trip")
	into := "/api/v1/photos?album=" + itoa(trip)

	res := anna.uploadTo(into, "landscape.jpg", landscape)
	wantStatus(t, res, http.StatusCreated)
	id := decode[uploadResult](t, res).Photo.ID
	// Lists and the album's count leave a photo out until it is processed.
	photoCount := func() int64 {
		t.Helper()
		return decode[albumJSON](t, anna.get("/api/v1/albums/"+itoa(trip))).PhotoCount
	}
	wantIDs(t, anna.photoIDs("/api/v1/photos?album="+itoa(trip)))
	if got := photoCount(); got != 0 {
		t.Errorf("an album with a photo being processed counts %d", got)
	}
	markReady(t, e, id)
	wantIDs(t, anna.photoIDs("/api/v1/photos?album="+itoa(trip)), id)
	if got := photoCount(); got != 1 {
		t.Errorf("an album with a processed photo counts %d", got)
	}

	// A photo the library already has goes into the album too.
	other := anna.newAlbum(t, "Other")
	res = anna.uploadTo("/api/v1/photos?album="+itoa(other), "landscape.jpg", landscape)
	wantStatus(t, res, http.StatusOK)
	wantIDs(t, anna.photoIDs("/api/v1/photos?album="+itoa(other)), id)

	// Someone else's album, or one that does not exist, refuses the upload
	// before a photo is made of it.
	wantStatus(t, boris.uploadTo(into, "landscape.jpg", landscape), http.StatusNotFound)
	wantStatus(t, boris.uploadTo("/api/v1/photos?album=x", "landscape.jpg", landscape), http.StatusNotFound)
	wantIDs(t, boris.photoIDs("/api/v1/photos"))
	wantIDs(t, anna.photoIDs("/api/v1/photos?album="+itoa(trip)), id)
}

func TestAlbums(t *testing.T) {
	e := setup(t)
	e.addUser("anna", auth.RoleUser)
	e.addUser("boris", auth.RoleUser)
	anna, boris := e.loggedIn("anna"), e.loggedIn("boris")

	older, newer := anna.addPhoto("landscape.jpg"), anna.addPhoto("landscape.png")
	markReady(t, e, older)
	markReady(t, e, newer)
	outside := anna.addPhoto("landscape.webp")
	markReady(t, e, outside)
	foreign := boris.addPhoto("large.jpg")

	wantStatus(t, anna.json(http.MethodPost, "/api/v1/albums", map[string]string{"name": "  "}), http.StatusBadRequest)
	res := anna.json(http.MethodPost, "/api/v1/albums", map[string]string{"name": " Trip "})
	wantStatus(t, res, http.StatusCreated)
	album := decode[albumJSON](t, res)
	if album.Name != "Trip" || album.PhotoCount != 0 || album.CoverPhotoID != nil {
		t.Errorf("new album = %+v", album)
	}
	path := "/api/v1/albums/" + itoa(album.ID)

	get := func() albumJSON {
		t.Helper()
		return decode[albumJSON](t, anna.get(path))
	}
	wantCover := func(id int64, chosen bool) {
		t.Helper()
		got := get()
		if got.CoverPhotoID == nil || *got.CoverPhotoID != id || got.CoverChosen != chosen {
			t.Errorf("album = %+v, want cover %d, chosen %v", got, id, chosen)
		}
		// The cover's address carries its preview version, which does not start at zero: after a
		// database is emptied, ids repeat and browsers keep previews for a year.
		if photo := decode[photoJSON](t, anna.get("/api/v1/photos/"+itoa(id))); photo.PreviewVersion == 0 || got.CoverVersion != photo.PreviewVersion {
			t.Errorf("cover version = %d, preview version of the photo = %d", got.CoverVersion, photo.PreviewVersion)
		}
	}
	setCover := func(id any) *http.Response {
		t.Helper()
		return anna.json(http.MethodPut, path+"/cover", map[string]any{"photoId": id})
	}

	t.Run("other users do not see it", func(t *testing.T) {
		wantStatus(t, boris.get(path), http.StatusNotFound)
		wantStatus(t, boris.get("/api/v1/photos?album="+itoa(album.ID)), http.StatusNotFound)
		wantStatus(t, boris.json(http.MethodPatch, path, map[string]string{"name": "Mine"}), http.StatusNotFound)
		wantStatus(t, boris.json(http.MethodDelete, path, nil), http.StatusNotFound)
		wantStatus(t, boris.json(http.MethodPost, path+"/photos", ids(foreign)), http.StatusNotFound)
		wantStatus(t, boris.json(http.MethodPost, path+"/photos/remove", ids(older)), http.StatusNotFound)
		wantStatus(t, boris.json(http.MethodPut, path+"/cover", map[string]any{"photoId": nil}), http.StatusNotFound)
		if albums := decode[[]albumJSON](t, boris.get("/api/v1/albums")); len(albums) != 0 {
			t.Errorf("albums = %+v", albums)
		}
	})

	t.Run("photos", func(t *testing.T) {
		wantStatus(t, anna.json(http.MethodPost, path+"/photos", ids(older, newer, older, foreign)), http.StatusNoContent)
		wantIDs(t, anna.photoIDs("/api/v1/photos?album="+itoa(album.ID)), newer, older) // The foreign photo is ignored.
		if got := get(); got.PhotoCount != 2 {
			t.Errorf("photo count = %d", got.PhotoCount)
		}
	})

	t.Run("cover", func(t *testing.T) {
		wantCover(newer, false)

		wantStatus(t, setCover(outside), http.StatusNotFound)
		wantStatus(t, setCover(foreign), http.StatusNotFound)
		wantStatus(t, setCover(older), http.StatusOK)
		wantCover(older, true)

		// A chosen cover in the trash gives way to the automatic one, and returns with the photo.
		wantStatus(t, anna.json(http.MethodPost, "/api/v1/photos/trash", ids(older)), http.StatusNoContent)
		wantCover(newer, false)
		if got := get(); got.PhotoCount != 1 {
			t.Errorf("photo count with a photo in the trash = %d", got.PhotoCount)
		}
		wantStatus(t, setCover(older), http.StatusNotFound)
		wantStatus(t, anna.json(http.MethodPost, "/api/v1/photos/restore", ids(older)), http.StatusNoContent)
		wantCover(older, true)

		wantStatus(t, setCover(nil), http.StatusOK)
		wantCover(newer, false)
	})

	t.Run("a purged cover is forgotten", func(t *testing.T) {
		wantStatus(t, setCover(older), http.StatusOK)
		wantStatus(t, anna.json(http.MethodPost, "/api/v1/photos/trash", ids(older)), http.StatusNoContent)
		wantStatus(t, anna.json(http.MethodPost, "/api/v1/photos/purge", ids(older)), http.StatusNoContent)
		wantCover(newer, false)
		wantIDs(t, anna.photoIDs("/api/v1/photos?album="+itoa(album.ID)), newer)
	})

	t.Run("remove and delete keep the photos", func(t *testing.T) {
		wantStatus(t, anna.json(http.MethodPatch, path, map[string]string{"name": "Summer"}), http.StatusOK)
		if got := get(); got.Name != "Summer" {
			t.Errorf("name = %q", got.Name)
		}

		wantStatus(t, anna.json(http.MethodPost, path+"/photos/remove", ids(newer)), http.StatusNoContent)
		wantIDs(t, anna.photoIDs("/api/v1/photos?album="+itoa(album.ID)))
		if got := get(); got.CoverPhotoID != nil {
			t.Errorf("an empty album has a cover: %+v", got)
		}

		wantStatus(t, anna.json(http.MethodPost, path+"/photos", ids(newer)), http.StatusNoContent)
		wantStatus(t, anna.json(http.MethodDelete, path, nil), http.StatusNoContent)
		wantStatus(t, anna.get(path), http.StatusNotFound)
		wantIDs(t, anna.photoIDs("/api/v1/photos"), outside, newer)
	})
}

func TestTags(t *testing.T) {
	e := setup(t)
	e.addUser("anna", auth.RoleUser)
	e.addUser("boris", auth.RoleUser)
	anna, boris := e.loggedIn("anna"), e.loggedIn("boris")

	first, second, third := anna.addPhoto("landscape.jpg"), anna.addPhoto("landscape.png"), anna.addPhoto("landscape.webp")
	foreign := boris.addPhoto("large.jpg")
	for _, id := range []int64{first, second, third, foreign} {
		markReady(t, e, id)
	}

	create := func(b *browser, name string, status int) int64 {
		t.Helper()
		res := b.json(http.MethodPost, "/api/v1/tags", map[string]string{"name": name})
		wantStatus(t, res, status)
		return decode[tagRefJSON](t, res).ID
	}
	sea := create(anna, "Sea", http.StatusCreated)
	if same := create(anna, "sea", http.StatusOK); same != sea {
		t.Errorf("creating a tag again gave id %d, want %d", same, sea)
	}
	city := create(anna, "City", http.StatusCreated)
	unused := create(anna, "Unused", http.StatusCreated)
	bTag := create(boris, "Sea", http.StatusCreated)
	wantStatus(t, anna.json(http.MethodPost, "/api/v1/tags", map[string]string{"name": ""}), http.StatusBadRequest)

	change := func(b *browser, body map[string][]int64) {
		t.Helper()
		wantStatus(t, b.json(http.MethodPost, "/api/v1/photos/tags", body), http.StatusNoContent)
	}
	change(anna, map[string][]int64{"ids": {first, second, foreign}, "add": {sea, bTag}})
	change(anna, map[string][]int64{"ids": {second, third}, "add": {city}})

	t.Run("another user's photos and tags are out of reach", func(t *testing.T) {
		change(boris, map[string][]int64{"ids": {first}, "add": {bTag}, "remove": {sea}})
		wantIDs(t, boris.photoIDs("/api/v1/photos?tag="+itoa(bTag)))
		wantIDs(t, anna.photoIDs("/api/v1/photos?tag="+itoa(sea)), second, first)
		wantStatus(t, boris.get("/api/v1/photos/"+itoa(first)+"/tags"), http.StatusNotFound)
		wantStatus(t, boris.json(http.MethodPatch, "/api/v1/tags/"+itoa(sea), map[string]string{"name": "Mine"}), http.StatusNotFound)
		wantStatus(t, boris.json(http.MethodDelete, "/api/v1/tags/"+itoa(sea), nil), http.StatusNotFound)
	})

	t.Run("several tags match any of them", func(t *testing.T) {
		wantIDs(t, anna.photoIDs("/api/v1/photos?tag="+itoa(sea)), second, first)
		wantIDs(t, anna.photoIDs("/api/v1/photos?tag="+itoa(sea)+"&tag="+itoa(city)), third, second, first)
		wantIDs(t, anna.photoIDs("/api/v1/photos?tag="+itoa(unused)))
		wantStatus(t, anna.get("/api/v1/photos?tag=nonsense"), http.StatusBadRequest)
	})

	t.Run("listing", func(t *testing.T) {
		tags := decode[[]tagJSON](t, anna.get("/api/v1/tags"))
		want := []tagJSON{{city, "City", 2}, {sea, "Sea", 2}, {unused, "Unused", 0}}
		if len(tags) != len(want) {
			t.Fatalf("tags = %+v", tags)
		}
		for i := range want {
			if tags[i] != want[i] {
				t.Errorf("tags[%d] = %+v, want %+v", i, tags[i], want[i])
			}
		}
		onPhoto := decode[[]tagRefJSON](t, anna.get("/api/v1/photos/"+itoa(second)+"/tags"))
		if len(onPhoto) != 2 || onPhoto[0].ID != city || onPhoto[1].ID != sea {
			t.Errorf("tags of the photo = %+v", onPhoto)
		}
	})

	t.Run("photos in the trash are not counted", func(t *testing.T) {
		wantStatus(t, anna.json(http.MethodPost, "/api/v1/photos/trash", ids(third)), http.StatusNoContent)
		wantIDs(t, anna.photoIDs("/api/v1/photos?tag="+itoa(city)), second)
		tags := decode[[]tagJSON](t, anna.get("/api/v1/tags"))
		if tags[0].PhotoCount != 1 {
			t.Errorf("tags = %+v", tags)
		}
		wantStatus(t, anna.json(http.MethodPost, "/api/v1/photos/restore", ids(third)), http.StatusNoContent)
	})

	t.Run("remove, rename, delete", func(t *testing.T) {
		change(anna, map[string][]int64{"ids": {first}, "remove": {sea}})
		wantIDs(t, anna.photoIDs("/api/v1/photos?tag="+itoa(sea)), second)

		wantStatus(t, anna.json(http.MethodPatch, "/api/v1/tags/"+itoa(city), map[string]string{"name": "SEA"}), http.StatusConflict)
		wantStatus(t, anna.json(http.MethodPatch, "/api/v1/tags/"+itoa(city), map[string]string{"name": "Town"}), http.StatusOK)
		wantStatus(t, anna.json(http.MethodPatch, "/api/v1/tags/"+itoa(sea), map[string]string{"name": "SEA"}), http.StatusOK)

		wantStatus(t, anna.json(http.MethodDelete, "/api/v1/tags/"+itoa(city), nil), http.StatusNoContent)
		wantIDs(t, anna.photoIDs("/api/v1/photos?tag="+itoa(city)))
		wantIDs(t, anna.photoIDs("/api/v1/photos"), third, second, first)
	})
}

func TestDateFilter(t *testing.T) {
	e := setup(t)
	e.addUser("anna", auth.RoleUser)
	anna := e.loggedIn("anna")
	id := anna.addPhoto("landscape.jpg")
	markReady(t, e, id)

	stamp := func(d time.Duration) string { return time.Now().UTC().Add(d).Format(time.RFC3339) }
	wantIDs(t, anna.photoIDs("/api/v1/photos?from="+stamp(-time.Hour)+"&to="+stamp(time.Hour)), id)
	wantIDs(t, anna.photoIDs("/api/v1/photos?from="+stamp(time.Hour)))
	wantIDs(t, anna.photoIDs("/api/v1/photos?to="+stamp(-time.Hour)))
	wantStatus(t, anna.get("/api/v1/photos?from=yesterday"), http.StatusBadRequest)
}

func TestDisabledUser(t *testing.T) {
	e := setup(t)
	e.addUser("root", auth.RoleAdmin)
	e.addUser("anna", auth.RoleUser)
	e.addUser("boris", auth.RoleUser)
	admin, anna, boris := e.loggedIn("root"), e.loggedIn("anna"), e.loggedIn("boris")
	id := boris.addPhoto("landscape.jpg")
	markReady(t, e, id)
	ctx := context.Background()
	photo, err := e.queries.GetPhoto(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	original := e.layout.Original(photo.OwnerID, photo.Sha256, photo.Mime)
	if _, err := e.pool.Exec(ctx, "UPDATE photos SET visibility = 'all' WHERE id = $1", id); err != nil {
		t.Fatal(err)
	}
	const list = "/api/v1/photos?withShared=true"
	wantIDs(t, anna.photoIDs(list), id)
	album := boris.newAlbum(t, "Trip", id)
	shareAlbum(t, boris, album, map[string]any{"visibility": "all"})
	albumPath := "/api/v1/albums/" + itoa(album)
	wantStatus(t, anna.get(albumPath), http.StatusOK)
	wantStatus(t, anna.get("/api/v1/photos/"+itoa(id)), http.StatusOK)

	path := "/api/v1/users/" + itoa(photo.OwnerID)
	confirm := map[string]any{"login": "boris"}
	wantStatus(t, admin.json(http.MethodPost, path+"/purge-photos", confirm), http.StatusConflict)
	wantStatus(t, admin.json(http.MethodPatch, path, map[string]any{"disabled": true}), http.StatusOK)
	wantIDs(t, anna.photoIDs(list))
	wantStatus(t, anna.get(albumPath), http.StatusNotFound)
	// Nor does the photo open by its address.
	wantStatus(t, anna.get("/api/v1/photos/"+itoa(id)), http.StatusNotFound)
	wantStatus(t, anna.get("/api/v1/photos/"+itoa(id)+"/previews/grid"), http.StatusNotFound)
	// The administrator still has the photos, under their owner.
	wantIDs(t, admin.photoIDs("/api/v1/photos/all?owner="+itoa(photo.OwnerID)), id)

	wantStatus(t, anna.json(http.MethodPost, path+"/purge-photos", confirm), http.StatusForbidden)
	wantStatus(t, admin.json(http.MethodPost, path+"/purge-photos", map[string]any{"login": "anna"}), http.StatusBadRequest)
	if _, err := os.Stat(original); err != nil {
		t.Fatalf("purged without the confirmation: %v", err)
	}
	wantStatus(t, admin.json(http.MethodPost, path+"/purge-photos", confirm), http.StatusNoContent)
	if _, err := os.Stat(original); !os.IsNotExist(err) {
		t.Errorf("the original is still there: %v", err)
	}
	if purged, err := e.queries.GetPhoto(ctx, id); err != nil || purged.PurgedAt == nil {
		t.Errorf("not purged: %v", err)
	}
}
