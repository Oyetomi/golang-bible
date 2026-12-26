# Claims Audit: `appendix/28-api-recon-abuse-at-scale.mdx` (`api-recon-abuse-at-scale`)

## Proofread pass (2026-12-26, Go 1.27.4)

### Verified claims
- **brutecat Google Cloud Application Integration CVE (`CVE-2026-2031`)**: Verified via NVD / cve.org / brutecat writeup search — real 2026 critical (CVSS 10.0, CWE-862) vulnerability in Google Cloud Application Integration (patched prior to Jan 23, 2026) chaining exposed proto definitions, workflow/task manipulation (`GenericStubbyTypedTask`), and arbitrary internal Stubby RPC execution.
- **Go `net/http.Transport` buffer internals**: Checked `$GOROOT/src/net/http/transport.go:322-335,2120-2121` — `Transport` allocates a `4<<10` (4 KB) `bufio.Reader` and `bufio.Writer` per persistent connection (`persistConn`), reused across keep-alive requests; `DefaultMaxIdleConnsPerHost = 2` and `MaxIdleConns = 100` on `DefaultTransport`.
- **Both `<CodeWalk>` line ranges**: Verified Stop 2 (`10-20`, `22-33`, `40-53`, `55-63`) and Stop 5 (`10-12`, `17-29`, `30-31`, `35-41`) against exact 1-indexed Go lines.
- **Local range module reference**: Confirmed `range/appendix-ch28-apirecon` exists in the repository.

### Fixes applied
1. **Stop 4 Step 2 masked-value oracle `<GoPlayground>` bug**: Previously `known := "06123456"` (8 digits) + mask `"03"` (last 2 digits) left 0 middle digits to search, testing only 1 candidate despite commenting `"we brute the middle"`. Fixed to `knownPrefix := "061234"` brute-forcing the 2 middle digits (`00..99`) with trailing `"03"` fixed by the mask (cutting 10,000 four-digit suffixes to 100 and recovering `"0612345603"` in 57 oracle queries).
2. **`<UnderTheHood>` `http.Transport` accuracy**: Corrected the `sync.Pool` 4KB–32KB claim to accurately distinguish `http.Transport`'s per-`persistConn` 4 KB `bufio.Reader`/`bufio.Writer` (reused when `resp.Body` is drained and closed) from `http.Server`'s `sync.Pool` 2 KB/4 KB buffers, and refined IPv6 source-binding to note `net.Dialer.LocalAddr` alongside `net.Dialer.Control` (`IPV6_FREEBIND`/`AnyIP`).
3. **Misleading function names**: Renamed `resolveEmailRacy` → `resolveEmailUnsafe` and `shareRacy` / `"RACY:"` → `shareUnsafe` / `"UNSAFE:"` (neither demo involves a race condition).
4. **Cross-chapter `BOLA / IDOR` alignment & glosses**: Added `OWASP API Security Top 10 (API1:2023)` and `"fetches or modifies"` to `<Define term="BOLA / IDOR">`; spelled out `authn/authz`, `authz`, `privesc`; expanded `SpEL`, `WAF`, `APKs`, `JSPB`, `PII`, `ALPN`, `HPACK`, `RPC`, `P0`, and `ACL`.
