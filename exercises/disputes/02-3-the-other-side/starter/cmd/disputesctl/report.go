package main

import (
	"fmt"
	"io"

	"meridian/api"
)

// An answer is what the client's answers have in common.
type answer interface {
	Status() string // such as "409 Conflict"
	GetBody() []byte
}

// report prints the dispute that came back. When none did, it returns an error
// that says why.
func report(out io.Writer, res answer, d *api.Dispute) error {
	// TODO: a refusal is an answer too, and this calls everything done. Look at d.
	fmt.Fprintln(out, "done")
	return nil
}
