// Package library scans library folders: folders of the folders mount whose
// photos are read where they are and never copied into the library. A file's
// identity is its path, so that an edit in another program, which changes the
// file and its hash, does not make a new photo.
package library

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"github.com/magellanica-app/magellanica-photos/backend/internal/ingest"
	"github.com/magellanica-app/magellanica-photos/backend/internal/jobs"
	"github.com/magellanica-app/magellanica-photos/backend/internal/sidecar"
	"github.com/magellanica-app/magellanica-photos/backend/internal/store"
)

const (
	stateSource      = "source"
	stateDuplicate   = "duplicate"
	stateUnsupported = "unsupported"
	stateFailed      = "failed"

	// A file is missing after this many scans in a row did not find it, so that
	// a program that deletes a file before it writes it again is not caught
	// in between.
	missedToMissing = 2

	// How many of the files left to a later scan its result names.
	maxWaitingPaths = 100

	// The lock of a folder's scan, in the advisory locks' own number space.
	lockKey = 0x6c696272 // "libr"
)

var (
	// ErrRunning means another scan of the folder has not finished.
	ErrRunning = errors.New("another scan of the folder is running")
	// ErrFolderMissing means the folder is not a folder inside the folders mount,
	// as when the share is not mounted.
	ErrFolderMissing = errors.New("the library folder is not there")
	// ErrOverlap means the folder is, holds or lies inside another library folder.
	ErrOverlap = errors.New("the folder overlaps another library folder")
	// ErrEmpty means the folder lists no files although it had some, which a
	// share that is not mounted looks like. Nothing is marked missing.
	ErrEmpty = errors.New("the library folder is empty, though it held files")
)

// Service scans library folders.
type Service struct {
	Ingest *ingest.Service
	// Stable is how long a new file's modification time must lie in the past
	// before the file counts as completely copied.
	Stable time.Duration
}

// Result counts what a scan found. Listed is the number of files the scan
// considered. Added are new photos; Moved are files found under a new path;
// Duplicates repeat a photo the owner already has, and InTrash and Purged repeat
// one in the trash or deleted permanently. Unsupported files are not photos or
// videos; Waiting ones are too new to be complete; Failed ones could not be read.
// Changed files are known files whose size or modification time differ: Replaced
// ones held new content and their photo is processed again, Conflicts held the
// content of another photo and were left as they are. Returned files were away and
// are back; Missing ones were not found; Trashed are the photos the scan moved to
// the trash for it.
type Result struct {
	Listed      int `json:"listed"`
	Added       int `json:"added"`
	Moved       int `json:"moved"`
	Duplicates  int `json:"duplicates"`
	InTrash     int `json:"inTrash"`
	Purged      int `json:"purged"`
	Unsupported int `json:"unsupported"`
	Waiting     int `json:"waiting"`
	Failed      int `json:"failed"`
	Changed     int `json:"changed"`
	Replaced    int `json:"replaced"`
	Conflicts   int `json:"conflicts"`
	Returned    int `json:"returned"`
	Missing     int `json:"missing"`
	Trashed     int `json:"trashed"`
	// The first of the Waiting files, for the page to name them.
	WaitingPaths []string `json:"waitingPaths,omitempty"`
}

type listed struct {
	path  string // Relative to the library folder.
	size  int64
	mtime time.Time
}

// lock keeps other scans of a folder, and its removal, out until unlock is called.
func (s *Service) lock(ctx context.Context, folderID int64) (unlock func(), err error) {
	conn, err := s.Ingest.Pool.Acquire(ctx)
	if err != nil {
		return nil, fmt.Errorf("acquire connection: %w", err)
	}
	var locked bool
	err = conn.QueryRow(ctx, `SELECT pg_try_advisory_lock($1, $2)`, lockKey, int32(folderID)).Scan(&locked)
	if err != nil {
		conn.Release()
		return nil, fmt.Errorf("lock folder: %w", err)
	}
	if !locked {
		conn.Release()
		return nil, ErrRunning
	}
	return func() {
		conn.Exec(context.WithoutCancel(ctx), `SELECT pg_advisory_unlock($1, $2)`, lockKey, int32(folderID))
		conn.Release()
	}, nil
}

