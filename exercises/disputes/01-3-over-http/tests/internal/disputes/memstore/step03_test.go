package memstore_test

import (
	"errors"
	"sync"
	"testing"

	"meridian/internal/disputes"
	"meridian/internal/disputes/memstore"
)

func TestStore(t *testing.T) {
	t.Run("ids count up from D-1", func(t *testing.T) {
		s := memstore.New()
		for _, want := range []string{"D-1", "D-2", "D-3"} {
			if d, err := s.Add(t.Context(), disputes.Dispute{}); d.ID != want || err != nil {
				t.Errorf("Add returned the id %q and the error %v; want %q and no error", d.ID, err, want)
			}
		}
	})
	t.Run("a saved change is there on the next Get", func(t *testing.T) {
		s := memstore.New()
		d, _ := s.Add(t.Context(), disputes.Dispute{MerchantID: "M-4"})
		d.Evidence = "delivered 20 February"
		if got, _ := s.Get(t.Context(), d.ID); got.Evidence != "" {
			t.Errorf("before Save, Get already returns the evidence %q; a caller must get a copy", got.Evidence)
		}
		if err := s.Save(t.Context(), d); err != nil {
			t.Fatalf("Save returned the error %v; want none", err)
		}
		if got, err := s.Get(t.Context(), d.ID); got != d || err != nil {
			t.Errorf("after Save, Get returned %+v, %v; want %+v and no error", got, err, d)
		}
	})
	t.Run("an unknown id is ErrNotFound", func(t *testing.T) {
		if _, err := memstore.New().Get(t.Context(), "D-99"); !errors.Is(err, disputes.ErrNotFound) {
			t.Errorf("Get(\"D-99\") on an empty store returned %v; want ErrNotFound", err)
		}
	})
	t.Run("a hundred requests at once each get their own dispute", func(t *testing.T) {
		s := memstore.New()
		var wg sync.WaitGroup
		for range 100 {
			wg.Go(func() {
				d, _ := s.Add(t.Context(), disputes.Dispute{})
				d.Evidence = d.ID
				_ = s.Save(t.Context(), d)
				if got, err := s.Get(t.Context(), d.ID); got != d || err != nil {
					t.Errorf("Get(%q) returned the id %q with the evidence %q, and the error %v", d.ID, got.ID, got.Evidence, err)
				}
			})
		}
		wg.Wait()
	})
}
