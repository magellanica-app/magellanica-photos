package jobs

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestRemoveAbandonedUploadsKeepsWhatWasWrittenLately(t *testing.T) {
	dir := t.TempDir()
	now := time.Now()
	write := func(name string, age time.Duration) {
		t.Helper()
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, now.Add(-age), now.Add(-age)); err != nil {
			t.Fatal(err)
		}
	}
	write("u1-old", 30*24*time.Hour)
	write("u1-old.info", 30*24*time.Hour)
	// Started long ago and still arriving: the description is old, the file is not.
	write("u1-slow", time.Hour)
	write("u1-slow.info", 30*24*time.Hour)

	if err := removeAbandonedUploads(dir, now.Add(-uploadMaxIdle)); err != nil {
		t.Fatal(err)
	}
	left, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(left) != 2 || left[0].Name() != "u1-slow" || left[1].Name() != "u1-slow.info" {
		t.Fatalf("left %v", left)
	}
	if err := removeAbandonedUploads(filepath.Join(dir, "none"), now); err != nil {
		t.Fatal(err)
	}
}
