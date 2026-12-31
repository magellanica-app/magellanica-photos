package api

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/magellanica-app/magellanica-photos/backend/internal/edits"
	"github.com/magellanica-app/magellanica-photos/backend/internal/similar"
	"github.com/magellanica-app/magellanica-photos/backend/internal/store"
)

// inFolder makes photos ones that are read from a library folder of owner.
func (e *env) inFolder(owner int64, photos ...int64) {
	e.t.Helper()
	for _, id := range photos {
		_, err := e.pool.Exec(context.Background(), `
WITH folder AS (
    INSERT INTO library_folders (path, owner_id) VALUES ('lightroom', $1)
    ON CONFLICT (path) DO UPDATE SET path = excluded.path RETURNING id
), file AS (
    INSERT INTO photo_files (folder_id, path, photo_id, size, mtime)
    SELECT folder.id, $2::bigint || '.jpg', $2, p.size, now() FROM folder, photos p WHERE p.id = $2
)
UPDATE photos SET source_path = 'lightroom/' || $2::bigint || '.jpg' WHERE id = $2`, owner, id)
		if err != nil {
			e.t.Fatal(err)
		}
	}
}

// wantEdits checks the edits recorded since the last call, in their order.
func (e *env) wantEdits(what string, want ...string) {
	e.t.Helper()
	rows, _ := e.pool.Query(context.Background(),
		`SELECT photo_id, kind, coalesce(value, '-'), coalesce(previous, '-') FROM folder_edits ORDER BY id`)
	got, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (string, error) {
		var photo int64
		var kind, value, previous string
		err := row.Scan(&photo, &kind, &value, &previous)
		return fmt.Sprintf("%d %s %s %s", photo, kind, value, previous), err
	})
	if err != nil {
		e.t.Fatal(err)
	}
	if !slices.Equal(got, want) {
		e.t.Errorf("%s recorded %q, want %q", what, got, want)
	}
	if _, err := e.pool.Exec(context.Background(), `DELETE FROM folder_edits`); err != nil {
		e.t.Fatal(err)
	}
}

func TestFolderEdits(t *testing.T) {
	e := setup(t)
	anna := e.addUser("anna", "user").ID
	b := e.loggedIn("anna")
	ctx := context.Background()
	uploaded := b.addPhoto("landscape.jpg")
	photo := b.addPhoto("rotated.jpg")
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := e.pool.Exec(ctx, query, args...); err != nil {
			t.Fatal(err)
		}
	}
	change := func(add, remove []int64, photos ...int64) {
		t.Helper()
		res := b.json(http.MethodPost, "/api/v1/photos/tags", map[string]any{"ids": photos, "add": add, "remove": remove})
		wantStatus(t, res, http.StatusNoContent)
	}
	describe := func(id int64, text string) {
		t.Helper()
		wantStatus(t, b.json(http.MethodPatch, "/api/v1/photos/"+itoa(id), map[string]string{"description": text}), http.StatusOK)
	}
	edit := func(id int64, what string) string { return fmt.Sprintf("%d %s", id, what) }

	sea, boat := newTag(t, b, "Sea"), newTag(t, b, "Boat")
	change([]int64{sea}, nil, photo)
	change(nil, []int64{sea}, photo)
	e.wantEdits("a user without library folders")

	e.inFolder(anna, photo)
	change([]int64{sea, boat}, nil, uploaded, photo)
	e.wantEdits("adding tags", edit(photo, "tag_added Boat -"), edit(photo, "tag_added Sea -"))
	change([]int64{sea}, nil, photo)
	e.wantEdits("a tag that is there already")
	change(nil, []int64{boat}, photo)
	change(nil, []int64{boat}, photo)
	e.wantEdits("taking a tag off twice", edit(photo, "tag_removed Boat -"))
	change([]int64{boat}, []int64{boat}, photo)
	e.wantEdits("adding and taking off at once")

	// A tag from the file that the user adds too was in the file already; taking it off is an edit.
	exec(`INSERT INTO photo_tags (tag_id, photo_id, sidecar_of) VALUES ($1, $2, $2)`, boat, photo)
	change([]int64{boat}, nil, photo)
	e.wantEdits("a tag that came from the file")
	change(nil, []int64{boat}, photo)
	e.wantEdits("taking off a tag that came from the file", edit(photo, "tag_removed Boat -"))

	describe(photo, " Calm\tsea ")
	describe(photo, "Calm sea")
	describe(uploaded, "Calm sea")
	describe(photo, "")
	e.wantEdits("a description", edit(photo, "description Calm sea "), edit(photo, "description  Calm sea"))

	rename := func(name string, want int) {
		t.Helper()
		wantStatus(t, b.json(http.MethodPatch, "/api/v1/tags/"+itoa(sea), map[string]string{"name": name}), want)
	}
	rename("Boat", http.StatusConflict)
	rename("SEA", http.StatusOK)
	e.wantEdits("a refused rename and one of the case")
	rename("Ocean", http.StatusOK)
	e.wantEdits("a rename", edit(photo, "tag_removed SEA -"), edit(photo, "tag_added Ocean -"))
	wantStatus(t, b.json(http.MethodDelete, "/api/v1/tags/"+itoa(sea), nil), http.StatusNoContent)
	e.wantEdits("deleting a tag", edit(photo, "tag_removed Ocean -"))

	// An edited copy over its original over the RAW, and the video of a Live Photo: every picture
	// that is in the folder gets the edit.
	original, raw, video := b.addPhoto("landscape.png"), b.addPhoto("landscape.webp"), b.addPhoto("large.jpg")
	e.inFolder(anna, original, raw, video)
	for _, link := range []struct {
		hidden, shown int64
		kind          string
	}{{original, photo, "edited"}, {raw, original, "raw"}, {video, original, "live"}} {
		exec(`INSERT INTO photo_links (hidden_id, shown_id, kind) VALUES ($1, $2, $3)`, link.hidden, link.shown, link.kind)
	}
	change([]int64{boat}, nil, photo)
	e.wantEdits("a tag on a photo with versions", edit(photo, "tag_added Boat -"), edit(original, "tag_added Boat -"), edit(raw, "tag_added Boat -"))

	// Another user can change nothing here, and leaves no edits.
	ben := e.addUser("ben", "user").ID
	e.pool.Exec(ctx, `INSERT INTO library_folders (path, owner_id) VALUES ('ben', $1)`, ben)
	other := e.loggedIn("ben")
	wantStatus(t, other.json(http.MethodPatch, "/api/v1/photos/"+itoa(photo), map[string]string{"description": "x"}), http.StatusNotFound)
	wantStatus(t, other.json(http.MethodDelete, "/api/v1/tags/"+itoa(boat), nil), http.StatusNotFound)
	tagPhotos(t, other, newTag(t, other, "Mine"), photo)
	e.wantEdits("another user")
}