// Scan reads a folder once: new files are added, known files are compared by
// size and modification time without being read, and files that stay away are
// reported missing.
func (s *Service) Scan(ctx context.Context, folderID int64) (Result, error) {
	unlock, err := s.lock(ctx, folderID)
	if err != nil {
		return Result{}, err
	}
	defer unlock()

	queries := store.New(s.Ingest.Pool)
	folder, err := queries.GetLibraryFolder(ctx, folderID)
	if err != nil {
		return Result{}, fmt.Errorf("look up folder: %w", err)
	}
	// Also a scan queued before the owner was disabled.
	owner, err := queries.GetUser(ctx, folder.OwnerID)
	if err != nil {
		return Result{}, fmt.Errorf("look up owner: %w", err)
	}
	if owner.Disabled {
		return Result{}, nil
	}
	run := &scanRun{Service: s, queries: queries, folder: folder, seen: map[string]bool{}, moved: map[int64]bool{}, before: map[string]store.PhotoFile{}}
	err = run.scan(ctx)
	// The page shows how the last scan ended. A scan stopped by a restart is not
	// recorded, so that it is due again at once.
	if ctx.Err() == nil {
		if recordErr := run.recordScan(context.WithoutCancel(ctx), err); recordErr != nil && err == nil {
			err = recordErr
		}
	}
	return run.result, err
}

func (r *scanRun) recordScan(ctx context.Context, scanErr error) error {
	params := store.FinishLibraryScanParams{ID: r.folder.ID}
	if scanErr != nil {
		params.LastError = new(scanErr.Error())
	}
	result, err := json.Marshal(r.result)
	if err != nil {
		return fmt.Errorf("record scan: %w", err)
	}
	params.LastResult = result
	if err := r.queries.FinishLibraryScan(ctx, params); err != nil {
		return fmt.Errorf("record scan: %w", err)
	}
	return nil
}

type scanRun struct {
	*Service
	queries *store.Queries
	folder  store.LibraryFolder
	root    *os.Root
	result  Result
	rows    map[string]store.PhotoFile
	seen    map[string]bool
	before  map[string]store.PhotoFile // See remember.
	moved   map[int64]bool
	// lost are the photos stored in the library whose original is gone, and awaited those a
	// scan trashed that were stored there since; a duplicate of either is read again.
	lost    map[int64]bool
	awaited map[int64]bool
	// sidecars are the XMP files next to the photos, read once the photos are known.
	sidecars []listed
	// aside are files whose deletion a crash may have interrupted, relative to the mount.
	aside []string
}

func (r *scanRun) scan(ctx context.Context) error {
	root, err := os.OpenRoot(r.Ingest.Layout.Folders)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrFolderMissing, err)
	}
	defer root.Close()
	r.root = root

	info, err := root.Lstat(r.folder.Path)
	if err != nil || !info.IsDir() {
		return ErrFolderMissing
	}
	files, complete, err := r.list(ctx)
	if err != nil {
		return err
	}

	for _, file := range r.aside {
		if err := r.Ingest.ResolveAside(ctx, r.root, file); err != nil {
			slog.Warn("finish an interrupted deletion", "file", file, "error", err)
		}
	}

	rows, err := r.queries.ListPhotoFiles(ctx, r.folder.ID)
	if err != nil {
		return fmt.Errorf("list known files: %w", err)
	}
	// Rows kept only for a file to come back to do not say the folder had any.
	if len(files) == 0 && slices.ContainsFunc(rows, func(row store.PhotoFile) bool { return row.State != stateDuplicate || !row.TrashedByScan }) {
		return ErrEmpty
	}
	r.rows = make(map[string]store.PhotoFile, len(rows))
	for _, row := range rows {
		r.rows[row.Path] = row
	}
	if err := r.findDuplicatesToRead(ctx); err != nil {
		return err
	}
	for _, f := range files {
		r.seen[f.path] = true
	}

	for _, f := range files {
		if err := ctx.Err(); err != nil {
			return err
		}
		r.result.Listed++
		var err error
		if row, known := r.rows[f.path]; known {
			err = r.known(ctx, row, f)
		} else {
			err = r.add(ctx, f)
		}
		if err != nil {
			return err
		}
	}
	if !complete {
		// A part of the folder could not be read, so what is not listed may only be unreadable.
		slog.Warn("library scan: part of the folder was unreadable, so no file is marked missing", "folder", r.folder.Path)
	} else if err := r.missing(ctx, rows); err != nil {
		return err
	}
	// After the files that went and those that are back.
	if err := r.queries.SyncHasRAW(ctx, r.folder.OwnerID); err != nil {
		return fmt.Errorf("note the RAW files that are there: %w", err)
	}
	return r.readSidecars(ctx)
}

