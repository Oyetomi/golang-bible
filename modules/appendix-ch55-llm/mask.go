package main

import "regexp"

// longNumber finds 13 to 19 digits, with single spaces or dashes between
// them: the shape of a card number. email finds most addresses. Both miss
// things, and longNumber also hits some tracking numbers.
var (
	longNumber = regexp.MustCompile(`\b\d(?:[ -]?\d){12,18}\b`)
	email      = regexp.MustCompile(`[\w.+-]+@[\w-]+\.[\w.-]+\w`)
	digit      = regexp.MustCompile(`\d`)
)

// mask hides what the model doesn't need. The result is what we send,
// and also what we check quotes against.
func mask(s string) string {
	s = longNumber.ReplaceAllStringFunc(s, func(n string) string {
		d := digit.FindAllString(n, -1)
		return "[card ending " + d[len(d)-4] + d[len(d)-3] + d[len(d)-2] + d[len(d)-1] + "]"
	})
	return email.ReplaceAllString(s, "[email]")
}

// masked returns a copy of the bundle that is safer to send.
func (b Bundle) masked() Bundle {
	docs := make([]Doc, len(b.Docs))
	for i, d := range b.Docs {
		d.Text = mask(d.Text)
		docs[i] = d
	}
	b.Docs = docs
	return b
}
