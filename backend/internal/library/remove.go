package library

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/magellanica-app/magellanica-photos/backend/internal/ingest"
	"github.com/magellanica-app/magellanica-photos/backend/internal/store"
)

// ErrNotWritable means the application cannot delete files in a library folder.
var ErrNotWritable = errors.New("the library folder is not writable")

const writeTest = ".magellanica-write-test"

// CheckWritable makes sure that files in a library folder can be renamed and deleted, by doing so
// with a file of its own: permissions alone do not tell on every NAS.
func (s *Service) CheckWritable(folder store.LibraryFolder) error {
	root, err := os.OpenRoot(s.Ingest.Layout.Folders)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrFolderMissing, err)
	}
	defer root.Close()
	name := folder.Path + "/" + writeTest
	file, err := root.Create(name)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrNotWritable, err)
	}
	file.Close()
	if err := root.Rename(name, name+"-2"); err != nil {
		root.Remove(name)
		return fmt.Errorf("%w: %v", ErrNotWritable, err)
	}
	if err := root.Remove(name + "-2"); err != nil {
		return fmt.Errorf("%w: %v", ErrNotWritable, err)
	}
	return nil
}

const forgetBatch = 200

// Remove stops reading a folder. Its photos leave the application with their albums and tags, and
// every file stays. A photo with an identical copy in another library folder is read from there on.
// Photos deleted permanently stay known, so that the folder can be added again without them. The
// folder need not be mounted. If it stops halfway, it goes on when asked again.
func (s *Service) Remove(ctx context.Context, folder store.LibraryFolder) error {
	unlock, err := s.lock(ctx, folder.ID)
	if err != nil {
		return err
	}
	defer unlock()
	// Without the mount no copy can take over.
	root, err := os.OpenRoot(s.Ingest.Layout.Folders)
	if err != nil {
		root = nil
	} else {
		defer root.Close()
	}

	queries := store.New(s.Ingest.Pool)
	// Nothing in this folder was seen, so only copies in other folders take over.
	run := &scanRun{Service: s, queries: queries, folder: folder, root: root, seen: map[string]bool{}, moved: map[int64]bool{}}
	for {
		rows, err := queries.ListPhotosOfFolder(ctx, store.ListPhotosOfFolderParams{FolderID: folder.ID, MaxRows: forgetBatch})
		if err != nil {
			return fmt.Errorf("list photos: %w", err)
		}
		if len(rows) == 0 {
			break
		}
		ids := make([]int64, len(rows))
		for i, row := range rows {
			ids[i] = *row.PhotoFile.PhotoID
		}
		found, err := queries.ListDuplicateFilesOfPhotos(ctx, ids)
		if err != nil {
			return fmt.Errorf("look up copies: %w", err)
		}
		copies := map[int64][]store.ListDuplicateFilesOfPhotosRow{}
		for _, c := range found {
			copies[*c.PhotoID] = append(copies[*c.PhotoID], c)
		}
		for i, row := range rows {
			if err := ctx.Err(); err != nil {
				return err
			}
			if root != nil {
				promoted, err := run.promoteCopy(ctx, row.PhotoFile, copies[ids[i]])
				if err != nil {
					return err
				}
				if promoted {
					continue
				}
			}
			if err := s.Ingest.Purge(ctx, folder.OwnerID, ids[i], ingest.PurgeOptions{Forget: true}); err != nil {
				return err
			}
		}
	}
	if err := queries.DeleteLibraryFolder(ctx, folder.ID); err != nil {
		return fmt.Errorf("remove folder: %w", err)
	}
	return nil
}
