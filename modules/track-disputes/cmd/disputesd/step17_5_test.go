package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"meridian/api"
	"meridian/internal/await"
	"meridian/internal/disputes"
	"meridian/internal/disputes/pgstore"
	"meridian/internal/inbox"
	"meridian/internal/messaging"
	"meridian/internal/messaging/natstest"
	"meridian/internal/notify/notifytest"
	"meridian/internal/outbox"
	"meridian/internal/pgtest"
)

// waiting returns the messages in the outbox in their order, each as "about: subject".
func waiting(t *testing.T, pool *pgxpool.Pool) []string {
	t.Helper()
	rows, err := pool.Query(t.Context(), `SELECT about || ': ' || subject FROM outbox ORDER BY position`)
	if err != nil {
		t.Fatal(err)
	}
	all, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	return all
}

func TestWriteNews(t *testing.T) {
	t.Parallel()
	ctx, pool := t.Context(), pgtest.Pool(t)
	if err := errors.Join(pgstore.Migrate(ctx, pool), outbox.Migrate(ctx, pool)); err != nil {
		t.Fatal(err)
	}
	var trouble error // what the hook after writeNews returns
	last := func(context.Context, pgx.Tx, disputes.Dispute, disputes.Dispute) error { return trouble }
	service := disputes.NewService(pgstore.New(pool, writeNews(inMarch), last), inMarch)
	staff, acme := disputes.Caller{Staff: true}, disputes.Caller{MerchantID: "M-4"}
	usd := disputes.Details{MerchantID: "M-4", PaymentID: "P-88", AmountMinor: 4250, Currency: "USD", Reason: "goods_not_received"}

	d, err := service.Open(ctx, staff, usd)
	if err != nil {
		t.Fatalf("opening a dispute: %v", err)
	}
	want := []string{string(d.ID()) + ": event.disputes.dispute_opened"}
	if got := waiting(t, pool); !slices.Equal(got, want) {
		t.Fatalf("%s was opened, and the outbox has %q; want %q", d.ID(), got, want)
	}

	trouble = errors.New("the books are full")
	if _, err := service.SendEvidence(ctx, acme, d.ID(), "courier record"); err == nil {
		t.Fatal("another hook failed, and the evidence was accepted all the same")
	}
	if got := waiting(t, pool); !slices.Equal(got, want) {
		t.Errorf("the evidence wasn't kept, and the outbox has %q; want %q, because nothing has happened", got, want)
	}

	trouble = nil
	if _, err := service.SendEvidence(ctx, acme, d.ID(), "courier record"); err != nil {
		t.Fatalf("sending evidence: %v", err)
	}
	want = append(want, string(d.ID())+": event.disputes.evidence_sent")
	if got := waiting(t, pool); !slices.Equal(got, want) {
		t.Errorf("then the evidence was kept, and the outbox has %q; want %q", got, want)
	}
}

// A listOfNews is a publisher that keeps what it gets, or refuses everything.
type listOfNews struct {
	refuse error

	mu  sync.Mutex
	got []messaging.Message
}

