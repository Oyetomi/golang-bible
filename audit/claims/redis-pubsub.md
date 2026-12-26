# Claims audit: `redis-pubsub`

Chapter: `content/track-redis/13-redis-pubsub.mdx`
Verified against: `go1.27.4 darwin/arm64` (`$GOROOT=/usr/local/go`), Redis Pub/Sub protocol & `redis.conf` defaults.

| Claim | Verdict | Source / Verification |
|---|---|---|
| Redis Pub/Sub wire format: `subscribe` / `unsubscribe` / `message` 3-element arrays, `pong` 2-element array in subscribed mode, `PUBLISH` returns integer subscriber count, `PUBSUB NUMSUB` returns flat `[channel, count, ...]` array, subscribed-mode error message for disallowed commands. | True | Redis Pub/Sub docs, https://redis.io/docs/latest/develop/pubsub/ and https://redis.io/docs/latest/commands/pubsub-numsub/ |
| Redis default `client-output-buffer-limit pubsub 32mb 8mb 60`. | True | Redis `redis.conf` default (`32mb` hard limit, `8mb` soft limit for `60` s). |
| `<CodeWalk>` line ranges for `kv/server/pubsub.go` (`publish`: `1-4`, `5-6`, `7-15`, `16-17`). | True | Verified 1-based line numbers against snippet lines 326–342. |
| Go buffered channel internals (`hchan` ring buffer, lock, send/recv wait queues), `select` with `default` checking ready cases in random order without parking, `close` waking parked receivers (`ok == false`) and panicking on subsequent send or double close, and safe `delete` during `range` over a Go map. | True | Go Language Specification (`Channel types`, `Select statements`, `For statements`) and `/usr/local/go/src/runtime/chan.go`. |
| `<Lab>` ("Nobody Waits") starter fails (freezes on stuck subscriber); fixed solution passes `go run -race` with `ALL CHECKS PASS`. | True | Extracted and ran starter and solution (`-race`) on Go 1.27.4. |
