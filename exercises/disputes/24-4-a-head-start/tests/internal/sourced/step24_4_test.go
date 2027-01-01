package sourced

import (
	"testing"

	"meridian/internal/disputes"
)

// long is a dispute with n events: it's opened, and then gets credits of one cent.
func long(n int) []Event {
	events := []Event{DisputeOpened{Merchant: "M-4", Payment: "P-88", Amount: usd(100_000), Reason: "goods_not_received", EvidenceDueAt: due}}
	for len(events) < n {
		events = append(events, EarlyCreditGiven{usd(1)})
	}
	return events
}

func TestSnapshot(t *testing.T) {
	versionOf := func(t *testing.T, s *Store, id disputes.ID) (version, form int) {
		t.Helper()
		must(t, s.pool.QueryRow(t.Context(), `SELECT coalesce(max(version), 0), coalesce(max(form), 0) FROM dispute_snapshots WHERE dispute_id = $1`, id).Scan(&version, &form))
		return version, form
	}
	load := func(t *testing.T, s *Store, id disputes.ID) Dispute {
		t.Helper()
		d, err := s.Load(t.Context(), id)
		must(t, err)
		return d
	}

	t.Run("Load leaves a snapshot when it had to read many events", func(t *testing.T) {
		s, _ := newStore(t, opened)
		must(t, s.Append(t.Context(), "D-17", 0, "test", long(snapshotAfter)...))
		load(t, s, "D-17")
		if v, _ := versionOf(t, s, "D-17"); v != snapshotAfter {
			t.Errorf("after Load of a dispute with %d events, the table has a snapshot of version %d; want %d (0 means none)", snapshotAfter, v, snapshotAfter)
		}
	})
	t.Run("a short list gets no snapshot", func(t *testing.T) {
		s, _ := newStore(t, opened)
		must(t, s.Append(t.Context(), "D-17", 0, "test", d17...))
		load(t, s, "D-17")
		if v, _ := versionOf(t, s, "D-17"); v != 0 {
			t.Errorf("after Load of a dispute with %d events, there's a snapshot of version %d; want none", len(d17), v)
		}
	})
	t.Run("Load starts from the snapshot and applies only what came later", func(t *testing.T) {
		s, _ := newStore(t, opened)
		must(t, s.Append(t.Context(), "D-17", 0, "test", long(12)...))
		// No event says "marked". So if it comes back, Load has used the snapshot.
		marked := Rebuild(Dispute{}, long(10)...)
		marked.Reason = "marked"
		must(t, s.saveSnapshot(t.Context(), "D-17", marked))
		d := load(t, s, "D-17")
		if d.Reason != "marked" {
			t.Error("Load didn't use the snapshot of version 10")
		}
		if d.Version != 12 || d.Credited != 11 {
			t.Errorf("a snapshot of version 10 and two more events: Load returned version %d with %d cents of credit; want version 12 with 11 cents", d.Version, d.Credited)
		}
	})
	t.Run("a snapshot in another form is ignored", func(t *testing.T) {
		for _, form := range []int{snapshotForm - 1, snapshotForm + 1} {
			s, pool := newStore(t, opened)
			must(t, s.Append(t.Context(), "D-17", 0, "test", d17...))
			wrong := Rebuild(Dispute{}, d17[:4]...)
			wrong.Credited = 999_999
			must(t, s.saveSnapshot(t.Context(), "D-17", wrong))
			if _, err := pool.Exec(t.Context(), `UPDATE dispute_snapshots SET form = $1`, form); err != nil {
				t.Fatal(err)
			}
			if got, want := load(t, s, "D-17"), Rebuild(Dispute{}, d17...); got != want {
				t.Errorf("snapshotForm is %d and the stored snapshot has form %d:\n got %+v\nwant %+v", snapshotForm, form, got, want)
			}
		}
	})
	t.Run("with snapshots or without them, the answer is the same", func(t *testing.T) {
		s, pool := newStore(t, opened)
		all := long(3*snapshotAfter + 7)
		for at := 0; at < len(all); {
			n := min(snapshotAfter/2+1, len(all)-at)
			must(t, s.Append(t.Context(), "D-17", at, "test", all[at:at+n]...))
			at += n
			with := load(t, s, "D-17")
			if want := Rebuild(Dispute{}, all[:at]...); with != want {
				t.Fatalf("after %d events:\n got %+v\nwant %+v", at, with, want)
			}
		}
		before := load(t, s, "D-17")
		if _, err := pool.Exec(t.Context(), `DELETE FROM dispute_snapshots`); err != nil {
			t.Fatal(err)
		}
		if after := load(t, s, "D-17"); after != before {
			t.Errorf("without its snapshots, the dispute is another one:\n got %+v\nwant %+v", after, before)
		}
	})
}
