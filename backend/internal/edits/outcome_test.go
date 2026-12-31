package edits

import (
	"encoding/json"
	"testing"

	"github.com/magellanica-app/magellanica-photos/backend/internal/store"
)

func TestOutcome(t *testing.T) {
	folder, path := int64(7), "2026/a.NEF"
	tag := func(kind, name string) store.ListFolderEditsRow {
		return store.ListFolderEditsRow{PhotoID: 1, Kind: kind, Value: &name, FolderID: &folder, Path: &path}
	}
	text := func(before, after string) store.ListFolderEditsRow {
		row := tag("description", after)
		row.Previous = &before
		return row
	}
	deleted := func(deletable bool) store.ListFolderEditsRow {
		return store.ListFolderEditsRow{PhotoID: 1, Kind: "deleted", FolderID: &folder, Path: &path, Deletable: deletable}
	}
	homeless := tag("tag_added", "Sea")
	homeless.FolderID, homeless.Path = nil, nil
	const start = `[{"id":1,"folder":7,"path":"2026/a.NEF",`
	for name, test := range map[string]struct {
		rows []store.ListFolderEditsRow
		want string
	}{
		"nothing": {nil, `[]`},
		"tags": {[]store.ListFolderEditsRow{tag("tag_added", "Sea"), tag("tag_removed", "Old"), tag("tag_added", "Boat")},
			start + `"add":["Boat","Sea"],"remove":["Old"],"description":null,"deleted":false}]`},
		"added and taken off, in another case": {[]store.ListFolderEditsRow{tag("tag_added", "Море"), tag("tag_removed", "море")}, `[]`},
		"taken off and added again": {[]store.ListFolderEditsRow{tag("tag_removed", "Sea"), tag("tag_added", "Sea")},
			start + `"add":["Sea"],"remove":[],"description":null,"deleted":false}]`},
		"added, taken off, added": {[]store.ListFolderEditsRow{tag("tag_added", "Sea"), tag("tag_removed", "Sea"), tag("tag_added", "sea")},
			start + `"add":["sea"],"remove":[],"description":null,"deleted":false}]`},
		"description": {[]store.ListFolderEditsRow{text("a", "b"), text("b", "c")},
			start + `"add":[],"remove":[],"description":{"before":"a","after":"c"},"deleted":false}]`},
		"description changed back": {[]store.ListFolderEditsRow{text("a", "b"), text("b", "a")}, `[]`},
		"deleted, and an edit that came too late": {[]store.ListFolderEditsRow{deleted(true), tag("tag_added", "Sea")},
			start + `"add":[],"remove":[],"description":null,"deleted":true}]`},
		"deleted, and the file is not the same": {[]store.ListFolderEditsRow{deleted(false), tag("tag_added", "Sea")}, `[]`},
		"no file in a folder":                   {[]store.ListFolderEditsRow{homeless}, `[]`},
	} {
		got, err := json.Marshal(Outcome(test.rows))
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != test.want {
			t.Errorf("%s: %s, want %s", name, got, test.want)
		}
	}
}
