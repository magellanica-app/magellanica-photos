package api

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/magellanica-app/magellanica-photos/backend/internal/auth"
	"github.com/magellanica-app/magellanica-photos/backend/internal/store"
)

// The date a phone sends dates a file that has none of its own.
func TestDeviceSentDate(t *testing.T) {
	e := setup(t)
	e.addUser("anna", auth.RoleUser)
	anna := e.loggedIn("anna")
	iphone := pairPhone(t, e, anna, "iPhone")
	read := func(fixture string) []byte {
		data, err := os.ReadFile(filepath.Join("..", "media", "testdata", fixture))
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	sent := time.Date(2019, 3, 4, 5, 6, 7, 0, time.UTC)
	const query = "&takenAt=2019-03-04T08:06:07%2B03:00"
	upload := func(path string, data []byte, status int) int64 {
		t.Helper()
		res := iphone.put("/api/v1/device/files?"+path, data)
		wantStatus(t, res, status)
		return decode[struct {
			Photo photoJSON `json:"photo"`
		}](t, res).Photo.ID
	}
	// What processing does, with the date it read from the file, if any.
	process := func(id int64, own *time.Time) {
		t.Helper()
		format := "webp"
		err := e.queries.MarkPhotoReady(context.Background(), store.MarkPhotoReadyParams{ID: id, PreviewFormat: &format, TakenAt: own})
		if err != nil {
			t.Fatal(err)
		}
	}
	wantDate := func(id int64, want *time.Time) {
		t.Helper()
		var takenAt *time.Time
		var sortAt, createdAt time.Time
		err := e.pool.QueryRow(context.Background(), "SELECT taken_at, sort_at, created_at FROM photos WHERE id = $1", id).
			Scan(&takenAt, &sortAt, &createdAt)
		if err != nil {
			t.Fatal(err)
		}
		if want == nil {
			if takenAt != nil || !sortAt.Equal(createdAt) {
				t.Errorf("taken at %v, sorted at %v, want no date", takenAt, sortAt)
			}
			return
		}
		if takenAt == nil || !takenAt.Equal(*want) || !sortAt.Equal(*want) {
			t.Errorf("taken at %v, sorted at %v, want %v", takenAt, sortAt, *want)
		}
	}

	wantStatus(t, iphone.put("/api/v1/device/files?name=a.png&takenAt=yesterday", read("landscape.png")), http.StatusBadRequest)

	undated := upload("name=a.png"+query, read("landscape.png"), http.StatusCreated)
	process(undated, nil)
	wantDate(undated, &sent)
	// Processing again, as a new set of previews does, keeps it.
	process(undated, nil)
	wantDate(undated, &sent)

	own := time.Date(2001, 1, 1, 0, 0, 0, 0, time.UTC)
	dated := upload("name=b.jpg"+query, read("landscape.jpg"), http.StatusCreated)
	process(dated, &own)
	wantDate(dated, &own)

	// A file sent before without a date gets it from a later upload.
	late := upload("name=c.heic", read("landscape.heic"), http.StatusCreated)
	process(late, nil)
	wantDate(late, nil)
	upload("name=c.heic"+query, read("landscape.heic"), http.StatusOK)
	wantDate(late, &sent)

	// A time that cannot be right is left out, and the photo is stored all the same.
	wrong := upload("name=e.jpg&takenAt=2999-01-01T00:00:00Z", append(read("landscape.jpg"), 0), http.StatusCreated)
	process(wrong, nil)
	wantDate(wrong, nil)

	// A permanent deletion forgets the date.
	wantStatus(t, anna.json(http.MethodPost, "/api/v1/photos/trash", ids(undated)), http.StatusNoContent)
	wantStatus(t, anna.json(http.MethodPost, "/api/v1/photos/purge", ids(undated)), http.StatusNoContent)
	var kept *time.Time
	if err := e.pool.QueryRow(context.Background(), "SELECT sent_taken_at FROM photos WHERE id = $1", undated).Scan(&kept); err != nil || kept != nil {
		t.Errorf("sent date of a purged photo = %v, err = %v", kept, err)
	}

	// A file sent in pieces carries the date when it is finished.
	data := read("landscape.heic")
	data = append(data, 0) // another file than the one above
	location := iphone.newUpload(len(data))
	wantStatus(t, iphone.patch(location, 0, data), http.StatusNoContent)
	sum := sha256.Sum256(data)
	res := iphone.json(http.MethodPost, location+"/finish", map[string]any{
		"name": "d.heic", "sha256": hex.EncodeToString(sum[:]), "takenAt": "2019-03-04T05:06:07Z",
	})
	wantStatus(t, res, http.StatusCreated)
	pieces := decode[struct {
		Photo photoJSON `json:"photo"`
	}](t, res).Photo.ID
	process(pieces, nil)
	wantDate(pieces, &sent)
}
