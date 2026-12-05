package parse

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"time"

	"github.com/magellanica-app/magellanica-photos/backend/internal/media"
	"github.com/magellanica-app/magellanica-photos/backend/internal/metadata"
	"github.com/magellanica-app/magellanica-photos/backend/internal/storage"
)

// Local reads files in this process and the tools it starts.
type Local struct {
	// Metadata is the running exiftool. Only Original needs it.
	Metadata *metadata.Reader
}

var _ Parser = (*Local)(nil)

// Options sets up the libraries a Local reads with.
type Options struct {
	deferMetadata bool
	// ScratchDir takes the temporary files of libraries, unless TMPDIR is set.
	ScratchDir string
	// MaxMegapixels is the largest picture that is decoded.
	MaxMegapixels int
}

// NewLocal starts the libraries and tools. Only one Local may be started in a process.
func NewLocal(options Options) (*Local, error) {
	// Set before libvips starts, which reads it.
	if os.Getenv("TMPDIR") == "" {
		if err := os.Setenv("TMPDIR", options.ScratchDir); err != nil {
			return nil, err
		}
	}
	media.SetMaxMegapixels(options.MaxMegapixels)
	timing := mediaTaskTimings()
	var before taskCPU
	if timing {
		before = sampleTaskCPU()
	}
	started := time.Now()
	if err := media.Startup(); err != nil {
		return nil, fmt.Errorf("start libvips: %w", err)
	}
	if timing {
		elapsed := time.Since(started)
		after := sampleTaskCPU()
		user, system := after.user-before.user, after.system-before.system
		slog.Info("media task libraries", "libvips_us", elapsed.Microseconds(), "libvips_user_us", user,
			"libvips_system_us", system, "libvips_cpu_us", user+system)
	}
	if err := media.CheckVideoTools(); err != nil {
		slog.Warn("videos cannot be processed until ffmpeg is installed", "error", err)
	}
	if options.deferMetadata {
		return &Local{}, nil
	}
	reader, err := metadata.NewReader()
	if err != nil {
		media.Shutdown()
		return nil, err
	}
	return &Local{Metadata: reader}, nil
}

// Close stops what NewLocal started.
func (l *Local) Close() {
	if l.Metadata != nil {
		if err := l.Metadata.Close(); err != nil {
			slog.Warn("stop exiftool", "error", err)
		}
	}
	media.Shutdown()
}

// Original implements Parser.
func (l *Local) Original(ctx context.Context, task Task) (Result, error) {
	return l.original(ctx, task, nil)
}

func (l *Local) readMetadata(task Task, supplied []byte) (metadata.Metadata, error) {
	if len(supplied) > 0 {
		if result, err := metadata.ReadJSON(supplied, task.Path, storage.IsVideo(task.Mime)); err == nil {
			return result, nil
		}
	}
	if l.Metadata == nil {
		reader, err := metadata.NewReader()
		if err != nil {
			return metadata.Metadata{}, err
		}
		l.Metadata = reader
	}
	return l.Metadata.Read(task.Path, storage.IsVideo(task.Mime))
}

func (l *Local) original(ctx context.Context, task Task, supplied []byte) (Result, error) {
	var result Result
	video := storage.IsVideo(task.Mime)
	var stages *Stages
	if !video {
		stages = StartStages("original stages")
		defer stages.Done()
	}

	meta, err := l.readMetadata(task, supplied)
	stages.Mark("exif")
	if err != nil {
		result.MetadataErr = err
	} else {
		result.Metadata = meta
	}

	if video {
		if result.Video, err = media.ProbeVideo(ctx, task.Path); err != nil {
			return result, err
		}
		result.Previews, result.Width, result.Height, err = media.RenderVideo(ctx, task.Path, result.Video, task.Settings)
		return result, err
	}

	render := media.RenderPhoto
	if task.EmbeddedOnly && storage.IsRAW(task.Mime) {
		render = media.RenderEmbeddedRAW
	}
	result.Previews, result.Width, result.Height, err = render(ctx, task.Path, task.Mime, task.Settings)
	stages.Mark("render")
	if err != nil {
		return result, err
	}
	if tag := result.Metadata.MotionTag; tag != "" && !storage.IsRAW(task.Mime) {
		result.Motion, result.MotionErr = metadata.ExtractMotion(ctx, task.Path, tag)
	}
	stages.Mark("motion")
	result.Hash, result.HashErr = media.Hash(result.Previews.Viewer.Data)
	stages.Mark("hash")
	return result, nil
}

// ExtractMotion implements Parser.
func (l *Local) ExtractMotion(ctx context.Context, path, tag string) ([]byte, error) {
	return metadata.ExtractMotion(ctx, path, tag)
}

// ProbeVideo implements Parser.
func (l *Local) ProbeVideo(ctx context.Context, path string) (media.Video, error) {
	return media.ProbeVideo(ctx, path)
}

// Remux implements Parser.
func (l *Local) Remux(ctx context.Context, in, out string) error {
	return media.Remux(ctx, in, out)
}

// RemuxTo implements Parser.
func (l *Local) RemuxTo(ctx context.Context, in string, w io.Writer) error {
	return media.RemuxTo(ctx, in, w)
}

// RenderGrid implements Parser.
func (l *Local) RenderGrid(_ context.Context, viewer []byte, settings media.Settings) (media.Preview, error) {
	return media.RenderGrid(viewer, settings)
}

// RotatePreviews implements Parser.
func (l *Local) RotatePreviews(_ context.Context, viewer []byte, degrees int, settings media.Settings) (Rotated, error) {
	previews, err := media.RotatePreviews(viewer, degrees, settings)
	if err != nil {
		return Rotated{}, err
	}
	rotated := Rotated{Previews: previews}
	rotated.Hash, rotated.HashErr = media.Hash(previews.Viewer.Data)
	return rotated, nil
}

// FaceThumbnail implements Parser.
func (l *Local) FaceThumbnail(_ context.Context, viewer []byte, box []float32) ([]byte, error) {
	return media.FaceThumbnail(viewer, box)
}

// Hash implements Parser.
func (l *Local) Hash(_ context.Context, viewer []byte) (uint64, error) {
	return media.Hash(viewer)
}
