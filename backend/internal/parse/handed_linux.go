package parse

import (
	"fmt"
	"os"
	"runtime"
	"syscall"
)

// hide keeps other processes of the same user, such as one left by an earlier task, from reading
// this process: its memory, its environment and its open files. A program started from here is
// not hidden.
func hide() error {
	if _, _, errno := syscall.Syscall(syscall.SYS_PRCTL, syscall.PR_SET_DUMPABLE, 0, 0); errno != 0 {
		return fmt.Errorf("hide the process: %w", errno)
	}
	return nil
}

// processLimits returns the resource limits of a process, or nothing if it is gone.
func processLimits(pid int) string {
	limits, _ := os.ReadFile(fmt.Sprintf("/proc/%d/limits", pid))
	return string(limits)
}

// handOn gives the open file the descriptor at, which every program started from here keeps. A
// program cannot open the files of a hidden process, so it reads the descriptor it was given.
func handOn(f *os.File, at int) error {
	if _, _, errno := syscall.Syscall(syscall.SYS_FCNTL, uintptr(at), syscall.F_GETFD, 0); errno != syscall.EBADF {
		return fmt.Errorf("descriptor %d is already in use", at)
	}
	// Without O_CLOEXEC, unlike the descriptor f came with.
	err := syscall.Dup3(int(f.Fd()), at, 0)
	runtime.KeepAlive(f)
	if err != nil {
		return fmt.Errorf("hand on %s: %w", f.Name(), err)
	}
	return nil
}
