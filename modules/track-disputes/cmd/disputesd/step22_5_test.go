package main

import (
	"context"
	"errors"
	"fmt"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"meridian/api"
	"meridian/internal/chase"
	"meridian/internal/disputes"
	"meridian/internal/disputes/memstore"
	"meridian/internal/messaging/contracts"
	"meridian/internal/network/fakenet"
	"meridian/internal/notify/notifytest"
	"meridian/internal/outbox"
	"meridian/internal/pgtest"
)

func TestGiveOrder(t *testing.T) {
	t.Parallel()
	pool := pgtest.Pool(t)
	if err := outbox.Migrate(t.Context(), pool); err != nil {
		t.Fatal(err)
	}
	give := giveOrder(inMarch)
	d17 := chase.Chase{Round: chase.Round{Dispute: "D-17", Number: 2}, Merchant: "M-4"}
	order := func(o chase.Order, after error) error {
		return pgx.BeginFunc(t.Context(), pool, func(tx pgx.Tx) error {
			return errors.Join(give(t.Context(), tx, d17, o), after)
		})
	}
	var want []string
	for _, tc := range []struct {
		order   chase.Order
		subject string
	}{
		{chase.Remind, "command.notify.remind_merchant"},
		{chase.Expire, "command.disputes.close_round"},
		{chase.PassOn, "command.network.pass_evidence_on"},
		{chase.Alarm, "command.notify.tell_staff"},
	} {
		if err := order(tc.order, nil); err != nil {
			t.Fatalf("the order %q: %v", tc.order, err)
		}
		want = append(want, "D-17: "+tc.subject)
		if got := waiting(t, pool); !slices.Equal(got, want) {
			t.Fatalf("after the order %q, the outbox has\n  %s\nwant\n  %s", tc.order, strings.Join(got, "\n  "), strings.Join(want, "\n  "))
		}
	}
	if err := order(chase.Remind, errors.New("the new state can't be kept")); err == nil {
		t.Fatal("the transaction failed, and nobody heard of it")
	}
	if got := waiting(t, pool); !slices.Equal(got, want) {
		t.Errorf("the chase's new state wasn't kept, and its order leaves all the same: the outbox has %q; want %q", got, want)
	}
	if err := order("send flowers", nil); err == nil {
		t.Error(`the order "send flowers" got no error, and nobody carries it out; the chase would wait for nothing`)
	}
}

