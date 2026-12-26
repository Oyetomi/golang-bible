// Package plant makes a fresh copy of the program and changes something in it.
package plant

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// An Edit replaces a text that is in a file exactly once.
type Edit struct{ File, Old, New string }

// Fresh copies the program from the current folder into a new one and applies the
// edits there.
func Fresh(edits ...Edit) (dir string, err error) {
	if dir, err = os.MkdirTemp("", "fresh-"); err != nil {
		return "", err
	}
	defer func() {
		if err != nil {
			_ = os.RemoveAll(dir)
		}
	}()
	for _, name := range []string{"api", "cmd", "internal"} {
		if err := os.CopyFS(filepath.Join(dir, name), os.DirFS(name)); err != nil {
			return "", err
		}
	}
	for _, name := range []string{"go.mod", "go.sum", "sqlc.yaml", "tools.mod", "tools.sum"} {
		text, err := os.ReadFile(name)
		if err == nil {
			err = os.WriteFile(filepath.Join(dir, name), text, 0o644)
		}
		if err != nil {
			return "", err
		}
	}
	for _, e := range edits {
		path := filepath.Join(dir, e.File)
		text, err := os.ReadFile(path)
		if err != nil {
			return "", err
		}
		if n := strings.Count(string(text), e.Old); n != 1 {
			return "", fmt.Errorf("%q is %d times in %s; want once", e.Old, n, e.File)
		}
		if err := os.WriteFile(path, []byte(strings.Replace(string(text), e.Old, e.New, 1)), 0o644); err != nil {
			return "", err
		}
	}
	return dir, nil
}
