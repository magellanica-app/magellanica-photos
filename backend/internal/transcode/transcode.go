// Package transcode decides which videos get H.264 copies that every browser
// plays, such as of HEVC from phones, and queues them for the transcoder, the
// service that makes them on the graphics.
package transcode

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/magellanica-app/magellanica-photos/backend/internal/disk"
	"github.com/magellanica-app/magellanica-photos/backend/internal/media"
	"github.com/magellanica-app/magellanica-photos/backend/internal/parse"
	"github.com/magellanica-app/magellanica-photos/backend/internal/storage"
	"github.com/magellanica-app/magellanica-photos/backend/internal/store"
	"github.com/magellanica-app/magellanica-photos/backend/internal/transcoder"
	"github.com/magellanica-app/magellanica-photos/backend/internal/vaapi"
)

// Queue runs the transcoding. It has one worker, as the graphics make one
// copy at a time, and photo processing keeps its own workers.
const Queue = "transcode"

// When copies are made, as stored in system_settings.
const (
	ModeOff    = "off"
	ModeUpload = "upload"
	ModeView   = "view"
)

// The states of photos.video_copy.
const (
	CopyReady     = "ready"
	CopyNotNeeded = "not_needed"
	CopyFailed    = "failed"
)

// A copy of a long 4K video takes minutes; this leaves room for the longest
// upload of 4 GB.
const jobTimeout = 2 * time.Hour

// waitingOrRunning keeps a job from being queued twice.
var waitingOrRunning = []rivertype.JobState{
	rivertype.JobStateAvailable, rivertype.JobStatePending, rivertype.JobStateRetryable,
	rivertype.JobStateRunning, rivertype.JobStateScheduled,
}

// How often the transcoder is asked whether it can make copies.
const checkInterval = 30 * time.Second

// Backend makes the copies: the transcoder's client, or a fake in tests, as
// they have no graphics. An error that wraps transcoder.ErrUnavailable means
// the transcoder could not be asked, not that the video cannot be copied.
type Backend interface {
	Hardware(ctx context.Context) (vaapi.Hardware, error)
	Transcode(ctx context.Context, in, out string, video vaapi.Source) error
}

// Prober reads what the copy depends on. Tests replace it, as their sample
// videos are H.264, which needs no copy.
type Prober func(ctx context.Context, path string) (media.Video, error)

// Service decides which items get a copy and queues their jobs.
type Service struct {
	Queries *store.Queries
	Layout  storage.Layout
	// Backend is nil when no transcoder is set up.
	Backend Backend
	// Jobs queues the copies. It is set once the job client exists.
	Jobs *river.Client[pgx.Tx]
	// Parser reads the files.
	Parser parse.Parser
	// Probe defaults to that of Parser.
	Probe Prober
	// CleanMax bounds the space the versions without metadata take in the cache, and CleanMinFree is
	// the free space they leave there; zero means DefaultCleanMax and DefaultCleanMinFree. FreeSpace
	// defaults to storage.FreeSpace; tests replace it.
	CleanMax, CleanMinFree int64
	FreeSpace              func(dir string) (int64, error)
	// Disk makes copies wait while the cache is below its reserve.
	Disk *disk.Monitor

	mu          sync.Mutex
	hardware    *vaapi.Hardware
	unavailable string
}

// Status returns the graphics of the transcoder, or nil and why copies cannot
// be made, as the last check found them.
func (s *Service) Status() (*vaapi.Hardware, string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	switch {
	case s.Backend == nil:
		return nil, "no transcoder is set up: TRANSCODER_URL is empty"
	case s.hardware != nil:
		hw := *s.hardware
		return &hw, ""
	case s.unavailable == "":
		return nil, "the transcoder has not answered yet"
	}
	return nil, s.unavailable
}

