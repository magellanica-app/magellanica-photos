package api

import (
	"net/http"
	"strings"
)

// contentSecurityPolicy is a second line of defence behind the escaping of the interface: a page
// runs and loads only what the application serves, and the map's tiles.
var contentSecurityPolicy = strings.Join([]string{
	"default-src 'self'",
	"script-src 'self'",
	// Vuetify adds the colours of its themes in a style element it makes at run time.
	"style-src 'self' 'unsafe-inline'",
	// data: holds the QR codes and the icons of the map's controls.
	"img-src 'self' data: blob: https://tile.openstreetmap.org",
	// MapLibre fetches the tiles of the map.
	"connect-src 'self' https://tile.openstreetmap.org",
	"worker-src 'self' blob:",
	"object-src 'none'",
	"base-uri 'none'",
	"form-action 'self'",
	"frame-ancestors 'none'",
}, "; ")

// securityHeaders sets the headers every answer carries, however the application is installed. A
// route may set a stricter value of its own, as public links do for the referrer.
//
// Strict-Transport-Security is left to whatever serves HTTPS in front, as the application is also
// reached over plain HTTP.
func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", contentSecurityPolicy)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		// The tile servers of OpenStreetMap ask to be told the site, so nothing stricter.
		h.Set("Referrer-Policy", "strict-origin-when-cross-origin")
		next.ServeHTTP(w, r)
	})
}
