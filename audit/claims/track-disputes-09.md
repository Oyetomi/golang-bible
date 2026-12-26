# Claims: chapter 9, Aggregates: Choosing the Boundary (`/track-disputes/aggregates`)

Web pages and PDFs were opened and read on 25 December 2026. "Quote" is the source's own text. Meridian, Acme Coffee,
Ana, Farah, Tove, Dele, their words and all disputes are invented. Every number about broken rules, speed or size is
ours: see the last part.

## Aggregates

**1. The pattern.** Eric Evans, *Domain-Driven Design Reference* (March 2015), page 16, "Aggregates",
https://www.domainlanguage.com/wp-content/uploads/2016/05/DDD_Reference_2015-03.pdf (the chapter links the page
https://www.domainlanguage.com/ddd/reference/, from which it's downloaded)
- Quote: "Cluster the entities and value objects into aggregates and define boundaries around each."
- Quote: "Use the same aggregate boundaries to govern transactions and distribution."
- Quote: "references to internal members passed out for use within a single operation only". The chapter quotes it from "for use" on.
- Also read there: "Choose one entity to be the root of each aggregate, and allow external objects to hold references to the root
  only"; "Within an aggregate boundary, apply consistency rules synchronously. Across boundaries, handle updates asynchronously."
- Evans's book itself wasn't opened. That the pattern comes from it is said by the Reference and by Vernon.

**2. Three free essays.** Vaughn Vernon, "Effective Aggregate Design", 2011, parts I to III, overview
https://www.dddcommunity.org/library/vernon_2011/, files `Vernon_2011_1.pdf`, `_2.pdf` and `_3.pdf` below
https://www.dddcommunity.org/wp-content/uploads/files/pdf_articles/ (licence CC BY-ND 3.0; we quote short pieces and adapt nothing)
- Part I, quote: "aggregate is synonymous with transactional consistency boundary".
- Part I, in our words: a Product with all its backlog items, releases and sprints as one aggregate. Two users who changed
  different parts of it, and one commit that failed.
- Part I, in our words: about 70% of the aggregates in a project "for the financial derivatives sector" had a root entity with
  value-typed properties only; the others had two to three entities in total. Reported by Vernon from Niclas Hedhman's team.
- Part I also has the purchase order with a limit, from Evans's book: additions that each fit, and together don't. Our dispute
  with credits is the same kind of rule. The chapter doesn't mention the purchase order.
- Part II, quote: "Domain experts are sometimes far more comfortable with the idea of delayed consistency than are developers."
  The chapter says it in its own words.
- Part II, in our words: ask whether it's the job of the user who executes the use case to make the data consistent.
- Part II: "the rule of thumb", and four reasons to break it (user interface convenience, lack of technical mechanisms, global
  transactions, query performance). The chapter's own list of cases is ours and says so ("this is how we see it").

**3. The word.** https://en.wiktionary.org/wiki/aggregate: from Latin *aggregare*, "to flock together", from *grex*, "flock".
The same page has "especially the gravel and sand added to concrete".

**4. Not confirmed, and so not in the text:** the page number 128 of Evans's book that Vernon gives for a sentence on rules across aggregates.

## PostgreSQL

**5. The old neighbours.** https://www.postgresql.org/docs/18/transaction-iso.html, 13.2.1 Read Committed
- Quote: "it is possible for an updating command to see an inconsistent snapshot". It goes on: "it can see the effects of concurrent
  updating commands on the same rows it is trying to update, but it does not see effects of those commands on other rows in the database".
- Our own run shows it with a join and `FOR UPDATE OF d`: `modules/track-disputes/out/ch09/trap.txt` (PostgreSQL 17).

**6. Serializable has to be used by all who take part, and each has to be ready to retry.** The same page: "applications using this level must
be prepared to retry transactions due to serialization failures"; the guarantee is about "any set of successfully committed concurrent
Serializable transactions".

**7. A `CHECK` sees one row.** https://www.postgresql.org/docs/18/ddl-constraints.html
- Quote (not in the chapter): "PostgreSQL does not support CHECK constraints that reference table data other than the new or updated row being checked."
- Our own run: `out/ch09/check.txt`.

**8. A foreign key doesn't make two inserts wait.** https://www.postgresql.org/docs/18/explicit-locking.html: `FOR KEY SHARE` doesn't conflict with itself.
Our measurement 1 had the foreign key, and the rule broke all the same.

## HTTP and Go

**9. `If-Match`, 412, and the repetition.** RFC 9110, section 13.1.1, https://www.rfc-editor.org/rfc/rfc9110.html#section-13.1.1
- Quote: "perhaps because the prior response was lost". The server MAY answer with a 2xx when the change "appears to have already been
  applied". It also warns about cases where several clients send similar changes.

**10. `slices.Clip`, `slices.Clone`, `testing/synctest`.** https://pkg.go.dev/slices, https://pkg.go.dev/testing/synctest, and the documentation of go1.27.4 on
this computer. The two copies that share memory, and the message about `==`, are our own runs.

**11. An optional query parameter breaks the generated Go client** (exercise 3). Our own run with oapi-codegen v2.9.0 and oasdiff on a copy of the
system: "No breaking changes to report", and then the compiler's message that the chapter prints (shortened by the last type).

## Other chapters

**12.** Early credit, and who gives it: chapter 6. Core and supporting parts: chapter 7. Lock and version: chapter 4.
The brief asked for a link to `/part-3/isolation-levels-anomalies`. That chapter doesn't exist, so the text links
`/part-3/transactions-consistency#isolation`.

## Measured by us

Programs in `modules/track-disputes/_measure/ch09/`, output in `modules/track-disputes/out/ch09/`. Again: `sh modules/track-disputes/measure.sh 09`
(about six minutes; `ONLY="rule" sh ...` takes one table). Apple M1, 8 cores, macOS 26.3.1, go1.27.4, PostgreSQL 17, 25 December 2026.

- **The rule broken** (`rule.txt`, load 18): 10,000 disputes of 42.50, 20.00 and 30.00 at the same moment, five disputes at a time, five runs.
  Rows checked first: 9,245 broken (9,085 to 9,658), 69,337.50 too much (68,137.50 to 72,435.00). Serializable, a total with a `CHECK`,
  and our store: 0. Serializable: 16,679 transactions ended for each 10,000 disputes.
- **One unit per dispute or per merchant** (`units.txt`, load 15): 1, 8 and 50 writers, lock and version, five runs of a second. The table in the chapter
  is the second one, with at least 0.5 ms added to each question. The first table of the file is without that.
- **Loading a unit** (`size.txt`, load 16): beside 100,000 disputes of other merchants, with an index on the merchant that the system itself doesn't have.
- **Two people, step by step** (`alone.txt`), **the join that locks** (`trap.txt`), **constraints** (`check.txt`), **a session** (`session.txt`; the
  chapter leaves out a part of each first line, marked with `...`, and breaks long lines).
- **The draft of step 4** ("Get returned version 2 together with 0 early credits"), and what the crowd test says about the five broken stores
  (exercise 2): read from the runner's own tests, run by hand on 25 December 2026. The crowd against Dele's draft: four runs, four failures.
- The first tables of `units` and `size` were taken again, because the load was above 50 while they ran. In both, the merchant's unit lost by a wide margin.
- Not looked into: loading 1,000 disputes takes 24 times as long as 100. PostgreSQL may have chosen another plan.
