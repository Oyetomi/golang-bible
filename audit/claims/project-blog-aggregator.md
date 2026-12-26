# Accuracy audit — project-blog-aggregator

Chapter: `content/part-1/23-project-blog-aggregator.mdx` (Tier-3 project chapter — light sweep, internals/version claims only).
REPORT ONLY — no content file was edited. Fixes are proposed, not applied.

This chapter is mostly application architecture (sqlc, auth middleware, cursor pagination, a ticker+semaphore scraper, Redis cache-aside, a test suite). Falsifiable claims are concentrated in the version-attribution callouts and `<UnderTheHood>` boxes. Most are correct; one version/infra fact is confidently wrong.

| Claim (as written) | Verdict | Source | Proposed action |
|---|---|---|---|
| (L819, L931) "`wg.Go` (new in Go 1.25) … increments the counter and launches the goroutine as one operation." | CORRECT | go.dev/doc/go1.25: "The new `WaitGroup.Go` method makes the common pattern of creating and counting goroutines more convenient." | None. |
| (L818, L933) "Go 1.22+: range variables are per-iteration — no capture bug." | CORRECT | Well-established Go 1.22 loopvar change (consistent with the audit landmine list). | None. |
| (L382, QuickCheck) "signal.NotifyContext (Go 1.16+) returns a context.Context that is cancelled when the process receives the specified signal." | CORRECT | `signal.NotifyContext` was added in Go 1.16. | None. |
| (L1085–1087) "Go 1.25 added `testing/synctest` … controlling a fake clock and goroutine scheduling." | CORRECT | go.dev/doc/go1.25: "The new `testing/synctest` package provides support for testing concurrent code … time is virtualized … fake clock"; graduated from the 1.24 `GOEXPERIMENT=synctest`. | None. |
| (L1420, L1426) "The Go race detector (available since Go 1.1) instruments … using ThreadSanitizer (TSan) … programs compiled with `-race` run roughly 2–20x slower and use 5–10x more memory." | CORRECT (since-1.1) / IMPRECISE (overhead numbers) | Race detector shipped in Go 1.1 (correct). Official guidance states ~10x CPU and ~5–10x memory; "2–20x slower" is a wide-but-defensible band, already hedged with "roughly." | Leave; optionally tighten "2–20x" toward the commonly cited ~10x. Not a defect. |
| (L869) "io.ReadAll is noticeably faster in Go 1.26 due to a more efficient internal buffer growth strategy — prefer it over **ioutil.ReadAll (removed in 1.16)**." | WRONG (two issues) | pkg.go.dev/io/ioutil: "**Deprecated:** As of Go 1.16 … those implementations should be preferred"; package is still present in the stdlib as of Go 1.26 — **deprecated, not removed**. The "io.ReadAll faster in Go 1.26" sub-claim is UNVERIFIABLE (no fetchable go1.26 source). | Fix "removed in 1.16" → "deprecated in Go 1.16 (still present, but use `io.ReadAll`)". Downgrade/drop the "faster in Go 1.26" perf claim. |

## Notes
- The same "io.ReadAll faster in Go 1.26" line appears in multiple chapters; flag consistently as UNVERIFIABLE wherever it occurs.
- Architecture-level claims (cache-aside vs authoritative data, ON CONFLICT DO NOTHING idempotency, cursor vs offset pagination, semaphore-as-counting-channel) are conceptually correct and out of scope for an internals sweep.
- CORRECT (verified) count: 4 (`wg.Go` 1.25; `testing/synctest` 1.25; loopvar 1.22; race detector since 1.1).

Sources fetched:
- https://go.dev/doc/go1.25
- https://pkg.go.dev/io/ioutil

Flags proposed for human review: 1 — line 869 ("ioutil.ReadAll removed in 1.16" WRONG → deprecated-not-removed; plus UNVERIFIABLE Go 1.26 perf sub-claim).
Content file edited: no.

## Proofread pass updates (2026-12-25)

