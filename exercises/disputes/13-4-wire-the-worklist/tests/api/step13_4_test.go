package api_test

import (
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"meridian/internal/disputes"
	"meridian/internal/disputes/httpapi"
	"meridian/internal/disputes/memstore"
)

func TestWorklistContract(t *testing.T) {
	contract := readContract(t)
	now := time.Date(2027, time.March, 1, 9, 0, 0, 0, time.UTC)
	staff, staffEntry := httpapi.NewToken("staff")
	tokens, err := httpapi.ParseTokens(staffEntry)
	if err != nil {
		t.Fatal(err)
	}
	svc := disputes.NewService(memstore.New(), func() time.Time { return now })
	h := httpapi.New(svc, tokens, slog.New(slog.DiscardHandler))

	// Open one dispute so the 200 worklist response includes a real WorklistItem.
	reqOpen := httptest.NewRequest(http.MethodPost, "/disputes", strings.NewReader(`{"merchant_id":"M-4","payment_id":"P-88","amount_cents":4250,"currency":"USD","reason":"goods_not_received"}`))
	reqOpen.Header.Set("Authorization", "Bearer "+staff)
	h.ServeHTTP(httptest.NewRecorder(), reqOpen)

	check := func(name, target, tok string, wantStatus int) {
		t.Helper()
		res := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, target, nil)
		if tok != "" {
			req.Header.Set("Authorization", "Bearer "+tok)
		}
		h.ServeHTTP(res, req)
		if res.Code != wantStatus {
			t.Fatalf("%s (%s): status %d (%s); want %d", name, target, res.Code, res.Body.String(), wantStatus)
		}
		answer := contract.at("paths", "/disputes", "get", "responses", fmt.Sprint(res.Code))
		if answer.value == nil {
			t.Fatalf("contract has no %d response for GET /disputes", res.Code)
		}
		schema := answer.at("content", "application/json", "schema")
		for _, p := range schema.problems(decode(t, res.Body.Bytes()), "the answer", true) {
			t.Errorf("%s: %s", name, p)
		}
	}

	check("open worklist", "/disputes", staff, 200)
	check("bad query parameter", "/disputes?limit=abc", staff, 400)
	check("unauthenticated", "/disputes", "", 401)
	check("invalid status", "/disputes?status=flying", staff, 422)
}
