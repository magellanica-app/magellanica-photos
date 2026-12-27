package api

import (
	"context"
	"net/http"
	"slices"
	"testing"

	"github.com/magellanica-app/magellanica-photos/backend/internal/auth"
)

// Changes of access are recorded with the journal of sign-ins and uploads off, and only when they
// happen.
func TestJournalOfActions(t *testing.T) {
	e := setup(t)
	e.addUser("root", auth.RoleAdmin)
	e.addUser("boris", auth.RoleUser)
	admin := e.loggedIn("root")
	boris := e.loggedIn("boris")

	ids := map[string]int64{}
	for _, u := range decode[[]userJSON](t, admin.get("/api/v1/users")) {
		ids[u.Login] = u.ID
	}
	path := "/api/v1/users/" + itoa(ids["boris"])

	wantStatus(t, boris.json(http.MethodPatch, path, map[string]any{"disabled": true}), http.StatusForbidden)
	wantStatus(t, admin.json(http.MethodPatch, path, map[string]any{"role": "user"}), http.StatusOK)
	wantStatus(t, admin.json(http.MethodPatch, path, map[string]any{"role": "admin"}), http.StatusOK)
	wantStatus(t, admin.json(http.MethodPatch, path, map[string]any{"password": "a new secret phrase", "disabled": true}), http.StatusOK)
	wantStatus(t, admin.json(http.MethodPost, path+"/purge-photos", map[string]any{"login": "wrong"}), http.StatusBadRequest)
	wantStatus(t, admin.json(http.MethodPost, path+"/purge-photos", map[string]any{"login": "boris"}), http.StatusNoContent)
	wantStatus(t, admin.json(http.MethodPost, "/api/v1/photos/trash/empty", nil), http.StatusNoContent)

	rows, err := e.pool.Query(context.Background(),
		"SELECT action || ' ' || account_id || ' ' || coalesce(object_id::text, '-') || ' ' || coalesce(detail, '-') FROM activity.events ORDER BY id")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var got []string
	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil {
			t.Fatal(err)
		}
		got = append(got, line)
	}
	who, on := itoa(ids["root"]), itoa(ids["boris"])
	want := []string{
		"user_role " + who + " " + on + " admin",
		"user_disable " + who + " " + on + " -",
		"user_password " + who + " " + on + " -",
		"user_purge " + who + " " + on + " -",
		"trash_empty " + who + " - -",
	}
	if !slices.Equal(got, want) {
		t.Errorf("journal = %q, want %q", got, want)
	}
}
