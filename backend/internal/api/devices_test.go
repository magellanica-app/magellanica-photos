package api

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/magellanica-app/magellanica-photos/backend/internal/auth"
	"github.com/magellanica-app/magellanica-photos/backend/internal/ingest"
	"github.com/magellanica-app/magellanica-photos/backend/internal/store"
)

// phone is a client with no cookies, which sends a device token as a Bearer header.
type phone struct {
	e     *env
	token string
}

func (p phone) do(method, path string, body []byte, contentType string) *http.Response {
	p.e.t.Helper()
	req, err := http.NewRequest(method, p.e.server.URL+path, bytes.NewReader(body))
	if err != nil {
		p.e.t.Fatal(err)
	}
	if p.token != "" {
		req.Header.Set("Authorization", "Bearer "+p.token)
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		p.e.t.Fatal(err)
	}
	p.e.t.Cleanup(func() { res.Body.Close() })
	return res
}

func (p phone) get(path string) *http.Response { return p.do(http.MethodGet, path, nil, "") }

func (p phone) json(method, path string, body any) *http.Response {
	p.e.t.Helper()
	data, err := json.Marshal(body)
	if err != nil {
		p.e.t.Fatal(err)
	}
	return p.do(method, path, data, "application/json")
}

func (p phone) put(path string, data []byte) *http.Response {
	return p.do(http.MethodPut, path, data, "application/octet-stream")
}

type pairing struct {
	Code      string    `json:"code"`
	ExpiresAt time.Time `json:"expiresAt"`
	Addresses []string  `json:"addresses"`
	URI       string    `json:"uri"`
	QR        string    `json:"qr"`
}

func startPairing(t *testing.T, b *browser) pairing {
	t.Helper()
	res := b.json(http.MethodPost, "/api/v1/me/devices/pairing", map[string]string{"address": "https://photos.home:8443/some/page"})
	wantStatus(t, res, http.StatusCreated)
	return decode[pairing](t, res)
}

// pairPhone pairs a new phone through the whole flow and returns it.
func pairPhone(t *testing.T, e *env, b *browser, name string) phone {
	t.Helper()
	code := startPairing(t, b).Code
	res := phone{e: e}.json(http.MethodPost, "/api/v1/devices/pair", map[string]string{"code": code, "name": name, "platform": "iOS 18"})
	wantStatus(t, res, http.StatusCreated)
	token := decode[struct {
		Token string `json:"token"`
	}](t, res).Token
	if token == "" {
		t.Fatal("no token")
	}
	return phone{e, token}
}

