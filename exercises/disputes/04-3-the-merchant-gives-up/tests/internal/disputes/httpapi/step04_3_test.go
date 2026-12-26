package httpapi_test

import "testing"

func TestAcceptCall(t *testing.T) {
	t.Run("POST /disputes/{id}/accept answers 200 with the dispute, and then nothing else can happen to it", func(t *testing.T) {
		d := newDesk()
		call(d, "POST", "/disputes", newDispute)
		ended := map[string]any{"id": "D-1", "status": "accepted", "evidence": nil, "version": 2.0}
		call(d, "POST", "/disputes/D-1/accept", "").want(t, 200, ended)
		call(d, "POST", "/disputes/D-1/evidence", evidence).wantRefusal(t, 409, "already_accepted")
		call(d, "POST", "/disputes/D-1/accept", "").wantRefusal(t, 409, "already_accepted")
		call(d, "GET", "/disputes/D-1", "").want(t, 200, ended)
	})
	t.Run("giving up after evidence gets 409, and the evidence stays", func(t *testing.T) {
		d := newDesk()
		call(d, "POST", "/disputes", newDispute)
		call(d, "POST", "/disputes/D-1/evidence", evidence)
		call(d, "POST", "/disputes/D-1/accept", "").wantRefusal(t, 409, "already_sent")
		call(d, "GET", "/disputes/D-1", "").want(t, 200, map[string]any{"status": "evidence_sent", "evidence": delivered})
	})
	t.Run("giving up a dispute that nobody has gets 404", func(t *testing.T) {
		call(newDesk(), "POST", "/disputes/D-99/accept", "").wantRefusal(t, 404, "not_found")
	})
}
