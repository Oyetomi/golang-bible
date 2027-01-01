package ops

import (
	"net/http"
	"sync"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// LineStatus describes one consumer line on the broker. For ordered listeners (chapter
// 18), Line names the partition consumer (for example "notify-p3") while Listener names
// the logical listener ("notify").
type LineStatus struct {
	Listener   string
	Line       string
	Pending    uint64
	AckPending int
	OldestAge  time.Duration
}

// Snapshot holds one consistent reading of the subsystems that answer the four
// night-shift questions: is something stuck, since when, where, and what do I do?
type Snapshot struct {
	OutboxWaiting      int64
	OutboxOldestAge    time.Duration
	OutboxRefusedLoud  int64
	InboxUnfinished    int64
	InboxOldestAge     time.Duration
	ChaseOverdue       int64
	ChaseOldestOverdue time.Duration
	ChaseStuck         int64
	Lines              []LineStatus
	DeadLetters        map[string]int
	BoardLag           time.Duration
	ArchiveMissing     int
	ArchiveFreeBytes   uint64
	HasArchive         bool
	BreakerState       int // 0 closed, 1 half_open, 2 open
	SlowdownDelay      time.Duration
}

// Metrics holds Meridian's private Prometheus registry and every night-shift metric.
type Metrics struct {
	reg *prometheus.Registry

	mu           sync.Mutex
	lastBoardLag time.Duration
}

// NewMetrics constructs an isolated Prometheus registry containing only the metrics
// that answer the four night-shift questions.
//
// TODO: register all counters, histograms, and gauges listed in the chapter on a private
// prometheus.NewRegistry().
func NewMetrics() *Metrics {
	return &Metrics{reg: prometheus.NewRegistry()}
}

// Registry returns the private Prometheus registry.
func (m *Metrics) Registry() *prometheus.Registry { return m.reg }

// Handler returns an HTTP handler exposing these metrics in Prometheus text format.
func (m *Metrics) Handler() http.Handler {
	return promhttp.HandlerFor(m.reg, promhttp.HandlerOpts{})
}

// RecordTurn records one completed listener turn from messaging.Router.Count.
//
// TODO: increment meridian_handler_turns_total{listener,outcome} and observe duration.
func (m *Metrics) RecordTurn(listener, outcome string, took time.Duration) {}

// RecordRefusal increments the HTTP refusal counter from chapter 5's refuse path.
//
// TODO: increment meridian_http_refusals_total{kind,code}.
func (m *Metrics) RecordRefusal(kind, code string) {}

// RecordBreakerRejected counts a call stopped immediately by an open circuit breaker.
//
// TODO: increment meridian_network_breaker_rejected_total.
func (m *Metrics) RecordBreakerRejected() {}

// RecordArchiveDelay updates the archive write delay (kept_at minus event time).
//
// TODO: set meridian_archive_delay_seconds.
func (m *Metrics) RecordArchiveDelay(delay time.Duration) {}

// Apply publishes a freshly collected Snapshot into all gauges. Previously observed
// listeners and lines that have cleared must drop back to 0 so alerts resolve.
//
// TODO: update every gauge from s and zero cleared DEAD listeners and broker lines.
func (m *Metrics) Apply(s Snapshot) {
	m.mu.Lock()
	m.lastBoardLag = max(0, s.BoardLag)
	m.mu.Unlock()
}

// BoardLag returns the most recently observed lag for the shown staff board.
func (m *Metrics) BoardLag() time.Duration {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.lastBoardLag
}

// BoardNotice returns the human-readable banner promised at the top of GET /board in
// chapter 20 when the shown board is further behind than warnAfter.
//
// TODO: return "" when lag <= warnAfter; otherwise return a plain warning naming the
// rounded seconds behind and telling staff to open the dispute to see the original.
func BoardNotice(lag, warnAfter time.Duration) string {
	return ""
}
