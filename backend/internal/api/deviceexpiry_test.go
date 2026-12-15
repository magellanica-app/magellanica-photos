package api

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/magellanica-app/magellanica-photos/backend/internal/auth"
	"github.com/magellanica-app/magellanica-photos/backend/internal/store"
)

// idle makes a phone's last call, or its pairing if it never called, that long ago.
func idle(t *testing.T, e *env, p phone, ago time.Duration) {
	t.Helper()
	if _, err := e.pool.Exec(context.Background(),
		"UPDATE app_passwords SET last_used_at = now() - make_interval(secs => $2), created_at = LEAST(created_at, now() - make_interval(secs => $2)) WHERE token_hash = $1",
		auth.HashSessionToken(p.token), ago.Seconds()); err != nil {
		t.Fatal(err)
	}
}

type listedDevice struct {
	Name      string    `json:"name"`
	ExpiresAt time.Time `json:"expiresAt"`
	Expired   bool      `json:"expired"`
}

func TestDeviceExpiresWhenIdle(t *testing.T) {
	e := setup(t)
	e.addUser("anna", auth.RoleUser)
	anna := e.loggedIn("anna")
	fresh := pairPhone(t, e, anna, "Fresh")
	old := pairPhone(t, e, anna, "Old")

	// A call restarts the time: a phone idle for 89 days still works and is told its window.
	idle(t, e, old, 89*24*time.Hour)
	res := old.get("/api/v1/me")
	wantStatus(t, res, http.StatusOK)
	if me := decode[struct {
		DeviceIdleDays *int `json:"deviceIdleDays"`
	}](t, res); me.DeviceIdleDays == nil || *me.DeviceIdleDays != 90 {
		t.Errorf("deviceIdleDays = %v, want 90", me.DeviceIdleDays)
	}
	// A browser has no such window.
	if me := decode[struct {
		DeviceIdleDays *int `json:"deviceIdleDays"`
	}](t, anna.get("/api/v1/me")); me.DeviceIdleDays != nil {
		t.Errorf("a browser was told deviceIdleDays = %d", *me.DeviceIdleDays)
	}
	var before time.Time
	if err := e.pool.QueryRow(context.Background(), "SELECT last_used_at FROM app_passwords WHERE token_hash = $1", auth.HashSessionToken(old.token)).Scan(&before); err != nil {
		t.Fatal(err)
	}
	if time.Since(before) > time.Minute {
		t.Errorf("a call did not renew the phone: last used %v ago", time.Since(before))
	}

	// Past 90 days it is refused, and the refusal does not keep it alive.
	idle(t, e, old, 91*24*time.Hour)
	res = old.get("/api/v1/me")
	wantStatus(t, res, http.StatusUnauthorized)
	if msg := decode[struct {
		Error string `json:"error"`
	}](t, res).Error; !strings.Contains(msg, "90 days") {
		t.Errorf("message = %q, want one that names the 90 days", msg)
	}
	if err := e.pool.QueryRow(context.Background(), "SELECT last_used_at FROM app_passwords WHERE token_hash = $1", auth.HashSessionToken(old.token)).Scan(&before); err != nil {
		t.Fatal(err)
	}
	if time.Since(before) < 90*24*time.Hour {
		t.Error("a refused call renewed the phone")
	}
	wantStatus(t, old.put("/api/v1/device/files?name=a.jpg", []byte("x")), http.StatusUnauthorized)
	// The pieces of a resumable upload are no way round it.
	wantStatus(t, old.do(http.MethodPost, uploadsPath, nil, ""), http.StatusUnauthorized)
	wantStatus(t, old.do(http.MethodHead, uploadsPath+"/abc", nil, ""), http.StatusUnauthorized)
	wantStatus(t, fresh.get("/api/v1/me"), http.StatusOK)

	// The profile still lists it, marked.
	listed := decode[[]listedDevice](t, anna.get("/api/v1/me/devices"))
	got := map[string]listedDevice{}
	for _, d := range listed {
		got[d.Name] = d
	}
	if len(got) != 2 || !got["Old"].Expired || got["Fresh"].Expired {
		t.Errorf("devices = %+v", got)
	}
	if got["Fresh"].ExpiresAt.Before(time.Now().Add(89 * 24 * time.Hour)) {
		t.Errorf("a fresh phone expires %v", got["Fresh"].ExpiresAt)
	}

	// One that never called counts from its pairing.
	if _, err := e.pool.Exec(context.Background(), "UPDATE app_passwords SET last_used_at = NULL, created_at = now() - interval '91 days' WHERE token_hash = $1", auth.HashSessionToken(fresh.token)); err != nil {
		t.Fatal(err)
	}
	wantStatus(t, fresh.get("/api/v1/me"), http.StatusUnauthorized)
}

