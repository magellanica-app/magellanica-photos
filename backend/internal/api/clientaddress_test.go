package api

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/magellanica-app/magellanica-photos/backend/internal/auth"
)

func TestClientAddress(t *testing.T) {
	s := &server{Deps: Deps{ClientIPHeader: "CF-Connecting-IP"}}
	tests := []struct {
		name   string
		values []string
		want   string
	}{
		{"IPv4 from the header", []string{"203.0.113.7"}, "203.0.113.7"},
		{"mapped IPv4", []string{"::ffff:203.0.113.7"}, "203.0.113.7"},
		{"IPv6 by its /64", []string{"2001:db8:1:2:aaaa::1"}, "2001:db8:1:2::/64"},
		{"no header", nil, "192.0.2.1"},
		{"not an address", []string{"unknown"}, "192.0.2.1"},
		{"a list", []string{"203.0.113.7, 198.51.100.1"}, "192.0.2.1"},
		{"two headers", []string{"203.0.113.7", "198.51.100.1"}, "192.0.2.1"},
	}
	for _, tt := range tests {
		r := httptest.NewRequest(http.MethodPost, "/", nil) // From 192.0.2.1.
		for _, value := range tt.values {
			r.Header.Add("CF-Connecting-IP", value)
		}
		if got, _ := s.clientAddress(r); got != tt.want {
			t.Errorf("%s: %q, want %q", tt.name, got, tt.want)
		}
	}
	// Without the setting the header is whatever the client likes.
	r := httptest.NewRequest(http.MethodPost, "/", nil)
	r.Header.Set("CF-Connecting-IP", "203.0.113.7")
	if got, fromProxy := (&server{}).clientAddress(r); got != "192.0.2.1" || fromProxy {
		t.Errorf("with no setting: %q from a proxy = %v, want the connection's address", got, fromProxy)
	}
}

func TestLoginLimitPerAddress(t *testing.T) {
	e := setupWith(t, func(d *Deps) { d.ClientIPHeader = "CF-Connecting-IP" })
	e.addUser("demo", auth.RoleUser)
	anonymous := e.browser()
	attempt := func(address, password string) *http.Response {
		t.Helper()
		req, err := http.NewRequest(http.MethodPost, e.server.URL+"/api/v1/login",
			strings.NewReader(`{"login":"demo","password":"`+password+`"}`))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("CF-Connecting-IP", address)
		return anonymous.do(req)
	}

	// One visitor's wrong passwords slow down that visitor, not the others.
	for range 5 {
		wantStatus(t, attempt("2001:db8::1", "wrong"), http.StatusUnauthorized)
	}
	wantStatus(t, attempt("2001:db8::2", "password demo"), http.StatusTooManyRequests)
	wantStatus(t, attempt("203.0.113.7", "password demo"), http.StatusOK)

	// Guessing from many addresses is slowed down for the login as a whole, and the right
	// password given in between does not start the count again.
	for i := range loginFailures - 5 {
		wantStatus(t, attempt("198.51.100."+strconv.Itoa(i), "wrong"), http.StatusUnauthorized)
	}
	wantStatus(t, attempt("203.0.113.8", "password demo"), http.StatusTooManyRequests)
}

func TestLoginLimitOfOneAddress(t *testing.T) {
	e := setupWith(t, func(d *Deps) { d.ClientIPHeader = "CF-Connecting-IP" })
	e.addUser("demo", auth.RoleUser)
	anonymous := e.browser()
	attempt := func(address, login, password string) *http.Response {
		t.Helper()
		req, err := http.NewRequest(http.MethodPost, e.server.URL+"/api/v1/login",
			strings.NewReader(`{"login":"`+login+`","password":"`+password+`"}`))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		if address != "" {
			req.Header.Set("CF-Connecting-IP", address)
		}
		return anonymous.do(req)
	}

	// Made-up logins do not let one address go on, and fill the limiters, without end.
	for i := range addressFailures {
		wantStatus(t, attempt("203.0.113.7", "nobody"+strconv.Itoa(i), "wrong"), http.StatusUnauthorized)
	}
	wantStatus(t, attempt("203.0.113.7", "demo", "password demo"), http.StatusTooManyRequests)
	wantStatus(t, attempt("203.0.113.8", "demo", "password demo"), http.StatusOK)

	// Without the header the address is the proxy's, which stands for everyone, so it has no
	// such limit.
	for i := range addressFailures {
		wantStatus(t, attempt("", "someone"+strconv.Itoa(i), "wrong"), http.StatusUnauthorized)
	}
	wantStatus(t, attempt("", "demo", "password demo"), http.StatusOK)
}
