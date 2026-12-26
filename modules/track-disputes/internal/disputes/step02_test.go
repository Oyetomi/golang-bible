package disputes_test

import (
	"errors"
	"fmt"
	"reflect"
	"testing"
	"time"

	"meridian/internal/disputes"
)

const delivered = "courier record: delivered 20 February to 14 Harbour Street, Flat 3, signed for"

// waiting returns a dispute that needs evidence.
func waiting(t *testing.T) disputes.Dispute {
	t.Helper()
	d, err := disputes.Open(acme(), opened)
	if err != nil {
		t.Fatalf("Open returned the error %v; step 1 has to work first", err)
	}
	return d
}

// wantSame checks that a refusal left the dispute as it was.
func wantSame(t *testing.T, before, after disputes.Dispute) {
	t.Helper()
	if !reflect.DeepEqual(after, before) { // == doesn't know lists, such as the early credits
		t.Errorf("a refusal changes nothing, but the dispute did change.\nbefore: status %q, evidence %q, early credits: %d\nafter:  status %q, evidence %q, early credits: %d",
			before.Status(), before.Evidence(), len(before.EarlyCredits()), after.Status(), after.Evidence(), len(after.EarlyCredits()))
	}
}

func TestSendEvidence(t *testing.T) {
	t.Run("evidence in time is kept, and the status says that it was sent", func(t *testing.T) {
		d := waiting(t)
		if err := d.SendEvidence(delivered, opened.Add(time.Hour)); err != nil {
			t.Fatalf("SendEvidence an hour after opening returned the error %v; want none", err)
		}
		if d.Evidence() != delivered || d.Status() != disputes.EvidenceSent {
			t.Errorf("afterwards the evidence is %q and the status %q; want %q and %q", d.Evidence(), d.Status(), delivered, disputes.EvidenceSent)
		}
	})
	t.Run("one nanosecond before the due moment is still in time", func(t *testing.T) {
		d := waiting(t)
		if err := d.SendEvidence(delivered, d.EvidenceDueAt().Add(-time.Nanosecond)); err != nil {
			t.Errorf("SendEvidence one nanosecond before EvidenceDueAt returned the error %v; want none", err)
		}
	})
	t.Run("the due moment itself is too late", func(t *testing.T) {
		d := waiting(t)
		before := d
		if err := d.SendEvidence(delivered, d.EvidenceDueAt()); !errors.Is(err, disputes.ErrTooLate) {
			t.Errorf("SendEvidence exactly at EvidenceDueAt returned the error %v; want ErrTooLate", err)
		}
		wantSame(t, before, d)
	})
	t.Run("a day after the due moment is too late", func(t *testing.T) {
		d := waiting(t)
		before := d
		if err := d.SendEvidence(delivered, d.EvidenceDueAt().Add(24*time.Hour)); !errors.Is(err, disputes.ErrTooLate) {
			t.Errorf("SendEvidence a day after EvidenceDueAt returned the error %v; want ErrTooLate", err)
		}
		wantSame(t, before, d)
	})
	t.Run("a second try is refused and the first evidence stays", func(t *testing.T) {
		d := waiting(t)
		if err := d.SendEvidence(delivered, opened.Add(time.Hour)); err != nil {
			t.Fatalf("the first SendEvidence returned the error %v; want none", err)
		}
		before := d
		if err := d.SendEvidence("a clearer photo of the signature", opened.Add(2*time.Hour)); !errors.Is(err, disputes.ErrAlreadySent) {
			t.Errorf("the second SendEvidence returned the error %v; want ErrAlreadySent", err)
		}
		wantSame(t, before, d)
	})
	t.Run("a second try after the due moment hears that evidence was sent", func(t *testing.T) {
		d := waiting(t)
		if err := d.SendEvidence(delivered, opened.Add(time.Hour)); err != nil {
			t.Fatalf("the first SendEvidence returned the error %v; want none", err)
		}
		if err := d.SendEvidence("a clearer photo of the signature", d.EvidenceDueAt().Add(time.Hour)); !errors.Is(err, disputes.ErrAlreadySent) {
			t.Errorf("evidence was sent in time, and a second try after the due moment returned the error %v; want ErrAlreadySent", err)
		}
	})
	t.Run("evidence that is empty or made only of spaces is refused", func(t *testing.T) {
		for _, text := range []string{"", "   ", "\n\t "} {
			d := waiting(t)
			before := d
			err := d.SendEvidence(text, opened.Add(time.Hour))
			wantFields(t, fmt.Sprintf("SendEvidence(%q)", text), err, "text")
			wantSame(t, before, d)
		}
	})
}
