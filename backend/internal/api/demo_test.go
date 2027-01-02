package api

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/magellanica-app/magellanica-photos/backend/internal/auth"
	"github.com/magellanica-app/magellanica-photos/backend/internal/config"
	"github.com/magellanica-app/magellanica-photos/backend/internal/store"
)

// The account DEMO_REVIEWER names signs in with a password and makes app passwords, and is a
// visitor in everything else. No visitor can be given its login.
func TestDemoReviewer(t *testing.T) {
	fp := newFakeProvider(t)
	e := setupDemo(t, fp, func(d *Deps) { d.DemoReviewer = "Store-Check" })

	// The account does not exist yet, and a visitor whose name matches it gets another login.
	_, taker := visitor(t, fp, e, "store-check")
	if strings.EqualFold(taker.Login, "store-check") {
		t.Fatalf("a visitor was given the reviewer's login %q", taker.Login)
	}

	e.addUser("store-check", auth.RoleUser)
	e.addUser("bob", auth.RoleUser)
	wantStatus(t, e.browser().json(http.MethodPost, "/api/v1/login", map[string]string{"login": "bob", "password": "password bob"}), http.StatusUnauthorized)
	b := e.loggedIn("store-check")

	wantStatus(t, b.json(http.MethodPost, "/api/v1/me/app-passwords", map[string]string{"name": "phone"}), http.StatusCreated)
	visitorBrowser, _ := visitor(t, fp, e, "alice")
	wantStatus(t, visitorBrowser.json(http.MethodPost, "/api/v1/me/app-passwords", map[string]string{"name": "phone"}), http.StatusForbidden)

	me := decode[userJSON](t, b.get("/api/v1/me"))
	if !me.Demo || me.Role != auth.RoleUser {
		t.Errorf("me = %+v, want a user of the demo", me)
	}
	wantStatus(t, b.json(http.MethodPost, "/api/v1/albums/1/links", map[string]any{}), http.StatusForbidden)
}

// Outside the demo the setting does nothing: there is no login to keep from a new account.
// Files are not taken in pieces on the demo, whatever RESUMABLE_UPLOADS says.
func TestDemoTakesNoPieces(t *testing.T) {
	e := setupWith(t, func(d *Deps) { d.DemoMode = true })
	e.addUser("root", auth.RoleAdmin)
	admin := e.loggedIn("root")
	if res := admin.json(http.MethodPost, "/api/v1/device/uploads", nil); res.StatusCode != http.StatusNotFound && res.StatusCode != http.StatusMethodNotAllowed {
		t.Errorf("status %d, want no such route", res.StatusCode)
	}
}

func TestDemoReviewerNeedsDemoMode(t *testing.T) {
	s := &server{Deps: Deps{DemoReviewer: "store-check"}}
	if s.isDemoReviewer("store-check") {
		t.Error("a reviewer outside the demo")
	}
	s.DemoMode, s.DemoReviewer = true, ""
	if s.isDemoReviewer("") {
		t.Error("a reviewer with none named")
	}
}

func setupDemo(t *testing.T, fp *fakeProvider, more ...func(*Deps)) *env {
	t.Helper()
	return setupWith(t, func(d *Deps) {
		d.DemoMode = true
		for _, set := range more {
			set(d)
		}
		if fp == nil {
			return
		}
		d.PublicURL = fakePublicURL
		d.SessionSecret = "0123456789abcdef0123456789abcdef"
		d.OIDCProviders = []config.OIDCProvider{{ID: "1", Name: "Fake", Issuer: fp.URL, ClientID: fakeClientID, ClientSecret: "secret"}}
	})
}

// visitor signs in through the fake provider as a new visitor and returns their browser and user.
func visitor(t *testing.T, fp *fakeProvider, e *env, login string) (*browser, userJSON) {
	t.Helper()
	b := e.browserNoRedirects()
	claims := map[string]any{"sub": "sub-" + login, "email": login + "@example.org", "email_verified": true, "preferred_username": login}
	if loc := fp.signIn(t, b, claims); loc != "/" {
		t.Fatalf("sign-in of %s redirected to %q", login, loc)
	}
	return b, decode[userJSON](t, b.get("/api/v1/me"))
}

// The reset restores the database from a dump, so the demo must not depend on what the dump
// holds: anyone who signs in through a provider gets an account, and only an administrator uses a password.
func TestDemoSignInSettingsAreFixed(t *testing.T) {
	fp := newFakeProvider(t)
	e := setupDemo(t, fp)
	e.addUser("root", auth.RoleAdmin)
	e.addUser("bob", auth.RoleUser)

	// The stored settings are the defaults: no accounts made, passwords for all.
	stored, err := e.queries.GetSystemSettings(context.Background())
	if err != nil || stored.SignInCreateUsers || stored.SignInPasswordAdminsOnly {
		t.Fatalf("stored settings = %+v, %v; the test needs the defaults", stored, err)
	}
	options := decode[signInOptionsJSON](t, e.browser().get("/api/v1/auth/options"))
	if !options.PasswordAdminsOnly {
		t.Errorf("options = %+v, want passwords for administrators only", options)
	}
	wantStatus(t, e.browser().json(http.MethodPost, "/api/v1/login", map[string]string{"login": "bob", "password": "password bob"}), http.StatusUnauthorized)
	e.loggedIn("root")

	b := e.browserNoRedirects()
	claims := map[string]any{"sub": "g1", "email": "visitor@example.org", "email_verified": true, "preferred_username": "visitor"}
	if loc := fp.signIn(t, b, claims); loc != "/" {
		t.Fatalf("sign-in redirected to %q, want an account made for the visitor", loc)
	}
	if me := decode[userJSON](t, b.get("/api/v1/me")); me.Login != "visitor" || me.Role != auth.RoleUser {
		t.Errorf("user = %+v", me)
	}
}

