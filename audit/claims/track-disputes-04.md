# Claims: chapter 4, Repositories That Own Transactions (`/track-disputes/repositories-transactions`)

Web pages were opened and read on 24 December 2026. "Quote" is the source's own text. The PostgreSQL pages are those
of version 17, https://www.postgresql.org/docs/17/ . Meridian, Acme Coffee, Ana, Ben, Dele and all disputes are
invented. Every number about speed, loss, waiting or size in the chapter is ours: see the last part.

## What a repository is

**1. The word and its meaning.** Martin Fowler, Catalog of Patterns of Enterprise Application Architecture,
https://martinfowler.com/eaaCatalog/repository.html
- Quote: "Mediates between the domain and data mapping layers using a collection-like interface for accessing domain
  objects."

**2. What belongs into a `context.Context`.** https://pkg.go.dev/context (read with `go doc context`, go1.27.4)
- Quote: "Use context Values only for request-scoped data that transits processes and APIs, not for passing optional
  parameters to functions."

## Locks

**3. `FOR UPDATE` keeps others from changing or locking the row until the transaction ends; reading goes on.**
`explicit-locking.html`
- Quote: "This prevents them from being locked, modified or deleted by other transactions until the current
  transaction ends."; "Row-level locks do not affect data querying; they block only writers and lockers to the same
  row."; "Row-level locks are released at transaction end"

**4. There is no limit for waiting.** `explicit-locking.html`
- Quote: "So long as no deadlock situation is detected, a transaction seeking either a table-level or row-level lock
  will wait indefinitely for conflicting locks to be released."

**5. After the wait, `SELECT FOR UPDATE` returns the new row (read committed).** `transaction-iso.html`
- Quote: "In the case of SELECT FOR UPDATE and SELECT FOR SHARE, this means it is the updated version of the row that
  is locked and returned to the client."
- The same page: the search condition "is re-evaluated to see if the updated version of the row still matches". So a
  version check in the `WHERE` works at this level too.

**6. A session that is idle inside a transaction can be ended; off by default.** `runtime-config-client.html`
- Quote: "Terminate any session that has been idle (that is, waiting for a client query) within an open transaction for
  longer than the specified amount of time. [...] A value of zero (the default) disables the timeout."

**7. `lock_timeout` ends a statement that waits too long for a row as well.** `runtime-config-client.html`
- Quote: "Abort any statement that waits longer than the specified amount of time while attempting to acquire a lock on
  a table, index, row, or other database object."

**8. Deadlocks: found after `deadlock_timeout`, one second by default; prevented by a common order.**
`runtime-config-locks.html`, `explicit-locking.html`
- Quote: "This is the amount of time to wait on a lock before checking to see if there is a deadlock condition."; "The
  default is one second (1s)"; "PostgreSQL will detect this situation and abort one of the transactions. The best
  defense against deadlocks is generally to avoid them by being certain that all applications using a database acquire
  locks on multiple objects in a consistent order."

**9. A migration waits for a running change, and later readers wait behind it.** `sql-altertable.html`
- Quote: "An ACCESS EXCLUSIVE lock is acquired unless explicitly noted." That lock conflicts with every other one, also
  with that of a plain `SELECT` (`explicit-locking.html`). Part 1 chapter 18 shows it.

## Isolation

**10. Read committed is the default.** `transaction-iso.html`: "Read Committed is the default isolation level in PostgreSQL."

**11. The stricter levels refuse, and the program has to repeat the whole transaction.** `transaction-iso.html`,
`mvcc-serialization-failure-handling.html`
- Quote: "Applications using this level must be prepared to retry transactions due to serialization failures."; "It is
  important to retry the complete transaction, including all logic that decides which SQL to issue and/or which values
  to use."; "it will always have the SQLSTATE code 40001"; deadlocks "have the SQLSTATE code 40P01"
- The nine results in the chapter's table are ours (`isolation.txt`).

## The table

**12. A constant default doesn't rewrite the table.** `sql-altertable.html`
- Quote: "the default is evaluated at the time of the statement and the result stored in the table's metadata. [...] In
  neither case is a rewrite of the table required."

