package api

import (
	"errors"
	"mime"
	"net/http"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/magellanica-app/magellanica-photos/backend/internal/parse"
	"github.com/magellanica-app/magellanica-photos/backend/internal/storage"
	"github.com/magellanica-app/magellanica-photos/backend/internal/store"
	"github.com/magellanica-app/magellanica-photos/backend/internal/transcode"
)

// remuxSlots bounds the downloads that ffmpeg repackages at once: each reads a whole video, up to
// 4 GiB, and a public demo account could otherwise start many. Others wait for a slot.
var remuxSlots = make(chan struct{}, 2)

// The variants of a download.
const (
	variantOriginal = "original"
	variantClean    = "clean"
	variantPreview  = "preview"
)

// ownsPhoto tells whether the user of the request owns the photo. Only the owner gets its
// original, which carries the place it was taken and the camera; administrators included.
func ownsPhoto(r *http.Request, photo store.Photo) bool {
	return currentUser(r).ID == photo.OwnerID
}

// refuseOriginal answers for a user who may see the photo but not have its original.
func refuseOriginal(w http.ResponseWriter, r *http.Request, photo store.Photo) bool {
	if ownsPhoto(r, photo) {
		return false
	}
	writeError(w, http.StatusForbidden, "only the owner can have the original")
	return true
}

// serveShared plays what an item plays without metadata: its H.264 copy, else the version without
// metadata, which is queued on the first request. Public links and users who are not the owner get
// only this.
func (s *server) serveShared(w http.ResponseWriter, r *http.Request, photo store.Photo) {
	file, failed := s.Transcode.Shared(photo)
	if file == "" {
		if failed && *photo.CleanVideo == transcode.CleanNoSpace {
			// Tried again in the background, as room may have been made since.
			if err := s.Transcode.RequestClean(r.Context(), photo); err != nil {
				internalError(w, r, err)
				return
			}
			writeError(w, http.StatusNotFound, "there is no room to prepare the video now")
			return
		}
		if failed {
			writeError(w, http.StatusNotFound, "the video cannot be prepared")
			return
		}
		if err := s.Transcode.RequestClean(r.Context(), photo); err != nil {
			internalError(w, r, err)
			return
		}
		w.Header().Set("Retry-After", "5")
		writeError(w, http.StatusServiceUnavailable, "the video is being prepared")
		return
	}
	if file == s.Layout.Clean(photo.ID) {
		s.Transcode.CleanUsed(r.Context(), photo)
	}
	w.Header().Set("Content-Type", "video/mp4")
	w.Header().Set("Cache-Control", "private, no-cache")
	s.serveFile(w, r, file)
}

// attachment names a download after the original, with the extension of what is sent.
func attachment(w http.ResponseWriter, photo store.Photo, ext string) {
	name := strings.TrimSuffix(photo.OriginalName, path.Ext(photo.OriginalName))
	if name == "" {
		name = "photo-" + strconv.FormatInt(photo.ID, 10)
	}
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name + ext}))
	w.Header().Set("X-Content-Type-Options", "nosniff")
}

// getDownload sends a photo or a video as a file: the original, to its owner only; for a video,
// its version without metadata at full quality; for a photo, its viewer preview, which has none.
func (s *server) getDownload(w http.ResponseWriter, r *http.Request) {
	photo, ok := s.visiblePhoto(w, r)
	if !ok {
		return
	}
	video := storage.IsVideo(photo.Mime)
	switch variant := r.URL.Query().Get("variant"); {
	case variant == variantOriginal:
		s.getOriginalOf(w, r, photo)
	case variant == variantClean && video:
		s.downloadClean(w, r, photo)
	case variant == variantPreview && !video:
		if photo.PreviewFormat == nil {
			writeError(w, http.StatusNotFound, "the preview is not ready")
			return
		}
		ext := "." + *photo.PreviewFormat
		if *photo.PreviewFormat == "jpeg" {
			ext = ".jpg"
		}
		attachment(w, photo, ext)
		w.Header().Set("Content-Type", "image/"+*photo.PreviewFormat)
		w.Header().Set("Cache-Control", "private, no-cache")
		s.serveFile(w, r, s.Layout.Preview(photo.ID, storage.PreviewViewer, *photo.PreviewFormat))
	default:
		writeError(w, http.StatusBadRequest, "variant is original, clean for a video or preview for a photo")
	}
}

// downloadClean sends the version without metadata of a video, at the quality of the original:
// never the H.264 copy, which is smaller. The stored version is sent when there is one, as it can
// be resumed; otherwise ffmpeg repackages the video into the response, which takes no waiting.
func (s *server) downloadClean(w http.ResponseWriter, r *http.Request, photo store.Photo) {
	if photo.Status != "ready" {
		writeError(w, http.StatusNotFound, "the video is not ready")
		return
	}
	attachment(w, photo, ".mov")
	w.Header().Set("Content-Type", "video/quicktime")
	w.Header().Set("Cache-Control", "private, no-cache")
	if photo.CleanVideo != nil && *photo.CleanVideo == transcode.CleanReady {
		s.Transcode.CleanUsed(r.Context(), photo)
		s.serveFile(w, r, s.Layout.Clean(photo.ID))
		return
	}
	source, err := s.Transcode.CleanSource(r.Context(), photo)
	if err != nil {
		w.Header().Del("Content-Disposition")
		internalError(w, r, err)
		return
	}
	if source == "" {
		w.Header().Del("Content-Disposition")
		writeError(w, http.StatusNotFound, "the file is not available")
		return
	}
	select {
	case remuxSlots <- struct{}{}:
		defer func() { <-remuxSlots }()
	case <-r.Context().Done():
		return
	}
	out := &startedWriter{ResponseWriter: w}
	err = s.Parser.RemuxTo(r.Context(), source, out)
	// The connection may serve another request.
	http.NewResponseController(w).SetWriteDeadline(time.Time{})
	if errors.Is(err, parse.ErrNoReplica) && !out.started {
		w.Header().Del("Content-Disposition")
		writeError(w, http.StatusServiceUnavailable, "the media service is busy")
	} else if err != nil && !out.started {
		w.Header().Del("Content-Disposition")
		internalError(w, r, err)
	} else if err != nil {
		// The headers are gone; the browser sees a download cut short.
		internalErrorLogged(r, err)
	}
}

// startedWriter tells whether anything has been written, after which an error can no longer be
// answered.
type startedWriter struct {
	http.ResponseWriter
	started bool
}

// stalledDownload ends a download that nobody takes: while it lasts, ffmpeg, and where the media
// service reads the files one of its replicas, can do nothing else.
var stalledDownload = 2 * time.Minute // Tests shorten it.

func (w *startedWriter) Write(b []byte) (int, error) {
	w.started = true
	// A writer that takes no deadline, as in tests, is written without one.
	http.NewResponseController(w.ResponseWriter).SetWriteDeadline(time.Now().Add(stalledDownload))
	return w.ResponseWriter.Write(b)
}