| Claim / check | Verdict | Source / verification | Status |
|---|---|---|---|
| Prior audit flag: "`io.ReadAll` faster in Go 1.26 … `ioutil.ReadAll` (removed in 1.16)" | Not present in rebuilt chapter (`go doc io/ioutil.ReadAll` on Go 1.27.4 confirms deprecated since Go 1.16, not removed) | `content/part-1/23-project-blog-aggregator.mdx` grep (0 matches for `ioutil` / `ReadAll`) | ALREADY FIXED |
| `<CodeWalk title="internal/api/api.go">` step 4 (`119-159`) and step 5 (`161-180`) line ranges | WRONG — step 4 missed closing `}` at L160; step 5 included blank L161 and unrelated `func decode` at L180 instead of `encodeCursor`/`decodeCursor` (`162-178`) | Exact 1-based line count of fenced `internal/api/api.go` block | FIXED |
| Base64 cursor claim (L516, L744): "base64 … so clients … can't construct their own" | WRONG — base64 is encoding, not encryption or authentication; clients can decode and craft cursors | RFC 4648 (`go doc encoding/base64.RawURLEncoding`) & code inspection of `decodeCursor` | FIXED |
| HeroCard (L14) & ExecTimeline (L50): "every route behind API-key auth" vs `api.go` L566 ("the only public route" `POST /v1/accounts`) | INCONSISTENT — `POST /v1/accounts` is intentionally public | Internal consistency check against `api.go` `NewRouter` | FIXED |
| L194: "Gator writes it by hand in one small file, so every query is visible in the chapter" | WRONG — `internal/store/store.go` is omitted from the chapter (only schema, keyset clause, and `store_test.go` are shown) | Full-file inspection of `content/part-1/23-project-blog-aggregator.mdx` | FIXED |
| `<CodeWalk title="internal/scraper/scraper.go">` step 4: "blocking while all 3 are taken" on `sem := make(chan struct{}, s.workers)` | INCONSISTENT — `scraper.go` parameterizes `s.workers` (5 in `main.go`, 3 only in the illustration/test) | Code inspection of `scraper.go` and `main.go` | FIXED |
| L1246: "Writing them paid off twice:" followed by only one bug | INCONSISTENT — dangling count | Prose inspection; updated to "right away" + RFC 9110 §15.5.2 reason | FIXED |
| Exercise 3 (L2002): second singleflight query window ("arrives after the first query finished but before the cache write lands") | IMPRECISE — `SetFirstPage` runs inside `group.Do`, so a second query starts only if a request missed the cache before `SetFirstPage` landed and entered `group.Do` after the first flight returned; added `context.WithoutCancel` (Go 1.21+) explanation | Trace of `loadFirstPage` + `go doc context.WithoutCancel` | FIXED |
| Exercise 4 (L2038): `release, err := s.hosts.acquire(...)` and `defer release()` without noting `err != nil` check | SAFETY GAP — `acquire` returns `nil` `release` on `ctx.Done()`, which panics if deferred before checking `err` | Inspection of `hostLimiter.acquire` | FIXED |
| GoPlayground #2 (L749–799) missing printed output block; all 3 GoPlaygrounds + PredictLab + `parseDate`/`normalizeURL` tests + Lab starter/solution | Verified on Go 1.27.4 (`go run` / `go test` / `-race`): GoPlayground #1 and #3 outputs match verbatim; added captured Go 1.27.4 output under GoPlayground #2; Lab starter fails 3/4 checks (no `ALL CHECKS PASS`), solved Lab prints `ALL CHECKS PASS` under `-race` | Local execution on `go1.27.4 darwin/arm64` | FIXED / Verified |
| `crypto/rand.Text()` (Go 1.24, 26 base32 chars = 130 bits), `testing.B.Loop` (Go 1.24), `sync.WaitGroup.Go` (Go 1.25), `http.DefaultClient` (0 timeout), `signal.NotifyContext`, `time.RFC3339` | CORRECT (tightened `PredictLab` note to include `MST` in reference time and "Atom feeds" nuance) | `$GOROOT/src/crypto/rand/text.go`, `go doc`, `https://go.dev/doc/go1.24`, `https://go.dev/doc/go1.25` | Verified |
| `go-redis/v9` defaults (5s `DialTimeout`, 3 `MaxRetries`) | CORRECT | `github.com/redis/go-redis/v9` `Options` defaults | Verified |
| PostgreSQL `DESC` default `NULLS FIRST`, `NULL < $1` falsy, row-wise `(p.published_at, p.id) < ($2, $3)` | CORRECT | PostgreSQL docs (`ORDER BY` / Row-wise Comparison) | Verified |
| HTTP 401 requires `WWW-Authenticate` header | CORRECT | RFC 9110 §15.5.2 | Verified |
| Go race detector overhead ("2–20× slower" and "5–10× more memory") | CORRECT (added "5–10× more memory" and CI reason) | `https://go.dev/doc/articles/race_detector` | Verified / FIXED |

