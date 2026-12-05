package parse

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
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

// The tools read the files of a task from descriptors they are given, as they cannot open those
// of its hidden process. Run as root, this does not show whether they could.
func TestTaskHandsItsFilesOn(t *testing.T) {
	f, err := os.Open("../media/testdata/video.mp4")
	if err != nil {
		t.Fatal(err)
	}
	reading = func() {
		out, err := exec.Command("sh", "-c", "head -c 12 /proc/self/fd/100 | tail -c 8").Output()
		if err != nil || !strings.HasPrefix(string(out), "ftyp") {
			t.Errorf("a program started during the task read %q: %v", out, err)
		}
	}
	defer func() { reading = func() {} }()
	dir := t.TempDir()
	(&Local{}).perform(context.Background(), request{Op: opProbeVideo, Name: "video.mp4"}, message{files: []*os.File{f}}, dir)
	if _, err := os.Stat(filepath.Join(dir, "original.mp4")); err == nil {
		t.Error("the descriptor stayed open after the task")
	}
}
