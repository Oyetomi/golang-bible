package httpapi_test

import "testing"

func TestOutcomeCall(t *testing.T) {
	const won, lost = `{"outcome": "won"}`, `{"outcome": "lost"}`
	answered := func(t *testing.T) *desk {
		t.Helper()
		d := newDesk()
		call(d, "POST", "/disputes", newDispute)
		call(d, "POST", "/disputes/D-1/evidence", evidence)
		return d
	}
	t.Run("staff record that a dispute was won or lost, and it keeps its evidence", func(t *testing.T) {
		for body, status := range map[string]string{won: "won", lost: "lost"} {
			d := answered(t)
			ended := map[string]any{"id": "D-1", "status": status, "evidence": delivered, "version": 3.0}
			call(d, "POST", "/disputes/D-1/outcome", body).want(t, 200, ended)
			call(d, "GET", "/disputes/D-1", "").want(t, 200, ended)
		}
	})
	t.Run("after an outcome nothing else happens, and each refusal has the new code", func(t *testing.T) {
		d := answered(t)
		call(d, "POST", "/disputes/D-1/outcome", won)
		call(d, "POST", "/disputes/D-1/outcome", lost).wantRefusal(t, 409, "already_decided")
		call(d, "POST", "/disputes/D-1/evidence", evidence).wantRefusal(t, 409, "already_decided")
		call(d, "POST", "/disputes/D-1/accept", "").wantRefusal(t, 409, "already_decided")
	})
	t.Run("without evidence there is no outcome yet", func(t *testing.T) {
		d := newDesk()
		call(d, "POST", "/disputes", newDispute)
		call(d, "POST", "/disputes/D-1/outcome", won).wantRefusal(t, 409, "no_evidence")
	})
	t.Run("an outcome is won or lost, and nothing else", func(t *testing.T) {
		d := answered(t)
		for _, body := range []string{`{"outcome": "accepted"}`, `{"outcome": "Won"}`, `{"outcome": ""}`, `{}`} {
			call(d, "POST", "/disputes/D-1/outcome", body).wantRefusal(t, 422, "validation_failed", "outcome")
		}
		call(d, "GET", "/disputes/D-1", "").want(t, 200, map[string]any{"status": "evidence_sent", "version": 2.0})
	})
	t.Run("a merchant can't decide a dispute, not even its own", func(t *testing.T) {
		d := answered(t)
		callWith(d, bearer(acmeToken), "POST", "/disputes/D-1/outcome", won).wantRefusal(t, 403, "not_allowed")
		call(d, "GET", "/disputes/D-1", "").want(t, 200, map[string]any{"status": "evidence_sent"})
	})
	t.Run("a dispute that nobody has gets 404", func(t *testing.T) {
		call(newDesk(), "POST", "/disputes/D-99/outcome", won).wantRefusal(t, 404, "not_found")
	})
}
