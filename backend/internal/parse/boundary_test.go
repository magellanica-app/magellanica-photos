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
	"metadata": names("Metadata", "Camera", "Location", "Date", "Details", "TakenAt", "MotionTag",
		"Words", "EmbeddedWords", "TagNames", "HasTag"),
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

// readers are the folders of the backend that may read files: this package, those it reads
// with, and the benchmark of them, which is not part of the application.
var readers = names("internal/parse", "internal/media", "internal/metadata", "cmd/imgbench")

// tool tells whether call starts a program that reads pictures or videos. vaapi may start ffmpeg:
// the application asks it only what ffmpeg and the graphics can do, and the transcoder, which
// has a container of its own, makes the copies.
func tool(path string, call *ast.CallExpr) (string, bool) {
	selector, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || strings.Contains(path, "internal/vaapi/") {
		return "", false
	}
	if x, ok := selector.X.(*ast.Ident); !ok || x.Name != "exec" {
		return "", false
	}
	first := map[string]int{"Command": 0, "CommandContext": 1}
	at, ok := first[selector.Sel.Name]
	if !ok || len(call.Args) <= at {
		return "", false
	}
	literal, ok := call.Args[at].(*ast.BasicLit)
	if !ok {
		return "", false
	}
	name, _ := strconv.Unquote(literal.Value)
	name = filepath.Base(name)
	return name, name == "ffmpeg" || name == "ffprobe" || name == "exiftool" || strings.HasPrefix(name, "vips")
}

func TestNothingParsesOutside(t *testing.T) {
	root := filepath.Join("..", "..")
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if relative, err := filepath.Rel(root, path); err == nil && readers[filepath.ToSlash(relative)] {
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
			if call, ok := node.(*ast.CallExpr); ok {
				if name, ok := tool(filepath.ToSlash(path), call); ok {
					t.Errorf("%s starts %s: files and pictures are read through package parse", path, name)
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