// Run asks the transcoder for its graphics at once and then at an interval,
// until ctx ends.
func (s *Service) Run(ctx context.Context) {
	if s.Backend == nil {
		slog.Info("videos get no H.264 copies: no transcoder is set up")
		return
	}
	ticker := time.NewTicker(checkInterval)
	defer ticker.Stop()
	for {
		s.Check(ctx)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// Check asks the transcoder for its graphics now. When it becomes able to
// make copies on upload, the items that missed theirs are queued.
func (s *Service) Check(ctx context.Context) {
	if s.Backend == nil {
		return
	}
	checkCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	hw, err := s.Backend.Hardware(checkCtx)
	if ctx.Err() != nil {
		return
	}
	if err != nil {
		s.setUnavailable(err)
		return
	}
	s.mu.Lock()
	// Copies are queued when the transcoder first answers, and again when it learns the library
	// folders, as the videos of those wait for it.
	was := s.hardware != nil && (s.hardware.Folders || !hw.Folders)
	s.hardware, s.unavailable = &hw, ""
	s.mu.Unlock()
	if was {
		return
	}
	slog.Info("videos can get H.264 copies", "device", hw.Device, "vendor", hw.Vendor, "driver", hw.Driver, "low_power", hw.LowPower)
	if s.Jobs == nil {
		return
	}
	// Only copies on upload are queued without anyone asking.
	mode, err := s.Mode(ctx)
	if err == nil && mode == ModeUpload {
		_, err = s.Jobs.Insert(ctx, QueueMissingArgs{}, nil)
	}
	if err != nil {
		slog.Error("queue video copies", "error", err)
	}
}

// setUnavailable records that the transcoder cannot make copies, so that none
// are queued until a check finds it again.
func (s *Service) setUnavailable(err error) {
	s.mu.Lock()
	was := s.hardware != nil || s.unavailable == ""
	s.hardware, s.unavailable = nil, err.Error()
	s.mu.Unlock()
	if was {
		slog.Warn("videos get no H.264 copies", "reason", err)
	}
}

// Mode returns when copies are made, or ModeOff when the transcoder cannot
// make them.
func (s *Service) Mode(ctx context.Context) (string, error) {
	if hw, _ := s.Status(); hw == nil {
		return ModeOff, nil
	}
	settings, err := s.Queries.GetSystemSettings(ctx)
	if err != nil {
		return "", fmt.Errorf("load video settings: %w", err)
	}
	return settings.VideoTranscode, nil
}

// Args queues the copy of one item. Viewed marks an item someone has opened,
// which goes before the others; it is a separate job from the one queued
// after processing, and whichever runs second finds the copy made.
type Args struct {
	PhotoID int64 `json:"photo_id"`
	Viewed  bool  `json:"viewed,omitempty"`
}

// Kind implements river.JobArgs.
func (Args) Kind() string { return "transcode_video" }

// InsertOpts implements river.JobArgsWithInsertOpts.
func (a Args) InsertOpts() river.InsertOpts {
	priority := 4
	if a.Viewed {
		priority = 1
	}
	return river.InsertOpts{
		Queue:       Queue,
		MaxAttempts: 2,
		Priority:    priority,
		UniqueOpts:  river.UniqueOpts{ByArgs: true, ByState: waitingOrRunning},
	}
}

// QueueMissingArgs queues copies of every item the transcode job has not
// looked at, when copies are made on upload. It runs at every start, once a
// day and when an administrator chooses copies on upload.
type QueueMissingArgs struct{}

// Kind implements river.JobArgs.
func (QueueMissingArgs) Kind() string { return "queue_transcodes" }

// InsertOpts implements river.JobArgsWithInsertOpts.
func (QueueMissingArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{
		Queue:      Queue,
		Priority:   4,
		UniqueOpts: river.UniqueOpts{ByState: waitingOrRunning},
	}
}

// PeriodicJob runs QueueMissingArgs at every start and once a day.
func PeriodicJob() *river.PeriodicJob {
	return river.NewPeriodicJob(
		river.PeriodicInterval(24*time.Hour),
		func() (river.JobArgs, *river.InsertOpts) { return QueueMissingArgs{}, nil },
		&river.PeriodicJobOpts{RunOnStart: true},
	)
}

// Register adds the workers to a job client.
func (s *Service) Register(workers *river.Workers) {
	river.AddWorker(workers, &worker{service: s})
	river.AddWorker(workers, &queueMissingWorker{service: s})
	river.AddWorker(workers, &cleanWorker{service: s})
}

// Processed queues the copy of an item processing has just made ready, when
// copies are made on upload. A failure only leaves the copy to the daily job.
func (s *Service) Processed(ctx context.Context, photoID int64, video, motion bool) {
	if !video && !motion {
		return
	}
	mode, err := s.Mode(ctx)
	if err == nil && mode == ModeUpload {
		_, err = s.Jobs.Insert(ctx, Args{PhotoID: photoID}, nil)
	}
	if err != nil {
		slog.Warn("queue video copy", "photo", photoID, "error", err)
	}
}

// Request queues the copy of an item someone has opened and tells whether a
// copy may come: false when copies are not made.
func (s *Service) Request(ctx context.Context, photoID int64) (bool, error) {
	mode, err := s.Mode(ctx)
	if err != nil || mode == ModeOff {
		return false, err
	}
	if _, err := s.Jobs.Insert(ctx, Args{PhotoID: photoID, Viewed: true}, nil); err != nil {
		return false, fmt.Errorf("queue video copy: %w", err)
	}
	return true, nil
}

// QueueMissing queues the copies of every item not looked at yet and returns
// how many it queued.
func (s *Service) QueueMissing(ctx context.Context) (int, error) {
	queued := 0
	var after int64
	for {
		ids, err := s.Queries.ListPhotosMissingCopy(ctx, store.ListPhotosMissingCopyParams{AfterID: after, MaxRows: 1000})
		if err != nil {
			return queued, fmt.Errorf("list items without a copy: %w", err)
		}
		if len(ids) == 0 {
			return queued, nil
		}
		params := make([]river.InsertManyParams, len(ids))
		for i, id := range ids {
			params[i] = river.InsertManyParams{Args: Args{PhotoID: id}}
		}
		if _, err := s.Jobs.InsertMany(ctx, params); err != nil {
			return queued, fmt.Errorf("queue video copies: %w", err)
		}
		queued += len(ids)
		after = ids[len(ids)-1]
	}
}

type queueMissingWorker struct {
	river.WorkerDefaults[QueueMissingArgs]
	service *Service
}

func (w *queueMissingWorker) Work(ctx context.Context, _ *river.Job[QueueMissingArgs]) error {
	mode, err := w.service.Mode(ctx)
	if err != nil || mode != ModeUpload {
		return err
	}
	queued, err := w.service.QueueMissing(ctx)
	if queued > 0 {
		slog.Info("queued video copies", "items", queued)
	}
	return err
}

type worker struct {
	river.WorkerDefaults[Args]
	service *Service
}

func (w *worker) Timeout(*river.Job[Args]) time.Duration { return jobTimeout }

func (w *worker) Work(ctx context.Context, job *river.Job[Args]) error {
	s := w.service
	if s.Disk.Full(ctx, disk.Cache, disk.Database) {
		return river.JobSnooze(disk.Retry)
	}
	mode, err := s.Mode(ctx)
	if err != nil || mode == ModeOff {
		// The item waits until copies are made again.
		return err
	}
	photo, err := s.Queries.GetPhoto(ctx, job.Args.PhotoID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("load photo: %w", err)
	}
	// The video of a Live Photo plays as its photo's motion, which gets the
	// copy.
	link, err := s.Queries.GetLinkAbove(ctx, photo.ID)
	switch {
	case err == nil && link.Kind == storage.LinkLive:
		photo, err = s.Queries.GetPhoto(ctx, link.ShownID)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("load photo: %w", err)
		}
	case err != nil && !errors.Is(err, pgx.ErrNoRows):
		return fmt.Errorf("look up link: %w", err)
	}
	if photo.Status != "ready" || photo.PurgedAt != nil || photo.VideoCopy != nil {
		return nil
	}
	source, err := s.source(ctx, photo)
	if err != nil || source == "" {
		return err
	}

	// A copy is rarely larger than its video, and must not eat into the reserve.
	if info, statErr := os.Stat(source); statErr == nil {
		room, err := s.Disk.Room(ctx, disk.Cache, disk.Database)
		if errors.Is(err, disk.ErrNoSpace) || err == nil && info.Size() > room {
			return river.JobSnooze(disk.Retry)
		}
		if err != nil {
			return err
		}
	}
	state, err := s.makeCopy(ctx, photo.ID, source)
	if errors.Is(err, parse.ErrNoReplica) {
		return river.JobSnooze(parse.ReplicaWait)
	}
	if errors.Is(err, transcoder.ErrUnavailable) {
		// Not the video's fault: it waits for the transcoder, and is queued
		// again when the transcoder is back.
		s.setUnavailable(err)
		return nil
	}
	if err != nil {
		if ctx.Err() != nil || job.Attempt < job.MaxAttempts {
			return err
		}
		slog.Error("make video copy", "photo", photo.ID, "error", err)
		state = CopyFailed
	}
	if err := s.Queries.SetPhotoVideoCopy(ctx, store.SetPhotoVideoCopyParams{ID: photo.ID, VideoCopy: &state}); err != nil {
		return fmt.Errorf("update photo: %w", err)
	}
	return nil
}

// source returns the file an item plays, if any: the original of a video, or
// the motion of a photo.
func (s *Service) source(ctx context.Context, photo store.Photo) (string, error) {
	if storage.IsVideo(photo.Mime) {
		path := s.Layout.OriginalOf(photo.OwnerID, photo.Sha256, photo.Mime, photo.SourcePath)
		if s.Layout.Unavailable(photo.SourcePath, path) {
			return "", nil // In a library folder that cannot be read now; the copy waits.
		}
		return s.readable(path), nil
	}
	if !photo.HasMotion {
		return "", nil
	}
	path, err := MotionSource(ctx, s.Queries, s.Layout, photo.ID)
	if err != nil {
		return "", err
	}
	return s.readable(path), nil
}

// readable leaves out a file of a library folder while the transcoder does not say it reads them: an
// older transcoder would refuse it, and a refused copy is marked failed and never tried again.
func (s *Service) readable(path string) string {
	if !s.Layout.IsSource(path) {
		return path
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.hardware == nil || !s.hardware.Folders {
		return ""
	}
	return path
}

// MotionSource returns the file a photo with motion plays: the video of its
// Live Photo, the motion extracted from it, or, for an edited copy, either of
// those of its original. The motion of the photo itself comes first.
func MotionSource(ctx context.Context, queries *store.Queries, layout storage.Layout, photoID int64) (string, error) {
	sources, err := queries.ListMotionSources(ctx, photoID)
	if err != nil {
		return "", fmt.Errorf("look up motion: %w", err)
	}
	for _, source := range sources {
		if source.VideoOwnerID != nil && source.VideoMime != nil {
			path := layout.OriginalOf(*source.VideoOwnerID, source.VideoSha256, *source.VideoMime, source.VideoSourcePath)
			if layout.Unavailable(source.VideoSourcePath, path) {
				return "", nil
			}
			return path, nil
		}
		path := layout.Motion(source.PhotoID)
		if _, err := os.Stat(path); err == nil {
			return path, nil
		}
	}
	return layout.Motion(photoID), nil
}

// makeCopy writes the copy of the video at source, if it needs one, and
// returns the new state of the item.
func (s *Service) makeCopy(ctx context.Context, photoID int64, source string) (string, error) {
	probe := s.Probe
	if probe == nil {
		probe = s.Parser.ProbeVideo
	}
	video, err := probe(ctx, source)
	if err != nil {
		return "", err
	}
	if !media.NeedsCopy(video) {
		return CopyNotNeeded, nil
	}
	// Written next to the previews, which may be on another disk than the
	// originals, and moved into place when whole. The transcoder writes into
	// the file made here, so it runs as the same user.
	path := s.Layout.Copy(photoID)
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return "", err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-*.mp4")
	if err != nil {
		return "", fmt.Errorf("create temporary file: %w", err)
	}
	tmp.Close()
	defer os.Remove(tmp.Name())

	start := time.Now()
	if err := s.Backend.Transcode(ctx, source, tmp.Name(), vaapi.Source{Width: video.Width, Height: video.Height, HDR: video.HDR}); err != nil {
		return "", err
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		return "", fmt.Errorf("move video copy: %w", err)
	}
	slog.Info("made video copy", "photo", photoID, "seconds", time.Since(start).Seconds(), "duration", video.Duration)
	return CopyReady, nil
}
