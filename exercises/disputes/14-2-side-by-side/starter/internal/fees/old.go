package fees

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	old "meridian/legacy/fees"
)

// Old answers with the code in legacy/fees. That code keeps its state in
// package variables, so only one night can run at a time.
type Old struct{}

func (Old) Fees(n Night) ([]int64, error) {
	old.Now = func() time.Time { return n.Run }
	clear(old.Count) // every night used to be a new process
	rows := make([]old.Row, len(n.Disputes))
	for i, d := range n.Disputes {
		rows[i] = old.Row{ID: d.ID, Merchant: d.MerchantID, Cents: d.AmountCents, Reason: d.Reason, Opened: d.OpenedAt, Round: d.Round}
	}
	var file bytes.Buffer // it thinks this goes to billing
	if err := old.ChargeNight(rows, &file); err != nil {
		return nil, err
	}
	return read(&file, n.Disputes)
}

// read turns the old code's file back into one fee for each dispute.
func read(file io.Reader, disputes []Dispute) ([]int64, error) {
	byID := map[string]int64{}
	lines := bufio.NewScanner(file)
	for lines.Scan() {
		f := strings.Split(lines.Text(), ";")
		if len(f) != 3 || f[0] == "H" {
			continue // the first line and the total
		}
		cents, err := strconv.ParseInt(f[2], 10, 64)
		if err != nil {
			return nil, fmt.Errorf("the old code wrote the line %q: %w", lines.Text(), err)
		}
		byID[f[0]] = cents
	}
	fees := make([]int64, len(disputes))
	for i, d := range disputes {
		fees[i] = byID[d.ID] // a dispute that isn't in the file costs nothing
	}
	return fees, lines.Err()
}
