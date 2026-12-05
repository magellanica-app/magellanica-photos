package parse

import (
	"context"
	"encoding/binary"
	"errors"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Warm are the commands of the processes a replica keeps to read files faster: each gets
// its connection to the replica as file 3.
type Warm struct {
	// EXIF reads the metadata as exiftool does.
	EXIF []string
	// JPEG makes previews and the perceptual hash; none if empty.
	JPEG []string
}

type warmProcesses struct{ exif, jpeg *zygote }

func newWarmProcesses(options *Warm) warmProcesses {
	var w warmProcesses
	if options == nil {
		return w
	}
	if len(options.EXIF) > 0 {
		w.exif = &zygote{name: "ExifTool", command: options.EXIF}
		// A picture is only taken from the renderer with its metadata.
		if len(options.JPEG) > 0 {
			w.jpeg = &zygote{name: "JPEG renderer", command: options.JPEG}
		}
	}
	return w
}

func (w warmProcesses) all() []*zygote { return []*zygote{w.exif, w.jpeg} }

func (w warmProcesses) ensure(ctx context.Context, tmp string) {
	for _, z := range w.all() {
		if z != nil {
			z.ensure(ctx, tmp)
		}
	}
}

// retry forgets the failed starts, so that processes asked for anew are tried at once.
func (w warmProcesses) retry() {
	for _, z := range w.all() {
		if z != nil {
			z.failed = time.Time{}
		}
	}
}

func (w warmProcesses) running() []int {
	var pids []int
	for _, z := range w.all() {
		if z.running() {
			pids = append(pids, z.cmd.Process.Pid)
		}
	}
	return pids
}

func (w warmProcesses) stop() {
	for _, z := range w.all() {
		if z != nil {
			z.stop()
		}
	}
}

// serveWarm answers a task of opWarm with what the warm processes say about the file: the
// metadata as the first blob and, if asked for, the rendering as the second. A blob is empty
// where there is no answer. The replica looks into neither; the application judges them. The
// process of the next task has no part in this and stays.
func (r *Replica) serveWarm(conn *net.UnixConn, warm warmProcesses, spare *child, req request, task message) {
	defer task.closeFiles()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	// The application sends nothing more, so the end of its connection means the task is no
	// longer wanted.
	go func() {
		conn.Read(make([]byte, 1))
		cancel()
	}()
	blobs := make([][]byte, 2)
	healthy := [2]bool{true, true}
	var reading sync.WaitGroup
	ask := func(i int, z *zygote, request []byte, limit int, timeout time.Duration) {
		reading.Go(func() {
			body, ok, err := z.exchange(ctx, task.files[0], request, limit, timeout)
			blobs[i], healthy[i] = body, ok
			if err != nil {
				slog.Debug("read with a warm process", "process", z.name, "error", err)
			}
		})
	}
	var failure error
	switch {
	case len(task.files) != 1 || !warm.exif.running():
		failure = errors.New("the replica has no warm process")
	default:
		if request, ok := exifRequest(req.Name); ok {
			ask(0, warm.exif, request, maxWarmEXIF, 5*time.Second)
		}
		if req.Render && warm.jpeg.running() {
			ask(1, warm.jpeg, renderRequest(req), maxWarmJPEG, 22*time.Second)
		}
	}
	reading.Wait()
	for i, z := range warm.all() {
		if !healthy[i] {
			z.stop()
		}
	}
	// Before the answer: the next task must not start beside what this one has left.
	if r.Clean != nil {
		kept := Kept{Processes: warm.running()}
		if spare != nil {
			kept.Processes = append(kept.Processes, spare.cmd.Process.Pid)
			kept.Folder = spare.scratch
		}
		r.Clean(kept)
	}
	if ctx.Err() != nil {
		return
	}
	result := reply{Kind: kindResult}
	if failure != nil {
		result.Error = failure.Error()
	}
	if err := send(conn, result, blobs, nil); err != nil {
		slog.Debug("answer the application", "error", err)
	}
}

// exifRequest is what the warm ExifTool reads with the file called name: the extension, which
// exiftool goes by for some formats, as the process of a task gives it in the name of its link.
// A file whose extension cannot be passed on as it is has to be left to that process.
func exifRequest(name string) ([]byte, bool) {
	extension := strings.TrimPrefix(filepath.Ext(name), ".")
	if len(extension) > exifExtension || strings.ContainsFunc(extension, func(r rune) bool {
		return !('a' <= r && r <= 'z' || 'A' <= r && r <= 'Z' || '0' <= r && r <= '9')
	}) {
		return nil, false
	}
	data := make([]byte, 1+exifExtension)
	data[0] = 'F'
	copy(data[1:], extension)
	return data, true
}

// exifExtension is the length of the field of an extension in an exifRequest.
const exifExtension = 8

// renderRequest is what the JPEG renderer reads with a file.
func renderRequest(req request) []byte {
	data := []byte{'J'}
	s := req.Settings
	for _, value := range []int{s.ViewerEdge, s.GridEdge, s.WebPQuality, s.WebPEffort, s.Rotation, req.MaxMegapixels} {
		data = binary.BigEndian.AppendUint32(data, uint32(value))
	}
	return data
}

// huaweiTrailer tells whether the file may end with the video of a Huawei or Honor moving
// picture, which no tag names.
func huaweiTrailer(f *os.File) (bool, error) {
	info, err := f.Stat()
	if err != nil || info.Size() <= 40 {
		return false, err
	}
	var trailer [5]byte
	if _, err := f.ReadAt(trailer[:], info.Size()-20); err != nil {
		return false, err
	}
	return trailer == [5]byte{'L', 'I', 'V', 'E', '_'}, nil
}
