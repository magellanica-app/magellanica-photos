package jobs_test

import (
	"bytes"
	"context"
	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/davidbyttow/govips/v2/vips"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/magellanica-app/magellanica-photos/backend/internal/ingest"
	"github.com/magellanica-app/magellanica-photos/backend/internal/jobs"
	"github.com/magellanica-app/magellanica-photos/backend/internal/media"
	"github.com/magellanica-app/magellanica-photos/backend/internal/metadata"
	"github.com/magellanica-app/magellanica-photos/backend/internal/parse"
	"github.com/magellanica-app/magellanica-photos/backend/internal/storage"
	"github.com/magellanica-app/magellanica-photos/backend/internal/store"
	"github.com/magellanica-app/magellanica-photos/backend/internal/testdb"
)

func TestMain(m *testing.M) {
	if err := media.Startup(); err != nil {
		panic(err)
	}
	os.Exit(m.Run())
}

type env struct {
	pool    *pgxpool.Pool
	queries *store.Queries
	layout  storage.Layout
	ingest  *ingest.Service
	owner   int64
	client  *river.Client[pgx.Tx]
}

func setup(t *testing.T) env {
	t.Helper()
	return setupWith(t, func(p parse.Parser) parse.Parser { return p })
}

// setupWith lets a test come between the jobs and the reading of files.
func setupWith(t *testing.T, wrap func(parse.Parser) parse.Parser) env {
	t.Helper()
	ctx := context.Background()
	pool := testdb.New(t)

	layout := storage.Layout{Library: t.TempDir(), Cache: t.TempDir(), Folders: t.TempDir()}
	if err := layout.Ensure(); err != nil {
		t.Fatal(err)
	}
	reader, err := metadata.NewReader()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { reader.Close() })

	client, err := jobs.NewClient(pool, jobs.Config{Layout: layout, Parser: wrap(&parse.Local{Metadata: reader}), Workers: 2})
	if err != nil {
		t.Fatal(err)
	}
	if err := client.Start(ctx); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := client.Stop(ctx); err != nil {
			t.Error(err)
		}
	})

	queries := store.New(pool)
	user, err := queries.CreateUser(ctx, store.CreateUserParams{Login: "anna", PasswordHash: "x", Role: "user"})
	if err != nil {
		t.Fatal(err)
	}
	return env{pool, queries, layout, &ingest.Service{Pool: pool, Jobs: client, Layout: layout}, user.ID, client}
}

