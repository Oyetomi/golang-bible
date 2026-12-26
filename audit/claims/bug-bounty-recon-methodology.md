# Claims Audit: `appendix/25-bug-bounty-recon-methodology.mdx` (`bug-bounty-recon-methodology`)

## Proofread pass (2026-12-26, Go 1.27.4)

### Verified claims
- **Go `net` resolver & HTTP transport internals** (`<UnderTheHood>`): Verified against `$GOROOT/src/net/rlimit_unix.go:21-33` (`concurrentThreadsLimit()` caps cgo `getaddrinfo` lookups at 500 via `threadLimit`) and `$GOROOT/src/net/http/transport.go:62` (`DefaultMaxIdleConnsPerHost = 2`).
- **CVSS 3.1 qualitative severity rating bands**: `0.0` None, `0.1–3.9` Low, `4.0–6.9` Medium, `7.0–8.9` High, `9.0–10.0` Critical — exact per FIRST CVSS v3.1 spec.
- **Stop 3 `<CodeWalk>` line ranges**: Counted exact 1-indexed lines (`13-25`, `29-30`, `32-43`, `45-48`) — all exact.

### Fixes applied
1. **`<UnderTheHood>` formatting**: Replaced raw LaTeX `($M$)` and `$65,536$` with plain `(M)` and `65,536`.
2. **Closing `<Callout title="Sources & further study">`**: Clarified that examples ran against in-process test servers, local strings, and the reserved `example.com` domain (matching Stop 2's `net.LookupHost` call).
3. **Acronym glosses**: Expanded `ROI (return on investment)`, `CFAA (Computer Fraud and Abuse Act)`, `CERT (Computer Emergency Response Team)`, `SDLC (software development lifecycle)`, `AV (antivirus)`, `Account takeover (ATO)`, `MSL (Maximum Segment Lifetime)`, and `FQDNs (fully qualified domain names)` on first use.
