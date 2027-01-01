# Chapter 15, From Function Calls to a Broker: claims

First pass, checked on 2026-12-24. "Read" means the page was fetched and its words read directly.
"Run" means a program of ours showed it, on an Apple M1, 8 cores, macOS 26.3.1, go1.27.4,
nats-server v2.15.4, nats.go v1.56.0.

## Versions
| Claim | Source |
|---|---|
| nats.go v1.56.0 (2026-11-17) and nats-server v2.15.4 (2026-12-15) are the newest releases | proxy.golang.org, `@latest`, read |

## Quotes
| Quote in the chapter | Source, read |
|---|---|
| "A simple example of this trap is when an event is used as a passive-aggressive command. [...] styles the message as an event instead." | martinfowler.com/articles/201701-event-driven.html |
| "at most once, never replayed" | docs.nats.io/concepts/jetstream: "Core NATS delivers messages only to subscribers connected at the moment of publication - at most once, never replayed." |
| "a network timeout means no confirmation, not no write" | docs.nats.io/learn/jetstream/publishing |
| "JetStream doesn't `fsync` every write immediately. [...] without reaching physical disk." | docs.nats.io/learn/clustering/replication-and-r3 |
| "can reduce performance by two to three orders of magnitude" | kafka.apache.org/43/design/design/: "we do not want to require the use of fsync on every write for our consistency guarantees as this can reduce performance by two to three orders of magnitude." |

## When JetStream has really written a message to disk
| Claim | Source |
|---|---|
| The default `sync_interval` is 2 minutes; `always` syncs before each receipt | docs.nats.io/learn/clustering/replication-and-r3: "every write syncs to disk before the leader returns its `PubAck`". Also server/filestore.go, v2.15.4: `defaultSyncInterval = 2 * time.Minute`, and `Sync()` during a write only when `syncAlways` |
| The message is written to the file before the receipt | nats.go v1.56.0, doc of `DefaultPersistMode`; run: 20 x `kill -9` of the broker, 15,897 receipts, 0 missing |
| Jepsen lost 131,418 of 930,005 messages in one run of simulated power failures, NATS 2.12.1 | jepsen.io/analyses/nats-2.12.1, dated 2025-12-08. The page says "lose roughly thirty seconds of writes"; the chapter doesn't say that all had a receipt |
| With three copies, the receipt comes when two have the message | docs.nats.io/learn/clustering/replication-and-r3: "For `R=3`, a quorum is two of three." |
| NATS asks for three copies in production | docs.nats.io/learn/jetstream/surviving-node-loss: "R=3 is the production floor; R=1 belongs on a laptop." |
| "Put them in different places" | Our conclusion from Jepsen's "so long as nodes fail within a few seconds of each other". Not a quote |

## How JetStream behaves
| Claim | How we know |
|---|---|
| A plain publish returns nil when no stream takes the subject; `js.PublishMsg` returns an error | Run: tests of step 15-2 |
| The same `Nats-Msg-Id` within 2 minutes is stored once, and the receipt says `Duplicate` | Run, and nats.go docs of `StreamConfig.Duplicates` |
| Ack wait is 30 s by default; the message is handed out again after it, or after a nak's delay | docs.nats.io/learn/jetstream/delivery-and-acknowledgment, read; run: tests of 15-2, `out/ch15/again.txt` |
| A message that comes back doesn't keep its place in the order | Same page: "A redelivery doesn't slot back into stream order."; run: `again.txt` |
| The client takes up to 500 messages in advance, and the ack wait runs for all of them | nats.go: `DefaultMaxMessages = 500`; run: `inhand.txt`, 357 jobs for 200 messages (334 to 378), 200 with 10 in hand |
| A work-queue stream drops a message once it's acked, and refuses a second consumer | Run: tests of 15-3, `commands.txt`, API error 10100 |
| A new durable name starts at the oldest message | Run: `again.txt`, and a test with 7 waiting against 2 with `OptStartSeq` |
| A listener goes on by itself after the broker restarted | Run: 3 restarts, each next message arrived |
| `InProgress` restarts the ack wait | nats.go v1.56.0, jetstream/message.go: "It resets the redelivery timer on the server." Not run |

## Kafka's names for the same ideas
Source for all: kafka.apache.org/43/design/design/, read. A topic is divided into ordered partitions; a
consumer's position is "a single integer, the offset of the next message to consume"; share groups:
"Records are acknowledged individually". `acks=all`: audit/claims/event-driven-kafka.md, row 5.
"A work queue has no twin" is our summary: Kafka's retention goes by time and size.

## Envelope
CloudEvents requires `id`, `source`, `specversion`, `type`: spec.md on GitHub, main branch, read.

## Measurements (`sh modules/track-disputes/measure.sh 15`, output in out/ch15/)
| Number | File |
|---|---|
| Bus: 4,611 opened, 2,795 never mailed, 0 twice. Broker: 4,212, 0, 20 | killed.txt |
| One publish: 83 ns, 70 µs, 3.96 ms with fsync; 99 of 100 within 2.5 µs, 247 µs, 6.20 ms | cost.txt |
| 357 against 200 jobs | inhand.txt |
| Direct calls 8.82 ms/open (8.69–9.34 ms) vs broker 0.93 ms/open (0.71–1.63 ms); 50 saved / 50 errors direct vs 50 saved / 0 errors / 50 caught up via broker (2026-12-31, load 68.69) | opening.txt |
| 1,000 kills save-then-publish (Postgres + NATS JetStream): 7,870 saved, 7,612 published, 258 lost with no event (2026-12-31, load 61.10) | gap.txt |

The amount lost by the bus depends on our setting: news every 1 ms, 3 ms for each mail. The chapter says so.

## Not checked
- Loss of power. We only killed processes. The chapter says so and points to Jepsen.
- A broker on another machine, and a stream with three copies.
