package api

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/magellanica-app/magellanica-photos/backend/internal/auth"
)

// tus sends a request of the tus protocol with the phone's token.
func (p phone) tus(method, target string, body io.Reader, length int64, headers map[string]string) (*http.Response, error) {
	p.e.t.Helper()
	req, err := http.NewRequest(method, p.e.server.URL+target, body)
	if err != nil {
		p.e.t.Fatal(err)
	}
	req.ContentLength = length
	req.Header.Set("Tus-Resumable", "1.0.0")
	if p.token != "" {
		req.Header.Set("Authorization", "Bearer "+p.token)
	}
	for name, value := range headers {
		req.Header.Set(name, value)
	}
	res, err := http.DefaultClient.Do(req)
	if err == nil {
		p.e.t.Cleanup(func() { res.Body.Close() })
	}
	return res, err
}

func (p phone) startUpload(size int) *http.Response {
	p.e.t.Helper()
	res, err := p.tus(http.MethodPost, uploadsPath, nil, 0, map[string]string{"Upload-Length": strconv.Itoa(size)})
	if err != nil {
		p.e.t.Fatal(err)
	}
	return res
}

// newUpload starts an upload and returns its path. As the apps do, only the id is taken from
// Location, whose host and scheme are not to be trusted behind a proxy.
func (p phone) newUpload(size int) string {
	p.e.t.Helper()
	res := p.startUpload(size)
	wantStatus(p.e.t, res, http.StatusCreated)
	return uploadsPath + "/" + path.Base(res.Header.Get("Location"))
}

func (p phone) offset(upload string) int {
	p.e.t.Helper()
	res, err := p.tus(http.MethodHead, upload, nil, 0, nil)
	if err != nil {
		p.e.t.Fatal(err)
	}
	wantStatus(p.e.t, res, http.StatusOK)
	offset, err := strconv.Atoi(res.Header.Get("Upload-Offset"))
	if err != nil {
		p.e.t.Fatal(err)
	}
	return offset
}

func (p phone) patch(upload string, offset int, data []byte) *http.Response {
	p.e.t.Helper()
	res, err := p.tus(http.MethodPatch, upload, bytes.NewReader(data), int64(len(data)), map[string]string{
		"Upload-Offset": strconv.Itoa(offset), "Content-Type": "application/offset+octet-stream",
	})
	if err != nil {
		p.e.t.Fatal(err)
	}
	return res
}

func (p phone) finish(upload, name string, data []byte, album *int64) *http.Response {
	p.e.t.Helper()
	sum := sha256.Sum256(data)
	return p.json(http.MethodPost, upload+"/finish", map[string]any{"name": name, "sha256": hex.EncodeToString(sum[:]), "album": album})
}

func (p phone) tusDelete(upload string) *http.Response {
	p.e.t.Helper()
	res, err := p.tus(http.MethodDelete, upload, nil, 0, nil)
	if err != nil {
		p.e.t.Fatal(err)
	}
	return res
}

// cut gives half of a body and then fails, as a connection that drops does.
type cut struct{ data []byte }

func (c *cut) Read(p []byte) (int, error) {
	if len(c.data) == 0 {
		// Long enough for the server to read what was sent before the connection closes.
		time.Sleep(200 * time.Millisecond)
		return 0, io.ErrUnexpectedEOF
	}
	n := copy(p, c.data)
	c.data = c.data[n:]
	return n, nil
}

