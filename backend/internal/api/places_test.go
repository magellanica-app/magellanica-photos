package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/magellanica-app/magellanica-photos/backend/internal/places"
	"github.com/magellanica-app/magellanica-photos/backend/internal/places/placestest"
)

type placedJSON struct {
	Location *struct {
		Latitude float64      `json:"latitude"`
		Place    *places.Name `json:"place"`
	} `json:"location"`
}

func TestPlaces(t *testing.T) {
	s := setupSharing(t)
	ctx := context.Background()
	setLocations := func(show bool) {
		wantStatus(t, s.root.json(http.MethodPut, "/api/v1/settings/metadata", map[string]any{"showLocation": show}), http.StatusOK)
	}
	setLocations(true)
	photo := s.anna.addPhoto("landscape.jpg")
	withExif(t, s.e, photo, `{"GPSLatitude":55.57,"GPSLongitude":37.58}`)
	placeOf := func() *places.Name {
		t.Helper()
		res := s.anna.get("/api/v1/photos/" + itoa(photo))
		wantStatus(t, res, http.StatusOK)
		got := decode[placedJSON](t, res)
		if got.Location == nil {
			return nil
		}
		return got.Location.Place
	}
	assign := func() int {
		t.Helper()
		n, err := places.Assign(ctx, s.e.pool)
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	load := func() {
		t.Helper()
		n, err := places.Load(ctx, s.e.pool, placestest.Dir(t), Languages())
		if err != nil {
			t.Fatal(err)
		}
		if n != 3 {
			t.Fatalf("loaded %d places, want 3 without the abandoned one", n)
		}
	}
	language := func(code string) {
		t.Helper()
		wantStatus(t, s.anna.json(http.MethodPatch, "/api/v1/me", map[string]string{"language": code}), http.StatusOK)
	}

	if n := assign(); n != 0 || placeOf() != nil {
		t.Fatalf("before places are loaded: %d assigned, place %+v", n, placeOf())
	}
	load()
	if n := assign(); n != 1 {
		t.Fatalf("assigned %d photos, want 1", n)
	}
	if n := assign(); n != 0 {
		t.Fatalf("assigned %d photos again", n)
	}

	// A city that is its own region is named once.
	for code, want := range map[string]places.Name{
		"ru": {District: "Аннино", City: "Москва", Country: "RU"},
		"en": {District: "Annino", City: "Moscow", Country: "RU"},
		"zh": {District: "Annino", City: "莫斯科", Country: "RU"},
		"pt": {District: "Annino", City: "Moscou", Country: "RU"},
	} {
		language(code)
		if got := placeOf(); got == nil || *got != want {
			t.Errorf("%s: place = %+v, want %+v", code, got, want)
		}
	}

	// The automatic language follows the browser.
	language("auto")
	req, err := http.NewRequest(http.MethodGet, s.e.server.URL+"/api/v1/photos", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Accept-Language", "nl, ru-RU;q=0.8")
	res := s.anna.do(req)
	wantStatus(t, res, http.StatusOK)
	list := decode[struct{ Items []placedJSON }](t, res)
	if len(list.Items) != 1 || list.Items[0].Location.Place == nil || list.Items[0].Location.Place.City != "Москва" {
		t.Errorf("the list = %+v", list.Items)
	}

	setLocations(false)
	if got := placeOf(); got != nil {
		t.Errorf("a hidden location has the place %+v", got)
	}
	setLocations(true)

	// A moved photo loses its old name at once and gets a new one.
	withExif(t, s.e, photo, `{"GPSLatitude":59.94,"GPSLongitude":30.31}`)
	if got := placeOf(); got != nil {
		t.Errorf("a moved photo keeps %+v", got)
	}
	if n := assign(); n != 1 {
		t.Fatalf("assigned %d moved photos, want 1", n)
	}
	language("ru")
	want := places.Name{City: "Санкт-Петербург", Country: "RU"}
	if got := placeOf(); got == nil || *got != want {
		t.Errorf("place = %+v, want %+v", got, want)
	}

	// Loading again chooses the places again.
	load()
	if n := assign(); n != 1 {
		t.Errorf("after a new load assigned %d photos, want 1", n)
	}
}

func TestPlacesLoad(t *testing.T) {
	s := setupSharing(t)
	ctx := context.Background()
	state := func() places.State {
		t.Helper()
		res := s.root.get("/api/v1/settings/places")
		wantStatus(t, res, http.StatusOK)
		return decode[places.State](t, res)
	}
	wantStatus(t, s.anna.get("/api/v1/settings/places"), http.StatusForbidden)
	wantStatus(t, s.anna.json(http.MethodPost, "/api/v1/settings/places/load", nil), http.StatusForbidden)
	if got := state(); got.Places != 0 || got.LoadedAt != nil || got.Loading || got.Error != nil {
		t.Fatalf("at first = %+v", got)
	}

	// Asking twice queues one load.
	for range 2 {
		wantStatus(t, s.root.json(http.MethodPost, "/api/v1/settings/places/load", nil), http.StatusAccepted)
	}
	var queued int
	if err := s.e.pool.QueryRow(ctx, `SELECT count(*) FROM river_job WHERE kind = 'load_places'`).Scan(&queued); err != nil || queued != 1 {
		t.Fatalf("queued %d loads, %v", queued, err)
	}
	if !state().Loading {
		t.Error("a queued load is not shown")
	}
	if _, err := s.e.pool.Exec(ctx, `UPDATE river_job SET state = 'discarded', finalized_at = now(),
		errors = ARRAY['{"error":"no network"}'::jsonb] WHERE kind = 'load_places'`); err != nil {
		t.Fatal(err)
	}
	if got := state(); got.Loading || got.Error == nil || *got.Error != "no network" {
		t.Errorf("after a failure = %+v", got)
	}

	files := httptest.NewServer(http.FileServer(http.Dir(placestest.Dir(t))))
	defer files.Close()
	cache := t.TempDir()
	worker := places.LoadWorker{Fetcher: places.Fetcher{Pool: s.e.pool, CacheDir: cache, Languages: Languages(), Source: files.URL + "/"}}
	if err := worker.Work(ctx, nil); err != nil {
		t.Fatal(err)
	}
	if got := state(); got.Places != 3 || got.LoadedAt == nil || got.Error != nil {
		t.Errorf("after a load = %+v", got)
	}
	if left, err := os.ReadDir(cache); err != nil || len(left) != 0 {
		t.Errorf("files left in the cache: %v, %v", left, err)
	}
}
