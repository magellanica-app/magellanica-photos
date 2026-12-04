package parse

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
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

// Sandbox prepares the first process of a media container to be a replica, and returns what
// cleans up after a task there: it ends every other process and empties the folders that can be
// written. It refuses to run anywhere else, as there it would end the processes of the user.
func Sandbox(scratch string) (clean func(), err error) {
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
	return func() {
		syscall.Kill(-1, syscall.SIGKILL)
		for {
			var status syscall.WaitStatus
			if _, err := syscall.Wait4(-1, &status, 0, nil); err != nil && err != syscall.EINTR {
				break
			}
		}
		empty(scratch)
		empty("/dev/shm")
	}, nil
}