func TestDevicePairing(t *testing.T) {
	e := setup(t)
	e.addUser("anna", auth.RoleUser)
	e.addUser("boris", auth.RoleUser)
	anna, boris := e.loggedIn("anna"), e.loggedIn("boris")
	anon := phone{e: e}

	// The QR needs an address a phone can reach.
	wantStatus(t, anna.json(http.MethodPost, "/api/v1/me/devices/pairing", map[string]string{"address": "ftp://x"}), http.StatusBadRequest)
	wantStatus(t, anon.json(http.MethodPost, "/api/v1/me/devices/pairing", map[string]string{"address": "https://x"}), http.StatusUnauthorized)

	res0 := anna.json(http.MethodPost, "/api/v1/me/devices/pairing", map[string]string{"address": "http://192.168.0.2:10303"})
	wantStatus(t, res0, http.StatusBadRequest)

	first := startPairing(t, anna)
	if len(first.Code) != 9 || first.Code[4] != '-' || !strings.HasPrefix(first.QR, "data:image/png;base64,") {
		t.Fatalf("pairing = %+v", first)
	}
	if len(first.Addresses) != 1 || first.Addresses[0] != "https://photos.home:8443" {
		t.Errorf("addresses = %v", first.Addresses)
	}
	uri, err := url.Parse(first.URI)
	if err != nil || uri.Scheme != "magellanica" || uri.Host != "pair" || uri.Query().Get("c") != first.Code || uri.Query().Get("u") != "https://photos.home:8443" {
		t.Errorf("uri = %q", first.URI)
	}
	if d := time.Until(first.ExpiresAt); d < 4*time.Minute || d > 5*time.Minute+time.Second {
		t.Errorf("the code lives %v", d)
	}

	// A new code replaces the old one.
	second := startPairing(t, anna)
	wantStatus(t, anon.json(http.MethodPost, "/api/v1/devices/pair", map[string]string{"code": first.Code, "name": "Old"}), http.StatusUnauthorized)

	// A name is required before the code is used up.
	wantStatus(t, anon.json(http.MethodPost, "/api/v1/devices/pair", map[string]string{"code": second.Code, "name": " "}), http.StatusBadRequest)

	// A code typed in capitals and without the dash works, once.
	typed := strings.ToUpper(strings.ReplaceAll(second.Code, "-", " "))
	res := anon.json(http.MethodPost, "/api/v1/devices/pair", map[string]string{"code": typed, "name": "Anna's iPhone", "platform": "iOS 18"})
	wantStatus(t, res, http.StatusCreated)
	paired := decode[struct {
		Token    string `json:"token"`
		DeviceID int64  `json:"deviceId"`
		Login    string `json:"login"`
	}](t, res)
	if paired.Login != "anna" || paired.Token == "" {
		t.Fatalf("paired = %+v", paired)
	}
	wantStatus(t, anon.json(http.MethodPost, "/api/v1/devices/pair", map[string]string{"code": second.Code, "name": "Again"}), http.StatusUnauthorized)

	// The token is not stored.
	var plain int
	if err := e.pool.QueryRow(context.Background(), `SELECT count(*) FROM app_passwords WHERE token_hash = $1`, []byte(paired.Token)).Scan(&plain); err != nil || plain != 0 {
		t.Errorf("the token is stored as it is: %d, %v", plain, err)
	}

	// It signs in as anna on the routes a phone may use, with no cookie.
	iphone := phone{e, paired.Token}
	res = iphone.get("/api/v1/me")
	wantStatus(t, res, http.StatusOK)
	if got := decode[struct {
		Login string `json:"login"`
	}](t, res); got.Login != "anna" {
		t.Errorf("login = %q", got.Login)
	}
	wantStatus(t, iphone.get("/api/v1/albums"), http.StatusOK)
	wantStatus(t, iphone.json(http.MethodPost, "/api/v1/albums", map[string]string{"name": "From phone"}), http.StatusCreated)

	// Nothing else: a stolen phone cannot change the account, share or delete for good.
	outside := []struct{ method, path string }{
		{http.MethodPatch, "/api/v1/photos/1"},
		{http.MethodPost, "/api/v1/photos/1/rotate"},
		{http.MethodPost, "/api/v1/photos/sharing"},
		{http.MethodDelete, "/api/v1/albums/1"},
		{http.MethodPost, "/api/v1/photos/restore"},
		{http.MethodPost, "/api/v1/photos/purge"},
		{http.MethodPost, "/api/v1/photos/purge/files"},
		{http.MethodPost, "/api/v1/photos/trash/empty"},
		{http.MethodPatch, "/api/v1/tags/1"},
		{http.MethodDelete, "/api/v1/tags/1"},
		{http.MethodPatch, "/api/v1/me"},
		{http.MethodPost, "/api/v1/me/password"},
		{http.MethodPost, "/api/v1/me/app-passwords"},
		{http.MethodGet, "/api/v1/me/devices"},
		{http.MethodPost, "/api/v1/me/devices/pairing"},
		{http.MethodDelete, "/api/v1/me/devices/" + itoa(paired.DeviceID)},
		{http.MethodGet, "/api/v1/users"},
	}
	for _, c := range outside {
		wantStatus(t, iphone.do(c.method, c.path, []byte("{}"), "application/json"), http.StatusUnauthorized)
	}
	// A wrong token is refused even where a cookie would have been accepted.
	wrong := phone{e, "nonsense"}
	wantStatus(t, wrong.get("/api/v1/me"), http.StatusUnauthorized)
	req, _ := http.NewRequest(http.MethodGet, e.server.URL+"/api/v1/me", nil)
	req.Header.Set("Authorization", "Bearer nonsense")
	if res, err := anna.client.Do(req); err != nil || res.StatusCode != http.StatusUnauthorized {
		t.Errorf("a wrong token with a good cookie: %v, %v", res, err)
	}

	// Devices are listed and revoked by their owner only, and use is recorded.
	res = anna.get("/api/v1/me/devices")
	wantStatus(t, res, http.StatusOK)
	listed := decode[[]deviceJSON](t, res)
	if len(listed) != 1 || listed[0].Name != "Anna's iPhone" || listed[0].Platform != "iOS 18" || listed[0].LastUsedAt == nil {
		t.Fatalf("listed = %+v", listed)
	}
	if got := decode[[]deviceJSON](t, boris.get("/api/v1/me/devices")); len(got) != 0 {
		t.Errorf("boris sees anna's devices: %v", got)
	}
	wantStatus(t, boris.json(http.MethodDelete, "/api/v1/me/devices/"+itoa(paired.DeviceID), nil), http.StatusNotFound)

	// A device is not a WebDAV password, nor the other way round, and neither shows in the other list.
	if _, err := e.queries.GetAppPasswordUser(context.Background(), auth.HashSessionToken(paired.Token)); err == nil {
		t.Error("a device token works over WebDAV")
	}
	if got := decode[[]map[string]any](t, anna.get("/api/v1/me/app-passwords")); len(got) != 0 {
		t.Errorf("a device is listed as an app password: %v", got)
	}
	appPassword := decode[struct {
		ID       int64  `json:"id"`
		Password string `json:"password"`
	}](t, anna.json(http.MethodPost, "/api/v1/me/app-passwords", map[string]string{"name": "Sync"}))
	wantStatus(t, phone{e, appPassword.Password}.get("/api/v1/me"), http.StatusUnauthorized)
	wantStatus(t, anna.json(http.MethodDelete, "/api/v1/me/app-passwords/"+itoa(paired.DeviceID), nil), http.StatusNotFound)
	wantStatus(t, anna.json(http.MethodDelete, "/api/v1/me/devices/"+itoa(appPassword.ID), nil), http.StatusNotFound)

	wantStatus(t, anna.json(http.MethodDelete, "/api/v1/me/devices/"+itoa(paired.DeviceID), nil), http.StatusNoContent)
	wantStatus(t, iphone.get("/api/v1/me"), http.StatusUnauthorized)
}

