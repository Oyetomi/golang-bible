# Chapter 34 Practice Range: HTTP Response Headers (CSP, Clickjacking, HSTS, MIME Sniffing)

A standalone, loopback-only Go environment reproducing the high-impact web platform security header misconfigurations: **Missing Frame Protection (Clickjacking)**, **Permissive CSP with `unsafe-inline`**, **Missing HSTS**, and **Missing MIME Sniffing Protection (`nosniff`)**, paired with modern defense-in-depth security header hardening.

---

## Quick Start

```bash
# 1. Start the range server on http://127.0.0.1:8634
go run ./cmd/range

# 2. In another terminal, run the automated exploit proof-of-concept
./run.sh

# 3. Run the Go unit test suite
go test -v .
```

---

## Challenge Overview

### 1. Missing Framing Protection & Clickjacking (`GET /v0/portal` vs `GET /v1/portal`)
- **Vulnerability:** The Meridian Bank wire transfer portal omits both `X-Frame-Options` and the modern CSP `frame-ancestors` directive. Any untrusted website (e.g. `https://attacker.evil`) can embed the sensitive portal inside an invisible `<iframe>` and trick authenticated users into clicking unauthorized actions (UI redressing / clickjacking).
- **Exploitation:** A plain visit to `/v0/portal` shows the frameable page but **no flag** — the exploit is the framing context, not the URL. Send the request the way an embedded iframe does (`Sec-Fetch-Dest: iframe`, or `Referer: https://attacker.evil`); only then does the portal render its framed state and expose `FLAG{clickjacking_unframed_transfer_portal_6201}`. The `POST /v0/portal/transfer` clickjacked submit is gated the same way.
- **Defense (`GET /v1/portal`):** The server attaches:
  ```http
  X-Frame-Options: DENY
  Content-Security-Policy: frame-ancestors 'none'
  ```
  Modern browsers immediately refuse to render the document in any nested browsing context. Framed requests are rejected with `403 Forbidden`.

### 2. Leaky CSP with `unsafe-inline` & Missing HSTS / Nosniff (`GET /v0/app` vs `GET /v1/app`)
- **Vulnerability:** The web banking app employs a leaky Content Security Policy:
  ```http
  Content-Security-Policy: default-src 'self'; script-src 'self' 'unsafe-inline' https:; style-src 'self' 'unsafe-inline'
  ```
  The inclusion of `'unsafe-inline'` completely disarms script injection defenses, permitting arbitrary inline `<script>` tags to execute. Furthermore, the application completely omits `Strict-Transport-Security` (leaving connections susceptible to SSL-stripping) and `X-Content-Type-Options: nosniff` (allowing browser MIME-type confusion attacks).
- **Exploitation:** The flag is **not printed into the page source** or the JSON diagnostics. It is revealed only by the simulated CSP-enforcing browser:
  ```bash
  curl -G "http://127.0.0.1:8634/v0/app/browse" \
    --data-urlencode "inject=<script>alert(document.cookie)</script>"
  ```
  The reflected script executes under `'unsafe-inline'`, the response reports `attacker_script_executed: true`, and the flag appears. Without an executed attacker script there is no flag.
- **Defense (`GET /v1/app`):** The hardened handler enforces defense-in-depth:
  - **Cryptographic Nonce CSP:**
    ```http
    Content-Security-Policy: default-src 'self'; script-src 'self' 'nonce-<crypto-nonce>'; object-src 'none'; base-uri 'none'; frame-ancestors 'none'
    ```
    `'unsafe-inline'` is gone, the blanket `https:` script source is gone, and only scripts carrying a valid cryptographic nonce can execute. Nonces are **single-use** (the simulated browser consumes one when its script runs, so a replayed or stolen nonce is dead) and **pruned** after five minutes.
  - **HSTS Enforcement:**
    ```http
    Strict-Transport-Security: max-age=31536000; includeSubDomains; preload
    ```
    Instructs browsers to strictly upgrade all connections to HTTPS for 1 year, including subdomains.
  - **MIME Sniffing Prevention:**
    ```http
    X-Content-Type-Options: nosniff
    ```
    Prevents browsers from executing non-script MIME types as executable JavaScript.
  - **Context-Aware Escaping:** Injected user input is safely sanitized (`html.EscapeString`).

> **The simulated browser.** `/v0/app/browse` and `/v1/app/browse` fetch the page
> in-process, parse its `<script>` elements, and apply the response's `script-src`
> directive: a script executes only if `'unsafe-inline'` is allowed (with no nonce
> in the directive) or its nonce matches a still-valid policy nonce — which is then
> consumed. The model covers `<script>` elements; event-handler attributes are out
> of scope. The optional `?probe=<markup>` argument appends raw markup to the
> simulated DOM to exercise the CSP layer alone (useful on v1 to watch a
> nonce-less script get blocked); it is a browser-side test hook, not a server sink.

---

## Manual Reproduction with curl

### Exploit Clickjacking:
```bash
# Unframed: frameable page, but no flag
curl -i http://127.0.0.1:8634/v0/portal

# Framed context (what an attacker's iframe sends): flag leaked
curl -i -H "Sec-Fetch-Dest: iframe" -H "Referer: https://attacker.evil" http://127.0.0.1:8634/v0/portal

# Verify captured flag
curl -G http://127.0.0.1:8634/verify \
  --data-urlencode "lab=clickjacking" \
  --data-urlencode "flag=FLAG{clickjacking_unframed_transfer_portal_6201}"
```

### Test Framing Hardening:
```bash
# Observe X-Frame-Options: DENY and CSP frame-ancestors 'none'
curl -i http://127.0.0.1:8634/v1/portal

# Observe 403 Forbidden when framing is attempted
curl -i -H "Sec-Fetch-Dest: iframe" http://127.0.0.1:8634/v1/portal
```

### Exploit Leaky CSP:
```bash
# The page itself no longer contains the flag:
curl -i "http://127.0.0.1:8634/v0/app?inject=%3Cscript%3Ealert(1)%3C/script%3E"

# The simulated browser executes the reflected script and reveals the flag:
curl -G "http://127.0.0.1:8634/v0/app/browse" \
  --data-urlencode "inject=<script>alert(document.cookie)</script>"

# Verify captured flag
curl -G http://127.0.0.1:8634/verify \
  --data-urlencode "lab=csp" \
  --data-urlencode "flag=FLAG{csp_unsafe_inline_script_injection_9420}"
```

### Test Strict CSP, HSTS, and nosniff Hardening:
```bash
# Observe nonce CSP (no unsafe-inline, no https:), HSTS, and nosniff headers
curl -i "http://127.0.0.1:8634/v1/app?inject=%3Cscript%3Ealert(1)%3C/script%3E"

# The simulated browser reports the injection blocked — no flag
curl -G "http://127.0.0.1:8634/v1/app/browse" \
  --data-urlencode "inject=<script>alert(1)</script>"

# Exercise the CSP layer alone: a nonce-less script element (escaping bypassed)
# is still blocked and yields no flag
curl -G "http://127.0.0.1:8634/v1/app/browse" \
  --data-urlencode "probe=<script>steal(document.cookie)</script>"
```
