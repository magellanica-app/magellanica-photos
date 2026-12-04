package media

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// remuxArgs repackage the first video and sound streams of in without encoding them and without
// the tags of the container and the streams: the place a video was shot, the phone, the dates
// and the encoder. Only those two streams are kept, which drops the timed metadata tracks of an
// iPhone. The rotation is side data of the stream, not a tag, and stays. The output is MOV,
// which holds every codec the library accepts, ProRes and PCM sound included.
func remuxArgs(in string, extra ...string) []string {
	args := []string{"-v", "error", "-nostdin", "-i", in,
		"-map", "0:v:0", "-map", "0:a:0?", "-c", "copy",
		"-map_metadata", "-1", "-map_chapters", "-1", "-fflags", "+bitexact", "-f", "mov"}
	return append(args, extra...)
}

// Remux writes the version without metadata of the video at in to out, through a temporary file
// in out's folder, so that out is never a partial file.
func Remux(ctx context.Context, in, out string) error {
	if err := os.MkdirAll(filepath.Dir(out), 0o750); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(out), ".tmp-*.mov")
	if err != nil {
		return fmt.Errorf("create temporary file: %w", err)
	}
	tmp.Close()
	defer os.Remove(tmp.Name()) // Fails harmlessly once the file has been moved.
	if err := RemuxInto(ctx, in, tmp.Name()); err != nil {
		return err
	}
	if err := os.Rename(tmp.Name(), out); err != nil {
		return fmt.Errorf("move the repackaged video into place: %w", err)
	}
	return nil
}

// RemuxInto writes the version without metadata of the video at in over the file at out.
func RemuxInto(ctx context.Context, in, out string) error {
	args := remuxArgs(in, "-movflags", "+faststart", "-y", out)
	if _, err := run(exec.CommandContext(ctx, "ffmpeg", args...)); err != nil {
		return fmt.Errorf("repackage %s: %w", in, err)
	}
	return nil
}

// RemuxTo streams the version without metadata of the video at in to w, as fragments, which need
// no seeking back, for a download. An error after the first bytes leaves w with a partial file.
func RemuxTo(ctx context.Context, in string, w io.Writer) error {
	args := remuxArgs(in, "-movflags", "frag_keyframe+empty_moov", "pipe:1")
	cmd := exec.CommandContext(ctx, "ffmpeg", args...)
	var stderr bytes.Buffer
	cmd.Stdout = w
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if msg := strings.TrimSpace(stderr.String()); msg != "" {
			return fmt.Errorf("repackage %s: %w: %s", in, err, lastLine(msg))
		}
		return fmt.Errorf("repackage %s: %w", in, err)
	}
	return nil
}
