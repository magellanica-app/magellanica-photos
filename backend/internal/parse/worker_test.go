package parse

import (
	"context"
	"os"
	"runtime"
	"testing"
	"time"
)

// A large picture makes the process of a task collect garbage while it reads, which must not
// close the file it was given.
func TestTaskHoldsItsFiles(t *testing.T) {
	reading = func() {
		for range 3 {
			runtime.GC()
			time.Sleep(20 * time.Millisecond) // Time for what closes unused files.
		}
	}
	defer func() { reading = func() {} }()
	f, err := os.Open("../media/testdata/video.mp4")
	if err != nil {
		t.Fatal(err)
	}
	task := message{files: []*os.File{f}}
	f = nil
	result, _ := (&Local{}).perform(context.Background(), request{Op: opProbeVideo, Name: "video.mp4"}, task, t.TempDir())
	if result.Error != "" {
		t.Fatal(result.Error)
	}
}
