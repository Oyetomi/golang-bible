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

## Numbers: `sh modules/track-disputes/measure.sh 24`, 24 December 2026

Apple M1, 8 cores, 16 GB, macOS 26.3.1, go1.27.4, PostgreSQL 17.6 from `internal/pgtest` (it doesn't wait for the disk, so nothing here says how
fast a safe write is). Load between 8 and 12, because other programs were running.

| In the chapter | File | Runs |
|---|---|---|
| 8,948 of 10,000 twice, or 0; 9,480 conflicts | `race.txt` | 5 of 2,000 disputes for each way |
| loading: 42, 136, 605, 7,220 µs; 80, 70, 71, 71; 37, 34, 36, 33 | `load.txt` | 7, each the median of 30 to 400 loads |
| the worklist: 95, 107,590, 94 µs; rebuilt in 9.3 s | `size.txt` | 7, and 5 for the rebuild |
| 24.2, 64.9 and 13.9 MB; 280,902 events; 2.8 for each dispute | `size.txt` | counted once; the data is the same on every run |
| 1,455 waiting; 50.1 and 65.4 percent; 56 ms | `questions.txt` | 5 |

What these numbers don't show: the year of disputes is invented (`made/made.go`), and "last day loses more often" was built in, which the chapter
says. The rows were written once, so they have no dead versions from updates. The old answer in `stale.txt` was put into the snapshot by hand.

## Not checked

- Young's book on versioning: only its table of contents was readable, so it isn't cited. Kafka's ticket about expected offsets didn't load, so it isn't mentioned.
- What the chapter says about chapters 15 to 23 follows the shared design, because they aren't written yet. The second pass has to compare.
