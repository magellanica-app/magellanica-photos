package parse

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/magellanica-app/magellanica-photos/backend/internal/media"
	"github.com/magellanica-app/magellanica-photos/backend/internal/storage"
)

// ErrNoReplica says no replica of the reading service took the task: nothing was read, so
// the file is not at fault.
var ErrNoReplica = errors.New("the media service is not available")

// ErrLost says a replica went away with the task, as when it is restarted or updated. The file
// is worth another try, though not for ever: a file might be what stops a replica.
var ErrLost = errors.New("the media service dropped the task")

// Mount is a folder of files that are read, and where the application opens them: a read-only
// mount of the same files. A replica is of the same user as the application, so only a read-only
// mount keeps it from opening a file it was given again for writing.
type Mount struct {
	Dir      string
	ReadOnly string
}

// RemoteOptions sets up a Remote.
type RemoteOptions struct {
	// Socket is where the replicas connect. They mount its folder read-only.
	Socket string
	// Token is what a replica proves it knows.
	Token string
	// Warm has the replicas keep their warm processes, and asks those about a file first, until
	// SetWarm changes it. A replica without them leaves the file to the process of a task.
	Warm bool
	// Mounts are the folders whose files are read.
	Mounts []Mount
	// MaxMegapixels is the largest picture that is decoded; zero means 250.
	MaxMegapixels int
	// RequireReadOnly refuses a read-only mount that can be written. Tests have no mounts.
	RequireReadOnly bool
	// BackgroundWait and InteractiveWait bound the wait for a free replica; zero means 30 and 5
	// seconds.
	BackgroundWait, InteractiveWait time.Duration
}

// Remote reads files in replicas of the media service, which connect to it: one connection is one
// replica ready for one task. They get open files and previews, and answer with what they read.
type Remote struct {
	options  RemoteOptions
	listener *net.UnixListener
	// native counts the JPEG files whose previews came from a warm renderer.
	native atomic.Int64

	mu   sync.Mutex
	idle []*replica
	// background and interactive wait for a replica, the interactive ones first.
	background, interactive []chan *replica
	busy, busyBackground    int
	// most is the largest number of replicas seen at once.
	most int
	// warm is what a replica is told when it connects.
	warm bool
	// seen is when a replica was last here, or when this began to listen.
	seen time.Time
}

// replicaGap is how long there may be no replica before the service counts as not connected: a
// replica is away for a moment after each task and when the warm processes are switched.
const replicaGap = 15 * time.Second

// Connected tells whether a replica of the media service is there, or was a moment ago.
func (r *Remote) Connected() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.idle)+r.busy > 0 || time.Since(r.seen) < replicaGap
}

var _ Parser = (*Remote)(nil)

// replica is a connection on which one task can be sent.
type replica struct {
	conn *net.UnixConn
	// warm is what it was told when it connected.
	warm bool
	// answer receives the reply, or the error of a connection that ended, also while idle.
	answer chan answer
}

type answer struct {
	message message
	err     error
}

// Listen starts to take replicas.
func Listen(options RemoteOptions) (*Remote, error) {
	if len(options.Token) < 16 {
		return nil, errors.New("the token of the media service needs at least 16 characters")
	}
	if options.RequireReadOnly {
		for _, mount := range options.Mounts {
			if err := checkReadOnly(mount.ReadOnly); err != nil {
				return nil, err
			}
		}
	}
	if options.MaxMegapixels == 0 {
		options.MaxMegapixels = 250
	}
	if options.BackgroundWait == 0 {
		options.BackgroundWait = 30 * time.Second
	}
	if options.InteractiveWait == 0 {
		options.InteractiveWait = 5 * time.Second
	}
	if err := os.Remove(options.Socket); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: options.Socket, Net: "unix"})
	if err != nil {
		return nil, fmt.Errorf("listen for the media service: %w", err)
	}
	if err := os.Chmod(options.Socket, 0o600); err != nil {
		listener.Close()
		return nil, err
	}
	r := &Remote{options: options, listener: listener, warm: options.Warm, seen: time.Now()}
	go r.accept()
	return r, nil
}

// Close stops taking replicas and drops the idle ones.
func (r *Remote) Close() {
	r.listener.Close()
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, idle := range r.idle {
		idle.conn.Close()
	}
	r.idle = nil
}

// SetWarm turns the warm processes of the replicas on or off. A replica learns it when it
// connects, so the idle ones are dropped to connect again, and a busy one does after its task.
func (r *Remote) SetWarm(on bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.warm == on {
		return
	}
	r.warm = on
	for _, idle := range r.idle {
		idle.conn.Close()
	}
	r.idle = nil
	r.seen = time.Now()
}

