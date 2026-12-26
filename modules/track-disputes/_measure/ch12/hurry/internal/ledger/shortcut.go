package ledger

import (
	"context"

	"github.com/jackc/pgx/v5"

	"meridian/internal/common"
	"meridian/internal/disputes"
)

// HoldFor holds the money of a dispute. It takes the whole dispute, because the caller
// has it anyway.
func HoldFor(ctx context.Context, tx pgx.Tx, d disputes.Dispute) error {
	return Hold(ctx, tx, Round{Dispute: string(d.ID()), Number: d.Round(), Merchant: string(d.MerchantID())}, d.Amount())
}

// GiveHalf gives half of the disputed amount early.
func GiveHalf(ctx context.Context, tx pgx.Tx, d disputes.Dispute, number string) error {
	half, err := common.Half(d.Amount())
	if err != nil {
		return err
	}
	return EarlyCredit(ctx, tx, Round{Dispute: string(d.ID()), Number: d.Round(), Merchant: string(d.MerchantID())}, number, half)
}
