package api

import (
	"compress/gzip"
	"net/http"
	"strconv"
	"strings"
	"sync"
)

// minCompressed is the size below which compressing an answer saves nothing worth the work.
const minCompressed = 1024

var gzipWriters = sync.Pool{New: func() any { return gzip.NewWriter(nil) }}

// compress sends text, such as JSON and the files of the interface, with gzip to a client that
// takes it. Pictures and videos are compressed already and pass through, as do event streams,
// which must arrive as they are written. WebDAV is left alone: its clients compare sizes and tags
// with the files they sent.
func compress(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/webdav" || strings.HasPrefix(r.URL.Path, "/webdav/") {
			next.ServeHTTP(w, r)
			return
		}
		c := &compressor{ResponseWriter: w, accepted: r.Header.Get("Range") == "" && acceptsGzip(r.Header.Values("Accept-Encoding"))}
		next.ServeHTTP(c, r)
		// Not deferred: after a panic the answer must stay visibly cut off.
		c.finish()
	})
}

func acceptsGzip(values []string) bool {
	for _, part := range strings.Split(strings.Join(values, ","), ",") {
		coding, params, _ := strings.Cut(part, ";")
		if !strings.EqualFold(strings.TrimSpace(coding), "gzip") {
			continue
		}
		weight, found := strings.CutPrefix(strings.ToLower(strings.TrimSpace(params)), "q=")
		if !found {
			return true
		}
		q, err := strconv.ParseFloat(strings.TrimSpace(weight), 64)
		return err == nil && q > 0
	}
	return false
}

func compressible(contentType string) bool {
	mime, _, _ := strings.Cut(contentType, ";")
	switch mime = strings.ToLower(strings.TrimSpace(mime)); mime {
	case "text/event-stream":
		return false
	case "application/json", "application/javascript", "application/manifest+json", "application/wasm", "image/svg+xml":
		return true
	}
	return strings.HasPrefix(mime, "text/")
}

// compressor holds the status back until the first bytes of the body, which decide whether the
// answer is compressed.
type compressor struct {
	http.ResponseWriter
	accepted  bool
	status    int
	committed bool
	gzip      *gzip.Writer
}

func (c *compressor) WriteHeader(status int) {
	if status >= 100 && status < 200 {
		c.ResponseWriter.WriteHeader(status)
		return
	}
	if c.status == 0 {
		c.status = status
	}
}

func (c *compressor) Write(b []byte) (int, error) {
	if !c.committed {
		c.commit(b)
	}
	if c.gzip != nil {
		return c.gzip.Write(b)
	}
	return c.ResponseWriter.Write(b)
}

// commit sends the headers. first is the start of the body, nil when there is none yet.
func (c *compressor) commit(first []byte) {
	c.committed = true
	if c.status == 0 {
		c.status = http.StatusOK
	}
	h := c.Header()
	if h.Get("Content-Type") == "" && len(first) > 0 {
		// Otherwise the server would guess the type from the compressed bytes.
		h.Set("Content-Type", http.DetectContentType(first))
	}
	if h.Get("Content-Encoding") == "" && compressible(h.Get("Content-Type")) {
		h.Add("Vary", "Accept-Encoding")
		size := len(first)
		if length, err := strconv.Atoi(h.Get("Content-Length")); err == nil {
			size = length
		}
		if c.accepted && len(first) > 0 && size >= minCompressed && c.status != http.StatusPartialContent {
			h.Set("Content-Encoding", "gzip")
			h.Del("Content-Length")
			h.Del("Accept-Ranges")
			// The bytes differ from the uncompressed answer, so a strong tag would be wrong.
			if tag := h.Get("ETag"); strings.HasPrefix(tag, `"`) {
				h.Set("ETag", "W/"+tag)
			}
			c.gzip = gzipWriters.Get().(*gzip.Writer)
			c.gzip.Reset(c.ResponseWriter)
		}
	}
	c.ResponseWriter.WriteHeader(c.status)
}

func (c *compressor) finish() {
	if !c.committed && c.status != 0 {
		c.commit(nil)
	}
	if c.gzip != nil {
		c.gzip.Close() // Fails only when the client is gone.
		c.gzip.Reset(nil)
		gzipWriters.Put(c.gzip)
		c.gzip = nil
	}
}

// FlushError is what http.ResponseController calls to flush.
func (c *compressor) FlushError() error {
	if !c.committed {
		c.commit(nil)
	}
	if c.gzip != nil {
		if err := c.gzip.Flush(); err != nil {
			return err
		}
	}
	return http.NewResponseController(c.ResponseWriter).Flush()
}

// Unwrap lets http.ResponseController set deadlines.
func (c *compressor) Unwrap() http.ResponseWriter { return c.ResponseWriter }
