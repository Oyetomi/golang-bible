# Claims: chapter 10, Network Rules as Data (`/track-disputes/rules-as-data`)

Web pages and PDFs were opened and read on 25 December 2026. "Quote" is the source's own text. The card network, its editions,
days, evidence lists and letters are invented, and so are Meridian, Acme Coffee, Ana, Ben, Idris, Dele and all disputes. The
chapter says so before stop 1. No number of a real card network is in the text.

## Days and time in Go

**1. No constant for a day.** https://pkg.go.dev/time#Duration (package `time`)
- Quote: "There is no definition for units of Day or larger to avoid confusion across daylight savings time zone transitions."

**2. `AddDate` counts on a calendar.** https://pkg.go.dev/time#Time.AddDate
- Read there: "Note that dates are fundamentally coupled to timezones, and calendrical periods like days don't have fixed
  durations." The chapter says it in its own words.

**3. `Date` takes a 32nd.** https://pkg.go.dev/time#Date
- Quote: "October 32 converts to November 1."

**4. Where `LoadLocation` looks.** https://pkg.go.dev/time#LoadLocation
- In our words, in this order: the place in `ZONEINFO`, the system's standard location, `$GOROOT/lib/time/zoneinfo.zip`, the
  package `time/tzdata` if it was imported.
- `FixedZone`: "returns a Location that always uses the given zone name and offset".

**5. The list of time zones changes.** https://www.iana.org/time-zones
- Read there: it's "updated periodically to reflect changes made by political bodies to time zone boundaries, UTC offsets, and
  daylight-saving rules". In the text: "Governments change their clocks now and then".

**6. Clock changes in 2027.** Printed by our own programs with Go's zone data: Berlin's night to 28 March (the first program of
stop 2), and New York from the middle of March on (`out/ch10/dates.txt`: 11 cases right, all others one hour early or 23 late).

## Patterns

**7. Factories.** Eric Evans, *Domain-Driven Design Reference* (March 2015), page 18, "Factories",
https://www.domainlanguage.com/wp-content/uploads/2016/05/DDD_Reference_2015-03.pdf (the chapter links https://www.domainlanguage.com/ddd/reference/)
- Quote: "Create an entire aggregate as a piece, enforcing its invariants."
- When a plain constructor is enough: our own view, and written as such.

**8. Specifications.** Eric Evans and Martin Fowler, "Specifications", https://martinfowler.com/apsupp/spec.pdf
- Quote, from: "The central idea of Specification is to separate the statement of how to match a candidate, from the candidate
  object that it is matched against."

**9. Two kinds of time.** Martin Fowler, "Bitemporal History", https://martinfowler.com/articles/bitemporal-history.html
- Quote: "If we can avoid using bitemporal history, then that's usually preferable as it does complicate a system quite significantly."
- Quote, from: "So the payroll for Sally could record her salary at the time it issues the check, and that's enough for audit purposes."
- Fowler calls the two actual and record history, and names "valid" and "transaction" as other terms. The chapter uses "valid
  time", and "when we learned about it".

**10. Rules engines.** Martin Fowler, "RulesEngine", https://martinfowler.com/bliki/RulesEngine.html
- Quote: "As so often, this can sound plausible but rarely works out in practice." It's about business people who specify the rules
  themselves, without programmers.

**11. The clock.** Mike Hadlow, "The Configuration Complexity Clock", 7 May 2012,
https://mikehadlow.blogspot.com/2012/05/configuration-complexity-clock.html
- In our words: values in the code, a configuration file, a rules engine, a language of one's own, and back to values in the code in
  a worse language. Hadlow adds that he has never seen anybody go all the way round; the chapter doesn't claim that somebody did.

**12. Configuration.** The Twelve-Factor App, III, https://12factor.net/config
- Quote: "everything that is likely to vary between deploys".

**13. `embed`** puts files into the program when it's built: https://pkg.go.dev/embed

## PostgreSQL 17

**14. `num_nulls`** "Returns the number of null arguments": https://www.postgresql.org/docs/17/functions-comparison.html (table 9.3)

**15. Ranges.** https://www.postgresql.org/docs/17/rangetypes.html, 8.17.10: exclusion constraints on a range type for
"non-overlapping"; `btree_gist` for plain types beside it (https://www.postgresql.org/docs/17/btree-gist.html).
- That a gap isn't refused: tried by us, `out/ch10/ranges.txt`.

## Our own numbers and transcripts

All from `sh modules/track-disputes/measure.sh 10`, on an Apple M1, 8 cores, macOS 26.3.1, go1.27.4, PostgreSQL 17.
- `dates.txt`: 10,000 invented cases with a fixed seed, so the load doesn't matter. Wrong dates by edition, and four ways to count.
- `story.txt`: the dates of D-17 and of the processing error from 31 March, and what `Check` says about three mistakes.
- `session.txt`: the real `disputesctl` against the real web layer, with a clock in 2027 and the store in memory.
- `callout.txt` and `lookup.txt`: timings. The load is in the first lines of each file.
- The table "who noticed" at stop 4: five changes of `network.go`, one at a time, each with `go test ./internal/rulebook` and
  `go test -run TestOpenACase ./internal/disputes`, on 25 December 2026.
- That oasdiff finds no break between 3.0.0 and 4.0.0: `TestReleased` in `api/step02_1_test.go` passes.

## Not in the text, because it wasn't confirmed
- That a real network lets the rules of the first day hold for a second round. The chapter says it about ours only.