func TestDevicePairingExpiresAndStopsForDisabledUsers(t *testing.T) {
	e := setup(t)
	user := e.addUser("anna", auth.RoleUser)
	anna := e.loggedIn("anna")
	anon := phone{e: e}

	code := startPairing(t, anna).Code
	if _, err := e.pool.Exec(context.Background(), `UPDATE device_pairings SET expires_at = now() - interval '1 second'`); err != nil {
		t.Fatal(err)
	}
	wantStatus(t, anon.json(http.MethodPost, "/api/v1/devices/pair", map[string]string{"code": code, "name": "Late"}), http.StatusUnauthorized)

	iphone := pairPhone(t, e, anna, "iPhone")
	wantStatus(t, iphone.get("/api/v1/me"), http.StatusOK)
	if _, err := e.pool.Exec(context.Background(), `UPDATE users SET disabled = true WHERE id = $1`, user.ID); err != nil {
		t.Fatal(err)
	}
	wantStatus(t, iphone.get("/api/v1/me"), http.StatusUnauthorized)

	// A disabled user's code gives nothing either.
	if _, err := e.pool.Exec(context.Background(), `UPDATE users SET disabled = false WHERE id = $1`, user.ID); err != nil {
		t.Fatal(err)
	}
	code = startPairing(t, anna).Code
	if _, err := e.pool.Exec(context.Background(), `UPDATE users SET disabled = true WHERE id = $1`, user.ID); err != nil {
		t.Fatal(err)
	}
	wantStatus(t, anon.json(http.MethodPost, "/api/v1/devices/pair", map[string]string{"code": code, "name": "Late"}), http.StatusUnauthorized)
}

func TestDevicePairingLimits(t *testing.T) {
	e := setup(t)
	user := e.addUser("anna", auth.RoleUser)
	anna := e.loggedIn("anna")
	anon := phone{e: e}

	// At most 20 phones.
	for i := 0; i < maxDevices; i++ {
		_, hash, err := auth.NewSessionToken()
		if err != nil {
			t.Fatal(err)
		}
		if _, err := e.queries.CreateDevice(context.Background(), store.CreateDeviceParams{UserID: user.ID, Name: "d", TokenHash: hash}); err != nil {
			t.Fatal(err)
		}
	}
	code := startPairing(t, anna).Code
	wantStatus(t, anon.json(http.MethodPost, "/api/v1/devices/pair", map[string]string{"code": code, "name": "21st"}), http.StatusConflict)

	// Wrong codes are slowed down for the whole server, a right one included once the limit is hit.
	good := startPairing(t, anna).Code
	for i := 0; i < 5; i++ {
		wantStatus(t, anon.json(http.MethodPost, "/api/v1/devices/pair", map[string]string{"code": "0000-0000", "name": "Guess"}), http.StatusUnauthorized)
	}
	res := anon.json(http.MethodPost, "/api/v1/devices/pair", map[string]string{"code": good, "name": "Late"})
	wantStatus(t, res, http.StatusTooManyRequests)
	if res.Header.Get("Retry-After") == "" {
		t.Error("no Retry-After")
	}
	// Malformed codes count as wrong ones and never reach the database.
	wantStatus(t, anon.json(http.MethodPost, "/api/v1/devices/pair", map[string]string{"code": "short", "name": "x"}), http.StatusTooManyRequests)
}

