package quotes_test

import (
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"meridian/internal/money"
	"meridian/internal/pgtest"
	"meridian/internal/quotes"
)

var (
	monday   = time.Date(2027, time.April, 5, 9, 0, 0, 0, time.UTC)
	saturday = time.Date(2027, time.April, 10, 0, 0, 0, 0, time.UTC) // "by Friday" ends here
)

func offer(t *testing.T, minor int64) (*pgxpool.Pool, quotes.Quote) {
	t.Helper()
	pool := pgtest.Pool(t)
	if err := quotes.Migrate(t.Context(), pool); err != nil {
		t.Fatal(err)
	}
	price, err := money.New(minor, "USD")
	if err != nil {
		t.Fatal(err)
	}
	q, err := quotes.Offer(t.Context(), pool, quotes.Quote{
		Dispute: "D-17", Merchant: "M-4", What: "a second round", Price: price, Until: saturday, OfferedAt: monday,
	})
	if err != nil {
		t.Fatal(err)
	}
	return pool, q
}

func TestAPromiseHoldsUntilItsEnd(t *testing.T) {
	for _, tt := range []struct {
		rule string
		at   time.Time
		want error
	}{
		{"on Monday, Acme can say yes", monday.Add(time.Hour), nil},
		{"on Friday, one second before midnight, too", saturday.Add(-time.Second), nil},
		{"at the exact end, it's too late", saturday, quotes.ErrExpired},
		{"and on Sunday as well", saturday.Add(30 * time.Hour), quotes.ErrExpired},
	} {
		t.Run(tt.rule, func(t *testing.T) {
			pool, q := offer(t, 1500)
			got, err := quotes.Accept(t.Context(), pool, q.ID, "M-4", tt.at)
			if !errors.Is(err, tt.want) {
				t.Fatalf("the answer is %v, want %v", err, tt.want)
			}
			if got.Price != q.Price {
				t.Errorf("the price is %s, and we promised %s", got.Price, q.Price)
			}
			if tt.want == nil && !got.AcceptedAt.Equal(tt.at) {
				t.Errorf("Acme said yes at %s, and the quote says %s", tt.at, got.AcceptedAt)
			}
			if tt.want != nil && !got.AcceptedAt.IsZero() {
				t.Errorf("it's too late, and still the quote was accepted at %s", got.AcceptedAt)
			}
		})
	}
}

func TestSayingYesTwice(t *testing.T) {
	pool, q := offer(t, 1500)
	friday := saturday.Add(-time.Minute)
	if _, err := quotes.Accept(t.Context(), pool, q.ID, "M-4", friday); err != nil {
		t.Fatal(err)
	}
	// The answer got lost on the way, so Acme's program asks again, two minutes later.
	again, err := quotes.Accept(t.Context(), pool, q.ID, "M-4", friday.Add(2*time.Minute))
	if err != nil {
		t.Fatalf("the first yes was in time, and the repeat gets: %v", err)
	}
	if !again.AcceptedAt.Equal(friday) {
		t.Errorf("the second click has moved the yes from %s to %s", friday, again.AcceptedAt)
	}
}

func TestOnlyWhoGotTheQuote(t *testing.T) {
	pool, q := offer(t, 1500)
	if _, err := quotes.Accept(t.Context(), pool, q.ID, "M-9", monday); !errors.Is(err, quotes.ErrNotFound) {
		t.Errorf("Harbour Hotels says yes to Acme's price: %v, want ErrNotFound", err)
	}
	if got, err := quotes.Find(t.Context(), pool, q.ID, "M-4"); err != nil || !got.AcceptedAt.IsZero() {
		t.Errorf("after that, Acme's quote was accepted at %s, %v", got.AcceptedAt, err)
	}
	if _, err := quotes.Accept(t.Context(), pool, 999, "M-4", monday); !errors.Is(err, quotes.ErrNotFound) {
		t.Errorf("a quote that isn't there: %v, want ErrNotFound", err)
	}
}

func TestManyClicksAreOneYes(t *testing.T) {
	pool, q := offer(t, 1500)
	const clicks = 8
	at := make([]time.Time, clicks)
	var wg sync.WaitGroup
	for i := range clicks {
		wg.Go(func() {
			got, err := quotes.Accept(t.Context(), pool, q.ID, "M-4", monday.Add(time.Duration(i)*time.Second))
			if err != nil {
				t.Error(err)
			}
			at[i] = got.AcceptedAt
		})
	}
	wg.Wait()
	for i := range clicks {
		if !at[i].Equal(at[0]) {
			t.Fatalf("click 1 was told %s, and click %d %s. There is only one yes", at[0].Format(time.TimeOnly), i+1, at[i].Format(time.TimeOnly))
		}
	}
}
