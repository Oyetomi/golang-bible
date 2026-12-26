# Claims audit: `redis-tcp-server`

Chapter: `content/track-redis/08-redis-tcp-server.mdx`
Verified against: `go1.27.4 darwin/arm64` (`$GOROOT=/usr/local/go`), RESP2 specification, Redis command replies.

| Claim | Verdict | Source / Verification |
|---|---|---|
| RESP reply prefixes: `+` simple string, `-` error, `:` integer, `$len\r\n...\r\n` bulk string, `$-1\r\n` null bulk string; length prefix is in bytes. | True | Redis RESP protocol spec, https://redis.io/docs/latest/develop/reference/protocol-spec/ |
| `Ọlá` is 3 characters and 6 bytes in UTF-8 (`Ọ` = 3 bytes `e1 bb 8c`, `l` = 1 byte `6c`, `á` = 2 bytes `c3 a1`), so bulk reply is `$6\r\nỌlá\r\n`. | True | Verified UTF-8 byte sequence (`e1bb8c6cc3a1`, 6 bytes, 3 runes) directly from the chapter text. |
| `bufio.Scanner` "drops the `\n`, and `strings.Fields` drops the `\r` along with the spaces". | Inaccurate (fixed) | Inspected `/usr/local/go/src/bufio/scan.go` (`ScanLines` + `dropCR`): default `ScanLines` strips `\r?\n` (both `\r` and `\n`). Fixed prose. |
| `<CodeWalk>` line ranges for `kv/server/server.go` (`Serve`) and `kv/server/commands.go` (`do`). | True | Verified 1-based line numbers against both snippets (`1-2`, `3-8`, `9`; `1-5`, `6-11`, `12-17`, `18-25`, `26-34`, `35-39`). |
| `net.Listen("tcp", "127.0.0.1:0")` asks the OS for an ephemeral free port reported by `l.Addr()`. | True | https://pkg.go.dev/net#Listen |
| Concurrent map read/write triggers runtime `fatal error: concurrent map read and map write`, uncatchable by `recover`. | True | Go runtime (`internal/runtime/maps.fatal` -> `runtime.fatal`); https://go.dev/doc/faq#atomic_maps |
| Go netpoller uses non-blocking sockets with `epoll` (Linux) / `kqueue` (macOS) and parks goroutines without tying up OS threads. | True | Go runtime netpoller (`/usr/local/go/src/runtime/netpoll_*.go`). |
| `<Lab>` ("Byte for Byte") starter fails and panics on blank line; fixed solution prints `ALL CHECKS PASS`. | True | Extracted and ran starter and solution on Go 1.27.4. |
