package archive

import "time"

// Import puts events into the archive that it never heard from the broker. name says
// where they come from and stays with each of them. Running the same import again does
// no harm, as long as each event has the same ID and the same Time as before.
func Import(d Disk, name string, now time.Time, records []Record) error {
	marked := make([]Record, len(records))
	for i, r := range records {
		r.Imported, r.KeptAt, r.Time = name, now.UTC(), r.Time.UTC()
		marked[i] = r
	}
	for folder, records := range byFolder(marked) {
		if err := saveRecords(d, folder, records); err != nil {
			return err
		}
	}
	return nil
}
