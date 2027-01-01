package board_test

import (
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// show makes an edition the one that everybody sees.
func show(t *testing.T, pool *pgxpool.Pool, edition int) {
	t.Helper()
	if _, err := pool.Exec(t.Context(), `INSERT INTO board_shown (edition) VALUES ($1) ON CONFLICT (only_one) DO UPDATE SET edition = $1`, edition); err != nil {
		t.Fatal(err)
	}
}

func TestNeeds(t *testing.T) {
	const (
		nothing = ""
		call    = "call the merchant"
		pass    = "the card network doesn't have the evidence"
		look    = "the dispute is over, and money is still held"
	)
	due := monday.AddDate(0, 0, 7)
	open := []piece{round(1, due), status("needs_evidence", 1), money(4250, 0, 88)} // status_at is an hour after monday
	and := func(more ...piece) []piece { return append(append([]piece{}, open...), more...) }
	for _, tc := range []struct {
		name string
		news []piece
		now  time.Time
		want string
	}{
		{"a week to answer", open, monday.Add(2 * time.Hour), nothing},
		{"49 hours left", open, due.Add(-49 * time.Hour), nothing},
		{"47 hours left, and no answer", open, due.Add(-47 * time.Hour), call},
		{"the evidence came a minute ago", and(status("evidence_sent", 2)), monday.Add(2*time.Hour + time.Minute), nothing},
		{"the evidence came an hour ago, and the network doesn't have it", and(status("evidence_sent", 2)), monday.Add(3 * time.Hour), pass},
		{"the network has it", and(status("evidence_sent", 2), passedOn(1)), monday.Add(3 * time.Hour), nothing},
		{"the network has the evidence for round 1, and we're in round 2", and(status("evidence_sent", 2), passedOn(1), round(2, due), status("evidence_sent", 6)), monday.Add(9 * time.Hour), pass},
		{"lost a minute ago, and the books are a bit slower", and(status("lost", 4)), monday.Add(4*time.Hour + time.Minute), nothing},
		{"lost an hour ago, and money is held", and(status("lost", 4)), monday.Add(5 * time.Hour), look},
		{"won an hour ago, and money is held", and(status("won", 4)), monday.Add(5 * time.Hour), look},
		{"won, and the money is released", and(status("won", 4), money(0, 0, 90)), monday.Add(5 * time.Hour), nothing},
		{"a way to end that this program hasn't heard of", and(status("settled", 4)), monday.Add(5 * time.Hour), look},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b, pool := newBoard(t)
			show(t, pool, 1)
			told(t, b, 1, tc.news...)
			rows, err := b.List(t.Context(), tc.now, 10)
			if err != nil || len(rows) != 1 {
				t.Fatalf("List returned %d rows, err=%v; want 1", len(rows), err)
			}
			if rows[0].Needs != tc.want {
				t.Errorf("the board says %q; want %q", rows[0].Needs, tc.want)
			}
		})
	}
}

func TestListIsQuietAboutHalfARow(t *testing.T) {
	b, pool := newBoard(t)
	show(t, pool, 1)
	told(t, b, 1, money(4250, 0, 88))
	if rows, err := b.List(t.Context(), monday, 10); err != nil || len(rows) != 0 {
		t.Errorf("only the books have said something, and List returns %v, err=%v; want nothing yet", rows, err)
	}
}
