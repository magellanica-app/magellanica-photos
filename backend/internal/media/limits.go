package media

import "fmt"

// maxPixels bounds the pictures that are decoded: a small file can declare a picture that takes
// all the memory. Pictures over the default, such as the full 200 megapixels of a phone, need the setting raised. The RAW decoder
// keeps to it too, and to RAW_MAX_PIXELS of its own.
var maxPixels int64 = 100_000_000

// SetMaxMegapixels changes the limit. Call it before any picture is processed.
func SetMaxMegapixels(megapixels int) {
	maxPixels = int64(megapixels) * 1_000_000
}

func checkPixels(width, height int) error {
	if pixels := int64(width) * int64(height); pixels > maxPixels {
		return fmt.Errorf("the picture has %d megapixels, over the limit of %d", pixels/1_000_000, maxPixels/1_000_000)
	}
	return nil
}
