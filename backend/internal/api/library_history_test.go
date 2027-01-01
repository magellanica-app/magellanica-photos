package api

import (
	"context"
	"fmt"
	"net/http"
	"testing"
)

func TestLibraryHistory(t *testing.T) {
	e := setup(t)
	e.addUser("root", "admin")
	e.addUser("anna", "user")
	ctx := context.Background()
	root := e.loggedIn("root")
	var folder, other int64
	for path, id := range map[string]*int64{"lightroom": &folder, "scans": &other} {
		if err := e.pool.QueryRow(ctx, `INSERT INTO library_folders (path, owner_id, scan_interval) SELECT $1, id, 600 FROM users WHERE login = 'root' RETURNING id`, path).Scan(id); err != nil {
			t.Fatal(err)
		}
	}
	// An event each hour of the first 250 of the year, and one in another folder.
	if _, err := e.pool.Exec(ctx, `
		INSERT INTO library_file_events (folder_id, occurred_at, path, from_path, event)
		SELECT $1, '2026-01-01T00:00:00Z'::timestamptz + n * interval '1 hour', n || '.jpg', 'old.jpg', 'moved' FROM generate_series(0, 249) n ORDER BY n`, folder); err != nil {
		t.Fatal(err)
	}
	if _, err := e.pool.Exec(ctx, `INSERT INTO library_file_events (folder_id, path, event) VALUES ($1, 'x.jpg', 'added')`, other); err != nil {
		t.Fatal(err)
	}
	path := fmt.Sprintf("/api/v1/library-folders/%d/history", folder)
	get := func(query string) libraryHistoryJSON {
		t.Helper()
		res := root.get(path + query)
		wantStatus(t, res, http.StatusOK)
		return decode[libraryHistoryJSON](t, res)
	}

	first := get("")
	if len(first.Events) != 200 || first.Next == nil || first.Events[0].Path != "249.jpg" || first.Events[0].FromPath == nil {
		t.Fatalf("first page = %d events, next %v", len(first.Events), first.Next)
	}
	second := get(fmt.Sprintf("?before=%d", *first.Next))
	if len(second.Events) != 50 || second.Next != nil || second.Events[0].Path != "49.jpg" || second.Events[49].Path != "0.jpg" {
		t.Errorf("second page = %d events, next %v", len(second.Events), second.Next)
	}
	// The start of a period is in it, the end is not.
	day := get("?from=2026-01-02T00:00:00Z&to=2026-01-03T00:00:00Z")
	if len(day.Events) != 24 || day.Events[0].Path != "47.jpg" || day.Events[23].Path != "24.jpg" {
		t.Errorf("a day = %d events", len(day.Events))
	}
	for _, query := range []string{"?from=yesterday", "?to=1", "?before=0"} {
		wantStatus(t, root.get(path+query), http.StatusBadRequest)
	}
	wantStatus(t, root.get("/api/v1/library-folders/9999/history"), http.StatusNotFound)

	anna := e.loggedIn("anna")
	wantStatus(t, anna.get(path), http.StatusForbidden)
	wantStatus(t, anna.json(http.MethodDelete, path, nil), http.StatusForbidden)

	wantStatus(t, root.json(http.MethodDelete, path, nil), http.StatusNoContent)
	if left := get(""); len(left.Events) != 0 {
		t.Errorf("%d events after clearing", len(left.Events))
	}
	var kept int
	if err := e.pool.QueryRow(ctx, `SELECT count(*) FROM library_file_events`).Scan(&kept); err != nil || kept != 1 {
		t.Errorf("%d events kept in the other folder, %v", kept, err)
	}
}