func TestResumableUpload(t *testing.T) {
	e := setup(t)
	e.addUser("anna", auth.RoleUser)
	boris := e.addUser("boris", auth.RoleUser)
	anna, borisBrowser := e.loggedIn("anna"), e.loggedIn("boris")
	iphone, android := pairPhone(t, e, anna, "iPhone"), pairPhone(t, e, borisBrowser, "Pixel")
	photo, err := os.ReadFile(filepath.Join("..", "media", "testdata", "landscape.jpg"))
	if err != nil {
		t.Fatal(err)
	}
	half := len(photo) / 2

	wantStatus(t, (phone{e: e}).startUpload(len(photo)), http.StatusUnauthorized)
	upload := iphone.newUpload(len(photo))
	wantStatus(t, iphone.finish(upload, "a.jpg", photo, nil), http.StatusConflict)

	// A piece cut halfway: what arrived is kept, and the phone goes on from there.
	if res, err := iphone.tus(http.MethodPatch, upload, &cut{photo[:half]}, int64(len(photo)), map[string]string{
		"Upload-Offset": "0", "Content-Type": "application/offset+octet-stream",
	}); err == nil {
		t.Fatalf("the cut request answered %d", res.StatusCode)
	}
	offset := iphone.offset(upload)
	if offset <= 0 || offset > half {
		t.Fatalf("offset after a cut = %d, sent %d", offset, half)
	}

	// Another user's phone sees nothing of it.
	for _, method := range []string{http.MethodHead, http.MethodPatch, http.MethodDelete} {
		res, err := android.tus(method, upload, nil, 0, map[string]string{"Upload-Offset": strconv.Itoa(offset), "Content-Type": "application/offset+octet-stream"})
		if err != nil {
			t.Fatal(err)
		}
		wantStatus(t, res, http.StatusNotFound)
	}
	wantStatus(t, android.finish(upload, "a.jpg", photo, nil), http.StatusNotFound)
	// Nor through a name that starts as its own and walks to the other one.
	walk := uploadsPath + "/" + uploadPrefix(boris.ID) + "%2F..%2F" + path.Base(upload)
	res, err := android.tus(http.MethodHead, walk, nil, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	wantStatus(t, res, http.StatusNotFound)
	wantStatus(t, android.finish(walk, "a.jpg", photo, nil), http.StatusNotFound)

	wantStatus(t, iphone.patch(upload, offset, photo[offset:]), http.StatusNoContent)
	trip := anna.newAlbum(t, "Trip")
	boristrip := borisBrowser.newAlbum(t, "Boris")
	wantStatus(t, iphone.finish(upload, "IMG_0001.JPG", photo, &boristrip), http.StatusNotFound)
	res = iphone.finish(upload, "IMG_0001.JPG", photo, &trip)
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
	download := iphone.get("/api/v1/photos/" + itoa(got.Photo.ID) + "/original")
	wantStatus(t, download, http.StatusOK)
	if original, err := io.ReadAll(download.Body); err != nil || !bytes.Equal(original, photo) {
		t.Fatalf("the original differs, err = %v", err)
	}

	// Once answered the upload is gone; the same file again is a duplicate, and nothing is left.
	wantStatus(t, iphone.finish(upload, "IMG_0001.JPG", photo, nil), http.StatusNotFound)
	again := iphone.newUpload(len(photo))
	wantStatus(t, iphone.patch(again, 0, photo), http.StatusNoContent)
	wantStatus(t, iphone.finish(again, "IMG_0001.JPG", photo, nil), http.StatusOK)

	// A file that arrived other than described, or that is no photo, is refused and dropped.
	for _, bad := range []struct {
		data, sent []byte
		status     int
	}{
		{photo, []byte("something else"), http.StatusConflict},
		{[]byte("hello"), []byte("hello"), http.StatusUnsupportedMediaType},
	} {
		upload := iphone.newUpload(len(bad.data))
		wantStatus(t, iphone.patch(upload, 0, bad.data), http.StatusNoContent)
		wantStatus(t, iphone.finish(upload, "notes.txt", bad.sent, nil), bad.status)
		wantStatus(t, iphone.finish(upload, "notes.txt", bad.sent, nil), http.StatusNotFound)
	}
	left, err := os.ReadDir(e.layout.UploadsDir())
	if err != nil || len(left) != 0 {
		t.Errorf("%d files left of finished uploads, err = %v", len(left), err)
	}

	// An upload whose file is gone, as when the server stops while finishing it, is not there.
	lost := iphone.newUpload(len(photo))
	if err := os.Remove(filepath.Join(e.layout.UploadsDir(), path.Base(lost))); err != nil {
		t.Fatal(err)
	}
	wantStatus(t, iphone.finish(lost, "a.jpg", photo, nil), http.StatusNotFound)
	wantStatus(t, iphone.tusDelete(lost), http.StatusNotFound)
	if err := os.Remove(filepath.Join(e.layout.UploadsDir(), path.Base(lost)+".info")); err != nil {
		t.Fatal(err)
	}

	// Limits: the size of one file, the bytes and the number of the unfinished ones.
	wantStatus(t, iphone.startUpload(maxUploadBytes+1), http.StatusRequestEntityTooLarge)
	for range maxOpenUploads {
		iphone.newUpload(10)
	}
	wantStatus(t, iphone.startUpload(10), http.StatusTooManyRequests)
	android.newUpload(10)
	var count int
	if err := e.pool.QueryRow(context.Background(), `SELECT count(*) FROM photos`).Scan(&count); err != nil || count != 1 {
		t.Errorf("%d photos, err = %v", count, err)
	}
}

// Switched off, the routes are not there, and a phone sends the file in one request.
func TestResumableUploadsSwitchedOff(t *testing.T) {
	e := setupWith(t, func(d *Deps) { d.ResumableUploads = false })
	e.addUser("anna", auth.RoleUser)
	iphone := pairPhone(t, e, e.loggedIn("anna"), "iPhone")
	wantStatus(t, iphone.startUpload(10), http.StatusNotFound)
}
