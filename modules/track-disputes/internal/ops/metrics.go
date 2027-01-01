package ops

import (
	"fmt"
	"math"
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
// Using a dedicated Registry avoids global state so parallel tests never collide.
type Metrics struct {
	reg *prometheus.Registry

	// Where? (rates, durations, and HTTP refusals)
	handlerTurns    *prometheus.CounterVec
	handlerDuration *prometheus.HistogramVec
	httpRefusals    *prometheus.CounterVec
	breakerRejected prometheus.Counter

	// Is something stuck? / Since when?
	outboxWaiting    prometheus.Gauge
	outboxOldest     prometheus.Gauge
	outboxRefused    prometheus.Gauge
	inboxUnfinished  prometheus.Gauge
	inboxOldest      prometheus.Gauge
	chaseOverdue     prometheus.Gauge
	chaseOldest      prometheus.Gauge
	chaseStuck       prometheus.Gauge
	brokerLinePend   *prometheus.GaugeVec
	brokerLineOldest *prometheus.GaugeVec
	deadLetters      *prometheus.GaugeVec
	boardLag         prometheus.Gauge
	archiveDelay     prometheus.Gauge
	archiveMissing   prometheus.Gauge
	archiveFreeBytes prometheus.Gauge
	breakerState     prometheus.Gauge
	slowdownDelay    prometheus.Gauge

	mu            sync.Mutex
	seenDead      map[string]bool
	seenLines     map[[2]string]bool
	lastBoardLag  time.Duration
	lastArchiveMs float64
}

// NewMetrics constructs an isolated Prometheus registry containing only the metrics
// that answer the four night-shift questions. Every label set is bounded and low-cardinality.
func NewMetrics() *Metrics {
	reg := prometheus.NewRegistry()
	m := &Metrics{
		reg:       reg,
		seenDead:  map[string]bool{},
		seenLines: map[[2]string]bool{},
		handlerTurns: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "meridian_handler_turns_total",
			Help: "Total message handler turns by listener and outcome (ok, temporary, permanent, malformed).",
		}, []string{"listener", "outcome"}),
		handlerDuration: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name:    "meridian_handler_duration_seconds",
			Help:    "Duration of message handler turns in seconds by listener.",
			Buckets: []float64{0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5},
		}, []string{"listener"}),
		httpRefusals: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "meridian_http_refusals_total",
			Help: "Total HTTP refusals and failures by domain kind and error code.",
		}, []string{"kind", "code"}),
		breakerRejected: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "meridian_network_breaker_rejected_total",
			Help: "Total outbound card-network calls rejected fast because the circuit breaker is open.",
		}),
		outboxWaiting: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "meridian_outbox_waiting_rows",
			Help: "Rows in outbox with sent_at IS NULL.",
		}),
		outboxOldest: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "meridian_outbox_oldest_waiting_seconds",
			Help: "Age in seconds of the oldest waiting outbox row.",
		}),
		outboxRefused: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "meridian_outbox_refused_rows",
			Help: "Waiting outbox rows refused five or more times.",
		}),
		inboxUnfinished: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "meridian_inbox_unfinished_rows",
			Help: "Rows in inbox with done_at IS NULL.",
		}),
		inboxOldest: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "meridian_inbox_oldest_unfinished_seconds",
			Help: "Age in seconds of the oldest unfinished inbox row.",
		}),
		chaseOverdue: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "meridian_chase_overdue",
			Help: "Deadline chases whose wake_at is at or before now.",
		}),
		chaseOldest: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "meridian_chase_oldest_overdue_seconds",
			Help: "Age in seconds of the oldest overdue deadline chase.",
		}),
		chaseStuck: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "meridian_chase_stuck",
			Help: "Deadline chases in state stuck waiting for a person.",
		}),
		brokerLinePend: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Name: "meridian_broker_line_pending",
			Help: "Pending plus unacknowledged messages on each individual consumer line.",
		}, []string{"listener", "line"}),
		brokerLineOldest: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Name: "meridian_broker_line_oldest_seconds",
			Help: "Age in seconds of the oldest waiting message on each individual consumer line.",
		}, []string{"listener", "line"}),
		deadLetters: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Name: "meridian_dead_letters",
			Help: "Letters currently sitting in the DEAD stream by listener.",
		}, []string{"listener"}),
		boardLag: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "meridian_board_lag_seconds",
			Help: "Age in seconds of the oldest event the shown staff board has not yet applied.",
		}),
		archiveDelay: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "meridian_archive_delay_seconds",
			Help: "Most recent archive write delay (kept_at minus event time) in seconds.",
		}),
		archiveMissing: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "meridian_archive_missing_lines",
			Help: "Mismatch lines found by the archive's nightly comparison with the outbox.",
		}),
		archiveFreeBytes: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "meridian_archive_disk_free_bytes",
			Help: "Free bytes available on the filesystem holding the archive folder.",
		}),
		breakerState: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "meridian_network_breaker_state",
			Help: "Card-network circuit breaker state (0=closed, 1=half_open, 2=open).",
		}),
		slowdownDelay: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "meridian_slowdown_delay_seconds",
			Help: "Current operator slow-down pacing delay on outbound network work in seconds.",
		}),
	}
	reg.MustRegister(
		m.handlerTurns,
		m.handlerDuration,
		m.httpRefusals,
		m.breakerRejected,
		m.outboxWaiting,
		m.outboxOldest,
		m.outboxRefused,
		m.inboxUnfinished,
		m.inboxOldest,
		m.chaseOverdue,
		m.chaseOldest,
		m.chaseStuck,
		m.brokerLinePend,
		m.brokerLineOldest,
		m.deadLetters,
		m.boardLag,
		m.archiveDelay,
		m.archiveMissing,
		m.archiveFreeBytes,
		m.breakerState,
		m.slowdownDelay,
	)
	return m
}

