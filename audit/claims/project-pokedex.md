# Accuracy audit — project-pokedex

## Proofread pass updates (2026-12-25)

Checked against Go 1.27.4 (`go1.27.4 darwin/arm64`, `$GOROOT/src`, `$GOROOT/api/go1.2*.txt`, `$GOROOT/doc/go_spec.html`), runnable temp-dir executions, and primary docs (`go.dev`, `pokeapi.co`). Note: the chapter was rebuilt since the earlier Tier-3 sweep below, so the prior L628 (`io.ReadAll` Go 1.26) and L949 (Go 1.23 ticker GC) lines were already removed before this pass.

| Claim / item checked | Verdict | Source / verification | Status |
|---|---|---|---|
| Prior audit L628 ("As of Go 1.26, `io.ReadAll` is faster") & L949 (Go 1.23 ticker GC) | No longer present in rebuilt chapter | Inspected `content/part-1/17-project-pokedex.mdx` | ALREADY FIXED |
| (L534) "`json.Unmarshal(body, &page)` ... Given a copy, it would fill the copy and you'd see nothing." | INCORRECT — `json.Unmarshal` rejects non-pointers and returns `InvalidUnmarshalError` | `go doc encoding/json.Unmarshal`; verified in Go 1.27.4 (`json: Unmarshal(non-pointer main.S)`) | FIXED |
| (L746) Pre-1.27 function signature `fetchJSON[T any](ctx, c *PokeClient, url string)` | INCORRECT Go syntax (`ctx` typed as `*PokeClient`, missing `context.Context`) | Go language spec parameter list typing | FIXED |
| (L200–201) Init-cycle compiler error referred to `help` instead of `commandHelp` | INCONSISTENT with `commandHelp` used throughout the chapter | Confirmed exact Go 1.27.4 compiler output (`commands refers to commandHelp`) | FIXED |
| (L707) `client.go` doc comment called `fetchJSON` "the one place that talks to the network", contradicting Step 4 (`download` touches the network) | INCONSISTENT; Step 3 CodeWalk range `47-62` also omitted its doc comment | Checked lines 1–79 inside `<CodeWalk>` (`45-62` aligns with Steps 1, 2, 4; line numbers 22, 34, 75–78 preserved) | FIXED |
| (L1131–1135) `<UnderTheHood>` `sync.Mutex` layout (`state` word -> 32-bit `int32` field + `uint32` `sema`), multi-core spinning (`internal_sync_runtime_canSpin`), and 1 ms starvation threshold (`starvationThresholdNs = 1e6`) | Mostly correct; refined "state word" -> "32-bit integers: a state field", noted multi-core spinning condition, added why not to rely on 1 ms | `/usr/local/go/src/sync/mutex.go`, `/usr/local/go/src/internal/sync/mutex.go`, `/usr/local/go/src/runtime/proc.go` (Go 1.27.4) | FIXED / Verified |
| (L1219–1221) `TestSecondFetchComesFromCache` ignored errors returned by `commandMap`/`commandMapb` | BUG — an error on page 2 could skip a network hit and falsely pass `hits == 2` | Inspected and ran full assembled `pokedex` test suite with `go test -race -v ./...` | FIXED |
| (L1323) Race detector described as reporting "two goroutines touching the same memory without synchronisation" (omitted "at least one write") | IMPRECISE — concurrent reads without synchronisation are not a data race | Go Memory Model / Go Data Race Detector (`https://go.dev/doc/articles/race_detector`) | FIXED |
| (L1329) `go test -race -v -run TestMap ./...` commented `# one test, with each subtest's name` | INCONSISTENT — `TestMapWalksThePages` has no subtests; `TestCleanInput` has subtests | Verified with `go test -race -v ./...` | FIXED |
| (L1623–1637) Exercise 5 `LRU.Add` panicked on nil `c.order.Back()` when `max <= 0` | BUG — `New(0).Add(...)` dereferenced nil `*list.Element` | Added `if c.max <= 0 { return }` guard and verified with `go test -race` | FIXED |
| (L746) Generic methods (`func (c *PokeClient) fetchJSON[T any](...)`) new in Go 1.27 | CORRECT | `/usr/local/go/doc/go_spec.html` (`MethodDecl = "func" Receiver MethodName [ TypeParameters ] Signature [ FunctionBody ] .`); compiled and ran in Go 1.27.4 | Verified |
| (L1321) `sync.WaitGroup.Go` (Go 1.25), (L1516) `testing/synctest` (Go 1.25) + deadlock message, (L1361) `math/rand/v2` (Go 1.22, auto-seeded, `IntN(n)` panics if `n <= 0`), (L1418) `maps.Keys`/`slices.Sorted` (Go 1.23), (L1508) `url.Values.Encode` sorts by key | CORRECT (added Go 1.22 / Go 1.23 version pins where missing) | `/usr/local/go/api/go1.22.txt`, `go1.23.txt`, `go1.25.txt`; `go doc`; ran `synctest` leak test confirming exact message `deadlock: main bubble goroutine has exited but blocked goroutines remain` | Verified |
| All 4 `<GoPlayground>` programs + `<PredictLab>` + `<Lab>` starter/fix | Starter fails (`FAIL` check 2 + `fatal error: concurrent map read and map write`); fixed Lab prints `ALL CHECKS PASS` and passes `-race`; all playground outputs match text verbatim | Executed on Go 1.27.4 in temp dirs | Verified |
| PokeAPI v2 schema (`location-area`, `pokemon_encounters`, `pikachu` `base_experience: 112`) | CORRECT | Verified via PokeAPI v2 docs/responses | Verified |

