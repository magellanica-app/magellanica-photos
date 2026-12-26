package ingest

import (
	"context"
	"fmt"
	"os"

	"github.com/magellanica-app/magellanica-photos/backend/internal/storage"
	"github.com/magellanica-app/magellanica-photos/backend/internal/store"
)

// CheckLibrary marks the library folder, or refuses it: the database lists photos stored there
// and none of them is found, so the folder is most likely not the library, and serving it would
// have uploads written to the wrong disk. It runs before the folders are created.
func CheckLibrary(ctx context.Context, queries *store.Queries, layout storage.Layout) error {
	marked, err := layout.Marked()
	if err != nil {
		return fmt.Errorf("check the library folder: %w", err)
	}
	if marked {
		return nil
	}
	sample, err := queries.SampleStoredOriginals(ctx)
	if err != nil {
		return fmt.Errorf("list photos of the library: %w", err)
	}
	for _, p := range sample {
		if _, err := os.Stat(layout.Original(p.OwnerID, p.Sha256, p.Mime)); err == nil {
			return layout.Mark()
		}
	}
	if len(sample) == 0 {
		return layout.Mark()
	}
	return fmt.Errorf("the database lists photos, but none of their files is in %s. Check that the library's disk is mounted. If the files are really lost and you want to upload them again, create the empty file %s", layout.Library, layout.Marker())
}
