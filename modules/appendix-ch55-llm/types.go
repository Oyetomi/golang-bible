package main

// Kind says what a document is. The merchant picks it on the upload form,
// so it is a label from an outsider, not a fact.
type Kind string

const (
	Receipt      Kind = "receipt"
	DeliveryNote Kind = "delivery_note"
	Message      Kind = "message"
)

// Doc is one piece of evidence.
type Doc struct {
	ID   string `json:"doc_id"`
	Kind Kind   `json:"kind"`
	Text string `json:"text"`
}

// Bundle is everything a merchant sent for one dispute.
type Bundle struct {
	DisputeID  string
	MerchantID string
	Reason     string
	Docs       []Doc
}

// Topic is what a claim is about. The list is short and fixed.
type Topic string

const (
	Paid      Topic = "paid"      // the shopper paid for this order
	Delivered Topic = "delivered" // the courier handed the parcel over
	Confirmed Topic = "confirmed" // the shopper says that they have the goods
)

// Claim is one sentence of the summary, with the words that support it.
type Claim struct {
	Statement string `json:"statement"`
	Quote     string `json:"quote"`
	DocID     string `json:"doc_id"`
	Topic     Topic  `json:"topic"`
}

// Summary is what a member of staff sees.
type Summary struct {
	Claims  []Claim
	Missing []Topic // worked out by our code, never by the model
}

// needed lists the topics each dispute reason has to cover.
var needed = map[string][]Topic{
	"goods_not_received": {Paid, Delivered, Confirmed},
}

// Missing returns the needed topics that no checked claim covers.
func Missing(reason string, checked []Claim) []Topic {
	have := map[Topic]bool{}
	for _, c := range checked {
		have[c.Topic] = true
	}
	var out []Topic
	for _, t := range needed[reason] {
		if !have[t] {
			out = append(out, t)
		}
	}
	return out
}
