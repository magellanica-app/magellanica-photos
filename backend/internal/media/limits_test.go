package media

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
)

func TestPixelLimit(t *testing.T) {
	width, height, err := Dimensions("testdata/landscape.jpg")
	if err != nil {
		t.Fatal(err)
	}
	old := maxPixels
	t.Cleanup(func() { maxPixels = old })

	maxPixels = int64(width) * int64(height)
	if _, _, _, err := RenderPhoto(context.Background(), "testdata/landscape.jpg", "image/jpeg", DefaultSettings()); err != nil {
		t.Errorf("a photo at the limit: %v", err)
	}
	maxPixels--
	_, _, _, err = RenderPhoto(context.Background(), "testdata/landscape.jpg", "image/jpeg", DefaultSettings())
	if err == nil || !strings.Contains(err.Error(), "over the limit") {
		t.Errorf("a photo over the limit: %v", err)
	}

	// A sensor over the limit is not decoded.
	maxPixels = 1
	path, err := filepath.Abs("testdata/rotated.dng")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := decodeRAW(path, DefaultSettings()); err == nil || !strings.Contains(err.Error(), "safe decode size") {
		t.Errorf("a sensor over the limit: %v", err)
	}
}