func (l *listOfNews) Publish(_ context.Context, m messaging.Message) error {
	if l.refuse != nil {
		return l.refuse
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.got = append(l.got, m)
	return nil
}

func (l *listOfNews) all() []messaging.Message {
	l.mu.Lock()
	defer l.mu.Unlock()
	return slices.Clone(l.got)
}

// from returns only the messages of one part, such as "disputes".
func (l *listOfNews) from(part string) (some []messaging.Message) {
	for _, m := range l.all() {
		if strings.HasPrefix(m.Subject, "event."+part+".") {
			some = append(some, m)
		}
	}
	return some
}

// quickly makes a forwarder that doesn't take long breaks.
func quickly(with *setup) {
	with.outbox = outbox.Options{Every: 50 * time.Millisecond, RetryAfter: 20 * time.Millisecond, LongestPause: 100 * time.Millisecond}
}

func TestNewsSurvivesAStop(t *testing.T) {
	t.Parallel()
	database := pgtest.URL(t)
	same := func(with *setup) { with.databaseURL = database }
	var id, thread string
	t.Run("the first program can't reach the broker", func(t *testing.T) {
		s := startService(t, same, quickly, func(with *setup) { with.pub = &listOfNews{refuse: errors.New("no broker")} })
		got, err := s.staff.OpenDisputeWithResponse(t.Context(), api.NewDispute{
			MerchantID: "M-4", PaymentID: "P-88", AmountCents: 4250, Currency: "USD", Reason: "goods_not_received",
		})
		if err != nil || got.JSON201 == nil {
			t.Fatalf("opening a dispute without a broker: err=%v, %s; want 201", err, said(got))
		}
		id, thread = got.JSON201.ID, got.HTTPResponse.Header.Get(messaging.CorrelationHeader)
	}) // and here it stops
	if t.Failed() {
		return
	}
	news := &listOfNews{}
	startService(t, same, quickly, func(with *setup) { with.pub = news })
	soon(t, func() error {
		if got := news.from("disputes"); len(got) != 1 || got[0].Subject != "event.disputes.dispute_opened" {
			return fmt.Errorf("%s was opened, and the program stopped. After the next start, %d messages of the disputes have left; want one, that it was opened", id, len(got))
		}
		return nil
	})
	if got := news.from("disputes")[0]; got.CorrelationID != thread {
		t.Errorf("the message about %s belongs to the thread %q; want %q, the one of the request", id, got.CorrelationID, thread)
	}
}

func TestBrokerAway(t *testing.T) {
	t.Parallel()
	broker := natstest.Start(t)
	var box notifytest.Mailbox
	s := startService(t, quickly, func(with *setup) { with.natsURL, with.mail = broker.URL, &box })
	s.open(t)
	letters := func(want int, when string) func() error {
		return func() error {
			if n := len(box.Letters()); n != want {
				return fmt.Errorf("%s, and %d letters have left; want %d", when, n, want)
			}
			return nil
		}
	}
	soon(t, letters(1, "one dispute was opened"))
	broker.Stop()
	for range 3 {
		s.open(t) // a merchant's dispute doesn't have to wait for our broker
	}
	broker.Restart()
	// After a reconnect, nats.go asks for messages once. If that gets lost, it notices only
	// after 30 seconds. So the letters can be late, and that's fine.
	await.NoError(t, 40*time.Second, letters(4, "three more were opened while the broker was away. It's back"))
}

func TestSendOnce(t *testing.T) {
	t.Parallel()
	pool, silent := pgtest.Pool(t), slog.New(slog.NewTextHandler(io.Discard, nil))
	if err := inbox.Migrate(t.Context(), pool); err != nil {
		t.Fatal(err)
	}
	handling := func(id string) context.Context {
		return messaging.Follow(t.Context(), messaging.Message{ID: id, CorrelationID: "c-1"})
	}
	letters := map[string]int{}
	var mail error // what the mail server says
	send := func(once doOnce, id string) error {
		return once(handling(id), func(ctx context.Context) error {
			if got := messaging.MessageID(ctx); got != id {
				t.Errorf("the work for message %s got the context of message %q", id, got)
			}
			letters[id]++
			return mail
		})
	}

	once := sendOnce(pool, silent)
	for range 2 {
		if err := send(once, "m-1"); err != nil {
			t.Fatalf("message m-1: %v", err)
		}
	}
	if letters["m-1"] != 1 {
		t.Errorf("message m-1 came twice, and %d letters have left; want 1", letters["m-1"])
	}
	if err := send(once, "m-2"); err != nil || letters["m-2"] != 1 {
		t.Errorf("then came message m-2: err=%v and %d letters; want nil and 1", err, letters["m-2"])
	}

	mail = errors.New("the mail is down")
	if err := send(once, "m-3"); !errors.Is(err, mail) {
		t.Errorf("the mail is down, and the work for m-3 returned %v; want that error, or nobody tries again", err)
	}
	mail = nil
	if err := send(once, "m-3"); err != nil || letters["m-3"] != 2 {
		t.Errorf("the mail is back, and m-3 comes again: err=%v after %d tries; want nil after 2", err, letters["m-3"])
	}

	for range 2 {
		if err := send(sendOnce(nil, silent), "m-4"); err != nil {
			t.Fatalf("without a database: %v", err)
		}
	}
	if letters["m-4"] != 2 {
		t.Errorf("without a database there's no memory, and m-4 came twice: %d letters; want 2", letters["m-4"])
	}
}
