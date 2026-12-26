# Claims audit: `redis-shutdown`

Chapter: `content/track-redis/12-redis-shutdown.mdx`
Verified against: `go1.27.4 darwin/arm64` (`$GOROOT=/usr/local/go`), POSIX signal numbers, Docker/Kubernetes defaults, Go `context` & `os/signal` docs.

| Claim | Verdict | Source / Verification |
|---|---|---|
| SIGINT (Ctrl-C) = 2, SIGTERM = 15 (exit status 128 + 15 = 143), SIGKILL = 9 (128 + 9 = 137); Docker default stop grace = 10 s, Kubernetes `terminationGracePeriodSeconds` default = 30 s. | True | POSIX signal numbers, Docker CLI docs (`docker stop`), Kubernetes Pod Lifecycle docs. |
| `<CodeWalk>` line ranges for `kv/server/server.go` (`Shutdown`: `1-4`, `5-16`, `18-23`, `24-25`, `26-34`). | True | Verified 1-based line numbers against snippet lines 291–325. |
| `<ContextTreeAnim>` Frame 4 claimed "`defer cancel()` releases the timer, and the grace context's `Done` never closes." | False (fixed) | Calling `cancel()` on a `context.WithTimeout` context cancels it and closes its `Done()` channel (after `Shutdown` has already returned). Reworded to "`Shutdown` returns nil before the timeout fires, and `defer cancel()` releases the timer." |
| `INCR hits\r\n` is 11 bytes (does not divide 4,096 evenly; `4096 % 11 = 4`); `"PING\r\n"` is 6 bytes (6 MB for 1M), `"+PONG\r\n"` is 7 bytes (7 MB for 1M); `"go\n"` is 3 bytes (`4096 % 3 = 1`). | True | Verified byte lengths and arithmetic (`1116 - 700 = 416`, `79112 - 78994 = 118`). |
| `SetReadDeadline` wakes a blocked `conn.Read` with an error matching `os.ErrDeadlineExceeded`; `signal.NotifyContext` `stop()` restores default signal handling. | True | https://pkg.go.dev/net#Conn , https://pkg.go.dev/os/signal#NotifyContext |
| `<Lab>` ("Last Orders") starter fails 3 checks; fixed solution passes `go run -race` with `ALL CHECKS PASS`. | True | Extracted and ran starter and solution (`-race`) on Go 1.27.4. |
