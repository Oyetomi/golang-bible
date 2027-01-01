package main

import (
	"context"

	"github.com/jackc/pgx/v5"

	"meridian/internal/disputes"
	"meridian/internal/ledger"
)

// book writes into the ledger what a change of a dispute means for the money. It's a hook
// of the store, so the dispute and its money are kept together, or neither is.
//
// The disputes know nothing about the books, and the books nothing about disputes. Only
// this function knows both.
func book(ctx context.Context, tx pgx.Tx, before, after disputes.Dispute) error {
	round := ledger.Round{Dispute: string(after.ID()), Number: after.Round(), Merchant: string(after.MerchantID())}
	// Every change says this again, and a repeat books nothing. So a dispute from before
	// there was a ledger gets its hold with its next change.
	if err := ledger.Hold(ctx, tx, round, after.Amount()); err != nil {
		return err
	}
	for _, c := range after.EarlyCredits()[len(before.EarlyCredits()):] {
		if err := ledger.EarlyCredit(ctx, tx, round, string(c.ID()), c.Amount()); err != nil {
			return err
		}
	}
	switch after.Status() {
	case disputes.Won:
		return ledger.Release(ctx, tx, round)
	case disputes.Lost, disputes.Accepted, disputes.Expired:
		return ledger.Lose(ctx, tx, round, after.Status().String())
	}
	return nil
}
