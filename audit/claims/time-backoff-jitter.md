# Claims Audit: `appendix/24-time-backoff-jitter.mdx` (`time-backoff-jitter`)

## Proofread pass (2026-12-26, Go 1.27.4)

### Verified claims
- **Go 1.27 `GODEBUG=asynctimerchan=1` removal**: Verified directly on `go1.27.4` (`fatal error: removed GODEBUG "asynctimerchan" set to old value "1" in environment`) and in `$GOROOT/src/internal/godebugs/table.go:111` (`Removed: 27`).
- **Backoff & jitter formulas**: Verified against Marc Brooker's AWS Architecture Blog study (*Exponential Backoff And Jitter*): no jitter, full jitter (`random(0, temp)`), equal jitter (`temp/2 + random(0, temp/2)`), and decorrelated jitter (`min(cap, random(base, prev*3))`).
- **Both `<CodeWalk>` line ranges**: Verified exact 1-indexed lines for Stop 4 (`11-14`, `17-19`, `22-25`, `28-32`, `35-51`) and Stop 7 (`14-16`, `17-21`, `24-30`, `33-38`, `47-60`).

### Fixes applied
1. **Exercise 4 (`retryUntil`, major runtime bug)**: The old solution returned `ctx.Err()` inside `if dl, ok := ctx.Deadline(); ok && time.Now().Add(backoff).After(dl)` — empirically reproduced returning `err=<nil>` (false success!) on an always-failing `op` because `ctx` has not expired yet before sleeping. Fixed to track `lastErr` and return `fmt.Errorf("%w: %w", context.DeadlineExceeded, lastErr)`, and explained why in the solution prose.
2. **Cross-chapter definition alignment (`<Define term="Thundering herd (retry storm)">`, line 211)**: Aligned symmetrically with `part-1/22:655` (general failure mode where many waiting clients/workers hit a backend resource at once; retry storm here vs cache stampede in Part 1's caching chapter).
3. **`<UnderTheHood>` formatting & Lab `objective`**: Replaced raw LaTeX `$\to$` and `$P$` with Unicode `→` and `P`; cleaned up stale `elapsed (attempt*avgStep)` phrase in Lab `objective` to `the cumulative backoff wait`.
4. **Acronym glosses**: Expanded `DDoS`, `NTP`, `DST`, `RNG`, `PCG`, `PRNG`, and `per-M` on first use.
