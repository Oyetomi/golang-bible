# Claims Audit: `appendix/26-high-value-bug-classes.mdx` (`high-value-bug-classes`)

## Proofread pass (2026-12-26, Go 1.27.4)

### Verified claims
- **Odysseus CVEs (`CVE-2026-70619` + `CVE-2026-70620`)**: Verified via NVD / cve.org search — real 2026 vulnerabilities in Odysseus (missing admin guard on server-wide embedding endpoint management prior to commit `bf325f6`, plus SSRF in embedding URL validation prior to commit `87babb5`).
- **OAuth 2.0 Security Best Current Practice (`RFC 9700`)**: Published January 2025; mandates exact string matching for `redirect_uri` (with narrow loopback port exception for native apps) and CSRF protection via PKCE / `state`.
- **Go module privacy env vars (`go help private`)**: Confirmed `GOPRIVATE` defaults both `GONOPROXY` and `GONOSUMDB`, while `GOINSECURE` allows insecure fetch schemes without disabling checksum-database verification.
- **RFC 9113 §8.2.2 & RFC 9112**: Confirmed HTTP/2 forbids connection-specific header fields (`Transfer-Encoding`), and PostgreSQL `READ COMMITTED` vs `REPEATABLE READ` row-update behavior matches PostgreSQL MVCC semantics.
- **Stop 3 `<CodeWalk>` line ranges**: Verified `13-15`, `18-22`, `24-32`, `34-38` are exact 1-indexed lines.

### Fixes applied
1. **Cross-chapter `OAuth` alignment (`appendix/26:20, 228, 230, 235`)**: Fixed `<Define term="OAuth (Open Authorization)">` from `"A delegated-login protocol"` to `"A delegated-authorization protocol — not an authentication (login) protocol by itself"`, noting OpenID Connect (OIDC) layers sign-in on top (aligning with `appendix/35:111`). Updated HeroCard item 2, Stop 2 intro, and `<Define term="OAuth state">` accordingly.
2. **Cross-chapter `IMDS` alignment (`appendix/26:483`)**: Harmonized `<Define term="IMDS (instance metadata service)">` with `appendix/19:811` (explicitly noting `169.254.169.254` on AWS, GCP with `Metadata-Flavor: Google`, and Azure with `Metadata: true`, plus temporary IAM role credentials).
3. **Stop 1 count & `<CodeWalk>` #1 line ranges**: Fixed intro prose saying `"should only allow one"` to `"should only allow ten"` (matching `balance: 10` and `withdraw(a, 1)`); adjusted `<CodeWalk>` #1 ranges to `13-21`, `23-32`, `35-50`, `53-58`.
4. **Stop 2 misnomer**: Renamed `validRedirectRacy` / `racy=` to `validRedirectWeak` / `weak=` in the OAuth prefix-match `<GoPlayground>` and its expected output block (it demonstrates prefix matching, not a race condition).
5. **Minor polish & glosses**: Fixed duplicate `"Instagram/Microsoft/Instagram"` in Sources callout; replaced `"piped HTTP requests"` with `"back-to-back or pipelined HTTP requests"`; expanded `SSO`, `CSRF`, `PRNGs`, `IAM`, `CNAME`, `CORS/CSP`, `CDN`, `CI`, `RCE`, `RAG`, and `authz`.