// Registry returns the private Prometheus registry.
func (m *Metrics) Registry() *prometheus.Registry { return m.reg }

// Handler returns an HTTP handler exposing these metrics in Prometheus text format.
func (m *Metrics) Handler() http.Handler {
	return promhttp.HandlerFor(m.reg, promhttp.HandlerOpts{})
}

// RecordTurn records one completed listener turn from messaging.Router.Count.
// outcome must be one of "ok", "temporary", "permanent", or "malformed".
func (m *Metrics) RecordTurn(listener, outcome string, took time.Duration) {
	if listener == "" {
		listener = "unknown"
	}
	if outcome == "" {
		outcome = "ok"
	}
	m.handlerTurns.WithLabelValues(listener, outcome).Inc()
	m.handlerDuration.WithLabelValues(listener).Observe(max(0.0, took.Seconds()))
}

// RecordRefusal increments the HTTP refusal counter from chapter 5's refuse path.
func (m *Metrics) RecordRefusal(kind, code string) {
	if kind == "" {
		kind = "broken"
	}
	if code == "" {
		code = "internal"
	}
	m.httpRefusals.WithLabelValues(kind, code).Inc()
}

// RecordBreakerRejected counts a call stopped immediately by an open circuit breaker.
func (m *Metrics) RecordBreakerRejected() {
	m.breakerRejected.Inc()
}

// RecordArchiveDelay updates the archive write delay (kept_at minus event time).
func (m *Metrics) RecordArchiveDelay(delay time.Duration) {
	if delay < 0 {
		delay = 0
	}
	m.mu.Lock()
	m.lastArchiveMs = delay.Seconds()
	m.mu.Unlock()
	m.archiveDelay.Set(delay.Seconds())
}

// Apply publishes a freshly collected Snapshot into all gauges. Previously observed
// listeners and lines that have cleared drop cleanly back to 0 so alerts resolve.
func (m *Metrics) Apply(s Snapshot) {
	m.outboxWaiting.Set(float64(s.OutboxWaiting))
	m.outboxOldest.Set(max(0.0, s.OutboxOldestAge.Seconds()))
	m.outboxRefused.Set(float64(s.OutboxRefusedLoud))

	m.inboxUnfinished.Set(float64(s.InboxUnfinished))
	m.inboxOldest.Set(max(0.0, s.InboxOldestAge.Seconds()))

	m.chaseOverdue.Set(float64(s.ChaseOverdue))
	m.chaseOldest.Set(max(0.0, s.ChaseOldestOverdue.Seconds()))
	m.chaseStuck.Set(float64(s.ChaseStuck))

	m.boardLag.Set(max(0.0, s.BoardLag.Seconds()))
	m.breakerState.Set(float64(s.BreakerState))
	m.slowdownDelay.Set(max(0.0, s.SlowdownDelay.Seconds()))

	if s.HasArchive {
		m.archiveMissing.Set(float64(s.ArchiveMissing))
		m.archiveFreeBytes.Set(float64(s.ArchiveFreeBytes))
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	m.lastBoardLag = max(0, s.BoardLag)

	activeDead := map[string]bool{}
	for listener, count := range s.DeadLetters {
		m.seenDead[listener] = true
		activeDead[listener] = true
		m.deadLetters.WithLabelValues(listener).Set(float64(count))
	}
	for listener := range m.seenDead {
		if !activeDead[listener] {
			m.deadLetters.WithLabelValues(listener).Set(0)
		}
	}

	activeLines := map[[2]string]bool{}
	for _, l := range s.Lines {
		key := [2]string{l.Listener, l.Line}
		m.seenLines[key] = true
		activeLines[key] = true
		m.brokerLinePend.WithLabelValues(l.Listener, l.Line).Set(float64(l.Pending + uint64(max(0, l.AckPending))))
		m.brokerLineOldest.WithLabelValues(l.Listener, l.Line).Set(max(0.0, l.OldestAge.Seconds()))
	}
	for key := range m.seenLines {
		if !activeLines[key] {
			m.brokerLinePend.WithLabelValues(key[0], key[1]).Set(0)
			m.brokerLineOldest.WithLabelValues(key[0], key[1]).Set(0)
		}
	}
}

// BoardLag returns the most recently observed lag for the shown staff board.
func (m *Metrics) BoardLag() time.Duration {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.lastBoardLag
}

// BoardNotice returns the human-readable banner promised at the top of GET /board in
// chapter 20 when the shown board is further behind than warnAfter. It returns an empty
// string when the board is fresh.
func BoardNotice(lag, warnAfter time.Duration) string {
	if lag <= warnAfter {
		return ""
	}
	secs := int64(math.Round(lag.Seconds()))
	if secs < 1 {
		secs = 1
	}
	if secs == 1 {
		return "The board is 1 second behind. Open a dispute to see the original."
	}
	return fmt.Sprintf("The board is %d seconds behind. Open a dispute to see the original.", secs)
}
