package parse

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// A zygote is a process a replica keeps between tasks, which has loaded a library and forks a
// process of its own for each file. It reads no file itself: it gets an open one, starts its
// child on it and passes on what the child answers.

const (
	// maxWarmEXIF and maxWarmJPEG bound what a zygote may answer.
	maxWarmEXIF = 4 << 20
	maxWarmJPEG = 16 << 20
	// zygoteStart is how long a zygote may take to be ready, zygoteRetry how long a replica goes
	// on without one that could not start.
	zygoteStart = 30 * time.Second
	zygoteRetry = time.Minute
)

type zygote struct {
	name    string
	command []string

	// cmd and conn are set while the process runs, which is until stop.
	cmd  *exec.Cmd
	conn *net.UnixConn
	// limits are those of the process when it became ready.
	limits string
	failed time.Time
}

func (z *zygote) running() bool { return z != nil && z.cmd != nil }

// ensure starts the process, unless it runs. A process of a task may change the limits of one
// of its own user, which the children forked for later files would have too: such a process is
// started afresh.
func (z *zygote) ensure(ctx context.Context, tmp string) {
	if z.running() {
		if limits := processLimits(z.cmd.Process.Pid); limits == z.limits {
			return
		}
		slog.Warn("the limits of a warm process changed", "process", z.name)
		z.stop()
	}
	if !z.failed.IsZero() && time.Since(z.failed) < zygoteRetry {
		return
	}
	if err := z.start(ctx, tmp); err != nil && ctx.Err() == nil {
		z.failed = time.Now()
		slog.Warn("start a warm process", "process", z.name, "error", err)
	}
}

func (z *zygote) start(ctx context.Context, tmp string) error {
	ours, theirs, err := socketPair()
	if err != nil {
		return err
	}
	cmd := exec.Command(z.command[0], z.command[1:]...)
	// Nothing of the replica's environment, so not the token: every child holds a copy of it.
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=/nonexistent", "TMPDIR=" + tmp, "LC_ALL=C",
		"MALLOC_ARENA_MAX=2"}
	cmd.ExtraFiles = []*os.File{theirs}
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	err = cmd.Start()
	theirs.Close()
	if err != nil {
		ours.Close()
		return err
	}
	z.cmd, z.conn = cmd, ours
	stop := context.AfterFunc(ctx, func() { ours.Close() })
	defer stop()
	ours.SetDeadline(time.Now().Add(zygoteStart))
	var ready [6]byte
	if _, err := io.ReadFull(ours, ready[:]); err != nil || string(ready[:]) != "READY\n" {
		how := z.stop()
		return fmt.Errorf("it did not become ready: %v (%s)", err, how)
	}
	// Without them, a change made by a task would go unnoticed: see ensure.
	if z.limits = processLimits(cmd.Process.Pid); z.limits == "" {
		z.stop()
		return errors.New("its limits cannot be read")
	}
	return nil
}

// stop ends the process and returns how it ended. Only here is it waited for, so until then no
// other process can have its number.
func (z *zygote) stop() string {
	if !z.running() {
		return "it was not running"
	}
	syscall.Kill(-z.cmd.Process.Pid, syscall.SIGKILL)
	how := "it ended"
	if err := z.cmd.Wait(); err != nil {
		how = err.Error()
	}
	z.conn.Close()
	z.cmd, z.conn = nil, nil
	return how
}

// exchange gives the process a file with request and returns what it answers. When healthy is
// false, the connection is no longer in step and the process has to be stopped: a late answer
// would be taken for that of the next file.
func (z *zygote) exchange(ctx context.Context, original *os.File, request []byte, limit int, timeout time.Duration) (body []byte, healthy bool, err error) {
	// SCM_RIGHTS shares a file offset. The re-open still refers to the same inode and mount,
	// but gives each child an offset of its own.
	input, err := os.Open(fmt.Sprintf("/proc/self/fd/%d", original.Fd()))
	if err != nil {
		return nil, true, err
	}
	defer input.Close()
	conn := z.conn
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer func() {
		if !stop() {
			healthy = false
		}
	}()
	if err := conn.SetDeadline(time.Now().Add(timeout)); err != nil {
		return nil, false, err
	}
	written, _, err := conn.WriteMsgUnix(request, syscall.UnixRights(int(input.Fd())), nil)
	if err == nil && written < len(request) {
		_, err = conn.Write(request[written:])
	}
	if err != nil {
		return nil, false, err
	}
	r := bufio.NewReaderSize(conn, 128)
	start, err := r.ReadSlice('\n')
	if err != nil || string(start) != "START\n" {
		return nil, false, errors.New("the warm process did not take the file")
	}
	header, err := r.ReadSlice('\n')
	if err != nil {
		return nil, false, err
	}
	status, size, ok := strings.Cut(strings.TrimSuffix(string(header), "\n"), " ")
	n, err := strconv.Atoi(size)
	if !ok || err != nil || n < 0 || n > limit {
		return nil, false, errors.New("invalid answer of a warm process")
	}
	body = make([]byte, n)
	if _, err := io.ReadFull(r, body); err != nil {
		return nil, false, err
	}
	if r.Buffered() > 0 {
		return nil, false, errors.New("a warm process sent more than its answer")
	}
	if status != "OK" || n == 0 {
		return nil, true, fmt.Errorf("the warm process answered %q", status)
	}
	return body, true, nil
}
