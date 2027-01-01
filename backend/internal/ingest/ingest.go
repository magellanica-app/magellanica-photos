// Package ingest is the single way a photo or a video enters the library,
// whatever its source.
package ingest

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	"github.com/magellanica-app/magellanica-photos/backend/internal/disk"
	"github.com/magellanica-app/magellanica-photos/backend/internal/jobs"
	"github.com/magellanica-app/magellanica-photos/backend/internal/storage"
	"github.com/magellanica-app/magellanica-photos/backend/internal/store"
)

// Job priorities. River runs lower numbers first, so a few new photos do not
// wait behind a bulk import.
const (
	PriorityInteractive = 2
	PriorityBulk        = 4
)

// The largest files an upload may carry. A folder scan has no limit, as its
// files are already on the server.
const (
	MaxPhotoBytes = 512 << 20
	MaxVideoBytes = 4 << 30
)

const sniffBytes = 512

var (
	// ErrUnsupported means the file is not a supported photo or video format.
	ErrUnsupported = errors.New("unsupported file format")
	// ErrTooLarge means an upload is larger than its kind of file may be.
	ErrTooLarge = errors.New("the file is too large")
	// ErrSourceUnavailable means the matching original in a library folder cannot be read.
	ErrSourceUnavailable = errors.New("the original in the library folder is unavailable")
)

// SupportVersion changes whenever the formats the application supports do. A library
// folder scan remembers the files it found unsupported and reads them again only after
// they change or this number grows, so a format added later brings its files in at the
// next scan with no migration. Raise it in the commit that adds a format.
const SupportVersion = 4

// ErrUnsupportedMessage tells a client which files are supported.
const ErrUnsupportedMessage = "only JPEG, PNG, WebP, HEIC, TIFF and camera RAW photos and MP4, MOV, 3GP, AVI, MKV and MTS videos are supported"

// Service adds photos and videos to the library.
type Service struct {
	Pool   *pgxpool.Pool
	Jobs   *river.Client[pgx.Tx]
	Layout storage.Layout
	// Limits of uploads in bytes. Zero means MaxPhotoBytes and MaxVideoBytes;
	// tests set smaller ones.
	PhotoLimit, VideoLimit int64
	// Disk refuses a file that would take the library below its reserve, with disk.ErrNoSpace.
	Disk *disk.Monitor
}

// room is how large a file the library and the database may still take.
func (s *Service) room(ctx context.Context) (int64, error) {
	return s.Disk.Room(ctx, disk.Library, disk.Database)
}

// limit returns the largest upload allowed for a MIME type.
func (s *Service) limit(mime string) int64 {
	if storage.IsVideo(mime) {
		return cmp.Or(s.VideoLimit, MaxVideoBytes)
	}
	return cmp.Or(s.PhotoLimit, MaxPhotoBytes)
}

// Result describes an ingested photo.
type Result struct {
	Photo store.Photo
	// MIME and Size describe the input to Ingest, including a duplicate.
	MIME string
	Size int64
	// Duplicate means the owner already had this photo and nothing was added.
	Duplicate bool
	// Restored means the duplicate was in the trash and has been taken out of it.
	Restored bool
	// InTrash means a folder scan found a duplicate in the trash and left it there.
	InTrash bool
	// Purged means a folder scan found a photo the owner deleted permanently and
	// did not add it again.
	Purged bool
}

// Ingest stores the photo read from r and queues its processing.
func (s *Service) Ingest(ctx context.Context, ownerID int64, r io.Reader, name string, priority int) (Result, error) {
	return s.ingest(ctx, ownerID, r, name, priority, false, true, nil)
}

// Receive adds a photo a sync client sends, such as one over WebDAV. Like a
// folder scan, it leaves photos the owner has deleted as they are: a phone that
// sends its camera roll again gives no sign that the owner wants them back.
// takenAt is when the client says the photo was taken, if it does: it dates a
// file with no date of its own.
func (s *Service) Receive(ctx context.Context, ownerID int64, r io.Reader, name string, takenAt *time.Time) (Result, error) {
	return s.ingest(ctx, ownerID, r, name, PriorityBulk, true, true, takenAt)
}

// ErrChecksum tells that a received file is not the one its sender described.
var ErrChecksum = errors.New("the file does not match its checksum")

