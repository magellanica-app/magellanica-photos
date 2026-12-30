package export

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"golang.org/x/text/unicode/norm"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/magellanica-app/magellanica-photos/backend/internal/storage"
	"github.com/magellanica-app/magellanica-photos/backend/internal/store"
)

const (
	// marker is in a user's folder until its export is complete.
	marker = ".magellanica-export"
	// partial is the file being written. One name, so that an interruption leaves one at most.
	partial = ".magellanica-partial"
	// indexFile holds what has no place in XMP.
	indexFile = "library.json"
	// indexVersion changes when what is in it changes its meaning.
	indexVersion = 1
)

// Exporter writes libraries out as folders of files.
type Exporter struct {
	Pool   *pgxpool.Pool
	Layout storage.Layout
	// Apart are other folders of the application that the target must not touch.
	Apart []string
	// Reserve is the space to leave free on the target's disk.
	Reserve int64
	// Report takes a line about the progress or a problem.
	Report func(string)
}

// Result counts what was done.
type Result struct {
	Photos, Renamed int
	// Problems are the originals that are missing, cannot be read or are not what they were.
	Problems int
	// Others counts the photos of other users left out of albums.
	Others int
}

// Run exports the library of the user with the login, or of every user when it is empty, into a
// folder for each in the target, which must be there.
func (e *Exporter) Run(ctx context.Context, target, login string) (Result, error) {
	var res Result
	if err := e.checkTarget(target); err != nil {
		return res, err
	}
	all, err := store.New(e.Pool).ListUsers(ctx)
	if err != nil {
		return res, fmt.Errorf("list users: %w", err)
	}
	// Every user has a name here, whoever is exported, so that it is always the same one.
	var users []store.User
	var folders []string
	given := newNames()
	for _, user := range all {
		folder := given.folder(user.Login, "user")
		if login == "" || strings.EqualFold(user.Login, login) {
			users = append(users, user)
			folders = append(folders, filepath.Join(target, folder))
		}
	}
	if len(users) == 0 {
		return res, fmt.Errorf("there is no user %q", login)
	}
	for _, folder := range folders {
		if err := checkFolder(folder); err != nil {
			return res, err
		}
	}

	libraries, err := Read(ctx, e.Pool, e.Layout, users)
	if err != nil {
		return res, err
	}
	writers := make([]*writer, len(libraries))
	stored := false
	for i, library := range libraries {
		w := &writer{Exporter: e, library: library, folder: folders[i]}
		w.entries, w.albumFolders = plan(library)
		writers[i] = w
		for _, p := range library.Photos {
			stored = stored || !p.InFolder
		}
	}
	if stored {
		// Without its disk the library would look like one that lost every photo.
		if marked, err := e.Layout.Marked(); err != nil || !marked {
			return res, errors.Join(storage.ErrNoLibrary, err)
		}
	}
	if err := e.checkSpace(target, writers); err != nil {
		return res, err
	}
	for _, w := range writers {
		if err := w.write(ctx); err != nil {
			return res, fmt.Errorf("export the library of %s: %w", w.library.User, err)
		}
		res.Photos += w.res.Photos
		res.Renamed += w.res.Renamed
		res.Problems += w.res.Problems
		res.Others += w.res.Others
	}
	return res, nil
}

// checkTarget refuses a target that is not a folder or shares one with the application.
func (e *Exporter) checkTarget(target string) error {
	info, err := os.Stat(target)
	if err != nil {
		return fmt.Errorf("the target folder: %w", err)
	}
	if !info.IsDir() {
		return fmt.Errorf("%s is not a folder", target)
	}
	real, err := resolve(target)
	if err != nil {
		return err
	}
	for _, dir := range append([]string{e.Layout.Library, e.Layout.Cache, e.Layout.Folders}, e.Apart...) {
		if dir == "" {
			continue
		}
		other, err := os.Stat(dir)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		own, err := resolve(dir)
		if err != nil {
			return err
		}
		if os.SameFile(info, other) || within(real, own) || within(own, real) {
			return fmt.Errorf("%s overlaps %s, a folder of the application: choose another target", target, dir)
		}
	}
	return nil
}

