package ingest

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/magellanica-app/magellanica-photos/backend/internal/storage"
	"github.com/magellanica-app/magellanica-photos/backend/internal/store"
)

// Verification counts what VerifyOriginals found.
type Verification struct {
	Checked, Damaged, Missing, Unreadable int
}

// VerifyOriginals reads every original the library stores and marks those whose content is no
// longer the photo's, so that the next copy of the file that comes in replaces them. A file that
// cannot be read is only reported: that says nothing about its content.
func VerifyOriginals(ctx context.Context, queries *store.Queries, layout storage.Layout, report func(string)) (Verification, error) {
	var res Verification
	if marked, err := layout.Marked(); err != nil || !marked {
		return res, errors.Join(storage.ErrNoLibrary, err)
	}
	var after int64
	for {
		photos, err := queries.ListStoredOriginals(ctx, after)
		if err != nil || len(photos) == 0 {
			return res, err
		}
		for _, p := range photos {
			after = p.ID
			if err := ctx.Err(); err != nil {
				return res, err
			}
			res.Checked++
			sum, err := hashFile(layout.Original(p.OwnerID, p.Sha256, p.Mime))
			switch {
			case errors.Is(err, os.ErrNotExist):
				res.Missing++
				report(fmt.Sprintf("missing: photo %d, %s", p.ID, p.OriginalName))
				continue
			case err != nil:
				res.Unreadable++
				report(fmt.Sprintf("unreadable: photo %d, %s: %v", p.ID, p.OriginalName, err))
				continue
			}
			damaged := !bytes.Equal(sum, p.Sha256)
			if damaged {
				res.Damaged++
				report(fmt.Sprintf("damaged: photo %d, %s", p.ID, p.OriginalName))
			}
			if err := queries.SetPhotoDamaged(ctx, store.SetPhotoDamagedParams{Damaged: damaged, ID: p.ID, Sha256: p.Sha256}); err != nil {
				return res, fmt.Errorf("record the check: %w", err)
			}
		}
	}
}

func hashFile(path string) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return nil, err
	}
	return hash.Sum(nil), nil
}
