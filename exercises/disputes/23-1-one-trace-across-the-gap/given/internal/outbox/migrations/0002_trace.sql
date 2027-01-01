-- Carry the W3C traceparent header across the database transaction boundary so the
-- forwarder and every downstream listener continue the same OpenTelemetry trace.
ALTER TABLE outbox ADD COLUMN IF NOT EXISTS traceparent text NOT NULL DEFAULT '';
