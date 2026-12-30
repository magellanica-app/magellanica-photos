package library

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"testing"

	"github.com/magellanica-app/magellanica-photos/backend/internal/ingest"
	"github.com/magellanica-app/magellanica-photos/backend/internal/store"
)

func (e *env) path(rel string) string { return filepath.Join(e.layout.Folders, "lightroom", rel) }

func (e *env) exists(rel string) bool {
	_, err := os.Lstat(e.path(rel))
	return err == nil
}

func (e *env) deleteFiles(on bool) {
	e.t.Helper()
	if _, err := e.queries.SetLibraryFolderDeleteFiles(context.Background(), store.SetLibraryFolderDeleteFilesParams{ID: e.folder.ID, DeleteFiles: on}); err != nil {
		e.t.Fatal(err)
	}
}

func (e *env) trash(ids ...int64) {
	e.t.Helper()
	if err := e.queries.TrashPhotos(context.Background(), store.TrashPhotosParams{Ids: ids, ActorID: e.owner}); err != nil {
		e.t.Fatal(err)
	}
}

// listed is what the user is shown before deleting the photos.
func (e *env) listed(ids ...int64) (files map[string]bool, photos []ingest.FolderFiles) {
	e.t.Helper()
	photos, err := e.service.Ingest.FolderFilesOf(context.Background(), e.owner, ids)
	if err != nil {
		e.t.Fatal(err)
	}
	files = map[string]bool{}
	for _, p := range photos {
		for _, f := range p.Delete {
			files[f] = true
		}
	}
	return files, photos
}

func (e *env) purge(id int64, files map[string]bool) error {
	return e.service.Ingest.Purge(context.Background(), e.owner, id, ingest.PurgeOptions{DeleteFiles: true, Confirmed: files})
}

func (e *env) wantRefused(id int64, files map[string]bool, reason string) {
	e.t.Helper()
	err := e.purge(id, files)
	refused, ok := errors.AsType[*ingest.FileRefusedError](err)
	if !ok || refused.Reason != reason {
		e.t.Fatalf("purge = %v, want it refused as %s", err, reason)
	}
	photo, err := e.queries.GetPhoto(context.Background(), id)
	if err != nil || photo.PurgedAt != nil || photo.DeletedAt == nil {
		e.t.Fatalf("photo = %+v, %v; want it left in the trash", photo, err)
	}
	left, _ := filepath.Glob(filepath.Join(e.layout.Folders, "lightroom", ingest.AsidePrefix+"*"))
	if len(left) > 0 {
		e.t.Fatalf("files left aside: %v", left)
	}
}

// pair hides one photo under another, as a RAW under its JPEG.
func (e *env) pair(shown, hidden int64) {
	e.t.Helper()
	if _, err := e.service.Ingest.Pool.Exec(context.Background(),
		`INSERT INTO photo_links (hidden_id, shown_id, kind) VALUES ($1, $2, 'raw')`, hidden, shown); err != nil {
		e.t.Fatal(err)
	}
}

func TestPurgeDeletesTheFilesOfAPair(t *testing.T) {
	e := setup(t)
	e.deleteFiles(true)
	e.put("IMG_1.jpg", "landscape.jpg")
	e.put("IMG_1.png.jpg", "rotated.jpg") // Stands for the RAW.
	e.putBytes("IMG_1.xmp", []byte("<x/>"))
	e.putBytes("IMG_1.jpg.XMP", []byte("<x/>"))
	e.putBytes("IMG_10.xmp", []byte("<x/>"))
	e.scan()
	shown, hidden := e.photoAt("IMG_1.jpg").ID, e.photoAt("IMG_1.png.jpg").ID
	e.pair(shown, hidden)
	e.trash(shown)

	files, _ := e.listed(shown)
	for _, want := range []string{"IMG_1.jpg", "IMG_1.png.jpg", "IMG_1.xmp", "IMG_1.jpg.XMP"} {
		if !files["lightroom/"+want] {
			t.Errorf("%s is not listed: %v", want, files)
		}
	}
	if len(files) != 4 {
		t.Errorf("listed %v, want 4 files", files)
	}
	if err := e.purge(shown, files); err != nil {
		t.Fatal(err)
	}
	entries, _ := os.ReadDir(filepath.Join(e.layout.Folders, "lightroom"))
	if len(entries) != 1 || entries[0].Name() != "IMG_10.xmp" {
		t.Errorf("left in the folder: %v, want only IMG_10.xmp", entries)
	}

	// The camera's next file of that name is a new photo.
	e.put("IMG_1.jpg", "large.jpg")
	if res := e.scan(); res.Added != 1 {
		t.Errorf("scan = %+v, want the new file added", res)
	}
}

