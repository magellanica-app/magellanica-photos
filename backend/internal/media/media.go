// Package media generates previews with libvips, from photos and from the
// poster frames of videos, which ffmpeg extracts.
package media

import (
	"context"
	"fmt"

	"github.com/davidbyttow/govips/v2/vips"

	"github.com/magellanica-app/magellanica-photos/backend/internal/storage"
)

// Limits of the settings. A grid preview is made from the viewer preview and
// never scaled up, so it is never larger than the viewer preview.
const (
	MinQuality    = 1
	MaxQuality    = 100
	MinWebPEffort = 0
	MaxWebPEffort = 6
	MinGridEdge   = 200
	MaxGridEdge   = 800
	MinViewerEdge = 1024
	MaxViewerEdge = 4096
)

// Format is a preview image format.
type Format string

// Supported preview formats.
const (
	WebP Format = "webp"
	JPEG Format = "jpeg"
)

// Settings control how previews are generated. ViewerEdge is the longest side of
// the viewer preview in pixels. GridEdge is the shortest side of the grid
// preview, so that a square cut from it for the grid keeps full resolution.
type Settings struct {
	Format      Format
	WebPQuality int
	WebPEffort  int
	JPEGQuality int
	GridEdge    int
	ViewerEdge  int
	// Rotation turns photo previews clockwise by 0, 90, 180 or 270 degrees,
	// on top of the EXIF orientation. It is the owner's choice for one photo,
	// not a stored setting, and video posters leave it at 0.
	Rotation int
}

// DefaultSettings returns the settings chosen from the benchmark. A new database
// starts with the same values.
func DefaultSettings() Settings {
	return Settings{Format: WebP, WebPQuality: 75, WebPEffort: 2, JPEGQuality: 80, GridEdge: 400, ViewerEdge: 2048}
}

// Validate returns an error that describes the first setting out of range.
func (s Settings) Validate() error {
	if s.Format != WebP && s.Format != JPEG {
		return fmt.Errorf("format must be %s or %s", WebP, JPEG)
	}
	for _, field := range []struct {
		name          string
		value, lo, hi int
	}{
		{"WebP quality", s.WebPQuality, MinQuality, MaxQuality},
		{"WebP effort", s.WebPEffort, MinWebPEffort, MaxWebPEffort},
		{"JPEG quality", s.JPEGQuality, MinQuality, MaxQuality},
		{"grid preview size", s.GridEdge, MinGridEdge, MaxGridEdge},
		{"viewer preview size", s.ViewerEdge, MinViewerEdge, MaxViewerEdge},
	} {
		if field.value < field.lo || field.value > field.hi {
			return fmt.Errorf("%s must be from %d to %d", field.name, field.lo, field.hi)
		}
	}
	return nil
}

// Preview is an encoded preview image.
type Preview struct {
	Data   []byte
	Width  int
	Height int
}

// Previews holds all previews generated for a photo.
type Previews struct {
	Viewer Preview
	Grid   Preview
}

// Startup initializes libvips. Parallelism comes from running several jobs at
// once, so each job gets one thread. The operation cache stays off, because
// every photo is processed only once.
func Startup() error {
	vips.LoggingSettings(nil, vips.LogLevelWarning)
	if err := vips.Startup(&vips.Config{ConcurrencyLevel: 1}); err != nil {
		return err
	}
	blockUntrustedLoaders()
	disableVipsCache()
	return nil
}

// Shutdown releases libvips.
func Shutdown() {
	vips.Shutdown()
}

// RenderPhoto returns previews and the upright dimensions of their source.
func RenderPhoto(ctx context.Context, path, mime string, settings Settings) (Previews, int, int, error) {
	if storage.IsRAW(mime) {
		return renderRAW(ctx, path, settings)
	}
	width, height, err := Dimensions(path)
	if err != nil {
		return Previews{}, 0, 0, err
	}
	// libvips has read only the header so far.
	if err := checkPixels(width, height); err != nil {
		return Previews{}, 0, 0, fmt.Errorf("%s: %w", path, err)
	}
	previews, err := Render(path, settings)
	return previews, width, height, err
}

// Dimensions returns the size of the photo at path as it is displayed, taking
// the EXIF orientation into account.
func Dimensions(path string) (width, height int, err error) {
	image, err := vips.NewImageFromFile(path)
	if err != nil {
		return 0, 0, fmt.Errorf("load %s: %w", path, err)
	}
	defer image.Close()

	if image.Orientation() >= 5 {
		return image.Height(), image.Width(), nil
	}
	return image.Width(), image.Height(), nil
}

// Render generates the previews of the photo at path. They are upright, in
// sRGB and contain no metadata, so GPS coordinates do not leak through sharing.
//
// The grid preview is made from the viewer preview rather than the original,
// because decoding a HEIC file a second time would be far more expensive.
func Render(path string, settings Settings) (Previews, error) {
	viewerImage, err := vips.NewThumbnailWithSizeFromFile(path, settings.ViewerEdge, settings.ViewerEdge, vips.InterestingNone, vips.SizeDown)
	if err != nil {
		return Previews{}, fmt.Errorf("load %s: %w", path, err)
	}
	defer viewerImage.Close()
	previews, err := renderFrom(viewerImage, settings)
	if err != nil {
		return Previews{}, fmt.Errorf("%s: %w", path, err)
	}
	return previews, nil
}

// render makes the previews of an image held in memory, such as a video's
// poster frame.
func render(data []byte, settings Settings) (Previews, error) {
	viewerImage, err := vips.NewThumbnailWithSizeFromBuffer(data, settings.ViewerEdge, settings.ViewerEdge, vips.InterestingNone, vips.SizeDown)
	if err != nil {
		return Previews{}, fmt.Errorf("load: %w", err)
	}
	defer viewerImage.Close()
	return renderFrom(viewerImage, settings)
}