func (r *Remote) warming() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.warm
}

func (r *Remote) accept() {
	// A process that has no token can connect, so the unproven connections are few.
	unproven := make(chan struct{}, 32)
	for {
		conn, err := r.listener.AcceptUnix()
		if errors.Is(err, net.ErrClosed) {
			return
		}
		if err != nil {
			slog.Warn("accept a media replica", "error", err)
			time.Sleep(time.Second)
			continue
		}
		select {
		case unproven <- struct{}{}:
		default:
			conn.Close()
			continue
		}
		go func() {
			defer func() { <-unproven }()
			warm, err := r.prove(conn)
			if err != nil {
				slog.Warn("refuse a connection to the media socket", "error", err)
				conn.Close()
				return
			}
			r.add(&replica{conn: conn, warm: warm, answer: make(chan answer, 1)})
		}()
	}
}

// prove has a new connection show that it knows the token, and then tells it whether to keep
// warm processes, which it returns.
func (r *Remote) prove(conn *net.UnixConn) (bool, error) {
	if err := conn.SetDeadline(time.Now().Add(handshakeTimeout)); err != nil {
		return false, err
	}
	nonce := make([]byte, 32)
	if _, err := rand.Read(nonce); err != nil {
		return false, err
	}
	if _, err := conn.Write(nonce); err != nil {
		return false, err
	}
	proof := make([]byte, sha256.Size)
	if _, err := io.ReadFull(conn, proof); err != nil {
		return false, err
	}
	if !hmac.Equal(proof, prove(r.options.Token, nonce)) {
		return false, errors.New("wrong token")
	}
	warm := r.warming()
	mode := []byte{0}
	if warm {
		mode[0] = 1
	}
	if _, err := conn.Write(mode); err != nil {
		return false, err
	}
	return warm, conn.SetDeadline(time.Time{})
}

func prove(token string, nonce []byte) []byte {
	mac := hmac.New(sha256.New, []byte(token))
	mac.Write(nonce)
	return mac.Sum(nil)
}

// add makes a replica ready, and watches its connection for the answer or its end.
func (r *Remote) add(ready *replica) {
	r.mu.Lock()
	if ready.warm != r.warm {
		// Changed since it was told: it connects again.
		r.mu.Unlock()
		ready.conn.Close()
		return
	}
	r.idle = append(r.idle, ready)
	r.most = max(r.most, len(r.idle)+r.busy)
	r.dispatch()
	r.mu.Unlock()
	go func() {
		m, err := receive(ready.conn, false)
		r.mu.Lock()
		if i := slices.Index(r.idle, ready); i >= 0 {
			r.idle = slices.Delete(r.idle, i, i+1)
			r.seen = time.Now()
		}
		r.mu.Unlock()
		if err != nil {
			ready.conn.Close()
		}
		ready.answer <- answer{m, err}
	}()
}

// dispatch gives idle replicas to those waiting. The caller holds r.mu. Background work leaves
// one replica of several to what somebody waits for.
func (r *Remote) dispatch() {
	for len(r.idle) > 0 {
		var waiter chan *replica
		background := false
		switch {
		case len(r.interactive) > 0:
			waiter, r.interactive = r.interactive[0], r.interactive[1:]
		case len(r.background) > 0 && r.busyBackground < max(1, r.most-1):
			waiter, r.background = r.background[0], r.background[1:]
			background = true
		default:
			return
		}
		ready := r.idle[0]
		r.idle = r.idle[1:]
		r.busy++
		if background {
			r.busyBackground++
		}
		waiter <- ready
	}
}

// acquire waits for a replica; release gives up the place, as the connection is used once.
func (r *Remote) acquire(ctx context.Context, interactive bool) (*replica, func(), error) {
	waiter := make(chan *replica, 1)
	wait := r.options.BackgroundWait
	queue := &r.background
	if interactive {
		wait, queue = r.options.InteractiveWait, &r.interactive
	}
	release := func() {
		r.mu.Lock()
		defer r.mu.Unlock()
		r.busy--
		r.seen = time.Now()
		if !interactive {
			r.busyBackground--
		}
		r.dispatch()
	}
	r.mu.Lock()
	*queue = append(*queue, waiter)
	r.dispatch()
	r.mu.Unlock()
	timer := time.NewTimer(wait)
	defer timer.Stop()
	var err error
	select {
	case ready := <-waiter:
		return ready, release, nil
	case <-timer.C:
		err = ErrNoReplica
		r.mu.Lock()
		if len(r.idle)+r.busy == 0 {
			// Jobs wait without an error of their own, so this is where it shows.
			slog.Warn("no replica of the media service is connected: pictures and videos wait")
		}
		r.mu.Unlock()
	case <-ctx.Done():
		err = ctx.Err()
	}
	r.mu.Lock()
	*queue = slices.DeleteFunc(*queue, func(other chan *replica) bool { return other == waiter })
	r.mu.Unlock()
	select {
	case ready := <-waiter: // It came as the wait ended.
		return ready, release, nil
	default:
		return nil, nil, err
	}
}

