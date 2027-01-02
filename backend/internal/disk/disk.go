// Package disk watches the free space of the volumes of an install. Every volume
// keeps a reserve: below it, nothing that would write there starts.
package disk

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"syscall"
	"time"

	"github.com/magellanica-app/magellanica-photos/backend/internal/storage"
	"github.com/magellanica-app/magellanica-photos/backend/internal/store"
)

// The components that use the volumes.
const (
	Library  = "library"
	Cache    = "cache"
	Import   = "import"
	Folders  = "folders"
	Database = "database"
	Backup   = "backup"
)

// The state of a volume.
const (
	StateOK = "ok"
	// StateLow warns that the reserve is near: less than twice the reserve is free.
	StateLow = "low"
	// StateFull is below the reserve.
	StateFull = "full"
	// StateUnknown is a volume not measured, or a report of the backup service too old to trust.
	// It never stops anything.
	StateUnknown = "unknown"
	// StateReadOnly is a volume the application only reads, shown but not judged.
	StateReadOnly = "readonly"
)

// reportMaxAge is how old a report of the backup service may be. It reports every minute.
const reportMaxAge = 10 * time.Minute

// Retry is how long a background job waits to look for room again.
const Retry = 5 * time.Minute

// ErrNoSpace tells that a volume the work writes to is below its reserve.
var ErrNoSpace = errors.New("there is not enough free disk space")

// Usage is what a filesystem holds.
type Usage struct {
	Device      string
	Free, Total int64
}

// Measure reads the usage of the filesystem of dir.
func Measure(dir string) (Usage, error) {
	free, total, err := storage.Statfs(dir)
	if err != nil {
		return Usage{}, err
	}
	var st syscall.Stat_t
	if err := syscall.Stat(dir, &st); err != nil {
		return Usage{}, err
	}
	return Usage{
		// As "stat -c %d" prints it, which the backup service reports.
		Device: strconv.FormatUint(uint64(st.Dev), 10),
		Free:   free,
		Total:  total,
	}, nil
}

// Volume is the state of the volume one component uses.
type Volume struct {
	Component string
	Usage
	State string
	// SkippedAt is when a dump was put off for lack of room, while it still waits.
	SkippedAt *time.Time
}

// Monitor judges the free space of the volumes. A nil Monitor finds room everywhere.
type Monitor struct {
	Queries *store.Queries
	// Paths are the directories of the components the application mounts.
	Paths map[string]string
	// MinReserve is the reserve set in the environment. The setting cannot go below it, and so
	// a database restored from a dump cannot either.
	MinReserve int64
	// Measure defaults to the package's Measure; tests replace it.
	Measure func(dir string) (Usage, error)
}

// Reserve is the free space kept on every volume.
func (m *Monitor) Reserve(ctx context.Context) (int64, error) {
	settings, err := m.Queries.GetSystemSettings(ctx)
	if err != nil {
		return 0, fmt.Errorf("load storage settings: %w", err)
	}
	return max(settings.StorageReserveBytes, m.MinReserve), nil
}

// Room returns how many bytes may still be written to each of the components' volumes without
// going below the reserve. It returns ErrNoSpace when one of them is already there. A volume
// whose space is unknown sets no limit: math.MaxInt64 when all are.
func (m *Monitor) Room(ctx context.Context, components ...string) (int64, error) {
	room := int64(1<<63 - 1)
	if m == nil {
		return room, nil
	}
	volumes, reserve, err := m.volumes(ctx, components)
	if err != nil {
		return 0, err
	}
	for _, v := range volumes {
		switch v.State {
		case StateFull:
			return 0, fmt.Errorf("%s: %w", v.Component, ErrNoSpace)
		case StateOK, StateLow:
			room = min(room, v.Free-reserve)
		}
	}
	return room, nil
}

// Full reports whether one of the components' volumes is below the reserve. When the reserve
// cannot be read it reports false: the work then fails or succeeds on its own.
func (m *Monitor) Full(ctx context.Context, components ...string) bool {
	_, err := m.Room(ctx, components...)
	if err != nil && !errors.Is(err, ErrNoSpace) {
		slog.Warn("check free disk space", "error", err)
	}
	return errors.Is(err, ErrNoSpace)
}

// Volumes returns the state of every component's volume, and the reserve.
func (m *Monitor) Volumes(ctx context.Context) ([]Volume, int64, error) {
	return m.volumes(ctx, []string{Library, Cache, Database, Backup, Import, Folders})
}

func (m *Monitor) volumes(ctx context.Context, components []string) ([]Volume, int64, error) {
	reserve, err := m.Reserve(ctx)
	if err != nil {
		return nil, 0, err
	}
	reports, err := m.Queries.ListVolumeReports(ctx)
	if err != nil {
		return nil, 0, fmt.Errorf("load volume reports: %w", err)
	}
	measure := m.Measure
	if measure == nil {
		measure = Measure
	}
	volumes := make([]Volume, 0, len(components))
	for _, component := range components {
		v := Volume{Component: component, State: StateUnknown}
		if component == Database || component == Backup {
			for _, r := range reports {
				if r.Component != component {
					continue
				}
				v.Usage = Usage{Device: r.Device, Free: r.FreeBytes, Total: r.TotalBytes}
				v.SkippedAt = r.SkippedAt
				if time.Since(r.ReportedAt) <= reportMaxAge {
					v.State = state(r.FreeBytes, reserve)
				}
			}
		} else {
			dir := m.Paths[component]
			if dir == "" {
				continue
			}
			usage, err := measure(dir)
			if err != nil && (component == Import || component == Folders) {
				continue // An optional folder that is not mounted.
			}
			if err == nil {
				v.Usage = usage
				v.State = state(usage.Free, reserve)
				if component == Import || component == Folders {
					v.State = StateReadOnly
				}
			}
		}
		volumes = append(volumes, v)
	}
	return volumes, reserve, nil
}

// BackupStatus is what the backup service last reported about its dumps.
type BackupStatus struct {
	ReportedAt time.Time
	// Running tells whether it reported lately.
	Running bool
	// Dumps is false for a service from an older Compose file, which reports only space.
	Dumps         bool
	LastDumpAt    *time.Time
	LastDumpBytes *int64
}

// Backup returns the state of the backup service, or nil where none ever reported.
func (m *Monitor) Backup(ctx context.Context) (*BackupStatus, error) {
	reports, err := m.Queries.ListVolumeReports(ctx)
	if err != nil {
		return nil, fmt.Errorf("load volume reports: %w", err)
	}
	for _, r := range reports {
		if r.Component != Backup {
			continue
		}
		status := &BackupStatus{ReportedAt: r.ReportedAt, Running: time.Since(r.ReportedAt) <= reportMaxAge}
		// The service writes the dumps right after the space, so both times move together.
		if r.DumpReportedAt != nil && r.ReportedAt.Sub(*r.DumpReportedAt) <= reportMaxAge {
			status.Dumps, status.LastDumpAt, status.LastDumpBytes = true, r.LastDumpAt, r.LastDumpBytes
		}
		return status, nil
	}
	return nil, nil
}

func state(free, reserve int64) string {
	switch {
	case free < reserve:
		return StateFull
	case free-reserve < reserve:
		return StateLow
	}
	return StateOK
}
