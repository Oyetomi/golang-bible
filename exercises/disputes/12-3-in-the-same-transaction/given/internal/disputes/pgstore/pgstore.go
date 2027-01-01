// Package pgstore keeps disputes in PostgreSQL. They're still there when the
// program has stopped, and when it was killed.
//
// The tables are made by migrations/. The SQL is in queries.sql, and db/ is Go
// code that sqlc generates from both. After a change to either of them, run
//
//	go tool -modfile=tools.mod sqlc generate
package pgstore

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"meridian/internal/disputes"
	"meridian/internal/disputes/pgstore/db"
)

// A Hook runs in the transaction that keeps a dispute, after the dispute is written and
// before the commit. So whatever it writes with tx is kept together with the dispute, or
// not at all. When it returns an error, nothing is kept, and the caller gets that error.
//
// Before is the empty dispute when this one is new. A hook runs while the dispute is
// locked, so it uses tx and nothing else: no other connection, no network, no waiting.
type Hook func(ctx context.Context, tx pgx.Tx, before, after disputes.Dispute) error

// A Store is safe for many goroutines. The pool gives each of them a connection
// of its own.
type Store struct {
	pool    *pgxpool.Pool
	queries *db.Queries
	hooks   []Hook
}

// New returns a store that uses pool. The tables must be there; see Migrate. The hooks
// run with every change, in this order.
func New(pool *pgxpool.Pool, hooks ...Hook) *Store {
	return &Store{pool: pool, queries: db.New(pool), hooks: hooks}
}

// tell runs the hooks. The first error ends it.
//
// This is a draft. It begins a transaction of its own, and by then the dispute is kept
// already. So a Hook doesn't get what its comment promises.
func (s *Store) tell(ctx context.Context, before, after disputes.Dispute) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		for _, hook := range s.hooks {
			if err := hook(ctx, tx, before, after); err != nil {
				return trouble("run a hook for dispute "+string(after.ID()), err)
			}
		}
		return nil
	})
}

// Add keeps a new dispute. It returns the rows that Postgres kept and not d,
// because the two can differ: Postgres keeps times to the microsecond.
func (s *Store) Add(ctx context.Context, d disputes.Dispute) (disputes.Dispute, error) {
	var kept disputes.Dispute
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		queries := s.queries.WithTx(tx)
		fresh := d.Stored()
		row, err := queries.InsertDispute(ctx, db.InsertDisputeParams{
			MerchantID:     string(fresh.MerchantID),
			PaymentID:      string(fresh.PaymentID),
			AmountCents:    fresh.AmountMinor,
			Currency:       fresh.Currency,
			Reason:         fresh.Reason,
			Status:         fresh.Status,
			OpenedAt:       fresh.OpenedAt,
			CaseOpenedAt:   timeOrNull(fresh.CaseAt),
			RulesFrom:      dayOrNull(fresh.RulesFrom),
			AnswerBy:       timeOrNull(fresh.AnswerBy),
			EvidenceDueAt:  fresh.EvidenceDueAt,
			Evidence:       textOrNull(fresh.Evidence),
			SecondOpenedAt: timeOrNull(fresh.SecondAt),
			FirstDueAt:     timeOrNull(fresh.First.EvidenceDueAt),
			FirstEvidence:  textOrNull(fresh.First.Evidence),
			FirstClosedAt:  timeOrNull(fresh.First.ClosedAt),
			CaseRef:        textOrNull(fresh.CaseRef),
		})
		if err != nil {
			return trouble("add a dispute", err)
		}
		credits, err := insertCredits(ctx, queries, row.ID, fresh.EarlyCredits)
		if err != nil {
			return err
		}
		kept, err = fromRows(row, credits)
		return err
	})
	if err != nil {
		return disputes.Dispute{}, err
	}
	return kept, s.tell(ctx, disputes.Dispute{}, kept)
}

// Get returns the dispute with this id, or disputes.ErrNotFound when this caller
// has none.
func (s *Store) Get(ctx context.Context, caller disputes.Caller, id disputes.ID) (disputes.Dispute, error) {
	rows, err := s.queries.GetDispute(ctx, db.GetDisputeParams{
		ID: string(id), MerchantID: string(caller.MerchantID), Staff: caller.Staff || caller.Network,
	})
	if err != nil {
		return disputes.Dispute{}, trouble("get dispute "+string(id), err)
	}
	if len(rows) == 0 {
		return disputes.Dispute{}, disputes.ErrNotFound
	}
	var credits []db.EarlyCredit
	for _, r := range rows {
		if r.CreditID.Valid { // a dispute without credits comes with one row, and NULLs in it
			credits = append(credits, db.EarlyCredit{
				ID: r.CreditID.String, AmountCents: r.CreditAmountCents.Int64, Currency: r.CreditCurrency.String, GivenAt: r.CreditGivenAt.Time,
			})
		}
	}
	return fromRows(rows[0].Dispute, credits)
}

