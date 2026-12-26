# Claims audit: `redis-resp`

Chapter: `content/track-redis/09-redis-resp.mdx`
Verified against: `go1.27.4 darwin/arm64` (`$GOROOT=/usr/local/go`), RESP2 specification, Redis `proto-max-bulk-len` and protocol errors, Go fuzzing docs.

| Claim | Verdict | Source / Verification |
|---|---|---|
| RESP arrays of bulk strings (`*3\r\n$3\r\nSET\r\n$11\r\nuser:1:name\r\n$3\r\nAda\r\n`) and `io.Reader` single-method interface (`Read(p []byte) (int, error)`). | True | Redis RESP spec (https://redis.io/docs/latest/develop/reference/protocol-spec/) & https://pkg.go.dev/io#Reader |
| `<CodeWalk>` line ranges for `kv/resp/resp.go` (`ReadCommand`: `1-10`, `11-14`, `15-23`, `24`; `bulk`: `1-12`, `13-16`, `17-26`). | True | Verified 1-based line numbers against both snippets. |
| Redis default `proto-max-bulk-len` is 512 MB (`512 * 1024 * 1024` bytes) and protocol errors (`invalid bulk length`, `invalid multibulk length`, `expected '$', got '...'`) cause Redis to reply `-ERR Protocol error: ...` and close the connection. | True | Redis `src/networking.c` (`processMultibulkBuffer`), https://redis.io/docs/latest/operate/oss_and_stack/management/config/ |
| `Ẹ_káàárọ̀` UTF-8 bytes equal `\xe1\xba\xb8_k\xc3\xa1\xc3\xa0\xc3\xa1r\xe1\xbb\x8d\xcc\x80`; `Àdé` is 5 bytes. | True | Verified UTF-8 byte sequence directly against chapter text. |
| Go `go test -fuzz` uses coverage instrumentation, seed corpus (`f.Add` + `testdata/fuzz`), runs one worker per CPU (`GOMAXPROCS`), stops at first failure, and minimizes before saving. | True | Go Fuzzing docs, https://go.dev/doc/security/fuzz/ |
| `<Lab>` ("Never Trust a Length") verifier text said "eight malformed inputs", but the test slice and description list seven. | False (fixed) | Updated `verifier` from "eight malformed inputs" to "seven malformed inputs". Ran starter (10 failures/panics) and fixed solution (`ALL CHECKS PASS`) on Go 1.27.4. |
