package ingest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDetectMIME(t *testing.T) {
	tests := []struct {
		file, want string
	}{
		{"landscape.jpg", "image/jpeg"},
		{"landscape.png", "image/png"},
		{"landscape.webp", "image/webp"},
		{"landscape.heic", "image/heic"},
		{"motion.jpg", "image/jpeg"},
		{"video.mp4", "video/mp4"},
		{"hdr.mp4", "video/mp4"},
		{"video.mov", "video/quicktime"},
	}
	for _, tt := range tests {
		data, err := os.ReadFile(filepath.Join("..", "media", "testdata", tt.file))
		if err != nil {
			t.Fatal(err)
		}
		if got, ok := detectMIME(data[:512]); !ok || got != tt.want {
			t.Errorf("%s: detectMIME = %q, %v, want %q", tt.file, got, ok, tt.want)
		}
	}
}

// Brands decide, not the sniffer of net/http, which calls a file a video
// whenever an mp4 brand is among the compatible ones.
func TestDetectFtypBrands(t *testing.T) {
	ftyp := func(major string, compatible ...string) []byte {
		box := []byte{0, 0, 0, byte(16 + 4*len(compatible))}
		box = append(box, "ftyp"+major+"\x00\x00\x00\x00"...)
		for _, c := range compatible {
			box = append(box, c...)
		}
		return append(box, make([]byte, 64)...)
	}
	tests := []struct {
		head []byte
		want string
	}{
		{ftyp("mif1", "mif1", "heic", "mp41"), "image/heic"},
		{ftyp("heic", "mif1", "heic"), "image/heic"},
		{ftyp("mp42", "isom", "mp42"), "video/mp4"},
		{ftyp("XAVC", "XAVC", "mp42"), "video/mp4"},
		{ftyp("3gp4", "3gp4", "isom"), "video/3gpp"},
		{ftyp("3gp6", "3gp6", "isom"), "video/3gpp"},
		{ftyp("M4A ", "isom", "mp42"), ""},
		{ftyp("qt  ", "qt  "), "video/quicktime"},
		{ftyp("avif", "avif", "mif1", "mp41"), ""},
		{ftyp("mif1", "mif1", "avif"), ""},
		{ftyp("crx ", "crx "), "image/x-canon-cr3"},
	}
	for _, tt := range tests {
		got, ok := detectMIME(tt.head)
		if got != tt.want || ok != (tt.want != "") {
			t.Errorf("%q: detectMIME = %q, %v, want %q", tt.head[8:12], got, ok, tt.want)
		}
	}
}

func TestDetectLegacyQuickTime(t *testing.T) {
	window := func(head string) string { return head + strings.Repeat("\x00", sniffBytes-len(head)) }
	tests := []struct {
		name, head string
		want       bool
	}{
		{"untitled.MOV", window("\x00\x00\x04\x00moov\x00\x00\x00\x6cmvhd"), true},
		{"untitled.qt", window("\x00\x00\x00\x08wide\x00\x00\x08\x00mdatdata"), true},
		{"large.mov", window("\x00\x00\x00\x01mdat\x00\x00\x00\x02\x00\x00\x00\x00data"), true},
		{"missing-data.mov", "\x00\x00\x08\x00mdatdata", false},
		{"missing-header.mov", "\x00\x00\x04\x00moov\x00\x00\x00\x6cmvhd", false},
		{"too-small.mov", "\x00\x00\x00\x04mdatdata", false},
		{"truncated.mov", "\x00\x00\x00\x01mdatdata", false},
		{"bad-child.mov", "\x00\x00\x00\x10moov\x00\x00\x00\x6cmvhd", false},
		{"still.mov", "\x00\x00\x00\x14ftypavif\x00\x00\x00\x00mp41", false},
		{"data.mov", "unrelated content", false},
		{"legacy.bin", "\x00\x00\x04\x00moov\x00\x00\x00\x6cmvhd", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mime, ok := detectNamedMIME([]byte(tt.head), tt.name)
			if ok != tt.want || (ok && mime != "video/quicktime") {
				t.Errorf("detectNamedMIME = %q, %v, want QuickTime: %v", mime, ok, tt.want)
			}
		})
	}
}
