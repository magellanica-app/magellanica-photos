package parse

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/magellanica-app/magellanica-photos/backend/internal/media"
)

// Replica is one replica of the media service. It keeps one process ready for the next task,
// with the libraries started, and ends it with the task. The replica itself reads no file: it
// passes messages between the application and that process.
type Replica struct {
	Socket string
	Token  string
	// Scratch is where each process gets a folder for temporary files.
	Scratch string
	// Command starts a process that calls ServeTask.
	Command func() *exec.Cmd
	// Clean ends what a task has left behind, after its process: see Sandbox.
	Clean func(Kept)
	// Warm are the processes kept to read JPEG files faster; none if nil.
	Warm *Warm

	warm warmProcesses
}

// Kept is what the cleanup after a task leaves behind it.
type Kept struct {
	// Processes are those the replica started that go on to later tasks. Whatever they start
	// ends with the task.
	Processes []int
	// Folder is the folder of temporary files of a process that waits for the next task. It is
	// emptied like the rest.
	Folder string
}

// child is the process of the next task.
type child struct {
	cmd     *exec.Cmd
	conn    *net.UnixConn
	scratch string
}

// Run serves tasks until ctx ends.
func (r *Replica) Run(ctx context.Context) error {
	r.warm = newWarmProcesses(r.Warm)
	var spare *child
	defer func() {
		if spare != nil {
			r.end(spare)
		}
		r.warm.stop()
	}()
	pause := func() {
		select {
		case <-ctx.Done():
		case <-time.After(time.Second):
		}
	}
	for ctx.Err() == nil {
		r.warm.ensure(ctx, r.Scratch)
		if spare == nil {
			started, err := r.start(ctx)
			if ctx.Err() != nil && err != nil {
				break
			}
			if err != nil {
				// Without a process, no task is asked for, so no file is blamed.
				slog.Error("start the process of a task", "error", err)
				pause()
				continue
			}
			spare = started
		}
		conn, err := r.connect(ctx)
		if err != nil {
			slog.Debug("connect to the application", "error", err)
			pause()
			continue
		}
		stop := context.AfterFunc(ctx, func() { conn.Close() })
		task, err := receive(conn, true)
		if err != nil {
			// The application stopped while this replica waited; the process has read nothing.
			stop()
			conn.Close()
			pause()
			continue
		}
		var req request
		if json.Unmarshal(task.header, &req) == nil && req.Op == opWarmJPEG {
			r.serveWarm(conn, r.warm, spare, req, task)
		} else {
			r.serve(conn, spare, task)
			spare = nil // Ended with its task.
		}
		stop()
		conn.Close()
	}
	return nil
}

func (r *Replica) start(ctx context.Context) (*child, error) {
	begin := time.Now()
	timing := mediaTaskTimings()
	scratch, err := os.MkdirTemp(r.Scratch, "task-*")
	if err != nil {
		return nil, err
	}
	conn, theirs, err := socketPair()
	if err != nil {
		os.RemoveAll(scratch)
		return nil, err
	}
	defer theirs.Close()
	cmd := r.Command()
	// Nothing of the replica's environment, so not the token. No home, where a tool would read
	// settings that an earlier task could have written.
	cmd.Env = append(cmd.Env, "PATH="+os.Getenv("PATH"), "HOME=/nonexistent", "TMPDIR="+scratch,
		"MALLOC_ARENA_MAX=2")
	if timing {
		cmd.Env = append(cmd.Env, "MEDIA_TASK_TIMINGS=1")
	}
	cmd.ExtraFiles = []*os.File{theirs}
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	started := &child{cmd: cmd, conn: conn, scratch: scratch}
	spawn := time.Now()
	if err := cmd.Start(); err != nil {
		started.conn.Close()
		os.RemoveAll(scratch)
		return nil, err
	}
	spawned := time.Now()
	theirs.Close()
	stop := context.AfterFunc(ctx, func() { started.conn.Close() })
	defer stop()
	started.conn.SetDeadline(time.Now().Add(time.Minute))
	ready, err := receive(started.conn, false)
	var answer reply
	if err == nil {
		err = json.Unmarshal(ready.header, &answer)
	}
	if err == nil && answer.Kind != kindReady {
		err = fmt.Errorf("it said %q", answer.Kind)
	}
	if err != nil {
		how := r.end(started)
		return nil, fmt.Errorf("the process did not become ready: %w (%s)", err, how)
	}
	started.conn.SetDeadline(time.Time{})
	if timing {
		ready := time.Now()
		slog.Info("media task startup",
			"prepare_us", spawn.Sub(begin).Microseconds(),
			"spawn_us", spawned.Sub(spawn).Microseconds(),
			"wait_ready_us", ready.Sub(spawned).Microseconds(),
			"startup_us", ready.Sub(begin).Microseconds())
	}
	return started, nil
}

