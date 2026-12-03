package transcode_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/magellanica-app/magellanica-photos/backend/internal/store"
	"github.com/magellanica-app/magellanica-photos/backend/internal/transcode"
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

func cleanIs(state string) func(store.Photo) bool {
	return func(p store.Photo) bool { return p.CleanVideo != nil && *p.CleanVideo == state }
}

// Without a transcoder, as on the public demo, a video still gets its version without metadata.
func TestCleanVideo(t *testing.T) {
	e := setup(t, transcode.ModeOff, false)
	ctx := context.Background()
	video := upload(t, e, "located.mov", locatedVideo(t))
	video = waitFor(t, e, video.ID, "processing", ready)
	if path, failed := e.service.Shared(video); path != "" || failed {
		t.Fatalf("Shared = %q, %v before anyone asked", path, failed)
	}
	if err := e.service.RequestClean(ctx, video); err != nil {
		t.Fatal(err)
	}
	video = waitFor(t, e, video.ID, "version without metadata", cleanIs(transcode.CleanReady))
	path, failed := e.service.Shared(video)
	if path != e.layout.Clean(video.ID) || failed {
		t.Fatalf("Shared = %q, %v", path, failed)
	}
	out, err := exec.Command("ffprobe", "-v", "error", "-show_format", "-show_streams", path).Output()
	if err != nil {
		t.Fatal(err)
	}
	for _, leak := range []string{"48.8584", "iPhone", "TAG:location"} {
		if strings.Contains(string(out), leak) {
			t.Errorf("the version without metadata holds %q:\n%s", leak, out)
		}
	}
	if len(e.fake.calls()) != 0 {
		t.Error("the transcoder was asked")
	}
}

// A version that cannot be made is marked failed, and not asked for again.
func TestCleanVideoFails(t *testing.T) {
	e := setup(t, transcode.ModeOff, false)
	ctx := context.Background()
	video := waitFor(t, e, upload(t, e, "video.mov", nil).ID, "processing", ready)
	original := e.layout.OriginalOf(video.OwnerID, video.Sha256, video.Mime, video.SourcePath)
	if err := os.WriteFile(original, []byte("broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := e.service.RequestClean(ctx, video); err != nil {
		t.Fatal(err)
	}
	video = waitFor(t, e, video.ID, "failure", cleanIs(transcode.CleanFailed))
	if path, failed := e.service.Shared(video); path != "" || !failed {
		t.Errorf("Shared = %q, %v, want a failure", path, failed)
	}
	if _, err := os.Stat(e.layout.Clean(video.ID)); !os.IsNotExist(err) {
		t.Error("a file was left for a failed version")
	}
}

// The versions played longest ago make room for a new one once their total reaches the limit.
func TestCleanVideosMakeRoom(t *testing.T) {
	e := setup(t, transcode.ModeOff, false)
	ctx := context.Background()
	e.service.CleanMax = 15_000 // One sample video fits, two do not.
	first := waitFor(t, e, upload(t, e, "video.mov", nil).ID, "processing", ready)
	second := waitFor(t, e, upload(t, e, "video.mp4", nil).ID, "processing", ready)

	if err := e.service.RequestClean(ctx, first); err != nil {
		t.Fatal(err)
	}
	first = waitFor(t, e, first.ID, "first version", cleanIs(transcode.CleanReady))
	if first.CleanSize == nil || *first.CleanSize == 0 || first.CleanUsedAt == nil {
		t.Errorf("size %v, used %v, want both recorded", first.CleanSize, first.CleanUsedAt)
	}
	if err := e.service.RequestClean(ctx, second); err != nil {
		t.Fatal(err)
	}
	waitFor(t, e, second.ID, "second version", cleanIs(transcode.CleanReady))
	first = waitFor(t, e, first.ID, "the first version to go", func(p store.Photo) bool { return p.CleanVideo == nil })
	if _, err := os.Stat(e.layout.Clean(first.ID)); !os.IsNotExist(err) {
		t.Error("the file of the version that made room is still there")
	}
	if _, err := os.Stat(e.layout.Clean(second.ID)); err != nil {
		t.Errorf("the new version: %v", err)
	}

	// Asked for again, the first is made again, and the second, now played longest ago, goes.
	if err := e.service.RequestClean(ctx, first); err != nil {
		t.Fatal(err)
	}
	waitFor(t, e, first.ID, "the first version again", cleanIs(transcode.CleanReady))
	waitFor(t, e, second.ID, "the second version to go", func(p store.Photo) bool { return p.CleanVideo == nil })
}

// A video larger than the whole limit gets no version.
func TestCleanVideoLargerThanTheLimit(t *testing.T) {
	e := setup(t, transcode.ModeOff, false)
	e.service.CleanMax = 1_000
	video := waitFor(t, e, upload(t, e, "video.mov", nil).ID, "processing", ready)
	if err := e.service.RequestClean(context.Background(), video); err != nil {
		t.Fatal(err)
	}
	waitFor(t, e, video.ID, "failure", cleanIs(transcode.CleanFailed))
	if _, err := os.Stat(e.layout.Clean(video.ID)); !os.IsNotExist(err) {
		t.Error("a version was made")
	}
}

// A disk too full for a version leaves the reserve alone, and the next request tries again.
func TestCleanVideoKeepsFreeSpace(t *testing.T) {
	e := setup(t, transcode.ModeOff, false)
	ctx := context.Background()
	var free atomic.Int64
	free.Store(2 << 30)
	e.service.FreeSpace = func(string) (int64, error) { return free.Load(), nil }
	e.service.CleanMinFree = 2 << 30 // The disk holds the reserve and nothing more.
	video := waitFor(t, e, upload(t, e, "video.mov", nil).ID, "processing", ready)
	if err := e.service.RequestClean(ctx, video); err != nil {
		t.Fatal(err)
	}
	video = waitFor(t, e, video.ID, "no room", cleanIs(transcode.CleanNoSpace))
	if path, failed := e.service.Shared(video); path != "" || !failed {
		t.Errorf("Shared = %q, %v, want nothing to play now", path, failed)
	}
	if _, err := os.Stat(e.layout.Clean(video.ID)); !os.IsNotExist(err) {
		t.Error("a version was made into the reserve")
	}

	// The job sets the state just before it ends, and a running job keeps another from being queued.
	deadline := time.Now().Add(10 * time.Second)
	for {
		var running int
		if err := e.pool.QueryRow(ctx, "SELECT count(*) FROM river_job WHERE kind = 'clean_video' AND state <> 'completed'").Scan(&running); err != nil {
			t.Fatal(err)
		}
		if running == 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the job did not end")
		}
		time.Sleep(20 * time.Millisecond)
	}
	free.Store(4 << 30)
	if err := e.service.RequestClean(ctx, video); err != nil {
		t.Fatal(err)
	}
	waitFor(t, e, video.ID, "the version once there is room", cleanIs(transcode.CleanReady))
}
