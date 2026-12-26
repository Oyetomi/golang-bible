/**
 * What a person decided about the glossary. lib/glossary.mjs merges names that
 * differ only in case, a plural, a hyphen or a spelled-out abbreviation. It
 * can't tell whether two definitions mean the same thing, so those choices are
 * here. tests/glossary.test.mts fails when a line no longer matches a chapter.
 */

/**
 * Different names for one thing. The first name is the one the glossary shows.
 * It doesn't have to appear in a chapter; the others do.
 *
 * @type {string[][]}
 */
export const SAME_TERM = [
  ["//go:embed", "//go:embed (Go 1.16+)", "//go:embed / embed.FS"],
  ["Allocations per operation (allocs/op)", "allocs/op"],
  ["any (the empty interface)", "any"],
  ["At-least-once delivery", "At-least-once", "At-least-once delivery and receiver dedup"],
  ["Attestation", "attestation (in-toto and DSSE)"],
  ["Backpressure", "Backpressure (bounded concurrency)"],
  ["Benchmark", "Benchmark (testing.B)"],
  ["BFS (breadth-first search)", "BFS — breadth-first search (level-order)"],
  ["Config precedence", "Config precedence (flags > env > file > default)"],
  ["Connection pool (*sql.DB)", "database/sql connection pool"],
  ["context.Context", "Context", "context.Context — cancellation signal"],
  ["Deadline", "deadline / timeout", "Context deadline"],
  ["DFS (depth-first search)", "DFS — depth-first search (pre / in / post-order)"],
  ["Error wrapping", "Wrapped error"],
  ["Fail closed and fail open", "Fail-closed"],
  ["Fuzz test", "Fuzzing (testing.F)"],
  ["Golden file", "Golden-file test"],
  ["Happens-before", "Happens-before edge"],
  ["HSTS (Strict-Transport-Security)", "HSTS", "Strict-Transport-Security (HSTS)"],
  ["Idempotency", "Idempotent", "Idempotency (idempotency key)"],
  ["IDOR / BOLA", "BOLA / IDOR"],
  ["Intercepting proxy", "Intercepting (MITM) proxy"],
  ["Interface", "interface (consumer-defined)"],
  ["Lease", "Lease (TTL)"],
  ["Map iteration order", "Map iteration is unordered"],
  ["map[T]struct{} as a set", "map[T]struct{} — the Go set"],
  ["Migration", "Migration (schema versioning)"],
  ["Monotonic clock", "Monotonic clock reading"],
  ["OAuth", "OAuth (Open Authorization)", "OAuth 2.0 — delegated authorization"],
  ["OAuth state", "state (OAuth CSRF binding)"],
  ["Optimistic locking", "Optimistic locking (compare-and-set)", "Optimistic concurrency control"],
  ["Parameterized query", "Parameterized query (SQL injection defense)", "Parameterized query (and why it stops injection)"],
  ["Pessimistic locking", "Pessimistic locking (a mutex)"],
  ["Propagating a context", "propagation"],
  ["Race detector (-race)", "Race detector"],
  ["Request-scoped value", "context value (request-scoped)"],
  ["Round trip (RTT)", "Round-trip / latency"],
  ["TLS fingerprint", "TLS fingerprinting"],
  ["TLS handshake", "TLS / HTTPS handshake"],
  ["Transaction", "Transaction (Tx) — ACID intro", "Transaction (ledger)"],
  ["Transactional outbox", "Outbox"],
  ["Value receiver vs pointer receiver", "Value vs pointer receiver"],
  ["Write-ahead log (WAL)", "Write-ahead logging (WAL)"],
  ["Zombie process", "zombie"],
];

/**
 * One name with more than one meaning. Every list holds the chapters (slugs)
 * that share a further meaning; all other chapters use the first one. The
 * glossary shows each meaning with its chapters.
 *
 * @type {Record<string, string[][]>}
 */
export const DIFFERENT_MEANINGS = {
  // Proof about a client, and a signed statement about a build.
  Attestation: [["supply-chain-sign-attest-admit"]],
  // Goroutines that wait for ever, and transactions that Postgres breaks up.
  Deadlock: [["transactions-consistency"]],
  // Around an HTTP handler, and around a message handler.
  Middleware: [["watermill"]],
  // One lost reply, and one broken part of a larger system.
  "Partial failure": [["distributed-systems-trouble"]],
  // The value a method is called on, and the input of a telemetry pipeline.
  Receiver: [["opentelemetry-collector-custom-processors"]],
  // A database transaction, and a set of postings in a ledger.
  Transaction: [["double-entry-ledgers"]],
};

/**
 * <Define> entries that aren't terms, with the reason they stay out.
 *
 * @type {Map<string, string>}
 */
export const LEFT_OUT = new Map([
  ["What $300/month actually is", "a question about income, not a term"],
  ["What AI actually changed (and didn't)", "an opinion about the bug-bounty market, not a term"],
  ["The compounding loop (what happens after week 8)", "advice for one study plan, not a term"],
  ["Why IDOR is the beginner's money class", "advice; IDOR has its own entry"],
]);
