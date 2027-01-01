package jobs

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/magellanica-app/magellanica-photos/backend/internal/metadata"
	"github.com/magellanica-app/magellanica-photos/backend/internal/storage"
	"github.com/magellanica-app/magellanica-photos/backend/internal/store"
)

// JoinWords gives what a photo's XMP file and its own file say together: the tags of the XMP file
// if it has any, else the embedded ones, and the description likewise.
func JoinWords(sidecar, embedded metadata.Words) metadata.Words {
	if len(sidecar.Tags) == 0 {
		sidecar.Tags = embedded.Tags
	}
	if sidecar.Description == "" {
		sidecar.Description = embedded.Description
	}
	return sidecar
}

// ApplyWords gives a photo what changed between two readings of its files, and so leaves alone
// what the user did in the application: a tag taken off there does not come back, one added there
// that the files never held stays, and a description written or cleared there is kept until the one
// in the files changes. A tag that left the files goes, also one the user had added: a program
// such as Lightroom took it over and then removed it. A photo hidden under another, such as a RAW
// under its JPEG, passes the change on to it. Run under LockPhotoLinks and
// LockPhotoForSidecar.
func ApplyWords(ctx context.Context, queries *store.Queries, photo, owner int64, before, after metadata.Words) error {
	if gone := without(before.Tags, after.Tags); len(gone) > 0 {
		if err := queries.RemoveSidecarTags(ctx, store.RemoveSidecarTagsParams{PhotoID: photo, Names: gone}); err != nil {
			return fmt.Errorf("remove tags: %w", err)
		}
	}
	if added := without(after.Tags, before.Tags); len(added) > 0 {
		if err := queries.CreateTags(ctx, store.CreateTagsParams{OwnerID: owner, Names: added}); err != nil {
			return fmt.Errorf("create tags: %w", err)
		}
		if err := queries.AddSidecarTags(ctx, store.AddSidecarTagsParams{PhotoID: photo, OwnerID: owner, Names: added}); err != nil {
			return fmt.Errorf("add tags: %w", err)
		}
	}
	if after.Description != before.Description {
		if err := queries.SetSidecarDescription(ctx, store.SetSidecarDescriptionParams{PhotoID: photo, Description: after.Description, Previous: before.Description}); err != nil {
			return fmt.Errorf("set the description: %w", err)
		}
	}
	return nil
}

// without returns the names of a that are not in b.
func without(a, b []string) (rest []string) {
	for _, name := range a {
		if !metadata.HasTag(b, name) {
			rest = append(rest, name)
		}
	}
	return rest
}

// applyEmbeddedWords gives a processed photo the keywords and the description inside its file, or
// what changed in them since the file was last read. Most photos have none, so the locks are taken
// only when there is something to do.
func applyEmbeddedWords(ctx context.Context, pool *pgxpool.Pool, id int64) error {
	queries := store.New(pool)
	photo, now, err := readEmbeddedWords(ctx, queries, id)
	if err != nil || photo == nil {
		return err
	}
	before, err := storedEmbeddedWords(ctx, queries, id)
	if err != nil || sameWords(before, now) {
		return err
	}
	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		queries := store.New(tx)
		// A photo linked in between would miss the change.
		if err := queries.LockPhotoLinks(ctx); err != nil {
			return fmt.Errorf("lock links: %w", err)
		}
		if err := queries.LockPhotoForSidecar(ctx, id); err != nil {
			return fmt.Errorf("lock the photo: %w", err)
		}
		// The photo as it is under the locks: another job may have read a newer file.
		photo, now, err := readEmbeddedWords(ctx, queries, id)
		if err != nil || photo == nil {
			return err
		}
		before, err := storedEmbeddedWords(ctx, queries, id)
		if err != nil {
			return err
		}
		saved, err := queries.SavePhotoEmbedded(ctx, store.SavePhotoEmbeddedParams{PhotoID: id, Tags: now.Tags, Description: now.Description})
		if err != nil {
			return fmt.Errorf("record the embedded keywords: %w", err)
		}
		var sidecar metadata.Words
		row, err := queries.GetPhotoSidecar(ctx, id)
		if err == nil {
			sidecar = metadata.Words{Tags: row.Tags, Description: row.Description}
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("look up the sidecar: %w", err)
		}
		after := metadata.Words{Tags: saved.Tags, Description: saved.Description}
		return ApplyWords(ctx, queries, id, photo.OwnerID, JoinWords(sidecar, before), JoinWords(sidecar, after))
	})
}

// readEmbeddedWords returns the photo with the words in its stored tags, or nil when they say
// nothing: a video, a purged photo, or one whose metadata could not be read.
func readEmbeddedWords(ctx context.Context, queries *store.Queries, id int64) (*store.Photo, metadata.Words, error) {
	photo, err := queries.GetPhoto(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, metadata.Words{}, nil
	}
	if err != nil {
		return nil, metadata.Words{}, fmt.Errorf("load photo: %w", err)
	}
	if photo.PurgedAt != nil || photo.Exif == nil || storage.IsVideo(photo.Mime) {
		return nil, metadata.Words{}, nil
	}
	found, err := metadata.EmbeddedWords(photo.Exif)
	if err != nil {
		return nil, metadata.Words{}, fmt.Errorf("read the embedded keywords: %w", err)
	}
	return &photo, found, nil
}

func storedEmbeddedWords(ctx context.Context, queries *store.Queries, id int64) (metadata.Words, error) {
	row, err := queries.GetPhotoEmbedded(ctx, id)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return metadata.Words{}, fmt.Errorf("look up the embedded keywords: %w", err)
	}
	return metadata.Words{Tags: row.Tags, Description: row.Description}, nil
}

func sameWords(a, b metadata.Words) bool {
	return a.Description == b.Description && len(without(a.Tags, b.Tags)) == 0 && len(without(b.Tags, a.Tags)) == 0
}
