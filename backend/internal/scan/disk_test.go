package scan

import (
	"context"
	"errors"
	"testing"

	"github.com/magellanica-app/magellanica-photos/backend/internal/disk"
)

// A full disk pauses an import: no file is reported as failed, and it goes on once there is room.
func TestImportWaitsForRoom(t *testing.T) {
	e := setup(t)
	e.copyFixture("landscape.jpg", "a.jpg")
	var free int64
	e.service.Ingest.Disk = &disk.Monitor{
		Queries: e.queries,
		Paths:   map[string]string{disk.Library: e.service.Ingest.Layout.Library},
		Measure: func(string) (disk.Usage, error) { return disk.Usage{Free: free, Total: 1 << 40}, nil },
	}
	run := e.start("")
	ctx := context.Background()
	var err error
	for range 10 {
		if _, _, err = e.service.step(ctx, run.ID, 0); err != nil {
			break
		}
	}
	if !errors.Is(err, disk.ErrNoSpace) {
		t.Fatalf("err = %v, want no space", err)
	}
	if e.photoCount() != 0 {
		t.Error("a photo was added to a full disk")
	}

	free = 1 << 40
	wantCounts(t, e.finish(run.ID), counts{found: 1, added: 1})
}

// An archive is not given up as damaged for lack of room: all of it is read later.
func TestTakeoutImportWaitsForRoom(t *testing.T) {
	for name, pack := range map[string]func(*testing.T, []archiveFile) []byte{"takeout-20261115T073434Z-1-001.zip": makeZip, "takeout-20261115T073533Z-1-001.tgz": makeTgz} {
		t.Run(name, func(t *testing.T) {
			e := setup(t)
			e.write("exports/"+name, pack(t, e.export()))
			var free int64
			e.service.Ingest.Disk = &disk.Monitor{
				Queries: e.queries,
				Paths:   map[string]string{disk.Library: e.service.Ingest.Layout.Library},
				Measure: func(string) (disk.Usage, error) { return disk.Usage{Free: free, Total: 1 << 40}, nil },
			}
			run := e.startKind("exports", KindTakeout)
			var err error
			for range 10 {
				if _, _, err = e.service.step(context.Background(), run.ID, 0); err != nil {
					break
				}
			}
			if !errors.Is(err, disk.ErrNoSpace) {
				t.Fatalf("err = %v, want no space", err)
			}
			free = 1 << 40
			done := e.finish(run.ID)
			if done.Status != "finished" || done.Added != 2 || done.Failed != 0 || e.photoCount() != 2 {
				t.Errorf("status = %s, added = %d, failed = %d", done.Status, done.Added, done.Failed)
			}
		})
	}
}