func TestPurgeKeepsASharedSidecar(t *testing.T) {
	e := setup(t)
	e.deleteFiles(true)
	e.put("IMG_1.jpg", "landscape.jpg")
	e.putBytes("img_1.psd", []byte("another program's"))
	e.putBytes("IMG_1.xmp", []byte("<x/>"))
	e.scan()
	id := e.photoAt("IMG_1.jpg").ID
	e.trash(id)
	files, _ := e.listed(id)
	if len(files) != 1 {
		t.Fatalf("listed %v, want the photo's file alone", files)
	}
	if err := e.purge(id, files); err != nil {
		t.Fatal(err)
	}
	if e.exists("IMG_1.jpg") || !e.exists("IMG_1.xmp") || !e.exists("img_1.psd") {
		t.Error("want only the photo's file gone")
	}
}

func TestPurgeKeepsFiles(t *testing.T) {
	e := setup(t)
	e.put("a.jpg", "landscape.jpg")
	e.put("copy.jpg", "landscape.jpg")
	e.scan()
	id := e.photoAt("a.jpg").ID
	e.trash(id)

	// The folder keeps its files, whatever the request says.
	files, photos := e.listed(id)
	if len(files) != 0 || len(photos) != 1 || len(photos[0].Stay) != 2 {
		t.Fatalf("listed %+v, want both files to stay", photos)
	}
	// Turned on later, it lists the photo as an earlier one, and does not touch what was not confirmed.
	e.deleteFiles(true)
	files, photos = e.listed(id)
	if len(files) != 1 || !photos[0].Earlier || !slices.Equal(photos[0].Stay, []string{"lightroom/copy.jpg"}) {
		t.Fatalf("listed %+v, want an earlier photo and its copy to stay", photos)
	}
	e.wantRefused(id, nil, ingest.RefusedUnlisted)
	if err := e.service.Ingest.Purge(context.Background(), e.owner, id, ingest.PurgeOptions{}); err != nil {
		t.Fatal(err)
	}
	if !e.exists("a.jpg") || !e.exists("copy.jpg") {
		t.Error("a file was deleted without being asked for")
	}
}

func TestPurgeRefusesAFileItDoesNotKnow(t *testing.T) {
	e := setup(t)
	e.deleteFiles(true)
	e.put("a.jpg", "landscape.jpg")
	e.put("b.jpg", "rotated.jpg")
	e.scan()
	id := e.photoAt("a.jpg").ID
	e.trash(id)
	files, _ := e.listed(id)

	folder := filepath.Join(e.layout.Folders, "lightroom")
	if err := os.Rename(folder, folder+"-away"); err != nil {
		t.Fatal(err)
	}
	e.wantRefused(id, files, ingest.RefusedUnavailable)
	if err := os.Rename(folder+"-away", folder); err != nil {
		t.Fatal(err)
	}

	if err := os.Rename(e.path("a.jpg"), e.path("moved.jpg")); err != nil {
		t.Fatal(err)
	}
	e.wantRefused(id, files, ingest.RefusedMissing)
	if err := os.Symlink(e.path("b.jpg"), e.path("a.jpg")); err != nil {
		t.Fatal(err)
	}
	e.wantRefused(id, files, ingest.RefusedChanged)
	if err := os.Rename(e.path("moved.jpg"), e.path("a.jpg")); err != nil {
		t.Fatal(err)
	}

	row := e.file("a.jpg")
	if err := e.queries.SetPhotoFileProblem(context.Background(), store.SetPhotoFileProblemParams{ID: row.ID, Problem: new("conflict"), Detail: new("x")}); err != nil {
		t.Fatal(err)
	}
	e.wantRefused(id, files, ingest.RefusedChanged)
	e.put("a.jpg", "large.jpg")
	e.wantRefused(id, files, ingest.RefusedChanged)
	if !e.exists("a.jpg") || !e.exists("b.jpg") {
		t.Error("a refused purge deleted a file")
	}
}

