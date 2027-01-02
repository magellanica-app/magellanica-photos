package api

import (
	"net/http"

	"github.com/magellanica-app/magellanica-photos/backend/internal/store"
)

// WarmSwitch is the media service as the administrator sees it: its warm processes, which are
// switched on and off while it runs, and whether it is there.
type WarmSwitch interface {
	SetWarm(on bool)
	Connected() bool
}

type mediaSettingsJSON struct {
	Warm bool `json:"warm"`
	// Available is false where the application reads files itself, without the media service.
	Available bool `json:"available"`
	// Connected is false when the media service is set up and no replica of it has been here for
	// a while: pictures and videos wait.
	Connected bool `json:"connected"`
}

func (s *server) mediaSettingsJSON(settings store.SystemSetting) mediaSettingsJSON {
	return mediaSettingsJSON{Warm: settings.MediaWarm, Available: s.Warm != nil, Connected: s.Warm != nil && s.Warm.Connected()}
}

func (s *server) getMediaSettings(w http.ResponseWriter, r *http.Request) {
	settings, err := s.Queries.GetSystemSettings(r.Context())
	if err != nil {
		internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, s.mediaSettingsJSON(settings))
}

func (s *server) updateMediaSettings(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Warm *bool `json:"warm"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	if req.Warm == nil {
		writeError(w, http.StatusBadRequest, "warm must be true or false")
		return
	}
	settings, err := s.Queries.UpdateMediaSettings(r.Context(), *req.Warm)
	if err != nil {
		internalError(w, r, err)
		return
	}
	if s.Warm != nil {
		s.Warm.SetWarm(settings.MediaWarm)
	}
	writeJSON(w, http.StatusOK, s.mediaSettingsJSON(settings))
}