// ReceiveFile adds a file already written to the library's temporary folder, as Receive adds a
// stream, once it matches the SHA-256 its sender gave. The file is moved when it is stored and
// stays otherwise, for the caller to remove.
func (s *Service) ReceiveFile(ctx context.Context, ownerID int64, path, name string, want []byte, takenAt *time.Time) (Result, error) {
	file, err := os.Open(path)
	if err != nil {
		return Result{}, fmt.Errorf("open upload: %w", err)
	}
	defer file.Close()

	hash := sha256.New()
	size, err := io.Copy(hash, file)
	if err != nil {
		return Result{}, fmt.Errorf("read upload: %w", err)
	}
	sum := hash.Sum(nil)
	if !bytes.Equal(sum, want) {
		return Result{}, ErrChecksum
	}
	head := make([]byte, sniffBytes)
	n, err := file.ReadAt(head, 0)
	if err != nil && !errors.Is(err, io.EOF) {
		return Result{}, fmt.Errorf("read upload: %w", err)
	}
	mime, ok := detectNamedMIME(head[:n], name)
	if !ok {
		return Result{}, ErrUnsupported
	}
	if size > s.limit(mime) {
		return Result{}, ErrTooLarge
	}
	// The file is on the library's disk and only moves, so that disk needs no room for it.
	// Refusing it would leave it there, keeping the disk below its reserve.
	if _, err := s.Disk.Room(ctx, disk.Database); err != nil {
		return Result{}, err
	}
	// The bytes arrived over several requests, none of which waited for the disk.
	if err := file.Sync(); err != nil {
		return Result{}, fmt.Errorf("flush upload: %w", err)
	}

	result, err := s.store(ctx, path, store.InsertPhotoParams{
		OwnerID:      ownerID,
		Sha256:       sum,
		Mime:         mime,
		Size:         size,
		OriginalName: cleanName(name),
		SentTakenAt:  takenAt,
	}, PriorityBulk, true)
	result.MIME, result.Size = mime, size
	return result, err
}

// ImportStream adds a file a scan reads from an archive with no random access,
// such as an entry of a .tgz. It works as Import does, but has to store the file
// before it knows whether the library already has it.
func (s *Service) ImportStream(ctx context.Context, ownerID int64, r io.Reader, name string) (Result, error) {
	return s.ingest(ctx, ownerID, r, name, PriorityBulk, true, false, nil)
}

func (s *Service) ingest(ctx context.Context, ownerID int64, r io.Reader, name string, priority int, keepDeleted, limited bool, takenAt *time.Time) (Result, error) {
	buffered := bufio.NewReaderSize(r, 4096)
	head, err := buffered.Peek(sniffBytes)
	if err != nil && !errors.Is(err, io.EOF) {
		return Result{}, fmt.Errorf("read upload: %w", err)
	}
	mime, ok := detectNamedMIME(head, name)
	if !ok {
		return Result{}, ErrUnsupported
	}

	var src io.Reader = buffered
	limit := s.limit(mime)
	if limited {
		// One byte past the limit tells a file of exactly the limit from a larger one.
		src = io.LimitReader(buffered, limit+1)
	}
	room, err := s.room(ctx)
	if err != nil {
		return Result{}, err
	}
	// A request may not say how long it is, so the bytes are counted as they arrive.
	tmp, sum, size, err := s.writeTemp(&roomReader{r: src, left: room, measure: func() (int64, error) { return s.room(ctx) }})
	if err != nil {
		return Result{}, err
	}
	defer os.Remove(tmp) // Fails harmlessly once the file has been moved.
	if limited && size > limit {
		return Result{}, ErrTooLarge
	}

	result, err := s.store(ctx, tmp, store.InsertPhotoParams{
		OwnerID:      ownerID,
		Sha256:       sum,
		Mime:         mime,
		Size:         size,
		OriginalName: cleanName(name),
		SentTakenAt:  takenAt,
	}, priority, keepDeleted)
	result.MIME, result.Size = mime, size
	return result, err
}

