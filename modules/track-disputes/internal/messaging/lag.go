package messaging

import (
	"context"
	"errors"
	"sort"
	"strings"
	"time"

	"github.com/nats-io/nats.go/jetstream"
)

// LineLag reports how far one durable consumer line is behind its stream. For an
// ordered listener (chapter 18), each partition p0..p7 gets its own LineLag so one
// stuck line stands out even while the other seven stay at zero.
type LineLag struct {
	Stream     string        // EVENTS or COMMANDS
	Listener   string        // logical listener name, e.g. "notify" or "board-1"
	Line       string        // durable consumer name, e.g. "notify-p3" or "board-1"
	Pending    uint64        // messages waiting in the stream
	AckPending int           // messages currently handed out and awaiting Ack
	OldestAge  time.Duration // age of the oldest unacknowledged message on this line
}

// Lag inspects every durable consumer in EVENTS and COMMANDS and computes the age of the
// oldest waiting message on each individual line.
func (b *Broker) Lag(ctx context.Context, now time.Time) ([]LineLag, error) {
	var out []LineLag
	for _, streamName := range []string{"EVENTS", "COMMANDS"} {
		stream, err := b.js.Stream(ctx, streamName)
		if err != nil {
			return nil, err
		}
		lister := stream.ListConsumers(ctx)
		for info := range lister.Info() {
			if info == nil || info.Name == "" {
				continue
			}
			lag := LineLag{
				Stream:     streamName,
				Listener:   listenerOf(info.Name),
				Line:       info.Name,
				Pending:    info.NumPending,
				AckPending: info.NumAckPending,
			}
			if info.NumPending > 0 || info.NumAckPending > 0 {
				if oldest, ok, err := oldestWaitingTime(ctx, stream, info); err == nil && ok && now.After(oldest) {
					lag.OldestAge = now.Sub(oldest)
				}
			}
			out = append(out, lag)
		}
		if err := lister.Err(); err != nil {
			return nil, err
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Stream != out[j].Stream {
			return out[i].Stream < out[j].Stream
		}
		return out[i].Line < out[j].Line
	})
	return out, nil
}

// DeadCounts counts how many letters sit in the DEAD stream for each listener.
func (b *Broker) DeadCounts(ctx context.Context) (map[string]int, error) {
	counts := map[string]int{}
	for l, err := range b.Letters(ctx) {
		if err != nil {
			return nil, err
		}
		counts[l.Listener]++
	}
	return counts, nil
}

// listenerOf strips a trailing "-p<digit>" partition suffix from a durable consumer name.
func listenerOf(durable string) string {
	idx := strings.LastIndex(durable, "-p")
	if idx > 0 && idx+2 < len(durable) {
		suffix := durable[idx+2:]
		allDigits := true
		for i := range len(suffix) {
			if suffix[i] < '0' || suffix[i] > '9' {
				allDigits = false
				break
			}
		}
		if allDigits {
			return durable[:idx]
		}
	}
	return durable
}

// oldestWaitingTime finds the timestamp of the first unacknowledged message matching
// info's filter subjects at or after AckFloor.Stream+1.
func oldestWaitingTime(ctx context.Context, stream jetstream.Stream, info *jetstream.ConsumerInfo) (time.Time, bool, error) {
	startSeq := info.AckFloor.Stream + 1
	filters := info.Config.FilterSubjects
	if len(filters) == 0 && info.Config.FilterSubject != "" {
		filters = []string{info.Config.FilterSubject}
	}
	if len(filters) == 0 {
		raw, err := stream.GetMsg(ctx, startSeq)
		if errors.Is(err, jetstream.ErrMsgNotFound) {
			return time.Time{}, false, nil
		}
		if err != nil {
			return time.Time{}, false, err
		}
		return messageTimestamp(raw), true, nil
	}

	var (
		bestSeq  uint64
		bestTime time.Time
		found    bool
	)
	for _, subj := range filters {
		raw, err := stream.GetMsg(ctx, startSeq, jetstream.WithGetMsgSubject(subj))
		if errors.Is(err, jetstream.ErrMsgNotFound) {
			continue
		}
		if err != nil {
			return time.Time{}, false, err
		}
		if !found || raw.Sequence < bestSeq {
			bestSeq = raw.Sequence
			bestTime = messageTimestamp(raw)
			found = true
		}
	}
	return bestTime, found, nil
}

func messageTimestamp(raw *jetstream.RawStreamMsg) time.Time {
	if raw.Header != nil {
		if ts := raw.Header.Get(timeHeader); ts != "" {
			if parsed, err := time.Parse(time.RFC3339Nano, ts); err == nil {
				return parsed
			}
		}
	}
	return raw.Time
}
