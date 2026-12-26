# Chapter 16, Message Handlers, Middleware and Failures: claims

First pass, checked on 2026-12-24. "Read" means the page was fetched and its words read directly.
"Run" means a program of ours showed it, on an Apple M1, 8 cores, macOS 26.3.1, go1.27.4,
nats-server v2.15.4, nats.go v1.56.0, with other programs running.

## Quotes
| Quote in the chapter | Source, read |
|---|---|
| "only shapes redeliveries that fire when the AckWait timer runs out — it doesn't slow a nak." | docs.nats.io/learn/jetstream/acknowledgment |
| "MaxDeliver drops a message with no dead-letter." | same page |
| "the message is Nacked and it's up to the PubSub to resend it" | watermill.io/docs/middlewares/, on `Retry`: "After MaxRetries, the message is Nacked and it's up to the PubSub to resend it" |

## How JetStream behaves
| Claim | How we know |
|---|---|
| It has no dead-letter place of its own | docs.nats.io/learn/jetstream/acknowledgment: "JetStream has no built-in dead-letter queue." |
| A plain nak brings the message back at once | Same page: "A plain nak retries with no delay."; run: `out/ch16/answers.txt`, `poison.txt` |
| `MaxDeliver` has no limit by default; `AckWait` is 30 s; `BackOff` takes the place of `AckWait` | Same page, read |
| After `MaxDeliver`, the message stays in both kinds of stream, and the consumer has nothing to do | Run: `answers.txt` |
| The only sign is `$JS.EVENT.ADVISORY.CONSUMER.MAX_DELIVERIES...`, a plain NATS message | Run: a trial program that listened to it; not kept |
| `BackOff` shapes only messages without an answer | Run: `answers.txt`; nats.go `consumer_config.go`: "BackOff only applies to messages not acknowledged in specified time, not messages that were nack'ed" |
| `Term`: never again for this consumer; gone from a work queue, still in a normal stream | Run: `answers.txt` |
| `InProgress` starts the clock again | Run: every 300 ms with an `AckWait` of 500 ms, not handed out again in 1.5 s; trial program, not kept |
| `MaxAckPending` is 1,000 by default, and a message in a long pause counts | nats.go docs, read; run with a limit of 5: five messages nacked for 2 s, and a sixth wasn't handed out until then |
| The broker drops an ID that it has seen within two minutes | Chapter 15's claims |
| A header `Nats-Expected-Stream` makes another stream refuse the copy | Run: a test of step 16-4 |
| Two subscriptions under one name: the second replaces the subjects of the first | Run: the starter of step 16-1. Three opened disputes never arrived, two `EvidenceSent` were read as disputes about 0 cents |

## Go
| Claim | How we know |
|---|---|
| `json.Unmarshal` leaves fields alone that the JSON doesn't have | Run: the example in stop 2 |
| `net/http` recovers a panic in a handler | Part 2, chapter 2, measured there |
| Go can't stop a function from outside; a panic in another goroutine ends the program | The language: `recover` works only in the panicking goroutine (go.dev/ref/spec#Handling_panics, read) |
| Yen have no smaller unit | Part 3, chapter 1 (ISO 4217, exponent 0) |

## Watermill (v1.5.3)
| Claim | Source, read |
|---|---|
| A middleware is `func(h HandlerFunc) HandlerFunc`; Retry, Recoverer, PoisonQueue, CircuitBreaker, Deduplicator are ready-made | watermill.io/docs/middlewares/ |
| A requeuer puts messages from the poison topic back | watermill.io/advanced/requeuing-after-error/ |
| 102 messages put aside in one order, 1 in the other | Part 3, chapter 8, measured there |

## Measured by us (`modules/track-disputes/out/ch16`)
| Numbers | File |
|---|---|
| One bad message among 1,000: waits and tries, 6 ways, medians of 5 runs | `poison.txt` |
| A mail server that is down for 30 s: calls, and when the last mail left, 4 ways, 5 listeners each | `outage.txt` |
| Four orders of the layers | `order.txt` |
| D-31 from the first failure to the mail | `letter.txt` (shortened in the text, and the text says so) |

The word "dead letter" comes from the post office: general knowledge, no source opened.

15 tries take 28 to 57 minutes. That's calculated, not measured: the pauses are 1, 2, 4 ... 512 and four times 600
seconds, 3,423 in all, and each is between half and all of that.
