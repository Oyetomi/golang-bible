package archive

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
)

const march24 = "day=2027-03-24"

func TestSave(t *testing.T) {
	content := []byte("a thousand events, compressed")
	name := "one" + ending

	t.Run("the file is in its folder, with its content", func(t *testing.T) {
		d := newTestDisk()
		if err := save(d, march24, name, content); err != nil {
			t.Fatalf("save returned %v", err)
		}
		if got, err := fs.ReadFile(d.Files(), march24+"/"+name); err != nil || !bytes.Equal(got, content) {
			t.Errorf("save wrote %q, and the file has %q (error %v)", content, got, err)
		}
	})
	t.Run("whoever looks while save is working sees the whole file, or no file", func(t *testing.T) {
		d := newTestDisk()
		d.look = func(step string) {
			for file, got := range d.shown() {
				if !bytes.Equal(got, content) {
					t.Errorf("after %q, a reader finds %s with %d of %d bytes", step, file, len(got), len(content))
				}
			}
		}
		if err := save(d, march24, name, content); err != nil {
			t.Fatalf("save returned %v", err)
		}
	})
	t.Run("the power goes at any moment: the file is whole, or not there", func(t *testing.T) {
		for cut := 1; ; cut++ {
			d := newTestDisk()
			d.cut = cut
			_ = save(d, march24, name, content)
			for _, left := range d.afterPowerCut() {
				for file, got := range left.shown() {
					if !bytes.Equal(got, content) {
						t.Fatalf("%s\nAfter the restart, %s has %d of %d bytes", d.story(), file, len(got), len(content))
					}
				}
			}
			if !d.out {
				return // save was finished before the power went
			}
		}
	})
	t.Run("what a crash left behind isn't in the way of a second try", func(t *testing.T) {
		for cut := 1; ; cut++ {
			d := newTestDisk()
			d.cut = cut
			_ = save(d, march24, name, content)
			for _, left := range d.afterPowerCut() {
				if err := save(left, march24, name, content); err != nil {
					t.Fatalf("%s\nAfter the restart, the same save returns the error: %v", d.story(), err)
				}
				if got := left.shown()[march24+"/"+name]; !bytes.Equal(got, content) {
					t.Fatalf("%s\nAfter the restart and the same save again, the file has %d of %d bytes", d.story(), len(got), len(content))
				}
			}
			if !d.out {
				return
			}
		}
	})
	t.Run("after a nil error the file is there, also when the power goes right then", func(t *testing.T) {
		d := newTestDisk()
		if err := save(d, march24, name, content); err != nil {
			t.Fatalf("save returned %v", err)
		}
		for _, left := range d.afterPowerCut() {
			if len(left.shown()) == 0 {
				t.Fatalf("%s\nsave returned nil. Then the power went, and after the restart there's no file", d.story())
			}
		}
	})
	t.Run("a disk that is full gives an error, and no half file", func(t *testing.T) {
		d := newTestDisk()
		d.fill(true)
		if err := save(d, march24, name, content); !errors.Is(err, errFull) {
			t.Errorf("the disk was full, and save returned the error %v", err)
		}
		if files := d.shown(); len(files) > 0 {
			t.Errorf("the disk was full, and a reader finds %v", slices.Sorted(maps.Keys(files)))
		}
	})
}

var (
	errPower = errors.New("the power is gone")
	errFull  = errors.New("no space left on the disk")
)

// A testDisk is a Disk that can lose its power. It keeps two pictures: what programs see,
// and what's really on the disk. Sync carries a file's content from the first to the
// second, and SyncFolder carries the names.
type testDisk struct {
	mu      sync.Mutex
	files   map[string]*testFile // what programs see
	safe    map[string]*testFile // the names that are on the disk
	folders map[string]bool
	steps   []string          // everything that was asked for
	cut     int               // the power goes during this step. 0 is never
	out     bool              // it's gone
	full    bool              // nothing can be written
	look    func(step string) // is called after each step
}

type testFile struct {
	seen []byte // what programs see
	safe []byte // what's on the disk
}

func newTestDisk() *testDisk {
	return &testDisk{files: map[string]*testFile{}, safe: map[string]*testFile{}, folders: map[string]bool{".": true}}
}

// do carries out one step. half is what a power cut in the middle of it leaves behind.
func (d *testDisk) do(step string, work func() error, half func()) error {
	d.mu.Lock()
	if d.out {
		d.mu.Unlock()
		return errPower
	}
	d.steps = append(d.steps, step)
	if len(d.steps) == d.cut {
		d.out = true
		if half != nil {
			half()
		}
		d.mu.Unlock()
		return errPower
	}
	err := work()
	d.mu.Unlock()
	if d.look != nil {
		d.look(step)
	}
	return err
}

