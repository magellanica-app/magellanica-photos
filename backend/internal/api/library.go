package api

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"path"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/magellanica-app/magellanica-photos/backend/internal/library"
	"github.com/magellanica-app/magellanica-photos/backend/internal/store"
)

const (
	defaultLibraryInterval = 600
	maxLibraryInterval     = 7 * 24 * 3600
)

type libraryFolderJSON struct {
	ID           int64  `json:"id"`
	Path         string `json:"path"`
	OwnerID      int64  `json:"ownerId"`
	ScanInterval int32  `json:"scanInterval"`
	// Deleting a photo for good deletes its file here too.
	DeleteFiles bool            `json:"deleteFiles"`
	LastScanAt  *time.Time      `json:"lastScanAt"`
	LastError   *string         `json:"lastError"`
	LastResult  json.RawMessage `json:"lastResult"`
	// Photos are read from the folder; Missing are those whose file is away;
	// Duplicates are files skipped because the owner has them already.
	Photos     int64 `json:"photos"`
	Missing    int64 `json:"missing"`
	Duplicates int64 `json:"duplicates"`
	// Unsupported files are not photos or videos; Problems are files that could not be
	// read or that hold the content of another photo.
	Unsupported int64 `json:"unsupported"`
	Problems    int64 `json:"problems"`
}

func toLibraryFolderJSON(f store.LibraryFolder, sum store.SummarizeLibraryFoldersRow) libraryFolderJSON {
	return libraryFolderJSON{
		ID: f.ID, Path: f.Path, OwnerID: f.OwnerID, ScanInterval: f.ScanInterval, DeleteFiles: f.DeleteFilesSince != nil,
		LastScanAt: f.LastScanAt, LastError: f.LastError, LastResult: f.LastResult,
		Photos: sum.Photos, Missing: sum.Missing, Duplicates: sum.Duplicates,
		Unsupported: sum.Unsupported, Problems: sum.Problems,
	}
}

func (s *server) listLibraryFolders(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	folders, err := s.Queries.ListLibraryFolders(ctx)
	if err != nil {
		internalError(w, r, err)
		return
	}
	sums, err := s.Queries.SummarizeLibraryFolders(ctx)
	if err != nil {
		internalError(w, r, err)
		return
	}
	byFolder := map[int64]store.SummarizeLibraryFoldersRow{}
	for _, sum := range sums {
		byFolder[sum.FolderID] = sum
	}
	out := make([]libraryFolderJSON, len(folders))
	for i, f := range folders {
		out[i] = toLibraryFolderJSON(f, byFolder[f.ID])
	}
	writeJSON(w, http.StatusOK, out)
}

