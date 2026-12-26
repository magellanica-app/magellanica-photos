package jobs_test

import (
	"context"
	"os"
	"testing"

	"github.com/magellanica-app/magellanica-photos/backend/internal/jobs"
)

func TestStuckAndFailedPhotosAreProcessedAgain(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	add := func(name string) int64 {
		t.Helper()
		file, err := os.Open("../media/testdata/" + name)
		if err != nil {
			t.Fatal(err)
		}
		defer file.Close()
		res, err := e.ingest.Import(ctx, e.owner, file, name)
		if err != nil {
			t.Fatal(err)
		}
		waitForStatus(t, e, res.Photo.ID, "ready")
		return res.Photo.ID
	}
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := e.pool.Exec(ctx, query, args...); err != nil {
			t.Fatal(err)
		}
	}
	lost, gaveUp, failed := add("landscape.jpg"), add("rotated.jpg"), add("landscape.png")
	// Left pending with no job, and with a job the queue gave up on.
	exec(`DELETE FROM river_job`)
	exec(`UPDATE photos SET status = 'pending' WHERE id IN ($1, $2)`, lost, gaveUp)
	exec(`INSERT INTO river_job (kind, args, queue, state, max_attempts, attempt, finalized_at)
	      VALUES ('process_photo', jsonb_build_object('photo_id', $1::bigint), 'default', 'discarded', 3, 3, now())`, gaveUp)
	exec(`UPDATE photos SET status = 'failed', error = 'permission denied' WHERE id = $1`, failed)

	if _, err := e.client.Insert(ctx, jobs.SweepStuckArgs{}, nil); err != nil {
		t.Fatal(err)
	}
	waitForStatus(t, e, lost, "ready")
	waitForStatus(t, e, gaveUp, "failed")

	queued, err := jobs.RetryFailed(ctx, e.pool)
	if err != nil || queued != 2 {
		t.Fatalf("RetryFailed = %d, %v; want 2", queued, err)
	}
	waitForStatus(t, e, gaveUp, "ready")
	waitForStatus(t, e, failed, "ready")
}
