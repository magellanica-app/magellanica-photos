package jobs_test

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/magellanica-app/magellanica-photos/backend/internal/ingest"
	"github.com/magellanica-app/magellanica-photos/backend/internal/jobs"
	"github.com/magellanica-app/magellanica-photos/backend/internal/sidecar"
	"github.com/magellanica-app/magellanica-photos/backend/internal/store"
)

// folderFile is a photo in a library folder that other programs edit.
type folderFile struct {
	t    *testing.T
	e    env
	name string
	id   int64
}

// addToFolder copies a fixture to a library folder, with tags written by ExifTool.
func addToFolder(t *testing.T, e env, name, fixture string, tags ...string) *folderFile {
	t.Helper()
	f := &folderFile{t: t, e: e, name: name}
	f.write(fixture, tags...)
	data := f.read()
	res, err := e.ingest.ImportInPlace(context.Background(), e.owner, bytes.NewReader(data), name, name)
	if err != nil || res.Duplicate {
		t.Fatalf("import %s = %+v, %v", name, res, err)
	}
	f.id = res.Photo.ID
	f.settle()
	return f
}

func (f *folderFile) path() string { return filepath.Join(f.e.layout.Folders, f.name) }

func (f *folderFile) read() []byte {
	f.t.Helper()
	data, err := os.ReadFile(f.path())
	if err != nil {
		f.t.Fatal(err)
	}
	return data
}

func (f *folderFile) write(fixture string, tags ...string) {
	f.t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "media", "testdata", fixture))
	if err != nil {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(f.path(), data, 0o644); err != nil {
		f.t.Fatal(err)
	}
	if len(tags) > 0 {
		f.exiftool(tags...)
	}
}

func (f *folderFile) exiftool(tags ...string) {
	f.t.Helper()
	if out, err := exec.Command("exiftool", append(append([]string{"-q", "-n", "-overwrite_original"}, tags...), f.path())...).CombinedOutput(); err != nil {
		f.t.Fatalf("exiftool: %v: %s", err, out)
	}
}

// replaced has the photo follow its file, as a scan does.
func (f *folderFile) replaced() {
	f.t.Helper()
	outcome, _, err := f.e.ingest.ReplaceInPlace(context.Background(), f.id, bytes.NewReader(f.read()), f.name)
	if err != nil || outcome != ingest.Replaced {
		f.t.Fatalf("replace = %v, %v", outcome, err)
	}
	f.settle()
}

