# Claims Audit: `appendix/33-burp-suite.mdx` (`burp-suite`)

## Proofread pass (2026-12-26, Go 1.27.4)

### Verified claims
- **Go `httputil.ReverseProxy` hop-by-hop headers (`$GOROOT/src/net/http/httputil/reverseproxy.go:364-374`)**: Verified exact list (`Connection`, `Proxy-Connection`, `Keep-Alive`, `Proxy-Authenticate`, `Proxy-Authorization`, `Te`, `Trailer` — singular per RFC Errata 4522 — `Transfer-Encoding`, `Upgrade`), plus stripping custom header names listed in `Connection`.
- **Go `tls.Dialer` root certificate store**: Go's `crypto/x509` validates upstream certificates against the operating system's trusted root certificate store, not Mozilla's NSS store directly.
- **Stop 2 `<CodeWalk>` line ranges**: Checked against exact 1-indexed Go lines.

### Fixes applied
1. **`<UnderTheHood>` Go TLS & RFC accuracy (`appendix/33:263-264`)**: Fixed `"against Mozilla's root store"` → `"against the operating system's trusted root certificate store"`; updated `RFC 7230` → `RFC 9110 §7.6.1 (formerly RFC 7230)`, fixed `Trailers` → `Trailer` (RFC Errata 4522 / Go `hopHeaders`), and noted stripping custom headers named in `Connection` (also noted in Exercise 2).
2. **Exercise 3 Sniper prompt & output (`appendix/33:567, 594`)**: Clarified that Sniper replaces a single marked position (using `ReplaceAll` across multiple markers would be Battering ram), and added missing `\n` to `fmt.Printf` so requests print on separate lines.
3. **`<CodeWalk>` Step 3 line range (`appendix/33:149`)**: Adjusted `25-35` → `25-36` to include the closing brace of `proxy.Director`.
4. **Glosses**: Spelled out `authz` → `authorization` and expanded `SNI`, `SAN`, `DER`, `LRU`, `OAST`, and `XXE`.
