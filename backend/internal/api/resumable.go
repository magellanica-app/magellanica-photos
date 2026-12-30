package api

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/tus/tusd/v2/pkg/filestore"
	tus "github.com/tus/tusd/v2/pkg/handler"
	"github.com/tus/tusd/v2/pkg/memorylocker"
	explog "golang.org/x/exp/slog"

	"github.com/magellanica-app/magellanica-photos/backend/internal/disk"
	"github.com/magellanica-app/magellanica-photos/backend/internal/ingest"
	"github.com/magellanica-app/magellanica-photos/backend/internal/store"
)

// A phone sends a large file in pieces with the tus protocol (https://tus.io), which tusd serves,
// and then asks for it to be added to the library. A user may have this much unfinished.
const (
	uploadsPath    = "/api/v1/device/uploads"
	maxOpenUploads = 20
	maxOpenBytes   = 20 << 30
	uploadIDBytes  = 16
)

type uploads struct {
	files  filestore.FileStore
	locker *memorylocker.MemoryLocker
	tus    http.Handler
}

// uploadPrefix starts the id of each upload of a user, which is how an upload is known to be theirs
// without reading anything.
func uploadPrefix(userID int64) string { return "u" + strconv.FormatInt(userID, 10) + "-" }

func (s *server) routeUploads(mux *http.ServeMux) {
	dir := s.Layout.UploadsDir()
	if err := os.MkdirAll(dir, 0o750); err != nil {
		slog.Error("create the folder of unfinished uploads", "error", err)
	}
	files := filestore.New(dir)
	// As the originals they become.
	files.DirModePerm, files.FileModePerm = 0o750, 0o600
	s.uploads = &uploads{files: files, locker: memorylocker.New()}

	composer := tus.NewStoreComposer()
	files.UseIn(composer)
	s.uploads.locker.UseIn(composer)
	handler, err := tus.NewHandler(tus.Config{
		StoreComposer:           composer,
		BasePath:                uploadsPath + "/",
		MaxSize:                 maxUploadBytes,
		DisableDownload:         true,
		DisableConcatenation:    true,
		Cors:                    &tus.CorsConfig{Disable: true},
		PreUploadCreateCallback: s.newUpload,
		Logger:                  explog.New(explog.NewTextHandler(os.Stderr, &explog.HandlerOptions{Level: explog.LevelWarn})),
	})
	if err != nil {
		panic(fmt.Sprintf("resumable uploads: %v", err))
	}
	protocol := http.StripPrefix(uploadsPath, handler)
	s.uploads.tus = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// tusd bounds each read itself, and ends the read of a connection that hangs when the phone
		// comes back; limitSlowBodies, on the same connection, would put its own deadline over that.
		if slow, ok := r.Body.(*slowBody); ok {
			r.Body = slow.ReadCloser
		}
		protocol.ServeHTTP(w, r)
	})

	mux.HandleFunc("POST "+uploadsPath, s.deviceOrSession(s.uploads.tus.ServeHTTP))
	for _, method := range []string{"HEAD", "DELETE"} {
		mux.HandleFunc(method+" "+uploadsPath+"/{id}", s.deviceOrSession(s.ownUpload(s.uploads.tus.ServeHTTP)))
	}
	mux.HandleFunc("PATCH "+uploadsPath+"/{id}", s.deviceOrSession(s.ownUpload(s.roomForPiece(s.uploads.tus.ServeHTTP))))
	mux.HandleFunc("POST "+uploadsPath+"/{id}/finish", s.deviceOrSession(s.ownUpload(s.finishUpload)))
}

// ownUpload answers 404 for another user's upload, as for one that is not there.
func (s *server) ownUpload(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// The id becomes a file name, so it has to be exactly one newUpload could have made.
		random, ok := strings.CutPrefix(r.PathValue("id"), uploadPrefix(currentUser(r).ID))
		if _, err := hex.DecodeString(random); !ok || err != nil || len(random) != 2*uploadIDBytes {
			writeError(w, http.StatusNotFound, "not found")
			return
		}
		next(w, r)
	}
}

// roomForPiece refuses a piece of an upload that would take the library below its reserve, as
// uploads started at once may do together. What has arrived stays, and the phone goes on later.
func (s *server) roomForPiece(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		room, err := s.Disk.Room(r.Context(), disk.Library, disk.Database)
		if errors.Is(err, disk.ErrNoSpace) || err == nil && r.ContentLength > room {
			// As uploadError does: a client that is still sending does not read the answer.
			_, _ = io.Copy(io.Discard, r.Body)
			writeError(w, http.StatusInsufficientStorage, errNoSpaceMessage)
			return
		}
		if err != nil {
			internalError(w, r, err)
			return
		}
		next(w, r)
	}
}

