# Claims Audit: `appendix/30-realtime-websockets-webhooks.mdx` (`realtime-websockets-webhooks`)

## Proofread pass (2026-12-26, Go 1.27.4)

### Verified claims
- **`net/http.Hijacker` deadline semantics (`go doc net/http.Hijacker`)**: Confirmed `Hijack()` detaches `net.Conn` from `http.Server`, but previously set `ReadTimeout`/`WriteTimeout` deadlines may remain armed on the returned `net.Conn` until the caller explicitly clears or updates them with `SetDeadline(time.Time{})`.
- **RFC 6455 §5.2 WebSocket framing**: Confirmed `FIN`, `RSV1-3`, 4-bit opcodes (`0x1` Text, `0x2` Binary, `0x8` Close, `0x9` Ping, `0xA` Pong), 7-bit payload-length markers (`0–125`, `126` + 16-bit big-endian, `127` + 64-bit big-endian with MSB 0), and mandatory 4-byte client masking key.
- **Both `<CodeWalk>` line ranges**: Verified Stop 2 (`11-23`, `36-43`, `44-50`, `82-98`) and Stop 7 (`16-20`, `24-40`, `40-40`, `63-76`) against exact 1-indexed Go lines.

### Fixes applied
1. **Stale module path (`appendix/30:560`)**: Replaced deprecated `nhooyr.io/websocket` with `github.com/coder/websocket` in `<UnderTheHood>`, matching lines 356 and 868.
2. **`http.Hijacker` deadline accuracy (`appendix/30:357, 576-577`)**: Clarified that `net/http` stops managing deadlines after `Hijack()` and callers should clear any previously armed `ReadTimeout`/`WriteTimeout` via `conn.SetDeadline(time.Time{})`.
3. **Raw LaTeX & RFC 6455 length-field clarity (`appendix/30:587-589`)**: Replaced `$\le 125$`, `$= 126$`, `$= 127$` with plain Unicode/text and clarified that `126` and `127` are 7-bit marker values encoding payloads of `126–65,535` and `> 65,535` bytes in big-endian order.
4. **Minor accuracy & glosses**: Tightened `<CodeWalk>` #1 Step 4 (`never drained until the end` → `never drained`); expanded `Slowloris`, `HMAC`, and `TTL`.
