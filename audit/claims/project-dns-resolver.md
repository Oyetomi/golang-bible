# Claims Audit: `appendix/21-project-dns-resolver.mdx` (`project-dns-resolver`)

## Proofread pass (2026-12-26, Go 1.27.4)

### Verified claims
- **DNS semantics**: Root → TLD → authoritative delegation, `NXDOMAIN` (rcode 3) vs `NODATA` (empty `NOERROR`), TTL cache expiry (`now >= expires`), CNAME visited-set cycle detection + depth cap, deterministic `AXFR` zone transfer ordering, `dig` formatting, `PTR` / `in-addr.arpa` reverse DNS, and `golang.org/x/net/dns/dnsmessage` — all accurate.
- **All 5 `<CodeWalk>` line ranges**: Counted exact 1-indexed lines for Stage 1 (`Zone`), Stage 2 (`Resolver`), Stage 3 (`Cache`), Stage 4 (`resolveA`), and Stage 5 (`Transfer`) — all exact.
- **Fixture IP note**: Line 127 accurately notes `example.com` moved from `93.184.216.34` to Cloudflare-fronted IPs and that the chapter's zones use fixed in-memory fixtures.

### Fixes applied
1. **`<SpacedRecall>` misleading `tie` prose (lines 43 & 50)**: Both recall ties previously claimed this project decodes raw UDP/53 binary wire-format packets "from the bytes up" / "by hand", contradicting `<UnderTheHood>` (line 745) which explicitly states the project models resolution logic in memory with Go structs while connecting to wire-format UDP/53 conceptually. Rewrote both ties to match what the project actually builds.
2. **Acronym glosses**: Expanded `DNS (Domain Name System)`, `TLD (top-level domain)`, `NXDOMAIN` / `NODATA`, `CNAME (Canonical Name)`, `AXFR (Authoritative Transfer)`, and `PTR (Pointer)` on first use.
