package fees_test

import (
	"bytes"
	"errors"
	"fmt"
	"log"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"meridian/internal/fees"
)

// everybody returns a night with two disputes for each of n merchants. The old
// code asks 1 cent for each, and the new code 2.
func everybody(n int) (night fees.Night, a, b *answer) {
	night.Run = time.Date(2027, time.March, 2, 0, 30, 0, 0, time.UTC)
	a, b = &answer{}, &answer{}
	for i := range 2 * n {
		night.Disputes = append(night.Disputes, fees.Dispute{ID: fmt.Sprintf("D-%d", i+1), MerchantID: fmt.Sprintf("M-%d", i%n+1), Round: 1})
		a.fees, b.fees = append(a.fees, 1), append(b.fees, 2)
	}
	return night, a, b
}

// whoMoved returns the merchants who got the new answer.
func whoMoved(t *testing.T, merchants, share int) map[string]bool {
	t.Helper()
	night, a, b := everybody(merchants)
	s, _ := compare(a, b)
	s.Share = share
	got, err := s.Fees(night)
	if err != nil {
		t.Fatalf("Fees with a share of %d returned the error %v", share, err)
	}
	moved := map[string]bool{}
	for i, d := range night.Disputes {
		if is, seen := moved[d.MerchantID]; seen && is != (got[i] == 2) {
			t.Fatalf("with a share of %d, one dispute of %s has the new fee and another one the old fee. A merchant can't have two price lists in one night", share, d.MerchantID)
		}
		moved[d.MerchantID] = got[i] == 2
	}
	for id, is := range moved {
		if !is {
			delete(moved, id)
		}
	}
	return moved
}

func TestShare(t *testing.T) {
	const merchants = 1000
	t.Run("a share of 0 moves nobody", func(t *testing.T) {
		if got := len(whoMoved(t, merchants, 0)); got != 0 {
			t.Errorf("%d of %d merchants have the new fee; want none", got, merchants)
		}
	})
	t.Run("a share of 100 moves everybody", func(t *testing.T) {
		if got := len(whoMoved(t, merchants, 100)); got != merchants {
			t.Errorf("%d of %d merchants have the new fee; want all of them", got, merchants)
		}
	})
	t.Run("a share of 10 moves about one merchant in ten", func(t *testing.T) {
		if got := len(whoMoved(t, merchants, 10)); got < 60 || got > 140 {
			t.Errorf("%d of %d merchants have the new fee; want about 100", got, merchants)
		}
	})
	t.Run("a merchant gets the same answer every night", func(t *testing.T) {
		first := whoMoved(t, merchants, 50)
		for range 5 {
			again := whoMoved(t, merchants, 50)
			for id := range first {
				if !again[id] {
					t.Fatalf("%s had the new fee one night and the old fee the next, with the same share", id)
				}
			}
		}
	})
	t.Run("a larger share never moves anybody back", func(t *testing.T) {
		before := whoMoved(t, merchants, 5)
		for _, share := range []int{10, 25, 50, 100} {
			now := whoMoved(t, merchants, share)
			for id := range before {
				if !now[id] {
					t.Fatalf("%s had moved, and at a share of %d they are back with the old fee", id, share)
				}
			}
			before = now
		}
	})
	t.Run("differences are reported for merchants who have moved, too", func(t *testing.T) {
		night, a, b := everybody(20)
		s, h := compare(a, b)
		s.Share = 100
		s.Fees(night)
		if len(h.differences) != len(night.Disputes) {
			t.Fatalf("%d of %d differences were reported; want all of them, because the comparison is what tells you to go back", len(h.differences), len(night.Disputes))
		}
		if d := h.differences[0]; d.Old != 1 || d.New != 2 {
			t.Errorf("the report says old %d and new %d; want old 1 and new 2", d.Old, d.New)
		}
	})
	t.Run("when the new code fails, everybody gets the old answer", func(t *testing.T) {
		night, a, _ := everybody(20)
		s, h := compare(a, &answer{err: errors.New("no price list")})
		s.Share = 100
		got, err := s.Fees(night)
		if err != nil || !slices.Equal(got, a.fees) {
			t.Errorf("Fees returned %v and the error %v; want the old answers", got, err)
		}
		if len(h.trouble) != 1 {
			t.Errorf("Trouble heard %v; want one error", h.trouble)
		}
	})
}

func TestTheSetting(t *testing.T) {
	log.SetOutput(t.Output())
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	night := fees.Night{Run: threeDisputes().Run, Disputes: []fees.Dispute{dispute(func(d *fees.Dispute) { d.MerchantID = "M-14" })}}
	run := func(t *testing.T, setting string) (string, error) {
		t.Setenv("FEES_SHARE", setting)
		var file bytes.Buffer
		err := fees.RunNight(night, &file)
		return file.String(), err
	}
	t.Run("FEES_SHARE decides which fee billing books, and 0 is the way back", func(t *testing.T) {
		for _, tc := range []struct{ setting, want string }{
			{"0", "D-17;M-14;2500\n"}, {"100", "D-17;M-14;1500\n"}, {"0", "D-17;M-14;2500\n"},
		} {
			if file, err := run(t, tc.setting); err != nil || !strings.Contains(file, tc.want) {
				t.Errorf("with FEES_SHARE=%s the file is %q and the error %v; want the line %q", tc.setting, file, err, tc.want)
			}
		}
	})
	t.Run("a setting that makes no sense stops the job before it writes anything", func(t *testing.T) {
		for _, setting := range []string{"", "ten", "101", "-1", "0.5"} {
			if file, err := run(t, setting); err == nil || file != "" {
				t.Errorf("with FEES_SHARE=%q the file is %q and the error %v; want no file and an error", setting, file, err)
			}
		}
	})
}
