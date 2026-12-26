# Claims Audit — `appendix/41-zero-allocation-high-frequency-go`

## Proofread pass (2026-12-26)
- **Go 1.27 runtime internals verified against `$GOROOT`:**
  - `gc.NumSizeClasses = 68` (`$GOROOT/src/internal/runtime/gc/sizeclasses.go:90`): 67 small size classes (8 B..32768 B) plus class 0 for large objects.
  - `internal/cpu.CacheLinePadSize = 64` on x86 (`cpu_x86.go:9`) and `128` on `arm64` (`cpu_arm64.go:10`).
  - `testing.B.Loop` (Go 1.24+), `sync.WaitGroup.Go` (Go 1.25+), Green Tea GC default (Go 1.26+), `unsafe.String` / `unsafe.SliceData` (Go 1.20+).
- **Cross-chapter Cache Line consistency (`appendix/41:361` vs `appendix/18:602`):** `<Define term="Cache Line">` already distinguished 64 B x86-64/ARM64 L1D vs 128 B Apple Silicon L2 coherency; aligned Stop 3 `<ConceptCard>` (lines 453–458) and `<Recap>` (line 1359) to match.
- **`[]byte` Arena GC safety & edge-case guards:** added explicit `noscan` pointer-free safety comment and `size <= 0` guard to `Arena.Alloc` (Stop 5 & Exercise 4); added bare `"-"` guard in `FastAtoiZeroAlloc` and bare `"."` guard in Exercise 1 `ParseFixedPointPrice`.
- **Formatting & MDX checks:** tightened Stop 4 `<CodeWalk>` Step 1 range (`11-20` → `11-19`), replaced raw LaTeX `$2^{64}$` with `2⁶⁴` (line 1093), stripped literal backticks from plain-text `<Lab>` `hints` props (`components/course/client.tsx:1059`), and expanded `FIX`. Verified `<SpacedRecall>` chapter numbers against `content/_manifest.json`.
- **Lab & Snippets:** verified Lab starter (fails cache-line & `ParseCents` checks), Lab solution (`ALL CHECKS PASS`, `0 allocs/call`), `lint-mdx.mjs`, `test-snippets.mjs --strict --vet --file`, and `validate-content.mjs` on `go1.27.4`.
