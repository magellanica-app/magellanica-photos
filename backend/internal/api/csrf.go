package api

import (
	"log/slog"
	"net/http"
)

// refuseCrossOrigin refuses requests that change data and that a browser sends from another origin.
// The session cookie's SameSite=Lax does not stop those from another port of the same address or
// from a sibling subdomain, which browsers count as the same site.
//
// Browsers say where a request comes from in Sec-Fetch-Site, and over plain HTTP in Origin, which
// then has to match the Host header, so a proxy in front must pass Host on. Other clients, such as
// WebDAV apps, paired phones and scripts, send neither and pass.
func refuseCrossOrigin(next http.Handler) http.Handler {
	protection := http.NewCrossOriginProtection()
	protection.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		slog.Warn("refused a request from another origin", "method", r.Method, "path", r.URL.Path,
			"origin", r.Header.Get("Origin"), "host", r.Host)
		writeError(w, http.StatusForbidden, "requests from other sites are refused")
	}))
	return protection.Handler(next)
}
