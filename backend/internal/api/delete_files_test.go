package api

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/magellanica-app/magellanica-photos/backend/internal/ingest"
	"github.com/magellanica-app/magellanica-photos/backend/internal/library"
	"github.com/magellanica-app/magellanica-photos/backend/internal/store"
)

type purgeListing struct {
	IDs    []int64 `json:"ids"`
	Photos []struct {
		ID      int64    `json:"id"`
		Delete  []string `json:"delete"`
		Earlier bool     `json:"earlier"`
		Stay    []string `json:"stay"`
	} `json:"photos"`
}

func TestDeleteFilesOfLibraryFolders(t *testing.T) {
	folders := t.TempDir()
	var service *library.Service
	e := setupWith(t, func(d *Deps) {
		d.Layout.Folders = folders
		d.Ingest.Layout.Folders = folders
		service = &library.Service{Ingest: d.Ingest}
		d.Library = service
	})
	e.addUser("admin", "admin")
	anna := e.addUser("anna", "user")
	root, user := e.loggedIn("admin"), e.loggedIn("anna")
	ctx := context.Background()

	if err := os.MkdirAll(filepath.Join(folders, "lightroom"), 0o750); err != nil {
		t.Fatal(err)
	}
	names := []string{"landscape.jpg", "rotated.jpg", "large.jpg", "huawei.jpg"}
	for _, name := range names {
		data, err := os.ReadFile(filepath.Join("..", "media", "testdata", name))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(folders, "lightroom", name), data, 0o640); err != nil {
			t.Fatal(err)
		}
	}
	exists := func(name string) bool {
		_, err := os.Stat(filepath.Join(folders, "lightroom", name))
		return err == nil
	}
	folder, err := e.queries.CreateLibraryFolder(ctx, store.CreateLibraryFolderParams{Path: "lightroom", OwnerID: anna.ID, ScanInterval: 600})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Scan(ctx, folder.ID); err != nil {
		t.Fatal(err)
	}
	files, err := e.queries.ListPhotoFiles(ctx, folder.ID)
	if err != nil || len(files) != len(names) {
		t.Fatalf("scan found %+v, %v", files, err)
	}
	id := map[string]int64{}
	for _, f := range files {
		id[f.Path] = *f.PhotoID
	}

	path := fmt.Sprintf("/api/v1/library-folders/%d", folder.ID)
	wantStatus(t, user.json(http.MethodPatch, path, map[string]any{"deleteFiles": true}), http.StatusForbidden)
	wantStatus(t, root.json(http.MethodPatch, path, map[string]any{}), http.StatusBadRequest)
	res := root.json(http.MethodPatch, path, map[string]any{"deleteFiles": true})
	wantStatus(t, res, http.StatusOK)
	if got := decode[libraryFolderJSON](t, res); !got.DeleteFiles || got.ScanInterval != 600 {
		t.Fatalf("folder = %+v", got)
	}

	// A client that says nothing of files, and one that empties the trash, delete none.
	wantStatus(t, user.json(http.MethodPost, "/api/v1/photos/trash", ids(id["landscape.jpg"])), http.StatusNoContent)
	wantStatus(t, user.json(http.MethodPost, "/api/v1/photos/purge", ids(id["landscape.jpg"])), http.StatusNoContent)
	wantStatus(t, user.json(http.MethodPost, "/api/v1/photos/trash", ids(id["rotated.jpg"])), http.StatusNoContent)
	wantStatus(t, user.json(http.MethodPost, "/api/v1/photos/trash/empty", nil), http.StatusNoContent)
	if !exists("landscape.jpg") || !exists("rotated.jpg") {
		t.Fatal("a file was deleted without the user's word")
	}

	// The whole trash is listed; what is listed and confirmed goes, the rest is reported.
	wantStatus(t, user.json(http.MethodPost, "/api/v1/photos/trash", ids(id["large.jpg"], id["huawei.jpg"])), http.StatusNoContent)
	res = root.json(http.MethodPost, "/api/v1/photos/purge/files", ids(id["large.jpg"]))
	wantStatus(t, res, http.StatusOK)
	if got := decode[purgeListing](t, res); len(got.Photos) != 0 {
		t.Errorf("another user's files are listed: %+v", got)
	}
	res = user.json(http.MethodPost, "/api/v1/photos/purge/files", map[string]any{})
	wantStatus(t, res, http.StatusOK)
	if got := decode[purgeListing](t, res); len(got.IDs) != 2 || len(got.Photos) != 2 || len(got.Photos[0].Delete) != 1 || got.Photos[0].Earlier {
		t.Fatalf("listing = %+v", got)
	}
	res = user.json(http.MethodPost, "/api/v1/photos/purge", map[string]any{
		"ids": []int64{id["large.jpg"], id["huawei.jpg"]}, "files": []string{"lightroom/large.jpg"},
	})
	wantStatus(t, res, http.StatusOK)
	got := decode[struct{ Refused []refusedFileJSON }](t, res)
	if len(got.Refused) != 1 || got.Refused[0] != (refusedFileJSON{id["huawei.jpg"], "lightroom/huawei.jpg", ingest.RefusedUnlisted}) {
		t.Errorf("refused = %+v", got.Refused)
	}
	if exists("large.jpg") || !exists("huawei.jpg") {
		t.Error("want the confirmed file gone and the other left")
	}
	var deleted []string
	if err := e.pool.QueryRow(ctx, `SELECT array_agg(path) FROM library_file_events WHERE event = 'deleted'`).Scan(&deleted); err != nil || len(deleted) != 1 || deleted[0] != "large.jpg" {
		t.Errorf("deletions in the history = %q, %v, want the deleted file", deleted, err)
	}

	// Deleting all photos of a user leaves the folders alone.
	wantStatus(t, root.json(http.MethodPatch, fmt.Sprintf("/api/v1/users/%d", anna.ID), map[string]any{"disabled": true}), http.StatusOK)
	wantStatus(t, root.json(http.MethodPost, fmt.Sprintf("/api/v1/users/%d/purge-photos", anna.ID), map[string]any{"login": "anna"}), http.StatusNoContent)
	if !exists("huawei.jpg") {
		t.Error("deleting a user's photos deleted a file of a library folder")
	}

	// Removing a folder that has photos has to be asked for.
	wantStatus(t, root.json(http.MethodDelete, path, nil), http.StatusConflict)
	wantStatus(t, root.json(http.MethodDelete, path+"?photos=forget", nil), http.StatusNoContent)
	if _, err := e.queries.GetPhoto(ctx, id["huawei.jpg"]); err == nil || !exists("huawei.jpg") {
		t.Error("want the photo forgotten and its file kept")
	}
}
