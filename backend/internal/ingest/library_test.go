package ingest

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/magellanica-app/magellanica-photos/backend/internal/storage"
	"github.com/magellanica-app/magellanica-photos/backend/internal/store"
	"github.com/magellanica-app/magellanica-photos/backend/internal/testdb"
)

func TestCheckLibrary(t *testing.T) {
	ctx := context.Background()
	queries := store.New(testdb.New(t))
	layout := func() storage.Layout { return storage.Layout{Library: t.TempDir()} }
	check := func(l storage.Layout, ok bool) {
		t.Helper()
		err := CheckLibrary(ctx, queries, l)
		marked, markErr := l.Marked()
		if (err == nil) != ok || marked != ok || markErr != nil {
			t.Fatalf("CheckLibrary = %v, marked = %v (%v); want accepted = %v", err, marked, markErr, ok)
		}
	}

	check(layout(), true) // A new installation.

	user, err := queries.CreateUser(ctx, store.CreateUserParams{Login: "anna", PasswordHash: "x", Role: "user"})
	if err != nil {
		t.Fatal(err)
	}
	photo, err := queries.InsertPhoto(ctx, store.InsertPhotoParams{OwnerID: user.ID, Sha256: make([]byte, 32), Mime: "image/jpeg", Size: 1, OriginalName: "a.jpg"})
	if err != nil {
		t.Fatal(err)
	}

	empty := layout()
	check(empty, false) // The disk of the library is not mounted.
	if _, err := os.Stat(filepath.Join(empty.Library, "originals")); !os.IsNotExist(err) {
		t.Fatalf("a refused folder was written to: %v", err)
	}

	upgraded := layout()
	path := upgraded.Original(user.ID, photo.Sha256, photo.Mime)
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("x"), 0o640); err != nil {
		t.Fatal(err)
	}
	check(upgraded, true) // An installation from before the marker.

	if err := empty.Mark(); err != nil { // The owner accepts the loss.
		t.Fatal(err)
	}
	check(empty, true)
}
