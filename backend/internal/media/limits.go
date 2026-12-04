package media

import "fmt"

// maxPixels bounds the images libvips decodes: a small file can declare a picture that takes all
// the memory. It matches RAW_MAX_PIXELS of the RAW decoder, and lets the 200 megapixel pictures
// of phones through. Tests lower it.
var maxPixels int64 = 240_000_000

func checkPixels(width, height int) error {
	if pixels := int64(width) * int64(height); pixels > maxPixels {
		return fmt.Errorf("the picture has %d megapixels, over the limit of %d", pixels/1_000_000, maxPixels/1_000_000)
	}
	return nil
}
