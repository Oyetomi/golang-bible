package files

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"regexp"
	"strings"
	"time"
)

// A Dir is a Store in a folder on this computer.
type Dir struct{ root *os.Root }

// NewDir opens a folder, and makes it if it isn't there. Nothing outside of it can be
// reached, whatever a name looks like.
func NewDir(path string) (*Dir, error) {
	if err := os.MkdirAll(path, 0o700); err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(path)
	if err != nil {
		return nil, err
	}
	d := &Dir{root}
	return d, d.tidy(time.Now())
}

// unfinished is how the name of a file begins as long as it isn't whole. It begins with a
// dot, so check refuses it, and List doesn't show it.
const unfinished = ".unfinished-"

// tidy takes away what killed programs have left unfinished. Nobody else can do that,
// because nobody else sees those files. One hour is far longer than any Save takes.
func (d *Dir) tidy(now time.Time) error {
	entries, err := fs.ReadDir(d.root.FS(), ".")
	if err != nil {
		return err
	}
	for _, e := range entries {
		if !strings.HasPrefix(e.Name(), unfinished) {
			continue
		}
		info, err := e.Info()
		if errors.Is(err, fs.ErrNotExist) || err == nil && now.Sub(info.ModTime()) < time.Hour {
			continue
		}
		if err := errors.Join(err, d.root.RemoveAll(e.Name())); err != nil {
			return err
		}
	}
	return nil
}

// Close ends the work with the folder.
func (d *Dir) Close() error { return d.root.Close() }

// Save writes a file, whole or not at all. An older one with this name is replaced.
//
// TODO: this draft writes straight into the file. Whoever reads it at the same moment
// gets half of it, and so does everybody else when the program is killed in between.
// Write into another file first, one that List doesn't show, and give it the right name
// when it's finished.
func (d *Dir) Save(_ context.Context, name string, content []byte) error {
	if err := check(name); err != nil {
		return err
	}
	f, err := d.root.Create(name)
	if err != nil {
		return err
	}
	for part := range slices(content) {
		if _, err := f.Write(part); err != nil {
			return errors.Join(err, f.Close())
		}
	}
	return f.Close()
}

// slices cuts the content into pieces, as a large file would be.
func slices(content []byte) func(yield func([]byte) bool) {
	return func(yield func([]byte) bool) {
		for len(content) > 0 {
			n := min(len(content), 64<<10)
			if !yield(content[:n]) {
				return
			}
			content = content[n:]
		}
	}
}

// Open returns what is in a file.
func (d *Dir) Open(_ context.Context, name string) ([]byte, error) {
	if err := check(name); err != nil {
		return nil, err
	}
	content, err := d.root.ReadFile(name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("%s: %w", name, ErrNotFound)
	}
	return content, err
}

// List returns all files that are whole. What a killed program left unfinished isn't one.
func (d *Dir) List(context.Context) ([]File, error) {
	entries, err := fs.ReadDir(d.root.FS(), ".")
	if err != nil {
		return nil, err
	}
	var list []File
	for _, e := range entries {
		if check(e.Name()) != nil {
			continue
		}
		info, err := e.Info()
		if errors.Is(err, fs.ErrNotExist) {
			continue // deleted since we asked
		}
		if err != nil {
			return nil, err
		}
		list = append(list, File{Name: e.Name(), Size: info.Size(), SavedAt: info.ModTime()})
	}
	return list, nil
}

// Delete takes a file away. When there is none, that's fine.
func (d *Dir) Delete(_ context.Context, name string) error {
	if err := check(name); err != nil {
		return err
	}
	if err := d.root.Remove(name); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// names are letters, digits, dots and dashes, and they begin with a letter or a digit.
var names = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9.-]{0,199}$`)

func check(name string) error {
	if !names.MatchString(name) {
		return fmt.Errorf("%q: %w", name, ErrName)
	}
	return nil
}
