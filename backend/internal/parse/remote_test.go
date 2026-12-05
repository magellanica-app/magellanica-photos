package parse_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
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
	if !options.Warm {
		return startWith(t, replicas, options, nil)
	}
	return startWith(t, replicas, options, warmCommands)
}

// startWith also chooses the warm processes of the replicas.
func startWith(t *testing.T, replicas int, options parse.RemoteOptions, warm func(*testing.T) *parse.Warm) service {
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
		if warm != nil {
			replica.Warm = warm(t)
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

// mimes are the types of the files of the test data, and of one that is no picture.
var mimes = map[string]string{".jpg": "image/jpeg", ".png": "image/png", ".webp": "image/webp", ".heic": "image/heic",
	".dng": "image/x-adobe-dng", ".mp4": "video/mp4", ".mov": "video/quicktime", ".py": "image/jpeg"}

// warmCommands are the warm processes as a replica starts them. The test stage of
// deploy/Dockerfile builds the renderer.
func warmCommands(t *testing.T) *parse.Warm {
	t.Helper()
	script, err := filepath.Abs("../../../deploy/warm-exif.pl")
	if err != nil {
		t.Fatal(err)
	}
	picture, err := filepath.Abs("../media/testdata/rotated.jpg")
	if err != nil {
		t.Fatal(err)
	}
	renderer, err := exec.LookPath("magellanica-warm-jpeg")
	if err != nil {
		t.Fatal(err)
	}
	return &parse.Warm{EXIF: []string{"perl", script, picture}, JPEG: []string{renderer}}
}

// likeLocal reads a file of the test data through s and in this process, and compares.
func likeLocal(t *testing.T, s service, name string, settings media.Settings) {
	t.Helper()
	task := parse.Task{Path: filepath.Join(s.library, name), Mime: mimes[filepath.Ext(name)], Settings: settings}
	want, wantErr := local().Original(context.Background(), task)
	got, gotErr := s.remote.Original(context.Background(), task)
	if message(wantErr) != message(gotErr) {
		t.Fatalf("%s: error %q, want %q", name, message(gotErr), message(wantErr))
	}
	if !bytes.Equal(got.Metadata.Tags, want.Metadata.Tags) || got.Metadata.MotionTag != want.Metadata.MotionTag {
		t.Errorf("%s: tags %s, want %s", name, got.Metadata.Tags, want.Metadata.Tags)
	}
	if got.Metadata.ContentIdentifier != want.Metadata.ContentIdentifier ||
		fmt.Sprint(got.Metadata.TakenAt) != fmt.Sprint(want.Metadata.TakenAt) {
		t.Errorf("%s: metadata %+v, want %+v", name, got.Metadata, want.Metadata)
	}
	if !reflect.DeepEqual(got.Video, want.Video) {
		t.Errorf("%s: video %+v, want %+v", name, got.Video, want.Video)
	}
	if got.Width != want.Width || got.Height != want.Height || got.Hash != want.Hash {
		t.Errorf("%s: %dx%d %x, want %dx%d %x", name, got.Width, got.Height, got.Hash, want.Width, want.Height, want.Hash)
	}
	if !bytes.Equal(got.Previews.Viewer.Data, want.Previews.Viewer.Data) ||
		!bytes.Equal(got.Previews.Grid.Data, want.Previews.Grid.Data) {
		t.Errorf("%s: previews differ", name)
	}
	if !bytes.Equal(got.Motion, want.Motion) {
		t.Errorf("%s: motion of %d bytes, want %d", name, len(got.Motion), len(want.Motion))
	}
}

// The warm processes of a replica read a JPEG as the process of a task does, and leave it that
// process for the files they do not take.
func TestRemoteWarmReadsLikeLocal(t *testing.T) {
	s := start(t, 1, parse.RemoteOptions{Warm: true})
	settings := media.DefaultSettings()
	settings.Format = media.WebP
	turned := settings
	turned.Rotation = 90
	for _, name := range []string{"landscape.jpg", "rotated.jpg", "large.jpg"} {
		likeLocal(t, s, name, settings)
		likeLocal(t, s, name, turned)
	}
	if native := s.remote.NativeJPEGs(); native != 6 {
		t.Errorf("the warm renderer made %d of 6 pictures", native)
	}
	if started := len(s.tasks); started != 1 {
		t.Errorf("%d processes of tasks started for pictures that needed none, want the one that waits", started)
	}
	// Motion photos, which the renderer does not take.
	for _, name := range []string{"motion.jpg", "microvideo.jpg", "huawei.jpg"} {
		likeLocal(t, s, name, settings)
	}
	// Nor another format of previews.
	other := settings
	other.Format = media.JPEG
	likeLocal(t, s, "rotated.jpg", other)
	if native := s.remote.NativeJPEGs(); native != 6 {
		t.Errorf("the warm renderer made %d pictures, want 6", native)
	}
	likeLocal(t, s, "landscape.jpg", settings)
	if native := s.remote.NativeJPEGs(); native != 7 {
		t.Errorf("the warm renderer was not used again: %d", native)
	}
}

// The warm ExifTool reads the metadata of every format as the process of a task does.
func TestRemoteWarmReadsEveryFormat(t *testing.T) {
	s := start(t, 1, parse.RemoteOptions{Warm: true})
	files, err := os.ReadDir(s.library)
	if err != nil {
		t.Fatal(err)
	}
	var log bytes.Buffer
	before := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&log, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(before) })
	for _, file := range files {
		if _, ok := mimes[filepath.Ext(file.Name())]; ok && filepath.Ext(file.Name()) != ".py" {
			likeLocal(t, s, file.Name(), media.DefaultSettings())
		}
	}
	// What the process of a task reads by itself looks the same, so the log has to tell.
	for _, failure := range []string{"read with a warm process", "fall back from the warm processes", "start a warm process"} {
		if strings.Contains(log.String(), failure) {
			t.Errorf("the warm ExifTool did not read every file: %s", log.String())
			break
		}
	}
}