---

Chapter: `content/part-1/17-project-pokedex.mdx` (Tier-3 project chapter — light sweep, internals/version claims only).
REPORT ONLY — no content file was edited. Fixes are proposed, not applied.

This chapter is mostly application code (REPL, typed API client, TTL cache, httptest suite). The only falsifiable internals/version claims are in the `<UnderTheHood>` boxes. All were checked against fetched primary sources; the mutex internals and ticker-GC claims are correct.

| Claim (as written) | Verdict | Source | Proposed action |
|---|---|---|---|
| (L941) "`sync.Mutex` is a two-word struct: a `state` int32 and a `sema` uint32." | CORRECT | `internal/sync/mutex.go` @ go1.25.0: `type Mutex struct { state int32; sema uint32 }` (relocated from `sync` to `internal/sync` in Go 1.25, but fields/layout unchanged) | None. (Optional nicety: note the struct now lives in `internal/sync` since 1.25 — not required for correctness.) |
| (L945) "**Starvation mode** (added in Go 1.9 … ): if a goroutine has been waiting for more than 1 ms, the mutex enters starvation mode … The 1 ms threshold is an implementation detail" | CORRECT (1 ms verified); version pin UNVERIFIED | `internal/sync/mutex.go` @ go1.25.0: `starvationThresholdNs = 1e6` (= 1 ms); starvation-mode comment confirms front-of-queue handoff after ~1 ms. "added in Go 1.9" not pinned to a fetched 1.9 source. | Leave as-is. The 1 ms value and mechanism are source-confirmed; the "Go 1.9" attribution is historically accurate and the chapter already hedges the threshold as "an implementation detail." Low risk — no change needed. |
| (L949) "Since Go 1.23, unreachable tickers can be garbage-collected" | CORRECT | go.dev/doc/go1.23: "`Timer`s and `Ticker`s that are no longer referred to by the program become eligible for garbage collection immediately, even if their `Stop` methods have not been called." | None. |
| (L628) "As of Go 1.26, `io.ReadAll` is faster than earlier releases … " | UNVERIFIABLE | No fetchable primary source (go1.26 release notes not reachable / Go 1.26 forward-looking). | Downgrade the confident "As of Go 1.26, `io.ReadAll` is faster" to a hedge or drop the perf claim; keep the (correct) advice to prefer the streaming decoder. Soft flag only — not load-bearing. |
| (L624) "decode JSON `null` into a `*string`, Go sets the pointer to `nil` … This has worked this way since Go 1.0" | CORRECT (and explicitly hedged) | Standard `encoding/json` semantics; null → nil pointer. | None. |

## Notes
- Application-code correctness (cache mutex usage, httptest patterns, atomic counter rationale, `context.Background()` in a REPL) is sound and out of scope for a Tier-3 internals sweep — no Go-mechanics errors found.
- CORRECT (verified) count: 3 (mutex two-word layout; 1 ms starvation threshold; ticker GC since 1.23).

Sources fetched:
- https://raw.githubusercontent.com/golang/go/go1.25.0/src/internal/sync/mutex.go
- https://go.dev/doc/go1.23

Flags proposed for human review: 1 — the "As of Go 1.26 io.ReadAll is faster" line (UNVERIFIABLE; downgrade).
Content file edited: no.
