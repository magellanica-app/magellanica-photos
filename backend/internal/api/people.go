package api

import (
	"context"
	"errors"
	"math"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/magellanica-app/magellanica-photos/backend/internal/ml"
	"github.com/magellanica-app/magellanica-photos/backend/internal/parse"
	"github.com/magellanica-app/magellanica-photos/backend/internal/storage"
)

type personItem struct {
	Face    int64     `json:"face"`
	ID      int64     `json:"id"`
	Name    string    `json:"name"`
	Photo   int64     `json:"photo"`
	Version int32     `json:"version"`
	Box     []float32 `json:"box"`
	// PhotoCount is the number of photos of a group, 0 in a list of faces.
	PhotoCount int64 `json:"photoCount"`
}

// maxPersonPhotos is the most photos one correction takes. A selection goes in
// one request, so that moving it to a new person makes one group.
const maxPersonPhotos = 10000

func (s *server) listPeople(w http.ResponseWriter, r *http.Request) {
	var person, after int64
	for key, target := range map[string]*int64{"person": &person, "after": &after} {
		if raw := r.URL.Query().Get(key); raw != "" {
			n, err := strconv.ParseInt(raw, 10, 64)
			if err != nil || n < 0 {
				writeError(w, 400, "invalid id")
				return
			}
			*target = n
		}
	}
	ctx := r.Context()
	const groups = `SELECT DISTINCT ON (g.id) f.id,g.id,g.name,f.photo_id,p.preview_version,f.box,c.photos
 FROM people g JOIN visible_photo_faces f ON f.person_id=g.id AND f.owner_id=g.owner_id
 JOIN photos p ON p.id=f.photo_id
 JOIN (SELECT person_id,count(DISTINCT photo_id) AS photos FROM visible_photo_faces WHERE owner_id=$1 GROUP BY person_id) c ON c.person_id=g.id
 WHERE g.owner_id=$1 AND g.id>$2 ORDER BY g.id,f.id LIMIT 100`
	const members = `SELECT f.id,f.id,g.name,p.id,p.preview_version,f.box,0::bigint FROM visible_photo_faces f
 JOIN people g ON g.id=f.person_id AND g.owner_id=f.owner_id JOIN photos p ON p.id=f.photo_id
 WHERE f.owner_id=$1 AND f.id>$2 AND g.id=$3 ORDER BY f.id LIMIT 100`
	args := []any{currentUser(r).ID, after}
	query := groups
	if person != 0 {
		query = members
		args = append(args, person)
	}
	rows, err := s.Pool.Query(ctx, query, args...)
	if err != nil {
		internalError(w, r, err)
		return
	}
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[personItem])
	if err != nil {
		internalError(w, r, err)
		return
	}
	if items == nil {
		items = []personItem{}
	}
	w.Header().Set("Cache-Control", "private, no-store")
	writeJSON(w, 200, items)
}

func (s *server) editPeople(w http.ResponseWriter, r *http.Request) {
	var edit struct {
		Action string
		Person int64
		Face   int64
		Target int64
		Name   string
		// Photos moves or ignores the person's faces on these photos, in place of one Face.
		Photos []int64
	}
	if !readJSON(w, r, &edit) {
		return
	}
	edit.Name = strings.TrimSpace(edit.Name)
	if edit.Person <= 0 || len(edit.Name) > 256 || edit.Target < 0 || len(edit.Photos) > maxPersonPhotos || (edit.Face != 0 && len(edit.Photos) > 0) {
		writeError(w, 400, "invalid person")
		return
	}
	ctx := r.Context()
	owner := currentUser(r).ID
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock($1)", owner); err != nil {
			return err
		}
		var id int64
		for _, group := range []int64{edit.Person, edit.Target} {
			if group == 0 {
				continue
			}
			if err := tx.QueryRow(ctx, "SELECT id FROM people WHERE id=$1 AND owner_id=$2 FOR UPDATE", group, owner).Scan(&id); err != nil {
				return err
			}
		}
		switch edit.Action {
		case "rename":
			_, err := tx.Exec(ctx, "UPDATE people SET name=$1 WHERE id=$2", edit.Name, edit.Person)
			return err
		case "merge":
			if edit.Target == 0 || edit.Target == edit.Person {
				return errPeopleEdit
			}
			// The owner has confirmed both groups, so regrouping keeps them.
			_, err := tx.Exec(ctx, "UPDATE photo_faces SET person_id=$1, manual=true WHERE person_id IN ($1,$2)", edit.Target, edit.Person)
			if err != nil {
				return err
			}
			_, err = tx.Exec(ctx, "DELETE FROM people WHERE id=$1", edit.Person)
			return err
		case "move", "ignore":
			if edit.Action == "move" && edit.Target == edit.Person {
				return errPeopleEdit
			}
			var target any
			if edit.Action == "move" {
				if edit.Target == 0 {
					if err := tx.QueryRow(ctx, "INSERT INTO people(owner_id) VALUES($1) RETURNING id", owner).Scan(&edit.Target); err != nil {
						return err
					}
				}
				target = edit.Target
			}
			if len(edit.Photos) > 0 {
				tag, err := tx.Exec(ctx, `UPDATE photo_faces f SET person_id=$1, manual=true WHERE f.person_id=$2 AND f.photo_id=ANY($3) AND EXISTS(SELECT FROM visible_photo_faces v WHERE v.id=f.id AND v.owner_id=$4)`, target, edit.Person, edit.Photos, owner)
				if err == nil && tag.RowsAffected() == 0 {
					return pgx.ErrNoRows
				}
				return err
			}
			return tx.QueryRow(ctx, `UPDATE photo_faces SET person_id=$1, manual=true WHERE id=$2 AND person_id=$3 AND EXISTS(SELECT FROM visible_photo_faces WHERE id=$2 AND owner_id=$4) RETURNING id`, target, edit.Face, edit.Person, owner).Scan(&id)
		default:
			return errPeopleEdit
		}
	})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		writeError(w, 404, "person or face not found")
	case errors.Is(err, errPeopleEdit):
		writeError(w, 400, "invalid operation")
	case err != nil:
		internalError(w, r, err)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

