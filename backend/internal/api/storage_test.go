package api

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/magellanica-app/magellanica-photos/backend/internal/auth"
	"github.com/magellanica-app/magellanica-photos/backend/internal/config"
	"github.com/magellanica-app/magellanica-photos/backend/internal/disk"
	"github.com/magellanica-app/magellanica-photos/backend/internal/webdav"
)

const testReserve = 1 << 30

// fakeDisks gives each volume the free space a test sets.
type fakeDisks struct{ library, cache int64 }

func setupDisk(t *testing.T, disks *fakeDisks, minReserve int64) *env {
	t.Helper()
	return setupWith(t, func(d *Deps) {
		library, cache := d.Layout.Library, d.Layout.Cache
		monitor := &disk.Monitor{
			Queries:    d.Queries,
			MinReserve: minReserve,
			Paths:      map[string]string{disk.Library: library, disk.Cache: cache},
			Measure: func(dir string) (disk.Usage, error) {
				if dir == library {
					return disk.Usage{Device: "1", Free: disks.library, Total: 100 * testReserve}, nil
				}
				return disk.Usage{Device: "2", Free: disks.cache, Total: 100 * testReserve}, nil
			},
		}
		d.WebDAV = &webdav.Handler{Queries: d.Queries, Ingest: d.Ingest, Layout: d.Layout}
		d.Disk = monitor
		d.Ingest.Disk = monitor
	})
}

func leftovers(t *testing.T, e *env) []string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(e.layout.TempDir(), "upload-*"))
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func TestUploadsKeepTheReserve(t *testing.T) {
	disks := &fakeDisks{library: 100 * testReserve, cache: 100 * testReserve}
	e := setupDisk(t, disks, 0)
	e.addUser("root", auth.RoleAdmin)
	root := e.loggedIn("root")
	data, err := os.ReadFile(filepath.Join("..", "media", "testdata", "landscape.jpg"))
	if err != nil {
		t.Fatal(err)
	}
	size := int64(len(data))

	// One byte too little, and then exactly enough. Administrators are refused too.
	disks.library = testReserve + size - 1
	wantStatus(t, root.uploadBytes("a.jpg", data), http.StatusInsufficientStorage)
	if files := leftovers(t, e); len(files) != 0 {
		t.Errorf("left behind: %v", files)
	}
	// Over WebDAV.
	req, _ := http.NewRequest(http.MethodPut, e.server.URL+"/webdav/a.jpg", bytes.NewReader(data))
	password := decode[struct {
		Password string `json:"password"`
	}](t, root.json(http.MethodPost, "/api/v1/me/app-passwords", map[string]string{"name": "sync"})).Password
	req.SetBasicAuth("root", password)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	io.Copy(io.Discard, res.Body)
	res.Body.Close()
	wantStatus(t, res, http.StatusInsufficientStorage)
	// A phone is refused before it sends anything.
	phone := pairPhone(t, e, root, "iPhone")
	wantStatus(t, phone.startUpload(len(data)), http.StatusInsufficientStorage)

	disks.library = testReserve + size
	res = root.uploadBytes("a.jpg", data)
	wantStatus(t, res, http.StatusCreated)
	uploaded := decode[struct {
		Photo   photoJSON `json:"photo"`
		Waiting bool      `json:"waiting"`
	}](t, res)
	if uploaded.Waiting {
		t.Error("waiting with room in the cache")
	}

	// Below the reserve a photo can still be removed for good.
	disks.library = 0
	wantStatus(t, root.json(http.MethodPost, "/api/v1/photos/trash", map[string]any{"ids": []int64{uploaded.Photo.ID}}), http.StatusNoContent)
	wantStatus(t, root.json(http.MethodPost, "/api/v1/photos/trash/empty", nil), http.StatusNoContent)
}

func TestFullCacheTakesOriginals(t *testing.T) {
	disks := &fakeDisks{library: 100 * testReserve, cache: 0}
	e := setupDisk(t, disks, 0)
	e.addUser("anna", auth.RoleUser)
	res := e.loggedIn("anna").upload("landscape.jpg")
	wantStatus(t, res, http.StatusCreated)
	uploaded := decode[struct {
		Waiting bool `json:"waiting"`
	}](t, res)
	if !uploaded.Waiting {
		t.Error("the answer does not say that the previews wait")
	}
}