// readSidecars reads the XMP files that are new or changed since they were last read. One that
// is gone changes nothing.
func (r *scanRun) readSidecars(ctx context.Context) error {
	if len(r.sidecars) == 0 {
		return nil
	}
	rows, err := r.queries.ListFolderSidecars(ctx, r.folder.ID)
	if err != nil {
		return fmt.Errorf("list photos with sidecars: %w", err)
	}
	known := make(map[string]store.ListFolderSidecarsRow, len(rows))
	photos := make([]string, len(rows))
	for i, row := range rows {
		known[row.PhotoPath] = row
		photos[i] = row.PhotoPath
	}
	paths := make([]string, len(r.sidecars))
	for i, f := range r.sidecars {
		paths[i] = f.path
	}
	matched := sidecar.Match(paths, photos)
	for _, f := range r.sidecars {
		if err := ctx.Err(); err != nil {
			return err
		}
		source := r.sourcePath(f.path)
		read := slices.ContainsFunc(matched[f.path], func(photo string) bool {
			row := known[photo]
			return row.SidecarPath != nil && *row.SidecarPath == source && *row.Size == f.size && sameTime(*row.Mtime, f.mtime)
		})
		if len(matched[f.path]) == 0 || read {
			continue
		}
		if r.fresh(f) {
			r.wait(f)
			continue
		}
		// A sidecar that could not be read is a failed file, forgotten here and looked at again.
		if row, ok := r.rows[f.path]; ok {
			r.remember(row, f)
			if err := r.queries.DeletePhotoFiles(ctx, []int64{row.ID}); err != nil {
				return fmt.Errorf("forget file: %w", err)
			}
		}
		data, err := r.parseSidecar(source)
		if err != nil {
			if err := r.failedNew(ctx, f, err); err != nil {
				return err
			}
			continue
		}
		photo, ok := data.Pick(matched[f.path])
		if !ok {
			continue
		}
		if err := sidecar.Apply(ctx, r.Ingest.Pool, known[photo].PhotoID, r.folder.OwnerID, sidecar.File{Path: source, Size: f.size, Mtime: f.mtime}, data); err != nil {
			return fmt.Errorf("apply %s: %w", source, err)
		}
		if err := r.queries.AddLibraryFileEvent(ctx, store.AddLibraryFileEventParams{FolderID: r.folder.ID, Path: f.path, Event: "sidecar"}); err != nil {
			return fmt.Errorf("record file: %w", err)
		}
	}
	return nil
}

func (r *scanRun) parseSidecar(source string) (sidecar.Data, error) {
	file, err := r.Ingest.Layout.OpenSource(filepath.Join(r.Ingest.Layout.Folders, filepath.FromSlash(source)))
	if err != nil {
		return sidecar.Data{}, err
	}
	defer file.Close()
	return sidecar.Parse(file)
}

