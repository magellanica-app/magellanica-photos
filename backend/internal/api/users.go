package api

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/magellanica-app/magellanica-photos/backend/internal/auth"
	"github.com/magellanica-app/magellanica-photos/backend/internal/ingest"
	"github.com/magellanica-app/magellanica-photos/backend/internal/store"
)

const pgUniqueViolation = "23505"

type userJSON struct {
	ID       int64  `json:"id"`
	Login    string `json:"login"`
	Role     string `json:"role"`
	Disabled bool   `json:"disabled"`
	// DeviceIdleDays is only in the answer to a paired phone: how many days idle end its token.
	DeviceIdleDays *int `json:"deviceIdleDays,omitempty"`
	// Demo is only in the answer to /me, on the public demo, where sharing is off.
	Demo bool `json:"demo,omitempty"`
	// Lightroom is only in the user's own answers: true for one with a library folder or a token of
	// the Lightroom plugin.
	Lightroom bool `json:"lightroom,omitempty"`
	// HasPassword is false for an account made by a sign-in through a provider, until it sets one.
	HasPassword bool `json:"hasPassword"`
	// TwoFactor is true when signing in with the password asks for a code as well.
	TwoFactor bool      `json:"twoFactor"`
	CreatedAt time.Time `json:"createdAt"`
	// SharedIncludesAlbums adds photos of shared albums to the user's list of shared photos.
	SharedIncludesAlbums bool `json:"sharedIncludesAlbums"`
	// ViewerShowsOriginals makes the viewer show original files instead of viewer previews.
	ViewerShowsOriginals bool `json:"viewerShowsOriginals"`
	// ViewerHiddenFields are the photo details the viewer leaves out.
	ViewerHiddenFields []string `json:"viewerHiddenFields"`
	// NavigationHiddenOnPhones hides the navigation drawer on a phone until the menu button opens it.
	NavigationHiddenOnPhones bool `json:"navigationHiddenOnPhones"`
	// GridSquares makes photo grids show square tiles of one size.
	GridSquares bool `json:"gridSquares"`
	// GridSize is the size of grid tiles in both modes: small, medium or large.
	GridSize string `json:"gridSize"`
	// TimelineIncludesShared adds other users' photos the user can see to the timeline.
	TimelineIncludesShared bool `json:"timelineIncludesShared"`
	// AlbumsIncludeShared adds other users' albums the user can see to the albums page.
	AlbumsIncludeShared bool `json:"albumsIncludeShared"`
	// Language is the interface language: auto or one of languages.
	Language string `json:"language"`
}

type userRefJSON struct {
	ID    int64  `json:"id"`
	Login string `json:"login"`
	// Disabled is set in the directory, and CanAdd in the sharing of an album.
	Disabled bool `json:"disabled,omitempty"`
	CanAdd   bool `json:"canAdd,omitempty"`
}

func toUserJSON(u store.User) userJSON {
	hidden := u.ViewerHiddenFields
	if hidden == nil {
		hidden = []string{}
	}
	return userJSON{
		ID:                   u.ID,
		Login:                u.Login,
		HasPassword:          u.PasswordHash != "",
		TwoFactor:            u.TotpEnabled,
		Role:                 u.Role,
		Disabled:             u.Disabled,
		CreatedAt:            u.CreatedAt,
		SharedIncludesAlbums: u.SharedIncludesAlbums,
		ViewerShowsOriginals: u.ViewerShowsOriginals,
		ViewerHiddenFields:   hidden,

		NavigationHiddenOnPhones: u.NavigationHiddenOnPhones,
		GridSquares:              u.GridSquares,
		GridSize:                 u.GridSize,
		TimelineIncludesShared:   u.TimelineIncludesShared,
		AlbumsIncludeShared:      u.AlbumsIncludeShared,
		Language:                 u.Language,
	}
}

// languages are the interface languages a user can choose; auto follows the browser.
var languages = []string{"auto", "en", "ru", "zh", "es", "pt", "de", "fr", "ja", "ko", "it"}

// Languages returns the languages of the interface.
func Languages() []string {
	return slices.DeleteFunc(slices.Clone(languages), func(l string) bool { return l == "auto" })
}

