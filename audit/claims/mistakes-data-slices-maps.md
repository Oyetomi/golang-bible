# Claims Audit: `appendix/14-mistakes-data-slices-maps.mdx` (`mistakes-data-slices-maps`)

## Proofread pass (2026-12-26, Go 1.27.4)

### Verified claims
- **Untyped float constants vs runtime `float64`** (Stop 1): Verified empirically on `go1.27.4` — untyped constants `0.1+0.2` fold at compile time to `0.3` and `0.1+0.2 == 0.3` evaluates to `true`, whereas runtime `float64` variables `a, b := 0.1, 0.2` print `0.30000000000000004` and evaluate `a+b == 0.3` to `false`.
- **Slice capacity growth** (Stop 2): Verified verbatim on `go1.27.4`: `0 -> 4` at `len=1`, `4 -> 8` at `len=5`, `8 -> 16` at `len=9`.
- **Both `<CodeWalk>` blocks**: Counted exact 1-indexed line numbers for Stop 4 (`batch := all[:2]`: `6`, `9-10`, `12-14`, `15-16`, `18-21`, `22-24`) and Stop 6 (`writeNil` + map range: `9-17`, `20-21`, `22`, `24-29`, `30`) — all exact.
- **Map Swiss-table runtime (Go 1.24+) & stdlib `slices`/`maps` (Go 1.21+)**: Verified accurate.

### Fixes applied
1. **Stop 1 `<GoPlayground>` #1, `<Callout>`, & `<Recap>` (major factual bug)**: The playground previously ran untyped constants `0.1+0.2` and `0.1+0.2 == 0.3` with comments falsely claiming `0.30000000000000004` and `false` (on Go they print `0.3` and `true`). Changed the playground to use runtime `float64` variables (`a, b := 0.1, 0.2`), explained untyped constant folding vs runtime `float64` in the `<Callout>`, and aligned `<Recap>`.
2. **Exercise 1 (`window`)**: Clarified that `s[:n:n]` prevents `append` from reaching `s`'s tail while element writes (`w[0] = x`) still share the first `n` slots unless explicitly copied.
3. **Stop 6 comparable types**: Completed the list of comparable types (`channels` and `interfaces` alongside numbers, strings, booleans, pointers, and structs/arrays of comparable fields).
4. **Jargon glosses**: Paired `garbage collector (GC)` on first use in Stop 5 and glossed `IEEE-754` in Stop 1.
