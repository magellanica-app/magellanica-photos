package edits

import (
	"cmp"
	"slices"
	"strings"

	"github.com/magellanica-app/magellanica-photos/backend/internal/store"
)

// Photo is what is left of the edits of one file.
type Photo struct {
	ID int64 `json:"id"`
	// Folder is the id of the library folder, and Path the file in it, with slashes.
	Folder int64    `json:"folder"`
	Path   string   `json:"path"`
	Add    []string `json:"add"`
	Remove []string `json:"remove"`
	// Description is nil if it is as it was before the edits.
	Description *Description `json:"description"`
	// Deleted means the photo was deleted for good and its file stayed. Nothing else is told then.
	Deleted bool `json:"deleted"`
}

// Description is a changed description. Before is the one the edits started from, so that one
// changed elsewhere since can be told from it.
type Description struct {
	Before string `json:"before"`
	After  string `json:"after"`
}

type tagChange struct {
	name        string
	first, last string
	superseded  bool
}

// Outcome sums up edits, given oldest first, by photo: a tag added and taken off again is left
// out, as is a description changed back, and a deletion replaces the rest. So is a tag or a
// description whose last edit is superseded. Photos come in the order of their first edits.
func Outcome(rows []store.ListFolderEditsRow) []Photo {
	type state struct {
		photo     Photo
		tags      map[string]*tagChange
		described bool
		text      Description
		// The last change of the description is superseded.
		outdated bool
		dropped  bool
	}
	states := map[int64]*state{}
	var order []*state
	for _, row := range rows {
		if row.FolderID == nil || row.Path == nil {
			continue
		}
		s := states[row.PhotoID]
		if s == nil {
			s = &state{photo: Photo{ID: row.PhotoID, Folder: *row.FolderID, Path: *row.Path, Add: []string{}, Remove: []string{}}, tags: map[string]*tagChange{}}
			states[row.PhotoID] = s
			order = append(order, s)
		}
		value := ""
		if row.Value != nil {
			value = *row.Value
		}
		switch row.Kind {
		case "deleted":
			s.photo.Deleted, s.dropped = row.Deletable, !row.Deletable
		case "description":
			if !s.described {
				s.described = true
				if row.Previous != nil {
					s.text.Before = *row.Previous
				}
			}
			s.text.After, s.outdated = value, row.Superseded
		case "tag_added", "tag_removed":
			key := strings.ToLower(value)
			if s.tags[key] == nil {
				s.tags[key] = &tagChange{first: row.Kind}
			}
			s.tags[key].name, s.tags[key].last, s.tags[key].superseded = value, row.Kind, row.Superseded
		}
	}
	photos := []Photo{}
	for _, s := range order {
		if s.dropped {
			continue
		}
		if s.photo.Deleted {
			photos = append(photos, s.photo)
			continue
		}
		for _, tag := range s.tags {
			switch {
			case tag.superseded:
			case tag.last == "tag_added":
				// Also one taken off before: the program may not have it, and adding it twice is harmless.
				s.photo.Add = append(s.photo.Add, tag.name)
			case tag.first == "tag_removed":
				s.photo.Remove = append(s.photo.Remove, tag.name)
			}
		}
		byName := func(a, b string) int { return cmp.Compare(strings.ToLower(a), strings.ToLower(b)) }
		slices.SortFunc(s.photo.Add, byName)
		slices.SortFunc(s.photo.Remove, byName)
		if s.described && !s.outdated && s.text.Before != s.text.After {
			s.photo.Description = &s.text
		}
		if len(s.photo.Add) > 0 || len(s.photo.Remove) > 0 || s.photo.Description != nil {
			photos = append(photos, s.photo)
		}
	}
	return photos
}
