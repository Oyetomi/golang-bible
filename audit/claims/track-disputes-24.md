# Accuracy audit: track-disputes chapter 24, event sourcing (first pass)

Chapter: `content/track-disputes/24-event-sourcing.mdx`. All sources were opened on 23 and 24 December 2026, saved, turned into text, and
searched by script for the exact words that the chapter puts in quotation marks. All 12 were found.

## Sources

| Short name | Document | Date | URL |
|---|---|---|---|
| Fowler ES | Martin Fowler, Event Sourcing | 12 December 2005 | https://martinfowler.com/eaaDev/EventSourcing.html |
| Fowler ED | Martin Fowler, What do you mean by "Event-Driven"? | 7 February 2017 | https://martinfowler.com/articles/201701-event-driven.html |
| Fowler CQRS | Martin Fowler, CQRS | 14 July 2011 | https://martinfowler.com/bliki/CQRS.html |
| Young | Greg Young, CQRS Documents | November 2010 | https://cqrs.files.wordpress.com/2010/11/cqrs_documents.pdf |
| InfoQ | Jan Stenberg's report of a talk by Greg Young, A Whole System Based on Event Sourcing is an Anti-Pattern | 26 April 2016 | https://www.infoq.com/news/2016/04/event-sourcing-anti-pattern/ |
| Azure | Microsoft, Azure Architecture Center, Event Sourcing pattern | updated 28 March 2026 | https://learn.microsoft.com/en-us/azure/architecture/patterns/event-sourcing |
| Overeem | Overeem, Spoor, Jansen, Brinkkemper, An Empirical Characterization of Event Sourced Systems and Their Schema Evolution | 2021 | https://arxiv.org/abs/2104.01146 |
| Helland | Pat Helland, Immutability Changes Everything, CIDR 2015 | January 2015 | https://www.cidrdb.org/cidr2015/Papers/CIDR15_Paper16.pdf |
| Debezium | Debezium connector for PostgreSQL | read 23 December 2026 | https://debezium.io/documentation/reference/stable/connectors/postgresql.html |
| nats.go | github.com/nats-io/nats.go, `jetstream/jetstream_options.go` | read 23 December 2026 | https://github.com/nats-io/nats.go |
| Dudycz | Oskar Dudycz, Snapshots in Event Sourcing (background only) | 20 May 2021 | https://www.kurrent.io/blog/snapshots-in-event-sourcing |

## Claims

| In the chapter | Exact words in the source | Where | Confidence |
|---|---|---|---|
| What event sourcing is | "Capture all changes to an application state as a sequence of events." | Fowler ES | high |
| The question behind it: how did we get here | "there are times when we don't just want to see where we are, we also want to know how we got there." | Fowler ES | high. Not quoted |
| The list is the truth, and the state is worked out | "The event store becomes the principal source of truth, and the system state is purely derived from it." | Fowler ED | high. Not quoted |
| A ledger is the same idea | "accounting transactions are an event source for account balances" | Fowler ED | high |
| Accountants don't overwrite | "Accountants don't use erasers or they go to jail." | Helland | high. A joke, and quoted as his words |
| CDC reports rows | "captures row-level changes in the schemas of a PostgreSQL database." | Debezium | high |
| CDC can't say why | our own reasoning: it reads changes of rows | none | high |
| A broker isn't an event store | "Don't confuse an event store with an eventstream message broker. Message brokers such as Apache Kafka typically lack per-entity stream queries and optimistic concurrency." | Azure | high |
| JetStream can refuse by expected sequence | "If the last message on a subject has a different sequence number server will reject the message and publish will fail." (`WithExpectLastSequencePerSubject`) | nats.go | high. Read, not tried |
| The study: 25 engineers, 19 systems, five challenges, the first is changing events | "event system evolution, the steep learning curve, lack of available technology, rebuilding projections, and data privacy" | Overeem, abstract | high |
| One engineer about late reads | "getting people to understand eventual consistency is the biggest hurdle." (engineer E2) | Overeem | high |
| 13 of 25 found it completely different | "In the experience of thirteen of the 25 engineers, thinking in events and state transfers is completely different from thinking in current state and database transactions." | Overeem, in the part on challenges | high. Paraphrased |
| None had gone back, and most wouldn't use it everywhere | "no system returned to a current state model. Still, most engineers state that they would not apply event sourcing in every system." | Overeem, 4.1 | high. The remark about who was asked is ours: the engineers were found in the community and through each other |
| Personal data apart from the events | "A common approach is to store personal data outside the event store and reference it by identifier in events."; the system IdentitySys "separates the events and the" personal information | Azure; Overeem | high. Paraphrased |
| Leave snapshots out at first | "It is generally recommended to handle development without snapshotting as it can always be introduced later as a simple performance enhancement for the system." | Young | high |
| What was taken out of a cart | a story of two companies that want to know about items removed from carts | Young, section on business value | high. Paraphrased |
| A whole system built on it is an anti-pattern | "The single biggest bad thing that Young has seen during the last ten years is the common anti-pattern of building a whole system based on Event sourcing." | InfoQ | high that the report says it. They're the reporter's words, and the chapter says "a report on a talk" |
| Costly there and back | "It's costly to migrate to or from an event sourcing solution" | Azure | high |
| Most systems don't need it | "For most systems and most parts of a system, traditional data management is sufficient." | Azure | high |
| Many event-sourced systems update their lists later | Fowler ED says it needn't be so ("There's no need for event processing to be asynchronous"); Azure calls the result eventually consistent | Fowler ED; Azure | medium for "many": no count |
| People have a right to erasure in many countries, with limits | see the claims file of Part 3 chapter 10 | our own chapter | high |