func resolve(dir string) (string, error) {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(dir)
}

// within tells whether a path is dir or under it.
func within(path, dir string) bool {
	rel, err := filepath.Rel(dir, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// checkFolder accepts a user's folder that is new, empty, or left by an unfinished export.
func checkFolder(folder string) error {
	files, err := os.ReadDir(folder)
	if errors.Is(err, os.ErrNotExist) || err == nil && len(files) == 0 {
		return nil
	}
	if err != nil {
		return err
	}
	if _, err := os.Lstat(filepath.Join(folder, marker)); err != nil {
		return fmt.Errorf("%s is not empty and holds no unfinished export: choose an empty folder", folder)
	}
	return nil
}

// checkSpace compares what is still to be written with the free space of the target.
func (e *Exporter) checkSpace(target string, writers []*writer) error {
	links, err := canLink(target)
	if err != nil {
		return fmt.Errorf("write to the target folder: %w", err)
	}
	if !links {
		e.Report("The target cannot hold hard links: a photo in several albums is copied into each")
	}
	need := e.Reserve
	for _, w := range writers {
		for _, entry := range w.entries {
			places := entry.files
			if links {
				places = places[:1]
			}
			for _, place := range places {
				info, err := os.Lstat(filepath.Join(w.folder, filepath.FromSlash(place)))
				if err != nil || info.Size() != entry.Size {
					need += entry.Size
				}
			}
		}
	}
	free, err := storage.FreeSpace(target)
	if err != nil {
		return fmt.Errorf("measure the free space of the target: %w", err)
	}
	if free < need {
		const mb = 1 << 20
		return fmt.Errorf("not enough space in the target: %d MB are needed, %d MB of them to stay free, and %d MB are free", need/mb, e.Reserve/mb, free/mb)
	}
	return nil
}

// canLink tells whether the target's file system has hard links, and fails if it cannot be
// written to.
func canLink(target string) (bool, error) {
	probe, err := os.CreateTemp(target, partial+"-*")
	if err != nil {
		return false, err
	}
	probe.Close()
	defer os.Remove(probe.Name())
	link := probe.Name() + "-link"
	if os.Link(probe.Name(), link) != nil {
		return false, nil
	}
	return true, os.Remove(link)
}

// writer writes the folder of one user.
type writer struct {
	*Exporter
	library      Library
	entries      []*entry
	albumFolders []string
	folder       string
	res          Result
}

func (w *writer) write(ctx context.Context) error {
	if err := os.MkdirAll(w.folder, 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(w.at(marker), []byte("An export that is not complete. Run the command again to go on with it.\n"), 0o644); err != nil {
		return err
	}
	for _, folder := range w.albumFolders { // An album without photos is an album too.
		if err := os.MkdirAll(w.at(folder), 0o755); err != nil {
			return err
		}
	}
	missing := map[int64]bool{}
	reported := time.Now()
	for i, entry := range w.entries {
		if time.Since(reported) > 15*time.Second {
			reported = time.Now()
			w.Report(fmt.Sprintf("%s: %d of %d photos", w.library.User, i, len(w.entries)))
		}
		written, err := w.photo(ctx, entry)
		if ctx.Err() != nil {
			return fmt.Errorf("stopped at photo %d of %d, run the command again to go on: %w", i+1, len(w.entries), ctx.Err())
		}
		if err != nil {
			return err
		}
		if !written {
			missing[entry.ID] = true
		}
	}
	index, err := w.index(missing)
	if err != nil {
		return err
	}
	if err := w.data(indexFile, index); err != nil {
		return err
	}
	for _, album := range w.library.Albums {
		w.res.Others += album.Others
	}
	syscall.Sync() // The library may be deleted next.
	if w.res.Problems > 0 {
		return nil // The marker stays, so that the export can be run again once they are solved.
	}
	return os.Remove(w.at(marker))
}

func (w *writer) at(name string) string {
	return filepath.Join(w.folder, filepath.FromSlash(name))
}

// photo writes a photo to all of its places, and tells whether its original could be read. An
// error is one of the target, which ends the export.
func (w *writer) photo(ctx context.Context, e *entry) (bool, error) {
	first := w.at(e.files[0])
	same, err := holds(ctx, first, e)
	if err != nil {
		return false, err
	}
	if !same {
		problem, err := w.original(ctx, e, first)
		if err != nil {
			return false, err
		}
		if problem != nil {
			w.res.Problems++
			w.Report(fmt.Sprintf("%s: photo %d, %s: %v", w.library.User, e.ID, e.Name, problem))
			if !errors.Is(problem, errChanged) {
				return false, nil
			}
		}
	}
	w.res.Photos++
	for _, place := range e.files[1:] {
		if err := w.again(ctx, e, first, w.at(place)); err != nil {
			return false, err
		}
	}
	for _, sidecar := range e.sidecars {
		if err := w.data(sidecar, e.xmp()); err != nil {
			return false, err
		}
	}
	for _, place := range e.files {
		if path.Base(place) != norm.NFC.String(e.Name) {
			w.res.Renamed++
			w.Report(fmt.Sprintf("%s: %s is named %s", w.library.User, e.Name, place))
		}
	}
	return true, nil
}

var errChanged = errors.New("the file was exported, but it is not the one that was added: it is damaged, or was changed since the last scan of its folder")

// original copies the original of a photo. The first error is about the original, the second
// about the target.
func (w *writer) original(ctx context.Context, e *entry, to string) (problem, err error) {
	open := os.Open
	if e.InFolder {
		open = w.Layout.OpenSource
	}
	from, err := open(e.Path)
	if err != nil {
		return err, nil
	}
	defer from.Close()
	sum, problem, err := w.copy(ctx, from, to, e.TakenAt)
	if problem == nil && err == nil && !bytes.Equal(sum, e.SHA256) {
		problem = errChanged
	}
	return problem, err
}

// again puts a photo that was exported already into one more place.
func (w *writer) again(ctx context.Context, e *entry, first, to string) error {
	original, err := os.Stat(first)
	if err != nil {
		return err
	}
	if info, err := os.Lstat(to); err == nil {
		if os.SameFile(original, info) {
			return nil
		}
		if same, err := holds(ctx, to, e); err != nil || same {
			return err
		}
		if err := os.Remove(to); err != nil {
			return err
		}
	}
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return err
	}
	if os.Link(first, to) == nil {
		return nil
	}
	from, err := os.Open(first)
	if err != nil {
		return err
	}
	defer from.Close()
	_, problem, err := w.copy(ctx, from, to, e.TakenAt)
	return errors.Join(problem, err)
}

// holds tells whether the target has the photo at the path already.
func holds(ctx context.Context, path string, e *entry) (bool, error) {
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if !info.Mode().IsRegular() || info.Size() != e.Size {
		return false, nil
	}
	file, err := os.Open(path)
	if err != nil {
		return false, err
	}
	defer file.Close()
	hash := sha256.New()
	if _, err := io.Copy(hash, &source{ctx: ctx, file: file}); err != nil {
		return false, err
	}
	return bytes.Equal(hash.Sum(nil), e.SHA256), nil
}

// copy writes the file so that the path never holds a part of it, and returns its hash. The first
// error is about reading, the second about writing.
func (w *writer) copy(ctx context.Context, from *os.File, to string, at *time.Time) (sum []byte, problem, err error) {
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return nil, nil, err
	}
	tmp := w.at(partial)
	out, err := os.Create(tmp)
	if err != nil {
		return nil, nil, err
	}
	defer os.Remove(tmp) // Nothing is there once it has its name.
	hash := sha256.New()
	reader := &source{ctx: ctx, file: from}
	_, err = io.Copy(io.MultiWriter(out, hash), reader)
	if closeErr := out.Close(); err == nil {
		err = closeErr
	}
	if ctx.Err() != nil {
		return nil, nil, ctx.Err()
	}
	if reader.err != nil {
		return nil, reader.err, nil
	}
	if err != nil {
		return nil, nil, err
	}
	if at != nil {
		// For programs that sort by it. Not every file system takes every date.
		_ = os.Chtimes(tmp, *at, *at)
	}
	return hash.Sum(nil), nil, os.Rename(tmp, to)
}

// source reads a file until the context ends, and remembers that it was reading that failed.
type source struct {
	ctx  context.Context
	file *os.File
	err  error
}

func (s *source) Read(p []byte) (int, error) {
	if err := s.ctx.Err(); err != nil {
		return 0, err
	}
	n, err := s.file.Read(p)
	if err != nil && err != io.EOF {
		s.err = err
	}
	return n, err
}

// data writes a small file.
func (w *writer) data(name string, data []byte) error {
	tmp := w.at(partial)
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, w.at(name))
}

