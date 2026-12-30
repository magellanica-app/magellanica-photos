package api

import (
	"errors"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/magellanica-app/magellanica-photos/backend/internal/store"
)

const maxAlbumName = 200

type albumJSON struct {
	ID         int64  `json:"id"`
	OwnerID    int64  `json:"ownerId"`
	Name       string `json:"name"`
	Shared     bool   `json:"shared"`
	PhotoCount int64  `json:"photoCount"`
	// CoverPhotoID is the photo shown as the cover, chosen or automatic.
	CoverPhotoID *int64 `json:"coverPhotoId"`
	// CoverVersion is the version of the cover's preview, or 0 without a cover.
	CoverVersion int32     `json:"coverVersion"`
	CoverChosen  bool      `json:"coverChosen"`
	CreatedAt    time.Time `json:"createdAt"`
	// CanAdd says whether the current user can add photos, Collaborative
	// whether others than the owner can or have, and PublicLink, told to those
	// whose photos it shows or may show, whether a public link works.
	CanAdd        bool `json:"canAdd"`
	Collaborative bool `json:"collaborative"`
	PublicLink    bool `json:"publicLink"`
}

func toAlbumJSON(a store.ListAlbumsRow) albumJSON {
	out := albumJSON{
		ID:         a.ID,
		OwnerID:    a.OwnerID,
		Name:       a.Name,
		Shared:     a.Shared,
		PhotoCount: a.PhotoCount,
		// A chosen cover that left the album or went to the trash no longer applies.
		CoverChosen: a.ChosenCoverID != nil && *a.ChosenCoverID == a.CoverID,
		CreatedAt:   a.CreatedAt,

		CanAdd:        a.CanAdd,
		Collaborative: a.Collaborative,
		PublicLink:    a.PublicLink,
	}
	if a.CoverID != 0 {
		out.CoverPhotoID = &a.CoverID
		out.CoverVersion = a.CoverVersion
	}
	return out
}

func (s *server) listAlbums(w http.ResponseWriter, r *http.Request) {
	albums, err := s.Queries.ListAlbums(r.Context(), store.ListAlbumsParams{OwnerID: currentUser(r).ID, OwnOnly: fromDevice(r)})
	if err != nil {
		internalError(w, r, err)
		return
	}
	out := make([]albumJSON, len(albums))
	for i, a := range albums {
		out[i] = toAlbumJSON(a)
	}
	writeJSON(w, http.StatusOK, out)
}

// ownAlbum answers 404 for albums of other users, so that a response does not
// reveal which albums exist.
func (s *server) ownAlbum(w http.ResponseWriter, r *http.Request, id int64) (store.ListAlbumsRow, bool) {
	albums, err := s.Queries.ListAlbums(r.Context(), store.ListAlbumsParams{OwnerID: currentUser(r).ID, ID: &id, OwnOnly: fromDevice(r)})
	if err != nil {
		internalError(w, r, err)
		return store.ListAlbumsRow{}, false
	}
	if len(albums) == 0 {
		writeError(w, http.StatusNotFound, "not found")
		return store.ListAlbumsRow{}, false
	}
	return albums[0], true
}

// memberAlbum is an album the user sees as its owner or through sharing: an
// administrator's view of all albums gives no way to put photos into them.
// It answers 404 for any other, and, with adding, for one the user cannot add to.
func (s *server) memberAlbum(w http.ResponseWriter, r *http.Request, id int64, adding bool) (store.GetVisibleAlbumRow, bool) {
	album, err := s.Queries.GetVisibleAlbum(r.Context(), store.GetVisibleAlbumParams{ID: id, ViewerID: currentUser(r).ID})
	if errors.Is(err, pgx.ErrNoRows) || err == nil && (adding && !album.CanAdd || fromDevice(r) && album.OwnerID != currentUser(r).ID) {
		writeError(w, http.StatusNotFound, "not found")
		return album, false
	}
	if err != nil {
		internalError(w, r, err)
		return album, false
	}
	return album, true
}

// visibleAlbum answers 404 for albums the user may not see.
func (s *server) visibleAlbum(w http.ResponseWriter, r *http.Request, id int64) (store.ListAlbumsRow, bool) {
	user := currentUser(r)
	if fromDevice(r) {
		return s.ownAlbum(w, r, id)
	}
	album, err := s.Queries.GetVisibleAlbum(r.Context(), store.GetVisibleAlbumParams{
		ID:            id,
		ViewerID:      user.ID,
		ViewerIsAdmin: isAdmin(user),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "not found")
		return store.ListAlbumsRow{}, false
	}
	if err != nil {
		internalError(w, r, err)
		return store.ListAlbumsRow{}, false
	}
	return store.ListAlbumsRow(album), true
}

