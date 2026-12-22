package ingest

import (
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/magellanica-app/magellanica-photos/backend/internal/disk"
)

// A request may not say how long it is, so the bytes are counted as they arrive.
func TestRoomReader(t *testing.T) {
	if got, err := io.ReadAll(&roomReader{r: strings.NewReader("12345"), left: 5}); err != nil || string(got) != "12345" {
		t.Errorf("exactly the room: %q, %v", got, err)
	}
	if _, err := io.ReadAll(&roomReader{r: strings.NewReader("12345"), left: 4}); !errors.Is(err, disk.ErrNoSpace) {
		t.Errorf("one byte too many: %v", err)
	}
}
