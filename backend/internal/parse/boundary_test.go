package parse_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// pure are the names of the reading packages that read no file or picture: types, constants,
// settings and what works on values already read. Anything else is only for this package, so a
// new reader cannot be called from the application by accident.
var pure = map[string]map[string]bool{
	"media": names("Format", "FormatWebP", "FormatJPEG", "Settings", "DefaultSettings", "Preview",
		"Previews", "Video", "NeedsCopy", "RotatedSize"),
	"metadata": names("Metadata", "Camera", "Location", "Date", "Details", "TakenAt", "MotionTag"),
}

// The libraries and tools themselves are only for the reading packages.
const libraries = "github.com/davidbyttow/govips github.com/barasher/go-exiftool"

func names(list ...string) map[string]bool {
	set := map[string]bool{}
	for _, name := range list {
		set[name] = true
	}
	return set
}

func TestNothingParsesOutside(t *testing.T) {
	err := filepath.WalkDir("..", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			switch path {
			case filepath.Join("..", "parse"), filepath.Join("..", "media"), filepath.Join("..", "metadata"):
				return fs.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if err != nil {
			return err
		}
		guarded := map[string]string{} // The name in this file of each reading package.
		for _, spec := range file.Imports {
			imported, _ := strconv.Unquote(spec.Path.Value)
			for _, library := range strings.Fields(libraries) {
				if strings.HasPrefix(imported, library) {
					t.Errorf("%s imports %s", path, imported)
				}
			}
			for name := range pure {
				if strings.HasSuffix(imported, "/internal/"+name) {
					local := name
					if spec.Name != nil {
						local = spec.Name.Name
					}
					guarded[local] = name
				}
			}
		}
		ast.Inspect(file, func(node ast.Node) bool {
			if selector, ok := node.(*ast.SelectorExpr); ok {
				if x, ok := selector.X.(*ast.Ident); ok && x.Obj == nil {
					if name, ok := guarded[x.Name]; ok && !pure[name][selector.Sel.Name] {
						t.Errorf("%s uses %s.%s: files and pictures are read through package parse", path, name, selector.Sel.Name)
					}
				}
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