// A warm process that dies costs no file, and is started again.
func TestRemoteWarmProcessDies(t *testing.T) {
	s := start(t, 1, parse.RemoteOptions{Warm: true})
	settings := media.DefaultSettings()
	settings.Format = media.WebP
	likeLocal(t, s, "rotated.jpg", settings)
	for _, command := range []string{"magellanica-warm-jpeg", "warm-exif.pl"} {
		if killed := kill(t, command); killed != 1 {
			t.Fatalf("killed %d processes of %s", killed, command)
		}
		before := s.remote.NativeJPEGs()
		likeLocal(t, s, "rotated.jpg", settings) // Finds it gone.
		likeLocal(t, s, "rotated.jpg", settings)
		if made := s.remote.NativeJPEGs() - before; made != 1 {
			t.Errorf("after %s died, the warm renderer made %d of 2 pictures, want 1", command, made)
		}
	}
}

// kill ends the processes that run name, as a program or as the script of one.
func kill(t *testing.T, name string) int {
	t.Helper()
	lines, err := filepath.Glob("/proc/[0-9]*/cmdline")
	if err != nil {
		t.Fatal(err)
	}
	killed := 0
	for _, path := range lines {
		line, err := os.ReadFile(path)
		pid, _ := strconv.Atoi(filepath.Base(filepath.Dir(path)))
		arguments := strings.SplitN(string(line), "\x00", 3)
		runs := func(argument string) bool { return filepath.Base(argument) == name }
		if err == nil && slices.ContainsFunc(arguments[:min(2, len(arguments))], runs) &&
			syscall.Kill(pid, syscall.SIGKILL) == nil {
			killed++
		}
	}
	return killed
}

// The warm processes start and end as the application says, without a restart of the replicas.
func TestRemoteSwitchesWarmProcesses(t *testing.T) {
	s := startWith(t, 1, parse.RemoteOptions{}, warmCommands)
	settings := media.DefaultSettings()
	settings.Format = media.WebP
	read := func(warm bool, native int64) {
		t.Helper()
		s.remote.SetWarm(warm)
		likeLocal(t, s, "landscape.jpg", settings)
		if got := s.remote.NativeJPEGs(); got != native {
			t.Errorf("warm %v: %d files from the warm renderer, want %d", warm, got, native)
		}
		// The replica ends them when it connects again, which is before it takes a task.
		if running := renderers(t); (running > 0) != warm {
			t.Errorf("warm %v: %d renderers run", warm, running)
		}
	}
	read(false, 0)
	read(true, 1)
	read(false, 1)
	read(true, 2)
}

// renderers counts the warm JPEG renderers the replicas of this process have.
func renderers(t *testing.T) int {
	t.Helper()
	processes, err := filepath.Glob("/proc/[0-9]*")
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, process := range processes {
		status, err := os.ReadFile(filepath.Join(process, "status"))
		if err != nil {
			continue
		}
		command, err := os.ReadFile(filepath.Join(process, "cmdline"))
		if err == nil && strings.Contains(string(command), "magellanica-warm-jpeg") &&
			strings.Contains(string(status), fmt.Sprintf("\nPPid:\t%d\n", os.Getpid())) {
			count++
		}
	}
	return count
}

// Warm processes that cannot start leave the reading to the process of a task.
func TestRemoteWithoutWarmProcesses(t *testing.T) {
	for name, warm := range map[string]*parse.Warm{"none": nil, "broken": {EXIF: []string{"false"}, JPEG: []string{"false"}}} {
		t.Run(name, func(t *testing.T) {
			s := startWith(t, 1, parse.RemoteOptions{Warm: true}, func(*testing.T) *parse.Warm { return warm })
			settings := media.DefaultSettings()
			settings.Format = media.WebP
			likeLocal(t, s, "rotated.jpg", settings)
			likeLocal(t, s, "landscape.jpg", settings)
			if native := s.remote.NativeJPEGs(); native != 0 {
				t.Errorf("a warm renderer made %d pictures", native)
			}
		})
	}
}
