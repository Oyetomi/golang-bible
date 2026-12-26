# Claims Audit: `appendix/20-security-tooling-in-go.mdx` (`security-tooling-in-go`)

## Proofread pass (2026-12-26, Go 1.27.4)

### Verified claims
- **Classic BPF SYN-scan filter** (`<UnderTheHood>`): Verified offsets & jump counts for IPv4 `SOCK_RAW`/`IPPROTO_TCP` packets (Off 9 = IPv4 protocol 6, Off 33 = 20+13 TCP flags byte; `SkipFalse: 3` -> `RetConstant{0}`, `0x12` `SkipTrue: 2` -> `RetConstant{65535}`, `0x04` `SkipTrue: 1` -> `RetConstant{65535}`).
- **Linux `raw(7)` sockets**: `IPPROTO_RAW` implies `IP_HDRINCL` and is send-only; `IPPROTO_TCP` receives incoming TCP replies.
- **All 5 `<CodeWalk>` line ranges**: Verified exact 1-indexed lines for `inScope`, bounded worker-pool prober, token bucket, `classify`/`leaksInternals`, and authz-matrix fuzzer.

### Fixes applied
1. **Major factual bug across Stop 1, Stop 2, `<PacketAnim>`, `<CodeWalk>` #1, `<Gotcha>`, `<QuickCheck>` #1, Exercise 1, and `<Recap>` (`notacme.test` vs `acme.test.evil.com`)**: The chapter repeatedly claimed `"acme.test.evil.com"` ends with `"acme.test"` and would pass `strings.HasSuffix(host, "acme.test")` — factually false (`"acme.test.evil.com"` ends with `"evil.com"`, fooling `Contains`/`HasPrefix`, whereas `"notacme.test"` is the suffix bypass that ends with `"acme.test"` without the leading dot). Corrected every occurrence consistently and aligned `<CodeWalk>` #1 steps (`35-36`, `37-46`).
2. **Stop 3 `inScope` case-sensitivity & empty-host guard**: Updated `inScope` in the worker-pool prober to guard `u.Hostname() == ""` and lowercase `a` before `host ==` (matching `<CodeWalk>` #2's note with zero line-number shift).
3. **Cross-chapter definition alignment (`<Define term="IDOR / BOLA">`, line 591)**: Aligned with `part-3/13:50` and `appendix/19:141` (`reads or modifies` without verifying authorization; OWASP API Security Top 10 `API1:2023`).
4. **`<UnderTheHood>` formatting & Exercise 4**: Replaced raw LaTeX `$\to$` and `$M$` with Unicode `→` and plain `M`; noted adding a stop channel + `defer t.Stop()` in Exercise 4's `Bucket`.
5. **Acronym glosses**: Expanded `CTF`, `CA`, `VPS`, `venv`, `PoC`, `NIC`, `DoS`, `PCAP`, and `10GbE+` on first use.
