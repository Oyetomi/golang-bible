// Strict sends one body with a typo to two servers made from the same contract:
// ours, on the plain interface, and one on the generator's strict interface.
package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"time"

	"meridian/internal/disputes"
	"meridian/internal/disputes/httpapi"
	"meridian/internal/disputes/memstore"
	"meridian/measure/strict/api"
)

// strictServer has the one method that this comparison calls.
type strictServer struct {
	api.StrictServerInterface
	service *disputes.Service
}

func (s strictServer) OpenDispute(ctx context.Context, r api.OpenDisputeRequestObject) (api.OpenDisputeResponseObject, error) {
	d, err := s.service.Open(ctx, disputes.Details{
		MerchantID: r.Body.MerchantID, PaymentID: r.Body.PaymentID, AmountCents: r.Body.AmountCents,
		Currency: r.Body.Currency, Reason: r.Body.Reason,
	})
	if invalid, ok := err.(*disputes.ValidationError); ok {
		no := api.Error{Code: "validation_failed", Message: "some fields are not valid"}
		for _, f := range invalid.Fields {
			no.Fields = append(no.Fields, api.FieldError(f))
		}
		return api.OpenDispute422JSONResponse{ValidationFailedJSONResponse: api.ValidationFailedJSONResponse(no)}, nil
	}
	if err != nil {
		return nil, err
	}
	return api.OpenDispute201JSONResponse{ID: d.ID, AmountCents: d.AmountCents, Status: string(d.Status)}, nil
}

func main() {
	service := disputes.NewService(memstore.New(), time.Now)
	const body = `{"merchant_id":"M-4","payment_id":"P-88","amout_cents":4250,"currency":"USD","reason":"goods_not_received"}`
	fmt.Printf("POST /disputes\n%s\n", body)
	for _, s := range []struct {
		name string
		http.Handler
	}{
		{"plain interface, and our own readJSON", httpapi.New(service)},
		{"strict interface, and its own reading", api.Handler(api.NewStrictHandler(strictServer{service: service}, nil))},
	} {
		res := httptest.NewRecorder()
		s.ServeHTTP(res, httptest.NewRequest("POST", "/disputes", strings.NewReader(body)))
		fmt.Printf("\n%s\n=> %d %s\n%s", s.name, res.Code, http.StatusText(res.Code), res.Body)
	}
}
