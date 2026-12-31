// Package edits records what users change in the tags and descriptions of photos in library
// folders, so that a program working in the folder, such as Lightroom, can take it over.
// Everything that changes them on a user's behalf goes through Record or RecordTag; what a scan
// reads from the files does not, or edits would go round in circles.
package edits

import (
	"context"
	"fmt"

	"github.com/magellanica-app/magellanica-photos/backend/internal/metadata"
	"github.com/magellanica-app/magellanica-photos/backend/internal/store"
)

// Record runs change, which edits photos of owner, and records what became different in their
// tags and descriptions. Queries must be in a transaction, and change must make its changes in
// the same one. Names that differ only in case are the same tag.
func Record(ctx context.Context, queries *store.Queries, owner int64, photos []int64, change func() error) error {
	return record(ctx, queries, owner, func() ([]int64, error) { return photos, nil }, change)
}

// RecordTag is Record for a change of the tag itself, which edits every photo that has it.
func RecordTag(ctx context.Context, queries *store.Queries, owner, tag int64, change func() error) error {
	return record(ctx, queries, owner, func() ([]int64, error) {
		return queries.ListTaggedPhotoIDs(ctx, store.ListTaggedPhotoIDsParams{TagID: tag, OwnerID: owner})
	}, change)
}

func record(ctx context.Context, queries *store.Queries, owner int64, list func() ([]int64, error), change func() error) error {
	has, err := queries.HasLibraryFolder(ctx, owner)
	if err != nil {
		return fmt.Errorf("look up library folders: %w", err)
	}
	if !has {
		return change()
	}
	// Scans give photos the words of their files, and link photos, under this lock: what they
	// do must not be taken for the user's.
	if err := queries.LockPhotoLinks(ctx); err != nil {
		return fmt.Errorf("lock links: %w", err)
	}
	photos, err := list()
	if err != nil {
		return fmt.Errorf("list photos: %w", err)
	}
	params := store.ListPhotoWordsParams{Ids: photos, OwnerID: owner}
	before, err := queries.ListPhotoWords(ctx, params)
	if err != nil {
		return fmt.Errorf("read tags: %w", err)
	}
	if err := change(); err != nil {
		return err
	}
	after, err := queries.ListPhotoWords(ctx, params)
	if err != nil {
		return fmt.Errorf("read tags: %w", err)
	}
	found := compare(before, after)
	if len(found.PhotoIds) == 0 {
		return nil
	}
	found.OwnerID = owner
	if err := queries.LockFolderEdits(ctx, owner); err != nil {
		return fmt.Errorf("lock edits: %w", err)
	}
	if err := queries.AddFolderEdits(ctx, found); err != nil {
		return fmt.Errorf("record edits: %w", err)
	}
	return nil
}

func compare(before, after []store.ListPhotoWordsRow) store.AddFolderEditsParams {
	var found store.AddFolderEditsParams
	add := func(photo int64, kind, value, previous string) {
		found.PhotoIds = append(found.PhotoIds, photo)
		found.Kinds = append(found.Kinds, kind)
		found.Values = append(found.Values, value)
		found.Previous = append(found.Previous, previous)
	}
	old := make(map[int64]store.ListPhotoWordsRow, len(before))
	for _, photo := range before {
		old[photo.ID] = photo
	}
	for _, photo := range after {
		was, ok := old[photo.ID]
		if !ok {
			continue
		}
		for _, name := range was.Tags {
			if !metadata.HasTag(photo.Tags, name) {
				add(photo.ID, "tag_removed", name, "")
			}
		}
		for _, name := range photo.Tags {
			if !metadata.HasTag(was.Tags, name) {
				add(photo.ID, "tag_added", name, "")
			}
		}
		if photo.Description != was.Description {
			add(photo.ID, "description", photo.Description, was.Description)
		}
	}
	return found
}