// listAvailableLibraryFolders lists the folders of the mount that no library folder covers yet.
func (s *server) listAvailableLibraryFolders(w http.ResponseWriter, r *http.Request) {
	all, err := s.Library.Folders()
	if err != nil {
		internalError(w, r, err)
		return
	}
	existing, err := s.Queries.ListLibraryFolders(r.Context())
	if err != nil {
		internalError(w, r, err)
		return
	}
	out := []string{}
	for _, p := range all {
		free := true
		for _, f := range existing {
			if f.Path == p || strings.HasPrefix(f.Path, p+"/") || strings.HasPrefix(p, f.Path+"/") {
				free = false
				break
			}
		}
		if free {
			out = append(out, p)
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func validLibraryInterval(seconds int32) bool {
	return seconds >= 60 && seconds <= maxLibraryInterval
}

func (s *server) createLibraryFolder(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Path         string `json:"path"`
		OwnerID      int64  `json:"ownerId"`
		ScanInterval int32  `json:"scanInterval"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	ctx := r.Context()
	folder := path.Clean(strings.Trim(req.Path, "/"))
	if req.Path == "" || folder == "." || folder == ".." || strings.HasPrefix(folder, "../") {
		writeError(w, http.StatusBadRequest, "choose a folder of the library folders mount")
		return
	}
	if req.ScanInterval == 0 {
		req.ScanInterval = defaultLibraryInterval
	}
	if !validLibraryInterval(req.ScanInterval) {
		writeError(w, http.StatusBadRequest, "the scan interval must be between a minute and a week")
		return
	}
	owner, err := s.Queries.GetUser(ctx, req.OwnerID)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && owner.Disabled) {
		writeError(w, http.StatusBadRequest, "no such active user")
		return
	}
	if err != nil {
		internalError(w, r, err)
		return
	}
	switch err := s.Library.CheckPath(ctx, folder); {
	case errors.Is(err, library.ErrFolderMissing):
		writeError(w, http.StatusBadRequest, "no such folder in the library folders mount")
		return
	case errors.Is(err, library.ErrOverlap):
		writeError(w, http.StatusConflict, err.Error())
		return
	case err != nil:
		internalError(w, r, err)
		return
	}

	created, err := s.Queries.CreateLibraryFolder(ctx, store.CreateLibraryFolderParams{Path: folder, OwnerID: req.OwnerID, ScanInterval: req.ScanInterval})
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		writeError(w, http.StatusConflict, library.ErrOverlap.Error())
		return
	}
	if err != nil {
		internalError(w, r, err)
		return
	}
	if err := s.Library.Queue(ctx, created.ID); err != nil {
		internalError(w, r, err)
		return
	}
	s.note(r, currentUser(r).ID, "folder_add", created.ID, created.Path)
	writeJSON(w, http.StatusCreated, toLibraryFolderJSON(created, store.SummarizeLibraryFoldersRow{}))
}

func (s *server) updateLibraryFolder(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var req struct {
		ScanInterval *int32 `json:"scanInterval"`
		DeleteFiles  *bool  `json:"deleteFiles"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	if req.ScanInterval == nil && req.DeleteFiles == nil {
		writeError(w, http.StatusBadRequest, "nothing to change")
		return
	}
	if req.ScanInterval != nil && !validLibraryInterval(*req.ScanInterval) {
		writeError(w, http.StatusBadRequest, "the scan interval must be between a minute and a week")
		return
	}
	ctx := r.Context()
	folder, err := s.Queries.GetLibraryFolder(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	if err != nil {
		internalError(w, r, err)
		return
	}
	if req.DeleteFiles != nil && *req.DeleteFiles {
		if err := s.Library.CheckWritable(folder); err != nil {
			slog.Warn("library folder", "folder", folder.Path, "error", err)
			writeError(w, http.StatusConflict, library.ErrNotWritable.Error())
			return
		}
	}
	err = pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		if req.ScanInterval != nil {
			if folder, err = q.SetLibraryFolderInterval(ctx, store.SetLibraryFolderIntervalParams{ID: id, ScanInterval: *req.ScanInterval}); err != nil {
				return err
			}
		}
		if req.DeleteFiles != nil {
			folder, err = q.SetLibraryFolderDeleteFiles(ctx, store.SetLibraryFolderDeleteFilesParams{ID: id, DeleteFiles: *req.DeleteFiles})
		}
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	if err != nil {
		internalError(w, r, err)
		return
	}
	s.note(r, currentUser(r).ID, "folder_change", id, folder.Path)
	writeJSON(w, http.StatusOK, toLibraryFolderJSON(folder, store.SummarizeLibraryFoldersRow{}))
}

func (s *server) scanLibraryFolder(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	folder, err := s.Queries.GetLibraryFolder(r.Context(), id)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	if err != nil {
		internalError(w, r, err)
		return
	}
	owner, err := s.Queries.GetUser(r.Context(), folder.OwnerID)
	if err != nil {
		internalError(w, r, err)
		return
	}
	if owner.Disabled {
		writeError(w, http.StatusConflict, "the owner of this folder is disabled")
		return
	}
	// A folder that waits for a scan or is being scanned is not queued again.
	if err := s.Library.Queue(r.Context(), id); err != nil {
		internalError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusAccepted)
}

// deleteLibraryFolder stops reading a folder. Its photos would keep pointing into a folder no scan
// looks at, so they leave the application too, but only when the request says so. The files stay.
func (s *server) deleteLibraryFolder(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	folder, err := s.Queries.GetLibraryFolder(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "not found")
		return
	} else if err != nil {
		internalError(w, r, err)
		return
	}
	if r.URL.Query().Get("photos") != "forget" {
		n, err := s.Queries.CountLibraryFolderPhotos(ctx, id)
		if err != nil {
			internalError(w, r, err)
			return
		}
		if n > 0 {
			writeError(w, http.StatusConflict, "the folder still has photos; delete them first")
			return
		}
	}
	// A large folder can outlast the page that asked.
	err = s.Library.Remove(context.WithoutCancel(ctx), folder)
	if errors.Is(err, library.ErrRunning) {
		writeError(w, http.StatusConflict, "this folder is being scanned")
		return
	}
	if err != nil {
		internalError(w, r, err)
		return
	}
	s.note(r, currentUser(r).ID, "folder_remove", id, folder.Path)
	w.WriteHeader(http.StatusNoContent)
}

const maxLibraryFiles = 500

type libraryFileJSON struct {
	Path string `json:"path"`
	// What the scan made of the file: source, duplicate, unsupported or failed; sidecar for an XMP
	// file and waiting for one left to a later scan.
	State string `json:"state"`
	// conflict or failed for a file that needs a look; null otherwise.
	Problem *string `json:"problem"`
	Detail  *string `json:"detail"`
	// The photo the file is or repeats, if any, and whether it was deleted permanently.
	PhotoID *int64 `json:"photoId"`
	Purged  bool   `json:"purged"`
	// What was done with the file last, and when; only in the list of the latest.
	Event *string    `json:"event"`
	At    *time.Time `json:"at"`
}

// listLatestLibraryFiles answers with what the scans did last, newest first. The files the last scan
// left to a later one come first: only its result knows them.
func (s *server) listLatestLibraryFiles(w http.ResponseWriter, r *http.Request, folder store.LibraryFolder) {
	rows, err := s.Queries.ListLatestLibraryFiles(r.Context(), store.ListLatestLibraryFilesParams{FolderID: folder.ID, MaxRows: maxLibraryFiles})
	if err != nil {
		internalError(w, r, err)
		return
	}
	out := []libraryFileJSON{}
	var last library.Result
	if len(folder.LastResult) > 0 {
		if err := json.Unmarshal(folder.LastResult, &last); err != nil {
			internalError(w, r, err)
			return
		}
	}
	for _, path := range last.WaitingPaths {
		out = append(out, libraryFileJSON{Path: path, State: "waiting", Event: new("waiting"), At: folder.LastScanAt})
	}
	for _, f := range rows {
		out = append(out, libraryFileJSON{Path: f.Path, State: f.State, Problem: f.Problem, Detail: f.Detail, PhotoID: f.PhotoID, Purged: f.Purged, Event: &f.Event, At: &f.At})
	}
	writeJSON(w, http.StatusOK, out[:min(len(out), maxLibraryFiles)])
}

// listLibraryFiles lists the files of a folder that the page's tabs show: problems, duplicates
// the scan skipped, and files that are not supported.
func (s *server) listLibraryFiles(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	kind := r.URL.Query().Get("kind")
	if kind != "latest" && kind != "problems" && kind != "duplicates" && kind != "unsupported" {
		writeError(w, http.StatusBadRequest, "kind must be latest, problems, duplicates or unsupported")
		return
	}
	ctx := r.Context()
	folder, err := s.Queries.GetLibraryFolder(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	if err != nil {
		internalError(w, r, err)
		return
	}
	if kind == "latest" {
		s.listLatestLibraryFiles(w, r, folder)
		return
	}
	rows, err := s.Queries.ListLibraryFiles(ctx, store.ListLibraryFilesParams{FolderID: id, Kind: kind, MaxRows: maxLibraryFiles})
	if err != nil {
		internalError(w, r, err)
		return
	}
	out := make([]libraryFileJSON, len(rows))
	for i, f := range rows {
		out[i] = libraryFileJSON{Path: f.Path, State: f.State, Problem: f.Problem, Detail: f.Detail, PhotoID: f.PhotoID, Purged: f.Purged}
	}
	writeJSON(w, http.StatusOK, out)
}