// Import adds a photo found by a folder scan. Unlike an upload, it leaves photos
// the owner has deleted as they are: the source folder stays in place, and a later
// scan is no sign that the owner wants them back. It hashes the file first and
// writes nothing for a file it already knows, so that scanning a folder again
// costs only reads.
func (s *Service) Import(ctx context.Context, ownerID int64, file io.ReadSeeker, name string) (Result, error) {
	head := make([]byte, sniffBytes)
	n, err := io.ReadFull(file, head)
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		return Result{}, fmt.Errorf("read file: %w", err)
	}
	mime, ok := detectNamedMIME(head[:n], name)
	if !ok {
		return Result{}, ErrUnsupported
	}

	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return Result{}, fmt.Errorf("read file: %w", err)
	}
	hash := sha256.New()
	length, err := io.Copy(hash, file)
	if err != nil {
		return Result{}, fmt.Errorf("read file: %w", err)
	}
	queries := store.New(s.Pool)
	existing, err := queries.GetPhotoByHash(ctx, store.GetPhotoByHashParams{OwnerID: ownerID, Sha256: hash.Sum(nil)})
	if err == nil {
		present, err := s.originalPresent(ctx, queries, existing)
		if err != nil {
			return Result{}, err
		}
		if present {
			return importedDuplicate(existing), nil
		}
		// A file a scan has found away is stored below, and a photo in the trash stays there.
		if existing.SourcePath != nil && !s.fileGone(ctx, queries, existing) {
			return Result{}, ErrSourceUnavailable
		}
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return Result{}, fmt.Errorf("look up photo: %w", err)
	}

	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return Result{}, fmt.Errorf("read file: %w", err)
	}
	room, err := s.room(ctx)
	if err != nil {
		return Result{}, err
	}
	if length > room {
		return Result{}, disk.ErrNoSpace
	}
	tmp, sum, size, err := s.writeTemp(file)
	if err != nil {
		return Result{}, err
	}
	defer os.Remove(tmp) // Fails harmlessly once the file has been moved.

	return s.store(ctx, tmp, store.InsertPhotoParams{
		OwnerID:      ownerID,
		Sha256:       sum,
		Mime:         mime,
		Size:         size,
		OriginalName: cleanName(name),
	}, PriorityBulk, true)
}

func importedDuplicate(photo store.Photo) Result {
	return Result{
		Photo:     photo,
		Duplicate: true,
		InTrash:   photo.DeletedAt != nil && photo.PurgedAt == nil,
		Purged:    photo.PurgedAt != nil,
	}
}

// PurgeOptions says what a permanent delete does beyond the library itself.
type PurgeOptions struct {
	// DeleteFiles deletes the photo's files in the library folders that allow it, as long as all
	// of them are among Confirmed, which are paths relative to the library folders mount.
	DeleteFiles bool
	Confirmed   map[string]bool
	// Forget leaves no trace of the photo, so that its file, which stays, can come in again. The
	// photo need not be in the trash, and nothing hidden under it goes with it.
	Forget bool
}

