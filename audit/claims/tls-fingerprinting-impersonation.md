# Claims Audit: `appendix/22-tls-fingerprinting-impersonation.mdx` (`tls-fingerprinting-impersonation`)

## Proofread pass (2026-12-26, Go 1.27.4)

### Verified claims
- **Canonical JA3 MD5**: Verified `md5("769,47-53-5-10-49161-49162-49171-49172-50-56-19-4,0-10-11,23-24-25,0") == "ada70206e40642a3e4461f35503241d5"`.
- **Post-quantum `X25519MLKEM768` (Go 1.24 default)**: Verified in `$GOROOT/src/crypto/tls/common.go:155,813` (`X25519MLKEM768 CurveID = 4588`, `0x11ec`, default since Go 1.24).
- **GREASE (RFC 8701) & JA4 spec**: 16 values `0x0a0a..0xfafa` (`v&0x0f0f == 0x0a0a && byte(v>>8) == byte(v)`), JA4 `a_b_c` format (removing SNI `0000` & ALPN `0010` from sorted extensions, appending original-order signature algorithms after `_`) — verified accurate.
- **Both `<CodeWalk>` line ranges**: Counted exact 1-indexed lines for `ja3` (`12-18`, `19-25`, `26-27`, `30-40`) and `JA4` (`19-23`, `25-38`, `45-47`, `49-54`) — all exact.

### Fixes applied
1. **Stop 2 `<Scene>` Frame 1 (major factual error)**: Corrected `"Version 769 = TLS 1.2"` -> `"Version 769 (0x0301) = TLS 1.0 (TLS 1.2 is 771)"` (`0x0301` = 769 is TLS 1.0; `0x0303` = 771 is TLS 1.2).
2. **Stop 1 `<RuntimeStage>` event 6 (self-contradiction)**: Removed `"The edge cannot read these headers, and it does not need to"` which contradicted event 7 (the TLS-terminating anti-bot edge reads the decrypted headers after classifying the ClientHello).
3. **Nonexistent package name (`net/http2`)**: Replaced `net/http2` on lines 622, 648, and 1200 with `golang.org/x/net/http2` (matching line 746).
4. **Exercise 5 & Lab intro role confusion**: Aligned prompt, comment, and Lab intro with the actual test call `Verdict("firefox", "m,a,s,p")` (a Firefox-TLS client sending Chrome's `m,a,s,p` HTTP/2 order).
5. **Lab Bug 1 comment & acronym glosses**: Fixed `"never matches"` -> `"only matches 0x0a0a, missing the other fifteen GREASE values"`; expanded `SNI`, `ALPN`, `EC`, `IANA`, `QUIC`, and `FFI` on first use.
