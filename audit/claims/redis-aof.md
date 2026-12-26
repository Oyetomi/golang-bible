# Claims audit: `redis-aof`

Chapter: `content/track-redis/14-redis-aof.mdx`
Verified against: `go1.27.4 darwin/arm64` (`$GOROOT=/usr/local/go`), Redis AOF persistence docs, macOS `F_FULLFSYNC`.

| Claim | Verdict | Source / Verification |
|---|---|---|
| `<CodeWalk>` #1 (`Append`) claimed "Append can't fail, can't block on a disk", contradicting Stop 2 Step 2 (64 KB `bufio.Writer` flushes to OS when full). | Inaccurate (fixed) | Clarified `<CodeWalk>` step 3 to note `Append` writes into the `bufio.Writer` (flushing to the OS only if the 64 KB buffer fills, caching any error for `Commit`) and never calls `fsync` or touches the socket. |
| `<CodeWalk>` #2 (`SET`: `1-4`, `5-6`, `7`) and group-commit `Commit()` lock order (`syncMu` -> `mu`) and durability invariant (`upTo := a.written` before `a.f.Sync()`). | True | Verified 1-based line numbers and lock ordering / concurrency invariant. |
| Leftover internal path `(all runs are in out/s14-bench-raw.txt)` in Stop 3 Step 2. | Dangling reference (fixed) | Removed dangling internal note not present in the reader's `kv` project. |
| Go's `File.Sync` on macOS (darwin) calls `fcntl(..., F_FULLFSYNC, 0)` to flush the drive's cache. | True | Verified `/usr/local/go/src/internal/poll/fd_fsync_darwin.go:22` (`unix.Fcntl(fd.Sysfd, syscall.F_FULLFSYNC, 0)`). |
| Redis AOF policies (`always`, `everysec` default, `no`), Linux dirty writeback (~30 s default), and `EXPIRE` logged as absolute `PEXPIREAT <key> <unix-ms>`. | True | Redis Persistence docs, https://redis.io/docs/latest/operate/oss_and_stack/management/persistence/ |
| Benchmark medians and counts: `2108300 - 2105691 = 2609`, `2098200 - 2097224 = 976`, `38.6 / 4.5 = 8.58x`, group commit P1 median `33,156.50` (`33,200`), P16 median `194,552.53` (`194,600`). | True | Recomputed directly from raw run numbers in chapter. |
| `<Lab>` ("Write It Down First") starter fails 6 checks; fixed solution passes `go run -race` with `ALL CHECKS PASS`. | True | Extracted and ran starter and solution (`-race`) on Go 1.27.4. |
