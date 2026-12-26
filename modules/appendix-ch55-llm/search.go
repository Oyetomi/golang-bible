package main

import (
	"cmp"
	"math"
	"slices"
	"strings"
)

// Passage is one paragraph of the staff guide. The guide, the questions
// and the word table below were written by hand for this chapter.
type Passage struct{ ID, Text string }

var guide = []Passage{
	{"G-01", "Code K-31 means the goods never reached the shopper. Send a delivery record with the full address."},
	{"G-02", "Code K-33 means the item was damaged or not as described. Send photos and the product page."},
	{"G-03", "Code K-37 covers a cancelled order. Send the cancellation terms the shopper agreed to."},
	{"G-04", "Code K-10 means the cardholder says a stranger made the payment online."},
	{"G-05", "Code K-26 is for a duplicate charge. Send two receipts that show two different orders."},
	{"G-06", "A courier scan at the depot is not proof of delivery. The scan must be at the door."},
	{"G-07", "If a neighbour took the parcel in, say so. Add the house number and the time."},
	{"G-08", "A signature helps most when the name matches the name on the order."},
	{"G-09", "Merchants have seven days to send evidence. Late evidence is not read."},
	{"G-10", "Partial refunds: subtract money already returned before you defend the rest."},
	{"G-11", "For downloads, send the login time and the network address used to open the file."},
	{"G-12", "A subscription dispute needs the date the shopper cancelled and the date of the next charge."},
	{"G-13", "Screenshots must show the whole page, with the date."},
	{"G-14", "Evidence in another language needs a translation next to it."},
	{"G-15", "If the shopper wrote to say that the goods arrived, that message is strong evidence."},
	{"G-16", "Mask card numbers. Leave only the last four digits."},
	{"G-17", "Accept the loss when the receipt and the claimed amount don't match and the merchant can't explain it."},
	{"G-18", "Collection in store: send the pickup log with the shopper's name and signature."},
	{"G-19", "Form MD-7 records why a dispute was accepted without a defence."},
	{"G-20", "Form MD-9 asks a merchant for a clearer copy of a document."},
	{"G-21", "Large orders above $1,000 need a second reader before the evidence is sent."},
	{"G-22", "Gift orders go to a different address from the billing address. Explain this in the first line."},
	{"G-23", "Travel bookings: send the check-in record and the no-show terms."},
	{"G-24", "When a parcel is lost by the courier, the merchant refunds the shopper and claims from the courier."},
}

// Question is a search with the passages that a person marked as useful.
type Question struct {
	Text   string
	Useful []string
}

var questions = []Question{
	{"what do I send for K-31", []string{"G-01"}},
	{"which form is MD-9", []string{"G-20"}},
	{"code K-26 evidence", []string{"G-05"}},
	{"is K-10 the stranger one", []string{"G-04"}},
	{"package never turned up", []string{"G-01", "G-24"}},
	{"next door accepted the box", []string{"G-07"}},
	{"buyer told us it came", []string{"G-15"}},
	{"item broken when opened", []string{"G-02"}},
	{"how long until the deadline", []string{"G-09"}},
	{"customer was billed twice", []string{"G-05"}},
	{"does a depot scan prove delivery", []string{"G-06"}},
	{"picked up in the shop, who signed", []string{"G-18", "G-08"}},
}

// meanings stands in for an embedding model. Each row is one direction in
// the vector, and words in the same row count as the same thing. A real
// model learns this from text, with hundreds of directions or more.
var meanings = [][]string{
	{"parcel", "package", "box", "goods", "item", "order", "orders"},
	{"delivered", "delivery", "arrived", "came", "reached", "turned"},
	{"never", "lost", "missing"},
	{"neighbour", "door", "house", "stranger"},
	{"shopper", "buyer", "customer", "cardholder"},
	{"damaged", "broken", "described"},
	{"days", "late", "deadline", "long", "time", "date"},
	{"duplicate", "twice", "two", "second"},
	{"charge", "billed", "payment", "paid"},
	{"signature", "signed", "name"},
	{"store", "shop", "pickup", "picked", "collection"},
	{"message", "wrote", "told", "say", "says"},
	{"proof", "prove", "evidence", "show", "record"},
	{"refund", "refunds", "returned", "money"},
	{"cancelled", "cancellation", "subscription"},
	{"accept", "accepted", "took", "loss"},
}

func words(s string) []string {
	return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '.' || r == '-')
	})
}

func clean(s string) []string {
	out := words(s)
	for i := range out {
		out[i] = strings.Trim(out[i], ".-")
	}
	return slices.DeleteFunc(out, func(w string) bool { return w == "" || common[w] })
}

