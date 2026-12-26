# Claims Audit: `appendix/35-oauth-oidc-from-the-ground-up.mdx` (`oauth-oidc-from-the-ground-up`)

## Proofread pass (2026-12-26, Go 1.27.4)

### Verified claims
- **RFC 6749 (OAuth 2.0)**: Published October 2012 (OAuth 1.0a RFC 5849 was April 2010).
- **RFC 7636 Appendix B PKCE test vector**: Verifier `"dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"` → S256 challenge `"E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM"` — verified directly on Go 1.27.4 in Exercise 1.
- **RFC 7519 §4.1.4 / §4.1.5 (`exp` / `nbf`)**: Valid window is `nbf <= now < exp` (`nbf` optional).
- **All four `<CodeWalk>` line ranges**: Checked PKCE (`11-15`, `17-21`, `24-33`, `41-42`, `44-45`), `alg:none` (`16-22`, `24-37`, `39-54`, `61-66`), `email_verified` (`5-14`, `16-27`, `33-40`), and canonicalization (`10-13`, `19-25`, `28-34`, `44-46`) — all 100% exact.
- **Local range module**: Confirmed `range/appendix-ch35-oauth` exists in the repository.

### Fixes applied
1. **Cross-chapter `IDOR / BOLA` alignment (`appendix/35:87-89`)**: Updated `<Define term="IDOR / BOLA">` to cite OWASP API Security Top 10 (`API1:2023`) and cover both reads and modifications (`returns or modifies the object without verifying that the caller is authorized`), completing the `IDOR / BOLA` cross-chapter alignment across `part-3/13`, `appendix/19`, `appendix/20`, `appendix/27`, and `appendix/35`.
2. **OAuth 2.0 date (`appendix/35:112`)**: Fixed `OAuth 2.0 (2010)` → `OAuth 2.0 (RFC 6749, 2012)`. (OAuth-is-authorization wording here was already the canonical reference aligned with `appendix/26` and `appendix/27`.)
3. **Chapter reference & Exercise 3 accuracy (`appendix/35:75, 1144`)**: Fixed `"Every BOLA bug in the last chapter"` → `"Every BOLA bug in the broken-access-control chapter"` (the preceding chapter `order: 34` is HTTP Response Headers); aligned Exercise 3's prompt with its code and `<UnderTheHood>` (`nbf <= now < exp, when nbf is present` instead of `"strictly between nbf and exp"`).
4. **Glosses**: Expanded `SAML`, `ROPC`, `JWKS`, and `SPAs` on first use.