// renderFrom encodes the viewer preview, already resized, and makes the grid
// preview from it.
func renderFrom(viewerImage *vips.ImageRef, settings Settings) (Previews, error) {
	if settings.Rotation != 0 {
		turned, err := rotated(viewerImage, settings.Rotation)
		if err != nil {
			return Previews{}, err
		}
		defer turned.Close()
		viewerImage = turned
	}
	viewer, err := encode(viewerImage, settings)
	if err != nil {
		return Previews{}, fmt.Errorf("encode viewer preview: %w", err)
	}
	grid, err := RenderGrid(viewer.Data, settings)
	if err != nil {
		return Previews{}, fmt.Errorf("grid preview: %w", err)
	}
	return Previews{Viewer: viewer, Grid: grid}, nil
}

// RenderGrid makes the grid preview from the data of a viewer preview. The
// shortest side becomes GridEdge, and a viewer preview smaller than that keeps
// its size, so a panorama is limited by the viewer preview size.
func RenderGrid(viewer []byte, settings Settings) (Preview, error) {
	source, err := vips.NewImageFromBuffer(viewer)
	if err != nil {
		return Preview{}, fmt.Errorf("load viewer preview: %w", err)
	}
	width, height := source.Width(), source.Height()
	source.Close()

	// The thumbnail fits a box, and the side that must become GridEdge sets it.
	if width >= height {
		height = settings.GridEdge
	} else {
		width = settings.GridEdge
	}
	image, err := vips.NewThumbnailWithSizeFromBuffer(viewer, width, height, vips.InterestingNone, vips.SizeDown)
	if err != nil {
		return Preview{}, fmt.Errorf("resize: %w", err)
	}
	defer image.Close()

	grid, err := encode(image, settings)
	if err != nil {
		return Preview{}, fmt.Errorf("encode: %w", err)
	}
	return grid, nil
}

func encode(image *vips.ImageRef, settings Settings) (Preview, error) {
	var (
		data []byte
		err  error
	)
	switch settings.Format {
	case WebP:
		data, _, err = image.ExportWebp(&vips.WebpExportParams{Quality: settings.WebPQuality, ReductionEffort: settings.WebPEffort, StripMetadata: true})
	case JPEG:
		data, _, err = image.ExportJpeg(&vips.JpegExportParams{Quality: settings.JPEGQuality, StripMetadata: true})
	default:
		err = fmt.Errorf("unknown format %q", settings.Format)
	}
	if err != nil {
		return Preview{}, err
	}
	return Preview{Data: data, Width: image.Width(), Height: image.Height()}, nil
}

// FaceThumbnail renders the normalized face rectangle from an oriented viewer preview.
func FaceThumbnail(viewer []byte, box []float32) ([]byte, error) {
	image, err := vips.NewImageFromBuffer(viewer)
	if err != nil {
		return nil, err
	}
	defer image.Close()
	if len(box) != 4 {
		return nil, fmt.Errorf("invalid face rectangle")
	}
	width, height := image.Width(), image.Height()
	left := min(width-1, max(0, int(box[0]*float32(width))))
	top := min(height-1, max(0, int(box[1]*float32(height))))
	w := min(width-left, max(1, int(box[2]*float32(width))))
	h := min(height-top, max(1, int(box[3]*float32(height))))
	if err = image.ExtractArea(left, top, w, h); err != nil {
		return nil, err
	}
	// Large enough for a card of the people page on a screen of twice the density.
	if edge := max(w, h); edge > 440 {
		if err = image.Resize(440/float64(edge), vips.KernelLinear); err != nil {
			return nil, err
		}
	}
	data, _, err := image.ExportJpeg(&vips.JpegExportParams{Quality: 82, StripMetadata: true})
	return data, err
}

// RotatedSize returns the size of an upright photo turned by rotation degrees.
func RotatedSize(width, height, rotation int) (int, int) {
	if rotation == 90 || rotation == 270 {
		return height, width
	}
	return width, height
}

// rotated returns the image turned clockwise. A thumbnail is read from its
// file in one pass, and a turn reads it out of order, so its pixels, already
// in sRGB, are copied into memory first.
func rotated(image *vips.ImageRef, degrees int) (*vips.ImageRef, error) {
	var angle vips.Angle
	switch degrees {
	case 90:
		angle = vips.Angle90
	case 180:
		angle = vips.Angle180
	case 270:
		angle = vips.Angle270
	default:
		return nil, fmt.Errorf("rotation must be 0, 90, 180 or 270, not %d", degrees)
	}
	pixels, err := image.ToBytes()
	if err != nil {
		return nil, fmt.Errorf("read pixels: %w", err)
	}
	turned, err := vips.NewImageFromMemory(pixels, image.Width(), image.Height(), image.Bands(), image.BandFormat(), image.Interpretation())
	if err != nil {
		return nil, fmt.Errorf("copy pixels: %w", err)
	}
	if err := turned.Rotate(angle); err != nil {
		turned.Close()
		return nil, fmt.Errorf("rotate: %w", err)
	}
	return turned, nil
}

// RotatePreviews turns an existing viewer preview clockwise by degrees and
// makes both previews from it, without decoding the original again.
func RotatePreviews(viewer []byte, degrees int, settings Settings) (Previews, error) {
	image, err := vips.NewImageFromBuffer(viewer)
	if err != nil {
		return Previews{}, fmt.Errorf("load viewer preview: %w", err)
	}
	defer image.Close()
	settings.Rotation = degrees
	return renderFrom(image, settings)
}