// GetByCaseRef returns the dispute for this card network case number, or
// disputes.ErrNotFound when this caller has none.
func (s *Store) GetByCaseRef(ctx context.Context, caller disputes.Caller, caseRef string) (disputes.Dispute, error) {
	if caseRef == "" {
		return disputes.Dispute{}, disputes.ErrNotFound
	}
	rows, err := s.queries.GetDisputeByCaseRef(ctx, db.GetDisputeByCaseRefParams{
		CaseRef: textOrNull(caseRef), MerchantID: string(caller.MerchantID), Staff: caller.Staff || caller.Network,
	})
	if err != nil {
		return disputes.Dispute{}, trouble("get dispute for case "+caseRef, err)
	}
	if len(rows) == 0 {
		return disputes.Dispute{}, disputes.ErrNotFound
	}
	var credits []db.EarlyCredit
	for _, r := range rows {
		if r.CreditID.Valid {
			credits = append(credits, db.EarlyCredit{
				ID: r.CreditID.String, AmountCents: r.CreditAmountCents.Int64, Currency: r.CreditCurrency.String, GivenAt: r.CreditGivenAt.Time,
			})
		}
	}
	return fromRows(rows[0].Dispute, credits)
}

// Update runs change while the row of the dispute is locked. Nobody touches an early
// credit without that lock, so it protects them all. It belongs to the transaction:
// commit and rollback both open it, and so does a crash.
func (s *Store) Update(ctx context.Context, caller disputes.Caller, id disputes.ID, change func(*disputes.Dispute) error) (disputes.Dispute, error) {
	var before, kept disputes.Dispute
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		queries := s.queries.WithTx(tx)
		row, err := queries.LockDispute(ctx, db.LockDisputeParams{ // whoever comes second waits here
			ID: string(id), MerchantID: string(caller.MerchantID), Staff: caller.Staff || caller.Network,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return disputes.ErrNotFound
		}
		if err != nil {
			return trouble("lock dispute "+string(id), err)
		}
		// Only now. Until we had the lock, somebody else could still give one.
		credits, err := queries.ListEarlyCredits(ctx, string(id))
		if err != nil {
			return trouble("read the early credits of dispute "+string(id), err)
		}
		d, err := fromRows(row, credits)
		if err != nil {
			return err
		}
		before = d
		if err := change(&d); err != nil {
			return err // BeginFunc rolls back, and nothing has changed
		}
		if d.ID() != id || d.Version() != row.Version {
			return fmt.Errorf("a change of dispute %s put %q, version %d, in its place", id, d.ID(), d.Version())
		}
		changed := d.Stored()
		added, ok := behind(before.Stored().EarlyCredits, changed.EarlyCredits)
		if !ok {
			return fmt.Errorf("a change of dispute %s touched an early credit that was given before", id)
		}
		row, err = queries.UpdateDispute(ctx, db.UpdateDisputeParams{
			ID:             string(changed.ID),
			MerchantID:     string(changed.MerchantID),
			PaymentID:      string(changed.PaymentID),
			AmountCents:    changed.AmountMinor,
			Currency:       changed.Currency,
			Reason:         changed.Reason,
			Status:         changed.Status,
			OpenedAt:       changed.OpenedAt,
			CaseOpenedAt:   timeOrNull(changed.CaseAt),
			RulesFrom:      dayOrNull(changed.RulesFrom),
			AnswerBy:       timeOrNull(changed.AnswerBy),
			EvidenceDueAt:  changed.EvidenceDueAt,
			Evidence:       textOrNull(changed.Evidence),
			ClosedAt:       timeOrNull(changed.ClosedAt),
			SecondOpenedAt: timeOrNull(changed.SecondAt),
			FirstDueAt:     timeOrNull(changed.First.EvidenceDueAt),
			FirstEvidence:  textOrNull(changed.First.Evidence),
			FirstClosedAt:  timeOrNull(changed.First.ClosedAt),
			CaseRef:        textOrNull(changed.CaseRef),
		})
		if err != nil {
			return trouble("change dispute "+string(id), err)
		}
		inserted, err := insertCredits(ctx, queries, row.ID, added)
		if err != nil {
			return err
		}
		kept, err = fromRows(row, append(credits, inserted...))
		return err // BeginFunc commits when there is none
	})
	if err != nil {
		return disputes.Dispute{}, err
	}
	return kept, s.tell(ctx, before, kept)
}

