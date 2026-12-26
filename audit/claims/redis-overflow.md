# Claims audit: `redis-overflow`

Chapter: `content/track-redis/05-redis-overflow.mdx`
Verified against: `go1.27.4 darwin/arm64` (`$GOROOT=/usr/local/go`), Go Language Specification, Arm A64 ISA / Intel SDM, Swift & Rust overflow rules.

| Claim | Verdict | Source / Verification |
|---|---|---|
| `int8` two's complement: `01111111` = 127, `10000000` = -128, `11111111` = -1; `127 + 1 = -128`; `^5 + 1 = -5`; `-(-128) = -128`. | True | Go Language Specification (`Integer overflow`), https://go.dev/ref/spec#Integer_overflow; verified by running `overflow/cmd/wrap`. |
| `overflow/cmd/wrap/main.go` output and `<CodeWalk>` line ranges (`10-13`, `15-19`, `21-28`, `30-32`). | True | Compiled and ran exact program on Go 1.27.4; output matches byte-for-byte, 1-based line ranges match. |
| Go spec quote: signed integer operations "may legally overflow and the resulting value exists and is deterministically defined by the signed integer representation". | True | https://go.dev/ref/spec#Integer_overflow |
| Constant overflow in `overflow/cmd/const/main.go` fails at compile time at `cmd/const/main.go:10:16` with exact message. | True | Ran `go run ./cmd/const` on Go 1.27.4; compiler error matches byte-for-byte. |
| `overflow/cmd/mid/main.go` prints `(lo+hi)/2 = -7` and `lo+(hi-lo)/2 = 9223372036854775801`. | True | Compiled and ran exact program on Go 1.27.4; output matches byte-for-byte. |
| `sort.Search` and `slices.BinarySearch` compute midpoint as `h := int(uint(i+j) >> 1) // avoid overflow when computing h`. | True | Verified in `/usr/local/go/src/sort/search.go` (lines 63, 105) and `/usr/local/go/src/slices/sort.go` (lines 133, 158). |
| Redis `src/t_string.c` (`incrDecrCommand`) checks `incr < (LLONG_MIN-oldvalue)` and `incr > (LLONG_MAX-oldvalue)` before adding. | True | Redis source `src/t_string.c`, https://github.com/redis/redis/blob/unstable/src/t_string.c |
| `<UnderTheHood>`: arm64 `ADD` sets flags and Swift "always" traps on overflow. | Fixed | On arm64, plain `ADD` does not update NZCV flags (`ADDS` does); Swift traps by default (wrapping `&+` and `-Ounchecked` opt out); `bits.Add64` emits a flag-setting add and carry read (a few instructions). Clarified prose. |
| `<Lab>` ("Before You Add") starter fails 9 checks and fixed solution prints `ALL CHECKS PASS`. | True | Extracted and ran both starter and solution on Go 1.27.4. |
