// Package domain holds what a template is and which rules it obeys.
package domain

import (
	"regexp"
	"slices"
	"strings"
)

// A Template is a text that staff start from. Its gaps look like [delivered_on].
// Only New and Change can set what it says.
type Template struct {
	id      string
	details Details
}

// Details are the parts of a template that people type in.
type Details struct {
	Title string
	Text  string
}

// New makes a template that has no id yet, or returns an *InvalidError.
func New(in Details) (Template, error) {
	if err := check(in); err != nil {
		return Template{}, err
	}
	return Template{details: in}, nil
}

// Change replaces what people typed in. A refusal changes nothing.
func (t *Template) Change(in Details) error {
	if err := check(in); err != nil {
		return err
	}
	t.details = in
	return nil
}

// WithID returns the template with the id that a repository gave it.
func (t Template) WithID(id string) Template {
	t.id = id
	return t
}

func (t Template) ID() string       { return t.id }
func (t Template) Details() Details { return t.details }

// A Problem says what is wrong with one field.
type Problem struct{ Field, Message string }

// An InvalidError lists everything that is wrong with a template.
type InvalidError struct{ Problems []Problem }

func (e *InvalidError) Error() string { return "some fields are not valid" }

var (
	gap       = regexp.MustCompile(`\[[^\]]*\]`)
	knownGaps = []string{"[merchant]", "[payment]", "[amount]", "[delivered_on]", "[address]", "[tracking_number]"}
)

func check(in Details) error {
	var bad []Problem
	if strings.TrimSpace(in.Title) == "" {
		bad = append(bad, Problem{Field: "title", Message: "is missing"})
	}
	if strings.TrimSpace(in.Text) == "" {
		bad = append(bad, Problem{Field: "text", Message: "is missing"})
	}
	for _, g := range gap.FindAllString(in.Text, -1) {
		if !slices.Contains(knownGaps, g) {
			bad = append(bad, Problem{Field: "text", Message: "has a gap that nobody can fill: " + g})
		}
	}
	if len(bad) > 0 {
		return &InvalidError{Problems: bad}
	}
	return nil
}