func TestStorageSettings(t *testing.T) {
	disks := &fakeDisks{library: 3 * testReserve, cache: testReserve / 2}
	e := setupDisk(t, disks, testReserve/4)
	e.addUser("root", auth.RoleAdmin)
	e.addUser("anna", auth.RoleUser)
	root := e.loggedIn("root")
	wantStatus(t, e.loggedIn("anna").get("/api/v1/settings/storage"), http.StatusForbidden)

	states := func(s storageSettingsJSON) map[string]string {
		out := map[string]string{}
		for _, v := range s.Volumes {
			for _, c := range v.Components {
				out[c] = v.State
			}
		}
		return out
	}
	got := decode[storageSettingsJSON](t, root.get("/api/v1/settings/storage"))
	if got.ReserveBytes != testReserve || got.MinReserveBytes != testReserve/4 {
		t.Errorf("reserve = %d, min %d", got.ReserveBytes, got.MinReserveBytes)
	}
	if s := states(got); s["library"] != "ok" || s["cache"] != "full" || s["database"] != "unknown" || s["backup"] != "unknown" {
		t.Errorf("states = %v", s)
	}

	// The environment holds the reserve up.
	got = decode[storageSettingsJSON](t, root.json(http.MethodPut, "/api/v1/settings/storage", map[string]any{"reserveBytes": 0}))
	if got.ReserveBytes != testReserve/4 {
		t.Errorf("reserve = %d, want that of the environment", got.ReserveBytes)
	}
	wantStatus(t, root.json(http.MethodPut, "/api/v1/settings/storage", map[string]any{"reserveBytes": -1}), http.StatusBadRequest)

	// A full database volume stops uploads, as long as its report is recent.
	report := func(at time.Time) {
		t.Helper()
		_, err := e.pool.Exec(context.Background(), `INSERT INTO volume_reports (component, device, free_bytes, total_bytes, reported_at)
			VALUES ('database', '3', 0, 100, $1) ON CONFLICT (component) DO UPDATE SET reported_at = excluded.reported_at`, at)
		if err != nil {
			t.Fatal(err)
		}
	}
	disks.cache = 100 * testReserve
	report(time.Now())
	wantStatus(t, root.upload("landscape.jpg"), http.StatusInsufficientStorage)
	report(time.Now().Add(-time.Hour))
	wantStatus(t, root.upload("landscape.jpg"), http.StatusCreated)
}

// Two uploads in pieces may each fit and yet not both: the one that arrived can be finished, and
// the other goes on once there is room.
func TestResumableUploadsNearTheReserve(t *testing.T) {
	disks := &fakeDisks{library: 100 * testReserve, cache: 100 * testReserve}
	e := setupDisk(t, disks, 0)
	e.addUser("anna", auth.RoleUser)
	anna := e.loggedIn("anna")
	phone := pairPhone(t, e, anna, "iPhone")
	data, err := os.ReadFile(filepath.Join("..", "media", "testdata", "landscape.jpg"))
	if err != nil {
		t.Fatal(err)
	}
	disks.library = testReserve + int64(len(data))
	first, second := phone.newUpload(len(data)), phone.newUpload(len(data))
	wantStatus(t, phone.patch(first, 0, data), http.StatusNoContent)

	disks.library = testReserve - 1
	wantStatus(t, phone.patch(second, 0, data), http.StatusInsufficientStorage)
	wantStatus(t, phone.finish(first, "a.jpg", data, nil), http.StatusCreated)

	disks.library = testReserve + int64(len(data))
	wantStatus(t, phone.patch(second, 0, data), http.StatusNoContent)
}