type index struct {
	Version    int          `json:"version"`
	User       string       `json:"user"`
	ExportedAt time.Time    `json:"exportedAt"`
	Albums     []indexAlbum `json:"albums"`
	Photos     []indexPhoto `json:"photos"`
}

type indexAlbum struct {
	Name       string    `json:"name"`
	Folder     string    `json:"folder"`
	Visibility string    `json:"visibility"`
	CreatedAt  time.Time `json:"createdAt"`
	// Photos are the hashes of the photos the user put there.
	Photos []string `json:"photos"`
	// OtherUsersPhotos counts the photos of others, which are left out.
	OtherUsersPhotos int `json:"otherUsersPhotos,omitempty"`
}

type indexPhoto struct {
	SHA256 string `json:"sha256"`
	Name   string `json:"name"`
	// Files are the places of the photo, none if its original could not be read.
	Files       []string   `json:"files"`
	TakenAt     *time.Time `json:"takenAt,omitempty"`
	Latitude    *float64   `json:"latitude,omitempty"`
	Longitude   *float64   `json:"longitude,omitempty"`
	Description string     `json:"description,omitempty"`
	Tags        []string   `json:"tags,omitempty"`
	Favorite    bool       `json:"favorite,omitempty"`
	Archived    bool       `json:"archived,omitempty"`
	// Rotation is the turn clockwise, in degrees, made in the application.
	Rotation int `json:"rotation,omitempty"`
	// HiddenUnder is the hash of the photo this file belongs to: as the video of a Live Photo
	// (live), the original of an edited copy (edited) or the RAW of a JPEG (raw).
	HiddenUnder string `json:"hiddenUnder,omitempty"`
	HiddenAs    string `json:"hiddenAs,omitempty"`
}

