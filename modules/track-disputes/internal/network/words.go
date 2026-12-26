package network

import "time"

// wire is a notice as the card network writes it. The type is unexported, so the
// compiler keeps these names out of the rest of Meridian.
type wire struct {
	ID       string `json:"notice_id"`
	CaseRef  string `json:"case_ref"`
	Stage    string `json:"stage"`    // "1", or "2" after the issuer pushed back
	St       string `json:"st"`       // CHARGEBACK, REBUTTED or CLOSED
	Decision string `json:"decision"` // with CLOSED: ACQ, ISS or WDR
	RsnCd    string `json:"rsn_cd"`
	TxnAmt   string `json:"txn_amt"` // twelve digits, in thousandths
	Ccy      string `json:"ccy"`     // a number
	Acceptor string `json:"acceptor"`
	AcqRef   string `json:"acq_ref"`
	At       string `json:"at"`     // yymmdd hhmm, network time
	RspBy    string `json:"rsp_by"` // yymmdd, and that whole day still counts
}

// reasons are the network's reason codes in our words. The network tells a parcel
// that never came from one that wasn't at the collection point. We don't.
var reasons = map[string]string{
	"31": "goods_not_received",
	"33": "goods_not_received",
	"35": "not_as_described",
	"52": "duplicate",
	"61": "processing_error",
}

// currencies are the ones that our merchants are paid in. All of them have cents.
var currencies = map[string]string{"840": "USD", "978": "EUR", "826": "GBP"}

// networkTime is the clock on the card network's wall: five hours behind UTC, in
// summer and in winter.
var networkTime = time.FixedZone("network time", -5*60*60)

// when reads a time that the network wrote by its own clock, and returns it in UTC.
func when(field, layout, value string) (time.Time, error) {
	t, err := time.ParseInLocation(layout, value, networkTime)
	if err != nil {
		return time.Time{}, &TranslationError{Field: field, Value: value, Why: "isn't a time in the form " + layout}
	}
	return t.UTC(), nil
}

func missing(field string) error {
	return &TranslationError{Field: field, Why: "is missing"}
}

func unknown(field, value string) error {
	return &TranslationError{Field: field, Value: value, Why: "isn't in our dictionary"}
}