// A full disk turns newcomers away from the demo, and leaves its visitors in.
func TestDemoSignUpsStopOnAFullDisk(t *testing.T) {
	fp := newFakeProvider(t)
	disks := &fakeDisks{library: 100 * testReserve, cache: 100 * testReserve}
	e := setupWith(t, func(d *Deps) {
		d.DemoMode = true
		d.PublicURL = fakePublicURL
		d.SessionSecret = "0123456789abcdef0123456789abcdef"
		d.OIDCProviders = []config.OIDCProvider{{ID: "1", Name: "Fake", Issuer: fp.URL, ClientID: fakeClientID, ClientSecret: "secret"}}
		d.Disk = &disk.Monitor{
			Queries: d.Queries,
			Paths:   map[string]string{disk.Library: d.Layout.Library},
			Measure: func(string) (disk.Usage, error) {
				return disk.Usage{Free: disks.library, Total: 100 * testReserve}, nil
			},
		}
	})
	visitor(t, fp, e, "early")
	disks.library = 0
	visitor(t, fp, e, "early")
	late := map[string]any{"sub": "late", "email": "late@example.org", "email_verified": true, "preferred_username": "late"}
	if loc := fp.signIn(t, e.browserNoRedirects(), late); loc != "/login?error=oidc_demo_full" {
		t.Fatalf("sign-in on a full disk redirected to %q", loc)
	}
}

// What the phone apps meet: 507 on the whole-file upload and on starting one in pieces, and a
// photo whose previews wait counts as there, so it is not sent again.
func TestDeviceUploadsOnAFullDisk(t *testing.T) {
	disks := &fakeDisks{library: 0, cache: 0}
	e := setupDisk(t, disks, 0)
	e.addUser("anna", auth.RoleUser)
	phone := pairPhone(t, e, e.loggedIn("anna"), "iPhone")
	data, err := os.ReadFile(filepath.Join("..", "media", "testdata", "landscape.jpg"))
	if err != nil {
		t.Fatal(err)
	}
	res := phone.put("/api/v1/device/files?name=a.jpg", data)
	wantStatus(t, res, http.StatusInsufficientStorage)
	if got := decode[struct {
		Error string `json:"error"`
	}](t, res); got.Error != errNoSpaceMessage {
		t.Errorf("error = %q", got.Error)
	}
	wantStatus(t, phone.startUpload(len(data)), http.StatusInsufficientStorage)

	disks.library = 100 * testReserve
	wantStatus(t, phone.put("/api/v1/device/files?name=a.jpg", data), http.StatusCreated)
	sum := sha256.Sum256(data)
	check := phone.json(http.MethodPost, "/api/v1/photos/check", map[string]any{"hashes": []string{hex.EncodeToString(sum[:])}})
	wantStatus(t, check, http.StatusOK)
	body, err := io.ReadAll(check.Body)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(body, []byte(`"status":"present"`)) {
		t.Errorf("check = %s", body)
	}
}

type countingReader struct {
	r io.Reader
	n int
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += n
	return n, err
}

// A large refused request is read whole, or the client gets a broken connection instead of the
// answer and does not learn that the disk is full.
func TestRefusedLargeRequestsAreReadWhole(t *testing.T) {
	disks := &fakeDisks{library: 100 * testReserve, cache: 100 * testReserve}
	e := setupDisk(t, disks, 0)
	e.addUser("anna", auth.RoleUser)
	anna := e.loggedIn("anna")
	phone := pairPhone(t, e, anna, "iPhone")
	password := decode[struct {
		Password string `json:"password"`
	}](t, anna.json(http.MethodPost, "/api/v1/me/app-passwords", map[string]string{"name": "sync"})).Password
	const size = 8 << 20
	upload := phone.newUpload(size)
	disks.library = 0

	// A JPEG's first bytes, so that the file is taken for one.
	data := append([]byte{0xff, 0xd8, 0xff, 0xe0}, make([]byte, size-4)...)
	body := &countingReader{r: bytes.NewReader(data)}
	res, err := phone.tus(http.MethodPatch, upload, body, size, map[string]string{
		"Upload-Offset": "0", "Content-Type": "application/offset+octet-stream",
	})
	if err != nil {
		t.Fatal(err)
	}
	wantStatus(t, res, http.StatusInsufficientStorage)
	if body.n != size {
		t.Errorf("PATCH: read %d of %d", body.n, size)
	}

	body = &countingReader{r: bytes.NewReader(data)}
	req, _ := http.NewRequest(http.MethodPut, e.server.URL+"/webdav/big.jpg", body)
	req.ContentLength = size
	req.SetBasicAuth("anna", password)
	res, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	wantStatus(t, res, http.StatusInsufficientStorage)
	if body.n != size {
		t.Errorf("WebDAV: read %d of %d", body.n, size)
	}
}