// list walks the folder, and keeps the sidecars apart. complete is false if a folder inside it could not be read.
func (r *scanRun) list(ctx context.Context) (files []listed, complete bool, err error) {
	complete = true
	err = fs.WalkDir(r.root.FS(), r.folder.Path, func(p string, entry fs.DirEntry, err error) error {
		if err != nil {
			if p == r.folder.Path {
				return err
			}
			complete = false
			return fs.SkipDir
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if p != r.folder.Path && skipped(entry.Name()) {
			if entry.IsDir() {
				return fs.SkipDir
			}
			if entry.Type().IsRegular() && strings.HasPrefix(entry.Name(), ingest.AsidePrefix) {
				r.aside = append(r.aside, p)
			}
			return nil
		}
		// Links are left out, so that they cannot bring in a file twice.
		if entry.IsDir() || !entry.Type().IsRegular() || strings.EqualFold(path.Ext(entry.Name()), ".aae") {
			return nil
		}
		rel := strings.TrimPrefix(p, r.folder.Path+"/")
		if !utf8.ValidString(rel) {
			complete = false // Nothing to compare it with later; leave it out and trust nothing missing.
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			complete = false
			return nil
		}
		if sidecar.Is(entry.Name()) {
			r.sidecars = append(r.sidecars, listed{rel, info.Size(), info.ModTime()})
			return nil
		}
		files = append(files, listed{rel, info.Size(), info.ModTime()})
		return nil
	})
	if err != nil {
		if errors.Is(err, ctx.Err()) && ctx.Err() != nil {
			return nil, false, err
		}
		return nil, false, fmt.Errorf("%w: %v", ErrFolderMissing, err)
	}
	return files, complete, nil
}

// skipped recognizes what is not the user's own content: hidden files, such as
// the partial files of rsync and the metadata of macOS, and the service
// folders NAS systems keep next to files, such as @eaDir and #recycle.
func skipped(name string) bool {
	return strings.HasPrefix(name, ".") || strings.HasPrefix(name, "@") || strings.HasPrefix(name, "#")
}

func (r *scanRun) sourcePath(rel string) string {
	return r.folder.Path + "/" + rel
}

func sameTime(a, b time.Time) bool {
	return a.Truncate(time.Microsecond).Equal(b.Truncate(time.Microsecond))
}

// known handles a file at a path the folder has seen before. It never reads the file.
// findDuplicatesToRead fills lost and awaited from what the folder remembers.
func (r *scanRun) findDuplicatesToRead(ctx context.Context) error {
	r.lost, r.awaited = map[int64]bool{}, map[int64]bool{}
	for _, row := range r.rows {
		if row.State == stateDuplicate && row.TrashedByScan && row.PhotoID != nil {
			r.awaited[*row.PhotoID] = true
		}
	}
	originals, err := r.queries.ListDuplicatedOriginals(ctx, r.folder.ID)
	if err != nil {
		return fmt.Errorf("look up duplicated photos: %w", err)
	}
	for _, p := range originals {
		present, err := r.Ingest.Layout.HasOriginal(p.OwnerID, p.Sha256, p.Mime, nil, p.Size)
		// An original that cannot be checked is not known to be lost.
		if err == nil && (!present || p.DamagedAt != nil) {
			r.lost[p.ID] = true
		}
	}
	return nil
}

func (r *scanRun) known(ctx context.Context, row store.PhotoFile, f listed) error {
	changed := row.Size != f.size || !sameTime(row.Mtime, f.mtime)
	switch row.State {
	case stateDuplicate:
		again := row.PhotoID != nil && (r.lost[*row.PhotoID] || row.TrashedByScan)
		if !changed && !again {
			return nil
		}
		if again && r.fresh(f) {
			r.wait(f) // The row is kept until the file can be read.
			return nil
		}
	case stateUnsupported:
		if !changed && row.SupportVersion >= ingest.SupportVersion {
			r.result.Unsupported++
			return nil
		}
	case stateFailed:
		// Whatever went wrong may be over: every scan tries a failed file again.
	default:
		if row.MissingSince != nil && row.PhotoID != nil {
			forgotten, err := r.forgetPurged(ctx, *row.PhotoID)
			if err != nil {
				return err
			}
			if forgotten {
				delete(r.rows, f.path)
				return r.add(ctx, f)
			}
		}
		return r.knownSource(ctx, row, f, changed)
	}
	// What the file was may no longer be what is there: look at it as a new file.
	r.remember(row, f)
	if err := r.queries.DeletePhotoFiles(ctx, []int64{row.ID}); err != nil {
		return fmt.Errorf("forget file: %w", err)
	}
	delete(r.rows, f.path)
	return r.add(ctx, f)
}

// forgetPurged drops what is left of a photo that was deleted permanently and whose file went from
// the folders too, now that the file is back, and tells whether it did. The file is a new photo then.
func (r *scanRun) forgetPurged(ctx context.Context, photoID int64) (forgotten bool, err error) {
	photo, err := r.queries.GetPhoto(ctx, photoID)
	if err != nil {
		return false, fmt.Errorf("look up photo: %w", err)
	}
	if photo.PurgedAt == nil {
		return false, nil
	}
	err = pgx.BeginFunc(ctx, r.Ingest.Pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		if err := q.LockPhotoFile(ctx, store.LockPhotoFileParams{OwnerID: photo.OwnerID, Sha256: photo.Sha256}); err != nil {
			return err
		}
		if forgotten, err = q.IsPurgedPhotoGone(ctx, photoID); err != nil || !forgotten {
			return err
		}
		if err := q.ForgetFilesOfPhoto(ctx, photoID); err != nil {
			return err
		}
		return q.DeletePurgedPhoto(ctx, photoID)
	})
	if err != nil {
		return false, fmt.Errorf("forget a deleted photo: %w", err)
	}
	return forgotten, nil
}

// knownSource handles a file that is the source of a photo.
func (r *scanRun) knownSource(ctx context.Context, row store.PhotoFile, f listed, changed bool) error {
	if row.MissedScans > 0 || row.MissingSince != nil {
		if err := r.queries.SeePhotoFile(ctx, row.ID); err != nil {
			return fmt.Errorf("record file: %w", err)
		}
		r.result.Returned++
		if row.PhotoID != nil {
			if err := r.returned(ctx, row, *row.PhotoID); err != nil {
				return err
			}
		}
	}
	if changed {
		r.result.Changed++
		return r.replace(ctx, row, f)
	}
	return nil
}

// returned brings back a photo whose file was away: out of the trash, if the scan put it
// there, and into processing, if the jobs skipped it while the file was unavailable.
func (r *scanRun) returned(ctx context.Context, row store.PhotoFile, photoID int64) error {
	if row.TrashedByScan {
		if err := r.restore(ctx, photoID); err != nil {
			return err
		}
	}
	photo, err := r.queries.GetPhoto(ctx, photoID)
	if err != nil {
		return fmt.Errorf("look up photo: %w", err)
	}
	if photo.Status != "ready" && photo.PurgedAt == nil {
		if _, err := r.Ingest.Jobs.Insert(ctx, jobs.ProcessPhotoArgs{PhotoID: photoID}, &river.InsertOpts{Priority: ingest.PriorityBulk}); err != nil {
			return fmt.Errorf("queue photo: %w", err)
		}
	}
	return nil
}

