# Accuracy audit: track-disputes chapter 23 (`operating-events`)

All external documentation pages below were fetched and read directly on 31 December 2026.

## Sources read directly

1. **W3C Trace Context — W3C Recommendation (23 November 2021)**
   - URL: https://www.w3.org/TR/trace-context/
   - Verified facts used in chapter 23:
     - Defines standard HTTP headers (`traceparent` and `tracestate`) for distributed context propagation; senders SHOULD send the header name in lowercase.
     - Section 3.2.2 (`traceparent` Header Field Values): version `00` uses `version-trace-id-parent-id-trace-flags`, where `version` is 2 lowercase hex characters (`ff` is forbidden), `trace-id` is 32 lowercase hex characters (16 bytes), `parent-id` is 16 lowercase hex characters (8 bytes), and `trace-flags` is 2 lowercase hex characters.

2. **OpenTelemetry Go Instrumentation Docs & Module `go.opentelemetry.io/otel` v1.46.0**
   - URL: https://opentelemetry.io/docs/languages/go/instrumentation/index.md (also inspected `go.opentelemetry.io/otel/sdk@v1.46.0/trace/tracetest/{recorder,exporter}.go` directly in local Go module cache).
   - Verified facts used in chapter 23:
     - `sdktrace.NewTracerProvider`, `propagation.TraceContext`, `tracetest.NewInMemoryExporter` (with `sdktrace.WithSyncer`) and `tracetest.NewSpanRecorder` (with `sdktrace.WithSpanProcessor`) allow recording and asserting finished spans completely in memory during `go test` without an external collector.
     - Always call `tp.Shutdown(ctx)` during teardown so buffered spans flush and resources do not leak.

3. **OpenTelemetry Semantic Conventions — Database & Messaging Spans**
   - Database spans URL: https://opentelemetry.io/docs/specs/semconv/database/database-spans/index.md
   - Messaging spans URL: https://opentelemetry.io/docs/specs/semconv/messaging/messaging-spans/index.md
   - Verified facts used in chapter 23:
     - Database client spans record `db.system.name` (`postgresql`), `db.operation.name`, and a sanitized `db.query.summary` (or sanitized `db.query.text`), never raw customer secrets or unsanitized parameter values.
     - Messaging spans follow `{messaging.operation.name} {destination}` naming (such as `publish <subject>` / `handle <subject>` with `SpanKindProducer` and `SpanKindConsumer`).

4. **pgx v5 QueryTracer (`github.com/jackc/pgx/v5` v5.13.0)**
   - Inspected `tracer.go` of pgx v5.13.0 in the module cache directly.
   - Verified facts used in chapter 23:
     - `pgx.QueryTracer` exposes `TraceQueryStart(ctx, conn, TraceQueryStartData) context.Context` and `TraceQueryEnd(ctx, conn, TraceQueryEndData)`, attached via `cfg.ConnConfig.Tracer`.
     - `TraceQueryStartData` contains `SQL` and `Args`; Meridian intentionally ignores `Args` so card data, names, and evidence text never enter trace storage.

5. **Prometheus Official Documentation & `github.com/prometheus/client_golang` v1.24.1**
   - Metric types: https://prometheus.io/docs/concepts/metric_types/
   - Naming: https://prometheus.io/docs/practices/naming/
   - Instrumentation & cardinality: https://prometheus.io/docs/practices/instrumentation/
   - Alerting: https://prometheus.io/docs/practices/alerting/
   - Verified facts used in chapter 23:
     - Counter is monotonically increasing (resets to zero on process restart); Gauge can arbitrarily go up and down; Histogram counts observations in configurable buckets.
     - Metric names should include unit and type suffixes (`_total`, `_seconds`, `_bytes`) because PromQL queries and alerts are often read as plain YAML without interactive UI metadata.
     - Cardinality guidance: Prometheus recommends keeping metric cardinality low (generally under 10 per metric, investigating alternatives above 100) and never placing unbounded identifiers such as user IDs, dispute IDs, or merchant IDs into metric labels.
     - Alerting guidance (referencing Rob Ewaschuk's observations at Google): alert on symptoms associated with end-user pain rather than every internal error, keep alerts few and actionable, allow slack for brief blips, and avoid paging when there is nothing to do.
     - `promhttp.HandlerFor(reg, promhttp.HandlerOpts{})` serves an isolated `prometheus.NewRegistry()` cleanly without touching the global registry.

## Real-world system numbers

- Every latency, lag, call count, and fault-pinpointing number in chapter 23 comes directly from running `sh modules/track-disputes/measure.sh 23` on this machine, saved verbatim in `modules/track-disputes/out/ch23/nightshift.txt`.
