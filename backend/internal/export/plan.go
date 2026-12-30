package export

import (
	"fmt"
	"maps"
	"path"
	"path/filepath"
	"slices"

	"github.com/magellanica-app/magellanica-photos/backend/internal/storage"
)

const (
	albumsFolder  = "Albums"
	noAlbumFolder = "No album"
	noDateFolder  = "No date"
)

// entry is a photo with the places it goes to, relative to the user's folder.
type entry struct {
	*Photo
	files    []string
	sidecars []string // Next to each of the files, or none.
}

// plan gives every photo of the library its places. It depends on nothing but the library, so an
// export that is run again arrives at the same names.
func plan(library Library) (entries []*entry, albumFolders []string) {
	roots := library.roots()
	groups := map[int64][]*entry{}
	var order []int64 // The roots by their first file.
	position := map[int64]int{}
	for _, p := range library.Photos {
		e := &entry{Photo: p}
		entries = append(entries, e)
		root := roots[p.ID].ID
		if groups[root] == nil {
			position[root] = len(order)
			order = append(order, root)
		}
		groups[root] = append(groups[root], e)
	}
	// The file that is shown comes first: it is the one that keeps its name.
	for root, group := range groups {
		for i, e := range group {
			if e.ID == root {
				copy(group[1:i+1], group[:i])
				group[0] = e
			}
		}
	}

	inAlbum := map[int64]bool{}
	folders := newNames()
	for _, album := range library.Albums {
		folder := path.Join(albumsFolder, folders.folder(album.Name, "Album"))
		albumFolders = append(albumFolders, folder)
		// A file hidden under a photo follows it, and brings it along if only the file is there.
		members := map[int]bool{}
		for _, id := range album.Photos {
			if root := roots[id]; root != nil {
				members[position[root.ID]] = true
				inAlbum[root.ID] = true
			}
		}
		inFolder := newNames()
		for _, at := range slices.Sorted(maps.Keys(members)) {
			place(folder, inFolder, groups[order[at]])
		}
	}

	months := map[string]*names{}
	for _, root := range order {
		if inAlbum[root] {
			continue
		}
		folder := path.Join(noAlbumFolder, month(groups[root]))
		if months[folder] == nil {
			months[folder] = newNames()
		}
		place(folder, months[folder], groups[root])
	}
	return entries, albumFolders
}

func place(folder string, in *names, group []*entry) {
	files := make([]file, len(group))
	for i, e := range group {
		files[i].stem, files[i].ext = split(e.Name, fmt.Sprintf("photo %d", e.ID), filepath.Ext(e.Path))
		if e.hasSidecar() {
			files[i].sidecar = files[i].ext + ".xmp"
			if storage.IsRAW(e.MIME) {
				files[i].sidecar = ".xmp" // The name Lightroom looks for.
			}
		}
	}
	for i, number := range in.place(files) {
		given := files[i].names(number)
		group[i].files = append(group[i].files, path.Join(folder, given[0]))
		if len(given) > 1 {
			group[i].sidecars = append(group[i].sidecars, path.Join(folder, given[1]))
		}
	}
}

func month(group []*entry) string {
	for _, e := range group {
		if e.TakenAt != nil {
			// In UTC, in which a date without a time zone is kept as the camera wrote it.
			return e.TakenAt.UTC().Format("2006/01")
		}
	}
	return noDateFolder
}
