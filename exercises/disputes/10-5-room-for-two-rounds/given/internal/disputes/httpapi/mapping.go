package httpapi

import (
	"meridian/api"
	"meridian/internal/disputes"
)

// This file is the only place where the contract's types and the rules' types
// meet. When one of them changes, the compiler points here.

// detailsFrom hands on what a caller sent. It only says what each text is for.
// Whether that makes a dispute is Open's question.
func detailsFrom(in api.NewDispute) disputes.Details {
	out := disputes.Details{
		MerchantID:  disputes.MerchantID(in.MerchantID),
		PaymentID:   disputes.PaymentID(in.PaymentID),
		AmountMinor: in.AmountCents,
		Currency:    in.Currency,
		Reason:      in.Reason,
	}
	if in.CaseOpenedAt != nil {
		out.CaseAt = *in.CaseOpenedAt
	}
	return out
}

// creditFrom does the same for an early credit.
func creditFrom(in api.NewEarlyCredit) disputes.CreditDetails {
	return disputes.CreditDetails{ID: disputes.CreditID(in.ID), AmountMinor: in.AmountCents, Currency: in.Currency}
}

// toAPI shows a dispute the way the contract promises it to this caller.
func toAPI(caller disputes.Caller, d disputes.Dispute) api.Dispute {
	out := api.Dispute{
		ID:             string(d.ID()),
		MerchantID:     string(d.MerchantID()),
		PaymentID:      string(d.PaymentID()),
		AmountCents:    d.Amount().Minor(),
		Currency:       d.Amount().Currency(),
		Reason:         d.Reason(),
		Status:         d.Status().String(),
		OpenedAt:       d.OpenedAt(),
		EvidenceDueAt:  d.EvidenceDueAt(),
		Version:        d.Version(),
		EvidenceWanted: d.EvidenceWanted(),
		Round:          d.Round(),
	}
	if text := d.Evidence(); text != "" {
		out.Evidence = &text // without evidence the name is left out
	}
	if at, rules := d.CaseAt(), d.RulesFrom(); rules != "" {
		out.CaseOpenedAt, out.RulesFrom = &at, &rules
	}
	if first, over := d.FirstRound(); over {
		out.FirstRound = &api.PastRound{EvidenceDueAt: first.EvidenceDueAt, Evidence: first.Evidence, ClosedAt: first.ClosedAt}
	}
	for _, c := range d.EarlyCredits() {
		credit := api.EarlyCredit{AmountCents: c.Amount().Minor(), GivenAt: c.GivenAt()}
		if caller.Staff { // finance's numbers count up, and would tell a merchant how many we give
			number := string(c.ID())
			credit.ID = &number
		}
		out.EarlyCredits = append(out.EarlyCredits, credit)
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