// settle waits until no job is left.
func (f *folderFile) settle() {
	f.t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		var left int
		if err := f.e.pool.QueryRow(context.Background(), `SELECT count(*) FROM river_job
 WHERE kind IN ('process_photo', 'render_previews') AND finalized_at IS NULL`).Scan(&left); err != nil {
			f.t.Fatal(err)
		}
		if left == 0 {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	f.t.Fatal("jobs are left")
}

func (f *folderFile) exec(query string, args ...any) {
	f.t.Helper()
	if _, err := f.e.pool.Exec(context.Background(), query, args...); err != nil {
		f.t.Fatal(err)
	}
}

func (f *folderFile) photo() store.Photo {
	f.t.Helper()
	photo, err := f.e.queries.GetPhoto(context.Background(), f.id)
	if err != nil {
		f.t.Fatal(err)
	}
	return photo
}

func (f *folderFile) want(description string, tags ...string) {
	f.t.Helper()
	rows, err := f.e.queries.ListPhotoTags(context.Background(), store.ListPhotoTagsParams{PhotoID: f.id, OwnerID: f.e.owner})
	if err != nil {
		f.t.Fatal(err)
	}
	var got []string
	for _, row := range rows {
		got = append(got, row.Name)
	}
	slices.Sort(got)
	slices.Sort(tags)
	if !slices.Equal(got, tags) {
		f.t.Errorf("tags of %s = %q, want %q", f.name, got, tags)
	}
	if photo := f.photo(); photo.Description != description {
		f.t.Errorf("description of %s = %q, want %q", f.name, photo.Description, description)
	}
}

// sidecar applies an XMP file with these tags and this description.
func (f *folderFile) sidecar(description string, tags ...string) {
	f.t.Helper()
	data := sidecar.Data{Tags: tags, Description: description}
	if err := sidecar.Apply(context.Background(), f.e.pool, f.id, f.e.owner, sidecar.File{Path: f.name + ".xmp", Mtime: time.Now()}, data); err != nil {
		f.t.Fatal(err)
	}
}

func TestEmbeddedWords(t *testing.T) {
	e := setup(t)
	f := addToFolder(t, e, "a.jpg", "landscape.jpg", "-XMP-dc:Subject=sea", "-XMP-dc:Subject=gone", "-XMP-dc:Subject=off", "-XMP-dc:Description=At sea")
	f.want("At sea", "sea", "gone", "off")

	// What the user does stays, also when the previews are made again and when the file changes.
	f.exec("DELETE FROM photo_tags USING tags t WHERE t.id = tag_id AND t.name = 'off'")
	f.exec("WITH t AS (INSERT INTO tags (owner_id, name) VALUES ($1, 'mine') RETURNING id) INSERT INTO photo_tags (tag_id, photo_id) SELECT id, $2 FROM t", e.owner, f.id)
	if _, err := e.client.Insert(context.Background(), jobs.RenderPreviewsArgs{PhotoID: f.id}, nil); err != nil {
		t.Fatal(err)
	}
	f.settle()
	f.want("At sea", "sea", "gone", "mine")
	f.exiftool("-XMP-dc:Subject-=gone", "-XMP-dc:Subject+=new", "-XMP-dc:Description=Seaside")
	f.replaced()
	f.want("Seaside", "sea", "new", "mine")
	f.exec("UPDATE photos SET description = '' WHERE id = $1", f.id)
	f.exiftool("-XMP-dc:Description=Again")
	f.replaced()
	f.want("", "sea", "new", "mine")

	// Without its last keywords the file takes them off.
	f.exiftool("-XMP-dc:Subject=")
	f.replaced()
	f.want("", "mine")

	if err := e.queries.DeletePhotoMemberships(context.Background(), f.id); err != nil {
		t.Fatal(err)
	}
	if _, err := e.queries.GetPhotoEmbedded(context.Background(), f.id); err != pgx.ErrNoRows {
		t.Errorf("the embedded keywords of a purged photo: %v", err)
	}
}

// The XMP file next to a photo wins field by field, whichever of the two is read first.
func TestEmbeddedWordsAndSidecar(t *testing.T) {
	e := setup(t)
	f := addToFolder(t, e, "a.jpg", "landscape.jpg", "-XMP-dc:Subject=inside", "-XMP-dc:Subject=both", "-XMP-dc:Description=Inside")
	f.want("Inside", "inside", "both")
	f.sidecar("", "beside", "both")
	f.want("Inside", "beside", "both")
	f.sidecar("Beside", "beside", "both")
	f.want("Beside", "beside", "both")

	// The file changes under the XMP file.
	f.exiftool("-XMP-dc:Subject=other", "-XMP-dc:Description=Other")
	f.replaced()
	f.want("Beside", "beside", "both")

	// The XMP file says nothing any more.
	f.sidecar("")
	f.want("Other", "other")
}

// The keywords inside a DNG show on the JPEG above it, also when they change after the two were
// linked.
func TestEmbeddedWordsOfPair(t *testing.T) {
	e := setup(t)
	jpeg := addToFolder(t, e, "a.jpg", "landscape.jpg", "-XMP-dc:Subject=jpeg")
	raw := addToFolder(t, e, "a.dng", "rotated.dng", "-XMP-dc:Subject=raw", "-XMP-dc:Description=RAW")
	raw.want("RAW", "raw")
	if raw.photo().Status != "ready" {
		t.Fatalf("the DNG is %s", raw.photo().Status)
	}
	raw.exec("DELETE FROM photo_links")
	if n, err := e.queries.LinkPhotoVersion(context.Background(), store.LinkPhotoVersionParams{Kind: "raw", HiddenID: raw.id, ShownID: jpeg.id}); err != nil || n != 1 {
		t.Fatalf("link = %d, %v", n, err)
	}
	jpeg.want("RAW", "jpeg", "raw")
	raw.exiftool("-XMP-dc:Subject=new")
	raw.replaced()
	jpeg.want("RAW", "jpeg", "new")
}

// Both files of a pair hold a keyword: the RAW decides, whichever of the two was read first.
func TestSharedKeywordOfPair(t *testing.T) {
	for _, jpegFirst := range []bool{true, false} {
		e := setup(t)
		jpeg := addToFolder(t, e, "a.jpg", "landscape.jpg", "-XMP-dc:Subject=sea", "-XMP-dc:Subject=sun", "-XMP-dc:Subject=jpeg", "-XMP-dc:Subject=own")
		raw := addToFolder(t, e, "a.dng", "rotated.dng")
		raw.exec("DELETE FROM photo_links")
		raw.sidecar("", "sea", "sun", "own")
		if !jpegFirst { // As in a library from before the keywords inside files were read.
			jpeg.exec("DELETE FROM photo_embedded WHERE photo_id = $1", jpeg.id)
			jpeg.exec("DELETE FROM photo_tags WHERE photo_id = $1", jpeg.id)
		}
		if n, err := e.queries.LinkPhotoVersion(context.Background(), store.LinkPhotoVersionParams{Kind: "raw", HiddenID: raw.id, ShownID: jpeg.id}); err != nil || n != 1 {
			t.Fatalf("link = %d, %v", n, err)
		}
		if !jpegFirst {
			if _, err := e.client.Insert(context.Background(), jobs.RenderPreviewsArgs{PhotoID: jpeg.id}, nil); err != nil {
				t.Fatal(err)
			}
			jpeg.settle()
		}
		jpeg.want("", "sea", "sun", "jpeg", "own")
		jpeg.exec("UPDATE photo_tags SET sidecar_of = NULL FROM tags t WHERE t.id = tag_id AND t.name = 'own' AND photo_id = $1", jpeg.id)

		// Gone from the RAW alone; the user's own stays.
		raw.sidecar("", "sun")
		jpeg.want("", "sun", "jpeg", "own")
		// Gone from the JPEG alone.
		jpeg.exiftool("-XMP-dc:Subject=")
		jpeg.replaced()
		jpeg.want("", "sun", "own")
		raw.sidecar("")
		jpeg.want("", "own")
	}
}

func TestEmbeddedWordsOfTIFF(t *testing.T) {
	f := addToFolder(t, setup(t), "a.tif", "landscape.tif", "-XMP-dc:Subject=sea", "-XMP-dc:Description=At sea")
	f.want("At sea", "sea")
}

// turnAndName turns the photo by 90 degrees and gives it a face with a name, as if both were done in
// the application, and a search vector.
func (f *folderFile) turnAndName() {
	f.t.Helper()
	f.exec("UPDATE photos SET rotation = 90 WHERE id = $1", f.id)
	if _, err := f.e.client.Insert(context.Background(), jobs.RenderPreviewsArgs{PhotoID: f.id}, nil); err != nil {
		f.t.Fatal(err)
	}
	f.settle()
	f.exec("DELETE FROM face_scans WHERE photo_id = $1", f.id)
	f.exec("INSERT INTO face_scans (photo_id, model, sha256) SELECT id, 'm', sha256 FROM photos WHERE id = $1", f.id)
	f.exec(`WITH p AS (INSERT INTO people (owner_id, name) VALUES ($1, 'Anna') RETURNING id)
 INSERT INTO photo_faces (photo_id, person_id, box, embedding) SELECT $2, id, '{0.1,0.2,0.2,0.3}', $3::halfvec FROM p`,
		f.e.owner, f.id, "[1"+strings.Repeat(",0", 127)+"]")
	f.exec("INSERT INTO photo_embeddings (photo_id, model, embedding) VALUES ($1, 'm', '[1,0,0]'::halfvec) ON CONFLICT DO NOTHING", f.id)
}

// wantPicture checks the turn, how many named faces are seen, and that the photo is settled.
func (f *folderFile) wantPicture(rotation int16, width, height int32, faces int) {
	f.t.Helper()
	photo := f.photo()
	if photo.Rotation != rotation || photo.PreviewRotation != rotation || *photo.Width != width || *photo.Height != height {
		f.t.Errorf("turn %d, previews %d, size %dx%d, want %d and %dx%d", photo.Rotation, photo.PreviewRotation, *photo.Width, *photo.Height, rotation, width, height)
	}
	if photo.FileReplaced || photo.Phash == nil {
		f.t.Errorf("replaced %v, hash %v, want the new file settled", photo.FileReplaced, photo.Phash)
	}
	var seen, waiting, vectors int
	if err := f.e.pool.QueryRow(context.Background(), `SELECT
 (SELECT count(*) FROM visible_photo_faces v JOIN people p ON p.id = v.person_id AND p.name = 'Anna' WHERE v.photo_id = $1),
 (SELECT count(*) FROM face_scans WHERE photo_id = $1 AND rescan),
 (SELECT count(*) FROM photo_embeddings WHERE photo_id = $1)`, f.id).Scan(&seen, &waiting, &vectors); err != nil {
		f.t.Fatal(err)
	}
	if seen != faces || waiting != faces || vectors != 0 {
		f.t.Errorf("%d named faces, %d scans to repeat, %d vectors, want %d, %d and 0", seen, waiting, vectors, faces, faces)
	}
}

func TestReplacedFileKeepsTurnAndFacesOfTheSamePicture(t *testing.T) {
	e := setup(t)
	f := addToFolder(t, e, "a.jpg", "landscape.jpg")
	f.turnAndName()
	f.exiftool("-XMP-dc:Subject=sea")
	f.replaced()
	f.want("", "sea")
	f.wantPicture(90, 600, 800, 1)

	// Also when the old previews were not hashed.
	f.turnAndName()
	f.exec("UPDATE photos SET phash = NULL WHERE id = $1", f.id)
	f.exiftool("-XMP-dc:Subject=sun")
	f.replaced()
	f.wantPicture(90, 600, 800, 1)

	// Another program made the same turn, so the photo looks as before without the user's own.
	f.turnAndName()
	f.exiftool("-Orientation=6")
	f.replaced()
	f.wantPicture(0, 600, 800, 1)
}

func TestReplacedFileDropsTurnAndFacesOfAnotherPicture(t *testing.T) {
	e := setup(t)
	f := addToFolder(t, e, "a.jpg", "landscape.jpg")
	f.turnAndName()
	f.exiftool("-Orientation=3")
	f.replaced()
	f.wantPicture(0, 800, 600, 0)

	f.turnAndName()
	f.write("large.jpg")
	f.replaced()
	if photo := f.photo(); photo.Rotation != 0 || photo.PreviewRotation != 0 {
		t.Errorf("another picture is turned by %d", photo.Rotation)
	}
	var scans int
	if err := e.pool.QueryRow(context.Background(), "SELECT count(*) FROM face_scans WHERE photo_id = $1", f.id).Scan(&scans); err != nil || scans != 0 {
		t.Errorf("%d face scans of the old picture, %v", scans, err)
	}
}