func TestFolderEditsOfMergedPhotos(t *testing.T) {
	e := setup(t)
	anna := e.addUser("anna", "user").ID
	b := e.loggedIn("anna")
	keep, drop := b.addPhoto("landscape.jpg"), b.addPhoto("landscape.png")
	markReady(t, e, keep)
	markReady(t, e, drop)
	pair(t, e, keep, drop, similar.TierDuplicate)
	both, moved := newTag(t, b, "Both"), newTag(t, b, "Moved")
	tagPhotos(t, b, both, keep, drop)
	tagPhotos(t, b, moved, drop)
	wantStatus(t, b.json(http.MethodPatch, "/api/v1/photos/"+itoa(drop), map[string]string{"description": "Sunset"}), http.StatusOK)
	e.inFolder(anna, keep, drop)
	res := b.json(http.MethodPost, "/api/v1/similar/resolve", map[string]any{"keepId": keep, "removeIds": []int64{drop}})
	wantStatus(t, res, http.StatusNoContent)
	e.wantEdits("merging", fmt.Sprintf("%d tag_added Moved -", keep), fmt.Sprintf("%d description Sunset ", keep))
}

// A reader remembers the last id it took, so an edit may not get an id and be committed after one
// with a higher id.
func TestFolderEditsAreCommittedInOrder(t *testing.T) {
	e := setup(t)
	anna := e.addUser("anna", "user").ID
	b := e.loggedIn("anna")
	first, second := b.addPhoto("landscape.jpg"), b.addPhoto("rotated.jpg")
	e.inFolder(anna, first, second)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	// A deletion takes no lock but the one of the edits.
	slow, err := e.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer slow.Rollback(ctx)
	queries := store.New(slow)
	if err := queries.LockFolderEdits(ctx, anna); err != nil {
		t.Fatal(err)
	}
	if err := queries.AddFolderDeletions(ctx, []int64{first}); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		done <- pgx.BeginFunc(ctx, e.pool, func(tx pgx.Tx) error {
			queries := store.New(tx)
			return edits.Record(ctx, queries, anna, []int64{second}, func() error {
				_, err := queries.SetPhotoDescription(ctx, store.SetPhotoDescriptionParams{ID: second, OwnerID: anna, Description: "Later"})
				return err
			})
		})
	}()
	select {
	case err := <-done:
		t.Fatalf("the second edit did not wait for the first: %v", err)
	case <-time.After(300 * time.Millisecond):
	}
	if err := slow.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	e.wantEdits("two at once", fmt.Sprintf("%d deleted - -", first), fmt.Sprintf("%d description Later ", second))
}
