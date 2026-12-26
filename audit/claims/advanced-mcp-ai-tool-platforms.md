# Claims — `appendix/49-advanced-mcp-ai-tool-platforms`

## Proofread pass (2026-12-26)

| Claim / Fact | Location | Verification | Status |
| --- | --- | --- | --- |
| Linux / Darwin pipe buffer default 64 KiB (`16 pages` on Linux 4 KiB pages; `BIG_PIPE_SIZE = 65536` on Darwin) | `<SpacedRecall>`, `<PredictLab>`, `<UnderTheHood>` | Standard kernel constants (`PIPE_DEF_BUFFERS = 16` × 4 KiB on Linux x86-64; XNU `BIG_PIPE_SIZE = 65536`) | Verified |
| Streamable HTTP endpoint URI scheme | Stop 1 (line 104) | Fixed invalid `http+sse://` scheme to `https://ledger.internal:8443/mcp` (MCP Streamable HTTP uses standard HTTP/HTTPS POST + optional SSE response stream) | Fixed |
| MCP `2026-07-28` revision `server/discover` vs legacy `initialize` | Stop 1 (line 224) | Cross-checked against `content/part-2/19-model-context-protocol.mdx` (`go-sdk` v1.8.0) | Verified |
| Go 1.25 container-aware `GOMAXPROCS` from cgroup CPU limit | Stop 2 `<UnderTheHood>` (line 487) | Verified against Go 1.25 release behavior (cgroup-aware `GOMAXPROCS` default) | Verified |
| `StdioClient` `<CodeWalk>` 1-indexed line ranges & `bufio.Scanner` 64 KiB default token limit | Stop 2 `<CodeWalk>` | Raised `readLoop` scanner buffer to 4 MiB (`scanner.Buffer(make([]byte, 64*1024), 4*1024*1024)`) and shifted `<CodeWalk>` steps 4–7 by +1 (`69-88`, `90-119`, `121-130`, `132-145`) | Fixed |
| `ReflectSchema` nil guard, `goKindToJSONType` integer/float completeness, `<CodeWalk>` line ranges | Stop 3 `<CodeWalk>` & Stop 6 `<GoPlayground>` | Added `t == nil` guard, full signed/unsigned integer and `float32`/`float64` handling in `goKindToJSONType` and Stop 6 `ReflectSchema`, plus `!field.IsExported()` and required-field validation in Stop 6 `ExecuteTool` | Fixed |
| Exercise 1 `GenerateJSONSchema` array element types | Exercise 1 | Refactored `GenerateJSONSchema` to dispatch primitives recursively so `[]int`, `[]bool`, `[]float64` produce accurate `items.type` instead of defaulting to `"string"` | Fixed |
| Indirect prompt injection demarcation cannot guarantee control-plane isolation | Stop 4, `<ExecTimeline>`, Exercise 2, `<Recap>` | Aligned Stop 4 prose, `<ConceptCard>`, `<ExecTimeline>`, Exercise 2 explanation, and `<Recap>` with Stop 4 `<MentalModel>` ("There is no escaping function"): framed CDATA/tag escaping and signature scanning as defense-in-depth paired with least-privilege tool permissions and HITL gates | Fixed |
| `<SpacedRecall>` references (`Appendix ch48`, `Appendix ch46`) | Lines 51, 63 | Checked against `content/appendix/48-autonomous-ai-agents-orchestration.mdx` and `46-embedded-ssh-servers-subprocess-pipelines.mdx` | Verified |
| `<Lab>` starter fails & solution passes all 5 checks | Lines 1745–2000 | Executed via `go run` on `go1.27.4` (see proofread report) | Verified |
