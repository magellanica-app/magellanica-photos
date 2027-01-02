// Package jobs defines the background jobs of the application.
package jobs

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
	"github.com/riverqueue/river/rivertype"

	"github.com/magellanica-app/magellanica-photos/backend/internal/disk"
	"github.com/magellanica-app/magellanica-photos/backend/internal/media"
	"github.com/magellanica-app/magellanica-photos/backend/internal/metadata"
	"github.com/magellanica-app/magellanica-photos/backend/internal/parse"
	"github.com/magellanica-app/magellanica-photos/backend/internal/storage"
	"github.com/magellanica-app/magellanica-photos/backend/internal/store"
)

const (
	processTimeout = 2 * time.Minute
	// A job that was running when the NAS went down is picked up after this long.
	// It must be longer than the job timeout.
	rescueAfter = 3 * time.Minute

	tempFileMaxAge = 24 * time.Hour
)

// unavailableWait is how long processing waits to look again for an original that is
// in a library folder and cannot be read.
const unavailableWait = 15 * time.Minute

var errOriginalUnavailable = errors.New("the original is in a library folder that cannot be read now")

// ProcessPhotoArgs queues the processing of an ingested photo or video.
type ProcessPhotoArgs struct {
	PhotoID int64 `json:"photo_id"`
}

// Kind implements river.JobArgs.
func (ProcessPhotoArgs) Kind() string { return "process_photo" }

// InsertOpts implements river.JobArgsWithInsertOpts.
func (ProcessPhotoArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{MaxAttempts: 3}
}

type processPhotoWorker struct {
	river.WorkerDefaults[ProcessPhotoArgs]
	pool    *pgxpool.Pool
	queries *store.Queries
	layout  storage.Layout
	parser  parse.Parser
	disk    *disk.Monitor
	// processed is Config.Processed.
	processed func(ctx context.Context, photoID int64, video, motion bool)
}

func (w *processPhotoWorker) Timeout(*river.Job[ProcessPhotoArgs]) time.Duration {
	return processTimeout
}

func (w *processPhotoWorker) Work(ctx context.Context, job *river.Job[ProcessPhotoArgs]) error {
	if w.disk.Full(ctx, disk.Cache, disk.Database) {
		return river.JobSnooze(disk.Retry) // The previews are made once there is room.
	}
	photo, err := w.queries.GetPhoto(ctx, job.Args.PhotoID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil // Deleted while waiting in the queue.
	}
	if err != nil {
		return fmt.Errorf("load photo: %w", err)
	}
	if photo.PurgedAt != nil {
		return nil // Its original is gone.
	}

	// A photo with previews is processed again because its file changed. The previews are
	// written at the same paths, so their address must change with them.
	err = w.process(ctx, photo, photo.PreviewFormat != nil)
	if err != nil && errors.Is(ctx.Err(), context.Canceled) {
		return river.JobSnooze(0) // The application is stopping: no attempt is used.
	}
	if errors.Is(err, parse.ErrNoReplica) {
		return river.JobSnooze(parse.ReplicaWait) // Nothing was read: no attempt is used.
	}
	if errors.Is(err, errOriginalUnavailable) {
		// The file is in a library folder that is not readable now. The photo is not at
		// fault: wait for the file, unless the photo is in the trash, which a scan
		// that finds the file again brings out of it and processes.
		if photo.DeletedAt != nil {
			return nil
		}
		return river.JobSnooze(unavailableWait)
	}
	if errors.Is(err, errRotationChanged) {
		// Turned meanwhile: render again with the new turn, without using up
		// an attempt.
		return river.JobSnooze(0)
	}
	if errors.Is(err, errFileReplaced) {
		return nil
	}
	var unreadable *unreadableError
	if errors.As(err, &unreadable) {
		// Retrying cannot repair a broken file.
		return w.fail(ctx, photo, err)
	}
	if err != nil && job.Attempt >= job.MaxAttempts {
		return w.fail(ctx, photo, err)
	}
	return err
}

