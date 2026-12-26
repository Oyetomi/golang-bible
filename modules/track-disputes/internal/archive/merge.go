package archive

import (
	"context"
	"errors"
	"io/fs"
	"path"
	"strings"
	"time"
)

// Merge makes one file out of all the files of each day before today. Quiet hours leave
// hundreds of tiny files, and those are slow to read and hardly get smaller. It can be
// stopped at any moment, and run again: until the old files are gone, an event is there
// twice, and readers drop the second one.
func Merge(ctx context.Context, d Disk, now time.Time) error {
	folders, err := New(d.Files(), 1).folders(time.Time{}, now.Truncate(24*time.Hour))
	if err != nil {
		return err
	}
	for _, folder := range folders {
		if err := errors.Join(sweep(d, folder, now), mergeDay(ctx, d, folder)); err != nil {
			return err
		}
	}
	return nil
}

func mergeDay(ctx context.Context, d Disk, folder string) error {
	old, err := finished(d.Files(), folder)
	if err != nil || len(old) < 2 {
		return err
	}
	records, err := New(d.Files(), 1).readFiles(ctx, old, nil)
	if err != nil {
		return err
	}
	if err := saveRecords(d, folder, records); err != nil {
		return err
	}
	for _, name := range old { // only now, when the new file is safe
		if err := d.Remove(name); err != nil {
			return err
		}
	}
	return d.SyncFolder(folder)
}

// sweep removes drafts that a crash left behind. A young one may be somebody's work.
func sweep(d Disk, folder string, now time.Time) error {
	entries, err := fs.ReadDir(d.Files(), folder)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".draft") {
			continue
		}
		if info, err := e.Info(); err != nil || now.Sub(info.ModTime()) < 24*time.Hour {
			continue
		}
		if err := d.Remove(path.Join(folder, e.Name())); err != nil {
			return err
		}
	}
	return nil
}
