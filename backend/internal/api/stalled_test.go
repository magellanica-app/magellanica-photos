package api

import (
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// A download that nobody takes ends, through the writers the server puts around a handler.
func TestStalledDownloadEnds(t *testing.T) {
	defer func(wait time.Duration) { stalledDownload = wait }(stalledDownload)
	stalledDownload = 200 * time.Millisecond
	ended := make(chan error, 1)
	server := httptest.NewServer(logRequests(securityHeaders(refuseCrossOrigin(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		out := &startedWriter{ResponseWriter: w}
		chunk := make([]byte, 1<<20)
		for {
			if _, err := out.Write(chunk); err != nil {
				ended <- err
				return
			}
		}
	})))))
	defer server.Close()
	conn, err := net.Dial("tcp", server.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if _, err := conn.Write([]byte("GET / HTTP/1.1\r\nHost: x\r\n\r\n")); err != nil {
		t.Fatal(err)
	}
	select {
	case <-ended:
	case <-time.After(10 * time.Second):
		t.Fatal("the download goes on with nobody reading")
	}
}
