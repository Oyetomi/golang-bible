// Package contextmap compares the program with the map that we have drawn of it. It reads
// the source as text and starts no other program, so it's quick, and it runs with all
// the other tests.
package contextmap

import (
	"fmt"
	"go/parser"
	"go/token"
	"io/fs"
	"path"
	"strconv"
	"strings"
)

// An arrow is one import of a package of ours by another part.
type arrow struct {
	from, to string // packages without internal/ in front, such as disputes/pgstore
	at       string // the file and the line
}

// partOf returns the first folder. All packages below it are one part.
func partOf(pkg string) string {
	part, _, _ := strings.Cut(pkg, "/")
	return part
}

// arrows reads the imports of every Go file below internal/. Tests are left out: they may
// need a neighbour to set something up, and no program contains them.
func arrows(root fs.FS) (all []arrow, err error) {
	module, err := moduleName(root)
	if err != nil {
		return nil, err
	}
	err = fs.WalkDir(root, "internal", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			return err
		}
		text, err := fs.ReadFile(root, name)
		if err != nil {
			return err
		}
		files := token.NewFileSet()
		file, err := parser.ParseFile(files, name, text, parser.ImportsOnly)
		if err != nil {
			return err
		}
		for _, i := range file.Imports {
			imported, err := strconv.Unquote(i.Path.Value)
			if err != nil {
				return err
			}
			ours, ok := strings.CutPrefix(imported, module+"/")
			if !ok {
				continue // the standard library, or somebody else's
			}
			all = append(all, arrow{
				from: strings.TrimPrefix(path.Dir(name), "internal/"),
				to:   strings.TrimPrefix(ours, "internal/"),
				at:   fmt.Sprintf("%s:%d", name, files.Position(i.Pos()).Line),
			})
		}
		return nil
	})
	return all, err
}

func moduleName(root fs.FS) (string, error) {
	text, err := fs.ReadFile(root, "go.mod")
	if err != nil {
		return "", err
	}
	for line := range strings.Lines(string(text)) {
		if name, ok := strings.CutPrefix(line, "module "); ok {
			return strings.TrimSpace(name), nil
		}
	}
	return "", fmt.Errorf("go.mod names no module")
}
