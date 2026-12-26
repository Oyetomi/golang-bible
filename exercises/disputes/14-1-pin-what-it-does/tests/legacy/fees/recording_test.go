package fees

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"
)

// The recording holds three real nights and what the code charged for them.
// Nobody has checked that these fees are right. They are what it does.
const recording = "testdata/nights.golden"

var update = flag.Bool("update", false, "record what the code charges now")

func TestRecording(t *testing.T) {
	before, err := os.ReadFile(recording)
	if err != nil {
		t.Fatal(err)
	}
	nights, err := parse(string(before))
	if err != nil {
		t.Fatal(err)
	}
	var after bytes.Buffer
	for _, n := range nights {
		record(t, &after, n)
	}
	if *update {
		if err := os.WriteFile(recording, after.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	t.Run("every fee of three real nights is what it was before anybody touched the code", func(t *testing.T) {
		want, got := strings.Split(string(before), "\n"), strings.Split(after.String(), "\n")
		shown := 0
		for i := range want {
			if i < len(got) && got[i] == want[i] {
				continue
			}
			if shown++; shown > 3 {
				t.Fatal("and more lines like these")
			}
			t.Errorf("line %d of %s has changed.\nit was: %s\nnow:     %s", i+1, recording, want[i], got[min(i, len(got)-1)])
		}
	})
}

// charge runs the code for one night, as cron does, and returns billing's file.
func charge(t *testing.T, n Night) string {
	t.Helper()
	real := Now
	defer func() { Now = real }()
	Now = func() time.Time { return n.Run }
	clear(Count) // cron starts a new process for every night
	var file bytes.Buffer
	if err := ChargeNight(n.Rows, &file); err != nil {
		t.Fatalf("ChargeNight returned the error %v", err)
	}
	return file.String()
}

// record writes one line for each dispute, with the fee at the end.
func record(t *testing.T, out *bytes.Buffer, n Night) {
	t.Helper()
	fees := map[string]string{}
	for line := range strings.Lines(charge(t, n)) {
		if f := strings.Split(strings.TrimSpace(line), ";"); len(f) == 3 {
			fees[f[0]] = f[2]
		}
	}
	fmt.Fprintf(out, "night %s\n", n.Run.Format(time.RFC3339))
	for _, r := range n.Rows {
		fee := fees[r.ID]
		if fee == "" {
			fee = "nothing"
		}
		fmt.Fprintf(out, "%s;%s;%d;%s;%s;%d = %s\n", r.ID, r.Merchant, r.Cents, r.Reason, r.Opened.Format(time.RFC3339), r.Round, fee)
	}
}

// parse reads the disputes of a recording. It leaves out the fees.
func parse(text string) ([]Night, error) {
	var nights []Night
	for line := range strings.Lines(text) {
		line = strings.TrimSpace(line)
		if run, ok := strings.CutPrefix(line, "night "); ok {
			at, err := time.Parse(time.RFC3339, run)
			if err != nil {
				return nil, err
			}
			nights = append(nights, Night{Run: at})
			continue
		}
		dispute, _, _ := strings.Cut(line, " = ")
		f := strings.Split(dispute, ";")
		if len(f) != 6 || len(nights) == 0 {
			return nil, fmt.Errorf("can't read the line %q", line)
		}
		cents, err1 := strconv.ParseInt(f[2], 10, 64)
		opened, err2 := time.Parse(time.RFC3339, f[4])
		round, err3 := strconv.Atoi(f[5])
		if err1 != nil || err2 != nil || err3 != nil {
			return nil, fmt.Errorf("can't read the line %q", line)
		}
		n := &nights[len(nights)-1]
		n.Rows = append(n.Rows, Row{ID: f[0], Merchant: f[1], Cents: cents, Reason: f[3], Opened: opened, Round: round})
	}
	return nights, nil
}
