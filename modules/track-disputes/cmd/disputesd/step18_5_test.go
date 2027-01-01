package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"meridian/internal/disputes"
	"meridian/internal/disputes/memstore"
	"meridian/internal/messaging"
	"meridian/internal/messaging/natstest"
	"meridian/internal/money"
	"meridian/internal/notify"
	"meridian/internal/notify/notifytest"
)

func TestMustAnswer(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	staff, acme := disputes.Caller{Staff: true}, disputes.Caller{MerchantID: "M-4"}
	at := &clock{at: inMarch()}
	service := disputes.NewService(memstore.New(), at.now)
	ask := func(id disputes.ID, round int, want bool, when string) {
		t.Helper()
		got, err := mustAnswer(ctx, service, string(id), round)
		if err != nil || got != want {
			t.Errorf("%s: mustAnswer for round %d says %v, err=%v; want %v", when, round, got, err, want)
		}
	}
	must := func(_ disputes.Dispute, err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	d, err := service.Open(ctx, staff, disputes.Details{MerchantID: "M-4", PaymentID: "P-88", AmountMinor: 4250, Currency: "USD", Reason: "goods_not_received"})
	if err != nil {
		t.Fatal(err)
	}
	ask(d.ID(), 1, true, "D-1 was just opened")
	ask(d.ID(), 2, false, "D-1 is in its first round")
	must(service.SendEvidence(ctx, acme, d.ID(), "courier record"))
	ask(d.ID(), 1, false, "Acme has sent its evidence")
	must(service.RecordOutcome(ctx, staff, d.ID(), "won"))
	ask(d.ID(), 1, false, "D-1 is won")
	at.set(inMarch().AddDate(0, 1, 0))
	must(service.OpenSecondRound(ctx, staff, d.ID(), at.now()))
	ask(d.ID(), 1, false, "the second round has begun, and somebody asks about the first")
	ask(d.ID(), 2, true, "the second round has begun")

	if still, err := mustAnswer(ctx, service, "D-99", 1); !errors.Is(err, disputes.ErrNotFound) || still {
		t.Errorf("there's no D-99: mustAnswer says %v, err=%v; want false and disputes.ErrNotFound, so that the message comes again", still, err)
	}
}

func TestAskForEvidence(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	service := disputes.NewService(memstore.New(), inMarch)
	d, err := service.Open(ctx, disputes.Caller{Staff: true}, disputes.Details{MerchantID: "M-4", PaymentID: "P-88", AmountMinor: 4250, Currency: "USD", Reason: "goods_not_received"})
	if err != nil {
		t.Fatal(err)
	}
	amount, err := money.New(4250, "USD")
	if err != nil {
		t.Fatal(err)
	}
	var box notifytest.Mailbox
	send := func() error {
		always := func(ctx context.Context, work func(context.Context) error) error { return work(ctx) }
		return askForEvidence(ctx, service, notify.New(&box), always, notify.Round{
			Dispute: string(d.ID()), Merchant: "M-4", Number: 1, Amount: amount, Reason: d.Reason(), AnswerBy: d.EvidenceDueAt(),
		})
	}
	if err := send(); err != nil || len(box.Letters()) != 1 {
		t.Fatalf("D-1 needs evidence: err=%v and %d letters; want nil and 1", err, len(box.Letters()))
	}

	down := errors.New("the mail is down")
	box.Break(down)
	if err := send(); !errors.Is(err, down) {
		t.Errorf("the mail is down, and askForEvidence returned %v; want that error, or nobody tries again", err)
	}
	if _, err := service.SendEvidence(ctx, disputes.Caller{MerchantID: "M-4"}, d.ID(), "courier record"); err != nil {
		t.Fatal(err)
	}
	box.Break(nil)
	if err := send(); err != nil || len(box.Letters()) != 1 {
		t.Errorf("Acme has answered before the next try: err=%v and %d letters in all; want nil and still 1", err, len(box.Letters()))
	}

	calls := 0
	nothing := func(context.Context, func(context.Context) error) error { calls++; return nil }
	if err := askForEvidence(ctx, service, notify.New(&box), nothing, notify.Round{Dispute: string(d.ID()), Merchant: "M-4", Number: 1, Amount: amount}); err != nil || calls != 1 {
		t.Errorf("once was called %d times, err=%v; want 1 and nil: the question belongs inside of it", calls, err)
	}
}

func TestLetterFromYesterday(t *testing.T) {
	t.Parallel()
	broker := natstest.Start(t)
	mail := &selectiveMail{noAddress: map[string]bool{"M-4": true}}
	s := startService(t, quickly, func(with *setup) {
		with.natsURL, with.mail = broker.URL, mail
		with.brokerOpts = messaging.Options{RetryAfter: 20 * time.Millisecond, LongestPause: 80 * time.Millisecond, Tries: 3}
	})
	dead, err := messaging.Connect(t.Context(), broker.URL, messaging.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer dead.Close()

	d := s.open(t)
	var letter uint64
	soon(t, func() error {
		for l, err := range dead.Letters(t.Context()) {
			if err != nil {
				return err
			}
			letter = l.Number
			return nil
		}
		return fmt.Errorf("Acme has no mail address, and its letter about %s isn't put aside yet", d.ID)
	})
	s.answer(t, d.ID) // Acme has seen it on the website
	mail.setAddress("M-4", true)
	if err := dead.SendBack(t.Context(), letter); err != nil {
		t.Fatal(err)
	}
	next := s.open(t) // its letter stands behind the one that came back
	soon(t, func() error {
		for _, l := range mail.letters() {
			if strings.Contains(l.Subject, next.ID+":") {
				return nil
			}
		}
		return fmt.Errorf("the letter about %s hasn't left yet", next.ID)
	})
	for _, l := range mail.letters() {
		if strings.Contains(l.Subject, d.ID+":") {
			t.Errorf("Acme has sent its evidence for %s, and still got the letter %q; want none", d.ID, l.Subject)
		}
	}
}

func TestEventsNameTheirVersion(t *testing.T) {
	t.Parallel()
	news := &listOfNews{}
	s := startService(t, quickly, func(with *setup) { with.pub = news })
	d := s.open(t)
	s.answer(t, d.ID)
	soon(t, func() error {
		if n := len(news.from("disputes")); n != 2 {
			return fmt.Errorf("%s was opened and answered, and %d messages of the disputes have left; want 2", d.ID, n)
		}
		return nil
	})
	for i, m := range news.from("disputes") {
		var said struct {
			Version int64 `json:"dispute_version"`
		}
		if err := json.Unmarshal(m.Data, &said); err != nil || said.Version != int64(i+1) || m.About != d.ID {
			t.Errorf("message %d, %s, is about %q and says version %d (err=%v); want %s and %d", i+1, m.Subject, m.About, said.Version, err, d.ID, i+1)
		}
	}
}
