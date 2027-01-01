package board_test

import (
	"context"
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"meridian/internal/board"
	"meridian/internal/pgtest"
)

var monday = time.Date(2027, time.March, 1, 9, 0, 0, 0, time.UTC)

func newBoard(t *testing.T) (*board.Board, *pgxpool.Pool) {
	t.Helper()
	pool := pgtest.Pool(t)
	if err := board.Migrate(t.Context(), pool); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	return board.New(pool), pool
}

// row returns what one edition says about a dispute, as a line of text.
func row(t *testing.T, pool *pgxpool.Pool, edition int, dispute string) string {
	t.Helper()
	var line string
	err := pool.QueryRow(t.Context(), `
		SELECT coalesce(max(format('%s, %s cents, round %s until %s; %s (version %s); held %s, early %s (entry %s); passed on: round %s',
			coalesce(merchant, 'merchant unknown'), coalesce(amount_cents, 0), round, coalesce(to_char(due_at AT TIME ZONE 'UTC', 'FMDD Mon'), '?'),
			coalesce(nullif(status, ''), 'no status'), version, held_cents, early_cents, entry, passed_on_round)), 'no row')
		FROM board WHERE edition = $1 AND dispute = $2`, edition, dispute).Scan(&line)
	if err != nil {
		t.Fatal(err)
	}
	return line
}

// A piece is one piece of news.
type piece struct {
	name string
	tell func(ctx context.Context, b *board.Board, edition int) error
}

func round(number int, due time.Time) piece {
	return piece{fmt.Sprintf("round %d opened", number), func(ctx context.Context, b *board.Board, edition int) error {
		return b.RoundOpened(ctx, edition, board.Round{Dispute: "D-17", Merchant: "M-4", AmountCents: 4250, Currency: "USD", Number: number, DueAt: due})
	}}
}

func status(name string, version int64) piece {
	return piece{fmt.Sprintf("%s (version %d)", name, version), func(ctx context.Context, b *board.Board, edition int) error {
		return b.StatusChanged(ctx, edition, board.Status{Dispute: "D-17", Name: name, At: monday.Add(time.Duration(version) * time.Hour), Version: version})
	}}
}

func money(held, early, entry int64) piece {
	return piece{fmt.Sprintf("held %d, early %d (entry %d)", held, early, entry), func(ctx context.Context, b *board.Board, edition int) error {
		return b.MoneyMoved(ctx, edition, board.Money{Dispute: "D-17", HeldCents: held, EarlyCents: early, Entry: entry})
	}}
}

func passedOn(number int) piece {
	return piece{fmt.Sprintf("evidence for round %d passed on", number), func(ctx context.Context, b *board.Board, edition int) error {
		return b.PassedOn(ctx, edition, "D-17", number)
	}}
}

// story is what three parts tell about D-17: it's won, there's a second round, and in the end it's lost.
var story = []piece{
	round(1, monday.AddDate(0, 0, 7)), status("needs_evidence", 1), money(4250, 0, 88),
	status("evidence_sent", 2), passedOn(1), money(4250, 2000, 91), status("won", 4), money(0, 0, 97),
	round(2, monday.AddDate(0, 0, 30)), status("needs_evidence", 5), money(4250, 0, 98),
	status("evidence_sent", 6), passedOn(2), status("lost", 7), money(0, 0, 103),
}

const ending = "M-4, 4250 cents, round 2 until 31 Mar; lost (version 7); held 0, early 0 (entry 103); passed on: round 2"

func told(t *testing.T, b *board.Board, edition int, pieces ...piece) {
	t.Helper()
	for _, p := range pieces {
		if err := p.tell(t.Context(), b, edition); err != nil {
			t.Fatalf("%s: %v", p.name, err)
		}
	}
}

func TestOneRowFromThreeParts(t *testing.T) {
	t.Run("in the order in which it happened", func(t *testing.T) {
		b, pool := newBoard(t)
		told(t, b, 1, story...)
		if got := row(t, pool, 1, "D-17"); got != ending {
			t.Errorf("the board says\n  %s\nwant\n  %s", got, ending)
		}
	})
	t.Run("the books are faster than the disputes", func(t *testing.T) {
		b, pool := newBoard(t)
		told(t, b, 1, money(4250, 0, 88), status("needs_evidence", 1), round(1, monday.AddDate(0, 0, 7)))
		want := "M-4, 4250 cents, round 1 until 8 Mar; needs_evidence (version 1); held 4250, early 0 (entry 88); passed on: round 0"
		if got := row(t, pool, 1, "D-17"); got != want {
			t.Errorf("news about the money came first, and the board says\n  %s\nwant\n  %s", got, want)
		}
	})
	t.Run("old news changes nothing", func(t *testing.T) {
		b, pool := newBoard(t)
		told(t, b, 1, story...)
		for _, old := range story {
			told(t, b, 1, old)
			if got := row(t, pool, 1, "D-17"); got != ending {
				t.Fatalf("%q came a second time, and the board says\n  %s\nwant\n  %s", old.name, got, ending)
			}
		}
	})
	t.Run("in any order, and some of it twice", func(t *testing.T) {
		b, pool := newBoard(t)
		dice := rand.New(rand.NewPCG(20, 27))
		for edition := 1; edition <= 60; edition++ {
			mixed := append(append([]piece{}, story...), story[dice.IntN(len(story))], story[dice.IntN(len(story))])
			dice.Shuffle(len(mixed), func(i, j int) { mixed[i], mixed[j] = mixed[j], mixed[i] })
			told(t, b, edition, mixed...)
			if got := row(t, pool, edition, "D-17"); got != ending {
				var names []string
				for _, p := range mixed {
					names = append(names, p.name)
				}
				t.Fatalf("the news came like this:\n  %s\nand the board says\n  %s\nwant\n  %s", strings.Join(names, "\n  "), got, ending)
			}
		}
	})
	t.Run("editions don't touch each other", func(t *testing.T) {
		b, pool := newBoard(t)
		told(t, b, 1, story...)
		told(t, b, 2, story[:3]...)
		if got := row(t, pool, 1, "D-17"); got != ending {
			t.Errorf("edition 2 was told something, and edition 1 says\n  %s\nwant\n  %s", got, ending)
		}
	})
}
