// Package parse is the only way the application reads the bytes of pictures and videos: its own
// and those of the previews made from them. The libraries and tools that do the reading take
// files from anyone, so everything that calls them is behind one interface, which can be served
// from outside the application. See TestNothingParsesOutside.
package parse

import (
	"context"
	"errors"
	"io"
	"time"

	"github.com/magellanica-app/magellanica-photos/backend/internal/media"
	"github.com/magellanica-app/magellanica-photos/backend/internal/metadata"
)

// Parser reads pictures and videos. Originals are given as paths, and previews, which the
// application keeps and writes itself, as their bytes.
type Parser interface {
	// Original reads everything processing needs from one file, as one task. The metadata is
	// filled in, and its error reported, even when the previews cannot be made.
	Original(ctx context.Context, task Task) (Result, error)
	// ExtractMotion returns the video of the motion photo at path, held in the tag.
	ExtractMotion(ctx context.Context, path, tag string) ([]byte, error)
	// ProbeVideo reads what plays and copies depend on.
	ProbeVideo(ctx context.Context, path string) (media.Video, error)
	// Remux writes the version without metadata of the video at in to out, which is never partial.
	Remux(ctx context.Context, in, out string) error
	// RemuxTo streams that version to w.
	RemuxTo(ctx context.Context, in string, w io.Writer) error
	// RenderGrid makes a grid preview from a viewer preview.
	RenderGrid(ctx context.Context, viewer []byte, settings media.Settings) (media.Preview, error)
	// RotatePreviews turns a viewer preview and makes its grid preview and hash again.
	RotatePreviews(ctx context.Context, viewer []byte, degrees int, settings media.Settings) (Rotated, error)
	// FaceThumbnail cuts the face in box out of a viewer preview.
	FaceThumbnail(ctx context.Context, viewer []byte, box []float32) ([]byte, error)
	// Hash returns the perceptual hash of a viewer preview.
	Hash(ctx context.Context, viewer []byte) (uint64, error)
}

// Task asks for the processing of the file at Path.
type Task struct {
	Path     string
	Mime     string
	Settings media.Settings
	// EmbeddedOnly takes the previews of a RAW file from the preview the camera put in it,
	// whatever its size, without decoding the sensor.
	EmbeddedOnly bool
}

// Result is what processing reads from a file. A photo or a video is usable without its
// metadata, its motion or its hash, so their errors are apart from that of the whole task.
type Result struct {
	Metadata    metadata.Metadata
	MetadataErr error

	Previews media.Previews
	// Width and Height are the upright size of the source, before the owner's turn.
	Width, Height int
	// Video is set for a video.
	Video media.Video

	// Motion is the video of a motion photo, nil when there is none.
	Motion    []byte
	MotionErr error

	// Hash is the perceptual hash of a photo.
	Hash    uint64
	HashErr error
}

// Rotated is a turned preview.
type Rotated struct {
	Previews media.Previews
	Hash     uint64
	HashErr  error
}

// ReplicaWait is how long a job waits before it asks again for a media service that was not there.
const ReplicaWait = time.Minute

// Unavailable tells whether err says that the file could not be read at all, rather than that
// it cannot be: the same file is worth another try.
func Unavailable(err error) bool {
	var missing toolMissing
	var exited errExited
	return media.ToolMissing(err) || errors.As(err, &missing) || errors.As(err, &exited) ||
		errors.Is(err, ErrNoReplica) || errors.Is(err, ErrLost)
}
