package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"meridian/api"
	"meridian/internal/disputes"
	"meridian/internal/disputes/memstore"
	"meridian/internal/network"
	"meridian/internal/network/fakenet"
)

func TestNetworkBridgeHear(t *testing.T) {
	march1 := time.Date(2027, time.March, 1, 9, 0, 0, 0, time.UTC)
	march5 := time.Date(2027, time.March, 5, 11, 0, 0, 0, time.UTC)
	march24 := time.Date(2027, time.March, 24, 15, 0, 0, 0, time.UTC)
	april2 := time.Date(2027, time.April, 2, 9, 0, 0, 0, time.UTC)

	staff := disputes.Caller{Staff: true}
	acme := disputes.Caller{MerchantID: "M-4"}

	newBridge := func(t *testing.T) (*clock, *disputes.Service, *network.MemoryRecords, *fakenet.Network, *networkBridge) {
		t.Helper()
		clk := &clock{at: march1}
		svc := disputes.NewService(memstore.New(), clk.now)
		rec := network.NewMemoryRecords()
		fake := fakenet.New(clk.now)
		srv := httptest.NewServer(fake)
		t.Cleanup(srv.Close)
		httpClient := &http.Client{Transport: &http.Transport{DisableKeepAlives: true}}
		client := network.NewClient(srv.URL, "test-key", httpClient)
		b := &networkBridge{svc: svc, records: rec, now: clk.now, log: slog.New(slog.DiscardHandler)}
		b.layer = network.NewLayer(client, b.hear, rec)
		return clk, svc, rec, fake, b
	}

	collectOK := func(t *testing.T, layer *network.Layer, fake *fakenet.Network) {
		t.Helper()
		left, err := layer.Collect(t.Context())
		if err != nil {
			t.Fatalf("Collect returned error %v; want nil", err)
		}
		if len(left) != 0 {
			t.Fatalf("Collect left %d notices (%v); want none", len(left), left)
		}
		if waiting := fake.Waiting(); len(waiting) != 0 {
			t.Fatalf("mailbox still has %v; want empty", waiting)
		}
	}

	t.Run("CHARGEBACK opens once, and a repeated CHARGEBACK changes nothing", func(t *testing.T) {
		_, svc, _, fake, b := newBridge(t)
		fake.Chargeback(fakenet.Example)
		fake.Repeat()
		collectOK(t, b.layer, fake)

		d, err := svc.GetByCaseRef(t.Context(), staff, "88-1042")
		if err != nil {
			t.Fatalf("GetByCaseRef(88-1042): %v", err)
		}
		if d.MerchantID() != "M-4" || d.PaymentID() != "P-88" || d.Amount().Minor() != 4250 || d.Version() != 1 {
			t.Errorf("opened dispute = (%s, %s, %v, v%d); want (M-4, P-88, 42.50 USD, v1)", d.MerchantID(), d.PaymentID(), d.Amount(), d.Version())
		}
		// The card network caller must never be allowed to hand out staff-only early credits.
		if _, err := svc.GiveEarlyCredit(t.Context(), disputes.Network, d.ID(), disputes.CreditDetails{ID: "F-1", AmountMinor: 100, Currency: "USD"}, nil); !errors.Is(err, disputes.ErrNotAllowed) {
			t.Errorf("network caller GiveEarlyCredit = %v; want ErrNotAllowed", err)
		}
	})

	t.Run("a rulebook AnswerBy mismatch leaves the notice in the mailbox without opening a dispute", func(t *testing.T) {
		_, svc, _, fake, b := newBridge(t)
		wrong := fakenet.Example
		wrong.RspBy = "270320" // disagrees with rulebook's 24 days (270325)
		fake.Chargeback(wrong)

		left, err := b.layer.Collect(t.Context())
		if err != nil {
			t.Fatalf("Collect returned error %v; want nil", err)
		}
		if len(left) != 1 || len(fake.Waiting()) != 1 {
			t.Fatalf("rulebook mismatch left %d notices (mailbox %v); want 1 notice kept for a person", len(left), fake.Waiting())
		}
		if _, err := svc.GetByCaseRef(t.Context(), staff, "88-1042"); !errors.Is(err, disputes.ErrNotFound) {
			t.Errorf("dispute was opened despite AnswerBy mismatch (err=%v); want ErrNotFound", err)
		}
	})

	t.Run("Confirmed fills records when PassOn's answer was lost", func(t *testing.T) {
		clk, _, rec, fake, b := newBridge(t)
		fake.Chargeback(fakenet.Example)
		collectOK(t, b.layer, fake)

		// PassOn's HTTP response breaks after the network accepts the rebuttal and posts REBUTTED.
		clk.set(march5)
		fake.Next(fakenet.LoseAnswer())
		if _, err := b.layer.PassOn(t.Context(), network.Ref{Case: "88-1042", Round: 1}, "courier record"); !network.TryAgain(err) {
			t.Fatalf("PassOn with LoseAnswer = %v; want retryable network error", err)
		}
		if _, ok, _ := rec.Find(t.Context(), network.Ref{Case: "88-1042", Round: 1}); ok {
			t.Fatal("records already had the round before Confirmed arrived")
		}

		collectOK(t, b.layer, fake)
		p, ok, err := rec.Find(t.Context(), network.Ref{Case: "88-1042", Round: 1})
		if err != nil || !ok || !p.At.Equal(march5) {
			t.Errorf("after Confirmed, records.Find = (%+v, %v, %v); want found at %v", p, ok, err, march5)
		}
	})

	t.Run("Withdrawn ends a dispute as won even before the merchant sends evidence, and a repeat changes nothing", func(t *testing.T) {
		clk, svc, _, fake, b := newBridge(t)
		fake.Chargeback(fakenet.Example)
		collectOK(t, b.layer, fake)

		clk.set(march5)
		fake.Close("88-1042", "1", "WDR")
		fake.Repeat()
		collectOK(t, b.layer, fake)

		d, err := svc.GetByCaseRef(t.Context(), staff, "88-1042")
		if err != nil {
			t.Fatal(err)
		}
		if d.Status() != disputes.Won || d.Evidence() != "" {
			t.Errorf("after WDR without evidence, status=%q evidence=%q; want won and empty", d.Status(), d.Evidence())
		}
		// A withdrawn case without evidence cannot open a second round.
		clk.set(april2)
		if _, err := svc.OpenSecondRound(t.Context(), disputes.Network, d.ID(), april2); !errors.Is(err, disputes.ErrNoFurtherRound) {
			t.Errorf("OpenSecondRound after withdrawal without evidence = %v; want ErrNoFurtherRound", err)
		}
	})

	t.Run("Decided repeats change nothing, opposite outcomes stay in the mailbox", func(t *testing.T) {
		clk, svc, _, fake, b := newBridge(t)
		fake.Chargeback(fakenet.Example)
		collectOK(t, b.layer, fake)

		d, err := svc.GetByCaseRef(t.Context(), staff, "88-1042")
		if err != nil {
			t.Fatal(err)
		}
		clk.set(march5)
		if _, err := svc.SendEvidence(t.Context(), acme, d.ID(), "courier record"); err != nil {
			t.Fatal(err)
		}

		clk.set(march24)
		fake.Close("88-1042", "1", "ACQ")
		fake.Repeat()
		collectOK(t, b.layer, fake)

		d, _ = svc.GetByCaseRef(t.Context(), staff, "88-1042")
		if d.Status() != disputes.Won || d.Version() != 3 {
			t.Fatalf("after repeated ACQ, status=%q version=%d; want won and version 3", d.Status(), d.Version())
		}

		// Opposite outcome must stay in the mailbox for a person.
		fake.Close("88-1042", "1", "ISS")
		left, err := b.layer.Collect(t.Context())
		if err != nil || len(left) != 1 || len(fake.Waiting()) != 1 {
			t.Errorf("opposite decision ISS after won: left=%d waiting=%v err=%v; want 1 notice kept for a person", len(left), fake.Waiting(), err)
		}
	})

	t.Run("accepted dispute ignores network ISS loss, but refuses network ACQ win", func(t *testing.T) {
		clk, svc, _, fake, b := newBridge(t)
		fake.Chargeback(fakenet.Example)
		collectOK(t, b.layer, fake)
		d, _ := svc.GetByCaseRef(t.Context(), staff, "88-1042")
		clk.set(march5)
		if _, err := svc.Accept(t.Context(), acme, d.ID()); err != nil {
			t.Fatal(err)
		}

		// Network closes with ISS after its deadline: acknowledge and leave Accepted unchanged.
		clk.set(march24)
		fake.Close("88-1042", "1", "ISS")
		collectOK(t, b.layer, fake)
		after, _ := svc.Get(t.Context(), staff, d.ID())
		if after.Status() != disputes.Accepted || after.Version() != 2 {
			t.Errorf("after ISS on accepted dispute, status=%q version=%d; want accepted and version 2", after.Status(), after.Version())
		}

		// Network saying ACQ (won) for an accepted dispute needs a person.
		fake.Close("88-1042", "1", "ACQ")
		left, err := b.layer.Collect(t.Context())
		if err != nil || len(left) != 1 || len(fake.Waiting()) != 1 {
			t.Errorf("ACQ on accepted dispute: left=%d waiting=%v err=%v; want 1 notice left for a person", len(left), fake.Waiting(), err)
		}
	})

	t.Run("round 2 checks AnswerBy, waits when out of order, and handles repeats", func(t *testing.T) {
		clk, svc, _, fake, b := newBridge(t)
		fake.Chargeback(fakenet.Example)
		collectOK(t, b.layer, fake)
		d, _ := svc.GetByCaseRef(t.Context(), staff, "88-1042")
		clk.set(march5)
		if _, err := svc.SendEvidence(t.Context(), acme, d.ID(), "courier record"); err != nil {
			t.Fatal(err)
		}

		// Round 2 arrives BEFORE round 1's ACQ notice: stays in mailbox (ErrNotWon).
		clk.set(april2)
		round2 := fakenet.Example
		round2.Stage, round2.RspBy = "2", "270412" // 10 days from 2 April (2026-01-01 edition): end of 12 April -> 13 April 05:00 UTC
		fake.Chargeback(round2)
		left, err := b.layer.Collect(t.Context())
		if err != nil || len(left) != 1 {
			t.Fatalf("out-of-order round 2 before win: left=%d err=%v; want 1 left", len(left), err)
		}

		// Now round 1's win arrives behind it: Collect handles ACQ and next Collect opens round 2.
		fake.Close("88-1042", "1", "ACQ")
		// First collect leaves round 2 (still before ACQ in mailbox) and processes ACQ behind it.
		left, err = b.layer.Collect(t.Context())
		if err != nil || len(left) != 1 {
			t.Fatalf("collect with round 2 ahead of ACQ: left=%d err=%v; want only round 2 left", len(left), err)
		}
		// Second collect now sees the dispute is Won and opens round 2.
		collectOK(t, b.layer, fake)

		d, _ = svc.Get(t.Context(), staff, d.ID())
		if d.Round() != 2 || d.Status() != disputes.NeedsEvidence {
			t.Fatalf("after round 2 opened, round=%d status=%q; want 2 and needs_evidence", d.Round(), d.Status())
		}

		// Old round-1 ACQ repeating during round 2 is acknowledged without error.
		fake.Close("88-1042", "1", "ACQ")
		collectOK(t, b.layer, fake)
		// Repeated round-2 CHARGEBACK with matching AnswerBy changes nothing.
		fake.Chargeback(round2)
		collectOK(t, b.layer, fake)
		// Round-2 CHARGEBACK with a disagreeing AnswerBy stays in mailbox.
		badRound2 := round2
		badRound2.RspBy = "270408"
		fake.Chargeback(badRound2)
		left, err = b.layer.Collect(t.Context())
		if err != nil || len(left) != 1 {
			t.Errorf("round 2 with wrong AnswerBy: left=%d err=%v; want 1 left for a person", len(left), err)
		}
	})

	t.Run("passEvidenceOn marks lost and calls onMeridianFault when network says ErrTooLate", func(t *testing.T) {
		clk, svc, _, fake, b := newBridge(t)
		var faulted []disputes.ID
		b.onMeridianFault = func(_ context.Context, d disputes.Dispute) error {
			faulted = append(faulted, d.ID())
			return nil
		}

		fake.Chargeback(fakenet.Example)
		collectOK(t, b.layer, fake)
		d, _ := svc.GetByCaseRef(t.Context(), staff, "88-1042")

		// Merchant sends evidence on time (5 March).
		clk.set(march5)
		if _, err := svc.SendEvidence(t.Context(), acme, d.ID(), "courier record"); err != nil {
			t.Fatal(err)
		}

		// Meridian forgets to pass it on until after the network's deadline (26 March 05:00 UTC).
		clk.set(time.Date(2027, time.March, 26, 6, 0, 0, 0, time.UTC))
		err := b.passEvidenceOn(t.Context(), d.ID())
		if !errors.Is(err, network.ErrTooLate) {
			t.Fatalf("passEvidenceOn after network deadline = %v; want network.ErrTooLate", err)
		}
		after, _ := svc.Get(t.Context(), staff, d.ID())
		if after.Status() != disputes.Lost {
			t.Errorf("after network.ErrTooLate, status = %q; want lost", after.Status())
		}
		if !slices.Equal(faulted, []disputes.ID{d.ID()}) {
			t.Errorf("onMeridianFault called for %v; want [%s]", faulted, d.ID())
		}
	})
}

