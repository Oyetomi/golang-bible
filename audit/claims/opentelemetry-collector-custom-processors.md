# Claims — `appendix/53-opentelemetry-collector-custom-processors`

## Proofread pass (2026-12-26)

| Claim / Fact | Location | Verification | Status |
| --- | --- | --- | --- |
| OTel Collector Go API (`component.MustNewType`, `processor.NewFactory`, `processor.WithTraces`, `processor.Settings`, `consumer.Traces`, `pdata` v1.68.0) | Stop 1 `<MentalModel>`, Stop 2, Stop 3 benchmark | Verified `go.opentelemetry.io/collector/pdata@v1.68.0` in `$GOMODCACHE` and `processor.NewFactory`/`WithTraces`/`Settings` via upstream Go pkg docs; fixed `<MentalModel>` `goCode` from nonexistent `Processor.ProcessTraces` to real `consumer.Traces.ConsumeTraces` | Fixed |
| Stop 2 `<GoPlayground>` `MemoryLimiterProcessor` `MaxSpans: 5` never rejected 4-span `batchB` | Stop 2 `<GoPlayground>` (lines 574–597) | Lowered `MaxSpans` from `5` to `3` so sequential `batchA` (2 spans) passes and `batchB` (4 spans) actually sheds load as commented | Fixed |
| Stop 2 `<UnderTheHood>` `pdata` `PutStr`/`SetStr` allocation claim vs Stop 3 `BenchmarkPdataAttrInPlace` (`16 B/op, 1 alloc/op`) | Stop 1 `<Scene>`, Stop 2 `<UnderTheHood>`, Stop 3 `<ExecTimeline>` | Aligned Stop 2 and diagrams with Stop 3's measured benchmark (0 allocs on the byte scan; `pdata` `SetStr` still performs a 16-byte wrapper allocation) | Fixed |
| Stop 4 `<CodeWalk>` Step 4 range (`81-102` missed `timerLoop` closing brace) | Stop 4 `<CodeWalk>` (line 1006) | Updated Step 4 to `81-103` (verified all 5 ranges exact) | Fixed |
| Stop 5 `<GoPlayground>` `isLuhn` missing ASCII digit guard & inaccurate intro/comment | Stop 5 (lines 1228, 1285, 1302) | Added `s[i] < '0' || s[i] > '9'` guard in `isLuhn`, fixed comment (`3` → `2` spans), and aligned intro prose with what the playground actually executes | Fixed |
| Exercise 3 prompt vs solution signature mismatch (`int` vs `int64`) | Exercise 3 (line 1497) | Updated prompt signature to `Acquire(bytes int64) error` / `Release(bytes int64)` to match `atomic.Int64` solution | Fixed |
| Grammar typos (`a intermittent`, `An hybrid`) & unexpanded acronyms (`PCI-DSS`, `PII`, `ACH`, `Nacha`, `BIN`, `ABA`) | Stops 1, 3 | Fixed typos and expanded first mentions | Fixed |
| `<SpacedRecall>` references (`Appendix ch41`, `Part 3 ch14`) | Lines 47, 59 | Verified against `content/appendix/41-zero-allocation-high-frequency-go.mdx` and `content/part-3/14-resilience-correctness-under-load.mdx` | Verified |
| `<Lab>` starter fails & solution passes all 11 checks | Lines 1674–1871 | Executed via `go run` on `go1.27.4` (see proofread report) | Verified |
