package sidecar

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/magellanica-app/magellanica-photos/backend/internal/jobs"
	"github.com/magellanica-app/magellanica-photos/backend/internal/metadata"
	"github.com/magellanica-app/magellanica-photos/backend/internal/store"
)

// File is the sidecar as it was when it was read.
type File struct {
	Path  string
	Size  int64
	Mtime time.Time
	// InLibrary tells that it lies in a library folder, not in an import.
	InLibrary bool
}

// Apply gives a photo what changed in its sidecar since it was last read, as jobs.ApplyWords does,
// and the date and the place in it if the photo's own file has none.
func Apply(ctx context.Context, pool *pgxpool.Pool, photo, owner int64, file File, data Data) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}
	defer tx.Rollback(ctx)
	queries := store.New(tx)
	// A photo linked in between would miss the change.
	if err := queries.LockPhotoLinks(ctx); err != nil {
		return fmt.Errorf("lock links: %w", err)
	}
	if err := queries.LockPhotoForSidecar(ctx, photo); err != nil {
		return fmt.Errorf("lock the photo: %w", err)
	}
	before, err := queries.GetPhotoSidecar(ctx, photo)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("look up the sidecar: %w", err)
	}
	tags := data.Tags
	if tags == nil {
		tags = []string{}
	}
	now, err := queries.SavePhotoSidecar(ctx, store.SavePhotoSidecarParams{
		PhotoID: photo, Path: file.Path, Size: file.Size, Mtime: file.Mtime, InLibrary: file.InLibrary, Tags: tags,
		Description: data.Description, TakenAt: data.TakenAt, Latitude: data.Latitude, Longitude: data.Longitude,
	})
	if err != nil {
		return fmt.Errorf("record the sidecar: %w", err)
	}
	embedded, err := queries.GetPhotoEmbedded(ctx, photo)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("look up the embedded keywords: %w", err)
	}
	inFile := metadata.Words{Tags: embedded.Tags, Description: embedded.Description}
	if err := jobs.ApplyWords(ctx, queries, photo, owner,
		jobs.JoinWords(metadata.Words{Tags: before.Tags, Description: before.Description}, inFile),
		jobs.JoinWords(metadata.Words{Tags: now.Tags, Description: now.Description}, inFile)); err != nil {
		return err
	}
	// A photo not processed yet takes the date and the place when it is.
	if err := jobs.ApplyImportedMetadata(ctx, queries, []int64{photo}); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit: %w", err)
	}
	return nil
}
