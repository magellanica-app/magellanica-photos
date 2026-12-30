package export

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"encoding/xml"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/magellanica-app/magellanica-photos/backend/internal/storage"
	"github.com/magellanica-app/magellanica-photos/backend/internal/store"
	"github.com/magellanica-app/magellanica-photos/backend/internal/testdb"
)

type env struct {
	*testing.T
	pool     *pgxpool.Pool
	queries  *store.Queries
	exporter *Exporter
	target   string
	lines    []string
}

func newEnv(t *testing.T) *env {
	pool := testdb.New(t)
	e := &env{T: t, pool: pool, queries: store.New(pool), target: t.TempDir()}
	e.exporter = &Exporter{
		Pool: pool, Layout: storage.Layout{Library: t.TempDir(), Cache: t.TempDir(), Folders: t.TempDir()},
		Report: func(line string) { e.lines = append(e.lines, line) },
	}
	if err := e.exporter.Layout.Mark(); err != nil {
		t.Fatal(err)
	}
	return e
}

func (e *env) user(login string) int64 {
	e.Helper()
	user, err := e.queries.CreateUser(context.Background(), store.CreateUserParams{Login: login, PasswordHash: "x", Role: "user"})
	if err != nil {
		e.Fatal(err)
	}
	return user.ID
}

func (e *env) exec(sql string, args ...any) {
	e.Helper()
	if _, err := e.pool.Exec(context.Background(), sql, args...); err != nil {
		e.Fatal(err)
	}
}

func (e *env) file(path, content string) {
	e.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		e.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o640); err != nil {
		e.Fatal(err)
	}
}

// photo adds a photo with the content; source is its path in the library folders, if it is there.
func (e *env) photo(owner int64, name, mime, content, source string) store.Photo {
	e.Helper()
	sum := sha256.Sum256([]byte(content))
	params := store.InsertPhotoParams{OwnerID: owner, Sha256: sum[:], Mime: mime, Size: int64(len(content)), OriginalName: name}
	if source != "" {
		params.SourcePath = &source
	}
	photo, err := e.queries.InsertPhoto(context.Background(), params)
	if err != nil {
		e.Fatal(err)
	}
	e.file(e.exporter.Layout.OriginalOf(owner, sum[:], mime, params.SourcePath), content)
	return photo
}

func (e *env) album(owner int64, name string, photos ...int64) {
	e.Helper()
	e.exec(`WITH a AS (INSERT INTO albums (owner_id, name) VALUES ($1, $2) RETURNING id)
		INSERT INTO album_photos (album_id, photo_id) SELECT a.id, unnest($3::bigint[]) FROM a`, owner, name, photos)
}

func (e *env) tree() []string {
	e.Helper()
	var files []string
	err := filepath.WalkDir(e.target, func(path string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			rel, _ := filepath.Rel(e.target, path)
			files = append(files, filepath.ToSlash(rel))
		}
		return err
	})
	if err != nil {
		e.Fatal(err)
	}
	return files
}

func (e *env) read(name string) string {
	e.Helper()
	data, err := os.ReadFile(filepath.Join(e.target, name))
	if err != nil {
		e.Fatal(err)
	}
	return string(data)
}

