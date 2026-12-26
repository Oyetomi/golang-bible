# Claims Audit: `appendix/32-request-level-attacks.mdx` (`request-level-attacks`)

## Proofread pass (2026-12-26, Go 1.27.4)

### Verified claims
- **Go 1.27 `net/http` framing & lenient line grammar**: Measured empirically on `go1.27.4` against a live `httptest.Server` over raw TCP:
  - `Content-Length: 6` + `Transfer-Encoding: chunked` → `200 OK`, `CL=""`, `ContentLength=-1`, `TransferEncoding=[chunked]` (RFC 9112 §6.3).
  - Duplicate conflicting `Content-Length` → `400 Bad Request`.
  - Unknown `Transfer-Encoding: xchunked` + `Content-Length: 6` → `501 Not Implemented Unsupported transfer encoding`.
  - Bare `\n` line endings → `200 OK`; obsolete folded header `X-A: 1\r\n  folded` → `200 OK`, `X-A="1 folded"`.
- **`http.Cookie.String()` `SameSite` emission**: Measured empirically on `go1.27.4` — both `0` (unset) and `http.SameSiteDefaultMode` (`1`) emit no `SameSite` attribute; `2`, `3`, `4` emit `SameSite=Lax`, `SameSite=Strict`, `SameSite=None`.
- **All four `<CodeWalk>` line ranges**: Checked Stops 3, 4, 5, 6 against exact 1-indexed Go lines.
- **Local range module**: Confirmed `range/appendix-ch32-smuggle` exists in the repository.

### Fixes applied
1. **Raw LaTeX cleanup (`appendix/32:361`)**: Replaced `$X$` with `X` in `<UnderTheHood>`.
2. **`<CodeWalk>` #3 line ranges (`appendix/32:516-519`)**: Expanded `11-16` → `11-17`, `27-34` → `27-35`, and `42-42` → `41-42` to include closing braces and both print statements.
3. **Go version parity & glosses**: Updated `Cookie.String()` measurement citations from `go1.24` to `go1.27` after re-measuring on `go1.27.4`; expanded `CDN`, `AWS ALB`, `SSRF`, `XSS`, `PII`, `JWT`, and `UX`.
