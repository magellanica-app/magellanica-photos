package media

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

// remuxArgs repackage the first video and sound streams of in without encoding them and without
// the tags of the container and the streams: the place a video was shot, the phone, the dates
// and the encoder. Only those two streams are kept, which drops the timed metadata tracks of an
// iPhone. The rotation is side data of the stream, not a tag, and stays. The output is MOV,
// which holds every codec the library accepts, ProRes and PCM sound included.
func remuxArgs(ctx context.Context, in string, extra ...string) ([]string, error) {
	stream, err := cameraStreamFilter(ctx, in)
	if err != nil {
		return nil, err
	}
	args := []string{"-v", "error", "-nostdin", "-i", in,
		"-map", "0:v:0", "-map", "0:a:0?", "-c", "copy",
		"-map_metadata", "-1", "-map_chapters", "-1", "-fflags", "+bitexact", "-f", "mov"}
	return append(append(args, stream...), extra...), nil
}

// cameraStreamFilter drops the extra information units of an H.264 stream: AVCHD cameras write
// the place and the time of the shot there, and they stay there when the stream is moved into
// another container. In HEVC the same units carry HDR data, so only a transport stream, as a
// camera writes it, loses them.
func cameraStreamFilter(ctx context.Context, in string) ([]string, error) {
	out, err := run(exec.CommandContext(ctx, "ffprobe", "-v", "error", "-select_streams", "v:0",
		"-show_entries", "stream=codec_name:format=format_name", "-of", "default=noprint_wrappers=1:nokey=1", in))
	if err != nil {
		return nil, fmt.Errorf("probe %s: %w", in, err)
	}
	found := strings.Fields(string(out))
	switch {
	case slices.Contains(found, "h264"):
		return []string{"-bsf:v", "filter_units=remove_types=6"}, nil
	case slices.Contains(found, "hevc") && slices.Contains(found, "mpegts"):
		return []string{"-bsf:v", "filter_units=remove_types=39|40"}, nil
	}
	return nil, nil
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
	args, err := remuxArgs(ctx, in, "-movflags", "+faststart", "-y", out)
	if err != nil {
		return err
	}
	if _, err := run(exec.CommandContext(ctx, "ffmpeg", args...)); err != nil {
		return fmt.Errorf("repackage %s: %w", in, err)
	}
	return nil
}

// RemuxTo streams the version without metadata of the video at in to w, as fragments, which need
// no seeking back, for a download. An error after the first bytes leaves w with a partial file.
func RemuxTo(ctx context.Context, in string, w io.Writer) error {
	args, err := remuxArgs(ctx, in, "-movflags", "frag_keyframe+empty_moov", "pipe:1")
	if err != nil {
		return err
	}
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