func (d *testDisk) MakeFolder(name string) error {
	if d.has(name) {
		return nil
	}
	return d.do("make the folder "+name, func() error { d.folders[name] = true; return nil }, nil)
}

func (d *testDisk) has(folder string) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.folders[folder]
}

func (d *testDisk) Create(name string) (File, error) {
	f := &testFile{}
	err := d.do("create "+name, func() error {
		if !d.folders[path.Dir(name)] {
			return fmt.Errorf("create %s: %w", name, fs.ErrNotExist)
		}
		if d.files[name] != nil {
			return fmt.Errorf("create %s: %w", name, fs.ErrExist)
		}
		d.files[name] = f
		return nil
	}, nil)
	return &openFile{d, name, f}, err
}

func (d *testDisk) Rename(from, to string) error {
	return d.do("rename "+from+" to "+to, func() error {
		if d.files[from] == nil {
			return fmt.Errorf("rename %s: %w", from, fs.ErrNotExist)
		}
		d.files[to] = d.files[from]
		delete(d.files, from)
		return nil
	}, nil)
}

func (d *testDisk) Remove(name string) error {
	return d.do("remove "+name, func() error {
		if d.files[name] == nil {
			return fmt.Errorf("remove %s: %w", name, fs.ErrNotExist)
		}
		delete(d.files, name)
		return nil
	}, nil)
}

func (d *testDisk) SyncFolder(folder string) error {
	return d.do("sync the folder "+folder, func() error {
		in := func(name string, _ *testFile) bool { return path.Dir(name) == folder }
		maps.DeleteFunc(d.safe, in)
		for name, f := range d.files {
			if in(name, f) {
				d.safe[name] = f
			}
		}
		return nil
	}, nil)
}

func (d *testDisk) Files() fs.FS {
	d.mu.Lock()
	defer d.mu.Unlock()
	files := fstest.MapFS{}
	for folder := range d.folders {
		files[folder] = &fstest.MapFile{Mode: fs.ModeDir | 0o755}
	}
	for name, f := range d.files {
		files[name] = &fstest.MapFile{Data: slices.Clone(f.seen), Mode: 0o644}
	}
	return files
}

type openFile struct {
	d    *testDisk
	name string
	f    *testFile
}

func (o *openFile) Write(p []byte) (int, error) {
	n := len(p)
	err := o.d.do(fmt.Sprintf("write %d bytes", n), func() error {
		if o.d.full {
			n = n / 2
		}
		o.f.seen = append(o.f.seen, p[:n]...)
		if o.d.full {
			return errFull
		}
		return nil
	}, func() { o.f.seen = append(o.f.seen, p[:n/2]...) })
	if err != nil && !errors.Is(err, errFull) {
		n = 0
	}
	return n, err
}

func (o *openFile) Sync() error {
	return o.d.do("sync the file", func() error { o.f.safe = slices.Clone(o.f.seen); return nil }, nil)
}

func (o *openFile) Close() error { return o.d.do("close", func() error { return nil }, nil) }

// fill makes the disk full, or gives it room again.
func (d *testDisk) fill(full bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.full = full
}

// afterPowerCut returns what the disk may look like after a restart. What was synced is
// there. For the rest a disk makes no promise, so there are two of them: one has lost
// every name that wasn't synced, and the other has kept the names and only half of what
// wasn't synced inside the files.
func (d *testDisk) afterPowerCut() []*testDisk {
	d.mu.Lock()
	defer d.mu.Unlock()
	forgetful, eager := newTestDisk(), newTestDisk()
	maps.Copy(forgetful.folders, d.folders)
	maps.Copy(eager.folders, d.folders)
	for name, f := range d.safe {
		forgetful.files[name] = &testFile{f.safe, f.safe}
	}
	for name, f := range d.files {
		half := f.safe
		if len(f.seen) > len(f.safe) {
			half = f.seen[:len(f.safe)+(len(f.seen)-len(f.safe))/2]
		}
		eager.files[name] = &testFile{half, half}
	}
	return []*testDisk{forgetful, eager}
}

// shown returns the files that a reader of the archive opens.
func (d *testDisk) shown() map[string][]byte {
	d.mu.Lock()
	defer d.mu.Unlock()
	files := map[string][]byte{}
	for name, f := range d.files {
		if strings.HasSuffix(name, ending) {
			files[name] = f.seen
		}
	}
	return files
}

// story lists what happened, for a message.
func (d *testDisk) story() string {
	d.mu.Lock()
	defer d.mu.Unlock()
	var s strings.Builder
	for i, step := range d.steps {
		if d.out && i == len(d.steps)-1 {
			step = "THE POWER GOES during: " + step
		}
		fmt.Fprintf(&s, "\n  %d. %s", i+1, step)
	}
	return s.String()
}
