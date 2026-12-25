package api

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestCompress(t *testing.T) {
	long := strings.Repeat("a photo and its album ", 200)
	serve := func(contentType, body string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", contentType)
			w.Header().Set("ETag", `"1"`)
			http.ServeContent(w, r, "", time.Time{}, strings.NewReader(body))
		}
	}
	tests := []struct {
		name    string
		path    string
		accept  string
		ranged  string
		handler http.HandlerFunc
		body    string
		status  int
		gzipped bool
	}{
		{name: "json", accept: "gzip, deflate, br", handler: serve("application/json", long), body: long, status: 200, gzipped: true},
		{name: "javascript", accept: "br;q=1, GZIP;q=0.5", handler: serve("text/javascript; charset=utf-8", long), body: long, status: 200, gzipped: true},
		{name: "not accepted", accept: "br", handler: serve("application/json", long), body: long, status: 200},
		{name: "refused", accept: "gzip;q=0", handler: serve("application/json", long), body: long, status: 200},
		{name: "picture", accept: "gzip", handler: serve("image/webp", long), body: long, status: 200},
		{name: "short", accept: "gzip", handler: serve("application/json", "{}"), body: "{}", status: 200},
		{name: "range", accept: "gzip", ranged: "bytes=0-1999", handler: serve("text/plain", long), body: long[:2000], status: 206},
		{name: "webdav", path: "/webdav/a.txt", accept: "gzip", handler: serve("text/plain", long), body: long, status: 200},
		{name: "status and guessed type", accept: "gzip", handler: func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusConflict)
			io.WriteString(w, long)
		}, body: long, status: 409, gzipped: true},
		{name: "no body", accept: "gzip", handler: func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusNoContent)
		}, status: 204},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := tt.path
			if path == "" {
				path = "/api/v1/photos"
			}
			req := httptest.NewRequest(http.MethodGet, path, nil)
			req.Header.Set("Accept-Encoding", tt.accept)
			if tt.ranged != "" {
				req.Header.Set("Range", tt.ranged)
			}
			rec := httptest.NewRecorder()
			compress(tt.handler).ServeHTTP(rec, req)

			res := rec.Result()
			if res.StatusCode != tt.status {
				t.Errorf("status = %d, want %d", res.StatusCode, tt.status)
			}
			body, _ := io.ReadAll(res.Body)
			if gzipped := res.Header.Get("Content-Encoding") == "gzip"; gzipped != tt.gzipped {
				t.Fatalf("gzipped = %v, want %v", gzipped, tt.gzipped)
			}
			if tt.gzipped {
				if len(body) >= len(tt.body) || res.Header.Get("Content-Length") != "" || res.Header.Get("Vary") != "Accept-Encoding" {
					t.Errorf("%d bytes, headers %v", len(body), res.Header)
				}
				if tag := res.Header.Get("ETag"); tag != "" && tag != `W/"1"` {
					t.Errorf("ETag = %s", tag)
				}
				unzip, err := gzip.NewReader(bytes.NewReader(body))
				if err != nil {
					t.Fatal(err)
				}
				if body, err = io.ReadAll(unzip); err != nil {
					t.Fatal(err)
				}
			}
			if string(body) != tt.body {
				t.Errorf("body = %.40q, want %.40q", body, tt.body)
			}
		})
	}
}

// An event has to reach the browser when it is flushed, through a real connection.
func TestCompressLeavesEventStreams(t *testing.T) {
	release := make(chan struct{})
	server := httptest.NewServer(compress(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, "data: 1\n\n")
		if err := http.NewResponseController(w).Flush(); err != nil {
			t.Error(err)
		}
		<-release
	})))
	defer server.Close()
	defer close(release)

	req, _ := http.NewRequest(http.MethodGet, server.URL, nil)
	req.Header.Set("Accept-Encoding", "gzip")
	res, err := (&http.Client{Timeout: 5 * time.Second}).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	got := make([]byte, 9)
	if _, err := io.ReadFull(res.Body, got); err != nil || string(got) != "data: 1\n\n" {
		t.Errorf("read %q, %v", got, err)
	}
	if res.Header.Get("Content-Encoding") != "" {
		t.Error("the stream is compressed")
	}
}