// replace reads a known file that changed, so that its photo follows the new content.
func (r *scanRun) replace(ctx context.Context, row store.PhotoFile, f listed) error {
	if row.PhotoID == nil {
		return nil
	}
	if r.fresh(f) {
		r.wait(f) // Still being written.
		return nil
	}
	// A file that cannot be read keeps the photo's old content, and the row its old size and
	// time, so that the next scan looks at it again. The page lists it with the reason.
	unreadable := func(cause error) error {
		if err := r.failed(ctx, f, cause); err != nil {
			return err
		}
		if err := r.queries.SetPhotoFileProblem(ctx, store.SetPhotoFileProblemParams{ID: row.ID, Problem: new("failed"), Detail: new(cause.Error())}); err != nil {
			return fmt.Errorf("record problem: %w", err)
		}
		return nil
	}
	source := r.sourcePath(f.path)
	file, err := r.Ingest.Layout.OpenSource(filepath.Join(r.Ingest.Layout.Folders, filepath.FromSlash(source)))
	if err != nil {
		return unreadable(err)
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return unreadable(err)
	}
	if !info.Mode().IsRegular() || info.Size() != f.size || !sameTime(info.ModTime(), f.mtime) {
		r.wait(f)
		return nil
	}

	outcome, other, err := r.Ingest.ReplaceInPlace(ctx, *row.PhotoID, file, path.Base(f.path))
	if err != nil {
		return unreadable(err)
	}
	var problem, detail *string
	var event string // None when only the time of the file differs.
	switch outcome {
	case ingest.Replaced:
		r.result.Replaced++
		event = "changed"
	case ingest.Kept:
		event = "purged"
	case ingest.Conflict:
		r.result.Conflicts++
		slog.Warn("library file holds the content of another photo and is left as it is", "folder", r.folder.Path, "path", f.path, "photo", *row.PhotoID, "other", other)
		event = "conflict"
		problem, detail = new("conflict"), new(fmt.Sprintf("the content of photo %d", other))
	}
	if err := r.queries.UpdatePhotoFileStat(ctx, store.UpdatePhotoFileStatParams{ID: row.ID, Size: f.size, Mtime: f.mtime, Problem: problem, Detail: detail, Event: event}); err != nil {
		return fmt.Errorf("record file: %w", err)
	}
	return nil
}

// restore takes a photo that a scan moved to the trash back out of it.
func (r *scanRun) restore(ctx context.Context, photoID int64) error {
	photo, err := r.queries.GetPhoto(ctx, photoID)
	if err != nil {
		return fmt.Errorf("look up photo: %w", err)
	}
	if photo.DeletedAt == nil || photo.PurgedAt != nil {
		return nil
	}
	if err := r.queries.RestorePhotos(ctx, store.RestorePhotosParams{Ids: []int64{photoID}, OwnerID: photo.OwnerID}); err != nil {
		return fmt.Errorf("restore photo: %w", err)
	}
	// Its RAW may have been a photo of its own meanwhile.
	if _, err := jobs.LinkVersions(ctx, r.Ingest.Pool, &photo.OwnerID, []int64{photoID}); err != nil {
		return fmt.Errorf("link the photo again: %w", err)
	}
	return nil
}

// fresh tells whether a file may still be being written. A time well in the future, as from a
// camera with a wrong clock, is not of a write going on now, and would hold the file back until then.
func (r *scanRun) fresh(f listed) bool {
	return time.Since(f.mtime).Abs() < r.Stable
}

// wait leaves a file to a later scan.
func (r *scanRun) wait(f listed) {
	r.result.Waiting++
	if len(r.result.WaitingPaths) < maxWaitingPaths {
		r.result.WaitingPaths = append(r.result.WaitingPaths, f.path)
	}
}

