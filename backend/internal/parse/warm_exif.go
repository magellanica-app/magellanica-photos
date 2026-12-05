package parse

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

const maxWarmEXIF = 4 << 20

// warmPool takes connections from disposable-process supervisors on a private volume.
type warmPool struct {
	listener *net.UnixListener
	idle     chan *net.UnixConn
	closed   chan struct{}
	mu       sync.Mutex
	closing  bool
}

func listenWarmPool(path string) (*warmPool, error) {
	if info, err := os.Lstat(path); err == nil && info.Mode()&os.ModeSocket != 0 {
		conn, dialErr := net.DialTimeout("unix", path, 100*time.Millisecond)
		if dialErr == nil {
			conn.Close()
			return nil, fmt.Errorf("warm service socket is already in use")
		}
		if !errors.Is(dialErr, syscall.ECONNREFUSED) {
			return nil, dialErr
		}
		if err := os.Remove(path); err != nil {
			return nil, err
		}
	}
	listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		return nil, err
	}
	if err := os.Chmod(path, 0o600); err != nil {
		listener.Close()
		return nil, err
	}
	warm := &warmPool{listener: listener, idle: make(chan *net.UnixConn, 32), closed: make(chan struct{})}
	go func() {
		defer close(warm.closed)
		for {
			conn, err := listener.AcceptUnix()
			if err != nil {
				return
			}
			warm.release(conn)
		}
	}()
	return warm, nil
}

func (w *warmPool) release(conn *net.UnixConn) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if !w.closing {
		select {
		case w.idle <- conn:
			return
		default:
		}
	}
	conn.Close()
}

func (w *warmPool) close() {
	w.mu.Lock()
	w.closing = true
	w.mu.Unlock()
	w.listener.Close()
	<-w.closed
	for {
		select {
		case conn := <-w.idle:
			conn.Close()
		default:
			return
		}
	}
}

func (w *warmPool) read(ctx context.Context, original *os.File) ([]byte, error) {
	return w.exchange(ctx, original, []byte{'F'}, maxWarmEXIF, 5*time.Second)
}

func (w *warmPool) exchange(ctx context.Context, original *os.File, request []byte, limit int, timeout time.Duration) ([]byte, error) {
	var conn *net.UnixConn
	select {
	case conn = <-w.idle:
	default:
		return nil, errorsNoWarmSlot
	}
	keep := false
	defer func() {
		if keep {
			w.release(conn)
		} else {
			conn.Close()
		}
	}()
	// SCM_RIGHTS shares a file offset. The re-open still refers to the same
	// inode and mount, but gives ExifTool its own offset, even after cancellation.
	input, err := os.Open(fmt.Sprintf("/proc/self/fd/%d", original.Fd()))
	if err != nil {
		return nil, err
	}
	defer input.Close()
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	if err := conn.SetDeadline(time.Now().Add(timeout)); err != nil {
		return nil, err
	}
	nwritten, _, err := conn.WriteMsgUnix(request, syscall.UnixRights(int(input.Fd())), nil)
	if err != nil {
		return nil, err
	}
	if nwritten < len(request) {
		if _, err := conn.Write(request[nwritten:]); err != nil {
			return nil, err
		}
	}
	r := bufio.NewReaderSize(conn, 128)
	start, err := r.ReadSlice('\n')
	if err != nil || string(start) != "START\n" {
		return nil, fmt.Errorf("warm service did not acknowledge the task")
	}
	header, err := r.ReadSlice('\n')
	if err != nil {
		return nil, err
	}
	status, size, ok := strings.Cut(strings.TrimSuffix(string(header), "\n"), " ")
	n, err := strconv.Atoi(size)
	if !ok || err != nil || n < 0 || n > limit {
		return nil, fmt.Errorf("invalid warm service response")
	}
	body := make([]byte, n)
	if _, err := io.ReadFull(r, body); err != nil {
		return nil, err
	}
	keep = stop() && ctx.Err() == nil
	if status != "OK" || len(body) == 0 {
		return nil, fmt.Errorf("warm service returned %q", status)
	}
	return body, nil
}

var errorsNoWarmSlot = errors.New("no warm service slot")