func (w *processPhotoWorker) process(ctx context.Context, photo store.Photo, replacesPreviews bool) error {
	path := w.layout.OriginalOf(photo.OwnerID, photo.Sha256, photo.Mime, photo.SourcePath)
	if w.layout.Unavailable(photo.SourcePath, path) {
		return errOriginalUnavailable
	}
	video := storage.IsVideo(photo.Mime)

	stored, err := w.queries.GetSystemSettings(ctx)
	if err != nil {
		return fmt.Errorf("load preview settings: %w", err)
	}
	settings := media.Settings{
		Format:      media.Format(stored.PreviewFormat),
		WebPQuality: int(stored.PreviewWebpQuality),
		WebPEffort:  int(stored.PreviewWebpEffort),
		JPEGQuality: int(stored.PreviewJpegQuality),
		GridEdge:    int(stored.PreviewGridEdge),
		ViewerEdge:  int(stored.PreviewViewerEdge),
	}
	// The owner's turn applies to photos; a video's poster stays as filmed.
	if !video {
		settings.Rotation = int(photo.Rotation)
	}

	read, err := w.parser.Original(ctx, parse.Task{Path: path, Mime: photo.Mime, Settings: settings})
	if read.MetadataErr != nil {
		// The photo is still usable without its tags.
		slog.Warn("read metadata", "photo", photo.ID, "error", read.MetadataErr)
	}
	if err != nil {
		// A missing tool or a cancelled job is worth a retry; anything else means the file
		// cannot be read.
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if parse.Unavailable(err) {
			return err
		}
		return &unreadableError{err: err, tags: read.Metadata.Tags}
	}
	meta, previews, width, height := read.Metadata, read.Previews, read.Width, read.Height

	var (
		duration  *float64
		hdr       *bool
		hasMotion bool
	)
	if video {
		if read.Video.Duration > 0 {
			duration = &read.Video.Duration
		}
		hdr = &read.Video.HDR
	} else {
		width, height = media.RotatedSize(width, height, settings.Rotation)
		if read.Motion != nil || read.MotionErr != nil {
			hasMotion = w.saveMotion(photo.ID, read.Motion, read.MotionErr)
		}
	}

	format := stored.PreviewFormat
	bump := int32(0)
	if replacesPreviews {
		bump = 1
	}
	w32, h32 := int32(width), int32(height)
	oldHash, err := w.oldHash(ctx, photo)
	if err != nil {
		return err
	}
	turnDropped := false
	// The files and the turn they were made with are saved under the photo's
	// lock, so a rotation that came meanwhile is not lost or applied twice.
	err = pgx.BeginFunc(ctx, w.pool, func(tx pgx.Tx) error {
		if err := LockPhoto(ctx, tx, photo.ID); err != nil {
			return err
		}
		queries := w.queries.WithTx(tx)
		current, err := queries.LockPhotoForPreviews(ctx, photo.ID)
		if err != nil {
			return fmt.Errorf("read the photo again: %w", err)
		}
		if !bytes.Equal(current.Sha256, photo.Sha256) {
			return errFileReplaced
		}
		if !video && int(current.Rotation) != settings.Rotation {
			return errRotationChanged
		}
		if current.FileReplaced {
			if current.Phash == nil {
				current.Phash = oldHash
			}
			same := !video && read.HashErr == nil && samePicture(current, w32, h32, read.Hash)
			if !same && current.Rotation != 0 {
				// Not the picture that was turned: it is shown the way it was saved.
				turnDropped = true
				return queries.ResetPhotoRotation(ctx, photo.ID)
			}
			if err := finishReplacement(ctx, queries, photo.ID, same); err != nil {
				return err
			}
		}
		for _, p := range []struct {
			kind    string
			preview media.Preview
		}{
			{storage.PreviewViewer, previews.Viewer},
			{storage.PreviewGrid, previews.Grid},
		} {
			if err := storage.WriteFileAtomic(w.layout.Preview(photo.ID, p.kind, format), p.preview.Data); err != nil {
				return fmt.Errorf("write %s preview: %w", p.kind, err)
			}
		}
		err = queries.MarkPhotoReady(ctx, store.MarkPhotoReadyParams{
			ID:            photo.ID,
			Width:         &w32,
			Height:        &h32,
			TakenAt:       meta.TakenAt,
			Exif:          meta.Tags,
			PreviewFormat: &format,
			Duration:      duration,
			Hdr:           hdr,
			HasMotion:     hasMotion,
			BumpVersion:   bump,
		})
		if err != nil {
			return fmt.Errorf("update photo: %w", err)
		}
		_, err = tx.Exec(ctx, "UPDATE photos SET preview_rotation=$2 WHERE id=$1", photo.ID, settings.Rotation)
		return err
	})
	if err != nil {
		return err
	}
	if turnDropped {
		return errRotationChanged
	}
	// The hash lets the search for similar photos tell a copy from another shot.
	// A photo without one is hashed later by that search.
	if !video {
		if read.HashErr != nil {
			slog.Warn("hash photo", "photo", photo.ID, "error", read.HashErr)
		} else {
			stored := int64(read.Hash)
			if err := w.queries.SavePerceptualHash(ctx, store.SavePerceptualHashParams{ID: photo.ID, Phash: &stored}); err != nil {
				slog.Warn("save photo hash", "photo", photo.ID, "error", err)
			}
		}
	}
	// An import may know more about the date and the place than the tags do.
	if err := ApplyImportedMetadata(ctx, w.queries, []int64{photo.ID}); err != nil {
		return err
	}

	// Before the photo is linked, so that the one it is hidden under takes over its tags.
	if err := applyEmbeddedWords(ctx, w.pool, photo.ID); err != nil {
		return err
	}

	// The other file of a Live Photo may have come first.
	if meta.ContentIdentifier != "" {
		if _, err := PairLivePhotos(ctx, w.pool, &photo.OwnerID, &meta.ContentIdentifier); err != nil {
			// The pair_live_photos job tries again.
			slog.Warn("pair live photo", "photo", photo.ID, "error", err)
		}
	}
	// So may the original of an edited copy, or the copy of an original.
	if _, err := LinkVersions(ctx, w.pool, &photo.OwnerID, []int64{photo.ID}); err != nil {
		// The pair_live_photos job tries again.
		slog.Warn("link versions", "photo", photo.ID, "error", err)
	}
	if w.processed != nil {
		w.processed(ctx, photo.ID, video, hasMotion || meta.ContentIdentifier != "")
	}
	return nil
}