// Purge permanently deletes a photo from the owner's trash, with its files and
// the video of a Live Photo. It does nothing if the photo is not in the trash.
// Once started, it ignores cancellation, so that a closed page cannot separate
// a record from its files. The files of library folders stay unless options say
// otherwise; a *FileRefusedError means one could not go and nothing was deleted.
func (s *Service) Purge(ctx context.Context, ownerID, photoID int64, options PurgeOptions) error {
	ctx = context.WithoutCancel(ctx)
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}
	defer tx.Rollback(ctx)

	queries := store.New(tx)
	if options.Forget {
		if err := queries.LockPhotoLinks(ctx); err != nil {
			return fmt.Errorf("lock links: %w", err)
		}
		if err := queries.SetPhotoApart(ctx, photoID); err != nil {
			return fmt.Errorf("set photo apart: %w", err)
		}
	}
	trashed := store.GetTrashedPhotoParams{ID: photoID, OwnerID: ownerID}
	photo, err := queries.GetTrashedPhoto(ctx, trashed)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("look up photo: %w", err)
	}
	if err := queries.LockPhotoFile(ctx, store.LockPhotoFileParams{OwnerID: ownerID, Sha256: photo.Sha256}); err != nil {
		return fmt.Errorf("lock photo: %w", err)
	}
	photo, err = queries.GetTrashedPhoto(ctx, trashed)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil // Restored or purged while waiting for the lock.
	}
	if err != nil {
		return fmt.Errorf("look up photo: %w", err)
	}
	// Looked up while the photo and its versions are still there.
	var folderFiles []FolderFiles
	if options.DeleteFiles {
		if folderFiles, err = s.folderFiles(ctx, queries, ownerID, []int64{photoID}); err != nil {
			return err
		}
	}
	if _, err := queries.PurgePhoto(ctx, store.PurgePhotoParams{ID: photoID, OwnerID: ownerID}); err != nil {
		return fmt.Errorf("delete photo: %w", err)
	}
	if err := queries.DeletePhotoMemberships(ctx, photoID); err != nil {
		return fmt.Errorf("delete photo memberships: %w", err)
	}
	purged := []store.Photo{photo}

	// The versions hidden under the photo, such as the video of a Live Photo
	// or the original of an edited copy, go with it.
	hidden, err := queries.ListHiddenVersions(ctx, photoID)
	if err != nil {
		return fmt.Errorf("look up versions: %w", err)
	}
	for _, version := range hidden {
		if err := queries.LockPhotoFile(ctx, store.LockPhotoFileParams{OwnerID: version.OwnerID, Sha256: version.Sha256}); err != nil {
			return fmt.Errorf("lock version: %w", err)
		}
		version, err := queries.PurgeHiddenPhoto(ctx, version.ID)
		if errors.Is(err, pgx.ErrNoRows) {
			continue
		}
		if err != nil {
			return fmt.Errorf("delete version: %w", err)
		}
		if err := queries.DeletePhotoMemberships(ctx, version.ID); err != nil {
			return fmt.Errorf("delete version memberships: %w", err)
		}
		purged = append(purged, version)
	}

	folderFiles = slices.DeleteFunc(folderFiles, func(f FolderFiles) bool { return len(f.rows) == 0 })
	var root *os.Root
	if len(folderFiles) > 0 {
		root, err = os.OpenRoot(s.Layout.Folders)
		if err != nil {
			return &FileRefusedError{folderFiles[0].from[0], RefusedUnavailable, err}
		}
		defer root.Close()
	}

	// The records go only if the files do, all of them: each original is first moved aside, and
	// moved back if another cannot be or the records stay.
	var aside []asideFile
	committed := false
	defer func() {
		// Runs before the rollback, while the files are still locked.
		if committed {
			return
		}
		for _, moved := range aside {
			if err := moved.putBack(); err != nil {
				slog.Error("put back an original", "file", moved.to, "to", moved.from, "error", err)
			}
		}
	}()
	for _, p := range purged {
		if p.SourcePath != nil {
			continue // A file in a library folder: it stays, or goes below.
		}
		original := s.Layout.Original(p.OwnerID, p.Sha256, p.Mime)
		// On the originals' disk, and removed by the daily cleanup if this process dies here.
		moved := filepath.Join(s.Layout.TempDir(), fmt.Sprintf("purge-%d", p.ID))
		err := os.Rename(original, moved)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return fmt.Errorf("remove original: %w", err)
		}
		aside = append(aside, asideFile{nil, original, moved})
		// The cleanup goes by age, and the file must not look old while it may come back.
		now := time.Now()
		if err := os.Chtimes(moved, now, now); err != nil {
			slog.Warn("touch an original being removed", "file", moved, "error", err)
		}
	}
	for _, files := range folderFiles {
		moved, err := s.setAside(root, files, options.Confirmed)
		aside = append(aside, moved...)
		if err != nil {
			return err
		}
		// Without its row, a new file of the same name is a new photo.
		rows := make([]int64, len(files.rows))
		for i, row := range files.rows {
			rows[i] = row.ID
		}
		if err := queries.AddLibraryFilesGone(ctx, store.AddLibraryFilesGoneParams{Event: "deleted", Ids: rows}); err != nil {
			return fmt.Errorf("record the deletion of files: %w", err)
		}
		if err := queries.DeletePhotoFiles(ctx, rows); err != nil {
			return fmt.Errorf("forget files: %w", err)
		}
	}
	if options.Forget {
		if err := queries.ForgetFilesOfPhoto(ctx, photoID); err != nil {
			return fmt.Errorf("forget files: %w", err)
		}
		if err := queries.DeletePurgedPhoto(ctx, photoID); err != nil {
			return fmt.Errorf("forget photo: %w", err)
		}
	}
	if !options.Forget && slices.ContainsFunc(purged, func(p store.Photo) bool { return p.SourcePath != nil }) {
		ids := make([]int64, len(purged))
		for i, p := range purged {
			ids[i] = p.ID
		}
		if err := queries.LockFolderEdits(ctx, ownerID); err != nil {
			return fmt.Errorf("lock edits: %w", err)
		}
		if err := queries.AddFolderDeletions(ctx, ids); err != nil {
			return fmt.Errorf("record the deletion: %w", err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit: %w", err)
	}
	committed = true
	for _, moved := range aside {
		if err := moved.remove(); err != nil && !errors.Is(err, os.ErrNotExist) {
			slog.Warn("remove original", "file", moved.to, "error", err)
		}
	}

	// A stray preview is harmless: photo ids are never reused.
	for _, p := range purged {
		files := []string{s.Layout.Motion(p.ID), s.Layout.Copy(p.ID), s.Layout.Clean(p.ID)}
		if p.PreviewFormat != nil {
			for _, kind := range []string{storage.PreviewGrid, storage.PreviewViewer} {
				files = append(files, s.Layout.Preview(p.ID, kind, *p.PreviewFormat))
			}
		}
		for _, file := range files {
			if err := os.Remove(file); err != nil && !errors.Is(err, os.ErrNotExist) {
				slog.Warn("remove preview", "photo", p.ID, "error", err)
			}
		}
	}
	return nil
}

func (s *Service) writeTemp(r io.Reader) (path string, sum []byte, size int64, err error) {
	tmp, err := os.CreateTemp(s.Layout.TempDir(), "upload-*")
	if err != nil {
		return "", nil, 0, fmt.Errorf("create temporary file: %w", err)
	}
	defer func() {
		if err != nil {
			tmp.Close()
			os.Remove(tmp.Name())
		}
	}()

	hash := sha256.New()
	size, err = io.Copy(io.MultiWriter(tmp, hash), r)
	if errors.Is(err, syscall.ENOSPC) {
		return "", nil, 0, fmt.Errorf("write upload: %w", disk.ErrNoSpace)
	}
	if err != nil {
		return "", nil, 0, fmt.Errorf("write upload: %w", err)
	}
	if err = tmp.Sync(); err != nil {
		return "", nil, 0, fmt.Errorf("flush upload: %w", err)
	}
	if err = tmp.Close(); err != nil {
		return "", nil, 0, fmt.Errorf("close upload: %w", err)
	}
	return tmp.Name(), hash.Sum(nil), size, nil
}

// store moves the temporary file into the library and creates the photo and its
// job in one transaction, so neither the record nor the job can exist alone. An
// original left behind by a failure here is harmless, and the next upload reuses it.
// With keepDeleted, a photo in the trash or deleted permanently stays that way.
func (s *Service) store(ctx context.Context, tmp string, params store.InsertPhotoParams, priority int, keepDeleted bool) (Result, error) {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return Result{}, fmt.Errorf("begin transaction: %w", err)
	}
	defer tx.Rollback(ctx)

	queries := store.New(tx)
	err = queries.LockPhotoFile(ctx, store.LockPhotoFileParams{OwnerID: params.OwnerID, Sha256: params.Sha256})
	if err != nil {
		return Result{}, fmt.Errorf("lock photo: %w", err)
	}

	existing, err := queries.GetPhotoByHash(ctx, store.GetPhotoByHashParams{OwnerID: params.OwnerID, Sha256: params.Sha256})
	switch {
	case err == nil && existing.PurgedAt != nil && keepDeleted:
		return importedDuplicate(existing), nil
	case err == nil && existing.PurgedAt == nil:
		present, err := s.originalPresent(ctx, queries, existing)
		if err != nil {
			return Result{}, err
		}
		if !present && existing.SourcePath != nil {
			if !s.fileGone(ctx, queries, existing) {
				return Result{}, ErrSourceUnavailable
			}
			// The photo was read from a library folder whose file a scan found away, and
			// somebody has the file to upload: it becomes the photo's original in the
			// library, so the photo works again. The file in the folder, if it comes back,
			// is a duplicate.
			existing, err = s.adopt(ctx, queries, tmp, existing)
			if err != nil {
				return Result{}, err
			}
		} else if !present {
			if _, err := s.Jobs.InsertTx(ctx, tx, jobs.ProcessPhotoArgs{PhotoID: existing.ID}, &river.InsertOpts{Priority: priority}); err != nil {
				return Result{}, fmt.Errorf("queue repaired photo: %w", err)
			}
			path := s.Layout.Original(existing.OwnerID, existing.Sha256, existing.Mime)
			if err := moveOriginal(s.Layout.Library, tmp, path); err != nil {
				return Result{}, err
			}
			if err := queries.SetPhotoDamaged(ctx, store.SetPhotoDamagedParams{Damaged: false, ID: existing.ID, Sha256: existing.Sha256}); err != nil {
				return Result{}, fmt.Errorf("record repair: %w", err)
			}
		}
		if params.SentTakenAt != nil {
			err := queries.SetSentTakenAt(ctx, store.SetSentTakenAtParams{SentTakenAt: *params.SentTakenAt, ID: existing.ID})
			if err != nil {
				return Result{}, fmt.Errorf("record the date: %w", err)
			}
		}
		if keepDeleted {
			if err := tx.Commit(ctx); err != nil {
				return Result{}, fmt.Errorf("commit: %w", err)
			}
			return importedDuplicate(existing), nil
		}
		return s.duplicate(ctx, tx, queries, existing)
	case err == nil:
		// Uploading a permanently deleted photo adds it again.
		if err := queries.DeletePurgedPhoto(ctx, existing.ID); err != nil {
			return Result{}, fmt.Errorf("forget deleted photo: %w", err)
		}
	case !errors.Is(err, pgx.ErrNoRows):
		return Result{}, fmt.Errorf("look up photo: %w", err)
	}

	path := s.Layout.Original(params.OwnerID, params.Sha256, params.Mime)
	if err := moveOriginal(s.Layout.Library, tmp, path); err != nil {
		return Result{}, err
	}

	photo, err := queries.InsertPhoto(ctx, params)
	if err != nil {
		return Result{}, fmt.Errorf("insert photo: %w", err)
	}
	_, err = s.Jobs.InsertTx(ctx, tx, jobs.ProcessPhotoArgs{PhotoID: photo.ID}, &river.InsertOpts{Priority: priority})
	if err != nil {
		return Result{}, fmt.Errorf("queue photo: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return Result{}, fmt.Errorf("commit: %w", err)
	}
	return Result{Photo: photo}, nil
}

func (s *Service) originalPresent(ctx context.Context, queries *store.Queries, photo store.Photo) (bool, error) {
	if photo.PurgedAt != nil {
		return true, nil // A tombstone is enough for an import to skip this hash.
	}
	if photo.DamagedAt != nil && photo.SourcePath == nil {
		return false, nil
	}
	if photo.SourcePath != nil {
		file, err := queries.GetPhotoFileOfPhoto(ctx, &photo.ID)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return false, fmt.Errorf("look up the photo's file: %w", err)
		}
		if err == nil && Overwritten(file.Problem, file.Detail) {
			return false, nil
		}
	}
	present, err := s.Layout.HasOriginal(photo.OwnerID, photo.Sha256, photo.Mime, photo.SourcePath, photo.Size)
	if err != nil {
		if photo.SourcePath != nil {
			return false, nil // store takes a new copy only once a scan has found the file away.
		}
		return false, fmt.Errorf("check original: %w", err)
	}
	return present, nil
}