func mediaTaskTimings() bool {
	return os.Getenv("MEDIA_TASK_TIMINGS") == "1"
}

type taskCPU struct {
	user, system int64
}

func sampleTaskCPU() taskCPU {
	var usage syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &usage); err != nil {
		slog.Warn("read media task CPU time", "error", err)
		return taskCPU{}
	}
	return taskCPU{usage.Utime.Nano() / int64(time.Microsecond), usage.Stime.Nano() / int64(time.Microsecond)}
}

// socketPair makes a connection to a process about to be started, which gets the file.
func socketPair() (*net.UnixConn, *os.File, error) {
	fds, err := syscall.Socketpair(syscall.AF_UNIX, syscall.SOCK_STREAM, 0)
	if err != nil {
		return nil, nil, err
	}
	syscall.CloseOnExec(fds[0])
	syscall.CloseOnExec(fds[1])
	ours, theirs := os.NewFile(uintptr(fds[0]), "ours"), os.NewFile(uintptr(fds[1]), "theirs")
	defer ours.Close()
	conn, err := net.FileConn(ours)
	if err != nil {
		theirs.Close()
		return nil, nil, err
	}
	return conn.(*net.UnixConn), theirs, nil
}

// end kills the process of a task with all it started and returns how it ended.
func (r *Replica) end(c *child) string {
	started := time.Now()
	syscall.Kill(-c.cmd.Process.Pid, syscall.SIGKILL)
	how := "it ended"
	if err := c.cmd.Wait(); err != nil {
		how = err.Error()
	}
	c.conn.Close()
	if r.Clean != nil {
		r.Clean(Kept{Processes: r.warm.running()})
	}
	if err := os.RemoveAll(c.scratch); err != nil {
		slog.Warn("remove the temporary files of a task", "error", err)
	}
	if mediaTaskTimings() {
		slog.Info("media task cleanup", "cleanup_us", time.Since(started).Microseconds())
	}
	return how
}

// serve passes a task to the process and its answer back. The application sends nothing more on
// the connection, so its end means the task is no longer wanted.
func (r *Replica) serve(conn *net.UnixConn, c *child, task message) {
	err := send(c.conn, task.header, task.blobs, task.files)
	task.closeFiles()
	answered := make(chan answer, 1)
	if err != nil {
		answered <- answer{err: err}
	} else {
		go func() {
			m, err := receive(c.conn, false)
			answered <- answer{m, err}
		}()
	}
	cancelled := make(chan struct{})
	go func() {
		conn.Read(make([]byte, 1))
		close(cancelled)
	}()
	select {
	case <-cancelled:
		r.end(c)
	case got := <-answered:
		if got.err != nil {
			// It has ended by itself, as when killed for want of memory.
			err = send(conn, reply{Kind: kindExited, Error: r.end(c)}, nil, nil)
		} else {
			// Ended first: the next task must not start beside it.
			r.end(c)
			err = send(conn, got.message.header, got.message.blobs, nil)
		}
		if err != nil {
			slog.Debug("answer the application", "error", err)
		}
	}
}

