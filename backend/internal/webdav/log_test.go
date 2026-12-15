package webdav

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"strings"
	"testing"
)

// What a request names is the user's: the log holds neither file names, logins nor the client's agent.
func TestLogHoldsNoNamesOrLogins(t *testing.T) {
	var log bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&log, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(previous) })

	e := setup(t)
	anna := e.addUser("annasecretlogin")
	const folder, name, agent = "/webdav/secretfolder", "secretname.jpg", "SecretAgent/9.9"
	header := map[string]string{"User-Agent": agent}

	wantStatus(t, anna.do("MKCOL", folder, nil, header), http.StatusCreated)
	wantStatus(t, anna.do(http.MethodPut, folder+"/"+name, readFixture(t, "landscape.jpg"), header), http.StatusCreated)
	wantStatus(t, anna.do("PROPFIND", folder, nil, map[string]string{"Depth": "1", "User-Agent": agent}), http.StatusMultiStatus)
	wantStatus(t, anna.do(http.MethodGet, folder+"/missing-"+name, nil, header), http.StatusNotFound)
	wantStatus(t, anna.do("MOVE", folder+"/"+name, nil, map[string]string{"Destination": folder + "/moved-" + name, "User-Agent": agent}), http.StatusCreated)
	wrong := &client{e: e, login: "annasecretlogin", password: "wrong"}
	wantStatus(t, wrong.do("PROPFIND", folder, nil, header), http.StatusUnauthorized)

	if _, err := e.pool.Exec(context.Background(), "ALTER TABLE app_passwords RENAME TO app_passwords_gone"); err != nil {
		t.Fatal(err)
	}
	wantStatus(t, anna.do("PROPFIND", folder+"/"+name, nil, header), http.StatusInternalServerError)

	e.server.Close()
	written := log.String()
	for _, secret := range []string{"annasecretlogin", "secretfolder", "secretname", "SecretAgent"} {
		if strings.Contains(written, secret) {
			t.Errorf("the log holds %q:\n%s", secret, written)
		}
	}
	for _, want := range []string{`method=PROPFIND status=207`, `method=PUT status=201`, `method=PROPFIND status=401`, `method=PROPFIND status=500`, `user_id=`} {
		if !strings.Contains(written, want) {
			t.Errorf("the log lacks %q:\n%s", want, written)
		}
	}
}
