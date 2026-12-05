package parse_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/magellanica-app/magellanica-photos/backend/internal/media"
	"github.com/magellanica-app/magellanica-photos/backend/internal/parse"
	"github.com/magellanica-app/magellanica-photos/backend/internal/storage"
)

const testToken = "a token of the tests"

// TestMain lets the test binary be the process of a task.
func TestMain(m *testing.M) {
	switch os.Getenv("PARSE_TEST_TASK") {
	case "":
		os.Exit(m.Run())
	case "serve":
		if err := parse.ServeTask(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		os.Exit(0)
	}
}

var local = sync.OnceValue(func() *parse.Local {
	l, err := parse.NewLocal(parse.Options{ScratchDir: os.TempDir(), MaxMegapixels: 250})
	if err != nil {
		panic(err)
	}
	return l
})

type service struct {
	remote  *parse.Remote
	library string
	// tasks gets each process of a task as it starts.
	tasks chan *exec.Cmd
	stop  func()
}

// start runs a Remote with replicas in this process, whose tasks run in processes of their own.
func start(t *testing.T, replicas int, options parse.RemoteOptions) service {
	t.Helper()
	// A path of a socket must be short.
	dir, err := os.MkdirTemp("", "media")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	library, err := filepath.Abs("../media/testdata")
	if err != nil {
		t.Fatal(err)
	}
	options.Socket = filepath.Join(dir, "s")
	options.Token = testToken
	if options.Mounts == nil {
		options.Mounts = []parse.Mount{{Dir: library, ReadOnly: library}, {Dir: dir, ReadOnly: dir}}
	}
	remote, err := parse.Listen(options)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	tasks := make(chan *exec.Cmd, 1000)
	var done sync.WaitGroup
	for range replicas {
		replica := &parse.Replica{
			Socket: options.Socket, Token: testToken, Scratch: t.TempDir(),
			Command: func() *exec.Cmd {
				cmd := exec.Command(os.Args[0])
				// Collecting garbage all the time, as a large picture makes the process do, closes
				// any file that nothing holds on to.
				cmd.Env = []string{"PARSE_TEST_TASK=serve", "GOGC=1"}
				tasks <- cmd
				return cmd
			},
		}
		done.Go(func() { replica.Run(ctx) })
	}
	stop := sync.OnceFunc(func() {
		cancel()
		done.Wait()
	})
	t.Cleanup(func() {
		stop()
		remote.Close()
	})
	return service{remote: remote, library: library, tasks: tasks, stop: stop}
}

func message(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

// The replicas must read every file as the application itself does.
func TestRemoteReadsLikeLocal(t *testing.T) {
	s := start(t, 2, parse.RemoteOptions{})
	ctx := context.Background()
	mimes := map[string]string{".jpg": "image/jpeg", ".png": "image/png", ".webp": "image/webp", ".heic": "image/heic",
		".dng": "image/x-adobe-dng", ".mp4": "video/mp4", ".mov": "video/quicktime", ".py": "image/jpeg"}
	files, err := os.ReadDir(s.library)
	if err != nil {
		t.Fatal(err)
	}
	var viewer []byte
	for _, file := range files {
		mime, ok := mimes[filepath.Ext(file.Name())]
		if !ok {
			continue
		}
		t.Run(file.Name(), func(t *testing.T) {
			task := parse.Task{Path: filepath.Join(s.library, file.Name()), Mime: mime, Settings: media.DefaultSettings()}
			want, wantErr := local().Original(ctx, task)
			got, gotErr := s.remote.Original(ctx, task)
			if message(wantErr) != message(gotErr) {
				t.Errorf("error %q, want %q", message(gotErr), message(wantErr))
			}
			if string(got.Metadata.Tags) != string(want.Metadata.Tags) {
				t.Errorf("tags %s, want %s", got.Metadata.Tags, want.Metadata.Tags)
			}
			if got.Metadata.MotionTag != want.Metadata.MotionTag || got.Metadata.ContentIdentifier != want.Metadata.ContentIdentifier ||
				fmt.Sprint(got.Metadata.TakenAt) != fmt.Sprint(want.Metadata.TakenAt) {
				t.Errorf("metadata %+v, want %+v", got.Metadata, want.Metadata)
			}
			if message(got.MetadataErr) != message(want.MetadataErr) || message(got.MotionErr) != message(want.MotionErr) {
				t.Errorf("warnings %v %v, want %v %v", got.MetadataErr, got.MotionErr, want.MetadataErr, want.MotionErr)
			}
			if wantErr != nil {
				return
			}
			if got.Width != want.Width || got.Height != want.Height || !reflect.DeepEqual(got.Video, want.Video) || got.Hash != want.Hash {
				t.Errorf("read %dx%d %+v %x, want %dx%d %+v %x", got.Width, got.Height, got.Video, got.Hash, want.Width, want.Height, want.Video, want.Hash)
			}
			if !bytes.Equal(got.Previews.Viewer.Data, want.Previews.Viewer.Data) || !bytes.Equal(got.Previews.Grid.Data, want.Previews.Grid.Data) ||
				got.Previews.Grid.Width != want.Previews.Grid.Width {
				t.Errorf("previews differ")
			}
			if !bytes.Equal(got.Motion, want.Motion) {
				t.Errorf("motion of %d bytes, want %d", len(got.Motion), len(want.Motion))
			}
			if file.Name() == "landscape.jpg" {
				viewer = got.Previews.Viewer.Data
			}
		})
	}

	grid, err := s.remote.RenderGrid(ctx, viewer, media.DefaultSettings())
	wantGrid, _ := local().RenderGrid(ctx, viewer, media.DefaultSettings())
	if err != nil || !bytes.Equal(grid.Data, wantGrid.Data) {
		t.Errorf("grid: %v", err)
	}
	rotated, err := s.remote.RotatePreviews(ctx, viewer, 90, media.DefaultSettings())
	wantRotated, _ := local().RotatePreviews(ctx, viewer, 90, media.DefaultSettings())
	if err != nil || !bytes.Equal(rotated.Previews.Viewer.Data, wantRotated.Previews.Viewer.Data) || rotated.Hash != wantRotated.Hash {
		t.Errorf("rotate: %v", err)
	}
	box := []float32{0.2, 0.2, 0.3, 0.3}
	face, err := s.remote.FaceThumbnail(ctx, viewer, box)
	wantFace, _ := local().FaceThumbnail(ctx, viewer, box)
	if err != nil || !bytes.Equal(face, wantFace) {
		t.Errorf("face: %v", err)
	}
	hash, err := s.remote.Hash(ctx, viewer)
	wantHash, _ := local().Hash(ctx, viewer)
	if err != nil || hash != wantHash {
		t.Errorf("hash: %v", err)
	}

	motion := filepath.Join(s.library, "motion.jpg")
	data, err := s.remote.ExtractMotion(ctx, motion, "MotionPhotoVideo")
	wantData, _ := local().ExtractMotion(ctx, motion, "MotionPhotoVideo")
	if err != nil || !bytes.Equal(data, wantData) {
		t.Errorf("motion: %v", err)
	}
	clip := filepath.Join(s.library, "video.mp4")
	video, err := s.remote.ProbeVideo(ctx, clip)
	wantVideo, _ := local().ProbeVideo(ctx, clip)
	if err != nil || !reflect.DeepEqual(video, wantVideo) {
		t.Errorf("probe: %+v, %v", video, err)
	}
	var streamed, wantStreamed bytes.Buffer
	if err := s.remote.RemuxTo(ctx, clip, &streamed); err != nil {
		t.Fatal(err)
	}
	if err := local().RemuxTo(ctx, clip, &wantStreamed); err != nil || !bytes.Equal(streamed.Bytes(), wantStreamed.Bytes()) {
		t.Errorf("streamed %d bytes, want %d: %v", streamed.Len(), wantStreamed.Len(), err)
	}
}

// A file the replica writes is moved into place by the application, within a mount it knows.
func TestRemoteRemux(t *testing.T) {
	s := start(t, 1, parse.RemoteOptions{})
	ctx := context.Background()
	dir := t.TempDir()
	out, want := filepath.Join(dir, "copy.mov"), filepath.Join(dir, "want.mov")
	clip := filepath.Join(s.library, "video.mp4")
	if err := s.remote.Remux(ctx, clip, out); err != nil {
		t.Fatal(err)
	}
	if err := local().Remux(ctx, clip, want); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(out)
	wanted, _ := os.ReadFile(want)
	if len(got) == 0 || !bytes.Equal(got, wanted) {
		t.Errorf("copy of %d bytes, want %d", len(got), len(wanted))
	}
}

func TestRemoteRefusesLinks(t *testing.T) {
	folder := t.TempDir()
	s := start(t, 1, parse.RemoteOptions{Mounts: []parse.Mount{{Dir: folder, ReadOnly: folder}}})
	secret := filepath.Join(t.TempDir(), "secret.jpg")
	if err := os.WriteFile(secret, []byte("another user's"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(secret, filepath.Join(folder, "file.jpg")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Dir(secret), filepath.Join(folder, "dir")); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{filepath.Join(folder, "file.jpg"), filepath.Join(folder, "dir", "secret.jpg")} {
		if _, err := s.remote.ProbeVideo(context.Background(), path); !errors.Is(err, storage.ErrUnsafeSource) {
			t.Errorf("%s: %v", path, err)
		}
	}
	if _, err := s.remote.ProbeVideo(context.Background(), secret); err == nil || !strings.Contains(err.Error(), "outside") {
		t.Errorf("outside the mounts: %v", err)
	}
}

func TestRemoteWithoutReplicas(t *testing.T) {
	s := start(t, 0, parse.RemoteOptions{BackgroundWait: 100 * time.Millisecond, InteractiveWait: 100 * time.Millisecond})
	ctx := context.Background()
	_, err := s.remote.Hash(ctx, []byte("x"))
	if !errors.Is(err, parse.ErrNoReplica) || !parse.Unavailable(err) {
		t.Errorf("hash: %v", err)
	}
	if err := s.remote.RemuxTo(ctx, filepath.Join(s.library, "video.mp4"), &bytes.Buffer{}); !errors.Is(err, parse.ErrNoReplica) {
		t.Errorf("stream: %v", err)
	}
}

// slowWriter takes the first bytes and then none until released.
type slowWriter struct {
	started chan struct{}
	release chan struct{}
	once    sync.Once
}

func (w *slowWriter) Write(b []byte) (int, error) {
	w.once.Do(func() { close(w.started) })
	<-w.release
	return 0, errors.New("the visitor left")
}

// A process that is killed, as for want of memory, and a replica that is stopped are told
// apart, both are worth another try, and the next task has a new process.
func TestRemoteLosesProcesses(t *testing.T) {
	s := start(t, 1, parse.RemoteOptions{BackgroundWait: 10 * time.Second})
	ctx := context.Background()
	first := <-s.tasks
	if _, err := s.remote.Hash(ctx, []byte("not a picture")); err == nil || parse.Unavailable(err) {
		t.Fatalf("an unreadable preview: %v", err)
	}
	second := <-s.tasks
	if first == second {
		t.Fatal("a process served two tasks")
	}
	time.Sleep(time.Second) // It becomes ready.
	if err := second.Process.Signal(syscall.SIGSTOP); err != nil {
		t.Fatal(err)
	}
	failed := make(chan error, 1)
	go func() {
		_, err := s.remote.Hash(ctx, []byte("x"))
		failed <- err
	}()
	time.Sleep(300 * time.Millisecond)
	second.Process.Kill()
	if err := <-failed; err == nil || !parse.Unavailable(err) || errors.Is(err, parse.ErrLost) || !strings.Contains(err.Error(), "ended") {
		t.Errorf("a killed process: %v", err)
	}

	third := <-s.tasks
	time.Sleep(time.Second)
	third.Process.Signal(syscall.SIGSTOP)
	go func() {
		_, err := s.remote.Hash(ctx, []byte("x"))
		failed <- err
	}()
	time.Sleep(300 * time.Millisecond)
	go s.stop()
	if err := <-failed; !errors.Is(err, parse.ErrLost) {
		t.Errorf("a stopped replica: %v", err)
	}
}

// A task that is no longer wanted ends, and its replica takes the next.
func TestRemoteCancel(t *testing.T) {
	s := start(t, 1, parse.RemoteOptions{BackgroundWait: 10 * time.Second})
	<-s.tasks
	w := &slowWriter{started: make(chan struct{}), release: make(chan struct{})}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- s.remote.RemuxTo(ctx, filepath.Join(s.library, "video.mp4"), w) }()
	<-w.started
	cancel()
	close(w.release)
	if err := <-done; err == nil {
		t.Error("a cancelled download succeeded")
	}
	if _, err := s.remote.ProbeVideo(context.Background(), filepath.Join(s.library, "video.mp4")); err != nil {
		t.Error(err)
	}
}

// The application's limit on pictures holds in the replicas, which have none of their own.
func TestRemoteLimitsPictures(t *testing.T) {
	s := start(t, 1, parse.RemoteOptions{MaxMegapixels: 1})
	path := filepath.Join(s.library, "large.jpg")
	_, err := s.remote.Original(context.Background(), parse.Task{Path: path, Mime: "image/jpeg", Settings: media.DefaultSettings()})
	if err == nil || parse.Unavailable(err) || !strings.Contains(err.Error(), "megapixel") {
		t.Errorf("a large picture: %v", err)
	}
}

func TestRemoteJPEGWithWarmEXIF(t *testing.T) {
	t.Setenv("MEDIA_DEFER_EXIFTOOL", "1")
	socket := filepath.Join(t.TempDir(), "exif")
	s := start(t, 1, parse.RemoteOptions{WarmEXIFSocket: socket})
	peer, err := net.DialUnix("unix", nil, &net.UnixAddr{Name: socket, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	defer peer.Close()
	peer.SetDeadline(time.Now().Add(5 * time.Second))
	answered := make(chan error, 1)
	go func() {
		var command [1]byte
		control := make([]byte, syscall.CmsgSpace(4))
		_, n, _, _, err := peer.ReadMsgUnix(command[:], control)
		if err != nil {
			answered <- err
			return
		}
		messages, err := syscall.ParseSocketControlMessage(control[:n])
		if err != nil || len(messages) != 1 || command[0] != 'F' {
			answered <- fmt.Errorf("invalid warm request: %q, %v", command, err)
			return
		}
		fds, err := syscall.ParseUnixRights(&messages[0])
		if err != nil || len(fds) != 1 {
			answered <- fmt.Errorf("invalid warm descriptor: %v", err)
			return
		}
		input := os.NewFile(uintptr(fds[0]), "jpeg")
		defer input.Close()
		tool := exec.Command("exiftool", "-config", "", "-n", "-j", "-")
		tool.Stdin = input
		body, err := tool.Output()
		if err == nil {
			_, err = fmt.Fprintf(peer, "START\nOK %d\n%s", len(body), body)
		}
		answered <- err
	}()
	task := parse.Task{
		Path: filepath.Join(s.library, "huawei.jpg"),
		Mime: "image/jpeg", Settings: media.DefaultSettings(),
	}
	ctx := context.Background()
	want, err := local().Original(ctx, task)
	if err != nil {
		t.Fatal(err)
	}
	got, err := s.remote.Original(ctx, task)
	if err := <-answered; err != nil {
		t.Fatal(err)
	}
	if err != nil || !bytes.Equal(got.Metadata.Tags, want.Metadata.Tags) ||
		len(got.Motion) == 0 || !bytes.Equal(got.Motion, want.Motion) ||
		!bytes.Equal(got.Previews.Viewer.Data, want.Previews.Viewer.Data) {
		t.Fatalf("warm JPEG changed metadata, motion, or preview: %v", err)
	}
}

// warmPeer plays one warm service: it takes the connection and one request with a file.
func warmPeer(t *testing.T, socket string, length int) (*net.UnixConn, func() (*os.File, error)) {
	t.Helper()
	peer, err := net.DialUnix("unix", nil, &net.UnixAddr{Name: socket, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { peer.Close() })
	peer.SetDeadline(time.Now().Add(5 * time.Second))
	return peer, func() (*os.File, error) {
		request := make([]byte, length)
		control := make([]byte, syscall.CmsgSpace(4))
		read, n, _, _, err := peer.ReadMsgUnix(request, control)
		if err != nil {
			return nil, err
		}
		if _, err := io.ReadFull(peer, request[read:]); err != nil {
			return nil, err
		}
		messages, err := syscall.ParseSocketControlMessage(control[:n])
		if err != nil || len(messages) != 1 {
			return nil, fmt.Errorf("invalid warm request: %v", err)
		}
		fds, err := syscall.ParseUnixRights(&messages[0])
		if err != nil || len(fds) != 1 {
			return nil, fmt.Errorf("invalid warm descriptor: %v", err)
		}
		return os.NewFile(uintptr(fds[0]), "jpeg"), nil
	}
}

// With parallel rendering the renderer is asked before the metadata is there. A Motion Photo,
// which only its metadata tells, still takes the ordinary path.
func TestRemoteJPEGRendersWhileReadingMetadata(t *testing.T) {
	t.Setenv("MEDIA_DEFER_EXIFTOOL", "1")
	dir := t.TempDir()
	exifSocket, jpegSocket := filepath.Join(dir, "exif"), filepath.Join(dir, "jpeg")
	s := start(t, 1, parse.RemoteOptions{WarmEXIFSocket: exifSocket, WarmJPEGSocket: jpegSocket, WarmJPEGParallel: true})
	exif, takeExif := warmPeer(t, exifSocket, 1)
	renderer, takeJPEG := warmPeer(t, jpegSocket, 25)

	for deadline := time.Now().Add(5 * time.Second); !s.remote.WarmReady(); time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the warm services were not taken")
		}
	}

	// What the native renderer would answer; no picture of the fixture looks like this.
	webp := []byte("RIFF\x04\x00\x00\x00WEBP")
	frame := []byte{}
	for _, value := range []uint32{30, 20, 30, 20, 30, 20, 0, 7, uint32(len(webp)), uint32(len(webp))} {
		frame = binary.BigEndian.AppendUint32(frame, value)
	}
	frame = append(append(frame, webp...), webp...)

	for _, c := range []struct {
		file   string
		motion bool
	}{{"rotated.jpg", false}, {"motion.jpg", true}} {
		played := make(chan error, 1)
		go func() {
			played <- func() error {
				original, err := takeExif()
				if err != nil {
					return err
				}
				defer original.Close()
				// Answering the renderer first only works if it was asked without the tags.
				picture, err := takeJPEG()
				if err != nil {
					return err
				}
				picture.Close()
				if _, err := fmt.Fprintf(renderer, "START\nOK %d\n%s", len(frame), frame); err != nil {
					return err
				}
				tool := exec.Command("exiftool", "-config", "", "-n", "-j", "-")
				tool.Stdin = original
				body, err := tool.Output()
				if err != nil {
					return err
				}
				_, err = fmt.Fprintf(exif, "START\nOK %d\n%s", len(body), body)
				return err
			}()
		}()
		task := parse.Task{Path: filepath.Join(s.library, c.file), Mime: "image/jpeg", Settings: media.DefaultSettings()}
		task.Settings.Format = media.WebP
		got, err := s.remote.Original(context.Background(), task)
		if err := <-played; err != nil {
			t.Fatal(err)
		}
		if err != nil {
			t.Fatal(err)
		}
		native := bytes.Equal(got.Previews.Viewer.Data, webp)
		if native == c.motion || (c.motion && len(got.Motion) == 0) || len(got.Metadata.Tags) == 0 {
			t.Errorf("%s: native renderer used = %t, motion %d bytes", c.file, native, len(got.Motion))
		}
	}
}