var errPeopleEdit = errors.New("invalid people edit")

// maxFaceAlbums is the most albums a choice of where to find faces takes.
const maxFaceAlbums = 10000

type faceScopeJSON struct {
	AlbumsOnly bool    `json:"albumsOnly"`
	Albums     []int64 `json:"albums"`
}

func (s *server) getFaceScope(w http.ResponseWriter, r *http.Request) {
	var scope faceScopeJSON
	err := s.Pool.QueryRow(r.Context(), `SELECT u.faces_in_albums_only,
 ARRAY(SELECT a.id FROM albums a WHERE a.owner_id=u.id AND a.find_faces ORDER BY a.id) FROM users u WHERE u.id=$1`,
		currentUser(r).ID).Scan(&scope.AlbumsOnly, &scope.Albums)
	if err != nil {
		internalError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	writeJSON(w, http.StatusOK, scope)
}

// updateFaceScope saves where the user wants faces. The albums are kept while
// faces are found everywhere, for the next time.
func (s *server) updateFaceScope(w http.ResponseWriter, r *http.Request) {
	var scope faceScopeJSON
	if !readJSON(w, r, &scope) {
		return
	}
	slices.Sort(scope.Albums)
	scope.Albums = slices.Compact(scope.Albums)
	if scope.Albums == nil {
		scope.Albums = []int64{}
	}
	if len(scope.Albums) > maxFaceAlbums {
		writeError(w, http.StatusBadRequest, "too many albums")
		return
	}
	ctx := r.Context()
	owner := currentUser(r).ID
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		// A scan saves its faces under the same lock.
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock($1)", owner); err != nil {
			return err
		}
		var found int
		if err := tx.QueryRow(ctx, "SELECT count(*) FROM albums WHERE owner_id=$1 AND id=ANY($2)", owner, scope.Albums).Scan(&found); err != nil {
			return err
		}
		if found != len(scope.Albums) {
			return pgx.ErrNoRows
		}
		if _, err := tx.Exec(ctx, "UPDATE albums SET find_faces=(id=ANY($2)) WHERE owner_id=$1 AND find_faces<>(id=ANY($2))", owner, scope.Albums); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, "UPDATE users SET faces_in_albums_only=$2 WHERE id=$1", owner, scope.AlbumsOnly)
		return err
	})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		writeError(w, http.StatusNotFound, "album not found")
	case err != nil:
		internalError(w, r, err)
	default:
		writeJSON(w, http.StatusOK, scope)
	}
}

func (s *server) faceThumbnail(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, 400, "invalid face id")
		return
	}
	var photo int64
	var format string
	var box []float32
	err = s.Pool.QueryRow(r.Context(), `SELECT f.photo_id,p.preview_format,f.box FROM visible_photo_faces f
 JOIN photos p ON p.id=f.photo_id WHERE f.id=$1 AND f.owner_id=$2 AND f.person_id IS NOT NULL`, id, currentUser(r).ID).Scan(&photo, &format, &box)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, 404, "face not found")
		return
	}
	if err != nil {
		internalError(w, r, err)
		return
	}
	viewer, err := os.ReadFile(s.Layout.Preview(photo, storage.PreviewViewer, format))
	if err != nil {
		internalError(w, r, err)
		return
	}
	data, err := s.Parser.FaceThumbnail(r.Context(), viewer, box)
	if errors.Is(err, parse.ErrNoReplica) {
		writeError(w, http.StatusServiceUnavailable, "the media service is busy")
		return
	}
	if err != nil {
		internalError(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Cache-Control", "private, no-store")
	w.Write(data)
}

type faceSettingsJSON struct {
	RetryMinScore float64 `json:"retryMinScore"`
	// RetryFloor is the least score the ML service reports for faces found
	// by its contrast retry, null when unknown or the retry is off.
	RetryFloor *float64 `json:"retryFloor"`
}

func (s *server) faceSettings(ctx context.Context) (faceSettingsJSON, error) {
	score, err := ml.RetryMinScore(ctx, s.Pool)
	settings := faceSettingsJSON{RetryMinScore: math.Round(score*100) / 100}
	if s.ML != nil && s.ML.Monitor != nil {
		settings.RetryFloor = s.ML.Monitor.RetryFloor()
	}
	return settings, err
}

func (s *server) getFaceSettings(w http.ResponseWriter, r *http.Request) {
	settings, err := s.faceSettings(r.Context())
	if err != nil {
		internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, settings)
}

// updateFaceSettings saves the setting and regroups every owner's faces, so
// that faces it leaves out or brings back move at once.
func (s *server) updateFaceSettings(w http.ResponseWriter, r *http.Request) {
	var req struct {
		RetryMinScore float64 `json:"retryMinScore"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	if req.RetryMinScore <= 0 || req.RetryMinScore >= 1 {
		writeError(w, http.StatusBadRequest, "retryMinScore must be between 0 and 1")
		return
	}
	if _, err := s.Pool.Exec(r.Context(), "UPDATE system_settings SET face_retry_min_score=$1", req.RetryMinScore); err != nil {
		internalError(w, r, err)
		return
	}
	if s.ML != nil && s.ML.Jobs != nil {
		if err := ml.RegroupAll(r.Context(), s.Pool, s.ML.Jobs); err != nil {
			internalError(w, r, err)
			return
		}
	}
	s.getFaceSettings(w, r)
}
