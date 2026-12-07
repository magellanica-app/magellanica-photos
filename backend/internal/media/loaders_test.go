package media

import (
	"os"
	"testing"
)

func TestUntrustedLoadersAreBlocked(t *testing.T) {
	// A PPM, which libvips reads with a loader it does not trust.
	if hasLoader(append([]byte("P6\n2 2\n255\n"), make([]byte, 12)...)) {
		t.Error("libvips offers a loader for a PPM")
	}
	for _, name := range []string{"landscape.jpg", "landscape.png", "landscape.webp", "landscape.heic", "landscape.tif"} {
		data, err := os.ReadFile("testdata/" + name)
		if err != nil {
			t.Fatal(err)
		}
		if !hasLoader(data) {
			t.Errorf("libvips offers no loader for %s", name)
		}
	}
}
