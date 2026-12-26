# Claims audit: `redis-pipelining`

Chapter: `content/track-redis/10-redis-pipelining.mdx`
Verified against: `go1.27.4 darwin/arm64` (`$GOROOT=/usr/local/go`), `github.com/redis/go-redis/v9@v9.22.0`, RESP2/3 protocol.

| Claim | Verdict | Source / Verification |
|---|---|---|
| `<CodeWalk>` line ranges for `kv/server/server.go` (`handle`: `1-8`, `9-18`, `19-21`, `22-26`). | True | Verified 1-based line numbers against snippet lines 205–232. |
| Benchmark medians & ratios: `(187, 170, 177) -> 177`, `(207, 208, 209) -> 208`, `1299/495 = 2.62x`, `1754/658 = 2.67x`, `100,000 / 16 = 6,250`, `23.5 / 0.9 = 26.1x`, `1703/1538 = +10.7%`. | Partially rounded (fixed) | `(177 - 160) / 177 = 9.6%` rounds to 10%, `(208 - 173) / 208 = 16.8%` rounds to 17%; updated "9–17%" to "10–17%". All other medians and ratios verified exact. |
| Go sets `TCP_NODELAY` on every TCP connection by default. | True | Verified `/usr/local/go/src/net/tcpsock.go:290` (`setNoDelay(fd, true)`). |
| `go-redis/v9@v9.22.0` probes with `HELLO 2` when `Protocol: 2` is set (and `HELLO 3` by default), sends `CLIENT SETINFO` unless `DisableIdentity: true`, and falls back to RESP2 on Redis error replies. | True | Verified in `~/go/pkg/mod/github.com/redis/go-redis/v9@v9.22.0/redis.go:783-820`. |
| `<Lab>` ("When to Flush") starter fails both pipeline and interactive checks; fixed solution (`if r.Buffered() == 0 { w.Flush() }` + flush on EOF) prints `ALL CHECKS PASS`. | True | Extracted and ran starter and solution on Go 1.27.4. |
