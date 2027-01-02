package api

import (
	"context"
	"log/slog"
	"net/http"
	"strings"

	"github.com/magellanica-app/magellanica-photos/backend/internal/auth"
	"github.com/magellanica-app/magellanica-photos/backend/internal/store"
)

// The public demo (DEMO_MODE) gives every visitor an account of their own, made at the first sign-in
// through a provider, and wipes them all in its daily reset. These limits keep one visitor from
// filling the disk, and the refusals below keep one visitor's files from reaching another.
const (
	demoMaxFiles = 100
	demoMaxBytes = 300 << 20
	// demoMaxUsers counts the accounts that are not administrators.
	demoMaxUsers = 60
)

// isDemoReviewer reports whether a login is the one DEMO_REVIEWER names. An app store reviewer
// needs a login and a password to try the mobile apps, so that account signs in with a password
// and may make app passwords; sharing and the limits on uploads are as for any visitor, though
// WebDAV, which an app password opens, has no such limits. An administrator makes the account.
// Logins are compared without case, as in the database.
func (s *server) isDemoReviewer(login string) bool {
	return s.DemoMode && s.DemoReviewer != "" && strings.EqualFold(login, s.DemoReviewer)
}

// signInSettings reads the settings of sign-in. On the demo they are fixed: an account is made for
// anyone who signs in through a provider, and a password only opens an administrator's account. The
// reset restores the database from a dump, which must not be able to bring password sign-in back.
func (s *server) signInSettings(ctx context.Context) (store.SystemSetting, error) {
	settings, err := s.Queries.GetSystemSettings(ctx)
	if err != nil {
		return settings, err
	}
	if s.DemoMode {
		settings.SignInCreateUsers = true
		settings.SignInAllowed = []string{}
		settings.SignInPasswordAdminsOnly = true
	}
	return settings, nil
}

// refuseInDemo answers that a feature is off on the demo, and reports whether it did.
func (s *server) refuseInDemo(w http.ResponseWriter, what string) bool {
	if !s.DemoMode {
		return false
	}
	writeError(w, http.StatusForbidden, "the demo does not allow "+what)
	return true
}

// demoLibraryFull refuses an upload from a demo account that holds as much as the demo allows, and
// reports whether it did. The count includes the trash, which still takes disk. The check comes
// before the file, so uploads sent in parallel all pass it and an account can go over by as many
// files as it had in flight; the daily reset and the size limit of a request bound that.
func (s *server) demoLibraryFull(w http.ResponseWriter, r *http.Request) bool {
	if !s.DemoMode {
		return false
	}
	user := currentUser(r)
	if user.Role == auth.RoleAdmin {
		return false
	}
	usage, err := s.Queries.UserLibraryUsage(r.Context(), user.ID)
	if err != nil {
		internalError(w, r, err)
		return true
	}
	if usage.Files >= demoMaxFiles || usage.Bytes >= demoMaxBytes {
		writeError(w, http.StatusForbidden, "the demo allows at most 100 files and 300 MB for each account")
		return true
	}
	return false
}

// demoHasRoom reports whether the demo can take another account.
func (s *server) demoHasRoom(ctx context.Context) (bool, error) {
	n, err := s.Queries.CountNonAdminUsers(ctx)
	return n < demoMaxUsers, err
}

// ownJSON is a user as they see themselves in the answers to sign-in and /me, which tell the web
// client whether it is the demo, where sharing is off, and whether to show the Lightroom settings.
func (s *server) ownJSON(r *http.Request, u store.User) userJSON {
	out := toUserJSON(u)
	out.Demo = s.DemoMode
	uses, err := s.Queries.UsesLightroom(r.Context(), u.ID)
	if err != nil {
		slog.WarnContext(r.Context(), "look up Lightroom tokens", "error", err)
	}
	out.Lightroom = uses
	return out
}
