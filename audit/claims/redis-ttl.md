# Claims audit: `redis-ttl`

Chapter: `content/track-redis/06-redis-ttl.mdx`
Verified against: `go1.27.4 darwin/arm64` (`$GOROOT=/usr/local/go`), Go 1.24/1.25 `testing/synctest` docs, Redis `src/expire.c` and `src/dict.h`.

| Claim | Verdict | Source / Verification |
|---|---|---|
| Redis `TTL` returns remaining seconds, `-1` if key exists with no expiry, `-2` if missing/expired; `EXPIRE` returns `0` on missing key; `INCR` keeps TTL while plain `SET` clears it. | True | Redis docs: https://redis.io/docs/latest/commands/ttl/ , https://redis.io/docs/latest/commands/expire/ , https://redis.io/docs/latest/commands/set/ |
| `testing/synctest` was experimental in Go 1.24 (`GOEXPERIMENT=synctest`) and graduated to standard in Go 1.25; fake clock starts at midnight UTC 2000-01-01; durably blocking ops include `time.Sleep`, bubble channels, `sync.WaitGroup.Wait` (added in bubble), `sync.Cond.Wait`, and exclude real I/O and `sync.Mutex`. | Partially imprecise (fixed) | Verified in `/usr/local/go/src/testing/synctest/synctest.go` lines 1–125. Fixed prose that claimed `Wait` was used in this chapter (only `synctest.Test` is used here). |
| `TestTTL` and `TestSweep` pass in `0.00s` under `synctest.Test`; `TestSweep` logs `removed 1000, 1 entries left`. | True | Compiled and ran `TestTTL` and `TestSweep` in `/tmp` on Go 1.27.4 (`0.00s` each; `removed 1000, 1 entries left`). |
| `kv/cmd/leak/main.go` `<CodeWalk>` line ranges (`1-12`, `14-19`, `21-24`, `25-29`, `30-37`, `38-41`). | True | Verified 1-based line numbers against snippet lines 309–349. |
| `kv/store.go` `Sweep` `<CodeWalk>` step 1 claimed each round calls `time.Now()`. | False (fixed) | `now, total := time.Now(), 0` is on line 6, before `for {` on line 7 — `time.Now()` is called once at the start of `Sweep`, not once per round. Fixed `<CodeWalk>` step 1 note. |
| Redis active expire cycle runs 10x/sec (`hz`), samples 20 keys (`ACTIVE_EXPIRE_CYCLE_KEYS_PER_LOOP`), repeats while >10% expired (`ACTIVE_EXPIRE_CYCLE_ACCEPTABLE_STALE`), and caps CPU at 25% (`ACTIVE_EXPIRE_CYCLE_SLOW_TIME_PERC`). | True | Redis `src/expire.c` (`activeExpireCycle`), https://redis.io/docs/latest/commands/expire/ |
| Go maps (including Go 1.24+ Swiss-table maps) never shrink allocated buckets/tables on `delete`; Redis shrinks hash tables below 1/8 fill (`HASHTABLE_MIN_FILL = 8`). | True | Go 1.24 release notes (`runtime` maps) & Go FAQ; Redis `dict.h` (`#define HASHTABLE_MIN_FILL 8`). |
| `<Lab>` ("Gone on Time") starter fails 7 checks and fixed solution prints `ALL CHECKS PASS`. | True | Extracted and ran both starter and solution on Go 1.27.4. |
