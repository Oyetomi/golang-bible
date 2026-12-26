package main

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"

	"meridian/api"
	"meridian/internal/money"
)

// An answer is what the client's answers have in common.
type answer interface {
	Status() string // such as "409 Conflict"
	GetBody() []byte
}

// report prints the dispute that came back. When none did, it returns an error
// that says why. The client fills d only from an answer that the contract knows,
// so d is nil after a refusal, and also after a web page from a proxy.
func report(out io.Writer, res answer, d *api.Dispute) error {
	if d == nil {
		return refusal(res)
	}
	// Restore and not New: an old dispute may be in a currency that's gone by now.
	amount, err := money.Restore(d.AmountCents, d.Currency)
	if err != nil {
		return fmt.Errorf("the service sent dispute %s with %w", d.ID, err)
	}
	fmt.Fprintf(out, "%s  %s  %s  evidence due %s\n", d.ID, d.Status, amount, d.EvidenceDueAt.Format(time.RFC3339))
	return nil
}

// refusal says why there is no dispute, in the service's own words if it can.
func refusal(res answer) error {
	var no api.Error
	if json.Unmarshal(res.GetBody(), &no) != nil || no.Code == "" {
		return fmt.Errorf("the service answered %s, and that answer isn't in the contract", res.Status())
	}
	text := []string{no.Message}
	for _, f := range no.Fields {
		text = append(text, f.Field+" "+f.Message)
	}
	return fmt.Errorf("%s (%s)", strings.Join(text, "; "), no.Code)
}
