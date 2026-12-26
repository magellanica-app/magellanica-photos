package jobs_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/magellanica-app/magellanica-photos/backend/internal/disk"
	"github.com/magellanica-app/magellanica-photos/backend/internal/ingest"
	"github.com/magellanica-app/magellanica-photos/backend/internal/jobs"
	"github.com/magellanica-app/magellanica-photos/backend/internal/metadata"
	"github.com/magellanica-app/magellanica-photos/backend/internal/parse"
	"github.com/magellanica-app/magellanica-photos/backend/internal/storage"
	"github.com/magellanica-app/magellanica-photos/backend/internal/store"
	"github.com/magellanica-app/magellanica-photos/backend/internal/testdb"
)

// With a full cache the original is kept and its previews wait, without using up the attempts.
func TestPreviewsWaitForRoomInTheCache(t *testing.T) {
	ctx := context.Background()
	pool := testdb.New(t)
	layout := storage.Layout{Library: t.TempDir(), Cache: t.TempDir()}
	if err := layout.Ensure(); err != nil {
		t.Fatal(err)
	}
	reader, err := metadata.NewReader()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { reader.Close() })
	queries := store.New(pool)
	var free atomic.Int64
	monitor := &disk.Monitor{
		Queries: queries,
		Paths:   map[string]string{disk.Cache: layout.Cache},
		Measure: func(string) (disk.Usage, error) { return disk.Usage{Free: free.Load(), Total: 1 << 40}, nil },
	}
	client, err := jobs.NewClient(pool, jobs.Config{Layout: layout, Parser: &parse.Local{Metadata: reader}, Workers: 1, Disk: monitor})
	if err != nil {
		t.Fatal(err)
	}
	if err := client.Start(ctx); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { client.Stop(ctx) })
	user, err := queries.CreateUser(ctx, store.CreateUserParams{Login: "anna", PasswordHash: "x", Role: "user"})
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join("..", "media", "testdata", "landscape.jpg"))
	if err != nil {
		t.Fatal(err)
	}
	ingester := &ingest.Service{Pool: pool, Jobs: client, Layout: layout, Disk: monitor}
	res, err := ingester.Ingest(ctx, user.ID, bytes.NewReader(data), "a.jpg", ingest.PriorityInteractive)
	if err != nil {
		t.Fatal(err)
	}

	var state string
	var attempt int
	deadline := time.Now().Add(30 * time.Second)
	for state != "scheduled" {
		if time.Now().After(deadline) {
			t.Fatalf("the job was not put off: %s", state)
		}
		time.Sleep(50 * time.Millisecond)
		err := pool.QueryRow(ctx, "SELECT state, attempt FROM river_job WHERE kind = 'process_photo'").Scan(&state, &attempt)
		if err != nil {
			t.Fatal(err)
		}
	}
	if photo, err := queries.GetPhoto(ctx, res.Photo.ID); err != nil || photo.Status != "pending" || attempt != 0 {
		t.Fatalf("status = %s, attempt = %d, %v", photo.Status, attempt, err)
	}

	free.Store(1 << 40)
	if _, err := pool.Exec(ctx, "UPDATE river_job SET state = 'available', scheduled_at = now() WHERE kind = 'process_photo'"); err != nil {
		t.Fatal(err)
	}
	waitForStatus(t, env{pool, queries, layout, ingester, user.ID, client}, res.Photo.ID, "ready")
}
