// Package quotes keeps the prices that we have promised: "A second round costs 15.00 if
// you agree by Friday." A promise isn't a calculation. It's written down once, and it
// holds until its end, whatever happens to our prices in the meantime.
package quotes

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"meridian/internal/money"
)

var (
	// ErrNotFound means that this merchant has no such quote.
	ErrNotFound = errors.New("no such quote")
	// ErrExpired means that the merchant said yes too late.
	ErrExpired = errors.New("this price isn't valid any more")
)

// A Quote is a price that a merchant can say yes to until a certain moment.
type Quote struct {
	ID         int64
	Dispute    string // such as D-17
	Merchant   string // who may say yes
	What       string // what they get for it
	Price      money.Money
	Until      time.Time // the first moment when it's too late
	OfferedAt  time.Time
	AcceptedAt time.Time // zero as long as nobody has said yes
}

// Offer writes a promise down. The price is worked out by the caller, now, and never
// again.
func Offer(ctx context.Context, pool *pgxpool.Pool, q Quote) (Quote, error) {
	q.Until, q.OfferedAt = whole(q.Until), whole(q.OfferedAt)
	err := pool.QueryRow(ctx, `
		INSERT INTO quotes (dispute, merchant, what, price_minor, currency, until, offered_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING id`,
		q.Dispute, q.Merchant, q.What, q.Price.Minor(), q.Price.Currency(), q.Until, q.OfferedAt).Scan(&q.ID)
	if err != nil {
		return Quote{}, fmt.Errorf("offer %s to %s: %w", q.What, q.Merchant, err)
	}
	return q, nil
}

// Accept is the merchant's yes. The price is the one that we promised. Saying yes twice
// changes nothing, also when the second yes comes after the end.
//
// TODO: this draft looks at the quote, decides, and then writes. It lets everybody say
// yes to everybody's quote. It accepts a yes at the exact end, and it refuses a second
// click that comes after the end, although the first one was in time.
func Accept(ctx context.Context, pool *pgxpool.Pool, id int64, merchant string, now time.Time) (Quote, error) {
	q, err := read(ctx, pool, `SELECT `+columns+` FROM quotes WHERE id = $1`, id)
	if err != nil {
		return Quote{}, err
	}
	if now.After(q.Until) {
		return q, fmt.Errorf("quote %d ended on %s: %w", q.ID, q.Until.Format(time.DateTime), ErrExpired)
	}
	return read(ctx, pool, `UPDATE quotes SET accepted_at = $2 WHERE id = $1 RETURNING `+columns, id, whole(now))
}

// Find returns a quote of this merchant.
func Find(ctx context.Context, pool *pgxpool.Pool, id int64, merchant string) (Quote, error) {
	return read(ctx, pool, `SELECT `+columns+` FROM quotes WHERE id = $1 AND merchant = $2`, id, merchant)
}

const columns = `id, dispute, merchant, what, price_minor, currency, until, offered_at, accepted_at`

func read(ctx context.Context, pool *pgxpool.Pool, sql string, args ...any) (Quote, error) {
	var (
		q        Quote
		minor    int64
		currency string
		accepted *time.Time
	)
	err := pool.QueryRow(ctx, sql, args...).Scan(&q.ID, &q.Dispute, &q.Merchant, &q.What, &minor, &currency, &q.Until, &q.OfferedAt, &accepted)
	if errors.Is(err, pgx.ErrNoRows) {
		return Quote{}, ErrNotFound
	}
	if err != nil {
		return Quote{}, err
	}
	q.Until, q.OfferedAt = q.Until.UTC(), q.OfferedAt.UTC()
	if accepted != nil {
		q.AcceptedAt = accepted.UTC()
	}
	q.Price, err = money.New(minor, currency)
	return q, err
}

// whole drops what the database can't keep. It counts microseconds.
func whole(t time.Time) time.Time { return t.UTC().Truncate(time.Microsecond) }
