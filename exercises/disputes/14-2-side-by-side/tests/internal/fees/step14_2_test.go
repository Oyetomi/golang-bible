package fees_test

import (
	"bytes"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"meridian/internal/fees"
	old "meridian/legacy/fees"
)

const oldRecording = "../../legacy/fees/testdata/nights.golden"

// answer is a Calculator that a test makes up. It counts how often it's asked.
type answer struct {
	fees  []int64
	err   error
	do    func(fees.Night)
	asked int
}

func (a *answer) Fees(n fees.Night) ([]int64, error) {
	a.asked++
	if a.do != nil {
		a.do(n)
	}
	return slices.Clone(a.fees), a.err
}

func threeDisputes() fees.Night {
	run := time.Date(2027, time.March, 2, 0, 30, 0, 0, time.UTC)
	d := fees.Dispute{ID: "D-17", MerchantID: "M-4", AmountCents: 4250, Reason: "goods_not_received", OpenedAt: run.Add(-15 * time.Hour), Round: 1}
	n := fees.Night{Run: run, Disputes: []fees.Dispute{d, d, d}}
	n.Disputes[1].ID, n.Disputes[1].MerchantID = "D-18", "M-9"
	n.Disputes[2].ID = "D-19"
	return n
}

// heard collects what a SideBySide reports.
type heard struct {
	differences []fees.Difference
	trouble     []error
}

func compare(a, b fees.Calculator) (fees.SideBySide, *heard) {
	h := &heard{}
	return fees.SideBySide{
		Old: a, New: b,
		Report:  func(d fees.Difference) { h.differences = append(h.differences, d) },
		Trouble: func(err error) { h.trouble = append(h.trouble, err) },
	}, h
}

func TestOldCodeBehindTheSeam(t *testing.T) {
	nights, want := recorded(t, oldRecording)
	t.Run("the old code gives the recorded fees when it is asked through the seam", func(t *testing.T) {
		for i, n := range nights {
			got, err := fees.Old{}.Fees(n)
			if err != nil || !slices.Equal(got, want[i]) {
				t.Errorf("night of %v: Old.Fees returned %v and the error %v; want %v", n.Run, got, err, want[i])
			}
		}
	})
	t.Run("billing gets the same file as before, byte for byte", func(t *testing.T) {
		for _, n := range nights {
			var before, after bytes.Buffer
			clear(old.Count)
			old.Now = func() time.Time { return n.Run }
			var rows []old.Row
			for _, d := range n.Disputes {
				rows = append(rows, old.Row{ID: d.ID, Merchant: d.MerchantID, Cents: d.AmountCents, Reason: d.Reason, Opened: d.OpenedAt, Round: d.Round})
			}
			if err := old.ChargeNight(rows, &before); err != nil {
				t.Fatal(err)
			}
			if err := fees.ChargeNight(n, fees.Old{}, &after); err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(before.Bytes(), after.Bytes()) {
				t.Errorf("night of %v: the file from the new job differs from the old one", n.Run)
			}
		}
	})
}

func TestSideBySide(t *testing.T) {
	t.Run("the caller gets the old answers", func(t *testing.T) {
		s, _ := compare(&answer{fees: []int64{1500, 900, 1500}}, &answer{fees: []int64{1, 2, 3}})
		got, err := s.Fees(threeDisputes())
		if want := []int64{1500, 900, 1500}; err != nil || !slices.Equal(got, want) {
			t.Errorf("Fees returned %v and the error %v; want the old answers %v", got, err, want)
		}
	})
	t.Run("each side is asked once for a night", func(t *testing.T) {
		a, b := &answer{fees: []int64{1500, 900, 1500}}, &answer{fees: []int64{1500, 900, 1500}}
		s, _ := compare(a, b)
		s.Fees(threeDisputes())
		if a.asked != 1 || b.asked != 1 {
			t.Errorf("the old code was asked %d times and the new code %d times; want once each. If one of them acts and doesn't only answer, asking twice means acting twice", a.asked, b.asked)
		}
	})
	t.Run("a dispute with two answers is reported, with both of them", func(t *testing.T) {
		n := threeDisputes()
		s, h := compare(&answer{fees: []int64{1500, 900, 1500}}, &answer{fees: []int64{1500, 900, 2000}})
		s.Fees(n)
		want := []fees.Difference{{Run: n.Run, Dispute: n.Disputes[2], Nth: 2, Old: 1500, New: 2000}}
		if !slices.Equal(h.differences, want) {
			t.Errorf("only the answers for D-19 differ, M-4's second dispute of the night.\nreported: %+v\nwant:     %+v", h.differences, want)
		}
	})
	t.Run("when the two agree, nothing is reported", func(t *testing.T) {
		s, h := compare(&answer{fees: []int64{1500, 900, 1500}}, &answer{fees: []int64{1500, 900, 1500}})
		s.Fees(threeDisputes())
		if len(h.differences) != 0 || len(h.trouble) != 0 {
			t.Errorf("reported %v and %v; want nothing", h.differences, h.trouble)
		}
	})

	broken := errors.New("no price list")
	for _, tc := range []struct {
		name string
		new  *answer
		want string
	}{
		{"an error in the new code", &answer{err: broken}, "no price list"},
		{"a panic in the new code", &answer{do: func(fees.Night) { panic("index out of range") }}, "index out of range"},
		{"a new answer that is too short", &answer{fees: []int64{1500}}, ""},
	} {
		t.Run(tc.name+" is trouble for us, and the caller doesn't notice", func(t *testing.T) {
			s, h := compare(&answer{fees: []int64{1500, 900, 1500}}, tc.new)
			var got []int64
			var err error
			if p := caught(func() { got, err = s.Fees(threeDisputes()) }); p != nil {
				t.Fatalf("the panic %v reached the caller; the night's file would never be written", p)
			}
			if want := []int64{1500, 900, 1500}; err != nil || !slices.Equal(got, want) {
				t.Errorf("Fees returned %v and the error %v; want the old answers %v and no error", got, err, want)
			}
			if len(h.trouble) != 1 || !strings.Contains(h.trouble[0].Error(), tc.want) {
				t.Errorf("Trouble heard %v; want one error that contains %q", h.trouble, tc.want)
			}
		})
	}

	t.Run("an error in the old code goes to the caller", func(t *testing.T) {
		s, _ := compare(&answer{err: broken}, &answer{fees: []int64{1500, 900, 1500}})
		if got, err := s.Fees(threeDisputes()); !errors.Is(err, broken) {
			t.Errorf("Fees returned %v and the error %v; want the old code's error", got, err)
		}
	})
	t.Run("the new code can't change the disputes that the caller has", func(t *testing.T) {
		n := threeDisputes()
		messy := &answer{fees: []int64{900, 1500, 1500}, do: func(n fees.Night) {
			slices.SortFunc(n.Disputes, func(a, b fees.Dispute) int { return -strings.Compare(a.MerchantID, b.MerchantID) })
		}}
		s, h := compare(&answer{fees: []int64{1500, 900, 1500}}, messy)
		s.Fees(n)
		if !slices.Equal(n.Disputes, threeDisputes().Disputes) {
			t.Error("the new code sorted its disputes, and that changed the caller's order too. The caller puts fees and disputes together by position, so merchants would pay each other's fees")
		}
		if messy.asked == 1 && len(h.differences) > 0 && h.differences[0].Dispute.ID != "D-17" {
			t.Errorf("the first difference is about D-17, and the report says %s", h.differences[0].Dispute.ID)
		}
	})
}

// caught runs f and returns what it panicked with.
func caught(f func()) (p any) {
	defer func() { p = recover() }()
	f()
	return nil
}
