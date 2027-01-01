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
	compare("", before, now, func(place, what string) { found = append(found, place+": "+what) })
	slices.Sort(found)
	return found, nil
}

// compare looks at one place in both examples, and at everything below it.
func compare(place string, before, now any, lost func(place, what string)) {
	if before == nil {
		return // the old one had nothing here, so its readers know how to live without it
	}
	if was, is := kind(before), kind(now); was != is {
		lost(place, "was "+was+", is "+is)
		return
	}
	switch before := before.(type) {
	case map[string]any:
		for name, value := range before {
			inside := name
			if place != "" {
				inside = place + "." + name
			}
			today, ok := now.(map[string]any)[name]
			if !ok {
				lost(inside, "gone")
				continue
			}
			compare(inside, value, today, lost)
		}
	case []any:
		if len(before) == 0 {
			return // an empty list doesn't show what's in it
		}
		// One entry stands for all of them, because readers treat them alike.
		for _, entry := range now.([]any) {
			compare(place+"[]", before[0], entry, lost)
		}
	}
}

// kind names what a value is, in the words of JSON.
func kind(v any) string {
	switch v.(type) {
	case nil:
		return "null"
	case bool:
		return "true or false"
	case float64:
		return "a number"
	case string:
		return "a text"
	case []any:
		return "a list"
	default:
		return "an object"
	}
}
