package main

import "testing"

func TestOutcomeCommand(t *testing.T) {
	open := func(t *testing.T, currency string) (url string) {
		t.Helper()
		url = service(t)
		do(t, url, "open", "M-4", "P-88", "4250", currency, "goods_not_received")
		return url
	}
	t.Run("outcome prints the dispute that is over", func(t *testing.T) {
		url := open(t, "USD")
		do(t, url, "evidence", "D-1", "courier record")
		do(t, url, "outcome", "D-1", "won").prints(t, "D-1", "won", "42.50 USD")
	})
	t.Run("a refusal says why, in the service's words", func(t *testing.T) {
		url := open(t, "USD")
		do(t, url, "outcome", "D-1", "won").fails(t, "the merchant has not sent evidence")
		do(t, url, "outcome", "D-1", "wno").fails(t, "outcome must be won or lost")
	})
	t.Run("4250 yen are printed as 4250 yen", func(t *testing.T) {
		url := open(t, "JPY")
		do(t, url, "show", "D-1").prints(t, "4250 JPY")
	})
}
