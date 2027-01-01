// Package compat compares two examples of a message: one that we've sent before, and one
// that we'd send today. It finds what a program that reads the old one would miss.
package compat

import (
	"encoding/json"
	"fmt"
	"slices"
)

// Losses returns what a reader of old loses when it gets today's message instead, such as
// "amount_cents: gone". The list is sorted, and empty when nothing is lost.
//
// A new field is no loss, because readers skip what they don't know.
func Losses(old, today []byte) ([]string, error) {
	var before, now any
	if err := json.Unmarshal(old, &before); err != nil {
		return nil, fmt.Errorf("the old example: %w", err)
	}
	if err := json.Unmarshal(today, &now); err != nil {
		return nil, fmt.Errorf("today's example: %w", err)
	}
	var found []string
	was, _ := before.(map[string]any)
	is, _ := now.(map[string]any)
	// The draft only looks whether each name is still there. What's behind the name, and
	// what's inside of it, can be anything.
	for name := range was {
		if _, ok := is[name]; !ok {
			found = append(found, name+": gone")
		}
	}
	slices.Sort(found)
	return found, nil
}