// PairLivePhotos pairs the photos and videos of Live Photos that have no pair
// yet, those of one owner and identifier when they are given, and returns how
// many pairs it made. Pairing runs under a lock of its own, so files that
// finish processing at the same moment are paired once. It also gives back
// the motion to paired photos whose processing overwrote it while a pairing
// was being committed; processing calls it after every photo with the tag.
func PairLivePhotos(ctx context.Context, pool *pgxpool.Pool, ownerID *int64, contentIdentifier *string) (int, error) {
	paired := 0
	for {
		var rows []store.PairLivePhotosRow
		err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
			queries := store.New(tx)
			if err := queries.LockPhotoLinks(ctx); err != nil {
				return err
			}
			var err error
			rows, err = queries.PairLivePhotos(ctx, store.PairLivePhotosParams{
				OwnerID:           ownerID,
				ContentIdentifier: contentIdentifier,
			})
			if err != nil || len(rows) > 0 {
				return err
			}
			if ownerID != nil && contentIdentifier != nil {
				return queries.RepairLinkedMotionOf(ctx, store.RepairLinkedMotionOfParams{
					OwnerID:           *ownerID,
					ContentIdentifier: *contentIdentifier,
				})
			}
			return queries.RepairLinkedMotion(ctx, ownerID)
		})
		if err != nil {
			return paired, fmt.Errorf("pair live photos: %w", err)
		}
		if len(rows) == 0 {
			return paired, nil
		}
		paired += len(rows)
	}
}

// LinkVersions hides a RAW under its JPEG or an imported original under its
// edited copy. It can restrict matching by owner and to pairs involving ids.
// Both photos must be ready, with matching EXIF capture data; the RAW may also
// be one that could not be decoded.
func LinkVersions(ctx context.Context, pool *pgxpool.Pool, ownerID *int64, ids []int64) (int, error) {
	candidates, err := store.New(pool).ListVersionCandidates(ctx, store.ListVersionCandidatesParams{
		OwnerID: ownerID,
		Ids:     ids,
	})
	if err != nil {
		return 0, fmt.Errorf("list versions: %w", err)
	}
	linked := 0
	var editedErr error
	for _, c := range candidates {
		if storage.IsRAW(c.EditedMime) || !sameTakenAt(c.EditedExif, c.EditedMime, c.OriginalExif, c.OriginalMime) {
			continue
		}
		err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
			queries := store.New(tx)
			if err := queries.LockPhotoLinks(ctx); err != nil {
				return err
			}
			n, err := queries.LinkPhotoVersion(ctx, store.LinkPhotoVersionParams{ShownID: c.EditedID, HiddenID: c.OriginalID, Kind: storage.LinkEdited})
			if err != nil {
				return err
			}
			if n > 0 {
				linked++
			}
			return nil
		})
		if err != nil {
			editedErr = fmt.Errorf("link version: %w", err)
			break
		}
	}
	rawLinked, rawErr := linkRAWVersions(ctx, pool, ownerID, ids)
	if rawErr != nil {
		rawErr = fmt.Errorf("link RAW versions: %w", rawErr)
	}
	return linked + rawLinked, errors.Join(editedErr, rawErr)
}

