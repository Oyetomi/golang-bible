# Claims: chapter 26, Documents You Can't Take Back (`/track-disputes/issued-documents`)

All pages were opened and read on 31 December 2026. Meridian, its merchants, their addresses, the tax rate of 19 percent, Farah's
decision and all fees are invented. The table "a draft, a document", the three questions of stop 6 and the table of parts are our
own summary. The code and the drawings are ours. The chapter says that it gives no tax advice.

## Quotes
| Quote | Source |
|---|---|
| "the integrity of the content"; "from the point in time of issue until the end of the period for storage" | Directive 2006/112/EC (VAT), Article 233(1), [consolidated text of 1 January 2024](https://eur-lex.europa.eu/legal-content/EN/TXT/HTML/?uri=CELEX:02006L0112-20240101) |
| "a sequential number, based on one or more series, which uniquely identifies the invoice" | same, Article 226(2) |
| "that amends and refers specifically and unambiguously to the initial invoice" | same, Article 219 |
| "Whatever you decide, you must be consistent." | HMRC, [VAT guide (Notice 700)](https://www.gov.uk/guidance/vat-guide-notice-700), 17.5.1 |
| "the value obtained by nextval is not reclaimed for re-use if the calling transaction later aborts"; "To avoid blocking concurrent transactions" | PostgreSQL 17, [Sequence Manipulation Functions](https://www.postgresql.org/docs/17/functions-sequence.html) |
| "its effects are negated"; "the updated version of the row" | PostgreSQL 17, [Transaction Isolation](https://www.postgresql.org/docs/17/transaction-iso.html), Read Committed |

## Other claims
| Claim | Source |
|---|---|
| The British guide asks for a sequential number "based on one or more series which uniquely identifies the document" | Notice 700, 16.3.1 |
| It allows several ways of rounding a line | Notice 700, 17.5.1: down to 0.1 pence, or to the nearest 1 or 0.5 pence |
| Neither text says what happens when a number is missing | both read for this; the chapter says "in so many words" and sends the reader to somebody who knows their country's rules |
| `INSERT ... ON CONFLICT DO UPDATE` waits like an `UPDATE` | Transaction Isolation: "behaves similarly" |
| A trigger for `TRUNCATE` is possible only for each statement; `DELETE` triggers don't see it | [CREATE TRIGGER](https://www.postgresql.org/docs/17/sql-createtrigger.html), and our test on the table |
| An identity column has a sequence behind it | [CREATE TABLE](https://www.postgresql.org/docs/17/sql-createtable.html), `GENERATED ... AS IDENTITY` |

## Measurements (`sh modules/track-disputes/measure.sh 26`, output in out/ch26/, about three minutes)
| Number | File |
|---|---|
| March opened on two days: 58.67 and 36.00 | live.txt. The change of name, fee and rate is our invention |
| 11.01 and 11.00 for three fees of 19.30 | cents.txt |
| 18,759 of 100,000 differ, at most 3 cents, together 14.29 USD; 2.8, 13.7, 24.9, 33.6 percent by size | rounding.txt, fixed start of the random numbers. One dispute in ten is above $1,000: our assumption, and the share depends on it |
| 200 numbers missing with a sequence, 7,822 collisions with max(n) + 1, 0 and 0 with a locked row | gaps.txt. Eight programs, one failure in fifty. The collisions depend on the timing; the 200 and the zeros don't |
| Documents in a second, and with 5 ms of other work | speed.txt |
| Two fees of 19.35: 7.35, -3.68, 3.67 and 3.68 | worked out by hand: 38.70 * 0.19 = 7.353, 19.35 * 0.19 = 3.6765 |
| Tax inside a price: one sixth at 20%, and rounding both parts misses 1,667 of 10,000 prices | The program in the chapter was run. HMRC VAT Notice 700, section 7.3.1 "VAT fractions" ("the same as one-sixth"), read 2027-01-01. Why 7% and 19% never miss: half a cent in both parts needs 200 x price = 107 or 119 x an odd number, and even is never odd |

## Not checked
How auditors in any one country react to a missing number. How long documents have to be kept: it isn't in the chapter.
