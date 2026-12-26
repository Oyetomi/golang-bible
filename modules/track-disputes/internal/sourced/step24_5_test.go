package sourced

import (
	"slices"
	"testing"
	"time"
)

func TestWaiting(t *testing.T) {
	waiting := func(t *testing.T, s *Store) []Waiting {
		t.Helper()
		all, err := s.Waiting(t.Context(), 100)
		must(t, err)
		return all
	}
	want := func(t *testing.T, story string, s *Store, want ...Waiting) {
		t.Helper()
		if got := waiting(t, s); !slices.Equal(got, want) {
			t.Errorf("%s, the worklist is\n     %+v\nwant %+v", story, got, want)
		}
	}
	first := Waiting{ID: "D-17", Merchant: "M-4", Amount: usd(4250), Until: due}
	second := Waiting{ID: "D-17", Merchant: "M-4", Amount: usd(4250), Until: secondDue}

	t.Run("a new dispute is on the list", func(t *testing.T) {
		s, _ := newStore(t, opened)
		must(t, s.Append(t.Context(), "D-17", 0, "test", d17[:1]...))
		want(t, "after dispute opened", s, first)
	})
	t.Run("each of three events takes it off the list", func(t *testing.T) {
		for _, e := range []Event{EvidenceSent{"courier record"}, DisputeAccepted{}, DisputeExpired{}} {
			s, _ := newStore(t, opened)
			must(t, s.Append(t.Context(), "D-17", 0, "test", d17[0], e))
			want(t, "after "+e.name(), s)
		}
	})
	t.Run("a second round brings it back, with the new due moment", func(t *testing.T) {
		s, _ := newStore(t, opened)
		must(t, s.Append(t.Context(), "D-17", 0, "test", d17[:5]...))
		want(t, "after second_round_opened", s, second)
	})
	t.Run("the most urgent dispute is first", func(t *testing.T) {
		s, _ := newStore(t, opened)
		later := DisputeOpened{Merchant: "M-9", Payment: "P-7", Amount: usd(900), Reason: "charged_twice", EvidenceDueAt: due.Add(time.Hour)}
		must(t, s.Append(t.Context(), "D-2", 0, "test", later))
		must(t, s.Append(t.Context(), "D-17", 0, "test", d17[0]))
		want(t, "with two disputes", s, first, Waiting{"D-2", "M-9", usd(900), due.Add(time.Hour)})
	})
	t.Run("a refused Append leaves the list as it was", func(t *testing.T) {
		s, _ := newStore(t, opened)
		must(t, s.Append(t.Context(), "D-17", 0, "test", d17[0], d17[1]))
		if err := s.Append(t.Context(), "D-17", 1, "ben", EvidenceSent{"photo"}); err == nil {
			t.Fatal("Append with a stale version was accepted")
		}
		want(t, "after a conflict", s, first)
	})
	t.Run("the list can be made again from the events", func(t *testing.T) {
		s, pool := newStore(t, opened)
		must(t, s.Append(t.Context(), "D-1", 0, "test", d17[0], DisputeAccepted{}))
		must(t, s.Append(t.Context(), "D-17", 0, "test", d17[:5]...))
		must(t, s.Append(t.Context(), "D-18", 0, "test", d17...))
		if _, err := pool.Exec(t.Context(), `DELETE FROM disputes_waiting`); err != nil {
			t.Fatal(err)
		}
		must(t, s.RebuildWaiting(t.Context()))
		want(t, "after RebuildWaiting on an empty list", s, second)
	})
}
