// Package storetest holds what every disputes.Store promises, as one test. Each
// store runs it, so the service can't tell them apart.
package storetest

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"sync"
	"testing"
	"time"

	"meridian/internal/disputes"
)

// Run checks the store that open returns. It calls open once for each rule and
// wants an empty store every time.
func Run(t *testing.T, open func(t *testing.T) disputes.Store) {
	rule := func(name string, check func(t *testing.T, s disputes.Store)) {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			check(t, open(t))
		})
	}
	rule("ids count up from D-1", func(t *testing.T, s disputes.Store) {
		for _, want := range []string{"D-1", "D-2", "D-3"} {
			if d := add(t, s, newDispute()); d.ID != want {
				t.Errorf("Add gave the id %q; want %q", d.ID, want)
			}
		}
	})
	rule("Get returns everything that Add was given", func(t *testing.T, s disputes.Store) {
		want := newDispute()
		want.ID = add(t, s, want).ID
		same(t, "Get, after Add,", get(t, s, want.ID), want)
	})
	rule("Get returns the same dispute as Add did, to the last digit of the time", func(t *testing.T, s disputes.Store) {
		d := newDispute()
		// Go counts nanoseconds. A store may keep fewer digits, but then it says so.
		d.OpenedAt = d.OpenedAt.Add(123456789 * time.Nanosecond)
		d.EvidenceDueAt = d.OpenedAt.Add(disputes.EvidenceWindow)
		added := add(t, s, d)
		same(t, "Get", get(t, s, added.ID), added)
		if off := d.OpenedAt.Sub(added.OpenedAt); off < 0 || off >= time.Microsecond {
			t.Errorf("opened at %v, kept as %v; a store may cut off less than a microsecond, and never round up", d.OpenedAt, added.OpenedAt)
		}
	})
	rule("times come back in UTC", func(t *testing.T, s disputes.Store) {
		d := get(t, s, add(t, s, newDispute()).ID)
		if d.OpenedAt.Location() != time.UTC || d.EvidenceDueAt.Location() != time.UTC {
			t.Errorf("Get returned opened %v and due %v; want both in UTC", d.OpenedAt, d.EvidenceDueAt)
		}
	})
	rule("Save keeps the evidence, and only for that dispute", func(t *testing.T, s disputes.Store) {
		d, other := add(t, s, newDispute()), add(t, s, newDispute())
		send(t, &d)
		if got := get(t, s, d.ID); got.Evidence != "" {
			t.Errorf("before Save, Get already returned the evidence %q; a caller must get a copy", got.Evidence)
		}
		if err := s.Save(t.Context(), d); err != nil {
			t.Fatalf("Save returned the error %v; want none", err)
		}
		same(t, "Get, after Save,", get(t, s, d.ID), d)
		same(t, "after Save of "+d.ID+", Get of "+other.ID, get(t, s, other.ID), other)
	})
	rule("an id that no dispute has is ErrNotFound", func(t *testing.T, s disputes.Store) {
		add(t, s, newDispute())
		for _, id := range []string{"D-99", "D-01", "d-1", "1", "", "D-1 "} {
			if d, err := s.Get(t.Context(), id); !errors.Is(err, disputes.ErrNotFound) {
				t.Errorf("Get(%q) returned %q and the error %v; want ErrNotFound", id, d.ID, err)
			}
		}
		stranger := newDispute()
		stranger.ID = "D-99"
		if err := s.Save(t.Context(), stranger); !errors.Is(err, disputes.ErrNotFound) {
			t.Errorf("Save of a dispute that was never added returned the error %v; want ErrNotFound", err)
		}
	})
	rule("fifty requests at once each get their own dispute", func(t *testing.T, s disputes.Store) {
		ids := make([]string, 50)
		var wg sync.WaitGroup
		for i := range ids {
			wg.Go(func() {
				d := newDispute()
				d.PaymentID = fmt.Sprintf("P-%d", i)
				kept, err := s.Add(t.Context(), d)
				if err != nil {
					t.Errorf("Add returned the error %v; want none", err)
					return
				}
				ids[i] = kept.ID
				if got, err := s.Get(t.Context(), kept.ID); err != nil || got.PaymentID != d.PaymentID {
					t.Errorf("Get(%q) returned payment %q and the error %v; want payment %q", kept.ID, got.PaymentID, err, d.PaymentID)
				}
			})
		}
		wg.Wait()
		slices.Sort(ids)
		if n := len(slices.Compact(ids)); n != 50 {
			t.Errorf("50 calls of Add gave %d different ids", n)
		}
	})
}

func newDispute() disputes.Dispute {
	opened := time.Date(2027, time.March, 1, 9, 0, 0, 0, time.UTC)
	return disputes.Dispute{
		MerchantID: "M-4", PaymentID: "P-88", AmountCents: 4250, Currency: "USD", Reason: "goods_not_received",
		Status: disputes.NeedsEvidence, OpenedAt: opened, EvidenceDueAt: opened.Add(disputes.EvidenceWindow),
	}
}

func add(t *testing.T, s disputes.Store, d disputes.Dispute) disputes.Dispute {
	t.Helper()
	kept, err := s.Add(t.Context(), d)
	if err != nil {
		t.Fatalf("Add returned the error %v; want none", err)
	}
	return kept
}

func get(t *testing.T, s disputes.Store, id string) disputes.Dispute {
	t.Helper()
	d, err := s.Get(t.Context(), id)
	if err != nil {
		t.Fatalf("Get(%q) returned the error %v; want none", id, err)
	}
	return d
}

// send applies the rule, so that the store gets a dispute that can really exist.
func send(t *testing.T, d *disputes.Dispute) {
	t.Helper()
	if err := d.SendEvidence("courier record: delivered 20 February", d.OpenedAt.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
}

// same names the fields that differ. Whether a time is in UTC is a rule of its own,
// so here only the moment counts.
func same(t *testing.T, what string, got, want disputes.Dispute) {
	t.Helper()
	g, w := reflect.ValueOf(got), reflect.ValueOf(want)
	for i := range g.NumField() {
		a, b := g.Field(i).Interface(), w.Field(i).Interface()
		if at, ok := a.(time.Time); ok {
			a, b = at.UTC(), b.(time.Time).UTC()
		}
		if a != b {
			t.Errorf("%s returned %s = %v; want %v", what, g.Type().Field(i).Name, a, b)
		}
	}
}
