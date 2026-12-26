package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"unicode/utf8"
)

// minQuote is the shortest quote we accept, in characters. Without a
// minimum, a quote of "the" would support anything.
const minQuote = 12

// Problem is one failed check. It never repeats text from a document,
// because problems go back to the model as our own words.
type Problem struct {
	Claim int    // position in the list, starting at 1; 0 means the whole answer
	Rule  string // short name, used for counting
	Tell  string // what to say in a repair request
}

// source says which kind of document may support each topic.
var source = map[Topic]Kind{Paid: Receipt, Delivered: DeliveryNote, Confirmed: Message}

// decode turns the answer's text into claims. It refuses unknown fields
// and anything after the first JSON value.
func decode(text string) ([]Claim, error) {
	var answer struct {
		Claims []Claim `json:"claims"`
	}
	dec := json.NewDecoder(bytes.NewReader([]byte(text)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&answer); err != nil {
		return nil, err
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, errors.New("text after the JSON")
	}
	return answer.Claims, nil
}

// squash turns every run of spaces and line breaks into one space.
func squash(s string) string { return strings.Join(strings.Fields(s), " ") }

// check tests each claim against the documents that were sent.
func check(docs []Doc, claims []Claim) []Problem {
	var out []Problem
	for i, c := range claims {
		bad := func(rule, tell string) { out = append(out, Problem{i + 1, rule, tell}) }

		at := slices.IndexFunc(docs, func(d Doc) bool { return d.ID == c.DocID })
		switch {
		case source[c.Topic] == "":
			bad("unknown topic", "the topic isn't one of the allowed values")
		case strings.TrimSpace(c.Statement) == "":
			bad("empty statement", "the statement is empty")
		case strings.Contains(c.Statement, "://"):
			bad("link in statement", "a statement can't contain a link")
		case at < 0:
			bad("unknown document", "that document id isn't in the evidence")
		case utf8.RuneCountInString(squash(c.Quote)) < minQuote:
			bad("quote too short", fmt.Sprintf("the quote needs at least %d characters", minQuote))
		case !strings.Contains(squash(docs[at].Text), squash(c.Quote)):
			bad("quote not in document", "the quote isn't in that document, word for word")
		case docs[at].Kind != source[c.Topic]:
			bad("wrong kind of document",
				fmt.Sprintf("a %q claim needs a quote from a %s", c.Topic, source[c.Topic]))
		}
	}
	return out
}
