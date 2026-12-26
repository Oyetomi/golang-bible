# Claims audit: `redis-eviction`

Chapter: `content/track-redis/07-redis-eviction.mdx`
Verified against: `go1.27.4 darwin/arm64` (`$GOROOT=/usr/local/go`), Redis eviction documentation & `src/evict.c`.

| Claim | Verdict | Source / Verification |
|---|---|---|
| `container/list` `list.Element` is 40 bytes (rounded up to 48 by Go's 64-bit allocator), `item{key, value string}` is 32 bytes, `sampledEntry{value string; used uint64}` is 24 bytes; difference is 56 bytes/key (`48 + 32 - 24 = 56`, matching `135.8 - 79.8`). | True | Measured `unsafe.Sizeof` on Go 1.27.4 (`list.Element: 40`, `item: 32`, `sampledEntry: 24`). |
| Miss-rate ratio: 15.8% (LRU) vs 19.1% (random) means random sends ~a fifth more misses (`19.1/15.8 = 1.209`, +20.9%); Recap said "about a fifth fewer misses" (`3.3/19.1 = 17.3%`). | Imprecise in Recap (fixed) | Aligned Recap wording with body: "random sends about a fifth more misses to the database". |
| All 4 `<CodeWalk>` line ranges (`kv/lru.go` `Get` & `Set`, `kv/cmd/mem/main.go`, `kv/sampled.go` `Set`). | True | Verified 1-based line numbers against every snippet. |
| Redis `robj` 24-bit `lru` field wraps every 194 days (`2^24 / 86400 = 194.18` days); default `maxmemory-samples = 5`; eviction pool of 16 entries since Redis 3.0 (`EVPOOL_SIZE = 16`); policies `noeviction` (default), `allkeys-{lru,lfu,random}`, `volatile-{lru,lfu,random,ttl}`. | True | Redis Eviction docs (https://redis.io/docs/latest/develop/reference/eviction/) & Redis `src/evict.c` / `src/server.h`. |
| `<Lab>` ("Least Recently Used, Exactly") starter fails 5 checks and fixed solution prints `ALL CHECKS PASS`. | True | Extracted and ran both starter and solution on Go 1.27.4. |
