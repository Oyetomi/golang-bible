# Claims Audit: `appendix/23-inside-impersonation-stack.mdx` (`inside-impersonation-stack`)

## Proofread pass (2026-12-26, Go 1.27.4)

### Verified claims
- **Post-quantum `X25519MLKEM768` parameters**: CurveID `4588` (`0x11ec`), X25519 share = 32 bytes, ML-KEM-768 encapsulation key = 1,184 bytes (FIPS 203: `384*3 + 32 = 1184`), default in Go 1.24 (`$GOROOT/src/crypto/tls/common.go:155,813`).
- **TLS extension binary framing**: `supported_groups` (`0x000a`), `ec_point_formats` (`0x000b`, 1-byte list length), `ALPN` (`0x0010`), `GREASE` (`0x?a?a`, 4-byte empty extension), and RFC 8446 §4.2.11 (`pre_shared_key` `0x0029` must be terminal) — verified exact.
- **All 3 `<CodeWalk>` line ranges**: Counted exact 1-indexed lines for `SupportedCurvesExtension` (`12-15`, `17`, `23-28`, `29-33`, `36-45`), `marshalBody` (`60-63`, `65-69`, `70-76`, `81-90`), and `surf` `Impersonate` (`7-12`, `14-18`, `20-25`, `22-24`, `27-33`) — all exact.

### Fixes applied
1. **TLS record vs TCP segment bug (lines 373 & 1231)**: A TLS record holds up to 16 KB — a ~1.5 KB post-quantum `ClientHello` splits across **two TCP segments** (exceeding a ~1,460-byte TCP MSS), not two TLS records. Fixed in `<Define term="X25519MLKEM768">` and `<Recap>`.
2. **Self-contradiction on extension shuffling (lines 609 & 845)**: `<UnderTheHood>` previously listed `GREASE` and `Padding` as shuffled extensions, contradicting Stop 5 `<Callout>` (where leading GREASE, Padding, and PSK stay pinned). Aligned both sections accurately (middle extensions shuffle; GREASE bookends, Padding, and terminal `pre_shared_key` stay pinned).
3. **TLS 1.3 `legacy_version` field (line 340)**: Clarified that `ClientHello.legacy_version` stays at TLS 1.2 (`0x0303`) rather than saying "record-layer version" (which RFC 8446 allows to be `0x0301` on initial ClientHello).
4. **Exercise 4 `GREASE.Read` & acronym glosses**: Explicitly zeroed `b[2], b[3] = 0, 0` in Exercise 4's `GREASE.Read`; expanded `ALPS (Application-Layer Protocol Settings)` and `1-RTT (one round-trip time)` on first use.
