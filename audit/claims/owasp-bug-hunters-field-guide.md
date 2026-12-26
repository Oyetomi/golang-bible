# Claims Audit: `appendix/19-owasp-bug-hunters-field-guide.mdx` (`owasp-bug-hunters-field-guide`)

## Proofread pass (2026-12-26, Go 1.27.4)

### Verified claims
- **Go 1.27 `net/http` Transfer-Encoding + Content-Length handling** (`<UnderTheHood>`): Verified against `$GOROOT/src/net/http/transfer.go:670-733` (`fixLength`) — differing `Content-Length` headers are rejected with 400; `Transfer-Encoding: chunked` removes `Content-Length` (`header.Del("Content-Length")`) and uses chunked framing.
- **`os.OpenRoot` (Go 1.24+)**: Verified in `$GOROOT/api/go1.24.txt:187`.
- **All 4 `<CodeWalk>` line ranges**: Counted exact 1-indexed lines for `ecbEncrypt`, `Wallet.transfer`, `attemptLimiter`, and `checkTarget` — all exact.
- **Public breach facts**: First American Financial (2019, ~885M), Adobe (2013, 153M, 3DES-ECB), Heartland (2008, ~130M cards), Starbucks (2015, Homakov TOCTOU), Tesla (2018, open K8s dashboard), Equifax (2017, ~147M, CVE-2017-5638), Instagram (2019, Muthiyah $30k), event-stream/flatmap-stream (2018), Target (2013, 40M cards / ~70M PII), Capital One (2019, 106M, SSRF → IMDS) — all match cited primary public records.

### Fixes applied
1. **Cross-chapter definition alignment #1 (`<Define term="IDOR / BOLA">`, line 141)**: Aligned with `part-3/13:50` — covers reading or modifying an object without verifying authorization, and notes OWASP API Security Top 10 `API1:2023`.
2. **Cross-chapter definition alignment #2 (`<Define term="IMDS (instance metadata service)">`, line 811)**: Clarified `169.254.169.254` on AWS, GCP (`metadata.google.internal` + `Metadata-Flavor: Google`), and Azure (`Metadata: true`), alongside AWS IMDSv1 vs IMDSv2 (`PUT` token) and other cloud endpoints (will align `appendix/54:430` to match).
3. **HeroCard stop-count mismatch**: Changed `"Six stops"` -> `"Six themes across eleven stops"` to match the 11 `*Stop N of 11.*` sections.
4. **`<UnderTheHood>` hardening & cleanup**: Replaced raw LaTeX `$\to$` with Unicode `→`; added `ip.IsUnspecified()` (and CGNAT `100.64.0.0/10` note) to the `net.Dialer.Control` SSRF defense; noted Go 1.24+'s `os.OpenRoot` for symlink-safe path containment.
5. **Lab Hint 1 & acronym glosses**: Added `ip == nil` check to Lab Hint 1; expanded `OWASP`, `DOJ`, `ECB`, `IV`, `LDAP`, `XSS`, `RCE`, `SpEL`, `WAF`, `CVE`, `SLA`, `PII`, `IAM`, and `CL.TE / TE.CL` on first use.
