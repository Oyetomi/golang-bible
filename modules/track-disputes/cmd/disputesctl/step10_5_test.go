package main

import (
	"testing"
	"time"
)

func TestSecondRoundCommand(t *testing.T) {
	ago := func(d time.Duration) string { return time.Now().Add(-d).UTC().Format(time.RFC3339) }
	t.Run("second-round prints the dispute with its new due moment, and says that it's the second one", func(t *testing.T) {
		url, first, second := service(t), ago(48*time.Hour), ago(24*time.Hour)
		do(t, url, "open", "M-4", "P-88", "4250", "USD", "goods_not_received", first).prints(t, "D-1", "needs_evidence", "version 1")
		do(t, url, "evidence", "D-1", "courier record")
		do(t, url, "outcome", "D-1", "won")
		do(t, url, "second-round", "D-1", second).prints(t, "D-1", "needs_evidence", "version 4", "round 2", "the first one was won on")
		do(t, url, "second-round", "D-1", second).prints(t, "version 4")
	})
	t.Run("a time that can't be read is an error before anything is sent", func(t *testing.T) {
		url := service(t)
		do(t, url, "second-round", "D-1", "2 April").fails(t, "2027-04-02T09:00:00Z")
		do(t, url, "open", "M-4", "P-88", "4250", "USD", "goods_not_received", "1 March").fails(t, "2027-04-02T09:00:00Z")
	})
	t.Run("a refusal says why, in the service's words", func(t *testing.T) {
		url := service(t)
		do(t, url, "open", "M-4", "P-88", "4250", "USD", "goods_not_received")
		do(t, url, "second-round", "D-1", ago(time.Minute)).fails(t, "only a dispute that was won can get a second round")
	})
}