func (s *server) writeAlbum(w http.ResponseWriter, r *http.Request, id int64, status int) {
	if album, ok := s.ownAlbum(w, r, id); ok {
		writeJSON(w, status, toAlbumJSON(album))
	}
}

func (s *server) getAlbum(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if album, ok := s.visibleAlbum(w, r, id); ok {
		writeJSON(w, http.StatusOK, toAlbumJSON(album))
	}
}

func (s *server) createAlbum(w http.ResponseWriter, r *http.Request) {
	if !matchUploadOwner(w, r) {
		return
	}
	name, ok := readName(w, r, maxAlbumName)
	if !ok {
		return
	}
	id, err := s.Queries.CreateAlbum(r.Context(), store.CreateAlbumParams{OwnerID: currentUser(r).ID, Name: name})
	if err != nil {
		internalError(w, r, err)
		return
	}
	s.writeAlbum(w, r, id, http.StatusCreated)
}

func (s *server) renameAlbum(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	name, ok := readName(w, r, maxAlbumName)
	if !ok {
		return
	}
	rows, err := s.Queries.RenameAlbum(r.Context(), store.RenameAlbumParams{ID: id, OwnerID: currentUser(r).ID, Name: name})
	if !changed(w, r, rows, err) {
		return
	}
	s.writeAlbum(w, r, id, http.StatusOK)
}

// deleteAlbum keeps the album's photos.
func (s *server) deleteAlbum(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	rows, err := s.Queries.DeleteAlbum(r.Context(), store.DeleteAlbumParams{ID: id, OwnerID: currentUser(r).ID})
	if changed(w, r, rows, err) {
		w.WriteHeader(http.StatusNoContent)
	}
}

func (s *server) setAlbumCover(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var req struct {
		PhotoID *int64 `json:"photoId"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	owner := currentUser(r).ID
	var rows int64
	var err error
	if req.PhotoID == nil {
		rows, err = s.Queries.ClearAlbumCover(r.Context(), store.ClearAlbumCoverParams{ID: id, OwnerID: owner})
	} else {
		rows, err = s.Queries.SetAlbumCover(r.Context(), store.SetAlbumCoverParams{ID: id, OwnerID: owner, PhotoID: req.PhotoID})
	}
	if !changed(w, r, rows, err) {
		return
	}
	s.writeAlbum(w, r, id, http.StatusOK)
}

func (s *server) addAlbumPhotos(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	ids, ok := readIDs(w, r)
	if !ok {
		return
	}
	if _, ok := s.memberAlbum(w, r, id, true); !ok {
		return
	}
	err := s.Queries.AddPhotosToAlbum(r.Context(), store.AddPhotosToAlbumParams{AlbumID: id, UserID: currentUser(r).ID, Ids: ids})
	if err != nil {
		internalError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) removeAlbumPhotos(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	ids, ok := readIDs(w, r)
	if !ok {
		return
	}
	album, ok := s.memberAlbum(w, r, id, false)
	if !ok {
		return
	}
	removed, err := s.Queries.RemovePhotosFromAlbum(r.Context(), store.RemovePhotosFromAlbumParams{AlbumID: id, UserID: currentUser(r).ID, Ids: ids})
	if err != nil {
		internalError(w, r, err)
		return
	}
	// A user who may only look has nothing to take out.
	if removed == 0 && !album.CanAdd {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// changed reports whether an update found its row, and answers the request if not.
func changed(w http.ResponseWriter, r *http.Request, rows int64, err error) bool {
	if err != nil {
		internalError(w, r, err)
		return false
	}
	if rows == 0 {
		writeError(w, http.StatusNotFound, "not found")
		return false
	}
	return true
}

type albumRefJSON struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

// getPhotoAlbums lists the albums that hold a photo of the current user, among those the user sees. Of another user's photo it tells nothing, so the list is empty.
func (s *server) getPhotoAlbums(w http.ResponseWriter, r *http.Request) {
	photo, ok := s.visiblePhoto(w, r)
	if !ok {
		return
	}
	albums, err := s.Queries.ListPhotoAlbums(r.Context(), store.ListPhotoAlbumsParams{PhotoID: photo.ID, UserID: currentUser(r).ID})
	if err != nil {
		internalError(w, r, err)
		return
	}
	out := make([]albumRefJSON, len(albums))
	for i, a := range albums {
		out[i] = albumRefJSON{ID: a.ID, Name: a.Name}
	}
	writeJSON(w, http.StatusOK, out)
}
