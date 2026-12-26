package api

import (
	"bytes"
	"net/http"
	"strconv"
	"testing"

	"github.com/magellanica-app/magellanica-photos/backend/internal/auth"
)

func TestUploadOwner(t *testing.T) {
	e := setup(t)
	owner := e.addUser("anna", auth.RoleUser)
	browser := e.loggedIn("anna")
	own := strconv.FormatInt(owner.ID, 10)
	other := strconv.FormatInt(owner.ID+1, 10)

	post := func(path, ownerHeader, body string) *http.Response {
		t.Helper()
		req, err := http.NewRequest(http.MethodPost, e.server.URL+path, bytes.NewBufferString(body))
		if err != nil {
			t.Fatal(err)
		}
		if ownerHeader != "" {
			req.Header.Set("X-Upload-Owner", ownerHeader)
		}
		req.Header.Set("Content-Type", "application/json")
		return browser.do(req)
	}

	// The upload handler checks the account before looking at a request body.
	wantStatus(t, post("/api/v1/photos", other, ""), http.StatusConflict)
	wantStatus(t, post("/api/v1/photos", own, ""), http.StatusBadRequest)
	wantStatus(t, post("/api/v1/photos", "", ""), http.StatusBadRequest)
	wantStatus(t, post("/api/v1/albums", other, `{"name":"Stale selection"}`), http.StatusConflict)
	wantStatus(t, post("/api/v1/albums", own, `{"name":"Current selection"}`), http.StatusCreated)
	albums := decode[[]albumJSON](t, browser.get("/api/v1/albums"))
	if len(albums) != 1 || albums[0].Name != "Current selection" {
		t.Fatalf("albums = %+v, want only Current selection", albums)
	}
}
