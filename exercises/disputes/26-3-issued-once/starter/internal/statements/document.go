package statements

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"meridian/internal/money"
)

var (
	// ErrNotFound means that there is no document with this number.
	ErrNotFound = errors.New("no such document")
	// ErrIssued means that the month has been issued with other lines. What was issued
	// stays. A second document can put it right.
	ErrIssued = errors.New("already issued, with other lines")
)

// A Month is what one statement is about. Its form is 2027-03.
type Month string

// MonthOf returns the month in which something happened, in UTC.
func MonthOf(t time.Time) Month { return Month(t.UTC().Format("2006-01")) }

// A Party is who a document is for, as the law knows them. That isn't the name on the
// shop's door.
type Party struct {
	LegalName string
	Address   []string
}

// A Directory knows the legal name and the address that a merchant has today.
type Directory interface {
	Party(ctx context.Context, merchant string) (Party, error)
}

// A Draft is a statement that isn't issued. It has no number, and nobody has seen it.
type Draft struct {
	Merchant string
	Month    Month
	Lines    []Line
}

// A Document is what a merchant has received. Everything in it is as it was on the day
// when it was issued.
type Document struct {
	Number   string
	First    string // the number of the statement; a correction names the one it corrects
	Revision int    // 1 is the statement, 2 is its first correction
	Reason   string // why it was corrected
	Merchant string
	Month    Month
	To       Party
	Lines    []Line
	Sums     Sums
	Due      money.Money // what this document asks for; below zero, we pay it back
	IssuedAt time.Time
}

// storedLine is a Line as it stands in the database.
type storedLine struct {
	Text string `json:"text"`
	Net  int64  `json:"net"`
	Rate Rate   `json:"rate"`
}

// storedRate is a RateSum as it stands in the database.
type storedRate struct {
	Rate Rate  `json:"rate"`
	Net  int64 `json:"net"`
	Tax  int64 `json:"tax"`
}

// querier is a pool or a transaction.
type querier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// Find returns the document with this number.
func Find(ctx context.Context, db querier, number string) (Document, error) {
	return read(ctx, db, `number = $1`, number)
}

// original returns the first document of a month.
func original(ctx context.Context, db querier, merchant string, month Month, currency string) (Document, error) {
	return read(ctx, db, `merchant = $1 AND month = $2 AND currency = $3 AND revision = 1`, merchant, month, currency)
}

// read takes the sums from the row, too. It never works them out again: when the rule for
// the tax changes one day, what was issued before must not change with it.
func read(ctx context.Context, db querier, which string, args ...any) (Document, error) {
	var (
		d                    Document
		currency             string
		lines                []storedLine
		rates                []storedRate
		net, tax, total, due int64
	)
	err := db.QueryRow(ctx, `
		SELECT number, first, revision, reason, merchant, month, currency,
		       legal_name, address, lines, rates, net_minor, tax_minor, total_minor, due_minor, issued_at
		FROM statement_documents WHERE `+which, args...).Scan(
		&d.Number, &d.First, &d.Revision, &d.Reason, &d.Merchant, &d.Month, &currency,
		&d.To.LegalName, &d.To.Address, &lines, &rates, &net, &tax, &total, &due, &d.IssuedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Document{}, ErrNotFound
	}
	if err != nil {
		return Document{}, err
	}
	d.IssuedAt = d.IssuedAt.UTC()
	amount := func(minor int64) money.Money {
		m, bad := money.New(minor, currency)
		err = errors.Join(err, bad)
		return m
	}
	for _, l := range lines {
		d.Lines = append(d.Lines, Line{Text: l.Text, Net: amount(l.Net), Rate: l.Rate})
	}
	for _, r := range rates {
		d.Sums.Rates = append(d.Sums.Rates, RateSum{Rate: r.Rate, Net: amount(r.Net), Tax: amount(r.Tax)})
	}
	d.Sums.Net, d.Sums.Tax, d.Sums.Total, d.Due = amount(net), amount(tax), amount(total), amount(due)
	if err != nil {
		return Document{}, fmt.Errorf("the amounts of %s: %w", d.Number, err)
	}
	return d, nil
}

// write puts a document into the table. It says false when the month has been issued
// already, or this revision exists.
func write(ctx context.Context, tx pgx.Tx, d Document) (bool, error) {
	lines := make([]storedLine, len(d.Lines))
	for i, l := range d.Lines {
		lines[i] = storedLine{Text: l.Text, Net: l.Net.Minor(), Rate: l.Rate}
	}
	rates := make([]storedRate, len(d.Sums.Rates))
	for i, r := range d.Sums.Rates {
		rates[i] = storedRate{Rate: r.Rate, Net: r.Net.Minor(), Tax: r.Tax.Minor()}
	}
	done, err := tx.Exec(ctx, `
		INSERT INTO statement_documents (number, first, revision, reason, merchant, month, currency,
			legal_name, address, lines, rates, net_minor, tax_minor, total_minor, due_minor, issued_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16)
		ON CONFLICT DO NOTHING`,
		d.Number, d.First, d.Revision, d.Reason, d.Merchant, d.Month, d.Sums.Net.Currency(),
		d.To.LegalName, d.To.Address, lines, rates, d.Sums.Net.Minor(), d.Sums.Tax.Minor(), d.Sums.Total.Minor(),
		d.Due.Minor(), d.IssuedAt)
	return done.RowsAffected() == 1, err
}

// sameLines says whether two statements charge for the same things.
func sameLines(a, b []Line) bool { return slices.Equal(a, b) }
