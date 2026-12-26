package httpapi_test

import (
	"strings"
	"testing"
)

func TestEarlyCreditCall(t *testing.T) {
	const (
		f301   = `{"id": "F-301", "amount_cents": 2000, "currency": "USD"}`
		credit = "/disputes/D-1/early-credits"
	)
	start := func(t *testing.T) *desk {
		t.Helper()
		d := newDesk()
		call(d, "POST", "/disputes", newDispute)
		return d
	}
	// credits returns the list in an answer, one map for each credit.
	credits := func(t *testing.T, a answer) (list []map[string]any) {
		t.Helper()
		items, _ := a.json["early_credits"].([]any)
		for _, item := range items {
			list = append(list, item.(map[string]any))
		}
		return list
	}

	t.Run("staff give an early credit, and the answer is the dispute with it", func(t *testing.T) {
		d := start(t)
		got := call(d, "POST", credit, f301)
		got.want(t, 200, map[string]any{"id": "D-1", "status": "needs_evidence", "version": 2.0})
		if list := credits(t, got); len(list) != 1 || list[0]["id"] != "F-301" || list[0]["amount_cents"] != 2000.0 || list[0]["given_at"] != "2027-03-01T09:00:00Z" {
			t.Errorf("%v\nwant one early credit with the id F-301, 2000 cents and the time 2027-03-01T09:00:00Z", got)
		}
	})
	t.Run("the merchant sees what it got and when, and not finance's number", func(t *testing.T) {
		d := start(t)
		call(d, "POST", credit, f301)
		got := callWith(d, bearer(acmeToken), "GET", "/disputes/D-1", "")
		list := credits(t, got)
		if len(list) != 1 || list[0]["amount_cents"] != 2000.0 || list[0]["given_at"] == nil {
			t.Fatalf("%v\nwant one early credit with 2000 cents and a time", got)
		}
		if strings.Contains(got.raw, "F-301") {
			t.Errorf("%v\nwant no F-301 in there; finance's numbers count up, and a merchant could tell from two of them how many credits we give", got)
		}
	})
	t.Run("a merchant can't give itself a credit", func(t *testing.T) {
		d := start(t)
		callWith(d, bearer(acmeToken), "POST", credit, f301).wantRefusal(t, 403, "not_allowed")
	})
	t.Run("the rule for all credits together, the currency and the end of the dispute each have a code", func(t *testing.T) {
		d := start(t)
		call(d, "POST", credit, f301)
		call(d, "POST", credit, `{"id": "F-302", "amount_cents": 3000, "currency": "USD"}`).wantRefusal(t, 409, "too_much")
		call(d, "POST", credit, `{"id": "F-302", "amount_cents": 1000, "currency": "EUR"}`).wantRefusal(t, 409, "other_currency")
		call(d, "POST", "/disputes/D-1/accept", "")
		call(d, "POST", credit, `{"id": "F-302", "amount_cents": 1000, "currency": "USD"}`).wantRefusal(t, 409, "already_accepted")
	})
	t.Run("a request that can't be right names its fields", func(t *testing.T) {
		d := start(t)
		call(d, "POST", credit, `{"id": " ", "amount_cents": 0, "currency": "usd"}`).wantRefusal(t, 422, "validation_failed", "id", "amount_cents", "currency")
		call(d, "POST", credit, `{"id": "F-301", "amount_cents": 20.5, "currency": "USD"}`).wantRefusal(t, 400, "bad_json")
	})
	t.Run("a version that is out of date has a code of its own", func(t *testing.T) {
		d := start(t)
		call(d, "POST", credit, f301)
		call(d, "POST", credit, `{"id": "F-302", "amount_cents": 1000, "currency": "USD", "seen_version": 1}`).wantRefusal(t, 409, "outdated")
	})
	t.Run("a dispute that nobody has gets 404", func(t *testing.T) {
		call(newDesk(), "POST", "/disputes/D-99/early-credits", f301).wantRefusal(t, 404, "not_found")
	})
}
