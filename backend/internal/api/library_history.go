package api

import (
	"errors"
	"math"
	"net/http"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/magellanica-app/magellanica-photos/backend/internal/store"
)

const libraryHistoryPageSize = 200

type libraryFileEventJSON struct {
	ID         int64     `json:"id"`
	OccurredAt time.Time `json:"occurredAt"`
	Path       string    `json:"path"`
	// Where a moved file was.
	FromPath *string `json:"fromPath"`
	Event    string  `json:"event"`
	Detail   *string `json:"detail"`
}

type libraryHistoryJSON struct {
	Events []libraryFileEventJSON `json:"events"`
	// Next is the "before" value of the next page, or null after the last one.
	Next *int64 `json:"next"`
}

// getLibraryHistory answers with a page of what the scans found in a folder, newest first.
func (s *server) getLibraryHistory(w http.ResponseWriter, r *http.Request) {
	id, ok := s.libraryFolderID(w, r)
	if !ok {
		return
	}
	params := store.ListLibraryFileEventsParams{FolderID: id, Before: math.MaxInt64, RowLimit: libraryHistoryPageSize + 1}
	query := r.URL.Query()
	if v := query.Get("before"); v != "" {
		before, err := strconv.ParseInt(v, 10, 64)
		if err != nil || before <= 0 {
			writeError(w, http.StatusBadRequest, "invalid before")
			return
		}
		params.Before = before
	}
	for name, to := range map[string]**time.Time{"from": &params.Since, "to": &params.Until} {
		if v := query.Get(name); v != "" {
			at, err := time.Parse(time.RFC3339, v)
			if err != nil {
				writeError(w, http.StatusBadRequest, "invalid "+name)
				return
			}
			*to = &at
		}
	}
	rows, err := s.Queries.ListLibraryFileEvents(r.Context(), params)
	if err != nil {
		internalError(w, r, err)
		return
	}
	var out libraryHistoryJSON
	if len(rows) > libraryHistoryPageSize {
		rows = rows[:libraryHistoryPageSize]
		out.Next = &rows[len(rows)-1].ID
	}
	out.Events = make([]libraryFileEventJSON, len(rows))
	for i, e := range rows {
		out.Events[i] = libraryFileEventJSON(e)
	}
	writeJSON(w, http.StatusOK, out)
}

// clearLibraryHistory empties the history of a folder. Files and photos stay as they are.
func (s *server) clearLibraryHistory(w http.ResponseWriter, r *http.Request) {
	id, ok := s.libraryFolderID(w, r)
	if !ok {
		return
	}
	if err := s.Queries.ClearLibraryFileEvents(r.Context(), id); err != nil {
		internalError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// libraryFolderID reads the id of an existing folder from the path, or answers with the error.
func (s *server) libraryFolderID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, ok := pathID(w, r)
	if !ok {
		return 0, false
	}
	if _, err := s.Queries.GetLibraryFolder(r.Context(), id); errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "not found")
		return 0, false
	} else if err != nil {
		internalError(w, r, err)
		return 0, false
	}
	return id, true
}
