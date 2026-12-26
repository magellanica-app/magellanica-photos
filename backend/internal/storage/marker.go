package storage

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// ErrNoLibrary means the folder of originals lacks the file that marks it as this library's,
// as when its disk is not mounted. An original missing there is not known to be lost.
var ErrNoLibrary = errors.New("the library folder is not marked: is its disk mounted?")

// Marker is the file that tells this library's folder of originals from an empty one in its place.
func (l Layout) Marker() string {
	return filepath.Join(l.Library, "originals", ".magellanica-library")
}

// Marked tells whether the marker is there.
func (l Layout) Marked() (bool, error) {
	_, err := os.Lstat(l.Marker())
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	return err == nil, err
}

// Mark writes the marker, and the folders it lies in.
func (l Layout) Mark() error {
	if err := os.MkdirAll(filepath.Dir(l.Marker()), 0o750); err != nil {
		return fmt.Errorf("create the library folder: %w", err)
	}
	text := "This folder holds the originals of a Magellanica Photos library. Keep this file.\n"
	if err := os.WriteFile(l.Marker(), []byte(text), 0o640); err != nil {
		return fmt.Errorf("mark the library folder: %w", err)
	}
	return nil
}
