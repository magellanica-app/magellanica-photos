package api

import (
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/magellanica-app/magellanica-photos/backend/internal/auth"
)

// locatedVideo returns a sample video with the place it was shot and the phone in its tags.
func locatedVideo(t *testing.T) []byte {
	t.Helper()
	out := filepath.Join(t.TempDir(), "located.mov")
	cmd := exec.Command("ffmpeg", "-v", "error", "-i", filepath.Join("..", "media", "testdata", "video.mov"),
		"-map", "0", "-c", "copy", "-metadata", "location=+48.8584+002.2945/", "-metadata", "model=iPhone 15",
		"-f", "mov", out)
	if msg, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("make a located video: %v: %s", err, msg)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func downloadURL(id int64, variant string) string {
	return "/api/v1/photos/" + itoa(id) + "/download?variant=" + variant
}

// wantFile checks a download's status, file name and, when body is set, its content.
func wantFile(t *testing.T, res *http.Response, name, body string) []byte {
	t.Helper()
	wantStatus(t, res, http.StatusOK)
	if got := res.Header.Get("Content-Disposition"); got != `attachment; filename=`+name {
		t.Errorf("Content-Disposition = %q, want the name %s", got, name)
	}
	data, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	if body != "" && string(data) != body {
		t.Errorf("body = %q, want %q", data, body)
	}
	return data
}

func TestDownload(t *testing.T) {
	e := setup(t)
	e.addUser("anna", auth.RoleUser)
	boris := e.addUser("boris", auth.RoleUser)
	e.addUser("vera", auth.RoleUser)
	anna, borisB, vera := e.loggedIn("anna"), e.loggedIn("boris"), e.loggedIn("vera")

	located := locatedVideo(t)
	video := decode[uploadResult](t, anna.uploadBytes("IMG_0001.mov", located)).Photo.ID
	photo := decode[uploadResult](t, anna.upload("landscape.jpg")).Photo.ID
	markReady(t, e, video)
	markReady(t, e, photo)

	// The owner chooses.
	wantFile(t, anna.get(downloadURL(photo, "original")), "landscape.jpg", "")
	wantFile(t, anna.get(downloadURL(photo, "preview")), "landscape.webp", "preview")
	if got := wantFile(t, anna.get(downloadURL(video, "original")), "IMG_0001.mov", ""); len(got) != len(located) {
		t.Errorf("the original is %d bytes, want %d", len(got), len(located))
	}
	clean := wantFile(t, anna.get(downloadURL(video, "clean")), "IMG_0001.mov", "")
	if len(clean) == 0 || strings.Contains(string(clean), "48.8584") || strings.Contains(string(clean), "iPhone") {
		t.Errorf("the download without metadata holds the place or the phone (%d bytes)", len(clean))
	}
	path := filepath.Join(t.TempDir(), "clean.mov")
	if err := os.WriteFile(path, clean, 0o600); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("ffprobe", "-v", "error", "-show_streams", path).CombinedOutput(); err != nil || !strings.Contains(string(out), "codec_type=video") {
		t.Errorf("the download is no video: %v: %s", err, out)
	}
	for _, bad := range []string{downloadURL(video, "preview"), downloadURL(photo, "clean"), downloadURL(photo, "exif")} {
		wantStatus(t, anna.get(bad), http.StatusBadRequest)
	}

	// A stored version is sent as it is.
	setClean(t, e, video, "ready", []byte("stored"))
	wantFile(t, anna.get(downloadURL(video, "clean")), "IMG_0001.mov", "stored")

	// Others who see the photos get them without metadata only.
	for _, id := range []int64{video, photo} {
		sharePhoto(t, anna, id, map[string]any{"add": []int64{boris.ID}})
		wantStatus(t, borisB.get(downloadURL(id, "original")), http.StatusForbidden)
		wantStatus(t, borisB.get("/api/v1/photos/"+itoa(id)+"/original"), http.StatusForbidden)
		wantStatus(t, vera.get(downloadURL(id, "preview")), http.StatusNotFound)
	}
	wantFile(t, borisB.get(downloadURL(photo, "preview")), "landscape.webp", "preview")
	wantFile(t, borisB.get(downloadURL(video, "clean")), "IMG_0001.mov", "stored")
}

// Others than the owner play a video without its metadata, made when first asked for.
func TestVideoPlaybackWithoutMetadata(t *testing.T) {
	e := setup(t)
	e.addUser("anna", auth.RoleUser)
	boris := e.addUser("boris", auth.RoleUser)
	anna, borisB := e.loggedIn("anna"), e.loggedIn("boris")
	video := decode[uploadResult](t, anna.uploadBytes("IMG_0002.mov", locatedVideo(t))).Photo
	markReady(t, e, video.ID)
	sharePhoto(t, anna, video.ID, map[string]any{"add": []int64{boris.ID}})
	path := "/api/v1/photos/" + itoa(video.ID) + "/video"

	if body, _ := io.ReadAll(anna.get(path).Body); int64(len(body)) != video.Size {
		t.Errorf("the owner plays %d bytes, want the original's %d", len(body), video.Size)
	}
	wantStatus(t, borisB.get(path), http.StatusServiceUnavailable)

	// Asking for a copy asks for the version without metadata too, as the viewer does.
	res := borisB.json(http.MethodPost, "/api/v1/photos/"+itoa(video.ID)+"/copy", nil)
	if got := decode[map[string]bool](t, res); !got["queued"] {
		t.Error("nothing is coming for boris")
	}
	if got := countJobs(t, e, "clean_video"); got != 1 {
		t.Errorf("%d jobs queued, want 1", got)
	}
	setClean(t, e, video.ID, "ready", []byte("clean"))
	if body, _ := io.ReadAll(borisB.get(path).Body); string(body) != "clean" {
		t.Errorf("boris plays %q, want the version without metadata", body)
	}
	if got := decode[photoJSON](t, borisB.get("/api/v1/photos/"+itoa(video.ID))); got.CleanVideo == nil || *got.CleanVideo != "ready" {
		t.Errorf("cleanVideo = %v", got.CleanVideo)
	}
}
