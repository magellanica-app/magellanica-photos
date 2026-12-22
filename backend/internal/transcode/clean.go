package transcode

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"github.com/magellanica-app/magellanica-photos/backend/internal/parse"
	"github.com/magellanica-app/magellanica-photos/backend/internal/storage"
	"github.com/magellanica-app/magellanica-photos/backend/internal/store"
)

// CleanQueue makes the versions without metadata. It has one worker, so that
// repackaging a video of gigabytes does not hold up photo processing, whose
// queue may have one worker too.
const CleanQueue = "clean"

// The states of photos.clean_video. CleanNoSpace is not final: the next request tries again.
const (
	CleanReady   = "ready"
	CleanFailed  = "failed"
	CleanNoSpace = "no_space"
)

// Defaults of the limits of the stored versions without metadata.
const (
	DefaultCleanMax     = 20 << 30
	DefaultCleanMinFree = 1 << 30
	// touchCleanEvery is how often playing a version records it, so that a video watched with many
	// range requests does not write to the database for each.
	touchCleanEvery = time.Hour
)

// Repackaging only copies the streams, so even 4 GB take minutes at most.
const cleanTimeout = 30 * time.Minute

// CleanArgs makes the version without metadata of what one item plays. It is
// queued only when someone who may not have the original asks for it.
type CleanArgs struct {
	PhotoID int64 `json:"photo_id"`
}

// Kind implements river.JobArgs.
func (CleanArgs) Kind() string { return "clean_video" }

// InsertOpts implements river.JobArgsWithInsertOpts.
func (CleanArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{
		Queue:       CleanQueue,
		MaxAttempts: 2,
		Priority:    1,
		UniqueOpts:  river.UniqueOpts{ByArgs: true, ByState: waitingOrRunning},
	}
}

// Shared tells what an item plays for someone who may not have its original: the H.264 copy, which
// has no metadata, else the version without metadata. The path is empty while neither is ready,
// and failed is set when the version without metadata could not be made.
func (s *Service) Shared(photo store.Photo) (path string, failed bool) {
	switch {
	case photo.VideoCopy != nil && *photo.VideoCopy == CopyReady:
		return s.Layout.Copy(photo.ID), false
	case photo.CleanVideo != nil && *photo.CleanVideo == CleanReady:
		return s.Layout.Clean(photo.ID), false
	}
	return "", photo.CleanVideo != nil
}

// CleanUsed records that the stored version of an item was played or downloaded, so that the
// versions played longest ago are the first to make room.
func (s *Service) CleanUsed(ctx context.Context, photo store.Photo) {
	if photo.CleanUsedAt != nil && time.Since(*photo.CleanUsedAt) < touchCleanEvery {
		return
	}
	if err := s.Queries.TouchCleanVideo(ctx, photo.ID); err != nil {
		slog.Warn("record the use of a version without metadata", "photo", photo.ID, "error", err)
	}
}

// SharedReady tells whether something without metadata is ready to play, from the states of the
// copy and of the version without metadata.
func SharedReady(videoCopy, cleanVideo *string) bool {
	return videoCopy != nil && *videoCopy == CopyReady || cleanVideo != nil && *cleanVideo == CleanReady
}

// RequestClean queues the version without metadata of an item, unless it is made or has failed.
// One that found no room is tried again.
func (s *Service) RequestClean(ctx context.Context, photo store.Photo) error {
	if photo.CleanVideo != nil && *photo.CleanVideo != CleanNoSpace || s.Jobs == nil {
		return nil
	}
	if _, err := s.Jobs.Insert(ctx, CleanArgs{PhotoID: photo.ID}, nil); err != nil {
		return fmt.Errorf("queue the version without metadata: %w", err)
	}
	return nil
}

type cleanWorker struct {
	river.WorkerDefaults[CleanArgs]
	service *Service
}

func (w *cleanWorker) Timeout(*river.Job[CleanArgs]) time.Duration { return cleanTimeout }

