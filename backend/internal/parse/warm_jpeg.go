package parse

import (
	"bytes"
	"encoding/binary"
	"errors"

	"github.com/magellanica-app/magellanica-photos/backend/internal/media"
	"github.com/magellanica-app/magellanica-photos/backend/internal/metadata"
)

const warmJPEGHeader = 40

// warmJPEG judges what a replica says its warm processes answered: the tags as exiftool gives
// them and the rendering. It takes a picture only with both, and refuses one with a video, which
// the renderer does not take out.
func warmJPEG(tags, rendered []byte, settings media.Settings, maxMegapixels int) (reply, [][]byte, error) {
	meta, err := metadata.ReadJSONTags(tags)
	if err == nil && meta.MotionTag != "" {
		err = errors.New("JPEG has an embedded video")
	}
	if err != nil {
		return reply{}, nil, err
	}
	result, blobs, err := warmJPEGResponse(rendered, settings, maxMegapixels)
	result.Metadata = meta
	return result, blobs, err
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