// newUpload names an upload for the user who starts it and refuses one over the limits.
func (s *server) newUpload(hook tus.HookEvent) (tus.HTTPResponse, tus.FileInfoChanges, error) {
	var none tus.HTTPResponse
	var changes tus.FileInfoChanges
	user, ok := hook.Context.Value(userKey{}).(store.User)
	if !ok {
		return none, changes, errors.New("an upload without a user")
	}
	if hook.Upload.SizeIsDeferred || hook.Upload.Size <= 0 {
		return none, changes, tus.NewError("ERR_NO_SIZE", "the size of the file is required", http.StatusBadRequest)
	}
	count, bytes, err := s.openUploads(user.ID)
	if err != nil {
		return none, changes, err
	}
	if count >= maxOpenUploads || bytes+hook.Upload.Size > maxOpenBytes {
		return none, changes, tus.NewError("ERR_TOO_MANY", "too many unfinished uploads", http.StatusTooManyRequests)
	}
	room, err := s.Disk.Room(hook.Context, disk.Library, disk.Database)
	if errors.Is(err, disk.ErrNoSpace) || err == nil && hook.Upload.Size > room {
		return none, changes, tus.NewError("ERR_NO_SPACE", errNoSpaceMessage, http.StatusInsufficientStorage)
	}
	if err != nil {
		return none, changes, err
	}
	random := make([]byte, uploadIDBytes)
	if _, err := rand.Read(random); err != nil {
		return none, changes, err
	}
	changes.ID = uploadPrefix(user.ID) + hex.EncodeToString(random)
	// Nothing the client says is kept: finishing the upload asks again.
	changes.MetaData = tus.MetaData{}
	return none, changes, nil
}

// openUploads counts a user's unfinished uploads and the bytes they are to hold.
func (s *server) openUploads(userID int64) (count int, bytes int64, err error) {
	infos, err := filepath.Glob(filepath.Join(s.uploads.files.Path, uploadPrefix(userID)+"*.info"))
	if err != nil {
		return 0, 0, fmt.Errorf("list uploads: %w", err)
	}
	for _, path := range infos {
		data, err := os.ReadFile(path)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return 0, 0, fmt.Errorf("read upload: %w", err)
		}
		var info tus.FileInfo
		if json.Unmarshal(data, &info) == nil {
			bytes += info.Size
		}
		count++
	}
	return count, bytes, nil
}

// finishUpload adds a file that has arrived in full to the library, and answers as PUT
// /device/files does. It may be asked again after a failure of the server; once it has answered,
// the upload is gone and the phone learns the state of its file from /photos/check.
func (s *server) finishUpload(w http.ResponseWriter, r *http.Request) {
	if s.demoLibraryFull(w, r) {
		return
	}
	user := currentUser(r)
	var event store.RecordActivityParams
	event.Action = "upload"
	event.AccountID = &user.ID
	rec := &responseRecorder{ResponseWriter: w}
	w = rec
	defer s.recordActivity(r, rec, &event)
	var req struct {
		Name    string `json:"name"`
		Sha256  string `json:"sha256"`
		Album   *int64 `json:"album"`
		TakenAt string `json:"takenAt"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	name := strings.TrimSpace(req.Name)
	sum, err := hex.DecodeString(req.Sha256)
	if !validFileName(name) || err != nil || len(sum) != 32 {
		writeError(w, http.StatusBadRequest, "name is the file name and sha256 its 64 hexadecimal characters")
		return
	}
	takenAt, ok := sentDate(req.TakenAt)
	if !ok {
		writeError(w, http.StatusBadRequest, badSentDate)
		return
	}
	var albumID int64
	if req.Album != nil {
		if _, ok := s.memberAlbum(w, r, *req.Album, true); !ok {
			return
		}
		albumID = *req.Album
	}

	// One at a time, and not while a piece is being written.
	id := r.PathValue("id")
	lock, err := s.uploads.locker.NewLock(id)
	if err == nil {
		err = lock.Lock(r.Context(), func() {})
	}
	if err != nil {
		writeError(w, http.StatusConflict, "the upload is busy")
		return
	}
	defer lock.Unlock()

	upload, err := s.uploads.files.GetUpload(r.Context(), id)
	if errors.Is(err, tus.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	if err != nil {
		internalError(w, r, err)
		return
	}
	info, err := upload.GetInfo(r.Context())
	if err != nil {
		internalError(w, r, err)
		return
	}
	if info.Offset != info.Size {
		writeError(w, http.StatusConflict, "not all of the file has arrived")
		return
	}

	res, err := s.Ingest.ReceiveFile(r.Context(), user.ID, info.Storage["Path"], name, sum, takenAt)
	if res.MIME != "" {
		event.MediaType, event.SizeBytes = &res.MIME, &res.Size
	}
	// A file that will never be taken goes at once; after any other failure it waits for another try.
	rejected := errors.Is(err, ingest.ErrChecksum) || errors.Is(err, ingest.ErrUnsupported) || errors.Is(err, ingest.ErrTooLarge)
	if err == nil || rejected {
		if err := s.uploads.files.AsTerminatableUpload(upload).Terminate(r.Context()); err != nil {
			slog.Warn("remove a finished upload", "upload", id, "error", err)
		}
	}
	switch {
	case errors.Is(err, ingest.ErrChecksum):
		writeError(w, http.StatusConflict, err.Error())
	case err != nil:
		uploadError(w, r, err)
	default:
		s.answerReceived(w, r, res, albumID, &event)
	}
}
