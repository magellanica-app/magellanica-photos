package api

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/magellanica-app/magellanica-photos/backend/internal/auth"
	"github.com/magellanica-app/magellanica-photos/backend/internal/edits"
	"github.com/magellanica-app/magellanica-photos/backend/internal/store"
)

const (
	maxLightroomTokens   = 20
	maxLightroomCatalogs = 20
	maxCatalogNameLen    = 255
	maxLightroomPage     = 2000
	maxLightroomPhotos   = 500
)

type lightroomTokenKey struct{}

// lightroom serves a route of the Lightroom plugin, by its own kind of token alone. The token
// opens nothing else, and unlike a phone's it does not expire: a catalog may stay closed for months.
func (s *server) lightroom(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !ok || token == "" {
			writeError(w, http.StatusUnauthorized, "not logged in")
			return
		}
		row, err := s.Queries.GetLightroomUser(r.Context(), auth.HashSessionToken(token))
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, http.StatusUnauthorized, "not logged in")
			return
		}
		if err != nil {
			internalError(w, r, err)
			return
		}
		if row.LastUsedAt == nil || time.Since(*row.LastUsedAt) > deviceTouchPeriod {
			if err := s.Queries.TouchAppPassword(r.Context(), row.TokenID); err != nil {
				slog.Warn("record token use", "error", err)
			}
		}
		ctx := context.WithValue(r.Context(), userKey{}, row.User)
		next(w, r.WithContext(context.WithValue(ctx, lightroomTokenKey{}, row.TokenID)))
	}
}

type lightroomFolderJSON struct {
	ID   int64  `json:"id"`
	Path string `json:"path"`
}

// lightroomAccount names an account of this server, the same at every address of the server.
func lightroomAccount(server pgtype.UUID, user int64) string {
	sum := sha256.Sum256([]byte(server.String() + ":" + strconv.FormatInt(user, 10)))
	return hex.EncodeToString(sum[:16])
}

type lightroomEditsJSON struct {
	// Account tells the plugin whose numbers these are: with another one it starts from zero.
	Account string `json:"account"`
	// Reset means the server's numbers are behind the one asked for, as after a restore from a
	// dump: the plugin has to start again from zero.
	Reset bool `json:"reset"`
	// Last is the number to ask from next time, once these edits are applied.
	Last    int64                 `json:"last"`
	More    bool                  `json:"more"`
	Folders []lightroomFolderJSON `json:"folders"`
	Photos  []edits.Photo         `json:"photos"`
}

// listLightroomEdits gives the outcome of the edits after a number. With photos it gives only
// those of the photos named, which the plugin did not find at their paths the last time.
func (s *server) listLightroomEdits(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	after, err := strconv.ParseInt(query.Get("after"), 10, 64)
	if err != nil || after < 0 {
		writeError(w, http.StatusBadRequest, "after must be a number, zero or more")
		return
	}
	limit := maxLightroomPage
	if value := query.Get("limit"); value != "" {
		if limit, err = strconv.Atoi(value); err != nil || limit < 1 || limit > maxLightroomPage {
			writeError(w, http.StatusBadRequest, "limit must be 1 to 2000")
			return
		}
	}
	photos := []int64{}
	if value := query.Get("photos"); value != "" {
		for id := range strings.SplitSeq(value, ",") {
			photo, err := strconv.ParseInt(id, 10, 64)
			if err != nil || len(photos) == maxLightroomPhotos {
				writeError(w, http.StatusBadRequest, "photos must be up to 500 numbers")
				return
			}
			photos = append(photos, photo)
		}
	}

	ctx, owner := r.Context(), currentUser(r).ID
	out := lightroomEditsJSON{Last: after, Folders: []lightroomFolderJSON{}, Photos: []edits.Photo{}}
	server, err := s.Queries.GetServerIdentity(ctx)
	if err != nil {
		internalError(w, r, err)
		return
	}
	out.Account = lightroomAccount(server, owner)
	folders, err := s.Queries.ListOwnLibraryFolders(ctx, owner)
	if err != nil {
		internalError(w, r, err)
		return
	}
	for _, folder := range folders {
		out.Folders = append(out.Folders, lightroomFolderJSON{folder.ID, folder.Path})
	}
	highest, err := s.Queries.LastFolderEditID(ctx)
	if err != nil {
		internalError(w, r, err)
		return
	}
	if after > highest {
		out.Reset, out.Last = true, 0
		writeJSON(w, http.StatusOK, out)
		return
	}
	rows, err := s.Queries.ListFolderEdits(ctx, store.ListFolderEditsParams{OwnerID: owner, After: after, PhotoIds: photos, MaxRows: int32(limit)})
	if err != nil {
		internalError(w, r, err)
		return
	}
	if len(rows) > 0 {
		out.Last = rows[len(rows)-1].ID
	}
	out.More = len(rows) == limit
	out.Photos = edits.Outcome(rows)
	writeJSON(w, http.StatusOK, out)
}