// add handles a file at a path the folder has not seen.
func (r *scanRun) add(ctx context.Context, f listed) error {
	if r.fresh(f) {
		r.wait(f)
		return nil
	}
	source := r.sourcePath(f.path)
	file, err := r.Ingest.Layout.OpenSource(filepath.Join(r.Ingest.Layout.Folders, filepath.FromSlash(source)))
	if err != nil {
		return r.failedNew(ctx, f, err)
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return r.failedNew(ctx, f, err)
	}
	if !info.Mode().IsRegular() || info.Size() != f.size || !sameTime(info.ModTime(), f.mtime) {
		r.wait(f) // It changed since it was listed; the next scan reads it.
		return nil
	}

	res, err := r.Ingest.ImportInPlace(ctx, r.folder.OwnerID, file, path.Base(f.path), source)
	switch {
	case errors.Is(err, ingest.ErrUnsupported):
		r.result.Unsupported++
		return r.recordWith(ctx, f, nil, stateUnsupported, stateUnsupported, nil, ingest.SupportVersion)
	case err != nil:
		return r.failedNew(ctx, f, err)
	}

	if !res.Duplicate {
		r.result.Added++
		return r.record(ctx, f, &res.Photo.ID, stateSource)
	}
	existing := res.Photo
	if r.awaited[existing.ID] {
		// The file a scan missed is back, under this or another name.
		if err := r.restore(ctx, existing.ID); err != nil {
			return err
		}
		delete(r.awaited, existing.ID)
		r.result.Returned++
		return r.recordWith(ctx, f, &existing.ID, stateDuplicate, "returned", nil, 0)
	}
	switch {
	case existing.PurgedAt != nil:
		forgotten, err := r.forgetPurged(ctx, existing.ID)
		if err != nil {
			return err
		}
		if forgotten {
			return r.add(ctx, f)
		}
		r.result.Purged++
		return r.recordWith(ctx, f, &existing.ID, stateDuplicate, "purged", nil, 0)
	case existing.SourcePath != nil && *existing.SourcePath == source:
		// The record of the file was lost between the photo and its row.
		r.result.Added++
		return r.record(ctx, f, &existing.ID, stateSource)
	case existing.SourcePath != nil:
		moved, err := r.move(ctx, existing, f)
		if err != nil || moved {
			return err
		}
		r.countDuplicate(existing)
	default:
		r.countDuplicate(existing)
	}
	return r.record(ctx, f, &existing.ID, stateDuplicate)
}

func (r *scanRun) countDuplicate(photo store.Photo) {
	if photo.DeletedAt != nil {
		r.result.InTrash++
	} else {
		r.result.Duplicates++
	}
}

// move takes a photo's row to a new path when the photo's file in this folder is no
// longer where it was.
func (r *scanRun) move(ctx context.Context, photo store.Photo, f listed) (bool, error) {
	old, err := r.queries.GetPhotoFileOfPhoto(ctx, &photo.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("look up file: %w", err)
	}
	if old.FolderID != r.folder.ID || r.seen[old.Path] {
		return false, nil
	}

	tx, err := r.Ingest.Pool.Begin(ctx)
	if err != nil {
		return false, fmt.Errorf("begin transaction: %w", err)
	}
	defer tx.Rollback(ctx)
	q := store.New(tx)
	if err := q.MovePhotoFile(ctx, store.MovePhotoFileParams{ID: old.ID, Path: f.path, Size: f.size, Mtime: f.mtime}); err != nil {
		return false, fmt.Errorf("move file: %w", err)
	}
	source := r.sourcePath(f.path)
	if err := q.SetPhotoSourcePath(ctx, store.SetPhotoSourcePathParams{ID: photo.ID, SourcePath: &source}); err != nil {
		return false, fmt.Errorf("move photo: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return false, fmt.Errorf("commit: %w", err)
	}
	r.moved[old.ID] = true
	r.result.Moved++
	if old.TrashedByScan {
		if err := r.restore(ctx, photo.ID); err != nil {
			return true, err
		}
	}
	return true, nil
}

func equal(a, b *string) bool {
	return a == b || a != nil && b != nil && *a == *b
}

func (r *scanRun) record(ctx context.Context, f listed, photoID *int64, state string) error {
	event := state
	if state == stateSource {
		event = "added"
	}
	return r.recordWith(ctx, f, photoID, state, event, nil, 0)
}

// remember keeps what an earlier scan made of a file that is looked at again though it did not
// change, as every scan does with one it could not read.
func (r *scanRun) remember(row store.PhotoFile, f listed) {
	if row.Size == f.size && sameTime(row.Mtime, f.mtime) {
		r.before[f.path] = row
	}
}

// recordWith records a file and puts the event into the history, unless the same came of the same
// file before.
func (r *scanRun) recordWith(ctx context.Context, f listed, photoID *int64, state, event string, detail *string, supportVersion int32) error {
	if before, ok := r.before[f.path]; ok && before.State == state && event != "returned" && equal(before.Detail, detail) {
		event = ""
	}
	_, err := r.queries.InsertPhotoFile(ctx, store.InsertPhotoFileParams{
		FolderID: r.folder.ID, Path: f.path, PhotoID: photoID, State: state, Size: f.size, Mtime: f.mtime,
		Detail: detail, SupportVersion: supportVersion, Event: event,
	})
	if err != nil {
		return fmt.Errorf("record file: %w", err)
	}
	return nil
}

// failedNew records a new file that could not be read, with the reason, so that the page lists it.
// Every scan tries it again.
func (r *scanRun) failedNew(ctx context.Context, f listed, cause error) error {
	if err := r.failed(ctx, f, cause); err != nil {
		return err
	}
	return r.recordWith(ctx, f, nil, stateFailed, stateFailed, new(cause.Error()), 0)
}

// failed reports a problem with one file and goes on; only a stopped scan is an error.
func (r *scanRun) failed(ctx context.Context, f listed, cause error) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	slog.Warn("library file", "folder", r.folder.Path, "path", f.path, "error", cause)
	r.result.Failed++
	return nil
}

