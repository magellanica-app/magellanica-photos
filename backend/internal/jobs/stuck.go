package jobs

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	"github.com/magellanica-app/magellanica-photos/backend/internal/store"
)

// How often photos that no job is going to process are looked for.
const stuckInterval = 5 * time.Minute

// The photos with a process_photo job in one of these states. The queries read the queue's own
// table, which sqlc does not know. They collect the ids once: a lookup for each photo took a
// minute with 100,000 of them waiting.
const (
	liveJobs = `SELECT (args->>'photo_id')::bigint AS id FROM river_job
	WHERE kind = 'process_photo' AND state IN ('available', 'pending', 'retryable', 'running', 'scheduled')`
	endedJobs = `SELECT (args->>'photo_id')::bigint AS id FROM river_job
	WHERE kind = 'process_photo' AND state IN ('cancelled', 'discarded')`
)

// Failed photos that are not queued already.
const failedPhotos = `WITH live AS (` + liveJobs + `)
SELECT p.id FROM photos p
WHERE p.status = 'failed' AND p.purged_at IS NULL
  AND NOT EXISTS (SELECT 1 FROM live WHERE live.id = p.id) ORDER BY p.id`

// Photos still to be processed that no job is going to process, and whether the queue stopped
// trying rather than lost the job. A trashed photo of a library folder may wait for its file
// without a job.
const stuckPhotos = `WITH live AS (` + liveJobs + `), ended AS (` + endedJobs + `)
SELECT p.id, EXISTS (SELECT 1 FROM ended WHERE ended.id = p.id)
FROM photos p
WHERE p.status = 'pending' AND p.purged_at IS NULL AND (p.deleted_at IS NULL OR p.source_path IS NULL)
  AND NOT EXISTS (SELECT 1 FROM live WHERE live.id = p.id) ORDER BY p.id`

// SweepStuckArgs queues the looking for photos left pending: by a job that ran out of attempts
// without saying so, as after crashes, or by a job that is gone.
type SweepStuckArgs struct{}

// Kind implements river.JobArgs.
func (SweepStuckArgs) Kind() string { return "sweep_stuck" }

// InsertOpts implements river.JobArgsWithInsertOpts. A sweep still waiting is not queued again.
func (SweepStuckArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{UniqueOpts: RenderGridArgs{}.InsertOpts().UniqueOpts}
}

type sweepStuckWorker struct {
	river.WorkerDefaults[SweepStuckArgs]
	pool *pgxpool.Pool
}

// Timeout gives a large library room: the default is a minute.
func (w *sweepStuckWorker) Timeout(*river.Job[SweepStuckArgs]) time.Duration { return 10 * time.Minute }

func (w *sweepStuckWorker) Work(ctx context.Context, _ *river.Job[SweepStuckArgs]) error {
	rows, err := w.pool.Query(ctx, stuckPhotos)
	if err != nil {
		return fmt.Errorf("list stuck photos: %w", err)
	}
	type stuck struct {
		ID     int64
		GaveUp bool
	}
	photos, err := pgx.CollectRows(rows, pgx.RowToStructByPos[stuck])
	if err != nil {
		return fmt.Errorf("list stuck photos: %w", err)
	}
	queries := store.New(w.pool)
	var again []int64
	for _, p := range photos {
		if !p.GaveUp {
			again = append(again, p.ID)
			continue
		}
		// Queuing it once more could crash the application again, for good: the photo shows
		// as failed instead, and can be retried by hand.
		message := "processing stopped before it finished, too many times"
		if err := queries.MarkPhotoFailed(ctx, store.MarkPhotoFailedParams{ID: p.ID, Error: &message}); err != nil {
			return fmt.Errorf("mark photo failed: %w", err)
		}
	}
	return queuePhotos(ctx, w.pool, again, func(id int64) river.JobArgs { return ProcessPhotoArgs{PhotoID: id} })
}

// RetryFailed queues the processing of every failed photo again and returns how many.
func RetryFailed(ctx context.Context, pool *pgxpool.Pool) (int, error) {
	rows, err := pool.Query(ctx, failedPhotos)
	if err != nil {
		return 0, fmt.Errorf("list failed photos: %w", err)
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		return 0, fmt.Errorf("list failed photos: %w", err)
	}
	return len(ids), queuePhotos(ctx, pool, ids, func(id int64) river.JobArgs { return ProcessPhotoArgs{PhotoID: id} })
}
