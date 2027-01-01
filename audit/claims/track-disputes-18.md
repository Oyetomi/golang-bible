# Chapter 18, Ordering: One Dispute at a Time: claims

First pass, checked on 2026-12-25. "Read" means the page was fetched and its words read directly.
"Run" means a program of ours showed it, on an Apple M1, 8 cores, macOS 26.3.1, go1.27.4,
nats-server v2.15.4, nats.go v1.56.0, with other programs running.

## Quotes
| Quote in the chapter | Source, read |
|---|---|
| "A redelivery doesn't slot back into stream order." | docs.nats.io/learn/jetstream/delivery-and-acknowledgment |
| "one message in flight means no overlap between handlers — so use it only when order actually matters." | same page, about `MaxAckPending` 1 |
| "there will be times when one client thinks it is pinned while processing messages when it isn't anymore because the server switched." | nats-architecture-and-design, ADR-42, about pinned clients |
| "Pick the bucket count once, up front" | docs.nats.io/learn/core-nats/subject-mapping |
| "In a distributed system, it is important to realize that the order in which events occur is only a partial ordering." | Lamport, "Time, Clocks, and the Ordering of Events in a Distributed System", 1978, lamport.azurewebsites.net/pubs/time-clocks.pdf |
| "the start time of the current transaction" | postgresql.org/docs/current/functions-datetime.html, about `now()` and its relatives |
| "may be routed to different partitions after the expansion" | kafka.apache.org/43/operations/basic-kafka-operations/ |
| "will always read that partition's events in exactly the same order as they were written" | kafka.apache.org/43/getting-started/introduction |

## Brokers
| Claim | How we know |
|---|---|
| With `MaxAckPending: 1` a failed message comes back before anything new, also after a pause | Run: `out/ch18/ways.txt`, and the tests of step 18-2; read: "a redelivery always comes back before anything new" on the page about delivery |
| A pinned client can take several messages, and one that failed comes back after later ones | Run: `ways.txt` |
| When a copy dies, its line goes on after `AckWait`; with a pin, after the pin's time limit | Run: `ways.txt` (2 s and 4 s were set) |
| A copy that hangs and its successor can have the same message, and the late one finishes last | Run: `holders.txt` |
| `partition(8, 1)` gives the same number as our FNV-1a remainder | Run: `lines.txt`, 10,000 ids through a stream with that transform; server/subject_transform.go, `getHashPartition` |
| The order of decisions in `getNextMsg`: deliver again, then the limit, then the next | nats-server v2.15.4, server/consumer.go, read |
| A `Nak` leaves the message in `pending`; `Ack` and `Term` take it out | Same file, read; run: `ways.txt` |
| A request that waits can catch the message for the copy that hangs | Run: `holders` with ten in hand: the hanging copy got event 1 a second time. Trial, not kept; the fix is in `broker.go` |
| nats.go v1.56.0 can stop asking for 30 seconds with `PullMaxMessages(1)` | jetstream/pull.go, read: `checkPending` asks nothing while `fetchInProgress` is 1, and `pullMessages` sets it back only after the request has left. When the answer is handled before that, `Next` waits until its alarm, twice the heartbeat of 15 s. Run: 5,000 events with a hot line took 34 s in two of three runs; with a second look after 100 ms none did |
| Kafka gives the partitions of a silent consumer to another one | kafka.apache.org/43/configuration/consumer-configs/, `session.timeout.ms` and `max.poll.interval.ms`, read |
| The library by Synadia divides partitions among members that can come and go | github.com/synadia-io/orbit.go, pcgroups/README.md, read |
| The outbox may send twice, and a double can come after something newer | audit/parity/disputes/ch17.md and content/track-disputes/17-outbox-inbox.mdx, stops 3 to 5, read; not run here |
| `notify` will send a mail again when it's unsure | The same page, stop 5, read |
| Two listeners can't have the same command | Test of step 15-3 |
| A consumer with a new name starts at the beginning of the stream | Test of step 15-3 ("an event stays, also for a part that comes later") |

## Go and PostgreSQL
| Claim | How we know |
|---|---|
| `hash/maphash` starts from a random seed; `hash/fnv` always gives the same | pkg.go.dev/hash/maphash; run: the playground |
| `ON CONFLICT DO UPDATE ... WHERE` in a second transaction waits, and then compares with the committed row | Run: test of step 18-3 with two transactions |
| `FOR UPDATE` can't lock a row that isn't there | Run: a trial `InTurn` without the first `INSERT`; two copies both heard true |
| Rolling back removes the note | Run: test of step 18-3 |

## Numbers
All in `modules/track-disputes/out/ch18/`, taken by `sh modules/track-disputes/measure.sh 18`. Medians of
5 runs with the lowest and the highest, the ways measured in turns.
| Claim | File |
|---|---|
| Late events, wrong ends and speed, with 20,000 events | `order.txt` |
| What version checks cost and save, with PostgreSQL on its normal settings (macOS doesn't wait for the disk itself) | `rows.txt` |
| Three ways to keep a line in order | `ways.txt` |
| How many of 100,000 disputes change their line | `grow.txt` |
| 15 tries with the pauses of chapter 16: 28 to 57 minutes. 5 tries: 7.5 to 15 seconds | Chapter 16's claims; `Pause` gives half to all of 1, 2, 4 and 8 s |
| Part 3's numbers aren't repeated here, only linked | |

## Second half (2026-12-31)

- 200 old events again: `out/ch18/yesterday.txt` (`measure/yesterday`), with the programs after chapters 17 and 18.
- "the network counts the same key once": chapter 11, and `network` reads the dispute when it sends (`passEvidenceOn` in `cmd/disputesd/network.go`).
- "Without that line, everything still arrives": `Subscribe` asks for the subject with and without a line (`broker.go`, chapter 18-1).
