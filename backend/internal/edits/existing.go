package edits

import (
	"context"
	"fmt"

	"github.com/magellanica-app/magellanica-photos/backend/internal/store"
)

// CountExisting tells how many photos RecordExisting would record something for.
func CountExisting(ctx context.Context, queries *store.Queries, owner int64) (int, error) {
	rows, err := queries.ListUnrecordedWords(ctx, owner)
	if err != nil {
		return 0, fmt.Errorf("list unrecorded words: %w", err)
	}
	return countPhotos(rows), nil
}

// RecordExisting records the tags and descriptions given in the application that the journal does
// not know, such as those from before it was there, and returns the number of photos they are of.
// Queries must be in a transaction. A second call records nothing.
func RecordExisting(ctx context.Context, queries *store.Queries, owner int64) (int, error) {
	// Neither a scan nor an edit may change words or links in between.
	if err := queries.LockPhotoLinks(ctx); err != nil {
		return 0, fmt.Errorf("lock links: %w", err)
	}
	rows, err := queries.ListUnrecordedWords(ctx, owner)
	if err != nil {
		return 0, fmt.Errorf("list unrecorded words: %w", err)
	}
	if len(rows) == 0 {
		return 0, nil
	}
	params := store.AddUnrecordedWordsParams{OwnerID: owner}
	for _, row := range rows {
		params.PhotoIds = append(params.PhotoIds, row.PhotoID)
		params.Kinds = append(params.Kinds, row.Kind)
		params.Values = append(params.Values, row.Value)
		params.Previous = append(params.Previous, row.Previous)
	}
	if err := queries.LockFolderEdits(ctx, owner); err != nil {
		return 0, fmt.Errorf("lock edits: %w", err)
	}
	if err := queries.AddUnrecordedWords(ctx, params); err != nil {
		return 0, fmt.Errorf("record existing words: %w", err)
	}
	return countPhotos(rows), nil
}

// countPhotos counts a photo with the files hidden under it once.
func countPhotos(rows []store.ListUnrecordedWordsRow) int {
	photos := map[int64]bool{}
	for _, row := range rows {
		photos[row.TopID] = true
	}
	return len(photos)
}