func TestCheckPhotos(t *testing.T) {
	e := setup(t)
	e.addUser("anna", auth.RoleUser)
	e.addUser("boris", auth.RoleUser)
	anna, boris := e.loggedIn("anna"), e.loggedIn("boris")
	iphone := pairPhone(t, e, anna, "iPhone")

	hashOf := func(fixture string) string {
		data, err := os.ReadFile(filepath.Join("..", "media", "testdata", fixture))
		if err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256(data)
		return hex.EncodeToString(sum[:])
	}
	present := anna.addPhoto("landscape.jpg")
	trashed := anna.addPhoto("landscape.png")
	purged := anna.addPhoto("landscape.webp")
	boris.addPhoto("landscape.heic")
	_ = present
	wantStatus(t, anna.json(http.MethodPost, "/api/v1/photos/trash", ids(trashed, purged)), http.StatusNoContent)
	wantStatus(t, anna.json(http.MethodPost, "/api/v1/photos/purge", ids(purged)), http.StatusNoContent)

	unknown := strings.Repeat("ab", 32)
	asked := []string{hashOf("landscape.jpg"), hashOf("landscape.png"), hashOf("landscape.webp"), hashOf("landscape.heic"), unknown}
	res := iphone.json(http.MethodPost, "/api/v1/photos/check", map[string]any{"hashes": asked})
	wantStatus(t, res, http.StatusOK)
	got := decode[struct {
		Results []struct {
			Sha256 string `json:"sha256"`
			Status string `json:"status"`
		} `json:"results"`
	}](t, res).Results
	// The answer follows the order of the question. Boris's photo is not anna's.
	want := []string{"present", "trashed", "purged", "missing", "missing"}
	if len(got) != len(want) {
		t.Fatalf("results = %+v", got)
	}
	for i, w := range want {
		if got[i].Sha256 != asked[i] || got[i].Status != w {
			t.Errorf("result %d = %+v, want %s", i, got[i], w)
		}
	}

	wantStatus(t, iphone.json(http.MethodPost, "/api/v1/photos/check", map[string]any{"hashes": []string{}}), http.StatusBadRequest)
	wantStatus(t, iphone.json(http.MethodPost, "/api/v1/photos/check", map[string]any{"hashes": []string{"xyz"}}), http.StatusBadRequest)
	wantStatus(t, iphone.json(http.MethodPost, "/api/v1/photos/check", map[string]any{"hashes": make([]string, maxCheckHashes+1)}), http.StatusBadRequest)
	wantStatus(t, phone{e: e}.json(http.MethodPost, "/api/v1/photos/check", map[string]any{"hashes": asked}), http.StatusUnauthorized)
	// A browser asks the same.
	wantStatus(t, anna.json(http.MethodPost, "/api/v1/photos/check", map[string]any{"hashes": asked}), http.StatusOK)
}

func TestRepairManagedOriginal(t *testing.T) {
	var service *ingest.Service
	e := setupWith(t, func(deps *Deps) { service = deps.Ingest })
	owner := e.addUser("anna", auth.RoleUser)
	anna := e.loggedIn("anna")
	iphone := pairPhone(t, e, anna, "iPhone")
	data, err := os.ReadFile(filepath.Join("..", "media", "testdata", "landscape.jpg"))
	if err != nil {
		t.Fatal(err)
	}
	id := anna.addPhoto("landscape.jpg")
	sum := sha256.Sum256(data)
	path := e.layout.Original(owner.ID, sum[:], "image/jpeg")
	check := func(want string) {
		t.Helper()
		res := iphone.json(http.MethodPost, "/api/v1/photos/check", map[string]any{"hashes": []string{hex.EncodeToString(sum[:])}})
		wantStatus(t, res, http.StatusOK)
		got := decode[struct {
			Results []struct{ Status string }
		}](t, res).Results
		if len(got) != 1 || got[0].Status != want {
			t.Fatalf("check = %+v, want %s", got, want)
		}
	}
	assertFile := func() {
		t.Helper()
		repaired, err := os.ReadFile(path)
		if err != nil || !bytes.Equal(repaired, data) {
			t.Fatalf("original did not match uploaded bytes: %v", err)
		}
	}

	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	check("missing")
	res := iphone.put("/api/v1/device/files?name=recovered.jpg", data)
	wantStatus(t, res, http.StatusOK)
	if got := decode[uploadResult](t, res); got.Photo.ID != id {
		t.Fatalf("repair returned photo %d, want %d", got.Photo.ID, id)
	}
	assertFile()
	check("present")

	wantStatus(t, anna.json(http.MethodPost, "/api/v1/photos/trash", ids(id)), http.StatusNoContent)
	if err := os.Truncate(path, 1); err != nil {
		t.Fatal(err)
	}
	check("missing")
	imported, err := service.Import(context.Background(), owner.ID, bytes.NewReader(data), "recovered.jpg")
	if err != nil || imported.Photo.ID != id || !imported.InTrash {
		t.Fatalf("import did not repair the trashed photo: %+v, %v", imported, err)
	}
	assertFile()
	check("trashed")

	var queued int
	err = e.pool.QueryRow(context.Background(), "SELECT count(*) FROM river_job WHERE kind = 'process_photo'").Scan(&queued)
	if err != nil || queued != 3 {
		t.Fatalf("processing jobs = %d, want 3: %v", queued, err)
	}
}

