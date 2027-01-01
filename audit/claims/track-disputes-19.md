# Claims: chapter 19, Event Contracts and Versions (`/track-disputes/event-contracts`)

All pages were opened and read on 31 December 2026. Ben's new name, the finance team, the weather station, the shop, the library,
the cinema, the bakery and the parcel service are invented. The rules for readers and the order for switching off are our own advice.

## Claims
| Claim | Source |
|---|---|
| "By default, object keys which don't have a corresponding struct field are ignored", and DisallowUnknownFields is the alternative | `go doc encoding/json.Unmarshal`, Go 1.27.4 |
| A missing field and a null leave the zero value, without an error | run on 31 December 2026; changes.txt |
| BACKWARD "means that consumers using the new schema can read data produced with the last schema"; FORWARD is the other way round | [Schema evolution](https://docs.confluent.io/platform/current/schema-registry/fundamentals/schema-evolution.html), Confluent |
| For a change that breaks both, "create a brand-new topic" | the same page |
| "Field numbers should never be reused", and there is a list of reserved ones | [Proto3 guide](https://protobuf.dev/programming-guides/proto3/) |
| JetStream drops a message whose ID it has seen in the same stream in the last two minutes, and still answers | chapter 15, measured there |
| Our broker keeps events for 90 days | the stream's settings in internal/messaging |
| `nats consumer report` exists | [natscli](https://github.com/nats-io/natscli/blob/main/cli/consumer_command.go) |

## Measurements (`sh modules/track-disputes/measure.sh 19`, output in out/ch19/)
| Number | File |
|---|---|
| The report on three mornings: 162.50, 0.00, 324.90 | report.txt |
| Ten changes: six quiet mistakes, two errors, two harmless; Losses finds five of the eight that hurt | changes.txt |
| 699 ns for an event in the second form, and 699 ns for the first form with its lift | lift.txt; other programs were running. A run before gave 773 and 801 |
| About 350 lines | `wc -l` on internal/public, internal/compat, public.go, outside.go and the promise test, 31 December 2026 |

## Checked by running
- The message of the broken promise: amount_cents was renamed in events.go, and the test was run.
- The lab: the starter fails, our answer passes, and an answer that cuts off instead of rounding is caught at 1.001 kg.
