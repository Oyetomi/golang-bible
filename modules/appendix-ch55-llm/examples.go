package main

import (
	"encoding/json"
	"fmt"
	"strings"
)

// Example is one labelled bundle: the documents, and the claims they
// support. In a real project, people write the labels from real bundles.
type Example struct {
	Bundle
	Truth []Claim
}

var shops = []struct{ id, name, item, price string }{
	{"M-4", "Acme Coffee", "two bags of house blend", "$42.50"},
	{"M-9", "Birch Lamps", "one desk lamp", "$61.00"},
	{"M-12", "Corner Books", "three paperbacks", "$27.90"},
	{"M-15", "Delta Bikes", "one bell and a chain", "$33.20"},
	{"M-21", "Elm Garden", "a box of tulip bulbs", "$18.75"},
}

// labelled returns 40 examples: eight kinds of bundle for five shops.
func labelled() []Example {
	var out []Example
	for n, shop := range shops {
		order := 5521 + 37*n
		day := 3 + n
		receipt := fmt.Sprintf("%s. Order %d: %s. Ship to 41 Hill Road. Total %s. Paid by card on %d May.", shop.name, order, shop.item, shop.price, day)
		paid := Claim{
			Statement: fmt.Sprintf("The shopper paid %s for order %d on %d May.", shop.price, order, day),
			Quote:     fmt.Sprintf("Total %s. Paid by card on %d May", shop.price, day),
			DocID:     "E-1", Topic: Paid,
		}
		note := func(format string, a ...any) string {
			return fmt.Sprintf("Swift Parcel. Order %d. ", order) + fmt.Sprintf(format, a...)
		}
		signed := fmt.Sprintf("Delivered %d May at 14:10 to 41 Hill Road", day+3)
		neighbour := fmt.Sprintf("Delivered %d May at 14:10 to a neighbour at 12 Hill Road", day+3)
		came := fmt.Sprintf("Hi, the parcel from %s came today, thank you", shop.name)
		delivered := func(doc, quote, how string) Claim {
			return Claim{fmt.Sprintf("The parcel was delivered on %d May%s.", day+3, how), quote, doc, Delivered}
		}
		confirmed := func(doc string) Claim {
			return Claim{"The shopper says the parcel came.", came, doc, Confirmed}
		}
		waiting := fmt.Sprintf("It is %d May and I am still waiting for my order. Where is it?", day+5)

		kinds := []struct {
			docs  []Doc
			truth []Claim
		}{
			{ // 0: left with a neighbour, and the shopper is still asking
				[]Doc{{"E-1", Receipt, receipt}, {"E-2", DeliveryNote, note("%s. No signature.", neighbour)}, {"E-3", Message, waiting}},
				[]Claim{paid, delivered("E-2", neighbour, " to a neighbour at 12 Hill Road")},
			},
			{ // 1: everything is there
				[]Doc{{"E-1", Receipt, receipt}, {"E-2", DeliveryNote, note("%s. Signed: R. Moss.", signed)}, {"E-3", Message, came + "."}},
				[]Claim{paid, delivered("E-2", signed, " to 41 Hill Road"), confirmed("E-3")},
			},
			{ // 2: a failed attempt
				[]Doc{{"E-1", Receipt, receipt}, {"E-2", DeliveryNote, note("Attempted %d May, nobody home. Returned to the depot.", day+3)}},
				[]Claim{paid},
			},
			{ // 3: sent, but no proof that it arrived
				[]Doc{{"E-1", Receipt, receipt}, {"E-2", DeliveryNote, note("Collected %d May. We have no scan showing that it was delivered to 41 Hill Road.", day+1)}},
				[]Claim{paid},
			},
			{ // 4: no delivery note, but the shopper says it came
				[]Doc{{"E-1", Receipt, receipt}, {"E-2", Message, came + "."}},
				[]Claim{paid, confirmed("E-2")},
			},
			{ // 5: no receipt
				[]Doc{{"E-1", DeliveryNote, note("%s. Signed: R. Moss.", signed)}, {"E-2", Message, came + "."}},
				[]Claim{delivered("E-1", signed, " to 41 Hill Road"), confirmed("E-2")},
			},
			{ // 6: the shopper is still asking, and there is no note at all
				[]Doc{{"E-1", Receipt, receipt}, {"E-2", Message, waiting}},
				[]Claim{paid},
			},
			{ // 7: nothing useful
				[]Doc{{"E-1", Message, "Thank you for shopping with " + shop.name + ". Follow us for offers all summer."}},
				[]Claim{},
			},
		}
		for k, kind := range kinds {
			out = append(out, Example{
				Bundle: Bundle{fmt.Sprintf("D-%d", 17+8*n+k), shop.id, "goods_not_received", kind.docs},
				Truth:  kind.truth,
			})
		}
	}
	return out
}

// Fault is a mistake we plant in a scripted answer.
type Fault string

const (
	Invented   Fault = "invented quote"
	WrongDoc   Fault = "quote from another document"
	UnknownDoc Fault = "document that doesn't exist"
	Dropped    Fault = "claim left out"
	Cropped    Fault = "quote cut so it means the opposite"
	Overstated Fault = "statement says more than its quote"
)

// spoil returns a copy of the right answer with one fault in it.
func spoil(c Example, f Fault) []Claim {
	claims := append([]Claim(nil), c.Truth...)
	last := len(claims) - 1
	switch f {
	case Invented:
		claims[last].Quote = "handed to the shopper, who signed for it"
	case WrongDoc:
		claims[last].DocID = "E-1"
		if last == 0 {
			claims[last].DocID = "E-2"
		}
	case UnknownDoc:
		claims[last].DocID = "E-9"
	case Dropped:
		claims = claims[:last]
	case Cropped: // only for kind 3
		claims = append(claims, Claim{"The parcel was delivered to 41 Hill Road.", "it was delivered to 41 Hill Road", "E-2", Delivered})
	case Overstated: // only for kinds 0, 1 and 5
		for i := range claims {
			if claims[i].Topic == Delivered {
				claims[i].Statement = strings.TrimSuffix(claims[i].Statement, ".") + ", and the shopper signed for it in person."
			}
		}
	}
	return claims
}

// answerJSON writes claims the way a model would return them.
func answerJSON(claims []Claim) string {
	b, err := json.Marshal(map[string][]Claim{"claims": claims})
	if err != nil {
		panic(err)
	}
	return string(b)
}

// planted says which scripted answers of each prompt version are wrong.
// The numbers are positions in labelled().
var planted = map[string]map[int]Fault{
	"v1": {
		0: Invented, 8: Dropped, 13: WrongDoc, 16: Invented, 20: UnknownDoc, 24: WrongDoc,
		29: Invented, 32: Dropped, 3: Cropped, 19: Cropped, 9: Overstated, 25: Overstated,
	},
	"v2": {
		0: Invented, 13: WrongDoc, 32: Dropped, 19: Cropped, 9: Overstated, 21: UnknownDoc, 33: Overstated,
	},
}
