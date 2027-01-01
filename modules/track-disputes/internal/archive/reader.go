package archive

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"iter"
	"path"
	"slices"
	"strings"
	"time"
)

// An Archive answers questions about the past from the files that a Writer made.
type Archive struct {
	files fs.FS
	ahead int // how many days are in memory at the same time, at most
}

// New returns an Archive that reads so many days at the same time.
func New(files fs.FS, ahead int) *Archive { return &Archive{files, max(ahead, 1)} }

// Read hands out the events that happened from the moment from on and before to, the
// oldest first, each one once. With subjects, it hands out only those. It opens only
// the folders of these days, reads several at once, and keeps no more than those in
// memory. After an error it ends.
func (a *Archive) Read(ctx context.Context, from, to time.Time, subjects ...string) iter.Seq2[Record, error] {
	return func(yield func(Record, error) bool) {
		folders, err := a.folders(from, to)
		if err != nil {
			yield(Record{}, err)
			return
		}
		var ahead []chan day // the days that are being read, the oldest first
		for len(folders) > 0 || len(ahead) > 0 {
			for len(folders) > 0 && len(ahead) < a.ahead {
				folder, done := folders[0], make(chan day, 1) // room for one, so nobody waits for us
				folders = folders[1:]
				go func() { done <- a.read(ctx, folder, subjects) }()
				ahead = append(ahead, done)
			}
			d := <-ahead[0]
			ahead = ahead[1:]
			if d.err != nil {
				yield(Record{}, d.err)
				return
			}
			for _, r := range d.records {
				if r.Time.Before(from) || !r.Time.Before(to) {
					continue // the first and the last day may lie in the span only in part
				}
				if !yield(r, nil) {
					return
				}
			}
		}
	}
}

// folders lists the folders of the days that touch the span, the oldest first.
func (a *Archive) folders(from, to time.Time) ([]string, error) {
	entries, err := fs.ReadDir(a.files, ".") // sorted by name, and so by day
	if err != nil {
		return nil, err
	}
	first, last := folderOf(from), folderOf(to.Add(-1)) // to itself isn't in the span
	var folders []string
	for _, e := range entries {
		if name := e.Name(); strings.HasPrefix(name, "day=") && first <= name && name <= last {
			folders = append(folders, name)
		}
	}
	return folders, nil
}

// A day is what's in one folder, or why it can't be read.
type day struct {
	records []Record
	err     error
}

// read reads a whole folder: each event once, the oldest first.
func (a *Archive) read(ctx context.Context, folder string, subjects []string) day {
	for try := 1; ; try++ {
		names, err := finished(a.files, folder)
		if err != nil {
			return day{err: err}
		}
		records, err := a.readFiles(ctx, names, subjects)
		if errors.Is(err, fs.ErrNotExist) && try < 10 {
			// Merge is putting these files together, so give it a moment and look again.
			time.Sleep(time.Duration(try) * 10 * time.Millisecond)
			continue
		}
		if err != nil {
			return day{err: err}
		}
		inOrder(records)
		return day{records: records}
	}
}

func (a *Archive) readFiles(ctx context.Context, names, subjects []string) ([]Record, error) {
	var records []Record
	seen := map[string]bool{} // an event that came twice is in this folder twice
	for _, name := range names {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		content, err := fs.ReadFile(a.files, name)
		if err != nil {
			return nil, err
		}
		err = unpack(bytes.NewReader(content), func(r Record) {
			if len(subjects) > 0 && !slices.Contains(subjects, r.Subject) || seen[r.ID] {
				return
			}
			seen[r.ID] = true
			records = append(records, r)
		})
		if err != nil {
			return nil, fmt.Errorf("%s can't be read: %w", name, err)
		}
	}
	return records, nil
}

// finished lists the finished files in a folder, and no drafts.
func finished(files fs.FS, folder string) ([]string, error) {
	entries, err := fs.ReadDir(files, folder)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ending) {
			names = append(names, path.Join(folder, e.Name()))
		}
	}
	return names, nil
}
