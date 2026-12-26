package media

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// locatedVideo writes a copy of a sample video with the tags a phone writes: where it was shot,
// the make and model, as QuickTime keys and as user data, and a rotation, which must survive.
func locatedVideo(t *testing.T) string {
	t.Helper()
	out := filepath.Join(t.TempDir(), "located.mov")
	cmd := exec.Command("ffmpeg", "-v", "error", "-display_rotation", "90", "-i", filepath.Join("testdata", "video.mov"),
		"-map", "0", "-c", "copy",
		"-metadata", "location=+48.8584+002.2945/", "-metadata", "make=Apple", "-metadata", "model=iPhone 15",
		"-metadata", "com.apple.quicktime.location.ISO6709=+48.8584+002.2945+035.000/",
		"-metadata:s:v:0", "handler_name=Anna's phone",
		"-movflags", "use_metadata_tags", "-f", "mov", out)
	if msg, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("make a located video: %v: %s", err, msg)
	}
	return out
}

type probed struct {
	Streams []struct {
		CodecType string            `json:"codec_type"`
		Tags      map[string]string `json:"tags"`
		SideData  []struct {
			Rotation *int `json:"rotation"`
		} `json:"side_data_list"`
	} `json:"streams"`
	Format struct {
		Tags map[string]string `json:"tags"`
	} `json:"format"`
}

func probeTags(t *testing.T, path string) probed {
	t.Helper()
	out, err := exec.Command("ffprobe", "-v", "error", "-show_streams", "-show_format", "-of", "json", path).Output()
	if err != nil {
		t.Fatalf("probe %s: %v", path, err)
	}
	var p probed
	if err := json.Unmarshal(out, &p); err != nil {
		t.Fatal(err)
	}
	return p
}

// leaks lists the tags of a video that say where, with what or by whom it was made.
func leaks(p probed) []string {
	var found []string
	check := func(tags map[string]string) {
		for key, value := range tags {
			lower := strings.ToLower(key + "=" + value)
			for _, word := range []string{"location", "make", "model", "iso6709", "iphone", "apple", "anna", "creation", "encoder"} {
				if strings.Contains(lower, word) {
					found = append(found, key+"="+value)
					break
				}
			}
		}
	}
	check(p.Format.Tags)
	for _, s := range p.Streams {
		check(s.Tags)
	}
	return found
}

func rotation(p probed) int {
	for _, s := range p.Streams {
		for _, d := range s.SideData {
			if s.CodecType == "video" && d.Rotation != nil {
				return *d.Rotation
			}
		}
	}
	return 0
}

func TestRemuxDropsMetadata(t *testing.T) {
	in := locatedVideo(t)
	if got := leaks(probeTags(t, in)); len(got) == 0 {
		t.Fatal("the sample has no tags to drop; the test proves nothing")
	}
	out := filepath.Join(t.TempDir(), "previews", "clean.mov")
	if err := Remux(context.Background(), in, out); err != nil {
		t.Fatal(err)
	}
	p := probeTags(t, out)
	if got := leaks(p); len(got) > 0 {
		t.Errorf("the repackaged video keeps %v", got)
	}
	if got := rotation(p); got != 90 {
		t.Errorf("rotation = %d, want 90", got)
	}
	if len(p.Streams) != 1 || p.Streams[0].CodecType != "video" {
		t.Errorf("streams = %+v", p.Streams)
	}
	if entries, _ := os.ReadDir(filepath.Dir(out)); len(entries) != 1 {
		t.Errorf("the folder holds %d files, want only the video", len(entries))
	}
}

func TestRemuxToStreams(t *testing.T) {
	var buf bytes.Buffer
	if err := RemuxTo(context.Background(), locatedVideo(t), &buf); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "download.mov")
	if err := os.WriteFile(path, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := leaks(probeTags(t, path)); len(got) > 0 {
		t.Errorf("the download keeps %v", got)
	}
	if strings.Contains(buf.String(), "48.8584") {
		t.Error("the download holds the coordinates")
	}
}

func TestRemuxBrokenVideo(t *testing.T) {
	in := filepath.Join(t.TempDir(), "broken.mov")
	if err := os.WriteFile(in, []byte("not a video"), 0o600); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "clean.mov")
	if err := Remux(context.Background(), in, out); err == nil {
		t.Fatal("a broken video was repackaged")
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Error("a partial file was left in place")
	}
}

// x264 writes its settings into an information unit of the stream, which stands here for the
// place an AVCHD camera writes there.
func TestRemuxDropsWhatACameraWritesIntoTheStream(t *testing.T) {
	in := filepath.Join("testdata", "camcorder.mts")
	before, err := os.ReadFile(in)
	if err != nil || !bytes.Contains(before, []byte("x264 - core")) {
		t.Fatalf("the fixture lacks the unit: %v", err)
	}
	for _, name := range []string{"camcorder.mts", "camera.avi", "film.mkv"} {
		out := filepath.Join(t.TempDir(), "clean.mov")
		if err := Remux(context.Background(), filepath.Join("testdata", name), out); err != nil {
			t.Fatal(err)
		}
		after, err := os.ReadFile(out)
		if err != nil || len(after) == 0 {
			t.Fatalf("%s: %v", name, err)
		}
		if name == "camcorder.mts" && bytes.Contains(after, []byte("x264 - core")) {
			t.Error("the unit is still there")
		}
	}
}
