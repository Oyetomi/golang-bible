package statements

import (
	"bytes"
	"fmt"
	"io"
	"time"
)

// Print writes a document for people. It uses nothing but the document, so it writes
// the same text today and in ten years.
func Print(w io.Writer, d Document) error {
	var b bytes.Buffer
	if d.Revision == 1 {
		fmt.Fprintf(&b, "Statement %s for %s\n", d.Number, d.Month)
	} else {
		fmt.Fprintf(&b, "Correction %s of statement %s for %s\nWhy: %s\n", d.Number, d.First, d.Month, d.Reason)
	}
	fmt.Fprintf(&b, "Issued on %s to\n  %s\n", d.IssuedAt.Format(time.DateOnly), d.To.LegalName)
	for _, line := range d.To.Address {
		fmt.Fprintf(&b, "  %s\n", line)
	}
	fmt.Fprintln(&b)
	row := func(text string, amount fmt.Stringer) { fmt.Fprintf(&b, "%-34s %14s\n", text, amount) }
	for _, l := range d.Lines {
		row(l.Text, l.Net)
	}
	row("Together", d.Sums.Net)
	for _, r := range d.Sums.Rates {
		row(fmt.Sprintf("Tax, %s of %s", r.Rate, r.Net), r.Tax)
	}
	row("Total", d.Sums.Total)
	if d.Revision > 1 {
		row("Difference to what counted before", d.Due)
	}
	_, err := w.Write(b.Bytes())
	return err
}
