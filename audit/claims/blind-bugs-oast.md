# Claims — `appendix/54-blind-bugs-oast`

## Proofread pass (2026-12-26)

| Claim / Fact | Location | Verification | Status |
| --- | --- | --- | --- |
| Cross-chapter `IMDS` definition alignment (`appendix/19:811`, `appendix/26:483`, `appendix/54:430`) | Stop 4 `<Define term="IMDS (instance metadata service)">` (line 430) | Aligned with `appendix/19` and `appendix/26`: `169.254.169.254` on AWS, GCP (also `metadata.google.internal` with `Metadata-Flavor: Google`), and Azure (`Metadata: true`), plus comparable local endpoints on other clouds, and IMDSv1 vs IMDSv2 `PUT` session token | Fixed |
| `netip.Addr` IPv4-mapped IPv6 bypass (`::ffff:169.254.169.254` / `::ffff:127.0.0.1`) | Stop 6 `egressPolicy.check`, `blockedAddr`, and Exercise 5 `blockedAddr` | Added `ip = ip.Unmap()` before `IsLoopback() \|\| IsPrivate() \|\| IsLinkLocalUnicast() \|\| IsUnspecified()` so IPv4-in-IPv6 addresses cannot bypass egress checks | Fixed |
| Plain-text JSX props (`<CodeWalk>` `note`, `<ExecTimeline>` `note`) | Lines 174, 278, 279 | Verified `components/course/CodeWalk.tsx:170` renders `{now.note}` as plain text; stripped literal backticks and `*` emphasis markers | Fixed |
| Exercise 4 `qname` DNS label length validation (RFC 1035 max 63 bytes / compression bits `0xC0`) | Exercise 4 (line 1112) | Added `if n > 63` check and executed Exercise 4 hex packet on `go1.27.4` | Fixed |
| Stop 3 `<CodeWalk>` 1-indexed ranges (`31-46`, `48-62`, `64-88`) | Lines 275–380 | Verified all 3 ranges exact | Verified |
| Stop 6 `encoding/xml` DOCTYPE/entity non-resolution claim | Stop 6 `<GoPlayground>` & `<UnderTheHood>` | Verified `encoding/xml` ignores DOCTYPE and rejects undeclared `&xxe;` in Strict mode / passes literal text in lax mode | Verified |
| `<SpacedRecall>` & Sources chapter references (`appendix/19`, `20`, `21`, `22`, `26`, `33`, `34`, `35`) | Lines 44, 51, 1365 | Verified all filenames exist in `content/appendix/` | Verified |
| `<Lab>` starter fails & solution passes all 3 checks | Lines 1211–1348 | Executed via `go run` on `go1.27.4` (see proofread report) | Verified |