func TestDeviceUpload(t *testing.T) {
	e := setup(t)
	e.addUser("anna", auth.RoleUser)
	e.addUser("boris", auth.RoleUser)
	anna, boris := e.loggedIn("anna"), e.loggedIn("boris")
	iphone := pairPhone(t, e, anna, "iPhone")
	read := func(fixture string) []byte {
		data, err := os.ReadFile(filepath.Join("..", "media", "testdata", fixture))
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	landscape := read("landscape.jpg")

	wantStatus(t, phone{e: e}.put("/api/v1/device/files?name=a.jpg", landscape), http.StatusUnauthorized)
	wantStatus(t, iphone.put("/api/v1/device/files", landscape), http.StatusBadRequest)
	wantStatus(t, iphone.put("/api/v1/device/files?name=notes.txt", []byte("hello")), http.StatusUnsupportedMediaType)

	// The whole body is the file, with no multipart envelope.
	trip := anna.newAlbum(t, "Trip")
	res := iphone.put("/api/v1/device/files?name=IMG_0001.JPG&album="+itoa(trip), landscape)
	wantStatus(t, res, http.StatusCreated)
	got := decode[struct {
		Photo     photoJSON `json:"photo"`
		Duplicate bool      `json:"duplicate"`
		Status    string    `json:"status"`
	}](t, res)
	if got.Duplicate || got.Status != "present" || got.Photo.Name != "IMG_0001.JPG" {
		t.Fatalf("got = %+v", got)
	}
	markReady(t, e, got.Photo.ID)
	wantIDs(t, anna.photoIDs("/api/v1/photos?album="+itoa(trip)), got.Photo.ID)

	// Sending it again, as a retried background upload does, is answered as a duplicate.
	res = iphone.put("/api/v1/device/files?name=IMG_0001.JPG", landscape)
	wantStatus(t, res, http.StatusOK)
	if again := decode[struct {
		Photo     photoJSON `json:"photo"`
		Duplicate bool      `json:"duplicate"`
	}](t, res); !again.Duplicate || again.Photo.ID != got.Photo.ID {
		t.Errorf("again = %+v", again)
	}

	// Someone else's album refuses the file before a photo is made of it.
	boristrip := boris.newAlbum(t, "Boris")
	wantStatus(t, iphone.put("/api/v1/device/files?name=b.png&album="+itoa(boristrip), read("landscape.png")), http.StatusNotFound)
	wantStatus(t, iphone.put("/api/v1/device/files?name=b.png&album=x", read("landscape.png")), http.StatusNotFound)
	wantIDs(t, boris.photoIDs("/api/v1/photos"))
	var count int
	if err := e.pool.QueryRow(context.Background(), `SELECT count(*) FROM photos`).Scan(&count); err != nil || count != 1 {
		t.Errorf("%d photos after refused uploads, err = %v", count, err)
	}

	// A photo the owner moved to the trash or deleted stays where it is: a phone that sends its
	// camera roll again is no sign the owner wants it back.
	wantStatus(t, anna.json(http.MethodPost, "/api/v1/photos/trash", ids(got.Photo.ID)), http.StatusNoContent)
	res = iphone.put("/api/v1/device/files?name=IMG_0001.JPG&album="+itoa(trip), landscape)
	wantStatus(t, res, http.StatusOK)
	skipped := decode[struct {
		Photo  *photoJSON `json:"photo"`
		Status string     `json:"status"`
	}](t, res)
	if skipped.Photo != nil || skipped.Status != "trashed" {
		t.Errorf("skipped = %+v", skipped)
	}
	wantIDs(t, anna.photoIDs("/api/v1/photos/trash"), got.Photo.ID)
	wantStatus(t, anna.json(http.MethodPost, "/api/v1/photos/purge", ids(got.Photo.ID)), http.StatusNoContent)
	res = iphone.put("/api/v1/device/files?name=IMG_0001.JPG", landscape)
	wantStatus(t, res, http.StatusOK)
	if purged := decode[struct {
		Status string `json:"status"`
	}](t, res); purged.Status != "purged" {
		t.Errorf("status = %q", purged.Status)
	}

	// The browser may use the route too,.
	wantStatus(t, anna.do(newPut(t, e, "/api/v1/device/files?name=b.png", read("landscape.png"))), http.StatusCreated)
}

func newPut(t *testing.T, e *env, path string, data []byte) *http.Request {
	t.Helper()
	req, err := http.NewRequest(http.MethodPut, e.server.URL+path, bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	return req
}

// A paired phone reads the library as its owner does, through the same visibility rules, and
// changes nothing.
func TestDeviceReads(t *testing.T) {
	e := setup(t)
	e.addUser("anna", auth.RoleUser)
	boris := e.addUser("boris", auth.RoleUser)
	anna, borisBrowser := e.loggedIn("anna"), e.loggedIn("boris")
	annaPhone := pairPhone(t, e, anna, "Anna's iPhone")
	borisPhone := pairPhone(t, e, borisBrowser, "Boris's iPhone")

	photo := anna.addPhoto("landscape.png")
	markReady(t, e, photo)
	path := "/api/v1/photos/" + itoa(photo)

	// The owner's phone gets the lists, the photo, its previews and its original.
	listed := func(p phone, list string) []int64 {
		t.Helper()
		res := p.get(list)
		wantStatus(t, res, http.StatusOK)
		items := decode[page](t, res).Items
		out := make([]int64, len(items))
		for i, item := range items {
			out[i] = item.ID
		}
		return out
	}
	wantIDs(t, listed(annaPhone, "/api/v1/photos"), photo)
	wantStatus(t, annaPhone.get("/api/v1/photos/months?tz=UTC"), http.StatusOK)
	for _, suffix := range []string{"", "/previews/grid", "/previews/viewer", "/original"} {
		wantStatus(t, annaPhone.get(path+suffix), http.StatusOK)
	}
	res := annaPhone.get(path)
	if got := decode[photoJSON](t, res); got.ID != photo {
		t.Errorf("photo = %+v", got)
	}

	// The phone reads its owner's people, searches and marks favorites as the browser does; only
	// the browser changes people. Search answers 503 here, as the tests run no ML service.
	wantStatus(t, annaPhone.get("/api/v1/photos?person=1"), http.StatusOK)
	wantStatus(t, annaPhone.get("/api/v1/photos/months?tz=UTC&person=1"), http.StatusOK)
	wantStatus(t, annaPhone.get("/api/v1/people"), http.StatusOK)
	wantStatus(t, annaPhone.get("/api/v1/people/faces/1/thumbnail"), http.StatusNotFound)
	wantStatus(t, annaPhone.get("/api/v1/search/status"), http.StatusOK)
	wantStatus(t, annaPhone.get("/api/v1/search?q=landscape"), http.StatusServiceUnavailable)
	wantStatus(t, annaPhone.json(http.MethodPost, "/api/v1/photos/favorites", map[string]any{"ids": []int64{photo}, "favorite": true}), http.StatusNoContent)
	wantIDs(t, listed(annaPhone, "/api/v1/photos?favorites=true"), photo)
	if got := decode[photoJSON](t, annaPhone.get(path)); got.Favorite == nil || !*got.Favorite {
		t.Errorf("favorite after the phone marked it = %v", got.Favorite)
	}

	// Another user's phone sees nothing of it, shared or not; his browser does.
	sharePhoto(t, anna, photo, map[string]any{"add": []int64{boris.ID}})
	album := anna.newAlbum(t, "Trip", photo)
	shareAlbum(t, anna, album, map[string]any{"add": []int64{boris.ID}})
	wantIDs(t, borisBrowser.photoIDs("/api/v1/photos/shared"), photo)
	wantIDs(t, listed(borisPhone, "/api/v1/photos?withShared=true"))
	wantIDs(t, listed(borisPhone, "/api/v1/photos?withShared=true&sort=added"))
	wantIDs(t, listed(borisPhone, "/api/v1/photos/shared"))
	for _, list := range []string{"/api/v1/albums", "/api/v1/albums/shared",
		"/api/v1/photos/months?tz=UTC&withShared=true", "/api/v1/photos/shared/months?tz=UTC"} {
		res := borisPhone.get(list)
		wantStatus(t, res, http.StatusOK)
		if got := decode[[]any](t, res); len(got) != 0 {
			t.Errorf("%s: %v", list, got)
		}
	}
	for _, suffix := range []string{"", "/previews/grid", "/original", "/download?variant=preview"} {
		wantStatus(t, borisPhone.get(path+suffix), http.StatusNotFound)
		want := http.StatusOK
		if suffix == "/original" {
			want = http.StatusForbidden
		}
		wantStatus(t, borisBrowser.get(path+suffix), want)
	}
	wantStatus(t, borisPhone.get("/api/v1/albums/"+itoa(album)), http.StatusNotFound)
	wantStatus(t, borisPhone.get("/api/v1/photos?album="+itoa(album)), http.StatusNotFound)
	wantStatus(t, borisBrowser.get("/api/v1/albums/"+itoa(album)), http.StatusOK)

	// What another user added to the owner's album stays out of the phone's view of it,
	// and an administrator's phone reads no more than any other.
	wantStatus(t, anna.json(http.MethodPost, "/api/v1/albums/"+itoa(album)+"/sharing",
		map[string]any{"allowAdding": []int64{boris.ID}}), http.StatusNoContent)
	his := borisBrowser.addPhoto("rotated.jpg")
	markReady(t, e, his)
	wantStatus(t, borisBrowser.json(http.MethodPost, "/api/v1/albums/"+itoa(album)+"/photos", ids(his)), http.StatusNoContent)
	wantIDs(t, listed(annaPhone, "/api/v1/photos?album="+itoa(album)), photo)
	got := decode[albumJSON](t, annaPhone.get("/api/v1/albums/"+itoa(album)))
	if got.PhotoCount != 1 || got.CoverPhotoID == nil || *got.CoverPhotoID != photo {
		t.Errorf("the album on the phone = %+v", got)
	}
	if web := decode[albumJSON](t, anna.get("/api/v1/albums/"+itoa(album))); web.PhotoCount != 2 {
		t.Errorf("the album in the browser holds %d photos", web.PhotoCount)
	}
	wantStatus(t, annaPhone.get("/api/v1/photos/"+itoa(his)+"/previews/grid"), http.StatusNotFound)
	if _, err := e.pool.Exec(context.Background(), "UPDATE users SET role = 'admin' WHERE id = $1", boris.ID); err != nil {
		t.Fatal(err)
	}
	wantStatus(t, borisPhone.get(path+"/previews/grid"), http.StatusNotFound)

	// A phone cannot change what it reads: the routes beside the reads stay cookie-only.
	for _, c := range []struct{ method, path string }{
		{http.MethodPatch, path},
		{http.MethodPost, path + "/rotate"},
		{http.MethodPost, path + "/copy"},
		{http.MethodGet, path + "/sharing"},
		{http.MethodGet, "/api/v1/photos/trash"},
		{http.MethodGet, "/api/v1/photos/events"},
		{http.MethodGet, "/api/v1/albums/" + itoa(album) + "/sharing"},
		{http.MethodPost, "/api/v1/people"},
		{http.MethodGet, "/api/v1/people/scope"},
	} {
		wantStatus(t, annaPhone.do(c.method, c.path, []byte("{}"), "application/json"), http.StatusUnauthorized)
	}

	// A photo in the trash leaves the phone's list, and the phone sees the photo itself as the
	// owner's browser does. A revoked phone reads nothing.
	wantStatus(t, anna.json(http.MethodPost, "/api/v1/photos/trash", ids(photo)), http.StatusNoContent)
	wantIDs(t, listed(annaPhone, "/api/v1/photos"))
	if got, want := annaPhone.get(path).StatusCode, anna.get(path).StatusCode; got != want {
		t.Errorf("a trashed photo: phone %d, browser %d", got, want)
	}
	devices := decode[[]deviceJSON](t, anna.get("/api/v1/me/devices"))
	wantStatus(t, anna.json(http.MethodDelete, "/api/v1/me/devices/"+itoa(devices[0].ID), nil), http.StatusNoContent)
	wantStatus(t, annaPhone.get("/api/v1/photos"), http.StatusUnauthorized)
	wantStatus(t, annaPhone.get(path+"/original"), http.StatusUnauthorized)
}

// A phone arranges its owner's photos: tags, albums and the trash. Another user's are out of
// its reach, even when the phone is an administrator's.
func TestDeviceArranges(t *testing.T) {
	e := setup(t)
	e.addUser("anna", auth.RoleUser)
	e.addUser("root", auth.RoleAdmin)
	anna, root := e.loggedIn("anna"), e.loggedIn("root")
	annaPhone, rootPhone := pairPhone(t, e, anna, "Anna's iPhone"), pairPhone(t, e, root, "Root's iPhone")

	photo := anna.addPhoto("landscape.png")
	markReady(t, e, photo)
	path := "/api/v1/photos/" + itoa(photo)
	album := anna.newAlbum(t, "Trip")
	albumPath := "/api/v1/albums/" + itoa(album) + "/photos"

	res := annaPhone.json(http.MethodPost, "/api/v1/tags", map[string]string{"name": "Sea"})
	wantStatus(t, res, http.StatusCreated)
	tag := decode[tagRefJSON](t, res).ID
	change := map[string]any{"ids": []int64{photo}, "add": []int64{tag}}
	wantStatus(t, annaPhone.json(http.MethodPost, "/api/v1/photos/tags", change), http.StatusNoContent)
	if got := decode[[]tagRefJSON](t, annaPhone.get(path+"/tags")); len(got) != 1 || got[0].ID != tag {
		t.Errorf("tags on the phone = %+v", got)
	}
	if got := decode[[]tagJSON](t, annaPhone.get("/api/v1/tags")); len(got) != 1 {
		t.Errorf("the phone's tag list = %+v", got)
	}
	wantStatus(t, annaPhone.json(http.MethodPost, albumPath, ids(photo)), http.StatusNoContent)
	wantIDs(t, anna.photoIDs("/api/v1/photos?album="+itoa(album)), photo)

	wantStatus(t, rootPhone.get(path+"/tags"), http.StatusNotFound)
	wantStatus(t, rootPhone.json(http.MethodPost, "/api/v1/photos/tags", map[string]any{"ids": []int64{photo}, "remove": []int64{tag}}), http.StatusNoContent)
	wantStatus(t, rootPhone.json(http.MethodPost, albumPath, ids(photo)), http.StatusNotFound)
	wantStatus(t, rootPhone.json(http.MethodPost, albumPath+"/remove", ids(photo)), http.StatusNotFound)
	wantStatus(t, rootPhone.json(http.MethodPost, "/api/v1/photos/trash", ids(photo)), http.StatusNoContent)
	wantIDs(t, anna.photoIDs("/api/v1/photos?album="+itoa(album)), photo)
	if got := decode[[]tagRefJSON](t, anna.get(path+"/tags")); len(got) != 1 {
		t.Errorf("another phone changed the tags: %+v", got)
	}

	wantStatus(t, annaPhone.json(http.MethodPost, albumPath+"/remove", ids(photo)), http.StatusNoContent)
	wantIDs(t, anna.photoIDs("/api/v1/photos?album="+itoa(album)))
	wantStatus(t, annaPhone.json(http.MethodPost, "/api/v1/photos/trash", ids(photo)), http.StatusNoContent)
	wantIDs(t, anna.photoIDs("/api/v1/photos/trash"), photo)
}

// The fingerprint goes into the QR only when the pairing reached the application's own HTTPS:
// behind a proxy the phone sees another certificate, whatever address the browser names.
func TestPairingFingerprint(t *testing.T) {
	e := setupWith(t, func(d *Deps) {
		d.Fingerprint = func() string { return "ab12" }
		d.PublicURL = "http://photos.home"
	})
	e.addUser("anna", auth.RoleUser)
	anna := e.loggedIn("anna")

	behindProxy := startPairing(t, anna)
	uri, err := url.Parse(behindProxy.URI)
	if err != nil || uri.Query().Has("f") {
		t.Errorf("uri = %q", behindProxy.URI)
	}
	// An http PUBLIC_URL is left out.
	if len(behindProxy.Addresses) != 1 {
		t.Errorf("addresses = %v", behindProxy.Addresses)
	}

	req := httptest.NewRequest(http.MethodPost, e.server.URL+"/api/v1/me/devices/pairing", strings.NewReader(`{"address":"https://nas:8443"}`))
	req.Header.Set("Content-Type", "application/json")
	req.TLS = &tls.ConnectionState{}
	base, err := url.Parse(e.server.URL)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range anna.client.Jar.Cookies(base) {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	e.server.Config.Handler.ServeHTTP(rec, req)
	res := rec.Result()
	wantStatus(t, res, http.StatusCreated)
	uri, err = url.Parse(decode[pairing](t, res).URI)
	if err != nil || uri.Query().Get("f") != "ab12" {
		t.Errorf("uri = %v", uri)
	}
}

func TestVerifyOriginalsAndRepair(t *testing.T) {
	e := setup(t)
	e.addUser("anna", auth.RoleUser)
	anna := e.loggedIn("anna")
	iphone := pairPhone(t, e, anna, "iPhone")
	ctx := context.Background()
	data, err := os.ReadFile(filepath.Join("..", "media", "testdata", "landscape.jpg"))
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(data)
	id := anna.addPhoto("landscape.jpg")
	photo, err := e.queries.GetPhoto(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	path := e.layout.Original(photo.OwnerID, photo.Sha256, photo.Mime)
	damaged := bytes.Clone(data)
	damaged[len(damaged)/2] ^= 1 // The size stays.
	if err := os.WriteFile(path, damaged, 0o640); err != nil {
		t.Fatal(err)
	}
	check := func(want string) {
		t.Helper()
		res := iphone.json(http.MethodPost, "/api/v1/photos/check", map[string]any{"hashes": []string{hex.EncodeToString(sum[:])}})
		wantStatus(t, res, http.StatusOK)
		got := decode[struct {
			Results []struct{ Status string }
		}](t, res).Results
		if len(got) != 1 || got[0].Status != want {
			t.Fatalf("check = %+v, want %s", got, want)
		}
	}

	res, err := ingest.VerifyOriginals(ctx, e.queries, e.layout, func(string) {})
	if err != nil || res != (ingest.Verification{Checked: 1, Damaged: 1}) {
		t.Fatalf("verification = %+v, %v", res, err)
	}
	check("missing")
	wantStatus(t, iphone.put("/api/v1/device/files?name=landscape.jpg", data), http.StatusOK)
	check("present")
	stored, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(stored, data) {
		t.Fatalf("the damaged original was not replaced: %v", err)
	}
}

func TestPasswordChangeDisconnectsApps(t *testing.T) {
	e := setup(t)
	user := e.addUser("anna", auth.RoleUser)
	e.addUser("root", auth.RoleAdmin)
	anna, root := e.loggedIn("anna"), e.loggedIn("root")
	iphone := pairPhone(t, e, anna, "iPhone")
	wantStatus(t, anna.json(http.MethodPost, "/api/v1/me/app-passwords", map[string]string{"name": "sync"}), http.StatusCreated)
	left := func() (n int) {
		t.Helper()
		if err := e.pool.QueryRow(context.Background(),
			`SELECT (SELECT count(*) FROM app_passwords) + (SELECT count(*) FROM device_pairings)`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	reset := "/api/v1/users/" + itoa(user.ID)

	// Unasked, phones and app passwords stay.
	wantStatus(t, root.json(http.MethodPatch, reset, map[string]any{"password": "another password 1"}), http.StatusOK)
	wantStatus(t, iphone.get("/api/v1/me"), http.StatusOK)
	anna = e.browser()
	wantStatus(t, anna.json(http.MethodPost, "/api/v1/login", map[string]string{"login": "anna", "password": "another password 1"}), http.StatusOK)

	startPairing(t, anna)
	wantStatus(t, anna.json(http.MethodPost, "/api/v1/me/password",
		map[string]any{"currentPassword": "another password 1", "newPassword": "another password 2", "disconnectApps": true}), http.StatusNoContent)
	wantStatus(t, iphone.get("/api/v1/me"), http.StatusUnauthorized)
	if n := left(); n != 0 {
		t.Errorf("%d phones, app passwords and codes left", n)
	}

	iphone = pairPhone(t, e, anna, "iPhone")
	wantStatus(t, root.json(http.MethodPatch, reset, map[string]any{"password": "another password 3", "disconnectApps": true}), http.StatusOK)
	wantStatus(t, iphone.get("/api/v1/me"), http.StatusUnauthorized)
}
