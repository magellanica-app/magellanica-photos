package parse

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// processes returns the commands of the processes of the container other than the test.
func processes(t *testing.T) []string {
	t.Helper()
	pids, err := leftOver(nil)
	if err != nil {
		t.Fatal(err)
	}
	var commands []string
	for _, pid := range pids {
		line, _ := os.ReadFile(filepath.Join("/proc", strconv.Itoa(pid), "cmdline"))
		commands = append(commands, strings.TrimSpace(strings.ReplaceAll(string(line), "\x00", " ")))
	}
	return commands
}

// The cleanup after a task ends all it left, among them processes in groups and sessions of their
// own, and leaves those the replica keeps. It signals every process it may, so this runs only as
// the first process of a container: see the test stage of deploy/Dockerfile.
func TestSandboxCleansAroundKeptProcesses(t *testing.T) {
	if os.Getpid() != 1 {
		t.Skip("runs only as the first process of a container")
	}
	scratch, elsewhere := t.TempDir(), t.TempDir()
	clean, err := Sandbox(scratch)
	if err != nil {
		t.Fatal(err)
	}
	start := func(script string) *exec.Cmd {
		cmd := exec.Command("sh", "-c", script)
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		return cmd
	}
	// Stands in for a warm process: it outlives the cleanup, its child does not.
	kept := start("sleep 301 & wait; exec sleep 302")
	start("sleep 303 & setsid sleep 304 & wait")
	start("(sleep 305 &)")
	start("while :; do sleep 306 & sleep 0.01; done")
	time.Sleep(300 * time.Millisecond)

	// The folder of a waiting process, which a task has swapped for a way elsewhere.
	folder := filepath.Join(scratch, "task-waiting")
	if err := os.WriteFile(filepath.Join(elsewhere, "file"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(elsewhere, folder); err != nil {
		t.Fatal(err)
	}

	clean(Kept{Processes: []int{kept.Process.Pid}, Folder: folder})
	time.Sleep(200 * time.Millisecond) // The kept one goes on after its child.

	if left := processes(t); len(left) != 1 || left[0] != "sleep 302" {
		t.Errorf("left %q, want only the kept process", left)
	}
	if info, err := os.Lstat(folder); err != nil || !info.IsDir() {
		t.Errorf("folder of the waiting process: %v, %v", info, err)
	}
	if _, err := os.Stat(filepath.Join(elsewhere, "file")); err != nil {
		t.Errorf("the cleanup followed the link: %v", err)
	}
	// The end of a kept process is for who started it to learn.
	kept.Process.Signal(syscall.SIGKILL)
	if err := sweep([]int{kept.Process.Pid}, time.Second); err != nil {
		t.Fatal(err)
	}
	if err := kept.Wait(); err == nil || !strings.Contains(err.Error(), "killed") {
		t.Errorf("waiting for the kept process: %v", err)
	}
	clean(Kept{})
	if left := processes(t); len(left) != 0 {
		t.Errorf("left %q", left)
	}
}
