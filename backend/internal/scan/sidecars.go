package scan

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"

	"github.com/magellanica-app/magellanica-photos/backend/internal/sidecar"
	"github.com/magellanica-app/magellanica-photos/backend/internal/store"
)

// sidecars finds the XMP files next to the files of a folder import. It keeps the folder it
// looked at last, as the files come sorted by path.
type sidecars struct {
	root    *os.Root
	dir     string
	matched map[string][]string // Sidecars by their paths, with the photos they may belong to.
	of      map[string][]string // The other way round.
}

func (s *sidecars) next(photo string) []string {
	dir := path.Dir(photo)
	if s.of == nil || s.dir != dir {
		s.dir, s.of = dir, map[string][]string{}
		// A folder that cannot be read now has no sidecars; its files are reported on their own.
		entries, _ := fs.ReadDir(s.root.FS(), dir)
		var files, photos []string
		for _, entry := range entries {
			p := path.Join(dir, entry.Name())
			switch {
			case !entry.Type().IsRegular() || skipped(entry.Name()):
			case sidecar.Is(p):
				files = append(files, p)
			default:
				photos = append(photos, p)
			}
		}
		s.matched = sidecar.Match(files, photos)
		for file, matched := range s.matched {
			for _, p := range matched {
				s.of[p] = append(s.of[p], file)
			}
		}
	}
	return s.of[photo]
}

// applySidecar gives an imported photo what the XMP file next to it says. A sidecar that cannot
// be read goes into the report, and the photo is imported all the same.
func (s *Service) applySidecar(ctx context.Context, sidecars *sidecars, run store.ImportRun, p string, photo store.Photo) error {
	if photo.SourcePath != nil {
		return nil // The library folder it is read from has the sidecar to follow.
	}
	for _, name := range sidecars.next(p) {
		file, data, err := readSidecar(sidecars.root, name)
		if err != nil {
			if err := s.addProblem(ctx, run.ID, name, err); err != nil {
				return err
			}
			continue
		}
		if chosen, ok := data.Pick(sidecars.matched[name]); !ok || chosen != p {
			continue
		}
		if err := sidecar.Apply(ctx, s.Ingest.Pool, photo.ID, run.OwnerID, file, data); err != nil {
			return fmt.Errorf("apply %s: %w", name, err)
		}
	}
	return nil
}

func readSidecar(root *os.Root, name string) (sidecar.File, sidecar.Data, error) {
	file, err := root.Open(name)
	if err != nil {
		return sidecar.File{}, sidecar.Data{}, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return sidecar.File{}, sidecar.Data{}, err
	}
	if !info.Mode().IsRegular() {
		return sidecar.File{}, sidecar.Data{}, errors.New("not a regular file")
	}
	data, err := sidecar.Parse(file)
	return sidecar.File{Path: name, Size: info.Size(), Mtime: info.ModTime()}, data, err
}
