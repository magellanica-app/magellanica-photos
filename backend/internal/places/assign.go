package places

import (
	"context"
	"math"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/magellanica-app/magellanica-photos/backend/internal/disk"
)

const (
	batch     = 500
	runLength = 10 * time.Minute
)

// AssignArgs queues a run over the photos whose place has not been chosen.
type AssignArgs struct{}

// Kind implements river.JobArgs.
func (AssignArgs) Kind() string { return "assign_places" }

// InsertOpts implements river.JobArgsWithInsertOpts: one run at a time covers
// every photo that waits.
func (AssignArgs) InsertOpts() river.InsertOpts {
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

// PeriodicJob looks every minute for photos that are new, moved, or waiting
// since the places were loaded again.
func PeriodicJob() *river.PeriodicJob {
	return river.NewPeriodicJob(river.PeriodicInterval(time.Minute),
		func() (river.JobArgs, *river.InsertOpts) { return AssignArgs{}, nil },
		&river.PeriodicJobOpts{RunOnStart: true})
}

// Worker chooses the places of photos.
type Worker struct {
	river.WorkerDefaults[AssignArgs]
	Pool *pgxpool.Pool
	// Disk stops the work while the database is below its reserve.
	Disk *disk.Monitor
}

// Timeout implements river.Worker.
func (*Worker) Timeout(*river.Job[AssignArgs]) time.Duration { return runLength + time.Minute }

// Work implements river.Worker.
func (w *Worker) Work(ctx context.Context, _ *river.Job[AssignArgs]) error {
	for start := time.Now(); time.Since(start) < runLength; {
		if w.Disk != nil && w.Disk.Full(ctx, disk.Database) {
			return nil
		}
		n, err := Assign(ctx, w.Pool)
		if err != nil || n < batch {
			return err
		}
	}
	return nil
}

type waiting struct {
	ID        int64
	Latitude  float64
	Longitude float64
	Version   int64
}

// Assign chooses the places of one batch of waiting photos and tells how many
// there were. There are none while no places are loaded.
func Assign(ctx context.Context, pool *pgxpool.Pool) (int, error) {
	rows, err := pool.Query(ctx, `
		SELECT p.id, p.latitude, p.longitude, d.version
		FROM photos p
		CROSS JOIN place_dataset d
		LEFT JOIN photo_places pp ON pp.photo_id = p.id
		WHERE p.latitude IS NOT NULL
		  AND (pp.photo_id IS NULL OR pp.version <> d.version
		       OR pp.latitude <> p.latitude OR pp.longitude <> p.longitude)
		ORDER BY p.id
		LIMIT $1`, batch)
	if err != nil {
		return 0, err
	}
	photos, err := pgx.CollectRows(rows, pgx.RowToStructByPos[waiting])
	if err != nil {
		return 0, err
	}
	for _, p := range photos {
		candidates, err := around(ctx, pool, p.Latitude, p.Longitude)
		if err != nil {
			return 0, err
		}
		districtID, cityID := choose(p.Latitude, p.Longitude, candidates)
		// A photo purged meanwhile has no row to take the place.
		_, err = pool.Exec(ctx, `
			INSERT INTO photo_places (photo_id, latitude, longitude, version, district_id, city_id)
			SELECT id, $2, $3, $4, NULLIF($5::bigint, 0), NULLIF($6::bigint, 0) FROM photos WHERE id = $1
			ON CONFLICT (photo_id) DO UPDATE SET latitude = excluded.latitude, longitude = excluded.longitude,
				version = excluded.version, district_id = excluded.district_id, city_id = excluded.city_id`,
			p.ID, p.Latitude, p.Longitude, p.Version, districtID, cityID)
		if err != nil {
			return 0, err
		}
	}
	return len(photos), nil
}

// around returns the places within searchRadius of a location, in a box that
// also reaches across the 180th meridian.
func around(ctx context.Context, pool *pgxpool.Pool, lat, lon float64) ([]place, error) {
	const kmPerDegree = 111.0
	height := searchRadius / kmPerDegree
	width := height / math.Max(math.Cos(lat*math.Pi/180), 0.05)
	rows, err := pool.Query(ctx, `
		SELECT id, latitude, longitude, country, region, county, feature, population
		FROM places
		WHERE latitude BETWEEN $1 AND $2
		  AND (longitude BETWEEN $3 AND $4 OR longitude BETWEEN $3 + 360 AND $4 + 360
		       OR longitude BETWEEN $3 - 360 AND $4 - 360)`,
		lat-height, lat+height, lon-width, lon+width)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[place])
}
