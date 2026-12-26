# Claims Audit: `appendix/31-golings-go-track.mdx` (`golings-go-track`)

## Proofread pass (2026-12-26, Go 1.27.4)

### Verified claims
- **Stop 2 `<CodeWalk>` line ranges**: Verified `10-16`, `11-13`, `18-20`, `22-30` against exact 1-indexed Go lines.
- **QuickCheck component rendering (`components/course/client.tsx:729-765`)**: Confirmed `<QuickCheck>` renders `question`, `options`, and `explain` as plain JSX text without a markdown parser (so literal backticks render verbatim).
- **Slice header size (64-bit)**: 24 bytes (`Data *T`, `Len int`, `Cap int`) — exact on 64-bit Go targets.

### Fixes applied
1. **Exercises 1–3 phantom-starter prompts (`appendix/31:248, 277, 311`)**: Removed `"below"` / `"The following code"` wording that referenced broken starter snippets not present above `<Solution>`, rewriting each prompt to stand cleanly on its own while matching the `<Solution>` code.
2. **Lab intro concurrency accuracy (`appendix/31:366`)**: Replaced `"fails to wait for all workers to finish before reading the results"` (which could steer learners into calling `wg.Wait()` synchronously before ranging over `results`) with waiting for workers and closing `results` without blocking `main` (matching the starter comments, hints, and verifier).
3. **`<QuickCheck>` literal backticks (`appendix/31:237, 354-357`)**: Stripped raw markdown backticks from plain-text JSX props in both `<QuickCheck>` components.
4. **Recap & glosses (`appendix/31:117, 227, 441`)**: Sharpened `<Recap>` value-vs-pointer semantics (distinguishing slice headers, structs, and map/channel descriptors) and expanded `Ps (Go scheduler logical processors)` on first use.
