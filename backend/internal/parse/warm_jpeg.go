package parse

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"os"
	"time"

	"github.com/magellanica-app/magellanica-photos/backend/internal/media"
	"github.com/magellanica-app/magellanica-photos/backend/internal/metadata"
)

const (
	warmJPEGHeader = 40
	maxWarmJPEG    = 16 << 20
)

func (r *Remote) renderWarmJPEG(ctx context.Context, input *os.File, settings media.Settings, tags []byte) (reply, [][]byte, error) {
	meta, err := warmJPEGMetadata(tags)
	if err != nil {
		return reply{}, nil, err
	}
	result, blobs, err := r.drawWarmJPEG(ctx, input, settings)
	result.Metadata = meta
	return result, blobs, err
}

// warmJPEGMetadata reads the tags, and refuses a picture the native renderer does not take.
func warmJPEGMetadata(tags []byte) (metadata.Metadata, error) {
	meta, err := metadata.ReadJSONTags(tags)
	if err == nil && meta.MotionTag != "" {
		err = errors.New("JPEG has an embedded video")
	}
	return meta, err
}

// startedJPEG is a rendering that runs while the metadata is read.
type startedJPEG struct {
	done   chan struct{}
	result func(tags []byte) (reply, [][]byte, error)
}

func (s startedJPEG) wait() { <-s.done }

// startWarmJPEG begins to render. Whether the picture may be taken this way is decided
// when its tags are there; what was rendered for a refused one is dropped.
func (r *Remote) startWarmJPEG(ctx context.Context, input *os.File, settings media.Settings) startedJPEG {
	var (
		drawn reply
		blobs [][]byte
		err   error
	)
	done := make(chan struct{})
	go func() {
		defer close(done)
		drawn, blobs, err = r.drawWarmJPEG(ctx, input, settings)
	}()
	return startedJPEG{done: done, result: func(tags []byte) (reply, [][]byte, error) {
		meta, refused := warmJPEGMetadata(tags)
		if refused != nil {
			return reply{}, nil, refused
		}
		<-done
		drawn.Metadata = meta
		return drawn, blobs, err
	}}
}

// drawWarmJPEG has the native service make the previews and the hash.
func (r *Remote) drawWarmJPEG(ctx context.Context, input *os.File, settings media.Settings) (reply, [][]byte, error) {
	info, err := input.Stat()
	if err != nil {
		return reply{}, nil, err
	}
	// The Go path checks this trailer to discover Huawei Motion Photos without an EXIF tag.
	if info.Size() > 40 {
		var trailer [5]byte
		if _, err := input.ReadAt(trailer[:], info.Size()-20); err != nil {
			return reply{}, nil, err
		}
		if trailer == [5]byte{'L', 'I', 'V', 'E', '_'} {
			return reply{}, nil, errors.New("JPEG may have a Huawei motion trailer")
		}
	}
	req := []byte{'J'}
	for _, value := range []int{settings.ViewerEdge, settings.GridEdge, settings.WebPQuality,
		settings.WebPEffort, settings.Rotation, r.options.MaxMegapixels} {
		req = binary.BigEndian.AppendUint32(req, uint32(value))
	}
	body, err := r.jpeg.exchange(ctx, input, req, maxWarmJPEG, 22*time.Second)
	if err != nil {
		return reply{}, nil, err
	}
	return warmJPEGResponse(body, settings, r.options.MaxMegapixels)
}

func warmJPEGResponse(body []byte, settings media.Settings, maxMegapixels int) (reply, [][]byte, error) {
	invalid := errors.New("invalid warm JPEG response")
	if len(body) < warmJPEGHeader {
		return reply{}, nil, invalid
	}
	u32 := func(offset int) int { return int(binary.BigEndian.Uint32(body[offset:])) }
	width, height := u32(0), u32(4)
	vw, vh, gw, gh := u32(8), u32(12), u32(16), u32(20)
	viewSize, gridSize := u32(32), u32(36)
	if width <= 0 || height <= 0 || uint64(width)*uint64(height) > uint64(maxMegapixels)*1000000 ||
		vw <= 0 || vh <= 0 || gw <= 0 || gh <= 0 || max(vw, vh) > settings.ViewerEdge ||
		gw > vw || gh > vh || viewSize < 12 || gridSize < 12 || viewSize > len(body)-warmJPEGHeader ||
		gridSize != len(body)-warmJPEGHeader-viewSize {
		return reply{}, nil, invalid
	}
	viewer, grid := body[warmJPEGHeader:warmJPEGHeader+viewSize], body[warmJPEGHeader+viewSize:]
	for _, data := range [][]byte{viewer, grid} {
		if !bytes.Equal(data[:4], []byte("RIFF")) || !bytes.Equal(data[8:12], []byte("WEBP")) {
			return reply{}, nil, invalid
		}
	}
	return reply{Kind: kindResult, Width: width, Height: height,
			Viewer: [2]int{vw, vh}, Grid: [2]int{gw, gh}, Hash: binary.BigEndian.Uint64(body[24:])},
		[][]byte{viewer, grid}, nil
}
