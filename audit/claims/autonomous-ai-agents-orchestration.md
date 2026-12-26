# Claims Audit — `appendix/48-autonomous-ai-agents-orchestration`

## Proofread pass (2026-12-26)
- **Go 1.27 runtime & stdlib claims verified against `$GOROOT`:**
  - `goroutineleak` pprof profile (`/debug/pprof/goroutineleak`): verified built-in by default in `$GOROOT/src/runtime/pprof/pprof.go:194,265` and `$GOROOT/src/net/http/pprof/pprof.go:356,374`.
  - Container-aware `GOMAXPROCS` (Go 1.25+), `context.WithCancelCause` / `context.Cause` (Go 1.20+), `for range N` (Go 1.22+), `/sched/goroutines:goroutines` (`runtime/metrics`).
- **Factual & concurrency fixes:**
  - Corrected misleading "Zero-Allocation" / "zero reflection overhead" claims on `encoding/json` generic tool wrappers (line 718 heading & line 1061 Exercise 1 explanation): `encoding/json` uses `reflect` internally; generics provide compile-time type safety and remove manual type-assertion boilerplate.
  - Fixed a real goroutine leak in Exercise 3 (`Supervisor Dynamic Task Router`, lines 1179–1205): closed `researchCh` and `auditCh` after dispatch and added `select` on `ctx.Done()` in both workers so neither worker leaks.
  - Fixed `<SpacedRecall>` chapter number (`Concurrency Patterns` `Part 1, ch04` → `Part 2, ch06`), verified Stop 1 `<CodeWalk>` ranges (`30-34`, `74-90`, `121-145`, `151-172`, `175-186`), and expanded `DAG` and `OFAC`.
- **Lab & Snippets:** verified Lab starter (fails Check 1 with `not implemented`), Lab solution under `-race` (`ALL CHECKS PASS`), `lint-mdx.mjs`, `test-snippets.mjs --strict --vet --file`, and `validate-content.mjs` on `go1.27.4`.
