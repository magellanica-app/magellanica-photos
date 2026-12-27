package api

import (
	"net/http"
	"time"

	"github.com/magellanica-app/magellanica-photos/backend/internal/auth"
	"github.com/magellanica-app/magellanica-photos/backend/internal/store"
)

// sessionTouch is how old the noted last use of a session may get.
const sessionTouch = time.Hour

// sessionClient is what a session is listed as: the browser and the system, as far as they are told.
func sessionClient(agent string) string {
	browser, system := clientFamilies(agent)
	return browser + " · " + system
}

type sessionJSON struct {
	ID         int64     `json:"id"`
	Client     string    `json:"client"`
	CreatedAt  time.Time `json:"createdAt"`
	LastUsedAt time.Time `json:"lastUsedAt"`
	// Current is the session that asks.
	Current bool `json:"current"`
}

func (s *server) listSessions(w http.ResponseWriter, r *http.Request) {
	cookie, err := r.Cookie(sessionCookie)
	if err != nil {
		internalError(w, r, err)
		return
	}
	rows, err := s.Queries.ListUserSessions(r.Context(), store.ListUserSessionsParams{
		UserID: currentUser(r).ID, TokenHash: auth.HashSessionToken(cookie.Value),
	})
	if err != nil {
		internalError(w, r, err)
		return
	}
	out := make([]sessionJSON, len(rows))
	for i, row := range rows {
		out[i] = sessionJSON{ID: row.ID, Client: row.Client, CreatedAt: row.CreatedAt, LastUsedAt: row.LastUsedAt, Current: row.Current}
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *server) deleteSession(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	n, err := s.Queries.DeleteUserSession(r.Context(), store.DeleteUserSessionParams{ID: id, UserID: currentUser(r).ID})
	if err != nil {
		internalError(w, r, err)
		return
	}
	if n == 0 {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