func TestDemoSignInStopsWhenFull(t *testing.T) {
	fp := newFakeProvider(t)
	e := setupDemo(t, fp)
	e.addUser("root", auth.RoleAdmin)
	early := map[string]any{"sub": "early", "email": "early@example.org", "email_verified": true, "preferred_username": "early"}
	if loc := fp.signIn(t, e.browserNoRedirects(), early); loc != "/" {
		t.Fatalf("first sign-in redirected to %q", loc)
	}
	for i := range demoMaxUsers {
		_, err := e.queries.CreateUser(context.Background(), store.CreateUserParams{Login: "visitor-" + itoa(int64(i)), PasswordHash: "x", Role: auth.RoleUser})
		if err != nil {
			t.Fatal(err)
		}
	}
	late := map[string]any{"sub": "late", "email": "late@example.org", "email_verified": true, "preferred_username": "late"}
	if loc := fp.signIn(t, e.browserNoRedirects(), late); !strings.Contains(loc, "oidc_demo_full") {
		t.Errorf("sign-in of a newcomer redirected to %q, want the reason demo_full", loc)
	}
	// Someone who has an account is not turned away.
	if loc := fp.signIn(t, e.browserNoRedirects(), early); loc != "/" {
		t.Errorf("sign-in of an existing visitor redirected to %q", loc)
	}
}

func TestDemoRefusesWhatShowsFilesToOthers(t *testing.T) {
	fp := newFakeProvider(t)
	e := setupDemo(t, fp)
	e.addUser("root", auth.RoleAdmin)
	anna, _ := visitor(t, fp, e, "anna")
	visitor(t, fp, e, "boris")

	photo := decode[uploadResult](t, anna.upload("landscape.jpg")).Photo.ID
	markReady(t, e, photo)
	album := anna.newAlbum(t, "Holiday", photo)

	wantStatus(t, anna.json(http.MethodPost, "/api/v1/albums/"+itoa(album)+"/links", map[string]any{}), http.StatusForbidden)
	wantStatus(t, anna.json(http.MethodPost, "/api/v1/photos/sharing", map[string]any{"ids": []int64{photo}, "visibility": "all"}), http.StatusForbidden)
	wantStatus(t, anna.json(http.MethodPost, "/api/v1/albums/"+itoa(album)+"/sharing", map[string]any{"visibility": "all"}), http.StatusForbidden)

	// WebDAV takes files without the demo's limits, and an app password is what opens it.
	wantStatus(t, anna.json(http.MethodPost, "/api/v1/me/app-passwords", map[string]any{"name": "laptop"}), http.StatusForbidden)
	if me := decode[userJSON](t, anna.get("/api/v1/me")); !me.Demo {
		t.Errorf("/me = %+v, want demo set so the web client hides sharing", me)
	}

	// A visitor sees only their own login in the list that sharing picks from.
	logins := func(b *browser) []string {
		var out []string
		for _, u := range decode[[]userRefJSON](t, b.get("/api/v1/users/directory")) {
			out = append(out, u.Login)
		}
		return out
	}
	if got := logins(anna); len(got) != 1 || got[0] != "anna" {
		t.Errorf("a visitor sees the logins %v, want only their own", got)
	}
	if got := logins(e.loggedIn("root")); len(got) != 3 {
		t.Errorf("an administrator sees the logins %v, want all three", got)
	}
}

func TestDemoLibraryLimits(t *testing.T) {
	fp := newFakeProvider(t)
	e := setupDemo(t, fp)
	admin := e.addUser("root", auth.RoleAdmin)
	rootB := e.loggedIn("root")
	annaB, anna := visitor(t, fp, e, "anna")

	wantStatus(t, annaB.upload("landscape.jpg"), http.StatusCreated)

	fill := func(owner int64, files int, size int64) {
		t.Helper()
		_, err := e.pool.Exec(context.Background(), `INSERT INTO photos (owner_id, sha256, mime, size)
			SELECT $1::bigint, sha256(('fill-' || $1::text || '-' || g)::bytea), 'image/jpeg', $3::bigint FROM generate_series(1, $2::int) AS g`, owner, files, size)
		if err != nil {
			t.Fatal(err)
		}
	}
	// The number of files: one is there, so another 98 leave room for exactly one more.
	fill(anna.ID, demoMaxFiles-2, 1)
	wantStatus(t, annaB.upload("rotated.jpg"), http.StatusCreated)
	res := annaB.upload("huawei.jpg")
	wantStatus(t, res, http.StatusForbidden)
	if body, _ := io.ReadAll(res.Body); !strings.Contains(string(body), "at most 100 files and 300 MB") {
		t.Errorf("message = %q", body)
	}
	// An administrator is not limited.
	fill(admin.ID, demoMaxFiles, 1)
	wantStatus(t, rootB.upload("landscape.jpg"), http.StatusCreated)

	// The bytes count as well.
	borisB, boris := visitor(t, fp, e, "boris")
	fill(boris.ID, 1, demoMaxBytes)
	wantStatus(t, borisB.upload("landscape.jpg"), http.StatusForbidden)
}
