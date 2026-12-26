# Claims audit: `redis-recover`

Chapter: `content/track-redis/15-redis-recover.mdx`
Verified against: `go1.27.4 darwin/arm64` (`$GOROOT=/usr/local/go`), POSIX `rename(2)` / `fsync(2)`, Redis 7+/8 Multi-Part AOF and `redis-check-aof`.

| Claim | Verdict | Source / Verification |
|---|---|---|
| Byte offsets and sizes: `SET user:1 ada` = 34 B (so command 2 starts at offset 34, `2` in `*2` is at offset 35), two `INCR visits` = 26 B each (`34 + 26 + 26 = 86`), `SET user:2 bayo` = 35 B (`-5` leaves 30 B torn tail), 2M `INCR hits` (`24 B` each) = 48,000,000 B -> `SET hits 2000000` = 36 B; `72,757,780 - 24,000,000 + 36 = 48,757,816` B. | True | Verified exact RESP byte counts by hand. |
| `<CodeWalk>` line ranges for `kv/server/aof.go` (`Replay`: `1-7`, `8-23`, `24-32`, `33-40`, `41-42`). | True | Verified 1-based line numbers against snippet lines 181–223. |
| Redis AOF recovery & rewrite defaults: `aof-load-truncated` enabled by default, `redis-check-aof --fix` for mid-file corruption, `auto-aof-rewrite-percentage 100`, `auto-aof-rewrite-min-size 64mb`, Redis 7+ Multi-Part AOF (`base.rdb` + `incr.aof` + manifest), `BGREWRITEAOF` using `fork()` + copy-on-write. | True | Redis Persistence docs, https://redis.io/docs/latest/operate/oss_and_stack/management/persistence/ |
| POSIX `rename(2)` within the same directory atomically updates the directory entry; fsyncing the directory makes the rename durable across power loss. | True | POSIX `rename(2)` / Linux `fsync(2)` man pages. |
| Go `iter.Seq2[string, string]` iterator (`iter` package, Go 1.23+); Go multi-threaded runtime cannot safely `fork()` without `exec`. | True | https://pkg.go.dev/iter , Go runtime design (`syscall.ForkExec`). |
| `<Lab>` ("Trust, but Check") starter fails 4 checks; fixed solution passes `go run -race` with `ALL CHECKS PASS`. | True | Extracted and ran starter and solution (`-race`) on Go 1.27.4. |