**13. `NOT VALID` skips the scan, holds for new rows, and `VALIDATE` lets others go on.** `sql-altertable.html`
- Quote: "The constraint will still be enforced against subsequent inserts or updates"; "The validation step does not
  need to lock out concurrent updates"

**14. A partial index has entries only for the rows that fit its condition.** `indexes-partial.html`
- Quote: "The index contains entries only for those table rows that satisfy the predicate."

**15. Row-level security: nothing is visible without a policy; owners and superusers get past it.** `ddl-rowsecurity.html`
- Quote: "If no policy exists for the table, a default-deny policy is used"; "Superusers and roles with the BYPASSRLS
  attribute always bypass the row security system when accessing a table. Table owners normally bypass row security as
  well, though a table owner can choose to be subject to row security with ALTER TABLE ... FORCE ROW LEVEL SECURITY."

## HTTP and tokens

**16. 401 has to say how to get in; 404 may stand for 403.** RFC 9110, sections 15.5.2 and 15.5.4,
https://www.rfc-editor.org/rfc/rfc9110.html
- Quote: "The server generating a 401 response MUST send a WWW-Authenticate header field"; "An origin server that wishes
  to "hide" the current existence of a forbidden target resource MAY instead respond with a status code of 404 (Not
  Found)."

**17. Whoever has a bearer token may use it; it needs an encrypted way and has no place in addresses.** RFC 6750,
https://www.rfc-editor.org/rfc/rfc6750.html
- Quote: "Any party in possession of a bearer token (a "bearer") can use it to get access to the associated resources";
  "bearer tokens need to be protected from disclosure in storage and in transport"; "Bearer tokens SHOULD NOT be passed
  in page URLs", because of "browser history, web server logs, and other data structures"

**18. `rand.Text` and `ConstantTimeCompare`.** `go doc crypto/rand.Text`, `go doc crypto/subtle.ConstantTimeCompare`, go1.27.4
- Quote: "The result contains at least 128 bits of randomness, enough to prevent brute force guessing attacks"; "The time
  taken is a function of the length of the slices and is independent of the contents."

**19. Passwords need a slow hash, because people choose them.** Part 1 chapter 20 of this book, with its own sources.

**20. `pgx.BeginFunc` commits on nil and rolls back on an error.** `go doc github.com/jackc/pgx/v5.BeginFunc`, v5.13.0
- Quote: "If fn does not return an error then it calls Tx.Commit on db. If fn returns an error it calls Tx.Rollback on db."

**21. A row lock is kept in the row, so there's no limit for their number.** `explicit-locking.html`
- Quote: "PostgreSQL doesn't remember any information about modified rows in memory, so there is no limit on the number of
  rows locked at one time. However, locking a row might cause a disk write"

## Measured by us, 24 December 2026

Apple M1, 8 cores, macOS 26.3.1, PostgreSQL 17, go1.27.4. Other programs were running; each file says how high the load
was. Programs in `modules/track-disputes/_measure/ch04`, output in `modules/track-disputes/out/ch04`. Again:
`sh modules/track-disputes/measure.sh 04`.

| In the chapter | Output |
|---|---|
| texts lost before and after | `lostupdate.txt` |
| both kinds of lock, speed and repeats | `locks.txt` |
| a slow function inside `Update`; the transaction that was cut off | `slow.txt` |
| the deadlock, and the same order | `deadlock.txt` |
| three meetings at three isolation levels | `isolation.txt` |
| old disputes: three ways to put them aside | `archive.txt` |
| tokens, 401, 403, 404, giving up twice | `session.txt` |
| row-level security | `policy.txt` |
| what oasdiff says about both changes | `breaking.txt` |

- The 763 of 100,000 are from chapter 1 (`out/ch01/lost-update.txt`).
- "Chapter 3's way" in `lostupdate.txt` is a copy of its three steps on today's tables (`stores.Unlocked`). To check it,
  chapter 3's own program ran the same test once, without a file: 1,465 of 1,500 lost (97.7%).
- The longer trip to the database in `locks.txt` is made by us: the program sleeps for at least 0.5 ms before it sends.
- Why 50 writers with a lock are faster than one (the lock is held for two trips of four) is our explanation. It fits
  the numbers, and wasn't measured by itself.
- Exercise 4 without the sorting: a deadlock after 2.4 seconds. Tried by hand, without a file.
