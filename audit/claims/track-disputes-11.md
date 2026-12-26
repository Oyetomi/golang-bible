# Chapter 11, Bounded Contexts and a Translation Layer: claims

First pass, checked on 2026-12-24. "Read" means the page was fetched and its words read directly.
"Run" means a program of ours showed it, on an Apple M1, 8 cores, macOS 26.3.1, go1.27.4.

## Invented, and the chapter says so
The card network: every field, code, status, date rule and refusal, and the words "rebuttal" and "mailbox". So are the
people, the scene with `ACCEPTED`, and who talks to whom. Nothing is said about how a real network writes its messages.

## Quotes
| Quote in the chapter | Source, read |
|---|---|
| "the setting in which a word or statement appears that determines its meaning" | Evans, [DDD Reference](https://www.domainlanguage.com/wp-content/uploads/2016/05/DDD_Reference_2015-03.pdf), March 2015, definition of context |
| two cities along one river | same, p. 28: "If two cities are along the same river, the upstream city's pollution primarily affects the downstream city." |
| "Keep this kernel small." | same, p. 31 |
| "enormously simplifies integration" | same, p. 33: "choosing conformity enormously simplifies integration" |
| "Integration is always expensive, and sometimes the benefit is small." | same, p. 37 |
| "Map the existing terrain. Take up transformations later." | same, p. 29 |
| "Holes appear in the ACL. The bubble bursts." | Evans, [Getting Started with DDD When Surrounded by Legacy Systems](https://www.domainlanguage.com/wp-content/uploads/2016/04/GettingStartedWithDDDWhenSurroundedByLegacySystemsV1.pdf), 2013, p. 8 |
| "either very large, or abstract, or both" | Fowler, [Multiple Canonical Models](https://martinfowler.com/bliki/MultipleCanonicalModels.html), 21 July 2003. The page goes on: "largeness and abstractness both imply comprehension difficulties" |
| "will not be feasible or cost-effective" | Evans's book, quoted by Fowler in [Bounded Context](https://martinfowler.com/bliki/BoundedContext.html), 15 January 2014. We read the quotation, not the book |
| "but not in the precise world of computers", and the three meanings of "meter" | same page |
| "only take the elements you need, ignore anything you don't" | Fowler, [Tolerant Reader](https://martinfowler.com/bliki/TolerantReader.html), 9 May 2011 |
| "are constrained to produce designs which are copies of the communication structures of these organizations" | Conway, [How Do Committees Invent?](https://www.melconway.com/Home/Committees_Paper.html), Datamation, April 1968 |
| "The resulting COBOL compiler ran in five phases, the ALG0L compiler ran in three." | same. "ALG0L" with a zero is how the page writes it. Eight people, five and three: same paragraph |

## Other claims
| Claim | Source |
|---|---|
| The eight relationships and their names | DDD Reference, pp. 30 to 38. "When it's right" and "the price" are our summary in our own words |
| A translator should only translate | Evans 2013, p. 5: "ideally the translator should just translate" |
| A dozen or two people build one program | Fowler, [Conway's Law](https://martinfowler.com/bliki/ConwaysLaw.html), 20 October 2022: "A dozen or two people can have deep and informal communications, so Conways Law indicates they will create a monolith." |
| "When you move a border, move the people too" | Our conclusion. Same page: the decomposition of the system and of the organization "must be done together" |
| 840 is the US dollar, the Kuwaiti dinar has three decimals, the yen has none | ISO 4217, list one, published 2026-09-17, [XML from SIX](https://www.six-group.com/dam/download/financial-information/data-center/iso-currrency/lists/list-one.xml), read: 840 USD 2, 414 KWD 3, 392 JPY 0. (`currrency` in the address is right.) 978 EUR and 826 GBP too |
| `encoding/json` is silent about missing and about new fields | Run: the playground program in the chapter |
| Go repeats a request by itself on a connection that has worked before, when it's a GET or has an `Idempotency-Key` | Go 1.27.4, doc of [`http.Transport`](https://pkg.go.dev/net/http#Transport): "Transport only retries a request upon encountering a network error if the connection has already been used successfully and if the request is idempotent [...]"; `Request.isReplayable`; run: `twice.txt` |
| Our API refuses unknown fields | the program of chapter 2 |

## Measurements (`sh modules/track-disputes/measure.sh 11`, output in out/ch11/, about a minute)
| Number | File |
|---|---|
| Files that change: 5/1, 3/1, 3/1, 1/1 four times, 0/0, 4/7 (without/with the layer) | changes.txt |
| 81 notices given to the unchanged programs: with 47 right, 31 refused, 3 wrong; without 51, 12, 18 | changes.txt, the sums of its 9 blocks |
| 176 lines in news.go, words.go, translate.go (45 + 38 + 93); 224 in the other five files | size.txt: tokens only, no comments, no tests |
| 100 calls: 100 arrived and 100 errors without the header, 200 and 0 with it; the same in 5 runs | twice.txt |
| The two transcripts | demo.txt |

What the count of files is not: hours, or the finished Meridian. We wrote both versions, the one without a layer has helpers for
amounts and times, and its six parts don't check for unknown codes. In "1-name", an error text in translate.go would still say
`rsn_cd`. The output doesn't need that, so it isn't counted.

## Not checked
Evans's book itself, and whether the eight relationships have changed since the 2015 edition.