// errExited says the process that read a file ended without a result. The file is the likely
// cause, but a host out of memory ends such a process first, so it is tried again, and fails
// once its attempts are used up.
type errExited struct{ name, how string }

func (e errExited) Error() string {
	return fmt.Sprintf("read %s: the reading process ended: %s", e.name, e.how)
}

// do sends one task to a replica and returns its answer.
func (r *Remote) do(ctx context.Context, interactive bool, req request, blobs [][]byte, files []*os.File, sent func()) (reply, [][]byte, error) {
	req.MaxMegapixels = r.options.MaxMegapixels
	for attempt := 1; ; attempt++ {
		ready, release, err := r.acquire(ctx, interactive)
		if err != nil {
			if sent != nil {
				sent()
			}
			return reply{}, nil, err
		}
		if err := send(ready.conn, req, blobs, files); err != nil {
			// It went away while idle and has read nothing: another one takes the task.
			ready.conn.Close()
			release()
			if attempt < 3 {
				continue
			}
			if sent != nil {
				sent()
			}
			return reply{}, nil, fmt.Errorf("%w: %v", ErrLost, err)
		}
		if sent != nil {
			sent()
		}
		defer release()
		// Closing the connection is how a task is cancelled.
		defer ready.conn.Close()
		select {
		case <-ctx.Done():
			return reply{}, nil, ctx.Err()
		case got := <-ready.answer:
			if got.err != nil {
				return reply{}, nil, fmt.Errorf("%w: %v", ErrLost, got.err)
			}
			var result reply
			if err := json.Unmarshal(got.message.header, &result); err != nil {
				return reply{}, nil, fmt.Errorf("%w: %v", ErrLost, err)
			}
			switch result.Kind {
			case kindResult:
				return result, got.message.blobs, nil
			case kindExited:
				return reply{}, nil, errExited{req.Name, result.Error}
			}
			return reply{}, nil, fmt.Errorf("%w: an answer of kind %q", ErrLost, result.Kind)
		}
	}
}

func (result reply) err() error {
	if result.Error == "" {
		return nil
	}
	if result.ToolMissing {
		return toolMissing(result.Error)
	}
	return errors.New(result.Error)
}

type toolMissing string

func (e toolMissing) Error() string { return string(e) }

func textError(text string) error {
	if text == "" {
		return nil
	}
	return errors.New(text)
}

// open opens the file at path on its read-only mount. No step of the path may be a link, or one
// in a library folder could give a user the file of another. The check is of the file that was
// opened, so a link made meanwhile does not pass it.
func (r *Remote) open(path string) (*os.File, error) {
	for _, mount := range r.options.Mounts {
		if mount.Dir == "" {
			continue
		}
		relative, err := filepath.Rel(mount.Dir, path)
		if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
			continue
		}
		root, err := filepath.EvalSymlinks(mount.ReadOnly)
		if err != nil {
			return nil, err
		}
		expected := filepath.Join(root, relative)
		f, err := os.OpenFile(expected, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
		if errors.Is(err, syscall.ELOOP) {
			return nil, fmt.Errorf("%s: %w", path, storage.ErrUnsafeSource)
		}
		if err != nil {
			return nil, err
		}
		opened, err := os.Readlink(fmt.Sprintf("/proc/self/fd/%d", f.Fd()))
		if err == nil && opened != expected {
			err = fmt.Errorf("%s: %w", path, storage.ErrUnsafeSource)
		}
		if err == nil {
			var info fs.FileInfo
			if info, err = f.Stat(); err == nil && !info.Mode().IsRegular() {
				err = fmt.Errorf("%s: %w", path, storage.ErrUnsafeSource)
			}
		}
		if err != nil {
			f.Close()
			return nil, err
		}
		return f, nil
	}
	return nil, fmt.Errorf("%s is outside the folders the media service reads", path)
}