func TestCloseRound(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	staff, acme := disputes.Caller{Staff: true}, disputes.Caller{MerchantID: "M-4"}
	at := &clock{at: inMarch()}
	service := disputes.NewService(memstore.New(), at.now)
	open := func() disputes.Dispute {
		t.Helper()
		d, err := service.Open(ctx, staff, disputes.Details{MerchantID: "M-4", PaymentID: "P-88", AmountMinor: 4250, Currency: "USD", Reason: "goods_not_received"})
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	closeIt := func(id disputes.ID, round int) error {
		return closeRound(ctx, service, contracts.CloseRound{DisputeID: string(id), Round: round})
	}
	status := func(id disputes.ID, want disputes.Status, when string) {
		t.Helper()
		if d, err := service.Get(ctx, staff, id); err != nil || d.Status() != want {
			t.Errorf("%s: %s is %v, err=%v; want %v", when, id, d.Status(), err, want)
		}
	}
	silent, answered, given := open(), open(), open()
	if _, err := service.SendEvidence(ctx, acme, answered.ID(), "courier record"); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Accept(ctx, acme, given.ID()); err != nil {
		t.Fatal(err)
	}

	at.set(silent.EvidenceDueAt().Add(-time.Millisecond))
	if err := closeIt(silent.ID(), 1); !errors.Is(err, disputes.ErrNotDueYet) {
		t.Errorf("our clock is a millisecond behind, and closeRound returned %v; want disputes.ErrNotDueYet, so that the message comes again", err)
	}
	status(silent.ID(), disputes.NeedsEvidence, "a millisecond before the end")

	at.set(silent.EvidenceDueAt())
	if err := closeIt(silent.ID(), 1); err != nil {
		t.Errorf("Acme's time is over, and closeRound returned %v; want nil", err)
	}
	status(silent.ID(), disputes.Expired, "at the end, without an answer")

	for _, tc := range []struct {
		id    disputes.ID
		round int
		why   string
	}{
		{silent.ID(), 1, "the same command comes twice"},
		{answered.ID(), 1, "Acme has answered in the last minute"},
		{given.ID(), 1, "Acme has given up"},
		{answered.ID(), 2, "the command is about another round"},
	} {
		if err := closeIt(tc.id, tc.round); err != nil {
			t.Errorf("%s, and closeRound returned %v; want nil, because trying again changes nothing", tc.why, err)
		}
	}
	if err := closeIt("D-99", 1); !errors.Is(err, disputes.ErrNotFound) {
		t.Errorf("there's no D-99, and closeRound returned %v; want disputes.ErrNotFound", err)
	}
}

// watching makes a program that looks for deadlines all the time.
func watching(with *setup) {
	quickly(with)
	with.chaseEvery = 20 * time.Millisecond
	with.brokerOpts.RetryAfter = 20 * time.Millisecond
}

// chaseOf returns the state of a round in the database, or nothing.
func chaseOf(t *testing.T, pool *pgxpool.Pool, dispute string) string {
	t.Helper()
	var state string
	err := pool.QueryRow(t.Context(), `SELECT state FROM chases WHERE dispute = $1 AND round = 1`, dispute).Scan(&state)
	if err != nil {
		return "not there yet: " + err.Error()
	}
	return state
}

func TestOneWeek(t *testing.T) {
	t.Parallel()
	var s *service
	fake := fakenet.New(func() time.Time { return s.clock.now() })
	netSrv := httptest.NewServer(fake)
	t.Cleanup(netSrv.Close)
	box := &notifytest.Mailbox{}
	s = startService(t, watching, func(with *setup) {
		with.mail = box
		with.networkURL, with.networkKey, with.networkHTTP = netSrv.URL, "test-key", netSrv.Client()
		with.networkEvery = 50 * time.Millisecond
	})
	pool, err := pgxpool.New(t.Context(), s.database)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)

	say := func(what string) { t.Logf("%s  %s", s.clock.now().Format("Mon 2 Jan 15:04"), what) }
	read := 0
	letter := func(want string) {
		t.Helper()
		soon(t, func() error {
			all := box.Letters()
			if len(all) <= read {
				return fmt.Errorf("no letter %q yet; the chase is %q", want, chaseOf(t, pool, "D-1"))
			}
			if got := all[read].Subject; !strings.HasPrefix(got, want) {
				return fmt.Errorf("the letter is %q; want one that begins with %q", got, want)
			}
			return nil
		})
		say("letter to M-4: " + box.Letters()[read].Subject)
		read++
	}
	state := func(id, want string) {
		t.Helper()
		soon(t, func() error {
			if got := chaseOf(t, pool, id); got != want {
				return fmt.Errorf("the chase of %s is %q; want %q", id, got, want)
			}
			return nil
		})
		say("chase of " + id + ": " + want)
	}

	fake.Chargeback(fakenet.Example)
	letter("Dispute D-1: answer before")
	state("D-1", "waiting")
	due := s.read(t, "D-1").EvidenceDueAt

	s.clock.set(due.Add(-48 * time.Hour))
	letter("Dispute D-1: we still need your answer")
	state("D-1", "reminded")

	s.clock.set(due)
	letter("Dispute D-1: closed without your answer")
	state("D-1", "done")
	if got := s.read(t, "D-1").Status; got != "expired" {
		t.Errorf("D-1 is %q; want expired", got)
	}

	// Some days later the card network says the same, and nobody has to look at it.
	fake.Close("88-1042", "1", "ISS")
	soon(t, func() error {
		if left := fake.Waiting(); len(left) != 0 {
			return fmt.Errorf("the network's notices %v are still in the mailbox", left)
		}
		return nil
	})
	if all := box.Letters(); len(all) != read {
		t.Errorf("Acme got %d letters; want %d", len(all), read)
	}
}

func TestAnswerIsPassedOn(t *testing.T) {
	t.Parallel()
	var s *service
	fake := fakenet.New(func() time.Time { return s.clock.now() })
	netSrv := httptest.NewServer(fake)
	t.Cleanup(netSrv.Close)
	s = startService(t, watching, func(with *setup) {
		with.networkURL, with.networkKey, with.networkHTTP = netSrv.URL, "test-key", netSrv.Client()
		with.networkEvery = 50 * time.Millisecond
	})
	pool, err := pgxpool.New(context.Background(), s.database)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	reaches := func(id, want string) {
		t.Helper()
		soon(t, func() error {
			if got := chaseOf(t, pool, id); got != want {
				return fmt.Errorf("the chase of %s is %q; want %q", id, got, want)
			}
			return nil
		})
	}
	fake.Chargeback(fakenet.Example)
	soon(t, func() error {
		if got, err := s.staff.GetDisputeWithResponse(t.Context(), "D-1"); err != nil || got.JSON200 == nil {
			return fmt.Errorf("D-1 isn't open yet: %v", err)
		}
		return nil
	})
	if got, err := s.acme.SendEvidenceWithResponse(t.Context(), "D-1", api.Evidence{Text: "courier record"}); err != nil || got.JSON200 == nil {
		t.Fatalf("sending evidence: %v, %s", err, said(got))
	}
	reaches("D-1", "done")
	if got := fake.Evidence("88-1042"); !slices.Equal(got, []string{"courier record"}) {
		t.Errorf("the chase is done, and the network has %q; want the courier record, once", got)
	}

	// Ana entered this one by hand, so no program can pass its evidence on.
	byHand := s.open(t)
	s.answer(t, byHand.ID)
	reaches(byHand.ID, "passing")
	s.clock.set(byHand.EvidenceDueAt.AddDate(0, 1, 0))
	reaches(byHand.ID, "stuck")
	soon(t, func() error {
		if log := s.log.String(); !strings.Contains(log, "a person has to look at this round") {
			return errors.New("the evidence of " + byHand.ID + " isn't at the network, and nobody called for a person")
		}
		return nil
	})
}