// moveOriginal puts a file, whose content is already on the disk, in its place in the library, and
// writes that through before the database says it is there.
func moveOriginal(library, tmp, path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return fmt.Errorf("create photo folder: %w", err)
	}
	if err := os.Rename(tmp, path); err != nil {
		return fmt.Errorf("move photo into place: %w", err)
	}
	if err := storage.SyncDirs(filepath.Dir(path), library); err != nil {
		return fmt.Errorf("write the photo's folder to the disk: %w", err)
	}
	return nil
}

// Overwritten tells from what a scan recorded that a library folder file now holds something
// else than its photo: the content of another photo, or no photo at all.
func Overwritten(problem, detail *string) bool {
	if problem == nil {
		return false
	}
	return *problem == "conflict" || *problem == "failed" && detail != nil && *detail == ErrUnsupported.Error()
}

// fileGone tells whether a photo read from a library folder has lost its file for good: a scan
// found other content there, or found it away twice and it cannot be read now. A share that is only not mounted for a while
// is not that, or an upload during the outage would take the photo out of its folder, where the
// next edit of the file in Lightroom would make a new photo.
func (s *Service) fileGone(ctx context.Context, queries *store.Queries, photo store.Photo) bool {
	if photo.SourcePath == nil {
		return false
	}
	file, err := queries.GetPhotoFileOfPhoto(ctx, &photo.ID)
	if err != nil {
		return false
	}
	if Overwritten(file.Problem, file.Detail) {
		return true
	}
	return file.MissingSince != nil && s.Layout.Unavailable(photo.SourcePath, s.Layout.OriginalOf(photo.OwnerID, photo.Sha256, photo.Mime, photo.SourcePath))
}