func (r *Replica) connect(ctx context.Context) (*net.UnixConn, error) {
	var dialer net.Dialer
	dialed, err := dialer.DialContext(ctx, "unix", r.Socket)
	if err != nil {
		return nil, err
	}
	conn := dialed.(*net.UnixConn)
	conn.SetDeadline(time.Now().Add(handshakeTimeout))
	nonce := make([]byte, 32)
	if _, err = io.ReadFull(conn, nonce); err == nil {
		_, err = conn.Write(prove(r.Token, nonce))
	}
	if err != nil {
		conn.Close()
		return nil, err
	}
	conn.SetDeadline(time.Time{})
	return conn, nil
}

// ServeTask is the process of one task: it starts the libraries, says it is ready, reads the one
// task from the replica, which is file 3, and answers.
func ServeTask() error {
	// When memory runs out, this process and its tools go first, not the replica.
	if err := os.WriteFile("/proc/self/oom_score_adj", []byte("1000"), 0o644); err != nil {
		slog.Debug("raise the score of the process for the memory killer", "error", err)
	}
	// After the line above, as a hidden process cannot write its own score.
	if err := hide(); err != nil {
		return err
	}
	// The tools started from here must not have the socket.
	syscall.CloseOnExec(3)
	file := os.NewFile(3, "replica")
	generic, err := net.FileConn(file)
	if err != nil {
		return err
	}
	file.Close()
	conn := generic.(*net.UnixConn)
	scratch := os.Getenv("TMPDIR")
	// The limit comes with the task.
	// An exiftool started now would not get the files of the task, which come later.
	local, err := NewLocal(Options{ScratchDir: scratch, MaxMegapixels: 1, deferMetadata: true})
	if err != nil {
		return err
	}
	timing := mediaTaskTimings()
	if timing {
		cpu := sampleTaskCPU()
		slog.Info("media task startup CPU", "startup_user_us", cpu.user, "startup_system_us", cpu.system,
			"startup_cpu_us", cpu.user+cpu.system)
	}
	if err := send(conn, reply{Kind: kindReady}, nil, nil); err != nil {
		return err
	}
	task, err := receive(conn, true)
	if errors.Is(err, io.EOF) || errors.Is(err, fs.ErrClosed) {
		return nil
	}
	if err != nil {
		return err
	}
	var req request
	if err := json.Unmarshal(task.header, &req); err != nil {
		return err
	}
	media.SetMaxMegapixels(req.MaxMegapixels)
	var before taskCPU
	if timing {
		before = sampleTaskCPU()
	}
	result, blobs := local.perform(context.Background(), req, task, scratch)
	if timing {
		after := sampleTaskCPU()
		user, system := after.user-before.user, after.system-before.system
		slog.Info("media task processing CPU", "op", req.Op, "processing_user_us", user,
			"processing_system_us", system, "processing_cpu_us", user+system)
	}
	return send(conn, result, blobs, nil)
}

// The descriptors the files of a task are handed on to the tools with: far above those a process
// opens by itself.
const (
	originalFD = 100
	copyFD     = 101
)

// link hands the open file on to the tools as descriptor at, and gives it a path in dir with the
// extension of its name, which some tools go by. In whichever process follows the path, it leads
// to that process's own descriptor.
func link(dir, role, name string, f *os.File, at int) (string, error) {
	if err := handOn(f, at); err != nil {
		return "", err
	}
	path := filepath.Join(dir, role+filepath.Ext(name))
	if err := os.Symlink(fmt.Sprintf("/proc/self/fd/%d", at), path); err != nil {
		syscall.Close(at)
		return "", err
	}
	return path, nil
}

// reading is where tests collect garbage: the paths are made and nothing is read yet.
var reading = func() {}

