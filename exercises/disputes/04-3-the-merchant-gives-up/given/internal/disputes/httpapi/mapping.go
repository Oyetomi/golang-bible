package httpapi

import (
	"meridian/api"
	"meridian/internal/disputes"
)

// This file is the only place where the contract's types and the rules' types
// meet. When one of them changes, the compiler points here.

// detailsFrom gives the rules what a caller sent.
func detailsFrom(in api.NewDispute) disputes.Details {
	return disputes.Details{
		MerchantID:  in.MerchantID,
		PaymentID:   in.PaymentID,
		AmountCents: in.AmountCents,
		Currency:    in.Currency,
		Reason:      in.Reason,
	}
}

// toAPI shows a dispute the way the contract promises it.
func toAPI(d disputes.Dispute) api.Dispute {
	out := api.Dispute{
		ID:            d.ID,
		MerchantID:    d.MerchantID,
		PaymentID:     d.PaymentID,
		AmountCents:   d.AmountCents,
		Currency:      d.Currency,
		Reason:        d.Reason,
		Status:        string(d.Status),
		OpenedAt:      d.OpenedAt,
		EvidenceDueAt: d.EvidenceDueAt,
		Version:       d.Version,
	}
	if d.Evidence != "" {
		out.Evidence = &d.Evidence // without evidence the name is left out
	}
	return out
}

// fieldsToAPI is a plain conversion for as long as both types have the same
// fields. When they no longer do, it stops compiling.
func fieldsToAPI(bad []disputes.FieldError) []api.FieldError {
	out := make([]api.FieldError, len(bad))
	for i, f := range bad {
		out[i] = api.FieldError(f)
	}
	return out
}