func TestServiceWithCardNetwork(t *testing.T) {
	t.Parallel()
	march1 := time.Date(2027, time.March, 1, 9, 0, 0, 0, time.UTC)
	fake := fakenet.New(func() time.Time { return march1 })
	fake.Chargeback(fakenet.Example)
	netSrv := httptest.NewServer(fake)
	t.Cleanup(netSrv.Close)

	s := startService(t, func(with *setup) {
		with.networkURL = netSrv.URL
		with.networkKey = "test-key"
		with.networkEvery = 20 * time.Millisecond
		with.networkHTTP = netSrv.Client()
	})

	// Wait until Collect polls the fake network and opens D-1.
	var d *api.Dispute
	deadline := time.Now().Add(time.Minute)
	for time.Now().Before(deadline) {
		got, err := s.staff.GetDisputeWithResponse(t.Context(), "D-1")
		if err == nil && got.JSON200 != nil {
			d = got.JSON200
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if d == nil {
		t.Fatalf("disputesd did not open D-1 from the card network mailbox; log:\n%s", s.log.String())
	}
	if d.MerchantID != "M-4" || d.PaymentID != "P-88" || d.AmountCents != 4250 {
		t.Fatalf("opened D-1 = %+v; want M-4, P-88, 4250", d)
	}

	// Merchant sends evidence; disputesd passes it on to the fake card network.
	s.clock.set(march1.AddDate(0, 0, 4))
	sent, err := s.acme.SendEvidenceWithResponse(t.Context(), d.ID, api.Evidence{Text: "courier record"})
	if err != nil || sent.JSON200 == nil {
		t.Fatalf("SendEvidence: %v, %s", err, said(sent))
	}
	if got := fake.Evidence("88-1042"); !slices.Equal(got, []string{"courier record"}) {
		t.Fatalf("fake network received evidence %q; want [courier record]", got)
	}

	// Card network decides ACQ; the background Collect loop marks D-1 won.
	fake.Close("88-1042", "1", "ACQ")
	deadline = time.Now().Add(time.Minute)
	for time.Now().Before(deadline) {
		if now := s.read(t, d.ID); now.Status == "won" {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("D-1 never became won after network closed with ACQ (status=%s); log:\n%s",
		s.read(t, d.ID).Status, strings.TrimSpace(s.log.String()))
}
