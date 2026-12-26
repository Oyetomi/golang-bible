# Claims Audit: `appendix/18-mistakes-stdlib-testing-optimizations.mdx` (`mistakes-stdlib-testing-optimizations`)

## Proofread pass (2026-12-26, Go 1.27.4)

### Verified claims
- **Go 1.27 default `GOEXPERIMENT` flags**: Verified in `$GOROOT/src/internal/buildcfg/exp.go:86-87` — both `GreenTeaGC: true` and `JSONv2: true` are enabled in the default baseline (`encoding/json/v2` imports with no flag; `nojsonv2` disables it).
- **All 3 `<CodeWalk>` line ranges**: Counted exact 1-indexed lines for JSON `float64` precision (`9-12`, `13-15`, `19-22`, `23-25`), `clampFee` table test (`6-14`, `18-28`, `31-38`, `39-43`), and `Bad`/`Good` struct padding (`10-14`, `17-21`, `23-25`) — all exact.
- **Struct sizes**: `Bad` (`bool, int64, bool`) = 24 bytes, `Good` (`int64, bool, bool`) = 16 bytes; Lab `Position` (`bool, int64, uint16, bool`) = 24 bytes -> reordered = 16 bytes.

### Fixes applied
1. **Exercise 1 (`callGateway`, major semantic bug)**: Fixed inverted explanation claiming `context.WithTimeout(ctx, 30)` (30 nanoseconds) is "effectively no timeout at all, so the request never actually gets cut off" — in reality 30 nanoseconds expires almost instantaneously, cancelling every request before it can finish.
2. **Cross-chapter definition alignment (`<Define term="Cache line">`, line 602)**: Aligned with `part-1/03:737` and `appendix/41:361` — 64 bytes on most CPUs (x86-64 and most ARM64), 128 bytes for shared L2 coherency on Apple Silicon (`darwin/arm64`). Updated HeroCard, `<Define term="False sharing">`, and `<Recap>` consistently.
3. **Stop 2 `sql.DB` API signature**: Fixed invalid `db.Ping(ctx)` -> `db.PingContext(ctx)` (`Ping()` takes no arguments) and expanded `DSN (Data Source Name)`.
4. **Stop 3 `http.Error` log message & jargon glosses**: Fixed `http.superfluous...WriteHeader call` -> `http: superfluous response.WriteHeader call`; expanded `LIFO (last-in-first-out)` and `dead-code elimination (DCE)` on first use.
