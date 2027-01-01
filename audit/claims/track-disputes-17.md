# Chapter 17, Outbox and Inbox: claims

First pass, checked on 2026-12-25. "Read" means the page was fetched and its words read directly.
"Run" means a program of ours showed it, on an Apple M1, 8 cores, macOS 26.3.1, go1.27.4, PostgreSQL 17.6,
nats-server v2.15.4, nats.go v1.56.0, pgx v5.13.0, with other programs running. The manual that was read is PostgreSQL 19's.

## Quotes
| Quote in the chapter | Source, read |
|---|---|
| "It is unwise to leave transactions in the prepared state for a long time." | postgresql.org/docs/current/sql-prepare-transaction.html |
| "Unless you're writing a transaction manager, you probably shouldn't be using PREPARE TRANSACTION." | same page |
| "simply do not implement large scalable applications assuming distributed transactions" | Pat Helland, "Life beyond Distributed Transactions", CIDR 2007, cidrdb.org/cidr2007/papers/cidr07p15.pdf. It goes on: "the projects founder because the performance costs and fragility make them impractical" |
| "naturally idempotent"; "the entity must remember they have been processed" | same paper |
| "the notify events are not delivered until and unless the transaction is committed" | postgresql.org/docs/current/sql-notify.html |
| "an inconsistent view of the data"; "multiple consumers accessing a queue-like table" | postgresql.org/docs/current/sql-select.html, on SKIP LOCKED |
| "should always anticipate some duplicate events" | debezium.io, PostgreSQL connector, "consumers should always anticipate some duplicate events" |

## PostgreSQL
| Claim | How we know |
|---|---|
| A number from a sequence isn't given back after a rollback | functions-sequence.html, read |
| A row gets its number at the insert and can be seen at the commit | Run: `out/ch17/bookmark.txt`; transaction-iso.html: a query "sees only data committed before the query began" |
| First LISTEN and commit, then look at the tables | sql-listen.html, read |
| Commits that notify go one at a time, in 17 and in 19 | Source read: `PreCommit_Notify` in async.c, REL_17_STABLE and REL_19_STABLE: an AccessExclusiveLock on "database 0" that is held "till after commit". Run: `cost.txt`, 237 changes a second against 3,981 |
| It stopped a company's database three times in a month | recall.ai/blog/postgres-listen-notify-does-not-scale, read: March 2025, tens of thousands of simultaneous writers. The post's update says that it's fixed in PostgreSQL; the lock is still in the source of 19, so the chapter doesn't repeat that |
| `idle_in_transaction_session_timeout` ends such a session and its locks | runtime-config-client.html, read; run: `vanished.txt`, 10.1 s |
| Linux checks a silent connection first after two hours | man7.org tcp(7): `tcp_keepalive_time`, "The default value is 7200 seconds (2 hours)", read |
| Autovacuum cleans a table when 20% has changed, and counts at 10% | runtime-config-vacuum.html, read |
| An update can leave the indexes alone only if it changes no column that they use | storage-hot.html, read. A column in the condition of a partial index counts too: known from PostgreSQL's source, not on that page |
| An old open transaction keeps dead rows alive | runtime-config-client.html and routine-vacuuming.html, read; run: `size.txt`, 21 ms against 0.45 ms |
| With old statistics the plan is slow | Run: a trial with 50,000 waiting rows took about 1 s for each round until `ANALYZE`; not kept, and the chapter gives no number |
| `pg_snapshot_xmin`, `pg_current_xact_id` | functions-info.html, read; run: `trusted.txt` |
| A reader of the log that is gone keeps the log, without a limit by default; after a crash it repeats | logicaldecoding-explanation.html and `max_slot_wal_keep_size` (default -1), read |

## NATS
| Claim | How we know |
|---|---|
| Ids are remembered for two minutes | docs.nats.io/learn/jetstream/publishing, read; run: `window.txt` (2m0s in the stream's settings) |
| Messages of up to 1 MB by default | Run: `refused.txt`, "maximum payload exceeded" for 1.1 MB |
| NATS takes no part in a two-phase commit | Its documentation describes no prepare step. That's an absence, so no page says it |

## Others
| Claim | How we know |
|---|---|
| A mail provider keeps an `Idempotency-Key` for 24 hours | resend.com/docs/dashboard/emails/idempotency-keys, read |
| 52 doubles after three kills of the forwarder | Part 3, chapter 4, measured there |

## Measured by us (`modules/track-disputes/out/ch17`)
| Numbers | File |
|---|---|
| 1,000 kills for each of four ways, 4 copies at once. One run, no median: these are counts | `killed.txt` |
| From the commit to the listener, 4 ways, medians of 5 runs with 50 changes each | `delay.txt` |
| One change alone, with the row, with the row and the bell, 1 and 50 writers, medians of 5 runs | `cost.txt` |
| 1,000,000 sent messages, a round with and without the partial indexes, an old transaction, how much gets through | `size.txt` |
| "22 of them came after a later one" | One run of step 17-3's test with `SKIP LOCKED` alone, not kept. The number differs from run to run |

"Every fifth kill" and "every third" are 182 and 350 of 1,000. A kill can lose at most one dispute, because each copy
opens one at a time.

## Second half (2026-12-31)

- The session without a broker: `out/ch17/away.txt` (`measure/away`). 3 ms and 201 with the outbox.
- The same with the program after chapter 16: 5,009 ms, 201, `message wasn't published ... context deadline exceeded` in the log, and the letter
  leaves when the broker is back, because nats.go v1.56.0 keeps the publish in its reconnect buffer. Tried by hand on 2026-12-31, without an output file.
- 400 kills for each version: `out/ch17/finished.txt` (`measure/finished`): 38 never and 10 twice of 11,760, against 0 and 3 of 9,580; 64 unsure.
  The first run with 40 kills gave 9 and 0. Counts differ from run to run.
- "fewer disputes in about the same time": both versions ran at the same moment, with the same number of kills and random pauses of 20 to 150 ms.
