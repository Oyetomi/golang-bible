# Claims: chapter 12, Module Boundaries in Go (`/track-disputes/module-boundaries`)

All pages were opened and read on 25 December 2026. Meridian, Acme Coffee, Ben, Farah, Sam, the letters, the renamed column, all
disputes and accounts are invented. The five kinds of coupling, the table of splitting and merging, and "a module is a
decision that others don't have to know" are our own summary. The code and the drawings are ours.

## Quotes
| Quote | Source |
|---|---|
| "a responsibility assignment rather than a subprogram" | D. L. Parnas, "On the Criteria To Be Used in Decomposing Systems into Modules", Communications of the ACM, December 1972, [PDF](https://www.win.tue.nl/~wstomv/edu/2ip30/references/criteria_for_modularization.pdf). Read in the PDF; its text layer has stray spaces and hyphens, so we compared without them |
| "a list of difficult design decisions or design decisions which are likely to change"; "to hide such a decision from the others" | same, last part |
| "there are only two forms of access: local (unexported) and global (exported)" | [Go 1.4 release notes](https://go.dev/doc/go1.4#internalpackages) |
| "Go interfaces generally belong in the package that uses values of the interface type, not the package that implements those values." | [Go Code Review Comments](https://go.dev/wiki/CodeReviewComments#interfaces) |
| "A little copying is better than a little dependency." | [Go Proverbs](https://go-proverbs.github.io/) |
| "It is illegal for a package to import itself, directly or indirectly" | [Go specification](https://go.dev/ref/spec#Import_declarations) |
| "to support gradual code repair while moving a type between packages" | [Go 1.9 release notes](https://go.dev/doc/go1.9#language) |
| "Almost all the successful microservice stories have started with a monolith that got too big and was broken up"; "Any refactoring of functionality between services is much harder than it is in a monolith." | Martin Fowler, [MonolithFirst](https://martinfowler.com/bliki/MonolithFirst.html), 3 June 2015 |
| "Anything that isn't referenceable with constants becomes implicit dependencies that Packwerk can't see." | Shopify, [A Packwerk Retrospective](https://shopify.engineering/a-packwerk-retrospective), 7 February 2024 |
| "only create component diagrams if you feel they add value, and consider automating their creation for long-lived documentation." | [c4model.com, component diagram](https://c4model.com/diagrams/component) |

## Other claims
| Claim | Source |
|---|---|
| Parnas's two versions of the index program; after a change of the storage, the first one changes in every module and the second in one | the paper: "would result in changes in every module" |
| The Go documentation recommends `internal/` for the packages of a server | [Organizing a Go module](https://go.dev/doc/modules/layout), "Server project" |
| Shopify's list of violations grew, and the parts didn't match the code; the tool accepts a list of old violations | the retrospective |
| Fowler names the other side: begin with services to get used to them, and a monolith that can't be cut | MonolithFirst, its later paragraphs |
| Segment: more than 140 services, three engineers, 32 improvements with services and 46 a year later, one bug can take all down | [Goodbye Microservices](https://www.twilio.com/en-us/blog/developers/best-practices/goodbye-microservices), 10 July 2018 |
| C4 has four levels, two are enough for most teams, a container isn't Docker's, level four isn't recommended for long | c4model.com, pages on diagrams, abstractions and code |
| After an error, PostgreSQL takes nothing more in the transaction | run: exercise 3 and the ledger's tests; pgx: "commit unexpectedly resulted in rollback" (`tx.go`) |
| A cached balance costs throughput | Part 3's own measurement, linked and not repeated |

## Measurements (`sh modules/track-disputes/measure.sh 12`, output in out/ch12/, about 5 minutes)
| Number | File |
|---|---|
| 29,617 entries, 67,271 lines, sum 0; 3,592 open for $898,168.72 and the same held; 50 merchants, 0 differ; 19,392 repeats | books.txt. The random lives have a fixed seed |
| Arrows 4, 7, 14; forbidden imports 1, 0, 7; strange tables 0, 0, 2; pairs in a circle 0, 0, 6 | graph.txt. "In a hurry" is our invention: six files in `_measure/ch12/hurry` |
| 28 files, 139 places; `money` 58, `failure` 31, `common` 244 packages, 31 of them from other people | graph.txt |
| Both checks 33 ms (27 to 82), `go list` 134 ms (106 to 298), medians of 5 | graph.txt. Two earlier runs gave 14 and 19 ms, 77 and 237 ms. The machine was busy: they show an order of size and no more |
| No hold, one transaction, a second one: 2.69, 3.90, 5.31 ms (1 writer) and 2.35, 3.63, 5.16 ms (10 writers); 3,818 and 2,468 disputes a second | price.txt, with at least 0.5 ms added to each question; load 18. Without the 0.5 ms the ranges overlap (same file), so the text doesn't use them |
| 100 kills: 50 disputes without a hold (43 to 57), and 0 (0 to 0), medians of 5 rounds | gap.txt, load 25. No speed is measured there |
| The messages of `go build` and of the map | compiler.txt, map.txt |
| A full pool makes another part wait (0.2 ms, 456.7 ms, 0.2 ms: medians of 500 reads), and the limit of a role | `out/ch12/pools.txt`, `_measure/ch12/pools`, on a busy machine: the slowest reads vary a lot, so the chapter quotes only the medians. PostgreSQL 17 docs, CREATE ROLE, read 2027-01-01 |

## Not checked
How often a program dies between two transactions in production. Whether "ten minutes" and "an afternoon" are true for others: they
are figures of speech. The paper's printed page numbers.