// onFile does a task that reads the file at path.
func (r *Remote) onFile(ctx context.Context, interactive bool, req request, path string, also ...*os.File) (reply, [][]byte, error) {
	f, err := r.open(path)
	if err != nil {
		return reply{}, nil, err
	}
	defer f.Close()
	req.Name = path
	var blobs [][]byte
	if req.Op == opOriginal && r.warming() {
		result, answer, tags, err := r.readWarm(ctx, req, f)
		if err != nil || result.Kind != "" {
			return result, answer, err
		}
		// The process of a task does the rest, with the metadata already read if there is any.
		if len(tags) > 0 {
			blobs = [][]byte{tags}
		}
	}
	result, answer, err := r.do(ctx, interactive, req, blobs, append([]*os.File{f}, also...), nil)
	return result, answer, err
}

// readWarm asks the warm processes of a replica about a file. It returns a whole result, or
// one with no kind and what metadata there is, or the error of a task that cannot go on.
func (r *Remote) readWarm(ctx context.Context, req request, f *os.File) (reply, [][]byte, []byte, error) {
	warm := req
	warm.Op = opWarm
	if req.Mime == "image/jpeg" && req.Settings.Format == media.WebP {
		trailer, err := huaweiTrailer(f)
		if err != nil {
			return reply{}, nil, nil, err
		}
		warm.Render = !trailer
	}
	answered, blobs, err := r.do(ctx, false, warm, nil, []*os.File{f}, nil)
	if ctx.Err() != nil {
		return reply{}, nil, nil, ctx.Err()
	}
	if errors.Is(err, ErrNoReplica) {
		return reply{}, nil, nil, err
	}
	if err == nil {
		err = answered.err()
	}
	if err != nil {
		slog.Debug("fall back from the warm processes", "error", err)
		return reply{}, nil, nil, nil
	}
	tags := blob(blobs, 0)
	if !warm.Render || len(tags) == 0 || len(blob(blobs, 1)) == 0 {
		return reply{}, nil, tags, nil
	}
	result, previews, err := warmJPEG(tags, blob(blobs, 1), req.Settings, r.options.MaxMegapixels)
	if err != nil {
		slog.Debug("fall back from the warm renderer", "error", err)
		return reply{}, nil, tags, nil
	}
	r.native.Add(1)
	slog.Debug("render JPEG with warm libvips")
	return result, previews, nil, nil
}

func blob(blobs [][]byte, i int) []byte {
	if i < len(blobs) {
		return blobs[i]
	}
	return nil
}

func previews(result reply, blobs [][]byte) media.Previews {
	return media.Previews{
		Viewer: media.Preview{Data: blob(blobs, 0), Width: result.Viewer[0], Height: result.Viewer[1]},
		Grid:   media.Preview{Data: blob(blobs, 1), Width: result.Grid[0], Height: result.Grid[1]},
	}
}

// Original implements Parser. A RAW file whose process ended, as for want of memory, is read once
// more for the preview the camera put in it, even a small one.
func (r *Remote) Original(ctx context.Context, task Task) (Result, error) {
	req := request{Op: opOriginal, Mime: task.Mime, Settings: task.Settings, EmbeddedOnly: task.EmbeddedOnly}
	result, blobs, err := r.onFile(ctx, false, req, task.Path)
	var exited errExited
	if errors.As(err, &exited) && storage.IsRAW(task.Mime) && !task.EmbeddedOnly {
		slog.Warn("read only the preview in a RAW file", "path", task.Path, "error", err)
		req.EmbeddedOnly = true
		result, blobs, err = r.onFile(ctx, false, req, task.Path)
	}
	if err != nil {
		return Result{}, err
	}
	read := Result{
		Metadata: result.Metadata, MetadataErr: textError(result.MetadataErr),
		Width: result.Width, Height: result.Height, Video: result.Video,
		MotionErr: textError(result.MotionErr), Hash: result.Hash, HashErr: textError(result.HashErr),
	}
	if len(read.Metadata.Tags) > 0 && !json.Valid(read.Metadata.Tags) {
		return Result{}, fmt.Errorf("%w: tags that are not JSON", ErrLost)
	}
	if err := result.err(); err != nil {
		return read, err
	}
	read.Previews = previews(result, blobs)
	if result.HasMotion {
		read.Motion = blob(blobs, 2)
	}
	return read, nil
}

