package ops

import (
	"context"
	"fmt"
	"io"
	"sort"
	"time"
)

// DeadLetter is a plain operational view of one message sitting in the DEAD stream.
type DeadLetter struct {
	Number   uint64
	Listener string
	Subject  string
	About    string
	Class    string
	Reason   string
	Tries    int
	Returns  int
	PutAside time.Time
}

// DeadStore is the minimal interface the dead-letter operator tool needs from the broker.
type DeadStore interface {
	ListDead(ctx context.Context) ([]DeadLetter, error)
	SendBack(ctx context.Context, number uint64) error
}

// DeadSummary summarizes what is sitting in DEAD after optional filtering.
type DeadSummary struct {
	Total      int
	ByListener map[string]int
	Shown      []DeadLetter
	OldestAge  time.Duration
}

// InspectDead reads the DEAD stream, counts letters per listener, and returns up to
// limit matching letters (oldest first). An empty listener matches all listeners.
//
// TODO: read store.ListDead, populate ByListener for every letter, filter Total/Shown/OldestAge
// by listener, and cap Shown at limit when limit > 0.
func InspectDead(ctx context.Context, store DeadStore, listener string, limit int, now time.Time) (DeadSummary, error) {
	return DeadSummary{ByListener: map[string]int{}}, nil
}

// WriteDeadSummary prints a readable night-shift table of DEAD letters.
func WriteDeadSummary(out io.Writer, sum DeadSummary, now time.Time) {
	if sum.Total == 0 {
		fmt.Fprintln(out, "DEAD is empty.")
		return
	}
	listeners := make([]string, 0, len(sum.ByListener))
	for k := range sum.ByListener {
		listeners = append(listeners, k)
	}
	sort.Strings(listeners)
	fmt.Fprintf(out, "DEAD letters: %d (oldest %s)\n", sum.Total, sum.OldestAge.Truncate(time.Second))
	for _, name := range listeners {
		fmt.Fprintf(out, "  %-16s %d\n", name, sum.ByListener[name])
	}
	for _, l := range sum.Shown {
		age := time.Duration(0)
		if !l.PutAside.IsZero() && now.After(l.PutAside) {
			age = now.Sub(l.PutAside).Truncate(time.Second)
		}
		fmt.Fprintf(out, "#%-4d %-12s %-34s about=%-6s class=%-9s tries=%d returns=%d age=%s  %s\n",
			l.Number, l.Listener, l.Subject, l.About, l.Class, l.Tries, l.Returns, age, l.Reason)
	}
}

// ReplayOptions selects which letters in DEAD to send back.
type ReplayOptions struct {
	Number   uint64
	Listener string
	Limit    int
	DryRun   bool
}

// ReplayDead sends selected letters back to their original listener.
//
// TODO: support single Number or Listener+Limit, refuse missing listener or Limit <= 0,
// and honor DryRun without calling SendBack.
func ReplayDead(ctx context.Context, store DeadStore, opts ReplayOptions) ([]uint64, error) {
	return nil, nil
}
