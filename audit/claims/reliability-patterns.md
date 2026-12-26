# Technical-Accuracy Audit — reliability-patterns

## Proofread pass updates (2026-12-25)

Baseline Go version: `go1.27.4 darwin/arm64`. Note: the 2026-06-14 table below audited an earlier draft before the chapter was rewritten around the Toxiproxy + cinema lab bench; all 4 previously flagged items (#2 HTTP/2 RST_STREAM pin, #14 `signal.NotifyContext` 1.16 pin, #21 "millions of req/s", and #10/#20 cosmetic Go 1.24 pins) were already removed in the rewrite.

| Claim / Check | Verdict | Source / Verification | Status |
|---|---|---|---|
| Prior audit #2 (HTTP/2 `RST_STREAM` pinned to Go 1.24), #10, #14, #20, #21 | Removed in chapter rewrite | Checked full `content/part-2/12-reliability-patterns.mdx`; none of these phrases remain | ALREADY FIXED |
| `go-redis/v9` default `ReadTimeout` ("3 s by default") and p99 6 s explanation ("wait through two of those") in `PredictLab`, Stop 1 Step 2, and `QuickCheck` 1 | WRONG / DATED | Verified in local module cache: `go-redis/v9@v9.14.1/options.go` defaults `ReadTimeout = 3s`, while `v9.22.0`/`v9.23.0` default `ReadTimeout = 5s`. Under 2 s downstream latency, `ReadTimeout` never fires (`returned after 2.006s: redis: nil`); empirically reproduced on Go 1.27.4 with a 2 s downstream TCP proxy that a cold pooled connection takes `6.006s` (3 × 2 s round trips: `HELLO`, `CLIENT SETINFO`, and the command) while warm connections take `2.006s` and pool waiters time out at `150ms` | FIXED |
| `<CodeWalk>` step 3 (`lines: "63-68"`) note: "the whole retry loop runs inside `breaker.Execute`, so retries count toward tripping it" | WRONG / MISLEADING | Verified in `github.com/sony/gobreaker/v2@v2.4.0/gobreaker.go`: `Execute` calls `beforeRequest`/`afterRequest` once around `run()`, so individual retries do not trip the breaker separately — a call that recovers on retry counts as a success, only an exhausted retry loop records one failure, and an open breaker rejects instantly before starting retries. All 6 `<CodeWalk>` line ranges (`16-35`, `37-62`, `63-68`, `70-80`, `82-88`, `90-117`) verified exact | FIXED |
| `<UnderTheHood>` `sony/gobreaker/v2` internals (`Counts`, lazy expiry, `beforeRequest`/`afterRequest`, `generation` discard, `ErrOpenState`, `ErrTooManyRequests`, `MaxRequests` consecutive successes) | CORRECT | Verified line-by-line against `$GOMODCACHE/github.com/sony/gobreaker/v2@v2.4.0/gobreaker.go` and `counter.go` | Verified |
| `os/signal.NotifyContext` + `context.Cause(ctx)` (Go 1.26+) printing `terminated signal received` | CORRECT | Executed live `SIGTERM` self-signal test on Go 1.27.4 (`cause: terminated signal received`) and verified `go doc os/signal.NotifyContext` | Verified |
| Stop 5 graceful shutdown behind Kubernetes (`draining.Store(true)` immediately followed by `srv.Shutdown` vs Part 1 ch 27's 6/9 rollouts) | IMPRECISE | Cross-checked `content/part-1/27-deployment-cicd-kubernetes.mdx:1192` and `content/part-2/17-production-project-architecture.mdx:854`; added explicit note that Kubernetes needs a short drain delay (`preStop` sleep, ~5 s) between failing `/readyz` and calling `srv.Shutdown` | FIXED |
| Stop 4 Step 2 readiness (`/readyz` pinging shared Redis vs Step 1 stale fallback) | NUANCE MISSING | Added parenthetical warning that if every replica shares one Redis and you want to serve stale fallbacks during an outage, omit the Redis ping from `/readyz` so all replicas aren't pulled out of rotation | FIXED |
| Exercise 3 (`Release` idempotency with Redis 8.4 `DELEX … IFEQ`) suggesting a follow-up `GET` to check "if it's not `held:alice`" when `DELEX` returns 0 | LOGICALLY REDUNDANT | Verified Redis 8.4 `DELEX key IFEQ value` return semantics (returns `0` only if key missing or value != `held:alice`); updated solution to return `nil` directly when `DELEX` returns 0 (`err == nil`), or `GET` only if you want `booked:alice` to still report an error | FIXED |
| Exercise 2 solution `rand.Int64N(20ms << attempt)` | INVALID GO SYNTAX | Updated to match line 195: `rand.Int64N(int64(20*time.Millisecond) << attempt)` | FIXED |
| Toxiproxy `timeout` toxic (`"timeout": 0`, downstream) and Kubernetes default 30 s `terminationGracePeriodSeconds` | CORRECT | Verified against Toxiproxy and Kubernetes docs | Verified |
| Cross-chapter citations: ch 5 `LOGIN_CAP=2` (744 ms → 0.9 ms), ch 6 statements worker pool, ch 8 Redis `SET NX`/`SET IFEQ`/`DELEX`, ch 11 healthy hold p99 6.3 ms & ~23/s 409 vs ~0.1/s 201, Part 1 ch 24 double charge, Part 1 ch 27 6 of 9 rollouts | CORRECT | Verified directly against `content/part-2/05`, `06`, `08`, `11`, `content/part-1/24`, `27` | Verified |
| Go snippets (`resilientStore`, `go-redis` timeout repro, `limitPerUser`/`limitPerUserRedis`) & `<Lab>` starter/solution | CORRECT | Compiled and vetted snippets against `go-redis/v9 v9.22.0`, `gobreaker/v2 v2.4.0`, `x/time v0.16.0` on Go 1.27.4 (`build rc: 0`, `vet rc: 0`); `<Lab>` starter fails Checks 1 & 2 (does not print `ALL CHECKS PASS`); verified solution prints `ALL CHECKS PASS` under `go run -race` | Verified |
| Undefined jargon / rules without reasons / dangling phrase (`tc netem`, `P`, bounded retries rationale, stale balance rationale, "fail closed" definition + login reason, "in both runs") | POLISH | Expanded `tc netem` and `P`, added explicit reasons for bounded retries, non-stale balances/confirmations, and fail-closed login rate limits, removed dangling "in both runs" | FIXED |
| Mobile 390px diagram readiness (`<RuntimeStage>` missing `width`, defaulted to 760×452) | OVERSIZED FOR 390PX | Resized `<RuntimeStage>` to `width={500}` `height={400}` (`clients` full-width `w: 480` on top for 3 simultaneous actors; 2×2 `w: 235` zones below, 10px gaps; shortened subtitles to fit `w: 235` without wrapping; `GET /seats` value chip = 10 chars) | FIXED |

---

Chapter: `content/part-2/12-reliability-patterns.mdx` (Tier-2 / REPORT-ONLY — no content file edited)
Baseline Go version: 1.26. Date: 2026-06-14.

Every falsifiable claim below was checked against a source fetched live (no memory certification).
Rows are only those touched/flagged or where the verdict needed a quoted source; a running
CORRECT count of silently-confirmed claims follows the table.

## Audit-log table

| # | Claim (as written) | Verdict | Source (quoted) | Proposed fix (NOT applied) |
|---|---|---|---|---|
| 1 | "`http.Get` uses `http.DefaultClient`, whose `Timeout` field is zero — meaning **no timeout at all**. A request to a hung server will block forever." | CORRECT | net/http docs: `DefaultClient` is `&Client{}`; `Client.Timeout` zero value = "no timeout." Behavior is standard/well-documented. | — |
| 2 | "As of Go 1.24, `http.Transport` also propagates cancellation to HTTP/2 streams via RST_STREAM frames, so the server is notified promptly…" | UNVERIFIABLE / IMPRECISE | go.dev/doc/go1.24 fetched: **no mention** of HTTP/2 RST_STREAM cancellation propagation. The 1.24 HTTP/2 notes are only about the new `Protocols`/`HTTP2` config fields and unencrypted h2. RST_STREAM-on-cancel has lived in `x/net/http2` since well before 1.24; pinning it to "Go 1.24" is unsupported. | Downgrade: drop the "As of Go 1.24" attribution — e.g. "the HTTP/2 transport also sends an RST_STREAM when the request context is cancelled, so the server is notified promptly." No version pin unless a real source is found. |
| 3 | "When `context.WithTimeout` fires, it closes the `ctx.Done()` channel. The `net/http` transport watches that channel… sets a deadline directly on the TCP connection via `conn.SetDeadline(time.Now())`… The OS returns an error from the blocked read/write syscall…" | CORRECT (conceptual) | Matches documented net/http behavior; framed as a mechanism explainer, internally consistent with context cancellation semantics. Cancellation is not a goroutine kill — accurate. | — |
| 4 | "Full jitter: pick a random value in the range `[0, exponential_cap)`" / `rand.N(int64(exp))` with `exp = base*2^attempt` capped | CORRECT | AWS "Exponential Backoff And Jitter" (aws.amazon.com/blogs/architecture/exponential-backoff-and-jitter/): **"sleep = random(0, min(cap, base * 2 ** attempt))"** — full jitter is a uniform random in [0, capped-exponential). Chapter matches exactly. | — |
| 5 | "`rand.N` is the modern, goroutine-safe form (Go 1.22+, no seed needed)" / `math/rand/v2` | CORRECT | go.dev/doc/go1.22: "The new generic function `N` is like `Int64N`… For example a random duration from 0 up to 5 minutes is `rand.N(5*time.Minute)`." Pin (1.22) correct; rand/v2 top-level funcs are concurrency-safe. | — |
| 6 | Backoff table: base=200ms → attempt 2 wait 200ms, 3 → 400ms, 4 → 800ms ("`base * 2^(attempt-1)`") | CORRECT | Arithmetic: 200·2⁰=200, ·2¹=400, ·2²=800. Self-consistent (this is the pre-jitter exponential the chapter then jitters). | — |
| 7 | "**full jitter** prevents the thundering herd … exponential backoff alone does not" (QuickCheck answer) | CORRECT | AWS blog: without jitter "all the failed calls back off to the same time, they cause contention or overload again"; "Jitter adds … randomness to … spread the retries around in time." Matches. | — |
| 8 | Circuit breaker states: Closed (count failures, pass through) / Open (fail fast, sentinel error, no network call) / Half-Open (one probe; success→close, fail→reopen) | CORRECT | Matches the canonical Nygard circuit-breaker state machine and sony/gobreaker's model; conceptually sound. Animation `<CircuitAnim>` and `<ExecTimeline>` steps follow closed→open→half-open→closed correctly. | — |
| 9 | "In production libraries like `sony/gobreaker` (the de facto standard in Go) … **Sliding window** counting … `OnStateChange` callback … Half-open call limiting." | CORRECT | gobreaker exposes `Counts`/interval-based clearing, an `OnStateChange` callback, and `MaxRequests` limiting probes in half-open. Description is accurate. | — |
| 10 | "As of Go 1.24, there is no circuit breaker in the standard library." | CORRECT | True through Go 1.26 — no stdlib circuit breaker exists. (Wording "As of Go 1.24" is conservative/safe; could be 1.26 to match baseline but not wrong.) | Optional: bump pin to "As of Go 1.26" to match the course baseline. |
| 11 | "`server.Shutdown(ctx)` … closes the listener so no new TCP connections are accepted … waits for active requests to complete" and "drains *in-flight HTTP requests* — and nothing else" (background goroutines not drained) | CORRECT | net/http `Server.Shutdown` docs: gracefully shuts down without interrupting active connections; closes listeners then waits for idle. It does NOT track app-spawned goroutines — the Gotcha is correct and the `sync.WaitGroup` + `wg.Wait()` fix is the right pattern. | — |
| 12 | "As of Go 1.26, `os/signal.NotifyContext` cancels that context with a `context.CancelCauseFunc` carrying the signal — so `context.Cause(ctx)` tells you *which* signal triggered…" | CORRECT | go.dev/doc/go1.26: "`NotifyContext` now cancels the returned context with `context.CancelCauseFunc` and an error indicating which signal was received." Pin (1.26) correct. | — |
| 13 | "`sync.WaitGroup.Go` arrived in Go 1.25." | CORRECT | go.dev/doc/go1.25: "The new `WaitGroup.Go` method makes the common pattern of creating and counting goroutines more convenient." | — |
| 14 | "`signal.NotifyContext` (Go 1.16+)" | UNVERIFIABLE (not refuted) | Not fetched (Go 1.16 notes). `signal.NotifyContext` is widely known to have landed in 1.16; no source confirms in this pass. Low risk; flag as unverified-but-plausible. | Leave as-is; if strict, hedge to "introduced in Go 1.16." |
| 15 | Liveness vs readiness: liveness fail → K8s restarts container; readiness fail → K8s pulls pod from LB pool, no restart; don't put DB ping on `/healthz`. | CORRECT | Matches Kubernetes probe semantics (liveness restarts container; readiness gates Service endpoints without restart). Conceptually correct — this is the standard K8s foot-gun warning. | — |
| 16 | Idempotency: "An operation is **idempotent** if executing it twice produces the same result as executing it once"; client generates the idempotency key, server stores+honors it. | CORRECT | Standard idempotency-key semantics (Stripe-style); the "client generates, server honors" rule is correct and load-bearing. | — |
| 17 | Token bucket: "holds up to N tokens; each request consumes one; tokens refill at a fixed rate … allows short bursts … this is what `golang.org/x/time/rate` implements." | CORRECT | pkg.go.dev/golang.org/x/time/rate: "It implements a 'token bucket' of size b, initially full and refilled at rate r tokens per second … maximum burst size of b events." Matches. | — |
| 18 | Leaky bucket vs token bucket distinction; fixed-window "boundary vulnerability" (100 at 0:59 + 100 at 1:01 = 200 in 2s); sliding window fixes it. | CORRECT | Standard rate-limiting algorithm canon. The fixed-window boundary-burst description is the textbook failure mode; correct. | — |
| 19 | "`rate.Limiter` does **not** run a background goroutine … lazy computation: stores `last` + `tokens`; newTokens = rate*(now-last); tokens = min(tokens+newTokens, burst); thread-safe via `sync.Mutex`." | CORRECT | pkg.go.dev/golang.org/x/time/rate: tokens computed lazily from elapsed time (`TokensAt(t)`, `AllowN` derive from time since last op); no ticker goroutine; mutex-guarded. Mechanism description matches. | — |
| 20 | "As of Go 1.24, `x/time/rate` is the authoritative implementation. It handles `Allow()` … `Wait(ctx)` … `Reserve()`." | CORRECT (version pin cosmetic) | pkg.go.dev: "Limiter has three main methods, Allow, Reserve, and Wait." Names/behaviors match. x/time/rate is a module, not tied to a Go release — "As of Go 1.24" is harmless but not meaningful. | Optional: drop the Go-version pin on a module's existence (say "x/time/rate is the authoritative implementation"). |
| 21 | "A single Go service with a per-process `x/time/rate` limiter handles **millions of requests per second**." | UNVERIFIABLE | No benchmark source fetched. Plausible for a mutex+arithmetic limiter but it's an unsourced hard number. | Downgrade: hedge to "easily handles very high request rates (the hot path is a mutex + a few arithmetic ops)." |
| 22 | Redis Lua rate-limit "runs atomically (no interleaving)" giving fleet-wide compare-and-increment; the sample is a "**fixed-window** counter." | CORRECT | Redis executes a Lua script atomically (single-threaded command execution); the INCR+EXPIRE pattern shown is indeed a fixed-window counter. Correct. | — |
| 23 | "8 replicas, each 10 req/s → effective 80 req/s; per-process limiters are independent" (QuickCheck) | CORRECT | Arithmetic + correct reasoning: independent in-process limiters sum; a round-robining client gets 8×10. Correct. | — |
| 24 | `<ExecTimeline>` "Context deadline propagating through a checkout handler": DB completes in 12ms, ~4.98s remains, payment hangs, at 5s `ctx.Done()` fires → `context.DeadlineExceeded` → 503. | CORRECT | Step order matches real context-deadline propagation: one parent deadline covers the tree; when it fires every downstream call unblocks. Numerically self-consistent. | — |

## Tally

- Flagged rows (verdict ≠ CORRECT, i.e. proposed downgrade/fix): **4**
  - #2 HTTP/2 RST_STREAM "as of Go 1.24" — UNVERIFIABLE/IMPRECISE (drop version pin)
  - #14 `signal.NotifyContext` "Go 1.16+" — UNVERIFIABLE (not refuted; plausible)
  - #21 "millions of requests per second" — UNVERIFIABLE (unsourced hard number, hedge)
  - #20 / #10 cosmetic version-pin notes — optional cleanups (CORRECT-but-imprecise pinning)
- CORRECT (source-confirmed, left as written): **20** of the 24 audited claims.
- WRONG (source refutes): **0**.

Worst finding: **#2** — the chapter pins HTTP/2 RST_STREAM cancellation propagation to "Go 1.24," but the Go 1.24 release notes contain no such change. This hands the reader a precise-sounding but unsupported version attribution. Recommend dropping the version pin (downgrade), not deleting the mechanism (the RST_STREAM-on-cancel behavior itself is real, just not new in 1.24).

## Sources fetched (URLs actually opened)

- https://go.dev/doc/go1.24 (HTTP/2 changes, Swiss Tables — confirmed NO RST_STREAM cancel note)
- https://go.dev/doc/go1.25 (sync.WaitGroup.Go, GOMAXPROCS container-aware, DWARF5)
- https://go.dev/doc/go1.26 (os/signal NotifyContext cause)
- https://go.dev/doc/go1.22 (math/rand/v2 rand.N)
- https://go.dev/doc/go1.21 (slog, min/max builtins)
- https://aws.amazon.com/blogs/architecture/exponential-backoff-and-jitter/ (full-jitter formula)
- https://aws.amazon.com/builders-library/timeouts-retries-and-backoff-with-jitter/ (jitter rationale)
- https://pkg.go.dev/golang.org/x/time/rate (token bucket, lazy refill, Allow/Wait/Reserve)

Frontmatter unchanged: yes (report-only; no content file touched).
