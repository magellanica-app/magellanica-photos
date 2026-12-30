package jobs_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/magellanica-app/magellanica-photos/backend/internal/ingest"
	"github.com/magellanica-app/magellanica-photos/backend/internal/jobs"
	"github.com/magellanica-app/magellanica-photos/backend/internal/storage"
	"github.com/magellanica-app/magellanica-photos/backend/internal/store"
)

func upload(t *testing.T, e env, file string) store.Photo {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "media", "testdata", file))
	if err != nil {
		t.Fatal(err)
	}
	res, err := e.ingest.Ingest(context.Background(), e.owner, bytes.NewReader(data), file, ingest.PriorityInteractive)
	if err != nil {
		t.Fatal(err)
	}
	return res.Photo
}

func TestProcessVideo(t *testing.T) {
	e := setup(t)
	tests := []struct {
		file          string
		mime          string
		width, height int32
		takenAt       string
	}{
		{"video.mp4", "video/mp4", 240, 320, "2024-06-01T08:00:00Z"},
		{"video.mov", "video/quicktime", 320, 240, "2024-05-01T10:00:00Z"},
	}
	for _, tt := range tests {
		t.Run(tt.file, func(t *testing.T) {
			uploaded := upload(t, e, tt.file)
			if uploaded.Mime != tt.mime {
				t.Errorf("mime = %s, want %s", uploaded.Mime, tt.mime)
			}
			photo := waitForStatus(t, e, uploaded.ID, "ready")
			if *photo.Width != tt.width || *photo.Height != tt.height {
				t.Errorf("size = %dx%d, want %dx%d", *photo.Width, *photo.Height, tt.width, tt.height)
			}
			if photo.Duration == nil || *photo.Duration != 2 {
				t.Errorf("duration = %v, want 2", photo.Duration)
			}
			if photo.TakenAt == nil || photo.TakenAt.UTC().Format(time.RFC3339) != tt.takenAt {
				t.Errorf("taken at %v, want %s", photo.TakenAt, tt.takenAt)
			}
			if photo.HasMotion {
				t.Error("a video has motion")
			}
			for _, kind := range []string{storage.PreviewGrid, storage.PreviewViewer} {
				if _, err := os.Stat(e.layout.Preview(photo.ID, kind, *photo.PreviewFormat)); err != nil {
					t.Error(err)
				}
			}
			if filepath.Ext(e.layout.Original(photo.OwnerID, photo.Sha256, photo.Mime)) == "" {
				t.Error("the original has no extension")
			}
		})
	}
}

