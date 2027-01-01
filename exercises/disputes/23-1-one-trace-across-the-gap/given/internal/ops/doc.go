// Package ops holds Meridian's night-shift tools: tracing across HTTP, PostgreSQL, the
// outbox and the broker, Prometheus metrics for the four questions an operator asks at
// three in the morning, a circuit breaker, a runtime slow-down switch, and a dead-letter
// inspector.
//
// It imports no domain package and queries no table of another part. Each part reports
// its own health, and cmd/disputesd wires them together.
package ops
