# Claims Audit: `appendix/17-mistakes-concurrency.mdx` (`mistakes-concurrency`)

## Proofread pass (2026-12-26, Go 1.27.4)

### Verified claims
- **Go 1.25–1.27 runtime & stdlib APIs**: Verified in `$GOROOT/api/go1.25.txt` (`runtime.SetDefaultGOMAXPROCS`, `testing/synctest`) and `$GOROOT/src/runtime/pprof/pprof.go:193-197,796-798` (`goroutineleak` profile built in on Go 1.27; `writeGoroutineLeak` calls `runtime_goroutineLeakGC()`).
- **All 3 `<CodeWalk>` line ranges**: Counted exact 1-indexed lines for `Account.Deposit`, `handler(fixed bool)`, and `leaky`/`fixed` — all exact.
- **`sync.Cond` `Donation` snippet**: Verified termination (no missed-wakeup deadlock because `d.balance` reaches 15 under lock and every step calls `Broadcast()`).

### Fixes applied
1. **Cross-chapter definition alignment (`<Define term="Goroutine leak">`, line 419)**: Aligned with `part-1/04:607` — added `I/O` blocking case, noted the garbage collector cannot collect a live or parked goroutine, expanded `Out-Of-Memory (OOM)` and `file descriptors (FDs)`, and noted `/debug/pprof/goroutine` + Go 1.27's built-in `/debug/pprof/goroutineleak`.
2. **Stop 6 `<UnderTheHood>` (`goroutineleak` GC trigger)**: Corrected the false claim that ordinary `runtime.GC()` triggers leak detection; `pprof.Lookup("goroutineleak").WriteTo(...)` itself runs the specialized `runtime_goroutineLeakGC()` mark pass (`$GOROOT/src/runtime/pprof/pprof.go:798`).
3. **Stop 6 `<ConceptCard label="#69 append races">`**: Clarified that a copied `[]T` header races on the shared backing array, and also on the slice header itself when goroutines share the same slice variable.
4. **Stop 2 `<RaceAnim>` title**: Changed `"no lock"` -> `"no compound lock"` to match the surrounding prose stating individual reads/writes are synchronized (race condition vs data race).
5. **Exercise 5 (`Registry`)**: Corrected "which Go panics on" -> "which terminates the process with a fatal runtime error that `recover()` cannot catch" for concurrent map writes.
6. **Jargon glosses**: Expanded `DRF-SC (Data-Race-Free implies Sequential Consistency)` and glossed `Ps (Go scheduler processors)` in Stop 6 `<UnderTheHood>`.