// missing counts a scan that did not find the files of known rows, and acts on the ones
// that stayed away for missedToMissing scans.
func (r *scanRun) missing(ctx context.Context, rows []store.PhotoFile) error {
	var away, gone, told []int64
	// An XMP file that could not be read has a row too, which this scan makes anew.
	sidecars := map[string]bool{}
	for _, f := range r.sidecars {
		sidecars[f.path] = true
	}
	awaySet := map[int64]bool{}
	for _, row := range rows {
		if r.seen[row.Path] || r.moved[row.ID] {
			continue
		}
		if row.State == stateDuplicate && row.TrashedByScan {
			continue // Remembered until the file comes back.
		}
		if row.State != stateSource {
			gone = append(gone, row.ID) // A copy, or a file that was not a photo, and it is gone.
			if !sidecars[row.Path] {
				told = append(told, row.ID)
			}
			continue
		}
		away = append(away, row.ID)
		awaySet[row.ID] = true
	}
	if len(gone) > 0 {
		if err := r.queries.AddLibraryFilesGone(ctx, store.AddLibraryFilesGoneParams{Event: "missing", Ids: told}); err != nil {
			return fmt.Errorf("record files: %w", err)
		}
		if err := r.queries.DeletePhotoFiles(ctx, gone); err != nil {
			return fmt.Errorf("forget files: %w", err)
		}
	}
	// A file that is away is not lost if the same content lies at another path of the
	// owner's library folders: the copy takes its place. The copies of all of them are looked
	// up at once, as a folder deleted at one go has thousands of rows.
	var awayRows []store.PhotoFile
	var photoIDs []int64
	for _, row := range rows {
		if row.PhotoID != nil && awaySet[row.ID] {
			awayRows = append(awayRows, row)
			photoIDs = append(photoIDs, *row.PhotoID)
		}
	}
	copies := map[int64][]store.ListDuplicateFilesOfPhotosRow{}
	if len(photoIDs) > 0 {
		found, err := r.queries.ListDuplicateFilesOfPhotos(ctx, photoIDs)
		if err != nil {
			return fmt.Errorf("look up copies: %w", err)
		}
		for _, c := range found {
			copies[*c.PhotoID] = append(copies[*c.PhotoID], c)
		}
	}
	promotedRows := map[int64]bool{}
	for _, row := range awayRows {
		if len(copies[*row.PhotoID]) == 0 {
			continue
		}
		promoted, err := r.promoteCopy(ctx, row, copies[*row.PhotoID])
		if err != nil {
			return err
		}
		promotedRows[row.ID] = promoted
	}
	var lost []int64
	for _, id := range away {
		if !promotedRows[id] {
			lost = append(lost, id)
		}
	}
	away = lost
	if len(away) == 0 {
		return nil
	}
	missed, err := r.queries.MissPhotoFiles(ctx, away)
	if err != nil {
		return fmt.Errorf("count missed scans: %w", err)
	}
	for _, row := range missed {
		r.result.Missing++
		if row.MissedScans < missedToMissing || row.MissingSince != nil {
			continue
		}
		trashed, err := r.trash(ctx, row)
		if err != nil {
			return err
		}
		if err := r.queries.MarkPhotoFilesMissing(ctx, store.MarkPhotoFilesMissingParams{Ids: []int64{row.ID}, TrashedByScan: trashed}); err != nil {
			return fmt.Errorf("mark file missing: %w", err)
		}
		if trashed {
			r.result.Trashed++
		}
	}
	return nil
}

// trash moves the photo of a missing file to the trash and tells whether the scan did it:
// a photo already in the trash, or one hidden under another, stays as it is. The JPEG over a
// RAW that went is shown without it, see SyncHasRAW. The RAW under a JPEG that went takes its
// place if its own file is there, see DetachRAW.
func (r *scanRun) trash(ctx context.Context, row store.PhotoFile) (bool, error) {
	if row.PhotoID == nil {
		return false, nil
	}
	photo, err := r.queries.GetPhoto(ctx, *row.PhotoID)
	if err != nil {
		return false, fmt.Errorf("look up photo: %w", err)
	}
	if photo.DeletedAt != nil || photo.PurgedAt != nil {
		return false, nil
	}
	err = pgx.BeginFunc(ctx, r.Ingest.Pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		if err := q.LockPhotoLinks(ctx); err != nil {
			return fmt.Errorf("lock links: %w", err)
		}
		if _, err := q.DetachRAW(ctx, photo.ID); err != nil {
			return fmt.Errorf("keep the RAW: %w", err)
		}
		return q.TrashPhotos(ctx, store.TrashPhotosParams{Ids: []int64{photo.ID}, ActorID: photo.OwnerID})
	})
	if err != nil {
		return false, fmt.Errorf("trash photo: %w", err)
	}
	after, err := r.queries.GetPhoto(ctx, photo.ID)
	if err != nil {
		return false, fmt.Errorf("look up photo: %w", err)
	}
	return after.DeletedAt != nil, nil
}