func (w *cleanWorker) Work(ctx context.Context, job *river.Job[CleanArgs]) error {
	s := w.service
	photo, err := s.Queries.GetPhoto(ctx, job.Args.PhotoID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("load photo: %w", err)
	}
	if photo.Status != "ready" || photo.PurgedAt != nil || photo.CleanVideo != nil && *photo.CleanVideo != CleanNoSpace {
		return nil
	}
	source, err := s.CleanSource(ctx, photo)
	if err == nil && source == "" {
		// A library folder that cannot be read now: the next request queues it again.
		return nil
	}
	start := time.Now()
	state := CleanReady
	var size *int64
	if err == nil {
		state, err = s.makeRoom(ctx, photo.ID, source)
	}
	if err == nil && state == CleanReady {
		out := s.Layout.Clean(photo.ID)
		if err = s.Parser.Remux(ctx, source, out); err == nil {
			var info os.FileInfo
			if info, err = os.Stat(out); err == nil {
				n := info.Size()
				size = &n
			}
		}
	}
	if errors.Is(err, parse.ErrNoReplica) {
		return river.JobSnooze(parse.ReplicaWait)
	}
	if errors.Is(err, storage.ErrUnsafeSource) {
		slog.Error("make the version without metadata", "photo", photo.ID, "error", err)
		state = CleanFailed
	} else if err != nil {
		if ctx.Err() != nil || job.Attempt < job.MaxAttempts {
			return err
		}
		slog.Error("make the version without metadata", "photo", photo.ID, "error", err)
		state = CleanFailed
	} else if state == CleanReady {
		slog.Info("made the version without metadata", "photo", photo.ID, "seconds", time.Since(start).Seconds())
	}
	if err := s.Queries.SetPhotoCleanVideo(ctx, store.SetPhotoCleanVideoParams{ID: photo.ID, CleanVideo: &state, CleanSize: size}); err != nil {
		return fmt.Errorf("update photo: %w", err)
	}
	return nil
}

// makeRoom keeps the stored versions within their limits before one of about the size of source
// is made: their total within CleanMax, by removing those played longest ago, and the free space of
// the cache above CleanMinFree. It returns CleanReady when the version may be made, CleanFailed when
// it is larger than the whole limit, and CleanNoSpace when the disk is too full for it now.
func (s *Service) makeRoom(ctx context.Context, photoID int64, source string) (string, error) {
	info, err := os.Stat(source)
	if err != nil {
		return "", err
	}
	need := info.Size()
	limit := cmp.Or(s.CleanMax, DefaultCleanMax)
	if need > limit {
		slog.Warn("a video is larger than the limit of the versions without metadata", "photo", photoID, "bytes", need, "limit", limit)
		return CleanFailed, nil
	}
	used, err := s.Queries.SumCleanVideoSize(ctx)
	if err != nil {
		return "", fmt.Errorf("sum the versions without metadata: %w", err)
	}
	for used+need > limit {
		oldest, err := s.Queries.ListCleanVideosByUse(ctx, 100)
		if err != nil {
			return "", fmt.Errorf("list the versions without metadata: %w", err)
		}
		if len(oldest) == 0 {
			break
		}
		for _, v := range oldest {
			if used+need <= limit {
				break
			}
			if err := s.forgetClean(ctx, v.ID); err != nil {
				return "", err
			}
			used -= v.Size
		}
	}
	free := s.FreeSpace
	if free == nil {
		free = storage.FreeSpace
	}
	available, err := free(s.Layout.Cache)
	if err != nil {
		return "", fmt.Errorf("read the free space of the cache: %w", err)
	}
	minFree := cmp.Or(s.CleanMinFree, DefaultCleanMinFree)
	if s.Disk != nil {
		reserve, err := s.Disk.Reserve(ctx)
		if err != nil {
			return "", err
		}
		minFree = max(minFree, reserve)
	}
	if available-need < minFree {
		slog.Warn("no room for a version without metadata", "photo", photoID, "bytes", need, "free", available, "keep_free", minFree)
		return CleanNoSpace, nil
	}
	return CleanReady, nil
}

// forgetClean removes a stored version to make room; it is made again when next asked for.
func (s *Service) forgetClean(ctx context.Context, photoID int64) error {
	if err := s.Queries.ForgetCleanVideo(ctx, photoID); err != nil {
		return fmt.Errorf("forget a version without metadata: %w", err)
	}
	if err := os.Remove(s.Layout.Clean(photoID)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("remove a version without metadata: %w", err)
	}
	slog.Info("removed a version without metadata to make room", "photo", photoID)
	return nil
}

// CleanSource returns the file an item plays, as source does, but read by the application itself,
// so a file of a library folder is checked here for links, as the transcoder checks it.
func (s *Service) CleanSource(ctx context.Context, photo store.Photo) (string, error) {
	var path string
	switch {
	case storage.IsVideo(photo.Mime):
		path = s.Layout.OriginalOf(photo.OwnerID, photo.Sha256, photo.Mime, photo.SourcePath)
		if s.Layout.Unavailable(photo.SourcePath, path) {
			return "", nil
		}
	case photo.HasMotion:
		var err error
		if path, err = MotionSource(ctx, s.Queries, s.Layout, photo.ID); err != nil || path == "" {
			return "", err
		}
	default:
		return "", nil
	}
	if s.Layout.IsSource(path) {
		if err := s.Layout.CheckSource(path); err != nil {
			if errors.Is(err, storage.ErrUnsafeSource) {
				return "", fmt.Errorf("the source of photo %d: %w", photo.ID, err)
			}
			return "", nil
		}
	}
	return path, nil
}
