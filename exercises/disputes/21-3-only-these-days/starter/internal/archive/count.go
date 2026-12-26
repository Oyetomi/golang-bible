package archive

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"time"
)

// Counts says how many events happened: by day, such as "2027-03-24", and then by
// subject.
type Counts map[string]map[string]int

// Add counts one event.
func (c Counts) Add(at time.Time, subject string) {
	day := at.UTC().Format(time.DateOnly)
	if c[day] == nil {
		c[day] = map[string]int{}
	}
	c[day][subject]++
}

// Count counts what the archive has.
func (a *Archive) Count(ctx context.Context, from, to time.Time) (Counts, error) {
	c := Counts{}
	for r, err := range a.Read(ctx, from, to) {
		if err != nil {
			return nil, err
		}
		c.Add(r.Time, r.Subject)
	}
	return c, nil
}

// Differ compares the archive's counts with those of whoever published the events. It
// returns one line for each day and subject where they aren't the same.
func Differ(published, kept Counts) []string {
	var lines []string
	for _, day := range slices.Sorted(maps.Keys(union(published, kept))) {
		for _, subject := range slices.Sorted(maps.Keys(union(published[day], kept[day]))) {
			if p, k := published[day][subject], kept[day][subject]; p != k {
				lines = append(lines, fmt.Sprintf("%s %s: %d published, %d kept", day, subject, p, k))
			}
		}
	}
	return lines
}

func union[V any](a, b map[string]V) map[string]V {
	all := maps.Clone(a)
	if all == nil {
		all = map[string]V{}
	}
	maps.Copy(all, b)
	return all
}
