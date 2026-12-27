package api

import (
	"net/http"
	"testing"

	"github.com/magellanica-app/magellanica-photos/backend/internal/auth"
)

func TestSessionList(t *testing.T) {
	e := setup(t)
	e.addUser("anna", auth.RoleUser)
	e.addUser("boris", auth.RoleUser)
	first, second, other := e.loggedIn("anna"), e.loggedIn("anna"), e.loggedIn("boris")
	const path = "/api/v1/me/sessions"

	list := decode[[]sessionJSON](t, first.get(path))
	if len(list) != 2 {
		t.Fatalf("sessions = %+v", list)
	}
	var end int64
	for _, session := range list {
		if !session.Current {
			end = session.ID
		}
		if session.Client == "" {
			t.Errorf("no client: %+v", session)
		}
	}
	wantStatus(t, other.json(http.MethodDelete, path+"/"+itoa(end), nil), http.StatusNotFound)
	wantStatus(t, second.get(path), http.StatusOK)
	wantStatus(t, first.json(http.MethodDelete, path+"/"+itoa(end), nil), http.StatusNoContent)
	wantStatus(t, second.get(path), http.StatusUnauthorized)
	if list = decode[[]sessionJSON](t, first.get(path)); len(list) != 1 || !list[0].Current {
		t.Errorf("after signing out = %+v", list)
	}
}
