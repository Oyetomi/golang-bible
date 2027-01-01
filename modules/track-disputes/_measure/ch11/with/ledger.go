package main

import (
	"fmt"

	"meridian/internal/network"
)

// book says what moves in the merchant's account.
func book(news network.News) string {
	switch n := news.(type) {
	case network.Opened:
		return fmt.Sprintf("%s: hold %s %s of %s", n.Case, money(n.Amount.Minor()), n.Amount.Currency(), n.MerchantID)
	case network.Decided:
		if !n.Won {
			return n.Case + ": take the hold"
		}
		return n.Case + ": release the hold"
	case network.Withdrawn:
		return n.Case + ": release the hold"
	}
	return "nothing"
}

func money(cents int64) string { return fmt.Sprintf("%d.%02d", cents/100, cents%100) }