// ExtractMotion implements Parser.
func (r *Remote) ExtractMotion(ctx context.Context, path, tag string) ([]byte, error) {
	result, blobs, err := r.onFile(ctx, false, request{Op: opExtractMotion, Tag: tag}, path)
	if err == nil {
		err = result.err()
	}
	if err != nil {
		return nil, err
	}
	return blob(blobs, 0), nil
}

// ProbeVideo implements Parser.
func (r *Remote) ProbeVideo(ctx context.Context, path string) (media.Video, error) {
	result, _, err := r.onFile(ctx, false, request{Op: opProbeVideo}, path)
	if err == nil {
		err = result.err()
	}
	return result.Video, err
}

// Remux implements Parser. The replica writes into a file the application makes, and the
// application moves it into place.
func (r *Remote) Remux(ctx context.Context, in, out string) error {
	if err := os.MkdirAll(filepath.Dir(out), 0o750); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(out), ".tmp-*.mov")
	if err != nil {
		return fmt.Errorf("create temporary file: %w", err)
	}
	defer tmp.Close()
	defer os.Remove(tmp.Name()) // Fails harmlessly once the file has been moved.
	result, _, err := r.onFile(ctx, false, request{Op: opRemux}, in, tmp)
	if err == nil {
		err = result.err()
	}
	if err != nil {
		return err
	}
	if info, err := tmp.Stat(); err != nil || info.Size() == 0 {
		return fmt.Errorf("repackage %s: nothing was written", in)
	}
	if err := os.Rename(tmp.Name(), out); err != nil {
		return fmt.Errorf("move the repackaged video into place: %w", err)
	}
	return nil
}

// RemuxTo implements Parser. The replica writes into a pipe, which the application copies to w.
func (r *Remote) RemuxTo(ctx context.Context, in string, w io.Writer) error {
	f, err := r.open(in)
	if err != nil {
		return err
	}
	defer f.Close()
	read, write, err := os.Pipe()
	if err != nil {
		return err
	}
	copied := make(chan error, 1)
	go func() {
		_, err := io.Copy(w, read)
		// With the reading end closed, ffmpeg stops.
		read.Close()
		copied <- err
	}()
	// The application's end of the pipe is closed once the replica has its own, so the copy
	// ends when ffmpeg does.
	closeWrite := sync.OnceFunc(func() { write.Close() })
	defer closeWrite()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	result, _, err := r.do(ctx, true, request{Op: opRemuxTo, Name: in}, nil, []*os.File{f, write}, closeWrite)
	if err != nil {
		read.Close() // A replica that is gone may have left ffmpeg writing.
	}
	copyErr := <-copied
	if err == nil {
		err = result.err()
	}
	if err == nil {
		err = copyErr
	}
	return err
}

// RenderGrid implements Parser.
func (r *Remote) RenderGrid(ctx context.Context, viewer []byte, settings media.Settings) (media.Preview, error) {
	result, blobs, err := r.do(ctx, false, request{Op: opRenderGrid, Name: "a preview", Settings: settings}, [][]byte{viewer}, nil, nil)
	if err == nil {
		err = result.err()
	}
	if err != nil {
		return media.Preview{}, err
	}
	return media.Preview{Data: blob(blobs, 0), Width: result.Grid[0], Height: result.Grid[1]}, nil
}

// RotatePreviews implements Parser.
func (r *Remote) RotatePreviews(ctx context.Context, viewer []byte, degrees int, settings media.Settings) (Rotated, error) {
	req := request{Op: opRotate, Name: "a preview", Degrees: degrees, Settings: settings}
	result, blobs, err := r.do(ctx, true, req, [][]byte{viewer}, nil, nil)
	if err == nil {
		err = result.err()
	}
	if err != nil {
		return Rotated{}, err
	}
	return Rotated{Previews: previews(result, blobs), Hash: result.Hash, HashErr: textError(result.HashErr)}, nil
}

// FaceThumbnail implements Parser.
func (r *Remote) FaceThumbnail(ctx context.Context, viewer []byte, box []float32) ([]byte, error) {
	result, blobs, err := r.do(ctx, true, request{Op: opFace, Name: "a preview", Box: box}, [][]byte{viewer}, nil, nil)
	if err == nil {
		err = result.err()
	}
	if err != nil {
		return nil, err
	}
	return blob(blobs, 0), nil
}

// Hash implements Parser.
func (r *Remote) Hash(ctx context.Context, viewer []byte) (uint64, error) {
	result, _, err := r.do(ctx, false, request{Op: opHash, Name: "a preview"}, [][]byte{viewer}, nil, nil)
	if err == nil {
		err = result.err()
	}
	return result.Hash, err
}