// adopt keeps an uploaded file as the original of a photo that was read from a
// library folder, and ends the photo's source there. The photo goes on with its id,
// albums and previews.
func (s *Service) adopt(ctx context.Context, queries *store.Queries, tmp string, photo store.Photo) (store.Photo, error) {
	path := s.Layout.Original(photo.OwnerID, photo.Sha256, photo.Mime)
	if err := moveOriginal(s.Layout.Library, tmp, path); err != nil {
		return store.Photo{}, err
	}
	if err := queries.ForgetSourceOfPhoto(ctx, photo.ID); err != nil {
		return store.Photo{}, fmt.Errorf("forget source: %w", err)
	}
	// It may be a RAW that was gone from under its JPEG.
	if err := queries.SyncHasRAW(ctx, photo.OwnerID); err != nil {
		return store.Photo{}, fmt.Errorf("note the RAW files that are there: %w", err)
	}
	photo.SourcePath = nil
	return photo, nil
}

// duplicate handles a file the owner already has. Uploading a photo from the
// trash again means the owner wants it back. A file hidden under another
// photo, such as the video of a Live Photo or the original of an edited copy,
// is answered with the photo shown at the top and brings nothing back:
// restoring that photo would need the lock on its file too, which a purge
// takes before the hidden one's.
func (s *Service) duplicate(ctx context.Context, tx pgx.Tx, queries *store.Queries, photo store.Photo) (Result, error) {
	shown, err := queries.GetShownPhoto(ctx, photo.ID)
	if err != nil {
		return Result{}, fmt.Errorf("look up shown photo: %w", err)
	}
	// The transaction may hold a change already, as when an upload took over the file of a photo
	// read from a library folder, so the branches that restore nothing commit too.
	if shown.ID != photo.ID {
		if err := tx.Commit(ctx); err != nil {
			return Result{}, fmt.Errorf("commit: %w", err)
		}
		return Result{Photo: shown, Duplicate: true}, nil
	}
	if photo.DeletedAt == nil {
		if err := tx.Commit(ctx); err != nil {
			return Result{}, fmt.Errorf("commit: %w", err)
		}
		return Result{Photo: photo, Duplicate: true}, nil
	}
	restored, err := queries.RestorePhoto(ctx, photo.ID)
	if err != nil {
		return Result{}, fmt.Errorf("restore photo: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return Result{}, fmt.Errorf("commit: %w", err)
	}
	// A video may have come in while its photo was in the trash.
	if restored.ContentIdentifier != nil {
		if _, err := jobs.PairLivePhotos(ctx, s.Pool, &restored.OwnerID, restored.ContentIdentifier); err != nil {
			slog.Warn("pair live photo", "photo", restored.ID, "error", err)
		}
	}
	// So may the edited copy of an original, or the original of a copy.
	if _, err := jobs.LinkVersions(ctx, s.Pool, &restored.OwnerID, []int64{restored.ID}); err != nil {
		slog.Warn("link versions", "photo", restored.ID, "error", err)
	}
	return Result{Photo: restored, Duplicate: true, Restored: true}, nil
}

// detectNamedMIME uses the name to distinguish TIFF-based files and identify older QuickTime files.
func detectNamedMIME(head []byte, name string) (string, bool) {
	if len(head) >= 4 {
		switch string(head[:4]) {
		case "IIRO", "IIRS", "MMOR":
			return storage.RAWORF, true
		case "IIU\x00":
			return storage.RAWRW2, true
		case "II*\x00", "MM\x00*":
			if len(head) >= 12 && string(head[8:12]) == "CR\x02\x00" {
				return storage.RAWCR2, true
			}
			switch mime := storage.RAWMIME(filepath.Ext(cleanName(name))); mime {
			case storage.RAWNEF, storage.RAWNRW, storage.RAWCR2, storage.RAWARW, storage.RAWDNG, storage.RAWPEF, storage.RAWSRW, storage.RAWIIQ:
				return mime, true
			}
			// Many camera RAWs are TIFF files too, so only the name makes a plain one.
			switch strings.ToLower(filepath.Ext(cleanName(name))) {
			case ".tif", ".tiff":
				return "image/tiff", true
			}
		}
	}
	if len(head) >= 16 && string(head[:16]) == "FUJIFILMCCD-RAW " {
		return storage.RAWRAF, true
	}
	if mime, ok := detectMIME(head); ok {
		return mime, true
	}
	if len(head) >= 12 && string(head[:4]) == "RIFF" && string(head[8:12]) == "AVI " {
		return "video/x-msvideo", true
	}
	// Matroska names its document type in the header; WebM, which shares the magic, is not taken.
	if len(head) >= 4 && string(head[:4]) == "\x1a\x45\xdf\xa3" && bytes.Contains(head, []byte("matroska")) {
		return "video/x-matroska", true
	}
	switch strings.ToLower(filepath.Ext(cleanName(name))) {
	case ".mts", ".m2ts":
		if isTransportStream(head) {
			return "video/mp2t", true
		}
	case ".mov", ".qt":
		if isLegacyQuickTime(head) {
			return "video/quicktime", true
		}
	}
	return "", false
}

// isTransportStream looks for the sync byte of three packets in a row: the 188 bytes of an
// MPEG transport stream, or the 192 of AVCHD, which puts a time code before each.
func isTransportStream(head []byte) bool {
	synced := func(first, size int) bool {
		return len(head) > first+2*size && head[first] == 0x47 && head[first+size] == 0x47 && head[first+2*size] == 0x47
	}
	return synced(0, 188) || synced(4, 192)
}

// isLegacyQuickTime looks for a movie header or media data behind optional
// padding atoms. Large atoms can extend past the sniffed bytes.
func isLegacyQuickTime(head []byte) bool {
	fullWindow := len(head) == sniffBytes
	for len(head) >= 8 {
		size := uint64(binary.BigEndian.Uint32(head[:4]))
		header := 8
		if size == 1 {
			if len(head) < 16 {
				return false
			}
			size = binary.BigEndian.Uint64(head[8:16])
			header = 16
		}
		if size < uint64(header) || (!fullWindow && size > uint64(len(head))) {
			return false
		}
		switch string(head[4:8]) {
		case "moov":
			if size < uint64(header+8) || len(head) < header+8 {
				return false
			}
			child := head[header:]
			childSize := uint64(binary.BigEndian.Uint32(child[:4]))
			return string(child[4:8]) == "mvhd" && childSize >= 8 && childSize <= size-uint64(header)
		case "mdat":
			// Old QuickTime files may start with a media atom whose movie
			// header is at the end of the file, outside the sniffed bytes.
			if size > uint64(len(head)) {
				return len(head) > header
			}
		case "free", "skip", "wide":
		default:
			return false
		}
		if size > uint64(len(head)) {
			return false
		}
		head = head[int(size):]
	}
	return false
}

// detectMIME identifies a file by its content, not by its name. HEIC, MP4 and
// modern QuickTime use ftyp brands to tell their formats apart.
// http.DetectContentType is not used for it, as it calls any file with an mp4
// brand among its compatible ones a video, which a HEIC photo can be.
func detectMIME(head []byte) (string, bool) {
	if len(head) >= 12 && string(head[4:8]) == "ftyp" {
		return detectFtyp(head)
	}
	switch mime := http.DetectContentType(head); mime {
	case "image/jpeg", "image/png", "image/webp":
		return mime, true
	}
	return "", false
}

// detectFtyp names an ISO base media file by its major brand. Brands not
// listed, such as AVIF photos, are not supported.
func detectFtyp(head []byte) (string, bool) {
	if isHEIC(head) {
		return "image/heic", true
	}
	switch string(head[8:12]) {
	case "crx ":
		return storage.RAWCR3, true
	case "qt  ":
		return "video/quicktime", true
	case "isom", "iso2", "iso3", "iso4", "iso5", "iso6", "mp41", "mp42", "avc1", "M4V ", "XAVC":
		return "video/mp4", true
	case "3gp4", "3gp5", "3gp6", "3gp7", "3gp8", "3gp9":
		return "video/3gpp", true
	}
	return "", false
}

func isHEIC(head []byte) bool {
	if len(head) < 12 || string(head[4:8]) != "ftyp" {
		return false
	}
	switch string(head[8:12]) {
	case "heic", "heix", "hevc", "hevx", "heim", "heis", "hevm", "hevs":
		return true
	case "mif1", "msf1":
		// A generic brand: the compatible brands say what the file really holds.
		size := int(head[0])<<24 | int(head[1])<<16 | int(head[2])<<8 | int(head[3])
		for i := 16; i+4 <= size && i+4 <= len(head); i += 4 {
			switch string(head[i : i+4]) {
			case "heic", "heix", "hevc", "hevx":
				return true
			}
		}
	}
	return false
}

func cleanName(name string) string {
	name = strings.ReplaceAll(name, "\\", "/")
	name = filepath.Base(name)
	name = strings.ReplaceAll(strings.ToValidUTF8(name, ""), "\x00", "")
	if name == "." || name == "/" {
		return ""
	}
	for utf8.RuneCountInString(name) > 255 {
		name = string([]rune(name)[:255])
	}
	return name
}

// roomAgain is how many bytes may come before the room is measured again: other uploads
// write to the same disk meanwhile.
const roomAgain = 64 << 20

// roomReader fails with disk.ErrNoSpace once more than left bytes have come, or the disk
// has meanwhile filled up to its reserve.
type roomReader struct {
	r    io.Reader
	left int64
	// measure returns the room there is now; since counts the bytes since it was asked.
	measure func() (int64, error)
	since   int64
}

func (r *roomReader) Read(p []byte) (int, error) {
	if r.measure != nil && r.since >= roomAgain {
		room, err := r.measure()
		if err != nil {
			return 0, err
		}
		r.left, r.since = min(r.left, room), 0
	}
	n, err := r.r.Read(p)
	if int64(n) > r.left {
		return 0, disk.ErrNoSpace
	}
	r.left -= int64(n)
	r.since += int64(n)
	return n, err
}
