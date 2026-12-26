# Claims Audit: `appendix/29-cross-origin-resource-sharing.mdx` (`cross-origin-resource-sharing`)

## Proofread pass (2026-12-26, Go 1.27.4)

### Verified claims
- **WHATWG Fetch CORS specification**: Confirmed CORS-safelisted methods (`GET`, `HEAD`, `POST`), CORS-safelisted request headers (`Accept`, `Accept-Language`, `Content-Language`, `Content-Type`, simple `Range`), preflight cache caps (Chromium 7,200 s, Firefox 86,400 s, WebKit/Safari 600 s), and `Origin` header emission rules (cross-origin + same-origin non-GET/HEAD).
- **Both `<CodeWalk>` line ranges**: Verified Stop 4 (`9-17`, `19-31`, `35-45`, `47-52`) and Stop 6 (`9-13`, `17-22`, `23-29`, `30-35`, `43-57`) against exact 1-indexed Go lines.
- **Local range directory**: Confirmed `range/appendix-ch29-cors` exists in the repository.

### Fixes applied
1. **Factual `HasSuffix` bug (`appendix/29:491, 527-533, 542, 858, 887, 972-990`)**: Fixed the false claim that `strings.HasSuffix(origin, "example.com")` matches `https://example.com.evil.com` (it ends with `evil.com` and defeats `HasPrefix`/`Contains`, not `HasSuffix`; `evil-example.com` and `notexample.com` are the suffix lookalikes). Added `"https://notexample.com"` to Stop 5's `<GoPlayground>` and corrected the prefix-vs-suffix labels in Stop 5, Exercise 5, and the Lab.
2. **Fetch spec accuracy (`appendix/29:293, 651-652`)**: Corrected `Origin` ConceptCard (`and most same-origin ones` → `and same-origin non-GET/HEAD requests`); added `credentials mode`, Safari's 600 s cap, and unconditional `Vary: Origin` guidance for origin-varying endpoints in `<UnderTheHood>`.
3. **Cross-chapter `CORS` alignment & glosses**: Expanded `WHATWG` in `<Define term="CORS (Cross-Origin Resource Sharing)">` (preserving the clean SOP-vs-CORS distinction for alignment with `appendix/38:1184`); expanded `CSRF`, `ACAO`, `CDNs`, `ATO`, `DOM-based XSS`, and `OTP`.
