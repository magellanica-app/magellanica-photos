package api

import (
	"context"
	"net/http"
	"net/url"
	"os"
	"strings"
	"testing"
)

func TestNameFilterAndAddedOrder(t *testing.T) {
	s := setupSharing(t)
	data, err := os.ReadFile("../media/testdata/landscape.jpg")
	if err != nil {
		t.Fatal(err)
	}
	add := func(name, takenAt string) int64 {
		// Bytes after the end of a JPEG make each upload a photo of its own.
		res := s.anna.uploadBytes(name, append(append([]byte{}, data...), name...))
		wantStatus(t, res, http.StatusCreated)
		id := decode[uploadResult](t, res).Photo.ID
		markReady(t, s.e, id)
		if _, err := s.e.pool.Exec(context.Background(), "UPDATE photos SET sort_at = $2 WHERE id = $1", id, takenAt); err != nil {
			t.Fatal(err)
		}
		return id
	}
	// Added in this order, taken in another.
	first := add("IMG_0026.jpg", "2024-05-01T12:00:00Z")
	second := add("IMGX0026.jpg", "2020-01-01T12:00:00Z")
	third := add("100%.jpg", "2022-01-01T12:00:00Z")
	named := func(name string) string { return "/api/v1/photos?name=" + url.QueryEscape(name) }

	t.Run("matches a part of the name literally and without case", func(t *testing.T) {
		wantIDs(t, s.anna.photoIDs(named("img_00")), first)
		wantIDs(t, s.anna.photoIDs(named("0026")), first, second)
		wantIDs(t, s.anna.photoIDs(named("%")), third)
		wantIDs(t, s.anna.photoIDs(named(`\`)))
		wantStatus(t, s.anna.get(named(strings.Repeat("a", maxNameFilter+1))), http.StatusBadRequest)
		wantStatus(t, s.anna.get(named("a\x00")), http.StatusBadRequest)
	})

	t.Run("counts months with the name", func(t *testing.T) {
		wantMonths(t, s.anna.months("/api/v1/photos/months?tz=UTC&name=img_"), monthJSON{"2024-05", 1})
	})

	t.Run("counts cameras, lenses and types with the name", func(t *testing.T) {
		for _, id := range []int64{first, second} {
			_, err := s.e.pool.Exec(context.Background(), `UPDATE photos SET exif = '{"Model":"Cam","LensModel":"Lens"}' WHERE id = $1`, id)
			if err != nil {
				t.Fatal(err)
			}
		}
		got := decode[struct {
			Cameras []nameCountJSON `json:"cameras"`
			Lenses  []nameCountJSON `json:"lenses"`
			Kinds   []nameCountJSON `json:"kinds"`
		}](t, s.anna.get("/api/v1/photos/cameras?name=img_"))
		for what, list := range map[string][]nameCountJSON{"cameras": got.Cameras, "lenses": got.Lenses, "kinds": got.Kinds} {
			if len(list) != 1 || list[0].Count != 1 {
				t.Errorf("%s = %+v, want one photo", what, list)
			}
		}
	})

	t.Run("orders by when photos were added, across pages", func(t *testing.T) {
		wantIDs(t, s.anna.photoIDs("/api/v1/photos"), first, third, second)
		wantIDs(t, s.anna.photoIDs("/api/v1/photos?sort=added"), third, second, first)
		var got []int64
		cursor := ""
		for range 3 {
			res := s.anna.get("/api/v1/photos?sort=added&limit=1&cursor=" + cursor)
			wantStatus(t, res, http.StatusOK)
			page := decode[struct {
				Items      []photoJSON `json:"items"`
				NextCursor *string     `json:"nextCursor"`
			}](t, res)
			if len(page.Items) != 1 || page.NextCursor == nil {
				t.Fatalf("page = %+v", page)
			}
			got = append(got, page.Items[0].ID)
			cursor = *page.NextCursor
		}
		wantIDs(t, got, third, second, first)
		wantStatus(t, s.anna.get("/api/v1/photos?sort=size"), http.StatusBadRequest)
	})

	t.Run("a hidden file finds the photo it is under", func(t *testing.T) {
		if _, err := s.e.pool.Exec(context.Background(), "INSERT INTO photo_links (shown_id, hidden_id, kind) VALUES ($1, $2, 'raw')", first, third); err != nil {
			t.Fatal(err)
		}
		wantIDs(t, s.anna.photoIDs(named("100%")), first)
	})

	t.Run("another user's photos stay out", func(t *testing.T) {
		wantIDs(t, s.boris.photoIDs(named("0026")))
	})
}