func waitForStatus(t *testing.T, e env, id int64, status string) store.Photo {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		photo, err := e.queries.GetPhoto(context.Background(), id)
		if err != nil {
			t.Fatal(err)
		}
		if photo.Status == status {
			return photo
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("photo %d did not reach status %s", id, status)
	return store.Photo{}
}

func TestProcessPhoto(t *testing.T) {
	e := setup(t)
	tests := []struct {
		file          string
		mime          string
		width, height int32
	}{
		{"landscape.jpg", "image/jpeg", 800, 600},
		{"landscape.png", "image/png", 800, 600},
		{"landscape.webp", "image/webp", 800, 600},
		{"landscape.heic", "image/heic", 800, 600},
		{"rotated.jpg", "image/jpeg", 600, 800},
	}
	for _, tt := range tests {
		t.Run(tt.file, func(t *testing.T) {
			data, err := os.ReadFile(filepath.Join("..", "media", "testdata", tt.file))
			if err != nil {
				t.Fatal(err)
			}
			res, err := e.ingest.Ingest(context.Background(), e.owner, bytes.NewReader(data), tt.file, ingest.PriorityInteractive)
			if err != nil {
				t.Fatal(err)
			}
			if res.Photo.Mime != tt.mime {
				t.Errorf("mime = %s, want %s", res.Photo.Mime, tt.mime)
			}

			photo := waitForStatus(t, e, res.Photo.ID, "ready")
			if *photo.Width != tt.width || *photo.Height != tt.height {
				t.Errorf("size = %dx%d, want %dx%d", *photo.Width, *photo.Height, tt.width, tt.height)
			}
			for _, kind := range []string{storage.PreviewGrid, storage.PreviewViewer} {
				if _, err := os.Stat(e.layout.Preview(photo.ID, kind, *photo.PreviewFormat)); err != nil {
					t.Error(err)
				}
			}
			original, err := os.ReadFile(e.layout.Original(photo.OwnerID, photo.Sha256, photo.Mime))
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(original, data) {
				t.Error("the stored original differs from the upload")
			}
		})
	}
}

func TestProcessPhotoUsesCurrentSettings(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	ingestFile := func(name string) store.Photo {
		t.Helper()
		data, err := os.ReadFile(filepath.Join("..", "media", "testdata", name))
		if err != nil {
			t.Fatal(err)
		}
		res, err := e.ingest.Ingest(ctx, e.owner, bytes.NewReader(data), name, ingest.PriorityInteractive)
		if err != nil {
			t.Fatal(err)
		}
		return waitForStatus(t, e, res.Photo.ID, "ready")
	}

	before := ingestFile("landscape.jpg")
	if *before.PreviewFormat != string(media.WebP) {
		t.Errorf("default format = %s, want webp", *before.PreviewFormat)
	}

	_, err := e.queries.UpdatePreviewSettings(ctx, store.UpdatePreviewSettingsParams{
		Format: string(media.JPEG), WebpQuality: 75, WebpEffort: 2, JpegQuality: 60, GridEdge: 200, ViewerEdge: 1024,
	})
	if err != nil {
		t.Fatal(err)
	}

	after := ingestFile("large.jpg")
	if *after.PreviewFormat != string(media.JPEG) {
		t.Errorf("format = %s, want jpeg", *after.PreviewFormat)
	}
	for kind, width := range map[string]int{storage.PreviewViewer: 1024, storage.PreviewGrid: 267} {
		image, err := vips.NewImageFromFile(e.layout.Preview(after.ID, kind, *after.PreviewFormat))
		if err != nil {
			t.Fatal(err)
		}
		if image.Width() != width {
			t.Errorf("%s width = %d, want %d", kind, image.Width(), width)
		}
		image.Close()
	}

	// The earlier photo keeps its previews, in the format recorded for it.
	if _, err := os.Stat(e.layout.Preview(before.ID, storage.PreviewViewer, *before.PreviewFormat)); err != nil {
		t.Error(err)
	}
}

func TestRenderGrid(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	data, err := os.ReadFile(filepath.Join("..", "media", "testdata", "landscape.jpg"))
	if err != nil {
		t.Fatal(err)
	}
	res, err := e.ingest.Ingest(ctx, e.owner, bytes.NewReader(data), "landscape.jpg", ingest.PriorityInteractive)
	if err != nil {
		t.Fatal(err)
	}
	photo := waitForStatus(t, e, res.Photo.ID, "ready")

	// A new format applies to new photos only: this one keeps WebP.
	_, err = e.queries.UpdatePreviewSettings(ctx, store.UpdatePreviewSettingsParams{
		Format: string(media.JPEG), WebpQuality: 75, WebpEffort: 2, JpegQuality: 80, GridEdge: 300, ViewerEdge: 2048,
	})
	if err != nil {
		t.Fatal(err)
	}
	count, err := jobs.QueueGridRenders(ctx, e.pool)
	if err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Errorf("queued %d photos, want 1", count)
	}

	first := photo.PreviewVersion
	deadline := time.Now().Add(30 * time.Second)
	for photo.PreviewVersion == first && time.Now().Before(deadline) {
		time.Sleep(50 * time.Millisecond)
		if photo, err = e.queries.GetPhoto(ctx, photo.ID); err != nil {
			t.Fatal(err)
		}
	}
	if photo.PreviewVersion != first+1 {
		t.Fatalf("preview version = %d, want %d", photo.PreviewVersion, first+1)
	}
	image, err := vips.NewImageFromFile(e.layout.Preview(photo.ID, storage.PreviewGrid, *photo.PreviewFormat))
	if err != nil {
		t.Fatal(err)
	}
	defer image.Close()
	if image.Width() != 400 || image.Height() != 300 || image.Format() != vips.ImageTypeWEBP {
		t.Errorf("grid preview = %dx%d %v, want 400x300 WebP", image.Width(), image.Height(), image.Format())
	}
}

