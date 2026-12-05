package parse

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// checkReadOnly makes sure dir is on a mount that cannot be written. A folder that is not there
// has no files to give away.
func checkReadOnly(dir string) error {
	var stat syscall.Statfs_t
	if err := syscall.Statfs(dir, &stat); errors.Is(err, syscall.ENOENT) {
		return nil
	} else if err != nil {
		return fmt.Errorf("look at %s: %w", dir, err)
	}
	const readOnly = 1 // ST_RDONLY
	if stat.Flags&readOnly == 0 {
		return fmt.Errorf("%s must be a read-only mount: a replica of the media service could write what it is given from there", dir)
	}
	return nil
}

// sweepTime is how long ending the processes of a task may take.
const sweepTime = 5 * time.Second

// Sandbox prepares the first process of a media container to be a replica, and returns what
// cleans up after a task there: it ends every other process but those kept and empties the
// folders that can be written. If it cannot, the replica exits, which ends the container with all
// in it. It refuses to run anywhere else, as there it would end the processes of the user.
func Sandbox(scratch string) (clean func(Kept), err error) {
	if os.Getpid() != 1 {
		return nil, errors.New("the media service runs only as the first process of its container, without init")
	}
	// Processes of the same user, which the tasks are, cannot read the token from this one.
	if _, _, errno := syscall.Syscall(syscall.SYS_PRCTL, syscall.PR_SET_DUMPABLE, 0, 0); errno != 0 {
		return nil, fmt.Errorf("hide the process from its tasks: %w", errno)
	}
	empty := func(dir string) {
		entries, _ := os.ReadDir(dir)
		for _, entry := range entries {
			os.RemoveAll(filepath.Join(dir, entry.Name()))
		}
	}
	empty(scratch)
	return func(kept Kept) {
		err := sweep(kept.Processes, sweepTime)
		if err == nil {
			empty(scratch)
			empty("/dev/shm")
			// Made anew, whatever a task has put in its place.
			if kept.Folder != "" {
				err = os.Mkdir(kept.Folder, 0o700)
			}
		}
		if err != nil {
			slog.Error("clean up after a task", "error", err)
			os.Exit(1)
		}
	}, nil
}

// sweep ends every process of the container but its first, which calls it, and those in keep.
// While it looks for them, all are stopped, so that none can start another unseen.
func sweep(keep []int, within time.Duration) error {
	// Elsewhere, the signals below would reach every process of the user.
	if os.Getpid() != 1 {
		return errors.New("not the first process of a container")
	}
	deadline := time.Now().Add(within)
	for {
		if err := syscall.Kill(-1, syscall.SIGSTOP); err != nil && err != syscall.ESRCH {
			return fmt.Errorf("stop the processes: %w", err)
		}
		left, err := leftOver(keep)
		for _, pid := range left {
			syscall.Kill(pid, syscall.SIGKILL)
		}
		for _, pid := range keep {
			syscall.Kill(pid, syscall.SIGCONT)
		}
		// Only those found, so that the end of a kept process is left for who waits for it.
		// One that is not a child of this process yet becomes one when its parent ends.
		for _, pid := range left {
			var status syscall.WaitStatus
			syscall.Wait4(pid, &status, syscall.WNOHANG, nil)
		}
		if err != nil {
			return fmt.Errorf("look for the processes: %w", err)
		}
		if len(left) == 0 {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("processes %v remained", left)
		}
		time.Sleep(time.Millisecond)
	}
}

// leftOver returns the processes that have to end or be waited for: all but this one and those in
// keep. One that has ended and is for a kept process to wait for does nothing more.
func leftOver(keep []int) ([]int, error) {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return nil, err
	}
	var left []int
	for _, entry := range entries {
		pid, err := strconv.Atoi(entry.Name())
		if err != nil || pid == os.Getpid() || slices.Contains(keep, pid) {
			continue
		}
		stat, err := os.ReadFile("/proc/" + entry.Name() + "/stat")
		if errors.Is(err, os.ErrNotExist) || errors.Is(err, syscall.ESRCH) {
			continue
		}
		if err != nil {
			return left, err
		}
		// The state and the parent follow the name, which may itself hold brackets and spaces.
		fields := strings.Fields(string(stat[strings.LastIndexByte(string(stat), ')')+1:]))
		if len(fields) < 2 {
			return left, fmt.Errorf("process %d: unexpected status", pid)
		}
		if parent, _ := strconv.Atoi(fields[1]); fields[0] == "Z" && slices.Contains(keep, parent) {
			continue
		}
		left = append(left, pid)
	}
	return left, nil
}
