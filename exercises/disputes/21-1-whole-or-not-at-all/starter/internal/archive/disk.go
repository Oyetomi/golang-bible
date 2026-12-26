package archive

import (
	"io"
	"io/fs"
	"os"
	"path"
	"runtime"
	"sync"
)

// A Disk is what the archive asks of a file system. It's an interface because of the
// tests. Nobody can pull the plug of a computer after each step of the work, but a
// test can bring a Disk that forgets what a real one would forget.
//
// Names use a slash, also on Windows, and stay inside the archive's folder.
type Disk interface {
	// MakeFolder makes a folder, unless it's there. After that it survives a power cut.
	MakeFolder(name string) error
	// Create makes a new, empty file. It's an error when the name is taken.
	Create(name string) (File, error)
	// Rename gives a file another name in one step. Nobody ever sees half of it. A file
	// that had the new name before is gone.
	Rename(from, to string) error
	// Remove takes a file away.
	Remove(name string) error
	// SyncFolder waits until the names in a folder would survive a power cut. A File's
	// Sync only does that for what's inside the file.
	SyncFolder(name string) error
	// Files is for reading.
	Files() fs.FS
}

// A File is open for writing.
type File interface {
	io.Writer
	Sync() error // waits until what was written would survive a power cut
	Close() error
}

// A Folder is a Disk: a folder on this computer.
type Folder struct {
	root *os.Root

	mu   sync.Mutex
	made map[string]bool // the folders that are surely on the disk
}

// OpenFolder opens the folder at the given place and makes it when it's missing.
func OpenFolder(place string) (*Folder, error) {
	if err := os.MkdirAll(place, 0o750); err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(place)
	if err != nil {
		return nil, err
	}
	return &Folder{root: root, made: map[string]bool{}}, nil
}

func (f *Folder) MakeFolder(name string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.made[name] {
		return nil
	}
	if err := f.root.MkdirAll(name, 0o750); err != nil {
		return err
	}
	// It may have been there already and still not be on the disk.
	if err := f.SyncFolder(path.Dir(name)); err != nil {
		return err
	}
	f.made[name] = true
	return nil
}

func (f *Folder) Create(name string) (File, error) {
	return f.root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o640)
}

func (f *Folder) Rename(from, to string) error { return f.root.Rename(from, to) }

func (f *Folder) Remove(name string) error { return f.root.Remove(name) }

func (f *Folder) SyncFolder(name string) error {
	if runtime.GOOS == "windows" {
		return nil // Windows has no such call for a folder
	}
	dir, err := f.root.Open(name)
	if err != nil {
		return err
	}
	defer dir.Close()
	return dir.Sync()
}

func (f *Folder) Files() fs.FS { return f.root.FS() }

// Close gives the folder back.
func (f *Folder) Close() error { return f.root.Close() }
