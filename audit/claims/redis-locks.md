# Claims audit: `redis-locks`

Chapter: `content/track-redis/11-redis-locks.mdx`
Verified against: `go1.27.4 darwin/arm64` (`$GOROOT=/usr/local/go`), Kleppmann DDIA Ch. 8 ("How to do distributed locking"), Redis 6+ threading model.

| Claim | Verdict | Source / Verification |
|---|---|---|
| `sync.Mutex` enters starvation mode after a waiter waits > 1 ms. | True | Verified `/usr/local/go/src/internal/sync/mutex.go:55` (`starvationThresholdNs = 1e6`) & line 150. |
| `sync.RWMutex` allows concurrent readers (`RLock`) and exclusive writers (`Lock`); calling `delete` on a Go map under `RLock` causes a data race / `fatal error: concurrent map read and map write`. | True | https://pkg.go.dev/sync#RWMutex & https://go.dev/doc/faq#atomic_maps |
| `BenchmarkLocks` medians (`117/143/203/241`, `111/135/160/167`, `133/83/52/74`) and `redis-benchmark` medians (`737/1338`, `777/1569`, `1015/1521`, `1166/1826`) and ratios (`203/52 = 3.90x`, `1015/1166 = 87.05%`). | True | Recomputed every median and ratio from the raw runs shown in the chapter. |
| `<CodeWalk>` line ranges for `kv/server/server.go` (`shardFor`: `1-2`, `3-6`, `7`). | True | Verified 1-based line numbers against snippet lines 479–486. |
| Redis executes commands on a single thread; Redis 6+ added optional I/O threads for socket reads/writes while keeping command execution single-threaded. | True | Redis documentation (`io-threads`), https://redis.io/docs/latest/operate/oss_and_stack/management/optimization/ |
| `<Define term="Fencing token">` vs `appendix/40:422` ("is an equal token accepted?"). | Clarified (aligned) | Clarified both settings per Kleppmann DDIA Ch. 8 / `PROOFREAD_TASK.md`: storage rejects `<` when one lease can issue multiple writes (accepting `==` from the current holder) and rejects `<=` when each lease allows only a single write. |
| Exercise 2 claimed "`cmd/kv-server` never builds" `NewSharded(16)` with `ReadLocks = true`. | False (fixed) | `cmd/kv-server/main.go` lines 550–553 support `-shards 16 -read-locks`; it is `BenchmarkLocks` (lines 118–120) that omits that combination. Fixed Exercise 2 wording. |
| `<Lab>` ("Sixteen Locks, No Waiting") starter fails and crashes with `concurrent map writes`; fixed solution passes `go run -race` with `ALL CHECKS PASS`. | True | Extracted and ran starter and solution (`-race`) on Go 1.27.4. |
