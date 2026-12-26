# Claims audit: `redis-errors`

Chapter: `content/track-redis/04-redis-errors.mdx`
Verified against: `go1.27.4 darwin/arm64` (`$GOROOT=/usr/local/go`), Redis `INCR`/`DECR` error messages.

| Claim | Verdict | Source / Verification |
|---|---|---|
| `error` is a built-in interface with a single method `Error() string`; nil interface has empty type and value slots. | True | Go Language Specification (`Errors` / `Interface types`), https://go.dev/ref/spec#Errors |
| `fmt.Errorf("INCR %q: %w", key, ErrNotInteger)` returns `*fmt.wrapError` whose `Unwrap() error` returns `ErrNotInteger`; `%v` returns `errors.New(s)` with no `Unwrap` method. | True | Inspected `/usr/local/go/src/fmt/errors.go` (`errorf`, `wrapError`) and ran `fmt.Printf("%T", err)` -> `*fmt.wrapError` on Go 1.27.4. |
| `kv/cmd/wrap/main.go` output: `err == ErrNotInteger` is `false`, `errors.Is` is `true`, `errors.Unwrap(err) == ErrNotInteger` is `true`, `%v` `flat` prints identical text and `errors.Is(flat, ...)` is `false`. | True | Compiled and ran exact program in `/tmp` on Go 1.27.4; output matches byte-for-byte. `<CodeWalk>` line ranges (`11-14`, `16-19`, `21-23`, `24-25`) match 1-based lines of `kv/cmd/wrap/main.go`. |
| `errors.Is(err, target)` checks equality, then `Is(error) bool`, then repeatedly unwraps `Unwrap() error` or depth-first `Unwrap() []error` (since Go 1.20). | True | Inspected `/usr/local/go/src/errors/wrap.go` (`Is`, `is`) and Go 1.20 release notes, https://pkg.go.dev/errors#Is |
| `strconv.ParseInt("9223372036854775808", 10, 64)` returns `*strconv.NumError` wrapping `strconv.ErrRange`; `errors.As(err, &numErr)` and `errors.Is(err, strconv.ErrRange)` are both `true`. | True | Ran `go doc strconv.NumError` and `kv/cmd/errs/main.go` on Go 1.27.4; output matches byte-for-byte. Clarified inline comment to state `strconv.ParseInt` returns `*strconv.NumError` with `strconv.ErrRange` wrapped inside it. |
| Incrementing `int64(9223372036854775807)` (`math.MaxInt64`) wraps silently to `-9223372036854775808` (`math.MinInt64`) with no error or panic; decrementing `math.MinInt64` wraps to `math.MaxInt64`. | True | Go spec (`Integer overflow`), https://go.dev/ref/spec#Integer_overflow; observed `INCR big -> -9223372036854775808` when running `kv/cmd/errs` on Go 1.27.4. |
| Redis sends `ERR value is not an integer or out of range` and `ERR increment or decrement would overflow` for `INCR`/`DECR` failures. | True | Redis `t_string.c` (`incrDecrCommand` / `getLongLongFromObjectOrReply`), https://redis.io/docs/latest/commands/incr/ . Clarified that the sentinel strings omit the `ERR ` prefix which the server adds. |
| `errors.Join(err1, err2)` produces an error with `Unwrap() []error` whose `Error()` puts each message on its own line and matches both errors under `errors.Is`. | True | https://pkg.go.dev/errors#Join |
| `<Lab>` ("Errors a Client Can Read") starter fails 6 checks and fixed solution (`%w` + `errors.Is` switch + `"ERR internal error"` fallback) prints `ALL CHECKS PASS`. | True | Extracted and ran both starter and solution in `/tmp` on Go 1.27.4. |
