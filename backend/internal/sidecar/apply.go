package sidecar

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/magellanica-app/magellanica-photos/backend/internal/jobs"
	"github.com/magellanica-app/magellanica-photos/backend/internal/store"
)

// File is the sidecar as it was when it was read.
type File struct {
	Path  string
	Size  int64
	Mtime time.Time
}

// Apply gives a photo what changed in its sidecar since it was last read, and so leaves alone
// what the user did in the application: a tag taken off there does not come back, one added there
// stays, and a description written or cleared there is kept. A RAW hidden under its JPEG passes
// the tags and the description on to it.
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
		PhotoID: photo, Path: file.Path, Size: file.Size, Mtime: file.Mtime, Tags: tags,
		Description: data.Description, TakenAt: data.TakenAt, Latitude: data.Latitude, Longitude: data.Longitude,
	})
	if err != nil {
		return fmt.Errorf("record the sidecar: %w", err)
	}
	if gone := without(before.Tags, tags); len(gone) > 0 {
		if err := queries.RemoveSidecarTags(ctx, store.RemoveSidecarTagsParams{PhotoID: photo, Names: gone}); err != nil {
			return fmt.Errorf("remove tags: %w", err)
		}
	}
	if added := without(tags, before.Tags); len(added) > 0 {
		if err := queries.CreateTags(ctx, store.CreateTagsParams{OwnerID: owner, Names: added}); err != nil {
			return fmt.Errorf("create tags: %w", err)
		}
		if err := queries.AddSidecarTags(ctx, store.AddSidecarTagsParams{PhotoID: photo, OwnerID: owner, Names: added}); err != nil {
			return fmt.Errorf("add tags: %w", err)
		}
	}
	if now.Description != before.Description {
		if err := queries.SetSidecarDescription(ctx, store.SetSidecarDescriptionParams{PhotoID: photo, Description: now.Description, Previous: before.Description}); err != nil {
			return fmt.Errorf("set the description: %w", err)
		}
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

// without returns the names of a that are not in b.
func without(a, b []string) (rest []string) {
	for _, name := range a {
		if !contains(b, name) {
			rest = append(rest, name)
		}
	}
	return rest
}