// linkRAWVersions hides each RAW under its JPEG. Most processed photos have no
// pair, so the candidates are looked up before the lock of PairLivePhotos is
// taken, and again under it only when there are some.
func linkRAWVersions(ctx context.Context, pool *pgxpool.Pool, ownerID *int64, ids []int64) (int, error) {
	params := store.ListRAWVersionCandidatesParams{OwnerID: ownerID, Ids: ids}
	pairs, err := store.New(pool).ListRAWVersionCandidates(ctx, params)
	if err != nil || len(pairs) == 0 {
		return 0, err
	}
	linked := 0
	err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		queries := store.New(tx)
		if err := queries.LockPhotoLinks(ctx); err != nil {
			return err
		}
		pairs, err := queries.ListRAWVersionCandidates(ctx, params)
		if err != nil {
			return err
		}
		for _, pair := range pairs {
			n, err := queries.LinkPhotoVersion(ctx, store.LinkPhotoVersionParams{ShownID: pair.JpegID, HiddenID: pair.RawID, Kind: storage.LinkRAW})
			if err != nil {
				return err
			}
			linked += int(n)
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return linked, nil
}

// extractMotion keeps the video of the motion photo at path, if its tag names one, and tells
// whether it did. The error is that of reading the video.
func (w *processPhotoWorker) extractMotion(ctx context.Context, photoID int64, path, tag string) (bool, error) {
	if tag == "" {
		return false, nil
	}
	data, err := w.parser.ExtractMotion(ctx, path, tag)
	return w.saveMotion(photoID, data, err), err
}

// saveMotion keeps the video of a motion photo next to its previews and tells whether there is
// one. The photo is still usable without it, so a failure only leaves the motion out.
func (w *processPhotoWorker) saveMotion(photoID int64, data []byte, err error) bool {
	if err == nil {
		err = storage.WriteFileAtomic(w.layout.Motion(photoID), data)
	}
	if err != nil {
		slog.Warn("extract motion photo video", "photo", photoID, "error", err)
		return false
	}
	return true
}

func (w *processPhotoWorker) fail(ctx context.Context, photo store.Photo, cause error) error {
	slog.Error("process photo", "photo", photo.ID, "error", cause)
	message := cause.Error()
	var tags []byte
	var unreadable *unreadableError
	if errors.As(cause, &unreadable) && len(unreadable.tags) > 0 {
		tags = unreadable.tags
	}
	// The job's time may be what ran out, and the failure is still to be recorded.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	defer cancel()
	if err := w.queries.MarkPhotoFailed(ctx, store.MarkPhotoFailedParams{ID: photo.ID, Error: &message, Exif: tags}); err != nil {
		return fmt.Errorf("mark photo failed: %w", err)
	}
	// The JPEG of a RAW that cannot be decoded may have come first.
	if storage.IsRAW(photo.Mime) {
		if _, err := LinkVersions(ctx, w.pool, &photo.OwnerID, []int64{photo.ID}); err != nil {
			// The pair_live_photos job tries again.
			slog.Warn("link versions", "photo", photo.ID, "error", err)
		}
	}
	return river.JobCancel(cause)
}

// unreadableError is that of a file that cannot be shown. Its tags may have been read.
type unreadableError struct {
	err  error
	tags []byte
}

func (e *unreadableError) Error() string { return e.err.Error() }
func (e *unreadableError) Unwrap() error { return e.err }

// RenderGridArgs queues making the grid preview of a ready photo again, from
// its viewer preview, with the current grid preview size.
type RenderGridArgs struct {
	PhotoID int64 `json:"photo_id"`
}

// Kind implements river.JobArgs.
func (RenderGridArgs) Kind() string { return "render_grid" }

// InsertOpts implements river.JobArgsWithInsertOpts. New photos go first, and a
// photo already waiting is not queued twice.
func (RenderGridArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{
		MaxAttempts: 3,
		Priority:    4,
		UniqueOpts: river.UniqueOpts{
			ByArgs: true,
			ByState: []rivertype.JobState{
				rivertype.JobStateAvailable, rivertype.JobStatePending, rivertype.JobStateRetryable,
				rivertype.JobStateRunning, rivertype.JobStateScheduled,
			},
		},
	}
}

type renderGridWorker struct {
	river.WorkerDefaults[RenderGridArgs]
	queries *store.Queries
	layout  storage.Layout
	parser  parse.Parser
	disk    *disk.Monitor
}

func (w *renderGridWorker) Work(ctx context.Context, job *river.Job[RenderGridArgs]) error {
	if w.disk.Full(ctx, disk.Cache, disk.Database) {
		return river.JobSnooze(disk.Retry)
	}
	photo, err := w.queries.GetPhoto(ctx, job.Args.PhotoID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("load photo: %w", err)
	}
	if photo.Status != "ready" || photo.PurgedAt != nil || photo.PreviewFormat == nil {
		return nil // Processing makes its previews, or it has none.
	}
	format := *photo.PreviewFormat

	viewer, err := os.ReadFile(w.layout.Preview(photo.ID, storage.PreviewViewer, format))
	if err != nil {
		return fmt.Errorf("read viewer preview: %w", err)
	}
	settings, err := w.queries.GetSystemSettings(ctx)
	if err != nil {
		return fmt.Errorf("load preview settings: %w", err)
	}
	// The photo keeps the format of its viewer preview, which the database
	// records for both previews.
	grid, err := w.parser.RenderGrid(ctx, viewer, media.Settings{
		Format:      media.Format(format),
		WebPQuality: int(settings.PreviewWebpQuality),
		WebPEffort:  int(settings.PreviewWebpEffort),
		JPEGQuality: int(settings.PreviewJpegQuality),
		GridEdge:    int(settings.PreviewGridEdge),
	})
	if errors.Is(err, parse.ErrNoReplica) {
		return river.JobSnooze(parse.ReplicaWait)
	}
	if err != nil {
		return fmt.Errorf("render grid preview of photo %d: %w", photo.ID, err)
	}
	if err := storage.WriteFileAtomic(w.layout.Preview(photo.ID, storage.PreviewGrid, format), grid.Data); err != nil {
		return fmt.Errorf("write grid preview: %w", err)
	}
	if err := w.queries.BumpPreviewVersion(ctx, photo.ID); err != nil {
		return fmt.Errorf("update photo: %w", err)
	}
	return nil
}

// QueueGridRenders queues a new grid preview for every ready photo and returns
// how many were queued. Running jobs are left to the server.
func QueueGridRenders(ctx context.Context, pool *pgxpool.Pool) (int, error) {
	return queueForReadyPhotos(ctx, pool, func(id int64) river.JobArgs { return RenderGridArgs{PhotoID: id} })
}

// QueuePreviewRenders queues new previews from the original for every ready
// photo and returns how many were queued.
func QueuePreviewRenders(ctx context.Context, pool *pgxpool.Pool) (int, error) {
	return queueForReadyPhotos(ctx, pool, func(id int64) river.JobArgs { return RenderPreviewsArgs{PhotoID: id} })
}

func queueForReadyPhotos(ctx context.Context, pool *pgxpool.Pool, args func(id int64) river.JobArgs) (int, error) {
	ids, err := store.New(pool).ListReadyPhotoIDs(ctx)
	if err != nil {
		return 0, fmt.Errorf("list photos: %w", err)
	}
	return len(ids), queuePhotos(ctx, pool, ids, args)
}

// queuePhotos queues one job for each photo.
func queuePhotos(ctx context.Context, pool *pgxpool.Pool, ids []int64, args func(id int64) river.JobArgs) error {
	client, err := NewInsertClient(pool)
	if err != nil {
		return err
	}
	const batch = 1000
	for start := 0; start < len(ids); start += batch {
		params := make([]river.InsertManyParams, 0, batch)
		for _, id := range ids[start:min(start+batch, len(ids))] {
			params = append(params, river.InsertManyParams{Args: args(id)})
		}
		if _, err := client.InsertMany(ctx, params); err != nil {
			return fmt.Errorf("queue jobs: %w", err)
		}
	}
	return nil
}

// RenderPreviewsArgs queues making both previews of a ready photo again, from
// its original, with the current settings. After a restore, this fills an
// empty preview folder.
type RenderPreviewsArgs struct {
	PhotoID int64 `json:"photo_id"`
}

// Kind implements river.JobArgs.
func (RenderPreviewsArgs) Kind() string { return "render_previews" }

// InsertOpts implements river.JobArgsWithInsertOpts. New photos go first, and a
// photo already waiting is not queued twice.
func (RenderPreviewsArgs) InsertOpts() river.InsertOpts {
	return RenderGridArgs{}.InsertOpts()
}

type renderPreviewsWorker struct {
	river.WorkerDefaults[RenderPreviewsArgs]
	process *processPhotoWorker
}

func (w *renderPreviewsWorker) Timeout(*river.Job[RenderPreviewsArgs]) time.Duration {
	return processTimeout
}

func (w *renderPreviewsWorker) Work(ctx context.Context, job *river.Job[RenderPreviewsArgs]) error {
	if w.process.disk.Full(ctx, disk.Cache, disk.Database) {
		return river.JobSnooze(disk.Retry)
	}
	photo, err := w.process.queries.GetPhoto(ctx, job.Args.PhotoID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("load photo: %w", err)
	}
	if photo.Status != "ready" || photo.PurgedAt != nil {
		return nil // Processing makes its previews, or it has none.
	}

	err = w.process.process(ctx, photo, false)
	if err != nil && errors.Is(ctx.Err(), context.Canceled) {
		return river.JobSnooze(0)
	}
	if errors.Is(err, parse.ErrNoReplica) {
		return river.JobSnooze(parse.ReplicaWait)
	}
	if errors.Is(err, errOriginalUnavailable) {
		return nil // The next run finds it again.
	}
	if errors.Is(err, errRotationChanged) {
		return river.JobSnooze(0) // Turned meanwhile: render the new turn.
	}
	if errors.Is(err, errFileReplaced) {
		return nil
	}
	var unreadable *unreadableError
	if errors.As(err, &unreadable) || err != nil && job.Attempt >= job.MaxAttempts {
		// Such as an original missing after a restore: the photo shows its error.
		return w.process.fail(ctx, photo, err)
	}
	if err != nil {
		return err
	}

	// A change of format leaves the old files behind.
	if old := photo.PreviewFormat; old != nil {
		if current, err := w.process.queries.GetPhoto(ctx, photo.ID); err == nil &&
			current.PreviewFormat != nil && *current.PreviewFormat != *old {
			for _, kind := range []string{storage.PreviewViewer, storage.PreviewGrid} {
				if err := os.Remove(w.process.layout.Preview(photo.ID, kind, *old)); err != nil && !errors.Is(err, os.ErrNotExist) {
					slog.Warn("remove old preview", "photo", photo.ID, "error", err)
				}
			}
		}
	}
	if err := w.process.queries.BumpPreviewVersion(ctx, photo.ID); err != nil {
		return fmt.Errorf("update photo: %w", err)
	}
	return nil
}

// BackfillMotionArgs queues the extraction of the videos of motion photos
// processed before the application kept them. It runs at every start and
// once a day, and finds only photos still without their motion, so a photo
// whose video cannot be extracted is tried again then.
type BackfillMotionArgs struct{}

// Kind implements river.JobArgs.
func (BackfillMotionArgs) Kind() string { return "backfill_motion" }

// InsertOpts implements river.JobArgsWithInsertOpts. New photos go first.
func (BackfillMotionArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Priority: 4}
}