// gridSizes are the sizes of grid tiles a user can choose.
var gridSizes = []string{"small", "medium", "large"}

// viewerFields are the photo details the viewer can show, in the order it shows them.
var viewerFields = []string{"camera", "lens", "focalLength", "aperture", "exposureTime", "iso", "exposureCompensation", "flash", "location"}

// normalizeViewerFields checks a list of viewer fields and puts it in the
// viewer's order without repeats.
func normalizeViewerFields(fields []string) ([]string, error) {
	chosen := make(map[string]bool, len(fields))
	for _, f := range fields {
		if !slices.Contains(viewerFields, f) {
			return nil, fmt.Errorf("unknown viewer field %q", f)
		}
		chosen[f] = true
	}
	out := []string{}
	for _, f := range viewerFields {
		if chosen[f] {
			out = append(out, f)
		}
	}
	return out, nil
}

func isAdmin(u store.User) bool {
	return u.Role == auth.RoleAdmin
}

func validRole(role string) bool {
	return role == auth.RoleAdmin || role == auth.RoleUser
}

func (s *server) listUsers(w http.ResponseWriter, r *http.Request) {
	users, err := s.Queries.ListUsers(r.Context())
	if err != nil {
		internalError(w, r, err)
		return
	}
	out := make([]userJSON, len(users))
	for i, u := range users {
		out[i] = toUserJSON(u)
	}
	writeJSON(w, http.StatusOK, out)
}

