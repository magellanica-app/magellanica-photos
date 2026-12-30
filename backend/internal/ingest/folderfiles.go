package ingest

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/magellanica-app/magellanica-photos/backend/internal/sidecar"
	"github.com/magellanica-app/magellanica-photos/backend/internal/store"
)

// Why a file of a library folder was not deleted, and its photo stayed in the trash.
const (
	RefusedUnavailable = "unavailable" // The folder is not there, as when its share is not mounted.
	RefusedMissing     = "missing"     // The file is not where the last scan saw it: it may have been moved.
	RefusedChanged     = "changed"     // The file is not what the last scan read.
	RefusedUnlisted    = "unlisted"    // The file was not among those the user confirmed.
	RefusedDenied      = "denied"      // The file system does not let the application delete it.
)

// FileRefusedError means a photo was not deleted because one of its library folder files may not be.
type FileRefusedError struct {
	Path   string // Relative to the library folders mount.
	Reason string
	Cause  error
}

func (e *FileRefusedError) Error() string {
	return fmt.Sprintf("file %s not deleted: %s: %v", e.Path, e.Reason, e.Cause)
}

func (e *FileRefusedError) Unwrap() error { return e.Cause }

// FolderFiles is what deleting a photo for good means for the library folders. Paths are relative
// to the library folders mount.
type FolderFiles struct {
	PhotoID int64
	// Delete are the files that go with the photo: its own, those of the versions hidden under it
	// and their XMP files.
	Delete []string
	// Earlier tells that the photo was trashed before deleting files was turned on.
	Earlier bool
	// Stay are identical copies, and files of folders that keep theirs.
	Stay []string

	rows []store.PhotoFile // Source rows of folders that delete files, with the paths in sources.
	from []string
	xmp  []string
}

// FolderFilesOf tells which library folder files go and which stay when the owner's trashed photos
// are deleted for good in this order. Photos with no such files are left out.
func (s *Service) FolderFilesOf(ctx context.Context, ownerID int64, ids []int64) ([]FolderFiles, error) {
	return s.folderFiles(ctx, store.New(s.Pool), ownerID, ids)
}

func (s *Service) folderFiles(ctx context.Context, q *store.Queries, ownerID int64, ids []int64) ([]FolderFiles, error) {
	rows, err := q.ListFolderFilesOfTrashed(ctx, store.ListFolderFilesOfTrashedParams{Ids: ids, OwnerID: ownerID})
	if err != nil {
		return nil, fmt.Errorf("list folder files: %w", err)
	}
	if len(rows) == 0 {
		return nil, nil
	}
	byPhoto := map[int64]*FolderFiles{}
	for _, row := range rows {
		files := byPhoto[row.TopID]
		if files == nil {
			files = &FolderFiles{PhotoID: row.TopID}
			byPhoto[row.TopID] = files
		}
		source := row.FolderPath + "/" + row.PhotoFile.Path
		if row.PhotoFile.State != "source" || !row.DeleteFiles {
			if row.PhotoFile.MissingSince == nil {
				files.Stay = append(files.Stay, source)
			}
			continue
		}
		files.rows = append(files.rows, row.PhotoFile)
		files.from = append(files.from, source)
		if row.PhotoFile.MissingSince == nil {
			files.Delete = append(files.Delete, source)
			files.Earlier = files.Earlier || row.Earlier
		}
	}

	names := directoryNames{folders: s.Layout.Folders, removed: map[string]bool{}, known: map[string][]string{}}
	var out []FolderFiles
	for _, id := range ids {
		files := byPhoto[id]
		if files == nil {
			continue
		}
		delete(byPhoto, id)
		for _, p := range files.Delete {
			names.removed[p] = true
		}
		for _, p := range files.Delete {
			files.xmp = append(files.xmp, names.sidecarsOf(p)...)
		}
		files.Delete = append(files.Delete, files.xmp...)
		out = append(out, *files)
	}
	return out, nil
}

// directoryNames finds XMP files by what is on the disk, as the database does not know every file.
type directoryNames struct {
	folders string
	removed map[string]bool
	known   map[string][]string
}

// sidecarsOf returns the XMP files of a file being removed that no other file left there shares.
func (d directoryNames) sidecarsOf(file string) []string {
	dir := path.Dir(file)
	names, ok := d.known[dir]
	if !ok {
		// A directory that cannot be read has no file that can be deleted either.
		entries, _ := os.ReadDir(filepath.Join(d.folders, filepath.FromSlash(dir)))
		for _, entry := range entries {
			if entry.Type().IsRegular() && !strings.HasPrefix(entry.Name(), ".") {
				names = append(names, entry.Name())
			}
		}
		d.known[dir] = names
	}
	var found []string
	for _, name := range names {
		xmp := path.Join(dir, name)
		subject := stem(name)
		if !sidecar.Is(name) || d.removed[xmp] || !describes(subject, path.Base(file)) {
			continue
		}
		shared := slices.ContainsFunc(names, func(other string) bool {
			ext := strings.ToLower(path.Ext(other))
			return ext != ".xmp" && ext != ".acr" && ext != ".aae" && !d.removed[path.Join(dir, other)] && describes(subject, other)
		})
		if !shared {
			d.removed[xmp] = true
			found = append(found, xmp)
		}
	}
	return found
}

func stem(name string) string { return strings.TrimSuffix(name, path.Ext(name)) }