func (w *writer) index(missing map[int64]bool) ([]byte, error) {
	hashes := make(map[int64]string, len(w.entries))
	for _, e := range w.entries {
		hashes[e.ID] = hex.EncodeToString(e.SHA256)
	}
	res := index{Version: indexVersion, User: w.library.User, ExportedAt: time.Now().UTC().Truncate(time.Second), Albums: []indexAlbum{}, Photos: []indexPhoto{}}
	for i, album := range w.library.Albums {
		photos := []string{}
		for _, id := range album.Photos {
			photos = append(photos, hashes[id])
		}
		res.Albums = append(res.Albums, indexAlbum{Name: album.Name, Folder: w.albumFolders[i], Visibility: album.Visibility, CreatedAt: album.CreatedAt.UTC(), Photos: photos, OtherUsersPhotos: album.Others})
	}
	for _, e := range w.entries {
		photo := indexPhoto{
			SHA256: hashes[e.ID], Name: e.Name, Files: e.files, Latitude: e.Latitude, Longitude: e.Longitude,
			Description: e.Description, Tags: e.Tags, Favorite: e.Favorite, Archived: e.Archived, Rotation: e.Rotation,
		}
		if missing[e.ID] {
			photo.Files = []string{}
		}
		if e.TakenAt != nil {
			at := e.TakenAt.UTC()
			photo.TakenAt = &at
		}
		if under := hashes[e.ShownID]; under != "" {
			photo.HiddenUnder, photo.HiddenAs = under, e.Kind
		}
		res.Photos = append(res.Photos, photo)
	}
	return json.MarshalIndent(res, "", " ")
}
