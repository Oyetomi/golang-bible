# Claims — `appendix/51-temporal-durable-execution-workflows`

## Proofread pass (2026-12-26)

| Claim / Fact | Location | Verification | Status |
| --- | --- | --- | --- |
| Go map iteration randomization mechanism | Stop 2 (line 546) & `<QuickCheck>` (line 793) | Go randomizes map iteration by picking a random starting offset per iteration (hash seed is per-map, not re-seeded per iteration); also stripped literal backticks from `<QuickCheck>` plain-text `question` prop | Fixed |
| `ReconcileLedgerBatchActivity` heartbeat checkpoint index | Stop 3 (lines 880–883) | Fixed off-by-one (`i%100 == 0` recording `i` → `(i+1)%100 == 0` recording `i+1`) so retries resume at the next unprocessed record, matching Exercise 2 and `<RuntimeStage>` | Fixed |
| `ExecuteWithRetry` backoff jitter label & context cancellation | Stop 3 `<GoPlayground>` (lines 989–995) | Corrected comment from `full jitter` to `equal jitter (50%–100% of interval)` (`0.5 + rand.Float64()*0.5`) and replaced blocking `time.Sleep` with `select` on `ctx.Done()` / `time.After` | Fixed |
| `CommercialMortgageWorkflow` unused variable & timer cancellation | Stop 4 (lines 1116–1135) | Removed unused `hasDecision` (compile error) and wrapped `workflow.NewTimer` in `workflow.WithCancel(ctx)` + `defer cancelTimer()` to match `<ExecTimeline>` Step 6 | Fixed |
| `AccountMonitoringWorkflow` recursion & Temporal history limits | Stop 4 (lines 1184–1200) | Replaced 500-deep recursion + unchecked `workflow.Sleep` with a `for` loop checking `workflow.Sleep` error, and aligned Temporal Server hard limit (`51,200 events or 50 MB`) | Fixed |
| Raw LaTeX (`$\rightarrow$`) in Stop 5 & currency cents formatting | Stop 5 (lines 1379–1381, 1475–1515) | Replaced 3 `$\rightarrow$` with `→`; formatted cent balances in `DistributedSagaCoordinator` as `$%.2f` (`float64(...)/100`) instead of printing raw cents with `$` | Fixed |
| Exercise 3 unused `"errors"` import & uncanceled timer | Exercise 3 (lines 1679–1694) | Removed unused `"errors"` import and added `workflow.WithCancel(ctx)` + `defer cancelTimer()` | Fixed |
| Stop 1 `<CodeWalk>` 1-indexed ranges (`24-26`, `27-43`, `45-50`, `52-64`, `66-73`, `75-79`) | Lines 329–424 | Verified all 6 ranges match exact snippet lines | Verified |
| `<SpacedRecall>` chapter references (`Part 1 ch24`, `Part 1 ch04`, `Appendix ch24`) | Lines 47, 59, 71 | Verified against `content/part-1/24-microservices.mdx`, `04-concurrency.mdx`, `content/appendix/24-time-backoff-jitter.mdx` | Verified |
| `<Lab>` starter fails & solution passes all 3 checks | Lines 1839–2095 | Executed via `go run` on `go1.27.4` (see proofread report) | Verified |
