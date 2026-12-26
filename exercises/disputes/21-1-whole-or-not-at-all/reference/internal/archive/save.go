package archive

import (
	"path"
	"uuid"
)

// save puts a new file into a folder. The file is there completely or not at all,
// whenever somebody looks and whenever the power goes. After a nil error it stays.
func save(d Disk, folder, name string, content []byte) error {
	if err := d.MakeFolder(folder); err != nil {
		return err
	}
	// No reader opens a name that ends like this. It's a new one each time, because a crash
	// may have left an old draft of the same file.
	draft := path.Join(folder, uuid.New().String()+".draft")
	if err := write(d, draft, content); err != nil {
		_ = d.Remove(draft) // if this fails too, a draft stays, and it does no harm
		return err
	}
	if err := d.Rename(draft, path.Join(folder, name)); err != nil {
		return err
	}
	return d.SyncFolder(folder)
}

// write fills a new file, and returns when what's inside is safe.
func write(d Disk, name string, content []byte) error {
	f, err := d.Create(name)
	if err != nil {
		return err
	}
	_, err = f.Write(content)
	if err == nil {
		err = f.Sync() // before the name changes: see Rename in save
	}
	if closed := f.Close(); err == nil {
		err = closed
	}
	return err
}
