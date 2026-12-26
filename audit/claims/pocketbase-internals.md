# Claims Audit: `appendix/37-pocketbase-internals.mdx` (`pocketbase-internals`)

## Proofread pass (2026-12-26, Go 1.27.4)

### Verified claims
- **Go 1.23 `time.Timer.Stop`/`Reset` semantics (Exercise 4)**: Verified — since Go 1.23, `Timer.Stop` and `Timer.Reset` guarantee no stale channel value is delivered afterward.
- **SQLite PRAGMAs**: `cache_size(-32000)` = 32,000 KiB (~32 MB), `journal_size_limit(200000000)` = ~200 MB, `WAL` allows concurrent readers with one writer at a time, and PRAGMAs are per-connection.
- **Go 1.22 `net/http.ServeMux` & Go 1.16 `//go:embed`**: Verified (`r.PathValue`, method patterns, `http.FileServerFS`).

### Fixes applied
1. **Stop 4 `<CodeWalk>` line ranges (`appendix/37:863-866`)**: Every step was misaligned by 2–7 lines (`10-20`, `22-39`, `41-60`, `62-76`); corrected to exact 1-indexed Go ranges (`9-13`, `15-37`, `39-58`, `60-76`).
2. **Exercise 2 stack-depth misstatement (`appendix/37:1306`)**: Corrected the false claim that PocketBase's iterative backwards closure chain avoids call-stack depth proportional to handler count (both implementations hold one call-stack frame per nested wrapping handler while `Next()` is in flight; PocketBase's backwards loop restores the previous continuation so events can be re-triggered safely).
3. **Exercise 5 shadowing parameter name (`appendix/37:1427, 1480`)**: Changed prompt and explanation parameter `make func() T` → `factory func() T` (matching the solution, since naming the parameter `make` shadows Go's built-in `make(chan T, size)` inside `New`).
4. **Cross-chapter reference accuracy (`appendix/37:982`)**: Fixed `<Define term="Server-Sent Events (SSE)">` claiming `appendix/30` contrasts SSE, WebSockets, and webhooks (`appendix/30` covers WebSocket hubs and outbound webhooks; Part 1 ch19 covers SSE).
5. **Glosses**: Expanded `VPS`, `DDL`, `DSL`, `FK`, `MVCC`, and `GUI` on first use.