type backfillMotionWorker struct {
	river.WorkerDefaults[BackfillMotionArgs]
	process *processPhotoWorker
}

// Timeout leaves room for a library with many motion photos. A job stopped
// by a restart starts over with the photos still left.
func (w *backfillMotionWorker) Timeout(*river.Job[BackfillMotionArgs]) time.Duration {
	return time.Hour
}

func (w *backfillMotionWorker) Work(ctx context.Context, _ *river.Job[BackfillMotionArgs]) error {
	if w.process.disk.Full(ctx, disk.Cache, disk.Database) {
		return river.JobSnooze(disk.Retry)
	}
	queries, layout := w.process.queries, w.process.layout
	var after int64
	for {
		photos, err := queries.ListPhotosMissingMotion(ctx, store.ListPhotosMissingMotionParams{AfterID: after, MaxRows: 100})
		if err != nil {
			return fmt.Errorf("list photos: %w", err)
		}
		if len(photos) == 0 {
			return nil
		}
		for _, photo := range photos {
			after = photo.ID
			path := layout.OriginalOf(photo.OwnerID, photo.Sha256, photo.Mime, photo.SourcePath)
			if layout.Unavailable(photo.SourcePath, path) {
				continue
			}
			found, err := w.process.extractMotion(ctx, photo.ID, path, metadata.MotionTag(photo.Exif))
			if errors.Is(err, parse.ErrNoReplica) {
				return river.JobSnooze(parse.ReplicaWait)
			}
			if !found {
				continue
			}
			if err := queries.SetPhotoMotion(ctx, photo.ID); err != nil {
				return fmt.Errorf("update photo: %w", err)
			}
		}
	}
}