func TestExpiredPhonesDoNotCountAgainstTheLimit(t *testing.T) {
	e := setup(t)
	user := e.addUser("anna", auth.RoleUser)
	anna := e.loggedIn("anna")
	anon := phone{e: e}
	for i := 0; i < maxDevices; i++ {
		_, hash, err := auth.NewSessionToken()
		if err != nil {
			t.Fatal(err)
		}
		if _, err := e.queries.CreateDevice(context.Background(), store.CreateDeviceParams{UserID: user.ID, Name: "d", TokenHash: hash}); err != nil {
			t.Fatal(err)
		}
	}
	code := startPairing(t, anna).Code
	wantStatus(t, anon.json(http.MethodPost, "/api/v1/devices/pair", map[string]string{"code": code, "name": "21st"}), http.StatusConflict)

	if _, err := e.pool.Exec(context.Background(), "UPDATE app_passwords SET created_at = now() - interval '91 days' WHERE id = (SELECT min(id) FROM app_passwords)"); err != nil {
		t.Fatal(err)
	}
	code = startPairing(t, anna).Code
	wantStatus(t, anon.json(http.MethodPost, "/api/v1/devices/pair", map[string]string{"code": code, "name": "21st"}), http.StatusCreated)
}

func TestDeviceLeaves(t *testing.T) {
	e := setup(t)
	e.addUser("anna", auth.RoleUser)
	anna := e.loggedIn("anna")
	one := pairPhone(t, e, anna, "One")
	two := pairPhone(t, e, anna, "Two")
	three := pairPhone(t, e, anna, "Three")

	// Neither a browser's cookie nor a missing token reaches it.
	wantStatus(t, anna.json(http.MethodDelete, "/api/v1/device", nil), http.StatusUnauthorized)
	wantStatus(t, phone{e: e}.json(http.MethodDelete, "/api/v1/device", nil), http.StatusUnauthorized)
	wantStatus(t, phone{e, "not-a-token"}.json(http.MethodDelete, "/api/v1/device", nil), http.StatusUnauthorized)
	if n := len(decode[[]listedDevice](t, anna.get("/api/v1/me/devices"))); n != 3 {
		t.Fatalf("%d phones after refused calls, want 3", n)
	}

	// A phone removes itself and no other.
	wantStatus(t, one.json(http.MethodDelete, "/api/v1/device", nil), http.StatusNoContent)
	wantStatus(t, one.get("/api/v1/me"), http.StatusUnauthorized)
	wantStatus(t, two.get("/api/v1/me"), http.StatusOK)
	// Already gone: the answer is the one a revoked token gets.
	wantStatus(t, one.json(http.MethodDelete, "/api/v1/device", nil), http.StatusUnauthorized)

	// One that has been idle for long can still leave.
	idle(t, e, three, 200*24*time.Hour)
	wantStatus(t, three.get("/api/v1/me"), http.StatusUnauthorized)
	wantStatus(t, three.json(http.MethodDelete, "/api/v1/device", nil), http.StatusNoContent)
	if n := len(decode[[]listedDevice](t, anna.get("/api/v1/me/devices"))); n != 1 {
		t.Errorf("%d phones left, want 1", n)
	}
}
