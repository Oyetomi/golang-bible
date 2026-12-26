package httpapi_test

import (
	"strings"
	"testing"
	"time"
)

func TestSecondRoundCall(t *testing.T) {
	const (
		path   = "/disputes/D-1/second-round"
		second = `{"opened_at": "2027-04-02T09:00:00Z"}`
	)
	// decided returns a desk on 2 April. D-1 was won on 24 March.
	decided := func(t *testing.T) *desk {
		t.Helper()
		d := newDesk()
		call(d, "POST", "/disputes", newDispute)
		call(d, "POST", "/disputes/D-1/evidence", evidence)
		d.now = time.Date(2027, time.March, 24, 10, 0, 0, 0, time.UTC)
		call(d, "POST", "/disputes/D-1/outcome", `{"outcome": "won"}`).want(t, 200, map[string]any{"round": 1.0})
		d.now = time.Date(2027, time.April, 2, 9, 5, 0, 0, time.UTC)
		return d
	}

	t.Run("the merchant has to answer again, and sees what the first round came to", func(t *testing.T) {
		d := decided(t)
		call(d, "POST", path, second).want(t, 200, map[string]any{"status": "needs_evidence", "round": 2.0, "evidence_due_at": "2027-04-09T09:00:00Z", "version": 4.0})
		got := callWith(d, bearer(acmeToken), "GET", "/disputes/D-1", "")
		first, _ := got.json["first_round"].(map[string]any)
		if first["evidence"] != delivered || first["evidence_due_at"] != "2027-03-08T09:00:00Z" || first["closed_at"] != "2027-03-24T10:00:00Z" {
			t.Errorf("%v\nwant a first_round with the evidence from March, due 2027-03-08T09:00:00Z and closed 2027-03-24T10:00:00Z", got)
		}
		if _, there := got.json["evidence"]; there {
			t.Errorf("%v\nwant no evidence at the top, because the second round has none yet", got)
		}
	})
	t.Run("the same request again changes nothing, and gets the dispute as it is by then", func(t *testing.T) {
		d := decided(t)
		call(d, "POST", path, second)
		call(d, "POST", path, second).want(t, 200, map[string]any{"status": "needs_evidence", "round": 2.0, "version": 4.0})
		call(d, "POST", "/disputes/D-1/evidence", evidence)
		call(d, "POST", path, second).want(t, 200, map[string]any{"status": "evidence_sent", "round": 2.0, "version": 5.0})
	})
	t.Run("a second round that the rules don't have gets 409 and a code", func(t *testing.T) {
		d := decided(t)
		call(d, "POST", "/disputes", newDispute)
		call(d, "POST", "/disputes/D-2/second-round", second).wantRefusal(t, 409, "not_won")
		call(d, "POST", path, second)
		call(d, "POST", "/disputes/D-1/evidence", evidence)
		call(d, "POST", "/disputes/D-1/outcome", `{"outcome": "won"}`)
		call(d, "POST", path, `{"opened_at": "2027-04-02T09:04:00Z"}`).wantRefusal(t, 409, "no_further_round")
	})
	t.Run("a request that can't be right names its field", func(t *testing.T) {
		d := decided(t)
		for _, body := range []string{`{}`, `{"opened_at": "2027-05-02T09:00:00Z"}`, `{"opened_at": "2026-04-02T09:00:00Z"}`} {
			call(d, "POST", path, body).wantRefusal(t, 422, "validation_failed", "opened_at")
		}
		call(d, "POST", path, `{"opened_at": "2 April"}`).wantRefusal(t, 400, "bad_json")
	})
	t.Run("a merchant can't open a round, and a dispute that nobody has gets 404", func(t *testing.T) {
		d := decided(t)
		callWith(d, bearer(acmeToken), "POST", path, second).wantRefusal(t, 403, "not_allowed")
		call(d, "POST", "/disputes/D-99/second-round", second).wantRefusal(t, 404, "not_found")
	})
	t.Run("staff can name the day of the case, and the days count from it", func(t *testing.T) {
		d := decided(t)
		body := strings.Replace(newDispute, "}", `, "case_opened_at": "2027-03-31T15:00:00Z"}`, 1)
		call(d, "POST", "/disputes", body).want(t, 201, map[string]any{
			"opened_at": "2027-04-02T09:05:00Z", "case_opened_at": "2027-03-31T15:00:00Z", "rules_from": "2026-01-01", "evidence_due_at": "2027-04-07T15:00:00Z",
		})
	})
	t.Run("a reason that the card network doesn't have names its field", func(t *testing.T) {
		call(newDesk(), "POST", "/disputes", strings.Replace(newDispute, "goods_not_received", "changed_my_mind", 1)).wantRefusal(t, 422, "validation_failed", "reason")
	})
}