var common = map[string]bool{"a": true, "an": true, "the": true, "is": true, "it": true, "to": true, "of": true, "in": true, "and": true, "or": true, "for": true, "that": true, "was": true, "what": true, "do": true, "i": true, "us": true, "not": true, "when": true, "which": true, "how": true, "who": true, "does": true, "one": true, "at": true, "on": true, "with": true, "by": true, "if": true, "be": true}

// rarity is the usual BM25 weight: a word found in few passages counts
// for more.
func rarity(word string) float64 {
	n := 0
	for _, p := range guide {
		if slices.Contains(clean(p.Text), word) {
			n++
		}
	}
	return math.Log(1 + (float64(len(guide)-n)+0.5)/(float64(n)+0.5))
}

// byKeyword ranks passages with BM25, with the usual k1=1.2 and b=0.75.
func byKeyword(q string) []string {
	total := 0
	for _, p := range guide {
		total += len(clean(p.Text))
	}
	mean := float64(total) / float64(len(guide))
	return rank(func(p Passage) float64 {
		text, score := clean(p.Text), 0.0
		for _, w := range clean(q) {
			tf := 0.0
			for _, t := range text {
				if t == w {
					tf++
				}
			}
			score += rarity(w) * tf * 2.2 / (tf + 1.2*(0.25+0.75*float64(len(text))/mean))
		}
		return score
	})
}

func vector(s string) []float64 {
	v, sum := make([]float64, len(meanings)), 0.0
	for _, w := range clean(s) {
		for i, row := range meanings {
			if slices.Contains(row, w) {
				v[i]++
			}
		}
	}
	for _, x := range v {
		sum += x * x
	}
	if sum > 0 {
		for i := range v {
			v[i] /= math.Sqrt(sum)
		}
	}
	return v
}

// byVector ranks passages by the cosine between two meaning vectors.
func byVector(q string) []string {
	want := vector(q)
	return rank(func(p Passage) float64 {
		dot := 0.0
		for i, x := range vector(p.Text) {
			dot += x * want[i]
		}
		return dot
	})
}

// rank sorts by score and leaves out passages that scored nothing.
func rank(score func(Passage) float64) []string {
	type hit struct {
		id string
		s  float64
	}
	var hits []hit
	for _, p := range guide {
		if s := score(p); s > 0 {
			hits = append(hits, hit{p.ID, s})
		}
	}
	slices.SortStableFunc(hits, func(a, b hit) int { return cmp.Compare(b.s, a.s) })
	out := make([]string, len(hits))
	for i, h := range hits {
		out[i] = h.id
	}
	return out
}

// fuse joins rankings by position only: 1/(60+rank), added up. The two
// searches score on different scales, and positions don't care.
func fuse(rankings ...[]string) []string {
	score := map[string]float64{}
	for _, r := range rankings {
		for i, id := range r {
			score[id] += 1 / float64(60+i+1)
		}
	}
	return rank(func(p Passage) float64 { return score[p.ID] })
}

// rerank reads the question and each candidate together. In production
// this is a model. Here it is a rule: how much of the question, weighted
// by rarity, does the passage cover, by the same word or the same meaning?
func rerank(q string, candidates []string) []string {
	return rank(func(p Passage) float64 {
		if !slices.Contains(candidates, p.ID) {
			return 0
		}
		text, covered := clean(p.Text), 0.0
		for _, w := range clean(q) {
			switch {
			case slices.Contains(text, w):
				covered += rarity(w)
			case slices.ContainsFunc(meanings, func(row []string) bool {
				return slices.Contains(row, w) && slices.ContainsFunc(text, func(t string) bool { return slices.Contains(row, t) })
			}):
				covered += 0.5 * rarity(w)
			}
		}
		return covered / math.Sqrt(float64(len(text)))
	})
}

// recallAt is the share of useful passages found in the first k results,
// averaged over the questions.
func recallAt(k int, search func(string) []string) float64 {
	sum := 0.0
	for _, q := range questions {
		got := search(q.Text)
		got = got[:min(k, len(got))]
		found := 0
		for _, id := range q.Useful {
			if slices.Contains(got, id) {
				found++
			}
		}
		sum += float64(found) / float64(len(q.Useful))
	}
	return sum / float64(len(questions))
}

var searches = []struct {
	Name string
	Run  func(string) []string
}{
	{"keyword", byKeyword},
	{"vector", byVector},
	{"hybrid", func(q string) []string { return fuse(byKeyword(q), byVector(q)) }},
	{"hybrid + rerank", func(q string) []string {
		h := fuse(byKeyword(q), byVector(q))
		return rerank(q, h[:min(10, len(h))])
	}},
}
