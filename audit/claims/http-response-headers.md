# Claims Audit: `appendix/34-http-response-headers.mdx` (`http-response-headers`)

## Proofread pass (2026-12-26, Go 1.27.4)

### Verified claims
- **Go `net/http/server.go` `response` struct (`$GOROOT/src/net/http/server.go:427-455`)**: Verified exact internal field names (`conn`, `req`, `wroteHeader`, `w *bufio.Writer`, `cw chunkWriter`, `handlerHeader Header`, `status`) and exact header-commit mechanics (`handlerHeader` is copied into `cw.header` at `WriteHeader` time, so later `w.Header().Set` calls mutate `handlerHeader` without affecting the wire header block).
- **`http.Cookie.String()` `SameSite` emission & `WriteHeader` ordering**: Verified on `go1.27.4` (same behavior as `go1.24`).
- **All five `<CodeWalk>` line ranges**: Checked Stops 1, 2, 3, 4 against exact 1-indexed Go lines.
- **Local range module**: Confirmed `range/appendix-ch34-headers` exists in the repository.

### Fixes applied
1. **`<UnderTheHood>` `net/http` `response` struct accuracy (`appendix/34:779-791`)**: Replaced inaccurate `header Header` and nonexistent `response.bufw` with actual Go 1.27 `net/http/server.go` fields (`handlerHeader`, `cw chunkWriter`, `w *bufio.Writer`, `conn.bufw`) and `handlerHeader` → `cw.header` snapshot semantics.
2. **Internal `ETag` contradiction (`appendix/34:758`)**: Aligned `<ConceptCard label="File helpers set no Cache-Control">` with Stop 2's `<Gotcha>` (line 494): `ServeContent`/`ServeFile`/`FileServer` provide `Last-Modified`/304 revalidation and honor a caller-set `ETag`, but never generate an `ETag` or set `Cache-Control`.
3. **Raw LaTeX & `<QuickCheck>` formatting (`appendix/34:281, 603, 605, 772, 806`)**: Replaced `$\to$` with Unicode `→`; stripped literal `*` and backticks from plain-text JSX strings in both `<QuickCheck>` components.
4. **`<CodeWalk>` #5 line ranges, Go version parity, and glosses**: Adjusted Steps 3–4 (`26-32` → `26-33`, `36-43` → `36-44`); updated body measurement citations from `go1.24` to `go1.27` after verifying on `go1.27.4`; expanded `CSPRNG`.