// describes tells whether an XMP file whose name without .xmp is subject may be for the file:
// IMG.xmp and IMG.JPG.xmp are for IMG.JPG.
func describes(subject, file string) bool {
	return strings.EqualFold(subject, file) || strings.EqualFold(subject, stem(file))
}

// asideFile is a file renamed for deletion, which is removed once the records are gone, or put back.
type asideFile struct {
	root     *os.Root // The folders mount, or nil for a path of its own in the library.
	from, to string
}

func (a asideFile) putBack() error {
	if a.root == nil {
		return os.Rename(a.to, a.from)
	}
	return putBack(a.root, a.to, a.from)
}

func (a asideFile) remove() error {
	if a.root == nil {
		return os.Remove(a.to)
	}
	return a.root.Remove(a.to)
}

// putBack never replaces a file that took the name meanwhile.
func putBack(root *os.Root, from, to string) error {
	if _, err := root.Lstat(to); !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("%s is taken: %w", to, fs.ErrExist)
	}
	return root.Rename(from, to)
}

// AsidePrefix begins the name a library folder file has while it is being deleted, followed by the
// photo's id and the file's name. It is in the same directory, as another may be on another
// file system, and scans leave out hidden files.
const AsidePrefix = ".magellanica-delete-"

func asideName(photoID int64, file string) string {
	return path.Join(path.Dir(file), fmt.Sprintf("%s%d-%s", AsidePrefix, photoID, path.Base(file)))
}

// setAside renames the files of a photo for deletion. It refuses as soon as one of them is not
// what the last scan read or was not confirmed. The files renamed until then are returned with an
// error too, for the caller to put back.
func (s *Service) setAside(root *os.Root, files FolderFiles, confirmed map[string]bool) (aside []asideFile, err error) {
	for _, p := range files.Delete {
		if !confirmed[p] {
			return nil, &FileRefusedError{p, RefusedUnlisted, errors.New("not confirmed")}
		}
	}
	rename := func(photoID int64, p string) error {
		to := asideName(photoID, p)
		if _, err := root.Lstat(to); err == nil {
			return &FileRefusedError{p, RefusedDenied, fs.ErrExist}
		}
		if err := root.Rename(p, to); err != nil {
			return &FileRefusedError{p, RefusedDenied, err}
		}
		aside = append(aside, asideFile{root, p, to})
		return nil
	}
	for i, row := range files.rows {
		p := files.from[i]
		folder := strings.TrimSuffix(p, "/"+row.Path)
		if info, err := root.Lstat(folder); err != nil || !info.IsDir() {
			return aside, &FileRefusedError{p, RefusedUnavailable, err}
		}
		err := s.Layout.CheckSource(filepath.Join(s.Layout.Folders, filepath.FromSlash(p)))
		if errors.Is(err, fs.ErrNotExist) {
			if row.MissingSince != nil {
				continue // Deleted by its owner already, as the scans found.
			}
			return aside, &FileRefusedError{p, RefusedMissing, err}
		}
		if err != nil {
			return aside, &FileRefusedError{p, RefusedChanged, err}
		}
		info, err := root.Lstat(p)
		if err != nil {
			return aside, &FileRefusedError{p, RefusedUnavailable, err}
		}
		// A file with a problem holds something else than the photo, though its size and time are recorded.
		if row.MissingSince != nil || row.Problem != nil || !info.Mode().IsRegular() || info.Size() != row.Size ||
			!info.ModTime().Truncate(time.Microsecond).Equal(row.Mtime.Truncate(time.Microsecond)) {
			return aside, &FileRefusedError{p, RefusedChanged, errors.New("the file is not what the last scan read")}
		}
		if err := rename(*row.PhotoID, p); err != nil {
			return aside, err
		}
	}
	for _, p := range files.xmp {
		if err := rename(files.PhotoID, p); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return aside, err
		}
	}
	return aside, nil
}

// ResolveAside finishes the deletion of a library folder file that a crash interrupted: the file
// goes if its photo was deleted, and gets its name back if not. file is relative to the mount.
func (s *Service) ResolveAside(ctx context.Context, root *os.Root, file string) error {
	idText, name, ok := strings.Cut(strings.TrimPrefix(path.Base(file), AsidePrefix), "-")
	id, err := strconv.ParseInt(idText, 10, 64)
	if !ok || err != nil || name == "" {
		return nil // Not a name the application gives.
	}
	original := path.Join(path.Dir(file), name)

	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}
	defer tx.Rollback(ctx)
	q := store.New(tx)
	photo, err := q.GetPhoto(ctx, id)
	if err == nil {
		// A deletion that is still going on holds this lock.
		if err := q.LockPhotoFile(ctx, store.LockPhotoFileParams{OwnerID: photo.OwnerID, Sha256: photo.Sha256}); err != nil {
			return fmt.Errorf("lock photo: %w", err)
		}
		photo, err = q.GetPhoto(ctx, id)
	}
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("look up photo: %w", err)
	}
	// The photo must be the one the file was of: another installation may read the same folder.
	deleted := err == nil && photo.PurgedAt != nil && photo.SourcePath != nil &&
		path.Dir(*photo.SourcePath) == path.Dir(original) && describes(stem(name), path.Base(*photo.SourcePath))
	if deleted {
		err = root.Remove(file)
	} else {
		err = putBack(root, file, original)
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	slog.Info("finished an interrupted deletion", "file", original, "deleted", deleted)
	return nil
}
