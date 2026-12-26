# Chapter 22 Practice Range: TLS Fingerprinting & Browser Impersonation

A standalone, loopback-only Go environment demonstrating how modern bot-detection and anti-scraping systems inspect the TLS ClientHello structure (JA3/JA4 fingerprinting, cipher suite order, extension sequences, and GREASE values) to defeat naive `User-Agent` spoofing before any HTTP headers are evaluated.

The range generates an **in-memory ECDSA P-256 self-signed certificate** on startup, requiring no external certificate authority or on-disk key files.

> **Honesty note on the deep gate:** this range cannot parse a real ClientHello into a JA3 itself (Go's `crypto/tls` does not expose the raw ClientHello byte layout). What it *does* simulate faithfully is the **deployment pattern** every real JA3 gate uses: a TLS-terminating edge (CDN, nginx with a JA3 module, Cloudflare) computes the fingerprint from the handshake and injects it into the origin's request over a channel the client cannot reach. v1 in this range therefore accepts a fingerprint **only when it arrives with proof of trusted origin** — a shared secret (`X-Edge-Auth`) configured via `TLS_PROXY_SECRET`. A client that talks to the origin directly is rejected no matter what fingerprint header it sends. That property — an untrusted caller cannot vouch for its own fingerprint — is real and testable; the header injection is the simulation.

---

## Quick Start

```bash
# 1. Start the range server on https://127.0.0.1:8622
go run ./cmd/range

# 2. In another terminal, run the automated exploit proof-of-concept
./run.sh

# 3. Run the Go test suite
go test -v .
```

Optional: `TLS_PROXY_SECRET=my-secret go run ./cmd/range` overrides the default
edge secret (`meridian-edge-dev-secret`). If you do, export the same value
before `./run.sh`.

---

## Architecture & Design

- **Port:** `8622` (configurable via `PORT` environment variable)
- **Binding:** `127.0.0.1` (loopback-only with middleware IP enforcement)
- **Protocol:** HTTPS with in-memory ECDSA P-256 certificate for `127.0.0.1` and `localhost`
- **TLS Inspection:** Leverages `tls.Config.GetConfigForClient` to record raw `tls.ClientHelloInfo` parameters (`CipherSuites`, `SupportedCurves`, GREASE values) per connection for diagnostics. The v1 *gate* itself consumes the fingerprint assertion injected by the simulated edge (see honesty note above).
- **Trusted proxy channel:** the simulated edge forwards `X-Client-JA3: <fingerprint>` together with `X-Edge-Auth: <shared secret>`; the origin compares the secret in constant time. `X-TLS-JA3` is accepted as an alias for the fingerprint header under the same trust rules.

---

## Challenge Overview

### 1. Naive User-Agent Bot Gate (`GET /v0/api/intel`)
- **Vulnerability:** The legacy threat feed bot gate inspects only the HTTP `User-Agent` header. If the header is standard `Go-http-client`, it rejects the request with `403 Bot Detected (User-Agent)`.
- **Exploitation:** Set a modern Chrome browser `User-Agent`. Because the gate does not verify the underlying transport layer, it trusts the spoofed header and leaks `FlagNaiveUA`.
- **Curl Exploit:**
  ```bash
  # Blocked: default Go client
  curl -k -H "User-Agent: Go-http-client/1.1" https://127.0.0.1:8622/v0/api/intel

  # Bypassed: spoofed Chrome User-Agent
  curl -k -H "User-Agent: Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/122.0.0.0 Safari/537.36" \
    https://127.0.0.1:8622/v0/api/intel
  ```
- **Flag:** `FLAG{naive_user_agent_spoof_bypassed_4189}`

---

### 2. Deep JA3 / TLS Fingerprint Gate, trusted-proxy model (`GET /v1/api/intel`)
- **Mechanism:** In production the origin never sees the handshake. A TLS-terminating edge measures the ClientHello (real Chrome connections include RFC 8701 GREASE values `0x0a0a`, `0x1a1a`, … and browser cipher ordering; Go `crypto/tls` emits no GREASE and uses Go's fixed ordering) and injects the resulting JA3 for the origin. The origin accepts that assertion **only** when it is signed with the proxy↔origin shared secret (`X-Edge-Auth`).
- **Defense (measured by `go test`):**
  - A client sending the *correct* Chrome JA3 as `X-Client-JA3` (or `X-TLS-JA3`) with no secret → `403 Bot Detected (untrusted fingerprint assertion…)`.
  - A client sending a *different* spoofed fingerprint with no secret → `403`.
  - A forged/absent `X-Edge-Auth` secret, even with the correct JA3 → `403`.
  - The trusted edge (correct secret) asserting the allowlisted Chrome JA3 → `200` and `FlagJA3`.
  - A *real* Go or curl TLS client claiming Chrome through the edge would present a non-browser ClientHello on the wire; the edge would assert a non-allowlisted JA3 and the origin rejects it. (This range cannot compute that assertion from the actual handshake — see the honesty note.)
- **Curl Exploit (acting as the simulated trusted edge):**
  ```bash
  # Rejected: self-reported fingerprint, no trusted-origin proof
  curl -k -H "User-Agent: Mozilla/5.0 Chrome/122.0.0.0" \
    -H "X-Client-JA3: 771,4865-4866-4867,0-23-65281-10-11-35-16-5-13-18-51-45-43-27-17513-21,29-23-24,0" \
    https://127.0.0.1:8622/v1/api/intel

  # Accepted: the edge's authenticated assertion (default secret shown)
  curl -k -H "User-Agent: Mozilla/5.0 Chrome/122.0.0.0" \
    -H "X-Edge-Auth: meridian-edge-dev-secret" \
    -H "X-Client-JA3: 771,4865-4866-4867,0-23-65281-10-11-35-16-5-13-18-51-45-43-27-17513-21,29-23-24,0" \
    https://127.0.0.1:8622/v1/api/intel
  ```
- **Flag:** `FLAG{ja3_browser_impersonation_success_6301}`

> Why the flag still unlocks for the PoC: `run.sh` plays the role of the simulated
> edge — it holds the deployment secret and asserts the allowlisted fingerprint over
> the trusted channel, exactly as the real component would. The attack that the gate
> blocks is the client pretending to *be* the edge, and the tests prove that attack
> fails.

---

## Flag Verification

Flags can be verified against the `/verify` endpoint:

```bash
# Verify Naive UA Flag
curl -k "https://127.0.0.1:8622/verify?lab=naive_ua&flag=FLAG{naive_user_agent_spoof_bypassed_4189}"

# Verify JA3 Flag
curl -k "https://127.0.0.1:8622/verify?lab=ja3&flag=FLAG{ja3_browser_impersonation_success_6301}"
```
