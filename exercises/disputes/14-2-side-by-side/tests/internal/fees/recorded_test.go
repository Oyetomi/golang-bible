package fees_test

import (
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"meridian/internal/fees"
)

// recorded returns three real nights and the fee that the recording has for
// each dispute.
func recorded(t *testing.T, name string) (nights []fees.Night, want [][]int64) {
	t.Helper()
	text, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	for line := range strings.Lines(string(text)) {
		line = strings.TrimSpace(line)
		if run, ok := strings.CutPrefix(line, "night "); ok {
			nights = append(nights, fees.Night{Run: moment(t, run)})
			want = append(want, nil)
			continue
		}
		dispute, fee, _ := strings.Cut(line, " = ")
		f := strings.Split(dispute, ";")
		if len(f) != 6 || len(nights) == 0 {
			t.Fatalf("%s: can't read the line %q", name, line)
		}
		if fee == "nothing" {
			fee = "0"
		}
		last := len(nights) - 1
		nights[last].Disputes = append(nights[last].Disputes, fees.Dispute{
			ID: f[0], MerchantID: f[1], AmountCents: number(t, f[2]), Reason: f[3], OpenedAt: moment(t, f[4]), Round: int(number(t, f[5])),
		})
		want[last] = append(want[last], number(t, fee))
	}
	return nights, want
}

func number(t *testing.T, s string) int64 {
	t.Helper()
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func moment(t *testing.T, s string) time.Time {
	t.Helper()
	at, err := time.Parse(time.RFC3339, s)
	if err != nil {
		t.Fatal(err)
	}
	return at
}
