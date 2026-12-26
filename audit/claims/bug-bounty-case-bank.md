# Claims Audit: `appendix/27-bug-bounty-case-bank.mdx` (`bug-bounty-case-bank`)

## Proofread pass (2026-12-26, Go 1.27.4)

### Verified claims
- **VDP CVE Highlights table (8 CVEs)**: Verified all 8 CVEs against NVD / cve.org / vendor advisories via web search:
  - Nagios Log Server: `CVE-2025-29471` (stored XSS via email field -> privesc, <= 2024R1.3.1), `CVE-2025-44824` (BFLA stopping Elasticsearch with read-only API key, < 2024R1.3.2), `CVE-2025-44823` (cleartext admin API keys returned by `get_users`, < 2024R1.3.2).
  - Wazuh: `CVE-2026-25769` (cluster master deserialization RCE, 4.0.0–4.14.2, fixed 4.14.3), `CVE-2026-25770` (cluster node arbitrary file write -> `ossec.conf` root privesc, 3.9.0–4.14.2, fixed 4.14.3), `CVE-2026-25771` (blocking disk I/O in async auth middleware DoS, 4.3.0–4.14.2, fixed 4.14.3).
  - MISP: `CVE-2026-9136` (ShadowAttribute `add` mass-assignment IDOR via `id`, 2.5.37, fixed 2.5.38), `CVE-2026-9137` (CSP report endpoint 1 MB acceptance vs 1 KB log cap, 2.5.37, fixed 2.5.38).
- **Go JSON duplicate-key semantics**: Confirmed `encoding/json` v1 overwrites earlier keys while Go 1.27 `encoding/json/v2` (`$GOROOT/src/encoding/json/v2/arshal.go`) rejects duplicate object member names unless `AllowDuplicateNames` is set.

### Fixes applied
1. **Cross-chapter `OAuth` alignment (`appendix/27:20, 169, 260-262`)**: Fixed `<Define term="OAuth redirect_uri and state">` from `"OAuth is delegated login"` to `"OAuth is delegated authorization (not authentication/login by itself; OpenID Connect (OIDC) layers sign-in on top of OAuth)"`, and aligned HeroCard item 2 and Stop 2 intro (matching `appendix/26:230` and `appendix/35:111`).
2. **Cross-chapter `IDOR / BOLA` alignment (`appendix/27:27-29`)**: Added `OWASP API Security Top 10 (API1:2023)` and `"verifying that this caller is authorized"` to align with `part-3/13:50`, `appendix/19:141`, and `appendix/20:591`.
3. **Raw LaTeX cleanup**: Replaced `$\to$` with Unicode `→` in `<UnderTheHood>` (line 496) and Exercise 2 (line 593).
4. **Go 1.27 note & acronym glosses**: Noted `encoding/json/v2`'s default duplicate-name rejection in `<UnderTheHood>`; spelled out `privesc` -> `privilege escalation` and expanded `ROI`, `CSRF`, `SSO`, `SSRF`, `SQLi`/`RCE`, `LFI`, `XSS`, `CVE`, `DoS`, `BFLA`, `mTLS`, `RPC`, `GC`, `WAF`, and `FSM`.