// saveLightroomCatalog notes how far a catalog has come, for the profile page.
func (s *server) saveLightroomCatalog(w http.ResponseWriter, r *http.Request) {
	var catalog pgtype.UUID
	if err := catalog.Scan(r.PathValue("catalog")); err != nil {
		writeError(w, http.StatusBadRequest, "the catalog must be a UUID")
		return
	}
	var req struct {
		Name string `json:"name"`
		Last int64  `json:"last"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" || utf8.RuneCountInString(name) > maxCatalogNameLen || strings.ContainsFunc(name, unicode.IsControl) || req.Last < 0 {
		writeError(w, http.StatusBadRequest, "a catalog has a name of 1 to 255 characters and a number, zero or more")
		return
	}
	ctx := r.Context()
	token, _ := ctx.Value(lightroomTokenKey{}).(int64)
	others, err := s.Queries.CountLightroomCatalogs(ctx, store.CountLightroomCatalogsParams{TokenID: token, Catalog: catalog})
	if err != nil {
		internalError(w, r, err)
		return
	}
	if others >= maxLightroomCatalogs {
		writeError(w, http.StatusConflict, "a token can be used by at most 20 catalogs")
		return
	}
	err = s.Queries.SaveLightroomCatalog(ctx, store.SaveLightroomCatalogParams{TokenID: token, Catalog: catalog, Name: name, LastEdit: req.Last})
	if err == nil {
		err = s.Queries.SaveLightroomTaken(ctx, store.SaveLightroomTakenParams{OwnerID: currentUser(r).ID, LastEdit: req.Last})
	}
	if err != nil {
		internalError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type lightroomCatalogJSON struct {
	Name   string    `json:"name"`
	SeenAt time.Time `json:"seenAt"`
	// Waiting is the number of photos whose edits the catalog has not taken yet.
	Waiting int64 `json:"waiting"`
}

type lightroomTokenJSON struct {
	ID         int64                  `json:"id"`
	Name       string                 `json:"name"`
	CreatedAt  time.Time              `json:"createdAt"`
	LastUsedAt *time.Time             `json:"lastUsedAt"`
	Catalogs   []lightroomCatalogJSON `json:"catalogs"`
}

func toLightroomTokenJSON(p store.AppPassword) lightroomTokenJSON {
	return lightroomTokenJSON{ID: p.ID, Name: p.Name, CreatedAt: p.CreatedAt, LastUsedAt: p.LastUsedAt, Catalogs: []lightroomCatalogJSON{}}
}

func (s *server) listLightroomTokens(w http.ResponseWriter, r *http.Request) {
	user := currentUser(r).ID
	tokens, err := s.Queries.ListLightroomTokens(r.Context(), user)
	if err != nil {
		internalError(w, r, err)
		return
	}
	catalogs, err := s.Queries.ListLightroomCatalogs(r.Context(), user)
	if err != nil {
		internalError(w, r, err)
		return
	}
	out := make([]lightroomTokenJSON, len(tokens))
	for i, token := range tokens {
		out[i] = toLightroomTokenJSON(token)
		for _, c := range catalogs {
			if c.TokenID == token.ID {
				out[i].Catalogs = append(out[i].Catalogs, lightroomCatalogJSON{c.Name, c.SeenAt, c.Waiting})
			}
		}
	}
	writeJSON(w, http.StatusOK, out)
}

// createLightroomToken returns the token itself only here: the server keeps only its hash. Over the
// application's own HTTPS it also names the server's key, by which the plugin knows the server when
// the system does not trust the certificate. Behind a proxy the plugin sees another certificate.
func (s *server) createLightroomToken(w http.ResponseWriter, r *http.Request) {
	if s.refuseInDemo(w, "the Lightroom plugin") {
		return
	}
	name, ok := readName(w, r, maxAppPasswordNameLen)
	if !ok {
		return
	}
	ctx, user := r.Context(), currentUser(r).ID
	has, err := s.Queries.HasLibraryFolder(ctx, user)
	if err != nil {
		internalError(w, r, err)
		return
	}
	if !has {
		writeError(w, http.StatusConflict, "you have no library folder")
		return
	}
	tokens, err := s.Queries.ListLightroomTokens(ctx, user)
	if err != nil {
		internalError(w, r, err)
		return
	}
	if len(tokens) >= maxLightroomTokens {
		writeError(w, http.StatusConflict, "a user can have at most 20 Lightroom tokens")
		return
	}
	token, hash, err := auth.NewSessionToken()
	if err != nil {
		internalError(w, r, err)
		return
	}
	created, err := s.Queries.CreateLightroomToken(ctx, store.CreateLightroomTokenParams{UserID: user, Name: name, TokenHash: hash})
	if err != nil {
		internalError(w, r, err)
		return
	}
	serverKey := ""
	if r.TLS != nil && s.KeyPin != nil {
		serverKey = s.KeyPin()
	}
	writeJSON(w, http.StatusCreated, struct {
		lightroomTokenJSON
		Token     string `json:"token"`
		ServerKey string `json:"serverKey,omitempty"`
	}{toLightroomTokenJSON(created), token, serverKey})
}

func (s *server) deleteLightroomToken(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	rows, err := s.Queries.DeleteLightroomToken(r.Context(), store.DeleteLightroomTokenParams{ID: id, UserID: currentUser(r).ID})
	if changed(w, r, rows, err) {
		w.WriteHeader(http.StatusNoContent)
	}
}

type lightroomExistingJSON struct {
	Photos int `json:"photos"`
}

// countLightroomExisting tells for how many photos recordLightroomExisting has something to do.
func (s *server) countLightroomExisting(w http.ResponseWriter, r *http.Request) {
	photos, err := edits.CountExisting(r.Context(), s.Queries, currentUser(r).ID)
	if err != nil {
		internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, lightroomExistingJSON{photos})
}

// recordLightroomExisting gives the plugin the tags and descriptions from before edits were recorded.
func (s *server) recordLightroomExisting(w http.ResponseWriter, r *http.Request) {
	if s.refuseInDemo(w, "the Lightroom plugin") {
		return
	}
	ctx, user := r.Context(), currentUser(r).ID
	var photos int
	err := pgx.BeginFunc(ctx, s.Ingest.Pool, func(tx pgx.Tx) (err error) {
		photos, err = edits.RecordExisting(ctx, store.New(tx), user)
		return err
	})
	if err != nil {
		internalError(w, r, err)
		return
	}
	if photos > 0 {
		s.note(r, user, "lightroom_existing", 0, strconv.Itoa(photos))
	}
	writeJSON(w, http.StatusOK, lightroomExistingJSON{photos})
}