// behind returns the credits in after that weren't there before. A credit is only ever
// added, and at the end. When that isn't so, behind reports false, because this store
// has no way to keep any other change.
func behind(before, after []disputes.StoredCredit) (added []disputes.StoredCredit, ok bool) {
	if len(after) < len(before) || !slices.Equal(after[:len(before)], before) {
		return nil, false
	}
	return after[len(before):], true
}

// insertCredits writes new credits in the transaction of queries. It returns the rows
// that Postgres kept.
func insertCredits(ctx context.Context, queries *db.Queries, id string, added []disputes.StoredCredit) (rows []db.EarlyCredit, err error) {
	for _, c := range added {
		row, err := queries.InsertEarlyCredit(ctx, db.InsertEarlyCreditParams{
			DisputeID: id, ID: string(c.ID), AmountCents: c.AmountMinor, Currency: c.Currency, GivenAt: c.GivenAt,
		})
		if err != nil {
			return nil, trouble("add early credit "+string(c.ID)+" to dispute "+id, err)
		}
		rows = append(rows, row)
	}
	return rows, nil
}

// trouble adds what we were doing to an error of the database. A few of them mean
// that somebody else was in the way, and that it will work in a moment. Callers may
// know that. All others are our own trouble.
func trouble(doing string, err error) error {
	err = fmt.Errorf("%s: %w", doing, err)
	if pg, ok := errors.AsType[*pgconn.PgError](err); ok {
		switch pg.Code {
		case "23505":
			if pg.ConstraintName == "disputes_case_ref_unique" {
				return disputes.ErrCaseExists.Because(err)
			}
		case "55P03", // waited longer than lock_timeout for the row
			"40P01", // two transactions waited for each other, and this one had to go
			"40001": // another transaction changed what this one had read
			return disputes.ErrBusy.Because(err)
		}
	}
	return err
}

// fromRows turns rows into what the rules work with. Everything that comes out of
// the tables goes through Restore, which says no when that isn't a dispute.
func fromRows(r db.Dispute, credits []db.EarlyCredit) (disputes.Dispute, error) {
	s := disputes.Stored{
		ID:            disputes.ID(r.ID),
		MerchantID:    disputes.MerchantID(r.MerchantID),
		PaymentID:     disputes.PaymentID(r.PaymentID),
		CaseRef:       r.CaseRef.String,
		AmountMinor:   r.AmountCents,
		Currency:      r.Currency,
		Reason:        r.Reason,
		Status:        r.Status,
		OpenedAt:      r.OpenedAt,
		CaseAt:        r.CaseOpenedAt.Time, // the zero time when the column is NULL
		RulesFrom:     dayName(r.RulesFrom),
		AnswerBy:      r.AnswerBy.Time,
		EvidenceDueAt: r.EvidenceDueAt,
		Evidence:      r.Evidence.String, // and "" here
		ClosedAt:      r.ClosedAt.Time,
		SecondAt:      r.SecondOpenedAt.Time,
		First:         disputes.PastRound{EvidenceDueAt: r.FirstDueAt.Time, Evidence: r.FirstEvidence.String, ClosedAt: r.FirstClosedAt.Time},
		Version:       r.Version,
	}
	for _, c := range credits {
		s.EarlyCredits = append(s.EarlyCredits, disputes.StoredCredit{ID: disputes.CreditID(c.ID), AmountMinor: c.AmountCents, Currency: c.Currency, GivenAt: c.GivenAt})
	}
	return disputes.Restore(s)
}

// textOrNull says "nothing was sent" the way the table does. In Go that's an empty
// text, and in the table it's NULL.
func textOrNull(s string) pgtype.Text {
	return pgtype.Text{String: s, Valid: s != ""}
}

// timeOrNull does the same for a time: the zero time becomes NULL.
func timeOrNull(t time.Time) pgtype.Timestamptz {
	return pgtype.Timestamptz{Time: t, Valid: !t.IsZero()}
}

// dayOrNull turns the name of an edition, such as 2027-04-01, into the day that the
// table keeps. A name that is no day becomes NULL too, and then the table refuses the
// row, because its two neighbours are there.
func dayOrNull(name string) pgtype.Date {
	day, err := time.Parse(time.DateOnly, name)
	return pgtype.Date{Time: day, Valid: err == nil}
}

func dayName(day pgtype.Date) string {
	if !day.Valid {
		return ""
	}
	return day.Time.Format(time.DateOnly)
}
