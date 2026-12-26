package fees_test

import (
	"flag"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"meridian/internal/fees"
)

// The recording holds three real nights and what each dispute costs. The old
// code made it. Then every difference was decided, and it was recorded again.
const recording = "testdata/nights.golden"

var update = flag.Bool("update", false, "record what the rules charge now")

func TestRecording(t *testing.T) {
	nights, want := recorded(t, recording)
	var after strings.Builder
	var changed []string
	for i, n := range nights {
		got, err := fees.Rules{}.Fees(n)
		if err != nil {
			t.Fatal(err)
		}
		fmt.Fprintf(&after, "night %s\n", n.Run.Format(time.RFC3339))
		for j, d := range n.Disputes {
			fee := fmt.Sprint(got[j])
			if got[j] == 0 {
				fee = "nothing"
			}
			fmt.Fprintf(&after, "%s;%s;%d;%s;%s;%d = %s\n", d.ID, d.MerchantID, d.AmountCents, d.Reason, d.OpenedAt.Format(time.RFC3339), d.Round, fee)
			if got[j] != want[i][j] {
				changed = append(changed, fmt.Sprintf("%s of %s: was %d, now %d", d.ID, d.MerchantID, want[i][j], got[j]))
			}
		}
	}
	if *update {
		if err := os.WriteFile(recording, []byte(after.String()), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	t.Run("every fee of three real nights is the one that was decided", func(t *testing.T) {
		if len(changed) > 0 {
			t.Errorf("%d fees have changed. If that's what you want, run go test ./internal/fees -update and read the difference line by line. The first ones:\n%s",
				len(changed), strings.Join(changed[:min(len(changed), 5)], "\n"))
		}
	})
}