// The second file cannot go: the first gets its name back.
func TestPurgePutsBackWhatItMoved(t *testing.T) {
	e := setup(t)
	e.deleteFiles(true)
	e.put("a.jpg", "landscape.jpg")
	e.put("b.jpg", "rotated.jpg")
	e.scan()
	shown, hidden := e.photoAt("a.jpg").ID, e.photoAt("b.jpg").ID
	e.pair(shown, hidden)
	e.trash(shown)
	files, _ := e.listed(shown)
	e.put("b.jpg", "large.jpg")
	e.wantRefused(shown, files, ingest.RefusedChanged)
	if !e.exists("a.jpg") {
		t.Error("the first file was not put back")
	}
}

// A photo whose file was deleted in the folder itself, as from Lightroom, can leave the trash.
func TestPurgeOfAPhotoWhoseFileIsGone(t *testing.T) {
	e := setup(t)
	e.deleteFiles(true)
	e.put("a.jpg", "landscape.jpg")
	e.put("b.jpg", "rotated.jpg")
	e.scan()
	id := e.photoAt("a.jpg").ID
	if err := os.Remove(e.path("a.jpg")); err != nil {
		t.Fatal(err)
	}
	e.scan()
	if res := e.scan(); res.Trashed != 1 {
		t.Fatalf("scan = %+v, want the photo trashed", res)
	}
	files, _ := e.listed(id)
	if len(files) != 0 {
		t.Errorf("listed %v, want nothing", files)
	}
	if err := e.purge(id, files); err != nil {
		t.Fatal(err)
	}
	photo, _ := e.queries.GetPhoto(context.Background(), id)
	if photo.PurgedAt == nil {
		t.Error("the photo was not deleted")
	}
}

func TestScanFinishesAnInterruptedDeletion(t *testing.T) {
	e := setup(t)
	e.deleteFiles(true)
	e.put("a.jpg", "landscape.jpg")
	e.put("b.jpg", "rotated.jpg")
	e.put("c.jpg", "large.jpg")
	e.scan()
	kept, gone := e.photoAt("a.jpg").ID, e.photoAt("b.jpg").ID
	aside := func(rel string, id int64) string {
		name := ingest.AsidePrefix + formatID(id) + "-" + rel
		if err := os.Rename(e.path(rel), e.path(name)); err != nil {
			t.Fatal(err)
		}
		return name
	}
	asideKept, asideGone := aside("a.jpg", kept), aside("b.jpg", gone)
	if _, err := e.service.Ingest.Pool.Exec(context.Background(), `UPDATE photos SET deleted_at = now(), purged_at = now() WHERE id = $1`, gone); err != nil {
		t.Fatal(err)
	}
	e.scan()
	if !e.exists("a.jpg") || e.exists(asideKept) {
		t.Error("the file of a photo that stayed was not put back")
	}
	if e.exists("b.jpg") || e.exists(asideGone) {
		t.Error("the file of a deleted photo is still there")
	}
}

