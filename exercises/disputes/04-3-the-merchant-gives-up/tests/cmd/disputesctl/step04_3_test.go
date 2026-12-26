package main

import "testing"

func TestAcceptCommand(t *testing.T) {
	t.Run("accept prints the dispute that is over, and a second accept says why not", func(t *testing.T) {
		url := service(t)
		do(t, url, "open", "M-4", "P-88", "4250", "USD", "goods_not_received")
		do(t, url, "accept", "D-1").prints(t, "D-1", "accepted")
		do(t, url, "accept", "D-1").fails(t, "the merchant has already given up this dispute")
	})
}
