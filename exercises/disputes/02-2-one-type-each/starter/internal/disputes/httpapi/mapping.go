package httpapi

import (
	"meridian/api"
	"meridian/internal/disputes"
)

// This file is the only place where the contract's types and the rules' types
// meet. When one of them changes, the compiler points here.

// detailsFrom gives the rules what a caller sent.
func detailsFrom(in api.NewDispute) disputes.Details {
	return disputes.Details{} // TODO
}

// toAPI shows a dispute the way the contract promises it.
func toAPI(d disputes.Dispute) api.Dispute {
	return api.Dispute{} // TODO
}

func fieldsToAPI(bad []disputes.FieldError) []api.FieldError {
	return nil // TODO
}
