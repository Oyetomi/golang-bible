package main

import (
	"fmt"

	"meridian/internal/network"
)

var claims = map[string]string{
	"goods_not_received": "the goods never came",
	"not_as_described":   "the goods weren't as described",
	"duplicate":          "you charged them twice",
}

// mail is what we write to the merchant.
func mail(news network.News) string {
	switch n := news.(type) {
	case network.Opened:
		return fmt.Sprintf("a cardholder says that %s (%s %s)", claims[n.Reason], money(n.Amount.Minor()), n.Amount.Currency())
	case network.Confirmed:
		return "your evidence has arrived"
	case network.Decided:
		if n.Won {
			return "you won"
		}
		return "you lost"
	case network.Withdrawn:
		return "the cardholder has withdrawn"
	}
	return "nothing"
}
