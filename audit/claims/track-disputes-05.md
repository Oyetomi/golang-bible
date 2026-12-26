# Claims: chapter 5, Errors and Four Layers of Tests (`/track-disputes/errors-and-tests`)

Pages and package documentation were opened and read on 24 December 2026. "Quote" is the source's own text. Meridian, Acme
Coffee, Harbour Hotels, Dele, Ben and all disputes are invented. Every number about time, coverage or mistakes is ours: see the last part.

## Errors

**1. `errors.Is` compares with `==`, or asks the error's own `Is` method, along the whole chain.** `go doc errors.Is`, go1.27.4,
the same text as https://pkg.go.dev/errors#Is
- Quote: "An error is considered to match a target if it is equal to that target or if it implements a method Is(error) bool such
  that Is(target) returns true."

**2. `errors.AsType` is the form to prefer; `errors.As` can also look for an interface that isn't an error.** `go doc errors.As`
- Quote: "For most uses, prefer AsType. As is equivalent to AsType but sets its target argument rather than returning the matching
  error and doesn't require its target argument to implement error."

**3. Look at PostgreSQL's codes and not at its sentences.** https://www.postgresql.org/docs/17/errcodes-appendix.html
- Quote: "Applications that need to know which error condition has occurred should usually test the error code, rather than looking
  at the textual error message. The error codes are less likely to change across PostgreSQL releases, and also are not subject to
  change due to localization of error messages."
- The same page: `55P03` lock_not_available, `40P01` deadlock_detected, `40001` serialization_failure.

**4. `lock_timeout` ends a statement that waits too long for a lock.** https://www.postgresql.org/docs/17/runtime-config-client.html
- Quote: "Abort any statement that waits longer than the specified amount of time while attempting to acquire a lock on a table,
  index, row, or other database object."
- That it also ends the wait for an advisory lock is what we saw: `out/ch05/flaky.txt`, and the third rule of
  `pgstore/step05_1_test.go`, which failed when we ran it without the repair.

## HTTP

**5. A client shouldn't repeat a request by itself when repeating isn't harmless.** RFC 9110, section 9.2.2,
https://www.rfc-editor.org/rfc/rfc9110.html#section-9.2.2
- Quote: "A client SHOULD NOT automatically retry a request with a non-idempotent method unless it has some means to know that the
  request semantics are actually idempotent, regardless of the method, or some means to detect that the original request was never
  applied." So evidence and giving up may be repeated here: the second try changes nothing.

**6. 409 is for a conflict with the present state, which the user may be able to resolve.** RFC 9110, section 15.5.10
- Quote: "This code is used in situations where the user might be able to resolve the conflict and resubmit the request."

**7. A 401 needs the header `WWW-Authenticate`.** RFC 9110, section 15.5.2; already in chapter 4's claims.

## Tests

**8. In a synctest bubble, time only moves when everybody is durably blocked, and waiting for the network isn't that.**
`go doc testing/synctest`, go1.27.4, the same text as https://pkg.go.dev/testing/synctest
- Quote: "Time in a bubble only advances when every goroutine in the bubble is durably blocked."; not durably blocking: "blocking on
  I/O, such as reading from a network socket"; "Avoid using the network. Use a fake network implementation as needed."
- `out/ch05/synctime.txt` shows it with a real PostgreSQL.

**9. In SQL, `AND` binds more tightly than `OR`.** https://www.postgresql.org/docs/17/sql-syntax-lexical.html (operator precedence).
Seen in the planted mistake: staff got the wrong row.

## Ours

- **Chapter 4's answer to an amount as text** was read from chapter 4's program: `{"code":"bad_json","message":"the body can't be
  read: json: cannot unmarshal string into Go struct field NewDispute.amount_cents of type int64"}`. `out/ch05/words.txt` shows the
  second half, which are the words of package `encoding/json`.
- **All other transcripts and numbers** come from `sh modules/track-disputes/measure.sh 05`, output in `modules/track-disputes/out/ch05`:
  `answers`, `chain`, `thrice`, `synctime`, `layers`, `hundred`, `cover`, `mistakes`, `flaky`. Apple M1, 8 cores, macOS 26.3.1,
  PostgreSQL 17, go1.27.4, with other programs running. Medians and ranges as the files say.
- **The twelve mistakes and the guesses** were written down before the first run. The table came out the same in each complete run.
  In between, only the names of the layers changed ("store" became "repository", and so on).
- **The failure message with the pointer** (`0xc0005022b0`) is from the first of these runs. The message was repaired afterwards.
- **The failed run with `lock timeout`** happened on 24 December 2026 in `go test -race ./...` on the finished program, with a load of
  about 14. It named `migration 0001_disputes.sql`. `Migrate` was repaired afterwards.
- **"Asked for D-1 and D-2, got ..."** was printed by a small test against a copy without the brackets.
- **The solutions of exercises 2, 3 and 4** were compiled and run as printed. Each test failed without its repair and passed with it.
- The lab's starter fails 10 of its 12 checks, and its solution passes all; each was run five times.
