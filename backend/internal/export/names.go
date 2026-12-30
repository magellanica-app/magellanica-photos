package export

import (
	"fmt"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

// maxStem leaves room for a number, an extension and ".xmp" in the 255 bytes a name may have.
const maxStem = 180

// names gives out names in one folder. Names that differ only in case, or in how an accent is
// encoded, are one name on a Mac or on Windows, so they are here too.
type names struct {
	taken map[string]bool
	next  map[string]int // Where to start looking for a number, by the name without one.
}

func newNames() *names {
	return &names{taken: map[string]bool{}, next: map[string]int{}}
}

func key(name string) string { return strings.ToLower(norm.NFC.String(name)) }

// file is a name to be given: its parts, and its sidecar's when it has one.
type file struct {
	stem, ext string
	sidecar   string // What the sidecar's name has after the stem and the number, or empty.
}

func (f file) names(n int) []string {
	stem := f.stem
	if n > 0 {
		stem = fmt.Sprintf("%s_%d", stem, n)
	}
	if f.sidecar == "" {
		return []string{stem + f.ext}
	}
	return []string{stem + f.ext, stem + f.sidecar}
}

// place gives the files of a group the same number, the first with which all of their names are
// free. A file whose name is another's in the group cannot share a number with it and gets its own.
func (n *names) place(group []file) []int {
	numbers := make([]int, len(group))
	rest := make([]int, len(group))
	for i := range group {
		rest[i] = i
	}
	for len(rest) > 0 {
		var now, later []int
		used := map[string]bool{}
		for _, i := range rest {
			if claim(used, group[i].names(0)) {
				now = append(now, i)
			} else {
				later = append(later, i)
			}
		}
		first := key(group[now[0]].stem + group[now[0]].ext)
		number := n.next[first]
		for !n.free(group, now, number) {
			number++
		}
		n.next[first] = number + 1
		for _, i := range now {
			claim(n.taken, group[i].names(number))
			numbers[i] = number
		}
		rest = later
	}
	return numbers
}

func (n *names) free(group []file, members []int, number int) bool {
	for _, i := range members {
		for _, name := range group[i].names(number) {
			if n.taken[key(name)] {
				return false
			}
		}
	}
	return true
}

// claim adds the names to the set unless one is there already.
func claim(set map[string]bool, list []string) bool {
	for _, name := range list {
		if set[key(name)] {
			return false
		}
	}
	for _, name := range list {
		set[key(name)] = true
	}
	return true
}

// folder gives a folder its name.
func (n *names) folder(name, fallback string) string {
	f := file{stem: safe(name, fallback)}
	return f.names(n.place([]file{f})[0])[0]
}

// split takes a file's name apart, giving it the extension of its type when it has none.
func split(name, fallback, ext string) (stem, extension string) {
	own := filepath.Ext(name)
	if isExtension(own) {
		return safe(strings.TrimSuffix(name, own), fallback), own
	}
	return safe(name, fallback), ext
}

func isExtension(ext string) bool {
	letters := false
	for _, r := range strings.TrimPrefix(ext, ".") {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z':
			letters = true
		case r < '0' || r > '9':
			return false
		}
	}
	return letters && len(ext) <= 7
}

// safe makes a name that every common file system takes and that stays inside its folder.
func safe(name, fallback string) string {
	name = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f || r == utf8.RuneError || strings.ContainsRune(`<>:"/\|?*`, r) {
			return '_'
		}
		return r
	}, norm.NFC.String(name))
	for len(name) > maxStem {
		_, size := utf8.DecodeLastRuneInString(name)
		name = name[:len(name)-size]
	}
	name = strings.TrimRight(strings.TrimSpace(name), ". ")
	if name == "" {
		return fallback
	}
	if name[0] == '.' {
		name = "_" + name[1:] // It would be hidden.
	}
	if reserved(name) {
		name = "_" + name
	}
	return name
}

// reserved tells whether Windows keeps the name, with any extension, for a device.
func reserved(name string) bool {
	base, _, _ := strings.Cut(strings.ToUpper(name), ".")
	switch base {
	case "CON", "PRN", "AUX", "NUL":
		return true
	}
	return len(base) == 4 && (base[:3] == "COM" || base[:3] == "LPT") && base[3] >= '1' && base[3] <= '9'
}