// BackfillVideoHDRArgs queues the probing of videos processed before
// processing recorded whether they are HDR. It runs at every start and once a
// day; a video ffprobe cannot read is tried again then.
type BackfillVideoHDRArgs struct{}

// Kind implements river.JobArgs.
func (BackfillVideoHDRArgs) Kind() string { return "backfill_video_hdr" }

// InsertOpts implements river.JobArgsWithInsertOpts. New photos go first.
func (BackfillVideoHDRArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Priority: 4}
}

type backfillVideoHDRWorker struct {
	river.WorkerDefaults[BackfillVideoHDRArgs]
	queries *store.Queries
	layout  storage.Layout
	parser  parse.Parser
	disk    *disk.Monitor
}

// Timeout leaves room for a library with many videos; ffprobe reads only the
// headers. A job stopped by a restart starts over with the videos still left.
func (w *backfillVideoHDRWorker) Timeout(*river.Job[BackfillVideoHDRArgs]) time.Duration {
	return time.Hour
}

func (w *backfillVideoHDRWorker) Work(ctx context.Context, _ *river.Job[BackfillVideoHDRArgs]) error {
	if w.disk.Full(ctx, disk.Database) {
		return river.JobSnooze(disk.Retry)
	}
	var after int64
	for {
		videos, err := w.queries.ListVideosMissingHDR(ctx, store.ListVideosMissingHDRParams{AfterID: after, MaxRows: 100})
		if err != nil {
			return fmt.Errorf("list videos: %w", err)
		}
		if len(videos) == 0 {
			return nil
		}
		for _, v := range videos {
			after = v.ID
			path := w.layout.OriginalOf(v.OwnerID, v.Sha256, v.Mime, v.SourcePath)
			if w.layout.Unavailable(v.SourcePath, path) {
				continue
			}
			video, err := w.parser.ProbeVideo(ctx, path)
			if errors.Is(err, parse.ErrNoReplica) {
				return river.JobSnooze(parse.ReplicaWait)
			}
			if err != nil {
				if parse.Unavailable(err) || ctx.Err() != nil {
					return err
				}
				slog.Warn("probe video", "photo", v.ID, "error", err)
				continue
			}
			if err := w.queries.SetVideoHDR(ctx, store.SetVideoHDRParams{ID: v.ID, Hdr: &video.HDR}); err != nil {
				return fmt.Errorf("update video: %w", err)
			}
		}
	}
}

