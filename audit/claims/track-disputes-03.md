# Claims: chapter 3, Typed SQL (`/track-disputes/typed-sql`)

Web pages were opened and read on 23 and 24 December 2026. "Quote" is the source's own text. The PostgreSQL
pages are those of version 17, https://www.postgresql.org/docs/17/ . Meridian, Acme Coffee, Dina, Dele and all
disputes are invented. Every number about speed, loss or size in the chapter is ours: see the last part.

## What a commit is

**1. A commit waits for the log, and not for the tables.** `wal-intro.html`
- Quote: "only the WAL file needs to be flushed to disk to guarantee that a transaction is committed, rather
  than every data file changed by the transaction"

**2. After a crash the log is repeated ("redo").** `wal-intro.html`
- Quote: "any changes that have not been applied to the data pages can be redone from the WAL records. (This is
  roll-forward recovery, also known as REDO.)"

**3. A checkpoint writes changed pages to the tables.** `runtime-config-wal.html`: at the latest every five minutes
by default ("The default is five minutes"). The chapter says only "every now and then".

**4. `synchronous_commit = off` answers before the log is on the disk.** `wal-async-commit.html`
- Quote: "a bank would certainly not use asynchronous commit for a transaction recording an ATM's dispensing of
  cash. But in many scenarios, such as event logging, there is no need for a strong guarantee of this kind."
- The same page: the risk is lost data and not damaged data, and it can be chosen for a single transaction.

**5. On a Mac the default doesn't wait for the drive itself.** `wal-reliability.html`
- Quote: "On macOS, write caching can be prevented by setting wal_sync_method to fsync_writethrough."

**6. Numbers from a sequence can have gaps.** `functions-sequence.html`
- Quote: "transaction aborts or database crashes can result in gaps in the sequence of assigned values"

## Tables and types

**7. `NULL` gets past a `CHECK`.** `ddl-constraints.html`
- Quote: "a check constraint is satisfied if the check expression evaluates to true or the null value"

**8. A `CHECK` has to give the same answer on any day.** `ddl-constraints.html`
- Quote: "PostgreSQL assumes that CHECK constraints' conditions are immutable"

**9. Enum values can be added and not removed, and one takes four bytes.** `datatype-enum.html`
- Quote: "Existing values cannot be removed from an enum type"; "An enum value occupies four bytes on disk."

**10. `NOT VALID` skips the old rows; `VALIDATE` checks them while others go on writing.** `sql-altertable.html`
- Quote: "if the NOT VALID option is used, this potentially-lengthy scan is skipped"; "validation acquires only a
  SHARE UPDATE EXCLUSIVE lock on the table being altered". Our measurement agrees (`out/ch03/statuses.txt`).

**11. `timestamptz` keeps a moment, without the zone, to one microsecond.** `datatype-datetime.html`
- Quote: "the value is stored internally as UTC, and the originally stated or assumed time zone is not retained"
- Table 8.9, "Resolution": 1 microsecond. Cut off as a parameter and rounded as text: ours, `out/ch03/times.txt`.

**12. 100 connections, three of them kept back.** `runtime-config-connection.html`: "The default is typically 100
connections"; `superuser_reserved_connections`, default three.

**13. A Mac's clock counts microseconds.** https://github.com/golang/go/issues/22037

## Migration tools

**14. goose** v3.30.2 (25 November 2026). README: "By default, all migrations are run within a transaction", and
`-- +goose NO TRANSACTION` turns it off. `provider_options.go`: "If WithSessionLocker is not called, locking is disabled."

**15. golang-migrate** v4.20.1 (9 September 2026).
- `database/pgx/v5/README.md`: "In PostgreSQL running multiple SQL statements in one `Exec` executes them inside a transaction."
- `FAQ.md`: "Execution stops if a migration fails and the dirty state persists [...] You need to manually fix the
  error and then "force" the expected version." Its Postgres drivers call `pg_advisory_lock`.

**16. Neither of the two compares an old file with what ran.** We searched the source of both versions for a
checksum or a hash of a file, and found none.

**17. Atlas** locks, wraps and compares. https://atlasgo.io/versioned/apply and
https://atlasgo.io/concepts/migration-directory-integrity
- Quote: "Atlas takes an advisory lock while applying migrations"; "--tx-mode file (default) will wrap each pending
  migration into its own transaction"; "The atlas.sum file contains the checksum of each migration file"

**18. In MySQL a `CREATE TABLE` or `ALTER TABLE` commits by itself.** MySQL 8.4 manual, "Statements That Cause an
Implicit Commit", https://dev.mysql.com/doc/refman/8.4/en/implicit-commit.html

## Generators and ORMs

**19. sqlc reads migrations, and `sqlc diff` finds outdated files.** docs of v1.31.1, `howto/ddl.md`: "sqlc supports
parsing migrations from the following tools". `sqlc diff` was run by us.

**20. Versions.** proxy.golang.org: sqlc v1.31.1, 22 April 2026; v1.32.0, 23 December 2026, one day old when this was
written, and it changes the parser for PostgreSQL. So the chapter stays on v1.31.1. pgx v5.13.0, 11 November 2026.

**21. GORM leaves out empty fields, and refuses an update without a condition.** v1.31.2, https://gorm.io/docs/update.html
- Quote: "when updating with struct it will only update non-zero fields by default"; `ErrMissingWhereClause`

**22. ent generates typed Go from a schema.** https://entgo.io/docs/getting-started

## Measured by us, 24 December 2026

Apple M1, 8 cores, macOS 26.3.1, PostgreSQL 17, go1.27.4. Programs in `modules/track-disputes/_measure/ch03`, output
in `modules/track-disputes/out/ch03`. Again: `sh modules/track-disputes/measure.sh 03`.

| In the chapter | Output |
|---|---|
| told, kept and lost after `kill -9` | `killed.txt` |
| what is in the log and in the table after a commit | `commit.txt` |
| the price of waiting; 210 and 920 disputes a second | `cost.txt` |
| changing a list of statuses; `trim(id)` and the index | `statuses.txt` |
| refusals, and `NULL` | `refusals.txt`, `null.txt` |
| eight programs that start together | `nolock.txt` |
| who notices a mistake | `renamed.txt`, `lines.txt` |
| the first and later runs of sqlc | `generator.txt` |
| a server, a schema or a database for tests | `startup.txt` |
| health with a dead database; the restart | `ready.txt`, `restart.txt` |

Tried by hand, without a file: with a database that hangs, `run` was still waiting 50 seconds after the stop signal
when `srv.Close()` was missing, and ended after 30 seconds with it. PostgreSQL stopped by itself about a minute after
its folder was deleted.
