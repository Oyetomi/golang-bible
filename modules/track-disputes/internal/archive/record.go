// Package archive keeps every event that Meridian has published, in compressed files,
// one folder for each day. It knows what an event's envelope looks like and nothing
// about disputes. Package questions does.
package archive

import (
	"bytes"
	"cmp"
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"time"
	"uuid"

	"meridian/internal/messaging"
)

// A Record is one event as the archive keeps it, one line of JSON. People will read
// these files in ten years, so a field may join, and none may change or go.
type Record struct {
	ID            string          `json:"id"`
	Subject       string          `json:"subject"`
	About         string          `json:"about,omitempty"` // such as D-17
	Time          time.Time       `json:"time"`            // when it happened
	KeptAt        time.Time       `json:"kept_at"`         // when it reached the archive
	CorrelationID string          `json:"correlation_id"`
	CausationID   string          `json:"causation_id,omitempty"`
	Imported      string          `json:"imported,omitempty"` // which import brought it, if one did
	Data          json.RawMessage `json:"data"`
}

func recordOf(m messaging.Message, now time.Time) Record {
	return Record{
		ID: m.ID, Subject: m.Subject, About: m.About, Time: m.Time.UTC(), KeptAt: now.UTC(),
		CorrelationID: m.CorrelationID, CausationID: m.CausationID, Data: m.Data,
	}
}

// Message returns the event as it once traveled.
func (r Record) Message() messaging.Message {
	return messaging.Message{
		ID: r.ID, Subject: r.Subject, About: r.About, Time: r.Time,
		CorrelationID: r.CorrelationID, CausationID: r.CausationID, Data: r.Data,
	}
}

// folderOf returns the folder of the day on which something happened, in UTC. The form
// day=2027-03-24 is one that other tools read as a column called day.
func folderOf(at time.Time) string { return "day=" + at.UTC().Format(time.DateOnly) }

// ending is how the name of a finished file ends. Readers look at nothing else.
const ending = ".jsonl.gz"

// newName returns a name that no other file has. Names sort by when they were made.
func newName() string { return uuid.NewV7().String() + ending }

// pack turns records into the content of a file.
func pack(records []Record) ([]byte, error) {
	var file bytes.Buffer
	zip := gzip.NewWriter(&file)
	lines := json.NewEncoder(zip) // ends each value with a new line
	lines.SetEscapeHTML(false)    // or a < in the content would be written as \u003c
	for _, r := range records {
		if err := lines.Encode(r); err != nil {
			return nil, fmt.Errorf("%s %s: %w", r.Subject, r.ID, err)
		}
	}
	if err := zip.Close(); err != nil {
		return nil, err
	}
	return file.Bytes(), nil
}

// unpack hands out the records of a file. A file that was cut off or damaged gives an
// error: gzip ends with a checksum and the length.
func unpack(file io.Reader, hand func(Record)) error {
	zip, err := gzip.NewReader(file)
	if err != nil {
		return err
	}
	for lines := json.NewDecoder(zip); ; {
		var r Record
		if err := lines.Decode(&r); errors.Is(err, io.EOF) {
			return nil
		} else if err != nil {
			return err
		}
		hand(r)
	}
}

// inOrder sorts records by when they happened.
func inOrder(records []Record) {
	slices.SortFunc(records, func(a, b Record) int {
		return cmp.Or(a.Time.Compare(b.Time), a.KeptAt.Compare(b.KeptAt), cmp.Compare(a.ID, b.ID))
	})
}