func TestProcessAdditionalVideoFormats(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	fixture := func(name string) []byte {
		t.Helper()
		data, err := os.ReadFile(filepath.Join("..", "media", "testdata", name))
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	xavc := fixture("video.mp4")
	copy(xavc[8:12], "XAVC")
	legacy := fixture("video.mov")
	// Replacing ftyp with padding keeps the movie's absolute chunk offsets.
	copy(legacy[4:8], "free")

	tests := []struct {
		name, mime string
		data       []byte
	}{
		{"sony.mp4", "video/mp4", xavc},
		{"legacy.mov", "video/quicktime", legacy},
		{"phone.3gp", "video/3gpp", fixture("phone.3gp")},
		{"camera.avi", "video/x-msvideo", fixture("camera.avi")},
		{"film.mkv", "video/x-matroska", fixture("film.mkv")},
		{"camcorder.mts", "video/mp2t", fixture("camcorder.mts")},
		{"sorenson.mov", "video/quicktime", fixture("sorenson.mov")},
		{"cinepak.mov", "video/quicktime", fixture("cinepak.mov")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res, err := e.ingest.Import(ctx, e.owner, bytes.NewReader(tt.data), tt.name)
			if err != nil {
				t.Fatal(err)
			}
			photo := waitForStatus(t, e, res.Photo.ID, "ready")
			if photo.Mime != tt.mime {
				t.Errorf("MIME = %q, want %q", photo.Mime, tt.mime)
			}
			path := e.layout.Original(photo.OwnerID, photo.Sha256, photo.Mime)
			if filepath.Ext(path) != filepath.Ext(tt.name) {
				t.Errorf("unexpected extension for original %q", path)
			}
			original, err := os.ReadFile(path)
			if err != nil || !bytes.Equal(original, tt.data) {
				t.Fatalf("read stored original: bytes match = %v, error = %v", bytes.Equal(original, tt.data), err)
			}
			if photo.PreviewFormat == nil {
				t.Fatal("video has no preview format")
			}
			if _, err := os.Stat(e.layout.Preview(photo.ID, storage.PreviewGrid, *photo.PreviewFormat)); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestBrokenVideoFailsWithoutRetrying(t *testing.T) {
	e := setup(t)
	broken := append([]byte("\x00\x00\x00\x14ftypisom\x00\x00\x00\x00isom"), bytes.Repeat([]byte("garbage"), 100)...)
	res, err := e.ingest.Ingest(context.Background(), e.owner, bytes.NewReader(broken), "broken.mp4", ingest.PriorityInteractive)
	if err != nil {
		t.Fatal(err)
	}
	if photo := waitForStatus(t, e, res.Photo.ID, "failed"); photo.Error == nil {
		t.Error("the failure has no error message")
	}
}

func TestMotionPhoto(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	var photo store.Photo
	for _, file := range []string{"huawei.jpg", "microvideo.jpg", "motion.jpg"} {
		photo = waitForStatus(t, e, upload(t, e, file).ID, "ready")
		if !photo.HasMotion || photo.Duration != nil {
			t.Fatalf("%s: has motion = %v, duration = %v", file, photo.HasMotion, photo.Duration)
		}
		video, err := os.ReadFile(e.layout.Motion(photo.ID))
		if err != nil {
			t.Fatal(err)
		}
		if string(video[4:8]) != "ftyp" {
			t.Errorf("%s: the motion file is not an MP4", file)
		}
	}

	plain := waitForStatus(t, e, upload(t, e, "landscape.jpg").ID, "ready")
	if plain.HasMotion {
		t.Error("a plain photo has motion")
	}

	// Purging removes the motion with the previews.
	if err := e.queries.TrashPhotos(ctx, store.TrashPhotosParams{Ids: []int64{photo.ID}, ActorID: e.owner}); err != nil {
		t.Fatal(err)
	}
	if err := e.ingest.Purge(ctx, e.owner, photo.ID, ingest.PurgeOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(e.layout.Motion(photo.ID)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the motion file is still there: %v", err)
	}
	purged, err := e.queries.GetPhoto(ctx, photo.ID)
	if err != nil {
		t.Fatal(err)
	}
	if purged.HasMotion {
		t.Error("a purged photo keeps has_motion")
	}
}

// Each kind of file has its own limit. The limits are small here so that the
// test writes little.
func TestUploadLimits(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	photo, err := os.ReadFile(filepath.Join("..", "media", "testdata", "landscape.jpg"))
	if err != nil {
		t.Fatal(err)
	}
	video, err := os.ReadFile(filepath.Join("..", "media", "testdata", "video.mp4"))
	if err != nil {
		t.Fatal(err)
	}
	service := *e.ingest
	service.PhotoLimit = int64(len(photo)) - 1
	service.VideoLimit = int64(len(video))

	if _, err := service.Ingest(ctx, e.owner, bytes.NewReader(photo), "a.jpg", ingest.PriorityInteractive); err != ingest.ErrTooLarge {
		t.Errorf("photo over its limit: err = %v, want ErrTooLarge", err)
	}
	if _, err := service.Receive(ctx, e.owner, bytes.NewReader(photo), "a.jpg", nil); err != ingest.ErrTooLarge {
		t.Errorf("photo over its limit over WebDAV: err = %v, want ErrTooLarge", err)
	}
	// A video of exactly its limit fits.
	if _, err := service.Ingest(ctx, e.owner, bytes.NewReader(video), "v.mp4", ingest.PriorityInteractive); err != nil {
		t.Errorf("video at its limit: %v", err)
	}
	// A folder scan has no limit.
	if _, err := service.Import(ctx, e.owner, bytes.NewReader(photo), "a.jpg"); err != nil {
		t.Errorf("folder scan: %v", err)
	}

	temp, err := os.ReadDir(e.layout.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if len(temp) != 0 {
		t.Errorf("%d temporary files were left behind", len(temp))
	}
}

// Motion photos processed before motion was kept get it from their stored
// tags, without new previews.
func TestBackfillMotion(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	var photos []store.Photo
	for _, file := range []string{"motion.jpg", "microvideo.jpg"} {
		photo := waitForStatus(t, e, upload(t, e, file).ID, "ready")
		photos = append(photos, photo)
		// As an earlier version left it.
		if _, err := e.pool.Exec(ctx, `UPDATE photos SET has_motion = false WHERE id = $1`, photo.ID); err != nil {
			t.Fatal(err)
		}
		if err := os.Remove(e.layout.Motion(photo.ID)); err != nil {
			t.Fatal(err)
		}
	}
	plain := waitForStatus(t, e, upload(t, e, "landscape.jpg").ID, "ready")

	if _, err := e.ingest.Jobs.Insert(ctx, jobs.BackfillMotionArgs{}, nil); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(30 * time.Second)
	for _, photo := range photos {
		for {
			current, err := e.queries.GetPhoto(ctx, photo.ID)
			if err != nil {
				t.Fatal(err)
			}
			if current.HasMotion {
				if current.PreviewVersion != photo.PreviewVersion {
					t.Error("the backfill made new previews")
				}
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("the motion of photo %d was not backfilled", photo.ID)
			}
			time.Sleep(50 * time.Millisecond)
		}
		if _, err := os.Stat(e.layout.Motion(photo.ID)); err != nil {
			t.Error(err)
		}
	}
	if current, _ := e.queries.GetPhoto(ctx, plain.ID); current.HasMotion {
		t.Error("a plain photo got motion")
	}
}

// Processing records whether a video is HDR, and the backfill probes the
// videos processed before it did, without new previews.
func TestVideoHDR(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	want := map[int64]bool{}
	var videos []store.Photo
	for _, tt := range []struct {
		file string
		hdr  bool
	}{{"hdr.mp4", true}, {"video.mp4", false}} {
		video := waitForStatus(t, e, upload(t, e, tt.file).ID, "ready")
		if video.Hdr == nil || *video.Hdr != tt.hdr {
			t.Errorf("%s: hdr = %v, want %v", tt.file, video.Hdr, tt.hdr)
		}
		want[video.ID] = tt.hdr
		videos = append(videos, video)
	}
	photo := waitForStatus(t, e, upload(t, e, "landscape.jpg").ID, "ready")
	if photo.Hdr != nil {
		t.Errorf("hdr of a photo = %v, want null", *photo.Hdr)
	}

	// As an earlier version left them.
	if _, err := e.pool.Exec(ctx, `UPDATE photos SET hdr = NULL`); err != nil {
		t.Fatal(err)
	}
	if _, err := e.ingest.Jobs.Insert(ctx, jobs.BackfillVideoHDRArgs{}, nil); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(30 * time.Second)
	for _, video := range videos {
		for {
			current, err := e.queries.GetPhoto(ctx, video.ID)
			if err != nil {
				t.Fatal(err)
			}
			if current.Hdr != nil {
				if *current.Hdr != want[video.ID] {
					t.Errorf("backfilled hdr of %d = %v, want %v", video.ID, *current.Hdr, want[video.ID])
				}
				if current.PreviewVersion != video.PreviewVersion {
					t.Error("the backfill made new previews")
				}
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("the hdr of video %d was not backfilled", video.ID)
			}
			time.Sleep(50 * time.Millisecond)
		}
	}
	if current, _ := e.queries.GetPhoto(ctx, photo.ID); current.Hdr != nil {
		t.Error("the backfill probed a photo")
	}
}

// The video of a Live Photo that comes after its photo is paired when it is
// processed, and the photo keeps the video as its motion when its previews
// are made again. The fixture photo cannot carry Apple's maker notes, so the
// photo gets its identifier in the database, as reading them would leave it.
func TestLivePhotoPairsWhenProcessed(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	still := waitForStatus(t, e, upload(t, e, "landscape.jpg").ID, "ready")
	_, err := e.pool.Exec(ctx, `UPDATE photos SET exif = exif || '{"ContentIdentifier": "LIVE-1"}' WHERE id = $1`, still.ID)
	if err != nil {
		t.Fatal(err)
	}

	path := filepath.Join(t.TempDir(), "live.mov")
	data, err := os.ReadFile(filepath.Join("..", "media", "testdata", "video.mov"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command("exiftool", "-q", "-overwrite_original", "-Keys:ContentIdentifier=LIVE-1", path).CombinedOutput()
	if err != nil {
		t.Fatalf("exiftool: %v: %s", err, out)
	}
	data, err = os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	res, err := e.ingest.Ingest(ctx, e.owner, bytes.NewReader(data), "live.mov", ingest.PriorityInteractive)
	if err != nil {
		t.Fatal(err)
	}
	video := waitForStatus(t, e, res.Photo.ID, "ready")
	if video.ContentIdentifier == nil || *video.ContentIdentifier != "LIVE-1" {
		t.Fatalf("content identifier = %v", video.ContentIdentifier)
	}
	// Pairing follows the update that marks the video ready.
	deadline := time.Now().Add(10 * time.Second)
	shown := liveShownID(t, e.queries, video.ID)
	for shown == nil && time.Now().Before(deadline) {
		time.Sleep(50 * time.Millisecond)
		shown = liveShownID(t, e.queries, video.ID)
	}
	if shown == nil || *shown != still.ID {
		t.Fatalf("live photo = %v, want %d", shown, still.ID)
	}
	if still, err = e.queries.GetPhoto(ctx, still.ID); err != nil || !still.HasMotion {
		t.Fatalf("has motion = %v, err = %v", still.HasMotion, err)
	}

	if _, err := e.ingest.Jobs.Insert(ctx, jobs.RenderPreviewsArgs{PhotoID: still.ID}, nil); err != nil {
		t.Fatal(err)
	}
	deadline = time.Now().Add(30 * time.Second)
	for {
		current, err := e.queries.GetPhoto(ctx, still.ID)
		if err != nil {
			t.Fatal(err)
		}
		if current.PreviewVersion != still.PreviewVersion {
			if !current.HasMotion {
				t.Error("the photo lost its video with new previews")
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the previews were not made again")
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// The periodic job pairs files processed before the application paired them,
// one photo with one video, and only those of the same owner.
func TestPairLivePhotosJob(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	other, err := e.queries.CreateUser(ctx, store.CreateUserParams{Login: "boris", PasswordHash: "x", Role: "user"})
	if err != nil {
		t.Fatal(err)
	}
	photo := waitForStatus(t, e, upload(t, e, "landscape.jpg").ID, "ready")
	second := waitForStatus(t, e, upload(t, e, "landscape.heic").ID, "ready")
	mov := waitForStatus(t, e, upload(t, e, "video.mov").ID, "ready")
	mp4 := waitForStatus(t, e, upload(t, e, "video.mp4").ID, "ready")
	data, err := os.ReadFile(filepath.Join("..", "media", "testdata", "rotated.jpg"))
	if err != nil {
		t.Fatal(err)
	}
	res, err := e.ingest.Ingest(ctx, other.ID, bytes.NewReader(data), "rotated.jpg", ingest.PriorityInteractive)
	if err != nil {
		t.Fatal(err)
	}
	stranger := waitForStatus(t, e, res.Photo.ID, "ready")
	_, err = e.pool.Exec(ctx, `UPDATE photos SET exif = exif || '{"ContentIdentifier": "LIVE-2"}' WHERE id = ANY ($1)`,
		[]int64{photo.ID, second.ID, mov.ID, stranger.ID})
	if err != nil {
		t.Fatal(err)
	}

	if _, err := e.ingest.Jobs.Insert(ctx, jobs.PairLivePhotosArgs{}, nil); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(30 * time.Second)
	for {
		if shown := liveShownID(t, e.queries, mov.ID); shown != nil {
			if *shown != photo.ID {
				t.Errorf("the video paired with %d, want the oldest photo %d", *shown, photo.ID)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the video was not paired")
		}
		time.Sleep(50 * time.Millisecond)
	}
	for _, id := range []int64{second.ID, stranger.ID, mp4.ID} {
		current, err := e.queries.GetPhoto(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		if current.HasMotion || liveShownID(t, e.queries, id) != nil {
			t.Errorf("photo %d was paired", id)
		}
	}

	// Another run finds nothing left to pair.
	if paired, err := jobs.PairLivePhotos(ctx, e.pool, nil, nil); err != nil || paired != 0 {
		t.Errorf("paired %d again, err = %v", paired, err)
	}
}

// liveShownID returns the photo a file is hidden under as the video of its
// Live Photo, or nil.
func liveShownID(t *testing.T, queries *store.Queries, id int64) *int64 {
	t.Helper()
	link, err := queries.GetLinkAbove(context.Background(), id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	return &link.ShownID
}
