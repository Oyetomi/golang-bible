package disputes_test

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"meridian/internal/disputes"
)

// row returns what a store has kept of a dispute with this status.
func row(t *testing.T, status disputes.Status) disputes.Stored {
	t.Helper()
	s := at(t, status).Stored()
	s.ID, s.Version = "D-17", 3
	return s
}

func credit(id disputes.CreditID, cents int64, currency string) disputes.StoredCredit {
	return disputes.StoredCredit{ID: id, AmountMinor: cents, Currency: currency, GivenAt: opened}
}

func credits(list ...disputes.StoredCredit) func(*disputes.Stored) {
	return func(s *disputes.Stored) { s.EarlyCredits = list }
}

func TestRestore(t *testing.T) {
	five := []disputes.Status{disputes.NeedsEvidence, disputes.EvidenceSent, disputes.Accepted, disputes.Won, disputes.Lost}
	t.Run("whatever people did with a dispute, it comes back the same", func(t *testing.T) {
		for _, status := range five {
			want := row(t, status)
			d, err := disputes.Restore(want)
			if err != nil {
				t.Errorf("Restore of a dispute with the status %q returned the error %v; want none", status, err)
				continue
			}
			if d.Status() != status || d.ID() != "D-17" || d.Version() != 3 {
				t.Errorf("Restore returned %s, version %d, with the status %q; want D-17, 3 and %q", d.ID(), d.Version(), d.Status(), status)
			}
			got, kept := reflect.ValueOf(d.Stored()), reflect.ValueOf(want)
			for i := range got.NumField() {
				if a, b := got.Field(i).Interface(), kept.Field(i).Interface(); !reflect.DeepEqual(a, b) {
					t.Errorf("with the status %q, %s went in as %v and came back as %v", status, got.Type().Field(i).Name, b, a)
				}
			}
		}
		// A withdrawn dispute is won without evidence.
		withdrawn := row(t, disputes.Won)
		withdrawn.Evidence = ""
		if d, err := disputes.Restore(withdrawn); err != nil || d.Status() != disputes.Won || d.Evidence() != "" {
			t.Errorf("Restore of a withdrawn dispute (won without evidence) returned (%q, %q, %v); want won, empty evidence, no error", d.Status(), d.Evidence(), err)
		}
	})
	t.Run("no field gets lost on the way to a store and back", func(t *testing.T) {
		before := waiting(t) // and at the end, every field has something in it
		give(t, &before, "F-301", 2000)
		if err := errors.Join(before.SendEvidence(delivered, later), before.Win(later)); err != nil {
			t.Fatal(err)
		}
		s := before.Stored()
		s.ID, s.Version = "D-17", 3 // the store hands these two out
		after, err := disputes.Restore(s)
		if err != nil {
			t.Fatalf("Restore of a won dispute returned the error %v; want none", err)
		}
		was, is := reflect.ValueOf(before), reflect.ValueOf(after)
		for i := range was.NumField() {
			name := was.Type().Field(i).Name
			if a, b := fmt.Sprint(was.Field(i)), fmt.Sprint(is.Field(i)); a != b && name != "id" && name != "version" {
				t.Errorf("the field %s was %s and came back as %s; it has to be in Stored, in d.Stored() and in Restore", name, a, b)
			}
		}
	})
	t.Run("a dispute from the days of other rules is still a dispute", func(t *testing.T) {
		for what, old := range map[string]func(*disputes.Stored){
			"a currency that has gone":           func(s *disputes.Stored) { s.Currency = "BGN" },
			"a currency that never was one":      func(s *disputes.Stored) { s.Currency = "usd" },
			"14 days for the evidence":           func(s *disputes.Stored) { s.EvidenceDueAt = s.OpenedAt.AddDate(0, 0, 14) },
			"3 days for the evidence":            func(s *disputes.Stored) { s.EvidenceDueAt = s.OpenedAt.AddDate(0, 0, 3) },
			"a clock that ran behind at the end": func(s *disputes.Stored) { s.ClosedAt = s.OpenedAt.Add(-time.Second) },
		} {
			s := row(t, disputes.Won)
			old(&s)
			if d, err := disputes.Restore(s); err != nil || d.Status() != disputes.Won {
				t.Errorf("Restore of a won dispute with %s returned the status %q and the error %v; want won and none", what, d.Status(), err)
			}
		}
		s := row(t, disputes.NeedsEvidence)
		s.Currency = "BGN"
		d, err := disputes.Restore(s)
		if err != nil {
			t.Fatalf("Restore of a dispute about 4250 BGN returned the error %v; want none", err)
		}
		if err := d.SendEvidence(delivered, later); err != nil || d.Stored().Currency != "BGN" {
			t.Errorf("SendEvidence for it returned the error %v and left the currency %q; want none and BGN, because the merchant still has the right to answer", err, d.Stored().Currency)
		}
	})
	t.Run("a row that can't be true is an error, which names the dispute and is our own trouble", func(t *testing.T) {
		for what, tc := range map[string]struct {
			status disputes.Status
			spoil  func(*disputes.Stored)
		}{
			"a status that this program doesn't know": {disputes.Accepted, func(s *disputes.Stored) { s.Status = "expired" }},
			"no status":                           {disputes.NeedsEvidence, func(s *disputes.Stored) { s.Status = "" }},
			"lost without evidence":               {disputes.Lost, func(s *disputes.Stored) { s.Evidence = "" }},
			"evidence while we wait for it":       {disputes.NeedsEvidence, func(s *disputes.Stored) { s.Evidence = delivered }},
			"won, and no time when it ended":      {disputes.Won, func(s *disputes.Stored) { s.ClosedAt = time.Time{} }},
			"a time when it ended, and it's open": {disputes.EvidenceSent, func(s *disputes.Stored) { s.ClosedAt = later }},
			"evidence due before it was opened":   {disputes.NeedsEvidence, func(s *disputes.Stored) { s.OpenedAt, s.EvidenceDueAt = s.EvidenceDueAt, s.OpenedAt }},
			"an amount of zero":                   {disputes.NeedsEvidence, func(s *disputes.Stored) { s.AmountMinor = 0 }},
			"no currency":                         {disputes.NeedsEvidence, func(s *disputes.Stored) { s.Currency = "" }},
			"no merchant":                         {disputes.NeedsEvidence, func(s *disputes.Stored) { s.MerchantID = " " }},
			"no version":                          {disputes.NeedsEvidence, func(s *disputes.Stored) { s.Version = 0 }},
			"early credits of 42.51 for 42.50":    {disputes.Won, credits(credit("F-301", 2000, "USD"), credit("F-302", 2251, "USD"))},
			"two early credits with one number":   {disputes.Won, credits(credit("F-301", 2000, "USD"), credit("F-301", 1000, "USD"))},
			"an early credit in euros":            {disputes.Won, credits(credit("F-301", 2000, "EUR"))},
			"an early credit of zero":             {disputes.Won, credits(credit("F-301", 0, "USD"))},
			"an early credit without a number":    {disputes.Won, credits(credit(" ", 2000, "USD"))},
		} {
			s := row(t, tc.status)
			tc.spoil(&s)
			d, err := disputes.Restore(s)
			if err == nil || !strings.Contains(err.Error(), "D-17") || disputes.KindOf(err) != disputes.KindBroken {
				t.Errorf("a row with %s: Restore returned the error %v; want one that names D-17 and that's our own trouble", what, err)
			}
			if !reflect.ValueOf(d).IsZero() {
				t.Errorf("a row with %s: Restore returned a dispute as well; want the empty one", what)
			}
		}
		if _, err := disputes.Restore(disputes.Stored{}); err == nil {
			t.Error("Restore of an empty row returned no error")
		}
	})
	t.Run("times come back in UTC, wherever the store runs", func(t *testing.T) {
		s, office := row(t, disputes.Won), time.FixedZone("the office", 3600)
		s.OpenedAt, s.EvidenceDueAt, s.ClosedAt = s.OpenedAt.In(office), s.EvidenceDueAt.In(office), s.ClosedAt.In(office)
		d, err := disputes.Restore(s)
		if err != nil {
			t.Fatal(err)
		}
		for _, at := range []time.Time{d.OpenedAt(), d.EvidenceDueAt(), d.ClosedAt()} {
			if at.Location() != time.UTC {
				t.Errorf("a time came back as %v; want it in UTC", at)
			}
		}
	})
}

func TestWhoRestores(t *testing.T) {
	// Go can't say "only the stores may call this", so a test does. Whoever adds a
	// store adds its folder here, and then somebody reads why.
	stores := []string{"internal/disputes/memstore", "internal/disputes/pgstore"}
	t.Run("only a store calls Restore", func(t *testing.T) {
		module := os.DirFS("../..")
		err := fs.WalkDir(module, ".", func(name string, entry fs.DirEntry, err error) error {
			if err == nil && entry.IsDir() && strings.HasPrefix(entry.Name(), "_") {
				return fs.SkipDir // Go doesn't build such folders either
			}
			if err != nil || entry.IsDir() || path.Ext(name) != ".go" || strings.HasSuffix(name, "_test.go") || slices.Contains(stores, path.Dir(name)) {
				return err
			}
			code, err := fs.ReadFile(module, name)
			if strings.Contains(string(code), "disputes.Restore(") {
				t.Errorf("%s calls disputes.Restore, which believes a row. A new dispute comes from disputes.Open", name)
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	})
}
