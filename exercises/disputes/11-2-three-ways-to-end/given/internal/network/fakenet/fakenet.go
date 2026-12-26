// Package fakenet plays the card network, in tests and on your own computer. It
// has its own copy of every word, as the real network has. If it shared types with
// package network, a mistake in a name would be made on both sides, and no test
// would notice.
package fakenet

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"slices"
	"sync"
	"time"
)

// clock is how the network writes a time: yymmdd hhmm, five hours behind UTC.
const clock = "060102 1504"

var office = time.FixedZone("network time", -5*60*60)

// A Case is one round of a case, in the network's words.
type Case struct {
	Ref      string `json:"case_ref"`
	Stage    string `json:"stage"`
	RsnCd    string `json:"rsn_cd,omitempty"`
	TxnAmt   string `json:"txn_amt,omitempty"`
	Ccy      string `json:"ccy,omitempty"`
	Acceptor string `json:"acceptor,omitempty"`
	AcqRef   string `json:"acq_ref,omitempty"`
	RspBy    string `json:"rsp_by,omitempty"`
}

// Example is the case behind dispute D-17: $42.50 at Acme Coffee, answered until the
// end of 25 March 2027.
var Example = Case{Ref: "88-1042", Stage: "1", RsnCd: "31", TxnAmt: "000000042500", Ccy: "840", Acceptor: "M-4", AcqRef: "P-88", RspBy: "270325"}

type notice struct {
	ID       string `json:"notice_id"`
	St       string `json:"st"`
	Decision string `json:"decision,omitempty"`
	Case     `json:",embed"`
	At       string `json:"at"`
}

type receipt struct {
	Rslt string `json:"rslt"`
	Rcpt string `json:"rcpt"`
	Rcvd string `json:"rcvd"`
}

// A Network answers HTTP as the card network does. Its other methods are what
// happens on the far side, where Meridian can't look.
type Network struct {
	now func() time.Time

	mu       sync.Mutex
	last     int // the number in the newest notice or receipt
	mailbox  []letter
	open     map[string]Case     // by case and stage, the rounds that wait for an answer
	receipts map[string]receipt  // by Idempotency-Key, what we said the first time
	evidence map[string][]string // by case, every rebuttal that we kept
	troubles []Trouble
}

type letter struct {
	id   string
	text jsontext.Value
}

// New returns a network without any cases. It asks now for the time.
func New(now func() time.Time) *Network {
	return &Network{now: now, last: 70210, open: map[string]Case{}, receipts: map[string]receipt{}, evidence: map[string][]string{}}
}

// Chargeback opens a round of a case and tells the acquirer.
func (n *Network) Chargeback(c Case) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.open[c.Ref+"/"+c.Stage] = c
	n.tell(notice{St: "CHARGEBACK", Case: c})
}

// Close ends a round. The decision is ACQ, ISS or WDR.
func (n *Network) Close(caseRef, stage, decision string) {
	n.mu.Lock()
	defer n.mu.Unlock()
	delete(n.open, caseRef+"/"+stage)
	n.tell(notice{St: "CLOSED", Decision: decision, Case: Case{Ref: caseRef, Stage: stage}})
}

// Put lays any text in the mailbox, such as a notice that nobody has seen before.
func (n *Network) Put(id, text string) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.mailbox = append(n.mailbox, letter{id, jsontext.Value(text)})
}

// Repeat lays a second copy of every waiting notice in the mailbox, as if the
// network had forgotten that it told us.
func (n *Network) Repeat() {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.mailbox = append(n.mailbox, n.mailbox...)
}

// Waiting returns the ids of the notices that nobody has acknowledged.
func (n *Network) Waiting() []string {
	n.mu.Lock()
	defer n.mu.Unlock()
	ids := []string{}
	for _, l := range n.mailbox {
		ids = append(ids, l.id)
	}
	return ids
}

// Evidence returns every rebuttal that the network has kept for a case.
func (n *Network) Evidence(caseRef string) []string {
	n.mu.Lock()
	defer n.mu.Unlock()
	return slices.Clone(n.evidence[caseRef])
}

// tell writes a notice. The caller holds the lock.
func (n *Network) tell(x notice) {
	n.last++
	x.ID = fmt.Sprintf("N-%d", n.last)
	x.At = n.now().In(office).Format(clock)
	text, err := json.Marshal(x)
	if err != nil {
		panic(err) // only strings in there
	}
	n.mailbox = append(n.mailbox, letter{x.ID, text})
}
