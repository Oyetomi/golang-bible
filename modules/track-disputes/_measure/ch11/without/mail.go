package main

import (
	"fmt"
	"log"
)

var claims = map[string]string{
	"31": "the goods never came",
	"33": "the goods never came",
	"35": "the goods weren't as described",
	"52": "you charged them twice",
}

// mail is what we write to the merchant.
func mail(n Notice) string {
	switch n.St {
	case "CHARGEBACK":
		amount, err := n.amount()
		if err != nil {
			log.Fatal(err)
		}
		return fmt.Sprintf("a cardholder says that %s (%s)", claims[n.RsnCd], amount)
	case "REBUTTED":
		return "your evidence has arrived"
	case "CLOSED":
		switch n.Decision {
		case "ACQ":
			return "you won"
		case "ISS":
			return "you lost"
		case "WDR":
			return "the cardholder has withdrawn"
		}
	}
	return "nothing"
}