func TestRenderPreviewsAfterRestore(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	ingestFile := func(name string) store.Photo {
		t.Helper()
		data, err := os.ReadFile(filepath.Join("..", "media", "testdata", name))
		if err != nil {
			t.Fatal(err)
		}
		res, err := e.ingest.Ingest(ctx, e.owner, bytes.NewReader(data), name, ingest.PriorityInteractive)
		if err != nil {
			t.Fatal(err)
		}
		return waitForStatus(t, e, res.Photo.ID, "ready")
	}
	photo := ingestFile("large.jpg")
	lost := ingestFile("landscape.jpg")

	// A restore with an empty preview folder, and an original lost since the dump.
	for _, p := range []store.Photo{photo, lost} {
		for _, kind := range []string{storage.PreviewViewer, storage.PreviewGrid} {
			if err := os.Remove(e.layout.Preview(p.ID, kind, *p.PreviewFormat)); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := os.Remove(e.layout.Original(lost.OwnerID, lost.Sha256, lost.Mime)); err != nil {
		t.Fatal(err)
	}
	_, err := e.queries.UpdatePreviewSettings(ctx, store.UpdatePreviewSettingsParams{
		Format: string(media.JPEG), WebpQuality: 75, WebpEffort: 2, JpegQuality: 80, GridEdge: 300, ViewerEdge: 1024,
	})
	if err != nil {
		t.Fatal(err)
	}

	count, err := jobs.QueuePreviewRenders(ctx, e.pool)
	if err != nil {
		t.Fatal(err)
	}
	if count != 2 {
		t.Errorf("queued %d photos, want 2", count)
	}

	first := photo.PreviewVersion
	deadline := time.Now().Add(30 * time.Second)
	for photo.PreviewVersion == first && time.Now().Before(deadline) {
		time.Sleep(50 * time.Millisecond)
		if photo, err = e.queries.GetPhoto(ctx, photo.ID); err != nil {
			t.Fatal(err)
		}
	}
	if photo.PreviewVersion != first+1 {
		t.Fatalf("preview version = %d, want %d", photo.PreviewVersion, first+1)
	}
	// Previews are made again with the current settings, including the format.
	if *photo.PreviewFormat != string(media.JPEG) {
		t.Errorf("format = %s, want jpeg", *photo.PreviewFormat)
	}
	for kind, width := range map[string]int{storage.PreviewViewer: 1024, storage.PreviewGrid: 400} {
		image, err := vips.NewImageFromFile(e.layout.Preview(photo.ID, kind, *photo.PreviewFormat))
		if err != nil {
			t.Fatal(err)
		}
		if image.Width() != width {
			t.Errorf("%s width = %d, want %d", kind, image.Width(), width)
		}
		image.Close()
	}

	lost = waitForStatus(t, e, lost.ID, "failed")
	if lost.Error == nil || *lost.Error == "" {
		t.Error("a photo without its original has no error")
	}
}

func TestProcessPhotoKeepsGPSInDatabaseOnly(t *testing.T) {
	e := setup(t)
	data, err := os.ReadFile(filepath.Join("..", "media", "testdata", "rotated.jpg"))
	if err != nil {
		t.Fatal(err)
	}
	res, err := e.ingest.Ingest(context.Background(), e.owner, bytes.NewReader(data), "rotated.jpg", ingest.PriorityInteractive)
	if err != nil {
		t.Fatal(err)
	}
	photo := waitForStatus(t, e, res.Photo.ID, "ready")
	if !bytes.Contains(photo.Exif, []byte("GPSLatitude")) {
		t.Errorf("exif has no GPS: %s", photo.Exif)
	}
	preview, err := os.ReadFile(e.layout.Preview(photo.ID, storage.PreviewViewer, *photo.PreviewFormat))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(preview, []byte("Exif")) {
		t.Error("the preview contains EXIF")
	}
}

func TestBrokenPhotoFailsWithoutRetrying(t *testing.T) {
	e := setup(t)
	broken := append([]byte{0xff, 0xd8, 0xff, 0xe0}, bytes.Repeat([]byte("garbage"), 100)...)
	res, err := e.ingest.Ingest(context.Background(), e.owner, bytes.NewReader(broken), "broken.jpg", ingest.PriorityInteractive)
	if err != nil {
		t.Fatal(err)
	}
	photo := waitForStatus(t, e, res.Photo.ID, "failed")
	if photo.Error == nil || *photo.Error == "" {
		t.Error("the failure has no error message")
	}

	var attempt int
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		var state string
		err := e.pool.QueryRow(context.Background(),
			`SELECT state, attempt FROM river_job WHERE kind = 'process_photo'`).Scan(&state, &attempt)
		if err != nil {
			t.Fatal(err)
		}
		if state == "cancelled" {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if attempt != 1 {
		t.Errorf("attempt = %d, want 1", attempt)
	}
}

func TestIngest(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	data, err := os.ReadFile(filepath.Join("..", "media", "testdata", "landscape.jpg"))
	if err != nil {
		t.Fatal(err)
	}

	first, err := e.ingest.Ingest(ctx, e.owner, bytes.NewReader(data), "dir/../a.jpg", ingest.PriorityInteractive)
	if err != nil {
		t.Fatal(err)
	}
	if first.Duplicate {
		t.Error("the first upload is marked as a duplicate")
	}
	if first.Photo.OriginalName != "a.jpg" {
		t.Errorf("name = %q", first.Photo.OriginalName)
	}

	second, err := e.ingest.Ingest(ctx, e.owner, bytes.NewReader(data), "b.jpg", ingest.PriorityInteractive)
	if err != nil {
		t.Fatal(err)
	}
	if !second.Duplicate || second.Photo.ID != first.Photo.ID {
		t.Errorf("second upload = %+v, want a duplicate of photo %d", second, first.Photo.ID)
	}

	other, err := e.queries.CreateUser(ctx, store.CreateUserParams{Login: "boris", PasswordHash: "x", Role: "user"})
	if err != nil {
		t.Fatal(err)
	}
	third, err := e.ingest.Ingest(ctx, other.ID, bytes.NewReader(data), "c.jpg", ingest.PriorityInteractive)
	if err != nil {
		t.Fatal(err)
	}
	if third.Duplicate {
		t.Error("deduplication crossed users")
	}

	_, err = e.ingest.Ingest(ctx, e.owner, bytes.NewReader([]byte("just some text")), "x.jpg", ingest.PriorityInteractive)
	if err != ingest.ErrUnsupported {
		t.Errorf("text file: err = %v, want ErrUnsupported", err)
	}

	temp, err := os.ReadDir(e.layout.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if len(temp) != 0 {
		t.Errorf("%d temporary files were left behind", len(temp))
	}
}

// A photo moved to the trash before processing still gets its previews, so that
// restoring it does not leave it pending forever.
func TestTrashedPhotoIsStillProcessed(t *testing.T) {
	e := setup(t)
	data, err := os.ReadFile(filepath.Join("..", "media", "testdata", "landscape.jpg"))
	if err != nil {
		t.Fatal(err)
	}
	res, err := e.ingest.Ingest(context.Background(), e.owner, bytes.NewReader(data), "landscape.jpg", ingest.PriorityInteractive)
	if err != nil {
		t.Fatal(err)
	}
	err = e.queries.TrashPhotos(context.Background(), store.TrashPhotosParams{Ids: []int64{res.Photo.ID}, ActorID: e.owner})
	if err != nil {
		t.Fatal(err)
	}
	if photo := waitForStatus(t, e, res.Photo.ID, "ready"); photo.DeletedAt == nil {
		t.Error("processing took the photo out of the trash")
	}
}

// An upload racing with a purge of the same file must not end with a record
// whose original is gone.
func TestPurgeAndUploadOfTheSameFile(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	data, err := os.ReadFile(filepath.Join("..", "media", "testdata", "landscape.jpg"))
	if err != nil {
		t.Fatal(err)
	}
	upload := func() (store.Photo, error) {
		res, err := e.ingest.Ingest(ctx, e.owner, bytes.NewReader(data), "landscape.jpg", ingest.PriorityInteractive)
		return res.Photo, err
	}
	for range 20 {
		photo, err := upload()
		if err != nil {
			t.Fatal(err)
		}
		if err := e.queries.TrashPhotos(ctx, store.TrashPhotosParams{Ids: []int64{photo.ID}, ActorID: e.owner}); err != nil {
			t.Fatal(err)
		}

		purged := make(chan error, 1)
		go func() { purged <- e.ingest.Purge(ctx, e.owner, photo.ID, ingest.PurgeOptions{}) }()
		current, err := upload()
		if err != nil {
			t.Fatal(err)
		}
		if err := <-purged; err != nil {
			t.Fatal(err)
		}

		// If the purge went second, the restored photo was out of its reach.
		if _, err := os.Stat(e.layout.Original(current.OwnerID, current.Sha256, current.Mime)); err != nil {
			t.Fatalf("photo %d has no original: %v", current.ID, err)
		}
		if _, err := e.queries.GetPhoto(ctx, current.ID); err != nil {
			t.Fatalf("photo %d has no record: %v", current.ID, err)
		}
	}
}

func TestRenderPreviewsKeepsTheRotation(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	data, err := os.ReadFile(filepath.Join("..", "media", "testdata", "landscape.jpg"))
	if err != nil {
		t.Fatal(err)
	}
	res, err := e.ingest.Ingest(ctx, e.owner, bytes.NewReader(data), "landscape.jpg", ingest.PriorityInteractive)
	if err != nil {
		t.Fatal(err)
	}
	photo := waitForStatus(t, e, res.Photo.ID, "ready")
	if _, err := e.pool.Exec(ctx, "UPDATE photos SET rotation=90 WHERE id=$1", photo.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := e.ingest.Jobs.Insert(ctx, jobs.RenderPreviewsArgs{PhotoID: photo.ID}, nil); err != nil {
		t.Fatal(err)
	}
	first := photo.PreviewVersion
	deadline := time.Now().Add(30 * time.Second)
	for photo.PreviewVersion == first && time.Now().Before(deadline) {
		time.Sleep(50 * time.Millisecond)
		if photo, err = e.queries.GetPhoto(ctx, photo.ID); err != nil {
			t.Fatal(err)
		}
	}
	if photo.PreviewRotation != 90 || *photo.Width != 600 || *photo.Height != 800 {
		t.Fatalf("preview rotation %d, size %dx%d, want 90 and 600x800", photo.PreviewRotation, *photo.Width, *photo.Height)
	}
	image, err := vips.NewImageFromFile(e.layout.Preview(photo.ID, storage.PreviewViewer, *photo.PreviewFormat))
	if err != nil {
		t.Fatal(err)
	}
	defer image.Close()
	if image.Width() >= image.Height() {
		t.Errorf("viewer preview %dx%d is not upright after a turn of 90", image.Width(), image.Height())
	}
}
