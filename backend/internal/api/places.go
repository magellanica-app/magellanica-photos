package api

import (
	"log/slog"
	"net/http"
	"slices"
	"strings"

	"github.com/magellanica-app/magellanica-photos/backend/internal/metadata"
	"github.com/magellanica-app/magellanica-photos/backend/internal/places"
)

// locationJSON is where a photo was taken, with the name of the place once it
// is known.
type locationJSON struct {
	metadata.Location
	Place *places.Name `json:"place,omitempty"`
}

func (s *server) getPlaces(w http.ResponseWriter, r *http.Request) {
	state, err := places.ReadState(r.Context(), s.Pool)
	if err != nil {
		internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, state)
}

// loadPlaces queues a download and load of the places. One that already waits
// or runs is not queued twice.
func (s *server) loadPlaces(w http.ResponseWriter, r *http.Request) {
	if _, err := s.Ingest.Jobs.Insert(r.Context(), places.LoadArgs{}, nil); err != nil {
		internalError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusAccepted)
}

// withPlaces names the locations that the photos show, in the language of the
// request. A photo whose location is hidden gets no name either. A failure is
// only logged: the coordinates are still shown.
func (s *server) withPlaces(r *http.Request, photos []photoJSON) []photoJSON {
	var ids []int64
	for _, p := range photos {
		if p.Location != nil {
			ids = append(ids, p.ID)
		}
	}
	if len(ids) == 0 {
		return photos
	}
	names, err := places.Names(r.Context(), s.Pool, ids, requestLanguage(r))
	if err != nil {
		slog.Warn("read the places of photos", "error", err)
		return photos
	}
	for _, p := range photos {
		if name, ok := names[p.ID]; ok && p.Location != nil {
			p.Location.Place = &name
		}
	}
	return photos
}

func (s *server) withPlace(r *http.Request, photo photoJSON) photoJSON {
	return s.withPlaces(r, []photoJSON{photo})[0]
}

// requestLanguage is the user's chosen language, or the first of the browser's
// that the interface has, or else English.
func requestLanguage(r *http.Request) string {
	if language := currentUser(r).Language; language != "auto" && language != "" {
		return language
	}
	for tag := range strings.SplitSeq(r.Header.Get("Accept-Language"), ",") {
		tag, _, _ = strings.Cut(strings.TrimSpace(tag), ";")
		tag, _, _ = strings.Cut(tag, "-")
		if tag = strings.ToLower(tag); tag != "auto" && slices.Contains(languages, tag) {
			return tag
		}
	}
	return "en"
}
