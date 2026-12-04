package api

import (
	"net/http"
	"strings"
	"testing"
)

func TestSecurityHeaders(t *testing.T) {
	e := setup(t)
	anonymous := e.browser()

	check := func(res *http.Response, referrer string) {
		t.Helper()
		for name, want := range map[string]string{
			"X-Content-Type-Options": "nosniff",
			"X-Frame-Options":        "DENY",
			"Referrer-Policy":        referrer,
		} {
			if got := res.Header.Get(name); got != want {
				t.Errorf("%s %s: %s = %q, want %q", res.Request.Method, res.Request.URL.Path, name, got, want)
			}
		}
		if got := res.Header.Get("Content-Security-Policy"); !strings.Contains(got, "script-src 'self';") || !strings.Contains(got, "frame-ancestors 'none'") {
			t.Errorf("%s %s: Content-Security-Policy = %q", res.Request.Method, res.Request.URL.Path, got)
		}
	}
	get := func(path string) *http.Response {
		t.Helper()
		req, err := http.NewRequest(http.MethodGet, e.server.URL+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		return anonymous.do(req)
	}

	check(get("/"), "strict-origin-when-cross-origin")
	check(get("/api/v1/health"), "strict-origin-when-cross-origin")
	check(get("/api/v1/photos"), "strict-origin-when-cross-origin")
	// A public link's token is in its address, and the route says to send no referrer at all.
	check(get("/api/v1/public/unknown"), "no-referrer")

	// A refusal carries them too.
	req, err := http.NewRequest(http.MethodPost, e.server.URL+"/api/v1/login", strings.NewReader(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	res := anonymous.do(req)
	wantStatus(t, res, http.StatusForbidden)
	check(res, "strict-origin-when-cross-origin")
}