const (
	maxFolderDepth = 3
	maxFolders     = 1000
)

// Folders lists the folders of the folders mount that can be chosen as library
// folders, without the mount itself.
func (s *Service) Folders() ([]string, error) {
	root, err := os.OpenRoot(s.Ingest.Layout.Folders)
	if err != nil {
		return nil, fmt.Errorf("open folders mount: %w", err)
	}
	defer root.Close()

	folders := []string{}
	err = fs.WalkDir(root.FS(), ".", func(p string, entry fs.DirEntry, err error) error {
		if err != nil {
			if p == "." {
				return err
			}
			return fs.SkipDir
		}
		if p == "." || !entry.IsDir() {
			return nil
		}
		if skipped(entry.Name()) || !utf8.ValidString(p) {
			return fs.SkipDir
		}
		folders = append(folders, p)
		if len(folders) >= maxFolders {
			return fs.SkipAll
		}
		if strings.Count(p, "/")+1 >= maxFolderDepth {
			return fs.SkipDir
		}
		return nil
	})
	return folders, err
}

// CheckPath tells whether path is a folder inside the folders mount that a library folder may
// have: it exists, is not a link, and holds or is held by no other library folder.
func (s *Service) CheckPath(ctx context.Context, path string) error {
	root, err := os.OpenRoot(s.Ingest.Layout.Folders)
	if err != nil {
		return fmt.Errorf("open folders mount: %w", err)
	}
	defer root.Close()
	info, err := root.Lstat(path)
	if err != nil || !info.IsDir() {
		return ErrFolderMissing
	}
	existing, err := store.New(s.Ingest.Pool).ListLibraryFolders(ctx)
	if err != nil {
		return fmt.Errorf("list folders: %w", err)
	}
	for _, f := range existing {
		if f.Path == path || strings.HasPrefix(f.Path, path+"/") || strings.HasPrefix(path, f.Path+"/") {
			return ErrOverlap
		}
	}
	return nil
}

// promoteCopy gives a photo whose file is away the file of a copy that is still there, in
// this folder or in another of the owner's: the photo keeps its place and nothing goes to the
// trash. The row of the file that went is dropped first, as a photo has one source.
func (r *scanRun) promoteCopy(ctx context.Context, row store.PhotoFile, copies []store.ListDuplicateFilesOfPhotosRow) (bool, error) {
	photo, err := r.queries.GetPhoto(ctx, *row.PhotoID)
	if err != nil {
		return false, fmt.Errorf("look up photo: %w", err)
	}
	if photo.PurgedAt != nil {
		return false, nil
	}
	for _, c := range copies {
		if c.FolderID == r.folder.ID {
			if !r.seen[c.Path] {
				continue
			}
		} else if info, err := r.root.Lstat(c.FolderPath + "/" + c.Path); err != nil || !info.Mode().IsRegular() {
			continue
		}
		source := c.FolderPath + "/" + c.Path
		tx, err := r.Ingest.Pool.Begin(ctx)
		if err != nil {
			return false, fmt.Errorf("begin transaction: %w", err)
		}
		q := store.New(tx)
		from := &row.Path
		if c.FolderID != r.folder.ID {
			from = nil
			err = q.AddLibraryFilesGone(ctx, store.AddLibraryFilesGoneParams{Event: "missing", Ids: []int64{row.ID}})
		}
		if err == nil {
			err = q.DeletePhotoFiles(ctx, []int64{row.ID})
		}
		if err == nil {
			err = q.PromotePhotoFile(ctx, store.PromotePhotoFileParams{ID: c.ID, FromPath: from})
		}
		if err == nil {
			err = q.SetPhotoSourcePath(ctx, store.SetPhotoSourcePathParams{ID: photo.ID, SourcePath: &source})
		}
		if err == nil {
			err = tx.Commit(ctx)
		}
		tx.Rollback(ctx)
		if err != nil {
			return false, fmt.Errorf("promote copy: %w", err)
		}
		r.result.Moved++
		if row.TrashedByScan {
			if err := r.restore(ctx, photo.ID); err != nil {
				return true, err
			}
		}
		return true, nil
	}
	return false, nil
}
