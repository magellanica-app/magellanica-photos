package jobs

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math/bits"
	"os"

	"github.com/magellanica-app/magellanica-photos/backend/internal/parse"
	"github.com/magellanica-app/magellanica-photos/backend/internal/storage"
	"github.com/magellanica-app/magellanica-photos/backend/internal/store"
)

// errFileReplaced means a scan gave the photo a new file while the old one was read. The scan
// queued processing of its own.
var errFileReplaced = errors.New("the file was replaced while it was processed")

// samePictureBits is how far apart the hashes of two previews of one picture may be. A preview
// turned after it was made was compressed twice, and a new version may render a little otherwise.
const samePictureBits = 4

// samePicture tells whether the previews made from a new file show what the old ones did, as
// after a program wrote keywords into the file: a turn and the boxes of faces still fit then.
func samePicture(old store.LockPhotoForPreviewsRow, width, height int32, hash uint64) bool {
	return old.Phash != nil && old.Width != nil && old.Height != nil &&
		*old.Width == width && *old.Height == height &&
		bits.OnesCount64(uint64(*old.Phash)^hash) <= samePictureBits
}

// oldHash hashes the previews of a photo whose file was replaced, if that was not done before. It
// returns nil when they are missing or broken, and an error when trying again may help: the faces
// would be lost for good.
func (w *processPhotoWorker) oldHash(ctx context.Context, photo store.Photo) (*int64, error) {
	if !photo.FileReplaced || photo.Phash != nil || photo.PreviewFormat == nil || storage.IsVideo(photo.Mime) {
		return nil, nil
	}
	data, err := os.ReadFile(w.layout.Preview(photo.ID, storage.PreviewViewer, *photo.PreviewFormat))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read the previews of the old file: %w", err)
	}
	hash, err := w.parser.Hash(ctx, data)
	if err == nil {
		return new(int64(hash)), nil
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if parse.Unavailable(err) {
		return nil, err
	}
	slog.Warn("hash the previews of the old file", "photo", photo.ID, "error", err)
	return nil, nil
}

// finishReplacement settles what was made from the old previews, in the transaction that saves
// the new ones.
func finishReplacement(ctx context.Context, queries *store.Queries, photo int64, same bool) error {
	faces := queries.ForgetPhotoFaces
	if same {
		faces = queries.KeepPhotoFaces
	}
	if err := faces(ctx, photo); err != nil {
		return fmt.Errorf("update faces: %w", err)
	}
	if err := queries.ForgetPhotoEmbedding(ctx, photo); err != nil {
		return fmt.Errorf("forget embedding: %w", err)
	}
	if err := queries.FinishPhotoReplacement(ctx, photo); err != nil {
		return fmt.Errorf("record the new file: %w", err)
	}
	return nil
}