// PairLivePhotosArgs queues the pairing of Live Photos that processing did
// not pair: files processed before the application paired them, and files
// whose pairing failed. It links the versions processing did not link too.
// It runs at every start and once a day.
type PairLivePhotosArgs struct{}

// Kind implements river.JobArgs.
func (PairLivePhotosArgs) Kind() string { return "pair_live_photos" }

// InsertOpts implements river.JobArgsWithInsertOpts. New photos go first.
func (PairLivePhotosArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Priority: 4}
}

type pairLivePhotosWorker struct {
	river.WorkerDefaults[PairLivePhotosArgs]
	pool *pgxpool.Pool
}

func (w *pairLivePhotosWorker) Work(ctx context.Context, _ *river.Job[PairLivePhotosArgs]) error {
	paired, err := PairLivePhotos(ctx, w.pool, nil, nil)
	if paired > 0 {
		slog.Info("paired live photos", "pairs", paired)
	}
	if err != nil {
		return err
	}
	linked, err := LinkVersions(ctx, w.pool, nil, nil)
	if linked > 0 {
		slog.Info("linked versions", "versions", linked)
	}
	return err
}

// CleanupArgs queues routine housekeeping.
type CleanupArgs struct{}

// Kind implements river.JobArgs.
func (CleanupArgs) Kind() string { return "cleanup" }

type cleanupWorker struct {
	river.WorkerDefaults[CleanupArgs]
	queries *store.Queries
	layout  storage.Layout
}

// Work removes expired sessions and abandoned uploads. It deliberately leaves
// originals without a database record alone: after restoring an older database
// backup, those are the photos uploaded since that backup.
func (w *cleanupWorker) Work(ctx context.Context, _ *river.Job[CleanupArgs]) error {
	if err := w.queries.DeleteExpiredSessions(ctx); err != nil {
		return fmt.Errorf("delete expired sessions: %w", err)
	}
	before := time.Now().Add(-tempFileMaxAge)
	return errors.Join(removeOldFiles(w.layout.TempDir(), before), removeOldFiles(w.layout.ScratchDir(), before),
		removeAbandonedUploads(w.layout.UploadsDir(), time.Now().Add(-uploadMaxIdle)))
}

// uploadMaxIdle is how long a phone's unfinished upload is kept after its last piece. A phone can
// be away from the home network for days, and starting a large video over costs it more than the
// space costs the server.
const uploadMaxIdle = 14 * 24 * time.Hour

// removeAbandonedUploads removes the uploads of dir with nothing written since before. An upload is
// the file named by its id, which each piece appends to, and the .info file describing it.
func removeAbandonedUploads(dir string, before time.Time) error {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("list uploads: %w", err)
	}
	latest := map[string]time.Time{}
	files := map[string][]string{}
	for _, entry := range entries {
		info, err := entry.Info()
		if err != nil {
			continue
		}
		id := strings.TrimSuffix(entry.Name(), ".info")
		files[id] = append(files[id], entry.Name())
		if info.ModTime().After(latest[id]) {
			latest[id] = info.ModTime()
		}
	}
	for id, names := range files {
		if latest[id].After(before) {
			continue
		}
		for _, name := range names {
			if err := os.Remove(filepath.Join(dir, name)); err != nil && !errors.Is(err, os.ErrNotExist) {
				return fmt.Errorf("remove an abandoned upload: %w", err)
			}
		}
	}
	return nil
}

func removeOldFiles(dir string, before time.Time) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		info, err := entry.Info()
		if err != nil || !info.Mode().IsRegular() || info.ModTime().After(before) {
			continue
		}
		if err := os.Remove(filepath.Join(dir, entry.Name())); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}

