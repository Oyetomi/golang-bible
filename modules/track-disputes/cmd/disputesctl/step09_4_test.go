package main

import (
	"strings"
	"testing"
)

func TestCreditCommand(t *testing.T) {
	open := func(t *testing.T) (url string) {
		t.Helper()
		url = service(t)
		do(t, url, "open", "M-4", "P-88", "4250", "USD", "goods_not_received")
		return url
	}
	t.Run("credit prints the dispute, its version, and a line for each early credit", func(t *testing.T) {
		url := open(t)
		do(t, url, "credit", "D-1", "F-301", "2000", "USD").prints(t, "D-1", "version 2", "early credit F-301  20.00 USD")
		do(t, url, "credit", "D-1", "F-302", "1000", "USD", "2").prints(t, "version 3", "F-301", "early credit F-302  10.00 USD")
	})
	t.Run("the same command again prints the same, and gives nothing twice", func(t *testing.T) {
		url := open(t)
		do(t, url, "credit", "D-1", "F-301", "2000", "USD", "1")
		again := do(t, url, "credit", "D-1", "F-301", "2000", "USD", "1")
		again.prints(t, "version 2", "early credit F-301  20.00 USD")
		if n := strings.Count(again.printed, "early credit"); n != 1 {
			t.Errorf("the second time, there are %d early credits; want 1", n)
		}
	})
	t.Run("a refusal says why, in the service's words", func(t *testing.T) {
		url := open(t)
		do(t, url, "credit", "D-1", "F-301", "4251", "USD").fails(t, "early credits can't add up to more than the disputed amount")
		do(t, url, "credit", "D-1", "F-301", "2000", "USD", "7").fails(t, "changed since you looked at it")
		do(t, url, "credit", "D-1", "F-301", "20.00", "USD").fails(t, "whole cents")
		do(t, url, "credit", "D-1", "F-301", "2000", "USD", "v2").fails(t, "the version has to be a number")
	})
}
