package httpapi

import (
	"net/http"

	"meridian/api"
	"meridian/internal/disputes"
)

// ListDisputes serves GET /disputes from the worklist query handler.
func (s server) ListDisputes(w http.ResponseWriter, r *http.Request, params api.ListDisputesParams) {
	caller, err := s.tokens.caller(r)
	if err != nil {
		s.refuse(w, r, err)
		return
	}
	q := disputes.GetWorklistQuery{Caller: caller}
	if params.MerchantID != nil {
		q.MerchantID = disputes.MerchantID(*params.MerchantID)
	}
	if params.Status != nil {
		q.Status = *params.Status
	}
	if params.Sort != nil {
		q.Sort = *params.Sort
	}
	if params.Limit != nil {
		q.Limit = *params.Limit
	}
	if params.Cursor != nil {
		q.Cursor = *params.Cursor
	}
	page, err := s.app.Worklist.Handle(r.Context(), q)
	if err != nil {
		s.refuse(w, r, err)
		return
	}
	out := api.WorklistPage{Items: make([]api.WorklistItem, len(page.Items))}
	for i, it := range page.Items {
		out.Items[i] = worklistItemToAPI(it)
	}
	if page.NextCursor != "" {
		next := page.NextCursor
		out.NextCursor = &next
	}
	writeJSON(w, http.StatusOK, out)
}

func worklistItemToAPI(it disputes.WorklistItem) api.WorklistItem {
	return api.WorklistItem{
		ID:               string(it.ID),
		MerchantID:       string(it.MerchantID),
		PaymentID:        string(it.PaymentID),
		AmountCents:      it.Amount.Minor(),
		Currency:         it.Amount.Currency(),
		Reason:           it.Reason,
		Status:           it.Status.String(),
		OpenedAt:         it.OpenedAt,
		EvidenceDueAt:    it.EvidenceDueAt,
		Round:            it.Round,
		EarlyCreditCount: it.EarlyCreditCount,
		EarlyCreditCents: it.EarlyCreditMinor,
		Version:          it.Version,
	}
}