// Config configures the job client.
type Config struct {
	Layout storage.Layout
	// Parser reads the files.
	Parser  parse.Parser
	Workers int
	// Register adds workers that live in packages depending on this one.
	Register func(*river.Workers)
	// PeriodicJobs are started besides the cleanup.
	PeriodicJobs []*river.PeriodicJob
	// Queues are added to the default and import queues, such as the ML queue.
	Queues map[string]river.QueueConfig
	// Disk makes jobs wait while a volume they write to is below its reserve.
	Disk *disk.Monitor
	// Processed is called after processing has made an item ready: a video,
	// or a photo that has or may get motion, such as one of a Live Photo.
	Processed func(ctx context.Context, photoID int64, video, motion bool)
}

// QueueImport runs folder scans. It is separate so that a scan takes no worker
// from photo processing, and has one worker because only one scan runs at a time.
const QueueImport = "import"

// NewClient returns a client that also runs jobs once started.
func NewClient(pool *pgxpool.Pool, cfg Config) (*river.Client[pgx.Tx], error) {
	queries := store.New(pool)

	workers := river.NewWorkers()
	process := &processPhotoWorker{pool: pool, queries: queries, layout: cfg.Layout, parser: cfg.Parser, processed: cfg.Processed, disk: cfg.Disk}
	river.AddWorker(workers, process)
	river.AddWorker(workers, &renderPreviewsWorker{process: process})
	river.AddWorker(workers, &renderGridWorker{queries: queries, layout: cfg.Layout, parser: cfg.Parser, disk: cfg.Disk})
	river.AddWorker(workers, &cleanupWorker{queries: queries, layout: cfg.Layout})
	river.AddWorker(workers, &backfillMotionWorker{process: process})
	river.AddWorker(workers, &pairLivePhotosWorker{pool: pool})
	river.AddWorker(workers, &sweepStuckWorker{pool: pool})
	river.AddWorker(workers, &backfillVideoHDRWorker{queries: queries, layout: cfg.Layout, parser: cfg.Parser, disk: cfg.Disk})
	if cfg.Register != nil {
		cfg.Register(workers)
	}

	queues := map[string]river.QueueConfig{
		river.QueueDefault: {MaxWorkers: cfg.Workers},
		QueueImport:        {MaxWorkers: 1},
	}
	maps.Copy(queues, cfg.Queues)
	periodic := append([]*river.PeriodicJob{
		river.NewPeriodicJob(
			river.PeriodicInterval(24*time.Hour),
			func() (river.JobArgs, *river.InsertOpts) { return CleanupArgs{}, nil },
			&river.PeriodicJobOpts{RunOnStart: true},
		),
		river.NewPeriodicJob(
			river.PeriodicInterval(24*time.Hour),
			func() (river.JobArgs, *river.InsertOpts) { return BackfillMotionArgs{}, nil },
			&river.PeriodicJobOpts{RunOnStart: true},
		),
		river.NewPeriodicJob(
			river.PeriodicInterval(24*time.Hour),
			func() (river.JobArgs, *river.InsertOpts) { return PairLivePhotosArgs{}, nil },
			&river.PeriodicJobOpts{RunOnStart: true},
		),
		river.NewPeriodicJob(
			river.PeriodicInterval(24*time.Hour),
			func() (river.JobArgs, *river.InsertOpts) { return BackfillVideoHDRArgs{}, nil },
			&river.PeriodicJobOpts{RunOnStart: true},
		),
		river.NewPeriodicJob(
			river.PeriodicInterval(stuckInterval),
			func() (river.JobArgs, *river.InsertOpts) { return SweepStuckArgs{}, nil },
			&river.PeriodicJobOpts{RunOnStart: true},
		),
	}, cfg.PeriodicJobs...)

	return river.NewClient(riverpgxv5.New(pool), &river.Config{
		Queues:               queues,
		Workers:              workers,
		RescueStuckJobsAfter: rescueAfter,
		PeriodicJobs:         periodic,
	})
}

// NewInsertClient returns a client that only queues jobs.
func NewInsertClient(pool *pgxpool.Pool) (*river.Client[pgx.Tx], error) {
	return river.NewClient(riverpgxv5.New(pool), &river.Config{})
}

// errRotationChanged means the owner turned the photo while its previews were
// being made; the job runs again with the new turn.
var errRotationChanged = errors.New("the photo was turned while its previews were made")

// photoLockClass is the first key of a photo's advisory lock. The one-key
// form of pg_advisory_xact_lock holds owner ids elsewhere.
const photoLockClass = 27

// LockPhoto holds the photo's lock until the transaction ends. Writing preview
// files and turning them take it.
func LockPhoto(ctx context.Context, tx pgx.Tx, photoID int64) error {
	_, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock($1, $2)", photoLockClass, int32(photoID))
	return err
}
