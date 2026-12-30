package sidecar

import (
	"path"
	"strings"

	"github.com/magellanica-app/magellanica-photos/backend/internal/storage"
)

// Is tells whether a file is a sidecar by its name.
func Is(name string) bool { return strings.EqualFold(path.Ext(name), ".xmp") }

// Kinds of files that may share a name, from the one a sidecar is most likely for.
const (
	raw = iota
	still
	video
	other
)

func kind(p string) int {
	ext := strings.ToLower(path.Ext(p))
	if storage.RAWMIME(ext) != "" {
		return raw
	}
	switch ext {
	case ".jpg", ".jpeg", ".heic", ".heif", ".png", ".webp", ".tif", ".tiff":
		return still
	case ".mov", ".mp4", ".m4v", ".3gp", ".avi", ".mkv", ".mts", ".m2ts":
		return video
	}
	return other
}

// Match finds the photos the sidecars may belong to, by their paths. IMG.JPG.xmp is for IMG.JPG
// alone. IMG.xmp is for the RAW of that name, without one for the only picture, and without one
// for the only video; a file that has a sidecar of its full name is not looked at. Several RAWs
// are all returned: Data.Pick chooses once the sidecar is read. Case does not count in a name.
func Match(sidecars, photos []string) map[string][]string {
	byName := map[string]string{}
	byStem := map[string][]string{}
	for _, p := range photos {
		byName[key(p)] = p
		stem := key(strings.TrimSuffix(p, path.Ext(p)))
		byStem[stem] = append(byStem[stem], p)
	}
	matched := map[string][]string{}
	taken := map[string]bool{}
	var rest []string
	for _, s := range sidecars {
		if p, ok := byName[key(strings.TrimSuffix(s, path.Ext(s)))]; ok {
			if !taken[p] {
				matched[s] = []string{p}
				taken[p] = true
			}
		} else {
			rest = append(rest, s)
		}
	}
	for _, s := range rest {
		var kinds [other + 1][]string
		for _, p := range byStem[key(strings.TrimSuffix(s, path.Ext(s)))] {
			kinds[kind(p)] = append(kinds[kind(p)], p)
		}
		for k, files := range kinds[:other] {
			if len(files) == 0 {
				continue
			}
			if k == raw || len(files) == 1 {
				for _, p := range files {
					if !taken[p] {
						matched[s] = append(matched[s], p)
					}
				}
			}
			break
		}
	}
	return matched
}

func key(p string) string {
	dir, name := path.Split(p)
	return dir + strings.ToLower(name)
}

// Pick chooses the photo the sidecar is for among those Match found, or none when it cannot tell.
func (d Data) Pick(photos []string) (string, bool) {
	if len(photos) == 1 {
		return photos[0], true
	}
	for _, p := range photos {
		if d.Extension != "" && strings.EqualFold(path.Ext(p), "."+d.Extension) {
			return p, true
		}
	}
	return "", false
}