func (e *env) wantTree(want ...string) {
	e.Helper()
	slices.Sort(want)
	got := e.tree()
	slices.Sort(got)
	if !slices.Equal(got, want) {
		e.Fatalf("exported\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestExport(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	anna, ben := e.user("anna"), e.user("..")

	plain := e.photo(anna, "IMG.JPG", "image/jpeg", "plain", "")
	same := e.photo(anna, "IMG.JPG", "image/jpeg", "same name", "")
	raw := e.photo(anna, "IMG.CR2", "image/x-canon-cr2", "raw", "")
	folder := e.photo(anna, "share.jpg", "image/jpeg", "in a folder", "lightroom/share.jpg")
	trashed := e.photo(anna, "gone.jpg", "image/jpeg", "trashed", "")
	bens := e.photo(ben, "bens.jpg", "image/jpeg", "bens", "")
	e.exec("INSERT INTO photo_links (hidden_id, shown_id, kind) VALUES ($1, $2, 'raw')", raw.ID, same.ID)
	e.exec("UPDATE photos SET deleted_at = now() WHERE id = $1", trashed.ID)
	// The camera's own time without a zone, and the real moment from an import: a sidecar with the
	// moment would hide the camera's time from other programs, so there is none.
	e.exec(`UPDATE photos SET taken_at = '2024-05-01 12:00Z', exif = '{"DateTimeOriginal": "2024:05:01 14:00:00"}', status = 'failed' WHERE id = $1`, folder.ID)
	e.exec(`UPDATE photos SET description = 'Sea & <sun>', taken_at = '2020-02-03 04:05:06Z', imported_latitude = -33.5, imported_longitude = 151.25, rotation = 90 WHERE id = $1`, same.ID)
	e.exec("WITH t AS (INSERT INTO tags (owner_id, name) VALUES ($1, 'море') RETURNING id) INSERT INTO photo_tags (tag_id, photo_id) SELECT id, $2 FROM t", anna, same.ID)
	e.exec("INSERT INTO photo_favorites (user_id, photo_id) VALUES ($1, $2), ($3, $4)", anna, same.ID, ben, plain.ID)
	e.exec("INSERT INTO photo_archive (user_id, photo_id) VALUES ($1, $2)", anna, plain.ID)
	e.album(anna, "Trip", plain.ID, same.ID, trashed.ID, bens.ID)
	e.album(anna, "Best", same.ID)
	e.album(anna, "Empty")

	res, err := e.exporter.Run(ctx, e.target, "")
	if err != nil {
		t.Fatal(err)
	}
	if res.Photos != 5 || res.Problems != 0 || res.Others != 1 {
		t.Errorf("result %+v", res)
	}
	want := []string{
		"anna/Albums/Trip/IMG.JPG",
		"anna/Albums/Trip/IMG_1.JPG", "anna/Albums/Trip/IMG_1.JPG.xmp", "anna/Albums/Trip/IMG_1.CR2", "anna/Albums/Trip/IMG_1.xmp",
		"anna/Albums/Best/IMG.JPG", "anna/Albums/Best/IMG.JPG.xmp", "anna/Albums/Best/IMG.CR2", "anna/Albums/Best/IMG.xmp",
		"anna/No album/2024/05/share.jpg",
		"anna/library.json",
		"user/No album/No date/bens.jpg", "user/library.json",
	}
	e.wantTree(want...)
	if got := e.read("anna/Albums/Trip/IMG_1.JPG"); got != "same name" {
		t.Errorf("content %q", got)
	}
	if _, err := os.Stat(filepath.Join(e.target, "anna/Albums/Empty")); err != nil {
		t.Errorf("the empty album: %v", err)
	}

	one, _ := os.Stat(filepath.Join(e.target, "anna/Albums/Trip/IMG_1.JPG"))
	two, _ := os.Stat(filepath.Join(e.target, "anna/Albums/Best/IMG.JPG"))
	original, _ := os.Stat(e.exporter.Layout.Original(anna, same.Sha256, same.Mime))
	if !os.SameFile(one, two) || os.SameFile(one, original) {
		t.Error("the copies should be one file, and not the original")
	}
	if !one.ModTime().Equal(time.Date(2020, 2, 3, 4, 5, 6, 0, time.UTC)) {
		t.Errorf("modified at %v", one.ModTime())
	}

	xmp := e.read("anna/Albums/Trip/IMG_1.JPG.xmp")
	for _, part := range []string{"Sea &amp; &lt;sun&gt;", "<rdf:li>море</rdf:li>", ">33,30.000000S<", ">151,15.000000E<", ">2020-02-03T04:05:06Z<"} {
		if !strings.Contains(xmp, part) {
			t.Errorf("no %s in %s", part, xmp)
		}
	}
	if n := strings.Count(xmp, "<rdf:li>море</rdf:li>"); n != 3 || !strings.Contains(xmp, "<digiKam:TagsList>") || !strings.Contains(xmp, "<lr:hierarchicalSubject>") {
		t.Errorf("the tag is there %d times, want it in three fields: %s", n, xmp)
	}
	for decoder := xml.NewDecoder(strings.NewReader(xmp)); ; {
		if _, err := decoder.Token(); err == io.EOF {
			break
		} else if err != nil {
			t.Fatalf("the sidecar is not XML: %v", err)
		}
	}

	var got index
	if err := json.Unmarshal([]byte(e.read("anna/library.json")), &got); err != nil {
		t.Fatal(err)
	}
	if got.Version != 1 || len(got.Photos) != 4 || len(got.Albums) != 3 || got.Albums[0].OtherUsersPhotos != 1 || len(got.Albums[0].Photos) != 2 {
		t.Errorf("index %+v", got)
	}
	if p := got.Photos[1]; !p.Favorite || p.Archived || p.Rotation != 90 || len(p.Files) != 2 {
		t.Errorf("photo in the index %+v", p)
	}
	if p := got.Photos[0]; p.Favorite || !p.Archived {
		t.Errorf("another user's favorite, or no archive, in the index %+v", p)
	}
	if p := got.Photos[3]; p.TakenAt == nil || !p.TakenAt.Equal(time.Date(2024, 5, 1, 12, 0, 0, 0, time.UTC)) {
		t.Errorf("the imported moment in the index %+v", p)
	}
	if p := got.Photos[2]; p.HiddenUnder != got.Photos[1].SHA256 || p.HiddenAs != "raw" {
		t.Errorf("RAW in the index %+v", p)
	}

	if _, err := e.exporter.Run(ctx, e.target, "anna"); err == nil {
		t.Error("a finished export was written over")
	}
}

func TestExportProblemsAndResume(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	anna := e.user("anna")
	e.user("ben")
	good := e.photo(anna, "good.jpg", "image/jpeg", "good", "")
	lost := e.photo(anna, "lost.jpg", "image/jpeg", "lost", "")
	damaged := e.photo(anna, "damaged.jpg", "image/jpeg", "damaged", "")
	e.album(anna, "A", good.ID, lost.ID)
	path := func(p store.Photo) string { return e.exporter.Layout.Original(anna, p.Sha256, p.Mime) }
	if err := os.Remove(path(lost)); err != nil {
		t.Fatal(err)
	}
	e.file(path(damaged), "DAMAGED")

	res, err := e.exporter.Run(ctx, e.target, "ANNA")
	if err != nil {
		t.Fatal(err)
	}
	if res.Problems != 2 || res.Photos != 2 {
		t.Errorf("result %+v, %q", res, e.lines)
	}
	files := []string{"anna/Albums/A/good.jpg", "anna/No album/No date/damaged.jpg", "anna/library.json"}
	e.wantTree(append([]string{"anna/" + marker}, files...)...)

	// What an interruption leaves: a part of a file, a file cut short, and one that is whole.
	e.file(filepath.Join(e.target, "anna", partial), "par")
	e.file(filepath.Join(e.target, "anna/Albums/A/lost.jpg"), "LOST")
	whole := filepath.Join(e.target, "anna/Albums/A/good.jpg")
	before, _ := os.Stat(whole)
	e.file(path(lost), "lost")
	e.file(path(damaged), "damaged")
	res, err = e.exporter.Run(ctx, e.target, "anna")
	if err != nil || res.Problems != 0 || res.Photos != 3 {
		t.Fatalf("resumed: %+v, %v", res, err)
	}
	e.wantTree(append([]string{"anna/Albums/A/lost.jpg"}, files...)...)
	if got := e.read("anna/Albums/A/lost.jpg") + e.read("anna/No album/No date/damaged.jpg"); got != "lostdamaged" {
		t.Errorf("content after resuming %q", got)
	}
	if after, _ := os.Stat(whole); !os.SameFile(before, after) {
		t.Error("a file that was there was copied again")
	}
}

func TestExportRefuses(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	anna := e.user("anna")
	e.photo(anna, "a.jpg", "image/jpeg", "a", "")
	refused := func(target, login string) error {
		t.Helper()
		_, err := e.exporter.Run(ctx, target, login)
		if err == nil {
			t.Errorf("exported %q to %s", login, target)
		}
		return err
	}
	e.exporter.Apart = []string{t.TempDir()}
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(e.exporter.Layout.Folders, link); err != nil {
		t.Fatal(err)
	}
	inside := filepath.Join(e.exporter.Layout.Library, "export")
	if err := os.Mkdir(inside, 0o750); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{filepath.Join(e.target, "absent"), e.exporter.Layout.Library, inside, filepath.Dir(e.exporter.Layout.Library), e.exporter.Layout.Cache, link, e.exporter.Apart[0]} {
		refused(target, "")
	}
	refused(e.target, "nobody")

	e.exporter.Reserve = 1 << 60
	refused(e.target, "")
	e.exporter.Reserve = 0

	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := e.exporter.Run(canceled, e.target, ""); err == nil {
		t.Error("exported after a stop")
	}

	if err := os.Remove(e.exporter.Layout.Marker()); err != nil {
		t.Fatal(err)
	}
	if err := refused(e.target, ""); !errors.Is(err, storage.ErrNoLibrary) {
		t.Errorf("without the library's disk: %v", err)
	}
	if err := e.exporter.Layout.Mark(); err != nil {
		t.Fatal(err)
	}

	e.file(filepath.Join(e.target, "anna", "notes.txt"), "mine")
	refused(e.target, "")
	e.wantTree("anna/notes.txt")
}
