package api

import (
	"net/http"
	"slices"
	"testing"

	"github.com/magellanica-app/magellanica-photos/backend/internal/auth"
)

type warmSwitch struct {
	told []bool
	gone bool
}

func (w *warmSwitch) Connected() bool { return !w.gone }

func (w *warmSwitch) SetWarm(on bool) { w.told = append(w.told, on) }

func TestMediaSettings(t *testing.T) {
	told := &warmSwitch{}
	e := setupWith(t, func(d *Deps) { d.Warm = told })
	e.addUser("root", auth.RoleAdmin)
	e.addUser("anna", auth.RoleUser)
	admin, user := e.loggedIn("root"), e.loggedIn("anna")
	const path = "/api/v1/settings/media"

	wantStatus(t, user.get(path), http.StatusForbidden)
	wantStatus(t, user.json(http.MethodPut, path, map[string]any{"warm": true}), http.StatusForbidden)

	if got := decode[mediaSettingsJSON](t, admin.get(path)); got.Warm || !got.Available {
		t.Errorf("defaults = %+v, want off and available", got)
	}
	told.gone = true
	if got := decode[mediaSettingsJSON](t, admin.get(path)); got.Connected {
		t.Errorf("without a replica = %+v", got)
	}
	told.gone = false
	if got := decode[mediaSettingsJSON](t, admin.get(path)); !got.Connected {
		t.Errorf("with a replica = %+v", got)
	}
	wantStatus(t, admin.json(http.MethodPut, path, map[string]any{}), http.StatusBadRequest)
	if got := decode[mediaSettingsJSON](t, admin.json(http.MethodPut, path, map[string]any{"warm": true})); !got.Warm {
		t.Errorf("saved = %+v", got)
	}
	if got := decode[mediaSettingsJSON](t, admin.get(path)); !got.Warm {
		t.Error("the setting was not saved")
	}
	admin.json(http.MethodPut, path, map[string]any{"warm": false})
	if !slices.Equal(told.told, []bool{true, false}) {
		t.Errorf("the media service was told %v", told.told)
	}
}

func TestMediaSettingsWithoutTheService(t *testing.T) {
	e := setup(t)
	e.addUser("root", auth.RoleAdmin)
	admin := e.loggedIn("root")
	got := decode[mediaSettingsJSON](t, admin.json(http.MethodPut, "/api/v1/settings/media", map[string]any{"warm": true}))
	if !got.Warm || got.Available {
		t.Errorf("settings = %+v, want saved and not available", got)
	}
}
