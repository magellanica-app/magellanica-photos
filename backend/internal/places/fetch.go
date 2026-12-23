package places

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/magellanica-app/magellanica-photos/backend/internal/disk"
)

// Fetcher downloads the GeoNames files and loads them, for the command and for
// the job that an administrator starts.
type Fetcher struct {
	Pool *pgxpool.Pool
	// CacheDir holds the downloaded files while they are read. The names are
	// large, so they do not go to the small /tmp of the container.
	CacheDir  string
	Languages []string
	// Disk refuses a load while a volume is short of space.
	Disk *disk.Monitor
	// Source is where the files are, the GeoNames server when empty.
	Source string
}

// Run loads the places from downloaded files, which are removed afterwards,
// and tells how many there are.
func (f *Fetcher) Run(ctx context.Context, report func(step string)) (int, error) {
	if f.Disk != nil {
		room, err := f.Disk.Room(ctx, disk.Cache, disk.Database)
		if err != nil {
			return 0, err
		}
		if room < downloadSize {
			return 0, fmt.Errorf("%w: the places need %d MB above the reserve", disk.ErrNoSpace, downloadSize>>20)
		}
	}
	// A load that was killed leaves its files behind.
	left, err := filepath.Glob(filepath.Join(f.CacheDir, tempPattern))
	if err != nil {
		return 0, err
	}
	for _, dir := range left {
		if err := os.RemoveAll(dir); err != nil {
			return 0, err
		}
	}
	dir, err := os.MkdirTemp(f.CacheDir, tempPattern)
	if err != nil {
		return 0, err
	}
	defer os.RemoveAll(dir)
	source := f.Source
	if source == "" {
		source = Source
	}
	err = Download(ctx, http.DefaultClient, source, dir, func(file string) { report("Downloading " + file) })
	if err != nil {
		return 0, err
	}
	report("Loading the places, which takes a few minutes")
	return Load(ctx, f.Pool, dir, f.Languages)
}

const (
	tempPattern = "places-*"
	// downloadSize is the room a download and load need, with space to spare.
	downloadSize = 500 << 20
	loadTimeout  = time.Hour
)

// LoadArgs queues a load of the places.
type LoadArgs struct{}

// Kind implements river.JobArgs.
func (LoadArgs) Kind() string { return "load_places" }

// InsertOpts implements river.JobArgsWithInsertOpts. A failed load is not tried
// again on its own: the administrator sees why and starts another.
func (LoadArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{
		MaxAttempts: 1,
		UniqueOpts: river.UniqueOpts{ByState: []rivertype.JobState{
			rivertype.JobStateAvailable,
			rivertype.JobStatePending,
			rivertype.JobStateRunning,
			rivertype.JobStateScheduled,
		}},
	}
}

// LoadWorker runs a load.
type LoadWorker struct {
	river.WorkerDefaults[LoadArgs]
	Fetcher Fetcher
}

// Timeout implements river.Worker.
func (*LoadWorker) Timeout(*river.Job[LoadArgs]) time.Duration { return loadTimeout }

// Work implements river.Worker.
func (w *LoadWorker) Work(ctx context.Context, _ *river.Job[LoadArgs]) error {
	_, err := w.Fetcher.Run(ctx, func(string) {})
	return err
}

// State is what is loaded and how the latest load went.
type State struct {
	Places   int64      `json:"places"`
	LoadedAt *time.Time `json:"loadedAt"`
	// Loading tells that a load waits or runs.
	Loading bool `json:"loading"`
	// Error is why the latest load failed, if it did.
	Error *string `json:"error"`
}

// ReadState tells the state of the places.
func ReadState(ctx context.Context, pool *pgxpool.Pool) (State, error) {
	var s State
	err := pool.QueryRow(ctx, `
		SELECT (SELECT count(*) FROM places),
		       (SELECT loaded_at FROM place_dataset),
		       coalesce(j.state IN ('available', 'pending', 'scheduled', 'running', 'retryable'), false),
		       CASE WHEN j.state IN ('discarded', 'cancelled')
		                 AND j.finalized_at > coalesce((SELECT loaded_at FROM place_dataset), '-infinity')
		            THEN j.errors[array_upper(j.errors, 1)] ->> 'error' END
		FROM (SELECT) one
		LEFT JOIN LATERAL (
			SELECT state, errors, finalized_at FROM river_job WHERE kind = 'load_places' ORDER BY id DESC LIMIT 1
		) j ON true`).Scan(&s.Places, &s.LoadedAt, &s.Loading, &s.Error)
	return s, err
}
