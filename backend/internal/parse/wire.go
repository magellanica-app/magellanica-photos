package parse

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"runtime"
	"syscall"
	"time"

	"github.com/magellanica-app/magellanica-photos/backend/internal/media"
	"github.com/magellanica-app/magellanica-photos/backend/internal/metadata"
)

// The messages between the application, a replica and the process a replica starts for a task.
// A message is one byte, with which open files travel, the lengths, a JSON header and blobs.
const (
	// A replica that was taken over chooses what it answers, so a message may not cost the
	// application more memory than it has: the tags of a file come through a buffer of 4 MiB,
	// and in the samples of 2026-12-04 the video of a motion photo reached 4 MiB.
	maxHeader = 6 << 20
	// maxBlobs bounds all blobs of a message together: previews and the video of a motion photo.
	maxBlobs     = 96 << 20
	maxBlobCount = 4
	maxFiles     = 2
)

type operation string

const (
	opOriginal      operation = "original"
	opExtractMotion operation = "motion"
	opProbeVideo    operation = "probe"
	opRemux         operation = "remux"
	opRemuxTo       operation = "remux-to"
	opRenderGrid    operation = "grid"
	opRotate        operation = "rotate"
	opFace          operation = "face"
	opHash          operation = "hash"
	// opWarm asks the replica's warm processes about a file: its metadata and, for a JPEG, its
	// previews.
	opWarm operation = "warm"
)

// request is the header of a task. The file read, if any, is the first file of the message, and
// the file written the second; a preview that is read is the first blob.
type request struct {
	Op operation `json:"op"`
	// Name is the path of the file as the application knows it, for the extension and the errors.
	Name         string         `json:"name,omitempty"`
	Mime         string         `json:"mime,omitempty"`
	Settings     media.Settings `json:"settings"`
	EmbeddedOnly bool           `json:"embeddedOnly,omitempty"`
	// Render asks opWarm for previews besides the metadata.
	Render bool `json:"render,omitempty"`
	// MaxMegapixels is the application's limit, so that it is set in one place.
	MaxMegapixels int       `json:"maxMegapixels"`
	Tag           string    `json:"tag,omitempty"`
	Degrees       int       `json:"degrees,omitempty"`
	Box           []float32 `json:"box,omitempty"`
}

const (
	kindReady  = "ready"
	kindResult = "result"
	// kindExited says the process of the task ended without a result: the file's fault.
	kindExited = "exited"
)

// reply is the header of an answer. Errors travel as their text, apart from the class of a
// missing tool.
type reply struct {
	Kind        string            `json:"kind"`
	Error       string            `json:"error,omitempty"`
	ToolMissing bool              `json:"toolMissing,omitempty"`
	Metadata    metadata.Metadata `json:"metadata"`
	MetadataErr string            `json:"metadataErr,omitempty"`
	Width       int               `json:"width,omitempty"`
	Height      int               `json:"height,omitempty"`
	Video       media.Video       `json:"video"`
	// Viewer and Grid are the sizes of the previews, whose bytes are blobs.
	Viewer    [2]int `json:"viewer"`
	Grid      [2]int `json:"grid"`
	HasMotion bool   `json:"hasMotion,omitempty"`
	MotionErr string `json:"motionErr,omitempty"`
	Hash      uint64 `json:"hash,omitempty"`
	HashErr   string `json:"hashErr,omitempty"`
}

type message struct {
	header []byte
	blobs  [][]byte
	files  []*os.File
}

func (m message) closeFiles() {
	for _, f := range m.files {
		f.Close()
	}
}

func send(conn *net.UnixConn, header any, blobs [][]byte, files []*os.File) error {
	encoded, ok := header.([]byte)
	if !ok {
		var err error
		if encoded, err = json.Marshal(header); err != nil {
			return err
		}
	}
	var rights []byte
	if len(files) > 0 {
		fds := make([]int, len(files))
		for i, f := range files {
			fds[i] = int(f.Fd())
		}
		rights = syscall.UnixRights(fds...)
	}
	_, _, err := conn.WriteMsgUnix([]byte{byte(len(blobs))}, rights, nil)
	// Until here the numbers in rights have to name the files.
	runtime.KeepAlive(files)
	if err != nil {
		return err
	}
	lengths := binary.BigEndian.AppendUint64(nil, uint64(len(encoded)))
	for _, blob := range blobs {
		lengths = binary.BigEndian.AppendUint64(lengths, uint64(len(blob)))
	}
	for _, part := range append([][]byte{lengths, encoded}, blobs...) {
		if _, err := conn.Write(part); err != nil {
			return err
		}
	}
	return nil
}

// receive reads one message. The application passes withFiles false: it takes no files from a
// replica, and the kernel closes any that a message carries.
func receive(conn *net.UnixConn, withFiles bool) (message, error) {
	var m message
	first := make([]byte, 1)
	if withFiles {
		rights := make([]byte, syscall.CmsgSpace(maxFiles*4))
		n, rightsLength, _, _, err := conn.ReadMsgUnix(first, rights)
		if err != nil {
			return m, err
		}
		if n == 0 {
			return m, io.EOF
		}
		controls, err := syscall.ParseSocketControlMessage(rights[:rightsLength])
		if err != nil {
			return m, err
		}
		for _, control := range controls {
			fds, err := syscall.ParseUnixRights(&control)
			if err != nil {
				return m, err
			}
			for _, fd := range fds {
				syscall.CloseOnExec(fd)
				m.files = append(m.files, os.NewFile(uintptr(fd), "received"))
			}
		}
	} else if _, err := io.ReadFull(conn, first); err != nil {
		return m, err
	}
	fail := func(err error) (message, error) {
		m.closeFiles()
		if errors.Is(err, io.EOF) {
			err = io.ErrUnexpectedEOF
		}
		return message{}, err
	}
	count := int(first[0])
	if count > maxBlobCount {
		return fail(fmt.Errorf("a message of %d blobs", count))
	}
	lengths := make([]byte, 8*(count+1))
	if _, err := io.ReadFull(conn, lengths); err != nil {
		return fail(err)
	}
	size := binary.BigEndian.Uint64(lengths)
	if size > maxHeader {
		return fail(fmt.Errorf("a message header of %d bytes", size))
	}
	var total uint64
	for i := range count {
		length := binary.BigEndian.Uint64(lengths[8*(i+1):])
		if length > maxBlobs || total+length > maxBlobs {
			return fail(errors.New("a message with too much data"))
		}
		total += length
	}
	m.header = make([]byte, size)
	if _, err := io.ReadFull(conn, m.header); err != nil {
		return fail(err)
	}
	for i := range count {
		blob := make([]byte, binary.BigEndian.Uint64(lengths[8*(i+1):]))
		if _, err := io.ReadFull(conn, blob); err != nil {
			return fail(err)
		}
		m.blobs = append(m.blobs, blob)
	}
	return m, nil
}

// handshakeTimeout bounds how long either side waits for the other to say who it is.
const handshakeTimeout = 5 * time.Second
