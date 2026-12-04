package api

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func TestSlowBodies(t *testing.T) {
	const wait = 300 * time.Millisecond
	type outcome struct {
		read      int
		err       error
		cancelled error
	}
	outcomes := make(chan outcome, 1)
	handler := limitSlowBodies(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/unread" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		data, err := io.ReadAll(r.Body)
		if err == nil {
			// The work on a received upload, or an answer that takes its time.
			time.Sleep(2 * wait)
		}
		outcomes <- outcome{len(data), err, r.Context().Err()}
	}), wait, 100)
	// The recorder of the request log stands between, as in the application.
	server := httptest.NewServer(logRequests(handler))
	t.Cleanup(server.Close)

	// send writes the headers of a request with a body of the given length, then the chunks, one
	// after every pause, and returns the connection.
	send := func(t *testing.T, method, path string, length int, pause time.Duration, chunks ...string) net.Conn {
		t.Helper()
		conn, err := net.Dial("tcp", server.Listener.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { conn.Close() })
		fmt.Fprintf(conn, "%s %s HTTP/1.1\r\nHost: test\r\nContent-Length: %d\r\n\r\n", method, path, length)
		for _, chunk := range chunks {
			time.Sleep(pause)
			if _, err := io.WriteString(conn, chunk); err != nil {
				break
			}
		}
		return conn
	}
	result := func(t *testing.T) outcome {
		t.Helper()
		select {
		case o := <-outcomes:
			return o
		case <-time.After(10 * wait):
			t.Fatal("the handler is still waiting")
			return outcome{}
		}
	}
	chunk := strings.Repeat("x", 100)

	t.Run("a body that stops", func(t *testing.T) {
		send(t, "POST", "/", 1000, 0, chunk)
		if o := result(t); !errors.Is(o.err, os.ErrDeadlineExceeded) {
			t.Errorf("error = %v, want a deadline", o.err)
		}
	})
	t.Run("a body that trickles", func(t *testing.T) {
		go func() { send(t, "POST", "/", 1000, wait/4, strings.Split(strings.Repeat("x", 12), "")...) }()
		if o := result(t); !errors.Is(o.err, os.ErrDeadlineExceeded) {
			t.Errorf("error = %v, want a deadline", o.err)
		}
	})
	t.Run("a slow body that keeps coming", func(t *testing.T) {
		go func() { send(t, "POST", "/", 800, wait/4, chunk, chunk, chunk, chunk, chunk, chunk, chunk, chunk) }()
		if o := result(t); o.err != nil || o.read != 800 || o.cancelled != nil {
			t.Errorf("read %d, error %v, context %v", o.read, o.err, o.cancelled)
		}
	})
	t.Run("no body and a long answer", func(t *testing.T) {
		send(t, "GET", "/", 0, 0)
		if o := result(t); o.err != nil || o.cancelled != nil {
			t.Errorf("error %v, context %v", o.err, o.cancelled)
		}
	})
	t.Run("a refusal before a body the client holds back", func(t *testing.T) {
		conn, err := net.Dial("tcp", server.Listener.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		io.WriteString(conn, "POST /unread HTTP/1.1\r\nHost: test\r\nContent-Length: 1000\r\nExpect: 100-continue\r\n\r\n")
		// The server answers at once: it knows the body was never asked for.
		conn.SetReadDeadline(time.Now().Add(wait / 2))
		line, err := bufio.NewReader(conn).ReadString('\n')
		if err != nil || !strings.HasPrefix(line, "HTTP/1.1 401") {
			t.Errorf("answer %q, error %v", line, err)
		}
	})
	t.Run("a body nobody reads", func(t *testing.T) {
		conn := send(t, "POST", "/unread", 1000, 0, chunk)
		conn.SetReadDeadline(time.Now().Add(10 * wait))
		// The answer comes and the connection closes, rather than waiting for the rest.
		answer, err := io.ReadAll(bufio.NewReader(conn))
		if err != nil || !strings.HasPrefix(string(answer), "HTTP/1.1 401") {
			t.Errorf("answer %q, error %v", answer, err)
		}
	})
}
