package api

import (
	"io"
	"net/http"
	"time"
)

// A request's body has to bring bodyQuota bytes for every bodyWait the server spends waiting for
// it, about 270 bytes a second. An upload of any size over a slow line passes, and a client that
// stops, or sends a byte now and then, does not keep its connection and temporary file for ever.
const (
	bodyWait  = time.Minute
	bodyQuota = 16 << 10
)

// limitSlowBodies ends requests whose bodies come too slowly. http.Server's ReadTimeout would
// bound the whole body instead, and so the size of what a phone can upload.
//
// The deadline is the connection's, so it is only set while a body is still to be read: once the
// body ends, the server reads on to notice the client leaving, and a deadline passing then would
// cancel the request's context under an upload being stored, an event stream or a download.
func limitSlowBodies(next http.Handler, wait time.Duration, quota int) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Body != nil && r.Body != http.NoBody {
			body := &slowBody{ReadCloser: r.Body, connection: http.NewResponseController(w), wait: wait, quota: quota}
			// Also bounds what the server itself reads of a body the handler leaves unread. A
			// writer with no connection under it, as in tests, has no deadline to set.
			_ = body.connection.SetReadDeadline(time.Now().Add(wait))
			r.Body = body
		}
		next.ServeHTTP(w, r)
	})
}

type slowBody struct {
	io.ReadCloser
	connection *http.ResponseController
	wait       time.Duration
	quota      int
	// What has arrived, and how long reads have waited, since the last full quota. Time between
	// reads is the server's own and does not count.
	got    int
	waited time.Duration
	ended  bool
}

func (b *slowBody) Read(p []byte) (int, error) {
	// After the end, or an error, the deadline is left as it is: cleared at the end, and passed
	// after a timeout, so that the server does not wait for the rest.
	if b.ended {
		return b.ReadCloser.Read(p)
	}
	start := time.Now()
	_ = b.connection.SetReadDeadline(start.Add(b.wait - b.waited))
	n, err := b.ReadCloser.Read(p)
	b.waited += time.Since(start)
	b.got += n
	if b.got >= b.quota {
		b.got, b.waited = 0, 0
	}
	if err != nil {
		b.ended = true
		if err == io.EOF {
			_ = b.connection.SetReadDeadline(time.Time{})
		}
	}
	return n, err
}