func TestRemoveFolder(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	other, err := e.queries.CreateLibraryFolder(ctx, store.CreateLibraryFolderParams{Path: "archive", OwnerID: e.owner, ScanInterval: 600})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(e.layout.Folders, "archive"), 0o750); err != nil {
		t.Fatal(err)
	}
	e.deleteFiles(true)
	e.put("a.jpg", "landscape.jpg")
	e.put("b.jpg", "rotated.jpg")
	e.put("c.jpg", "large.jpg")
	e.scan()
	if err := os.WriteFile(filepath.Join(e.layout.Folders, "archive", "a.jpg"), e.fixture("landscape.jpg"), 0o640); err != nil {
		t.Fatal(err)
	}
	if _, err := e.service.Scan(ctx, other.ID); err != nil {
		t.Fatal(err)
	}
	copied, plain, deleted := e.photoAt("a.jpg").ID, e.photoAt("b.jpg").ID, e.photoAt("c.jpg").ID
	stored, err := e.service.Ingest.Import(ctx, e.owner, bytesOf(e, "landscape.png"), "s.png")
	if err != nil {
		t.Fatal(err)
	}
	e.pair(plain, stored.Photo.ID) // A version stored in the library must not go with the folder.
	e.trash(deleted)
	if err := e.service.Ingest.Purge(ctx, e.owner, deleted, ingest.PurgeOptions{}); err != nil {
		t.Fatal(err)
	}

	unlock, err := e.service.lock(ctx, e.folder.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.service.Remove(ctx, e.folder); !errors.Is(err, ErrRunning) {
		t.Fatalf("remove during a scan = %v, want ErrRunning", err)
	}
	unlock()
	if err := e.service.Remove(ctx, e.folder); err != nil {
		t.Fatal(err)
	}

	for _, rel := range []string{"a.jpg", "b.jpg", "c.jpg"} {
		if !e.exists(rel) {
			t.Errorf("%s was deleted", rel)
		}
	}
	if p, err := e.queries.GetPhoto(ctx, copied); err != nil || p.DeletedAt != nil || p.SourcePath == nil || *p.SourcePath != "archive/a.jpg" {
		t.Errorf("photo with a copy elsewhere = %+v, %v; want it read from the copy", p, err)
	}
	if _, err := e.queries.GetPhoto(ctx, plain); err == nil {
		t.Error("the folder's photo is still there")
	}
	if p, err := e.queries.GetPhoto(ctx, stored.Photo.ID); err != nil || p.PurgedAt != nil || p.DeletedAt != nil {
		t.Errorf("the stored version = %+v, %v; want it kept", p, err)
	}

	// Added again, the folder brings back what was not deleted for good.
	e.folder, err = e.queries.CreateLibraryFolder(ctx, store.CreateLibraryFolderParams{Path: "lightroom", OwnerID: e.owner, ScanInterval: 600})
	if err != nil {
		t.Fatal(err)
	}
	if res := e.scan(); res.Added != 1 || res.Purged != 1 || res.Duplicates != 1 {
		t.Errorf("scan after adding again = %+v, want 1 added, 1 purged and 1 duplicate", res)
	}
}

// The share was taken out of the volumes before the folder was removed from the application.
func TestRemoveFolderThatIsNotMounted(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	e.put("a.jpg", "landscape.jpg")
	e.scan()
	id := e.photoAt("a.jpg").ID
	if err := os.Rename(e.layout.Folders, e.layout.Folders+"-away"); err != nil {
		t.Fatal(err)
	}
	if err := e.service.Remove(ctx, e.folder); err != nil {
		t.Fatal(err)
	}
	if _, err := e.queries.GetPhoto(ctx, id); err == nil {
		t.Error("the folder's photo is still there")
	}
}

// A removal that stops halfway leaves nothing a scan would pass over.
func TestScanAfterAnInterruptedRemoval(t *testing.T) {
	e := setup(t)
	e.put("a.jpg", "landscape.jpg")
	e.put("b.jpg", "rotated.jpg")
	e.scan()
	id := e.photoAt("a.jpg").ID
	if err := e.service.Ingest.Purge(context.Background(), e.owner, id, ingest.PurgeOptions{Forget: true}); err != nil {
		t.Fatal(err)
	}
	if res := e.scan(); res.Added != 1 {
		t.Errorf("scan = %+v, want the forgotten file added again", res)
	}
}

func TestCheckWritable(t *testing.T) {
	e := setup(t)
	if err := e.service.CheckWritable(e.folder); err != nil {
		t.Fatal(err)
	}
	if entries, _ := os.ReadDir(filepath.Join(e.layout.Folders, "lightroom")); len(entries) != 0 {
		t.Errorf("the check left %v", entries)
	}
	e.folder.Path = "missing"
	if err := e.service.CheckWritable(e.folder); !errors.Is(err, ErrNotWritable) {
		t.Errorf("check of a missing folder = %v", err)
	}
}

func formatID(id int64) string { return strconv.FormatInt(id, 10) }

func bytesOf(e *env, fixture string) *bytes.Reader { return bytes.NewReader(e.fixture(fixture)) }