## Go and PostgreSQL facts, checked by running them

- `errors.AsType` and `omitzero` are in go1.27.4. SQLSTATE 23505 is `unique_violation`.
- A generated column can be part of a foreign key that points at its own table (PostgreSQL 17.6): `out/ch24/table.txt`.
- Identity values are handed out before the commit, so a reader that counts can miss an event: `out/ch24/global.txt`.
- A partial unique index on `data->>'payment_id'`: `out/ch24/unique.txt`.
- The solutions of exercises 2 and 4 and the table of exercise 5 were run in a copy of the system. Exercise 5's `DELETE` too, not its form 2 of the event.

## Numbers: `sh modules/track-disputes/measure.sh 24`, 1 January 2027 (second pass)

Apple M1, 8 cores, 16 GB, macOS 26.3.1, go1.27.4, PostgreSQL 17.6 from `internal/pgtest` (it doesn't wait for the disk, so nothing here says how
fast a safe write is). Load between 3.7 and 8.3, because other programs were running. All row comparisons now run against the real `disputes` and
`early_credits` tables from `internal/disputes/pgstore` (all 15 migrations) and `pgstore.Store.Get`, plus chapter 21's compressed archive.

| In the chapter | File | Runs |
|---|---|---|
| 9,594 of 10,000 twice, or 0; 9,855 conflicts | `race.txt` | 5 of 2,000 disputes for each way |
| loading: 50, 137, 660, 6,960 µs; 83, 71, 71, 72; 48, 47, 47, 47 (`pgstore.Get`) | `load.txt` | 7, each the median of 30 to 400 loads |
| the worklist: 823 µs (real `disputes`), 104.56 ms (SQL on events), 131 µs (worklist); rebuilt in 9.11 s | `size.txt` | 7, and 5 for the rebuild |
| 32.6 MB `disputes` + 1.4 MB `early_credits` = 34.0 MB; 64.8 MB events; 13.9 MB worklist; 280,902 events; 2.81 each | `size.txt` | counted once; the data is the same on every run |
| 1,460 waiting (`59.26 ms`, explicit UTC); 50.1% and 65.4% (`293.40 ms`); D-17 `105 µs` | `questions.txt` | 5 |
| archive size: 13.2 MB (`disputes.*` + `ledger.money_moved`, 480,403 events, 367 `.jsonl.gz` files; 9.4 MB `disputes.*` only); Q1 `71.59 ms` (59-day row span) / `489.55 ms` (full year), Q2 `130.45 ms` (`1,460`), Q3 `397.45 ms` (`50.1%` vs `65.4%`) | `archive.txt` | 5 (`archive.New(files, 8)`) |
| non-test Go + SQL lines: `internal/sourced` 776 lines (725 Go + 51 SQL) vs finished `internal/disputes` (1,318 Go) + `internal/disputes/pgstore` (574 Go + 251 SQL) = 2,143 handwritten (+ 521 sqlc-generated in `pgstore/db/`) | `wc -l` on assembled module | counted once on 2027-01-01 |

What these numbers don't show: the year of disputes is invented (`made/made.go`), and "last day loses more often" was built in, which the chapter
says. The rows were written once, so they have no dead versions from updates. The old answer in `stale.txt` was put into the snapshot by hand.

## Second-pass cross-chapter checks (1 January 2027)

- Checked directly against finished code and MDX of chapters 4, 10, 11, 13, 15, 17, 19, 20, 21, 22 (`internal/disputes`, `internal/messaging/broker.go`, `internal/outbox`, `internal/public`, `internal/archive`, `cmd/disputesd/{events,tellmoney}.go`).
- Fixed: stream retention is 90 days (`MaxAge: 90 * 24 * time.Hour`); chapter 21 uses one key per dispute (`archive/keys.go`), not per person; `disputes` publishes `second_round_opened` and `dispute_decided` (`won`), while early credits appear via `ledger.money_moved`; chapter 19 upcasting bridges `v1`/`v2` while old messages live in the stream/archive.
