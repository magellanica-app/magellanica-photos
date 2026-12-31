package library

import (
	"context"
	"os"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/magellanica-app/magellanica-photos/backend/internal/edits"
	"github.com/magellanica-app/magellanica-photos/backend/internal/ingest"
	"github.com/magellanica-app/magellanica-photos/backend/internal/store"
)

func (e *env) describe(id int64, text string) {
	e.t.Helper()
	ctx := context.Background()
	err := pgx.BeginFunc(ctx, e.service.Ingest.Pool, func(tx pgx.Tx) error {
		queries := store.New(tx)
		return edits.Record(ctx, queries, e.owner, []int64{id}, func() error {
			_, err := queries.SetPhotoDescription(ctx, store.SetPhotoDescriptionParams{ID: id, OwnerID: e.owner, Description: text})
			return err
		})
	})
	if err != nil {
		e.t.Fatal(err)
	}
}

// wantEdits checks the kinds of the edits kept for a photo.
func (e *env) wantEdits(id int64, want ...string) {
	e.t.Helper()
	rows, _ := e.service.Ingest.Pool.Query(context.Background(), `SELECT kind FROM folder_edits WHERE photo_id = $1 ORDER BY id`, id)
	got, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		e.t.Fatal(err)
	}
	if !slices.Equal(got, want) {
		e.t.Errorf("edits of photo %d = %q, want %q", id, got, want)
	}
}

func TestFolderEditsOfDeletedPhotos(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	e.deleteFiles(true)
	e.put("a.jpg", "landscape.jpg")
	e.put("a.png.jpg", "rotated.jpg") // Stands for the RAW.
	e.put("b.jpg", "large.jpg")
	e.putBytes("b.xmp", xmp("Sea", "sea"))
	e.scan()
	shown, hidden, gone := e.photoAt("a.jpg").ID, e.photoAt("a.png.jpg").ID, e.photoAt("b.jpg").ID
	e.want(gone, "Sea", "sea")
	e.wantEdits(gone) // What a scan reads is not an edit.
	e.pair(shown, hidden)

	e.describe(shown, "Mine")
	e.wantEdits(shown, "description")
	e.wantEdits(hidden, "description")
	e.describe(gone, "Mine")
	e.trash(shown, gone)
	e.wantEdits(shown, "description")

	// The files stay: the edits give way to one that says the photo is deleted.
	if err := e.service.Ingest.Purge(ctx, e.owner, shown, ingest.PurgeOptions{}); err != nil {
		t.Fatal(err)
	}
	e.wantEdits(shown, "deleted")
	e.wantEdits(hidden, "deleted")
	e.scan()
	e.wantEdits(shown, "deleted")

	// The files go with the photo: there is nothing left to say.
	files, _ := e.listed(gone)
	if err := e.purge(gone, files); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(e.path("b.jpg")); err == nil {
		t.Fatal("the file is still there")
	}
	e.wantEdits(gone)

	// A phone that sends the photo again leaves it deleted. An upload brings it back, so there is
	// no deletion any more.
	if _, err := e.service.Ingest.Receive(ctx, e.owner, bytesOf(e, "landscape.jpg"), "a.jpg", nil); err != nil {
		t.Fatal(err)
	}
	e.wantEdits(shown, "deleted")
	if _, err := e.service.Ingest.Ingest(ctx, e.owner, bytesOf(e, "landscape.jpg"), "a.jpg", ingest.PriorityBulk); err != nil {
		t.Fatal(err)
	}
	e.wantEdits(shown)
	e.wantEdits(hidden, "deleted")
}

func TestFolderEditsOfARemovedFolder(t *testing.T) {
	e := setup(t)
	e.put("a.jpg", "landscape.jpg")
	e.scan()
	id := e.photoAt("a.jpg").ID
	e.describe(id, "Mine")
	if err := e.service.Remove(context.Background(), e.folder); err != nil {
		t.Fatal(err)
	}
	e.wantEdits(id)
}