// listUserDirectory gives every user the logins to choose from when sharing and
// to name the authors of photos. Disabled users are marked.
func (s *server) listUserDirectory(w http.ResponseWriter, r *http.Request) {
	users, err := s.Queries.ListUserLogins(r.Context())
	if err != nil {
		internalError(w, r, err)
		return
	}
	if me := currentUser(r); s.DemoMode && me.Role != auth.RoleAdmin {
		// Logins on the demo come from the visitors' email addresses and names, so a visitor
		// sees no one's but their own.
		users = slices.DeleteFunc(users, func(u store.ListUserLoginsRow) bool { return u.ID != me.ID })
	}
	out := make([]userRefJSON, len(users))
	for i, u := range users {
		out[i] = userRefJSON{ID: u.ID, Login: u.Login, Disabled: u.Disabled}
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *server) createUser(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Login    string `json:"login"`
		Password string `json:"password"`
		Role     string `json:"role"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	if err := auth.ValidateLogin(req.Login); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := auth.ValidatePassword(req.Password); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if !validRole(req.Role) {
		writeError(w, http.StatusBadRequest, "unknown role")
		return
	}
	hash, err := auth.HashPassword(req.Password)
	if err != nil {
		internalError(w, r, err)
		return
	}

	user, err := s.Queries.CreateUser(r.Context(), store.CreateUserParams{Login: req.Login, PasswordHash: hash, Role: req.Role})
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == pgUniqueViolation {
		writeError(w, http.StatusConflict, "this login is taken")
		return
	}
	if err != nil {
		internalError(w, r, err)
		return
	}
	s.note(r, currentUser(r).ID, "user_create", user.ID, user.Role)
	writeJSON(w, http.StatusCreated, toUserJSON(user))
}

// purgeUserPhotos deletes for good everything a disabled user has in the library. The login is
// asked for again, as nothing brings the photos back. The account stays, and so do the files of
// the user's library folders.
func (s *server) purgeUserPhotos(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var req struct {
		Login string `json:"login"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	ctx := r.Context()
	user, err := s.Queries.GetUser(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	if err != nil {
		internalError(w, r, err)
		return
	}
	// One's own account cannot be disabled, so it is never purged here.
	if !user.Disabled {
		writeError(w, http.StatusConflict, "disable the user first")
		return
	}
	if req.Login != user.Login {
		writeError(w, http.StatusBadRequest, "the login does not match")
		return
	}
	if err := s.Queries.UnpairFolderPhotos(ctx, id); err != nil {
		internalError(w, r, err)
		return
	}
	if err := s.Queries.TrashAllPhotos(ctx, id); err != nil {
		internalError(w, r, err)
		return
	}
	// As emptying the trash: it stops when the page goes away, and goes on when asked again.
	for {
		ids, err := s.Queries.ListTrashedPhotoIDs(ctx, store.ListTrashedPhotoIDsParams{OwnerID: id, StoredOnly: true, MaxRows: maxBulkPhotos})
		if err != nil {
			internalError(w, r, err)
			return
		}
		if len(ids) == 0 {
			break
		}
		if _, err := s.purge(r, id, ids, ingest.PurgeOptions{}); err != nil {
			internalError(w, r, err)
			return
		}
	}
	s.note(r, currentUser(r).ID, "user_purge", id, "")
	slog.Info("deleted all photos of a user", "user", id, "by", currentUser(r).ID)
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) updateUser(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var req struct {
		Role     *string `json:"role"`
		Disabled *bool   `json:"disabled"`
		Password *string `json:"password"`
		// DisconnectApps goes with Password: it also ends the access of paired phones and
		// WebDAV app passwords.
		DisconnectApps bool `json:"disconnectApps"`
		// ResetTwoFactor turns off two-factor sign-in for a user who lost the authenticator and the codes.
		ResetTwoFactor *bool `json:"resetTwoFactor"`
	}
	if !readJSON(w, r, &req) {
		return
	}

	// An administrator cannot lock themselves out, so there is always at least one.
	if id == currentUser(r).ID && (req.Role != nil || req.Disabled != nil) {
		writeError(w, http.StatusConflict, "you cannot change your own role or disable yourself")
		return
	}
	// Turning off one's own two-factor sign-in takes the password and a code, in the profile.
	if id == currentUser(r).ID && req.ResetTwoFactor != nil {
		writeError(w, http.StatusConflict, "turn off your own two-factor sign-in in the profile")
		return
	}
	if req.Role != nil && !validRole(*req.Role) {
		writeError(w, http.StatusBadRequest, "unknown role")
		return
	}
	var hash string
	if req.Password != nil {
		if err := auth.ValidatePassword(*req.Password); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		var err error
		if hash, err = auth.HashPassword(*req.Password); err != nil {
			internalError(w, r, err)
			return
		}
	}

	ctx := r.Context()
	before, err := s.Queries.GetUser(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "not found")
		return
	} else if err != nil {
		internalError(w, r, err)
		return
	}

	if req.Role != nil {
		if err := s.Queries.SetUserRole(ctx, store.SetUserRoleParams{ID: id, Role: *req.Role}); err != nil {
			internalError(w, r, err)
			return
		}
	}
	if req.Disabled != nil {
		if err := s.Queries.SetUserDisabled(ctx, store.SetUserDisabledParams{ID: id, Disabled: *req.Disabled}); err != nil {
			internalError(w, r, err)
			return
		}
	}
	if req.Password != nil {
		if err := s.setPassword(ctx, id, hash, req.DisconnectApps); err != nil {
			internalError(w, r, err)
			return
		}
	}
	if req.ResetTwoFactor != nil && *req.ResetTwoFactor {
		if err := s.clearTwoFactor(ctx, id); err != nil {
			internalError(w, r, err)
			return
		}
	}
	if req.Password != nil || (req.Disabled != nil && *req.Disabled) {
		if err := s.Queries.DeleteUserSessions(ctx, id); err != nil {
			internalError(w, r, err)
			return
		}
	}

	user, err := s.Queries.GetUser(ctx, id)
	if err != nil {
		internalError(w, r, err)
		return
	}
	actor := currentUser(r).ID
	if user.Role != before.Role {
		s.note(r, actor, "user_role", id, user.Role)
	}
	if user.Disabled && !before.Disabled {
		s.note(r, actor, "user_disable", id, "")
	}
	if !user.Disabled && before.Disabled {
		s.note(r, actor, "user_enable", id, "")
	}
	if req.Password != nil {
		s.note(r, actor, "user_password", id, "")
	}
	if before.TotpEnabled && !user.TotpEnabled {
		s.note(r, actor, "user_two_factor_reset", id, "")
	}
	writeJSON(w, http.StatusOK, toUserJSON(user))
}
