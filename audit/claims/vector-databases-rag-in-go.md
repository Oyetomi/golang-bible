# Claims — `appendix/50-vector-databases-rag-in-go`

## Proofread pass (2026-12-26)

| Claim / Fact | Location | Verification | Status |
| --- | --- | --- | --- |
| Prompt-only grounding cannot guarantee zero hallucinations (cross-chapter audit item) | Stop 1 `<Scene>` frame 4, Stop 4 intro (`RAG solves this...`), Stop 4 `Prompt assembly: fewer invented answers, not zero` | Toned down `<Scene>` frame 4 ("strict hallucination guards" → grounding and citation instructions verified in code) and Stop 4 intro ("reduces — though does not eliminate — hallucinations when paired with code-level verification") to align with Stop 4's honest subsection and `appendix/55` | Fixed |
| Go `gc` compiler auto-vectorization claim | `<SpacedRecall>` item 2 `tie` | Standard Go `gc` compiler does not auto-vectorize `[]float32` loops into SIMD; updated to hardware L1 prefetching and out-of-order CPU pipelines | Fixed |
| `<BeforeAfter>` `"zero allocs"` comment above `make([]Result, len(idx.docs))` | Stop 2 `<BeforeAfter>` | Fixed comment to `"Single pre-sized slice, pure dot product, zero per-vector sqrt/div"` | Fixed |
| Raw L2 vs Cosine Similarity on unit-normalized vectors | Stop 2 `<Gotcha>` | Corrected folklore claim: on unit-normalized embeddings `||u - v||² = 2 - 2(u · v)` induces identical ranking to cosine similarity; cosine matters on unnormalized embeddings for magnitude invariance | Fixed |
| Stop 5 SSE cancellation loop blocking on `for token := range tokenChan` | Stop 5 (lines 701–710) | Replaced `for token := range tokenChan { select ... }` with `for { select { case <-r.Context().Done(): ... case token, ok := <-tokenChan: ... } }` so client disconnect aborts immediately while waiting for the next token | Fixed |
| Stop 6 `DotProduct` 4-way accumulator unrolling & `<CodeWalk>` ranges | Stop 6 `<CodeWalk>` & `<GoPlayground>` | Upgraded `DotProduct` to 4 independent accumulators (`sum0..sum3`) + `len(b) < n` guard to match Stop 1/2 benchmarks, shifted `<CodeWalk>` ranges (`39-79`, `91-112`, `114-128`, `130-162`, `164-206`), and corrected `queryEmbedding` comment (`0.89²+0.40²+0.15²+0.05² = 0.9771 ≠ 1.0`) | Fixed |
| Raw LaTeX (`$...$`) in MDX prose | Stops 1, 2, Exercise 3, `<Recap>`, Lab intro | Replaced 20+ `$...$` expressions (`$D$`, `$N$`, `$K$`, `$O(N \cdot D)$`, `$O(\log N)$`, `$L2$`, etc.) with clean code spans / Unicode | Fixed |
| `<SpacedRecall>` chapter references (`Appendix ch30`, `Appendix ch41`) | Lines 48, 60 | Verified against `content/appendix/30-realtime-websockets-webhooks.mdx` and `41-zero-allocation-high-frequency-go.mdx` | Verified |
| `<Lab>` starter fails & solution passes all 5 checks | Lines 1276–1415 | Executed via `go run` on `go1.27.4` (see proofread report) | Verified |
