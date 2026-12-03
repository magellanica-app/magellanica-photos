package api

import (
	"bytes"
	"mime/multipart"
	"net/http"
	"strings"
	"testing"
)

func TestCrossOriginRequestsAreRefused(t *testing.T) {
	e := setup(t)
	e.addUser("alice", "user")
	b := e.loggedIn("alice")

	send := func(method, path, contentType, body string, headers map[string]string) *http.Response {
		t.Helper()
		req, err := http.NewRequest(method, e.server.URL+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		if contentType != "" {
			req.Header.Set("Content-Type", contentType)
		}
		for name, value := range headers {
			req.Header.Set(name, value)
		}
		return b.do(req)
	}
	album := func(headers map[string]string) *http.Response {
		return send(http.MethodPost, "/api/v1/albums", "application/json", `{"name":"Trip"}`, headers)
	}

	// Another site, and another application on the same address or a sibling subdomain.
	wantStatus(t, album(map[string]string{"Sec-Fetch-Site": "cross-site"}), http.StatusForbidden)
	wantStatus(t, album(map[string]string{"Sec-Fetch-Site": "same-site"}), http.StatusForbidden)
	// Over plain HTTP a browser sends no Sec-Fetch-Site, only Origin.
	wantStatus(t, album(map[string]string{"Origin": "http://127.0.0.1:1"}), http.StatusForbidden)

	// Signing a visitor in to another account.
	wantStatus(t, send(http.MethodPost, "/api/v1/login", "application/json", `{}`,
		map[string]string{"Sec-Fetch-Site": "cross-site"}), http.StatusForbidden)

	// A form on another site may send files, so only the origin tells it apart.
	var form bytes.Buffer
	writer := multipart.NewWriter(&form)
	part, err := writer.CreateFormFile("file", "photo.jpg")
	if err != nil {
		t.Fatal(err)
	}
	part.Write([]byte("not read"))
	writer.Close()
	wantStatus(t, send(http.MethodPost, "/api/v1/photos", writer.FormDataContentType(), form.String(),
		map[string]string{"Sec-Fetch-Site": "same-site"}), http.StatusForbidden)

	// What a form can send as its body is not taken for JSON.
	for _, contentType := range []string{"", "text/plain", "application/x-www-form-urlencoded"} {
		wantStatus(t, send(http.MethodPost, "/api/v1/albums", contentType, `{"name":"Trip"}`, nil), http.StatusUnsupportedMediaType)
	}

	// The application's own pages, over HTTPS and over plain HTTP, and clients that are no browser.
	wantStatus(t, album(map[string]string{"Sec-Fetch-Site": "same-origin"}), http.StatusCreated)
	wantStatus(t, send(http.MethodPost, "/api/v1/albums", "application/json; charset=utf-8", `{"name":"Home"}`,
		map[string]string{"Origin": e.server.URL}), http.StatusCreated)
	wantStatus(t, album(nil), http.StatusCreated)
	// Reading is not refused: another origin cannot see the answer.
	wantStatus(t, send(http.MethodGet, "/api/v1/albums", "", "", map[string]string{"Sec-Fetch-Site": "cross-site"}), http.StatusOK)
}
