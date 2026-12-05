package parse

import (
	"encoding/binary"
	"math"
	"testing"

	"github.com/magellanica-app/magellanica-photos/backend/internal/media"
)

func TestWarmJPEGResponse(t *testing.T) {
	webp := []byte("RIFF\x04\x00\x00\x00WEBP")
	body := make([]byte, warmJPEGHeader)
	for i, value := range []uint32{3000, 2000, 2048, 1365, 600, 400, 0x89abcdef, 0x12345678, uint32(len(webp)), uint32(len(webp))} {
		binary.BigEndian.PutUint32(body[i*4:], value)
	}
	body = append(append(body, webp...), webp...)
	settings := media.DefaultSettings()
	result, blobs, err := warmJPEGResponse(body, settings, 250)
	if err != nil || len(blobs) != 2 || result.Hash != 0x89abcdef12345678 || result.Grid != [2]int{600, 400} {
		t.Fatalf("reply = %+v, %d blobs, %v", result, len(blobs), err)
	}
	for name, modify := range map[string]func([]byte) []byte{
		"truncated": func(data []byte) []byte { return data[:len(data)-1] },
		"oversized": func(data []byte) []byte {
			binary.BigEndian.PutUint32(data[0:], math.MaxUint32)
			binary.BigEndian.PutUint32(data[4:], math.MaxUint32)
			return data
		},
		"wrong format": func(data []byte) []byte { data[warmJPEGHeader+8] = 'X'; return data },
		"invalid blob": func(data []byte) []byte { binary.BigEndian.PutUint32(data[32:], math.MaxUint32); return data },
	} {
		t.Run(name, func(t *testing.T) {
			if _, _, err := warmJPEGResponse(modify(append([]byte(nil), body...)), settings, 250); err == nil {
				t.Fatal("accepted invalid response")
			}
		})
	}
}
