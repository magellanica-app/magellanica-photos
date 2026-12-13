package api

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"strings"
	"testing"

	"github.com/magellanica-app/magellanica-photos/backend/internal/auth"
)

// The token of a public link opens the album, so no log line may hold it.
func TestPublicLinkTokenIsNotLogged(t *testing.T) {
	var log bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&log, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(previous) })

	e := setup(t)
	e.addUser("anna", auth.RoleUser)
	anna := e.loggedIn("anna")
	video := decode[uploadResult](t, anna.upload("video.mp4")).Photo.ID
	markReady(t, e, video)
	album := anna.newAlbum(t, "Clips", video)
	link := newLink(t, anna, album, map[string]any{})
	locked := newLink(t, anna, album, map[string]any{"password": "a link password"})
	token := strings.TrimPrefix(link.Path, "/s/")
	lockedToken := strings.TrimPrefix(locked.Path, "/s/")

	visitor := e.browser()
	wantStatus(t, visitor.get(publicURL(link, "")), http.StatusOK)
	visitor.get(link.Path)
	wantStatus(t, visitor.get(publicURL(locked, "/photos")), http.StatusUnauthorized)
	wantStatus(t, visitor.get(publicURL(link, "/photos/0/previews/grid")), http.StatusNotFound)
	wantStatus(t, visitor.get(publicURL(link, "/photos/"+itoa(video)+"/video")), http.StatusServiceUnavailable)

	req, err := http.NewRequest(http.MethodPost, e.server.URL+publicURL(locked, "/unlock"), strings.NewReader("{}"))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	wantStatus(t, visitor.do(req), http.StatusForbidden)

	if _, err := e.pool.Exec(context.Background(), "ALTER TABLE album_links RENAME TO album_links_gone"); err != nil {
		t.Fatal(err)
	}
	wantStatus(t, visitor.get(publicURL(link, "")), http.StatusInternalServerError)

	// Close waits for the handlers, which log after they have answered.
	e.server.Close()
	written := log.String()
	for _, secret := range []string{token, lockedToken} {
		if strings.Contains(written, secret) {
			t.Errorf("the log holds a link's token:\n%s", written)
		}
	}
	for _, want := range []string{
		`route="GET /api/v1/public/{token}/photos/{id}/video"`,
		`msg="refused a request from another origin" method=POST route="POST /api/v1/public/{token}/unlock"`,
		`msg="request failed" method=GET route="GET /api/v1/public/{token}"`,
	} {
		if !strings.Contains(written, want) {
			t.Errorf("the log lacks %s:\n%s", want, written)
		}
	}
}
