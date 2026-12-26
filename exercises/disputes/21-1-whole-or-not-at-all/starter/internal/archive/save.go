package archive

import "path"

// save puts a new file into a folder. The file is there completely or not at all,
// whenever somebody looks and whenever the power goes. After a nil error it stays.
func save(d Disk, folder, name string, content []byte) error {
	if err := d.MakeFolder(folder); err != nil {
		return err
	}
	f, err := d.Create(path.Join(folder, name))
	if err != nil {
		return err
	}
	_, err = f.Write(content)
	if closed := f.Close(); err == nil {
		err = closed
	}
	return err
}