// perform reads what req asks for from the files and blobs of task, which it closes. The tools
// get the files as descriptors that stay open until it returns.
func (l *Local) perform(ctx context.Context, req request, task message, dir string) (reply, [][]byte) {
	defer task.closeFiles()
	var in, out string
	var err error
	if len(task.files) > 0 {
		if in, err = link(dir, "original", req.Name, task.files[0], originalFD); err == nil {
			defer syscall.Close(originalFD)
		}
	}
	if err == nil && len(task.files) > 1 && req.Op == opRemux {
		if out, err = link(dir, "copy", ".mov", task.files[1], copyFD); err == nil {
			defer syscall.Close(copyFD)
		}
	}
	var pipe *os.File
	if req.Op == opRemuxTo && len(task.files) > 1 {
		pipe = task.files[1]
	}
	if err != nil {
		return reply{Kind: kindResult, Error: err.Error()}, nil
	}
	return l.read(ctx, req, in, out, pipe, blob(task.blobs, 0))
}

// read reads from the paths and the preview that perform has made ready.
func (l *Local) read(ctx context.Context, req request, in, out string, pipe *os.File, viewer []byte) (reply, [][]byte) {
	reading()
	result := reply{Kind: kindResult}
	var err error
	// Errors name the file as the application knows it.
	text := func(err error) string {
		if err == nil {
			return ""
		}
		if in == "" {
			return err.Error()
		}
		return strings.ReplaceAll(err.Error(), in, req.Name)
	}
	var blobs [][]byte
	keep := func(p media.Previews) {
		result.Viewer = [2]int{p.Viewer.Width, p.Viewer.Height}
		result.Grid = [2]int{p.Grid.Width, p.Grid.Height}
		blobs = [][]byte{p.Viewer.Data, p.Grid.Data}
	}
	switch req.Op {
	case opOriginal:
		var read Result
		read, err = l.original(ctx, Task{Path: in, Mime: req.Mime, Settings: req.Settings, EmbeddedOnly: req.EmbeddedOnly}, viewer)
		result.Metadata, result.MetadataErr = read.Metadata, text(read.MetadataErr)
		result.Width, result.Height, result.Video = read.Width, read.Height, read.Video
		result.MotionErr, result.Hash, result.HashErr = text(read.MotionErr), read.Hash, text(read.HashErr)
		if err == nil {
			keep(read.Previews)
			if len(read.Motion)+len(read.Previews.Viewer.Data)+len(read.Previews.Grid.Data) > maxBlobs {
				// The photo is kept without its motion rather than not at all.
				read.Motion, result.MotionErr = nil, "the video of the motion photo is too large to pass on"
			}
			if read.Motion != nil {
				result.HasMotion = true
				blobs = append(blobs, read.Motion)
			}
		}
	case opExtractMotion:
		var data []byte
		data, err = l.ExtractMotion(ctx, in, req.Tag)
		blobs = [][]byte{data}
	case opProbeVideo:
		result.Video, err = l.ProbeVideo(ctx, in)
	case opRemux:
		err = media.RemuxInto(ctx, in, out)
	case opRemuxTo:
		if pipe == nil {
			err = errors.New("no file to write to")
			break
		}
		err = l.RemuxTo(ctx, in, pipe)
	case opRenderGrid:
		var grid media.Preview
		grid, err = l.RenderGrid(ctx, viewer, req.Settings)
		result.Grid = [2]int{grid.Width, grid.Height}
		blobs = [][]byte{grid.Data}
	case opRotate:
		var rotated Rotated
		rotated, err = l.RotatePreviews(ctx, viewer, req.Degrees, req.Settings)
		result.Hash, result.HashErr = rotated.Hash, text(rotated.HashErr)
		keep(rotated.Previews)
	case opFace:
		var data []byte
		data, err = l.FaceThumbnail(ctx, viewer, req.Box)
		blobs = [][]byte{data}
	case opHash:
		result.Hash, err = l.Hash(ctx, viewer)
	default:
		err = fmt.Errorf("unknown task %q", req.Op)
	}
	if err != nil {
		result.Error, result.ToolMissing = text(err), media.ToolMissing(err)
		blobs = nil
	}
	size := 0
	for _, b := range blobs {
		size += len(b)
	}
	if size > maxBlobs {
		result.Error, blobs = "the result is too large to pass on", nil
	}
	return result, blobs
}
