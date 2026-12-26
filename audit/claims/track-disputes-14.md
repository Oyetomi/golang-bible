# Accuracy audit: track-disputes chapter 14, changing old systems

Chapter: `content/track-disputes/14-changing-old-systems.mdx`. All sources were opened on 23 December 2026, and the SEC release again on 24 December.
Pages were saved, turned into text, and searched for the exact words, except the SEC release (see below).

## Sources

| Short name | Document | Date | URL |
|---|---|---|---|
| Fig | Martin Fowler, Strangler Fig | 22 August 2024 | https://martinfowler.com/bliki/StranglerFigApplication.html |
| Fig 2004 | Martin Fowler, StranglerApplication, first version (web.archive.org copy of 4 December 2004) | 29 June 2004 | http://www.martinfowler.com/bliki/StranglerApplication.html |
| Spolsky | Joel Spolsky, Things You Should Never Do, Part I | 6 April 2000 | https://www.joelonsoftware.com/2000/04/06/things-you-should-never-do-part-i/ |
| Sacrificial | Martin Fowler, Sacrificial Architecture | 20 October 2014 | https://martinfowler.com/bliki/SacrificialArchitecture.html |
| Characterization | Michael Feathers, Characterization Testing | 8 August 2016 | https://michaelfeathers.silvrback.com/characterization-testing |
| Seams | Michael Feathers, Testing Effectively With Legacy Code (from *Working Effectively with Legacy Code*) | 21 January 2005 | https://www.informit.com/articles/article.aspx?p=359417&seqNum=2 |
| Scientist | Jesse Toth, Scientist: Measure Twice, Cut Once | 3 February 2016 | https://github.blog/2016-02-03-scientist/ |
| Hyrum | Hyrum Wright, Hyrum's Law | no date on the page | https://www.hyrumslaw.com/ |
| Parallel | Danilo Sato, Parallel Change | 13 May 2014 | https://martinfowler.com/bliki/ParallelChange.html |
| Stripe | Jacqueline Xu, Online migrations at scale | 2 February 2017 | https://stripe.com/blog/online-migrations |
| Toggles | Pete Hodgson, Feature Toggles (aka Feature Flags) | 9 October 2017 | https://martinfowler.com/articles/feature-toggles.html |
| SEC | SEC press release 2013-222, Knight Capital | 16 October 2013 | https://www.sec.gov/news/press-release/2013-222 |
| Refactoring | Martin Fowler, refactoring.com | no date on the page | https://refactoring.com/ |
| Evans | Eric Evans, Getting Started with DDD When Surrounded by Legacy Systems | 2013 | https://www.domainlanguage.com/wp-content/uploads/2016/04/GettingStartedWithDDDWhenSurroundedByLegacySystemsV1.pdf |

## Claims

| In the chapter | Exact words in the source | Where | Confidence |
|---|---|---|---|
| The all-at-once plan usually fails | "But we've seen this simple-sounding plan go down in flames most of the time." | Fig | high that he says it. It's experience, not a count, and the chapter names him |
| Where the name comes from | "During a vacation in the rain forests of Queensland in 2001, we saw some strangler figs. These are vines that germinate in a nook of a tree." and "its original host tree may die leaving the fig as an echo of its shape" | Fig | high |
| The "fig" came later, because of the violence | "As the term gained popularity I became concerned about this due to its connotations of violence." He then changed the title to "Strangler Fig Application" | Fig, footnote 1 | high |
| Short post in 2004 | the archived page is dated 29 June 2004 | Fig 2004 | high |
| Two systems for a while are worth it | "the reduced risk and earlier value from the gradual approach outweigh its costs" | Fig | high |
| A rewrite throws knowledge away | "When you throw away code and start from scratch, you are throwing away all that knowledge. All those collected bug fixes." | Spolsky | high |
| eBay: 1995, 1997, 2002, and not a mistake | "It started as a set of perl scripts built over a weekend in 1995. In 1997 it was all torn down and replaced ... Then in 2002 the application was rewritten again in Java. Were these early versions an error because the were replaced? Hardly." | Sacrificial | high |
| What a characterization test is for | "The purpose of characterization testing is to document your system's actual behavior, not check for the behavior you wish your system had." | Characterization | high |
| Running code becomes its own specification | "When a system goes into production, in a way, it becomes its own specification." | Characterization | high |
| The name comes from Feathers | he uses it in his book and on this page. That nobody used it before him was not checked | Characterization; Seams | medium |
| Seam | "A seam is a place where you can alter behavior in your program without editing in that place." | Seams | high |
| Not for code with side effects | "Scientist is not meant to be used for any code that has side-effects." | Scientist, section on caveats | high |
| Hyrum's Law | "With a sufficient number of users of an API, it does not matter what you promise in the contract: all observable behaviors of your system will be depended on by somebody." | Hyrum | high |
| Wright worked on large code changes at Google | "a software engineer at Google. I work on large-scale code change tooling and infrastructure" (he is at Adobe now) | Hyrum, "Who's Hyrum?" | high |
| Parallel change | "Parallel change, also known as expand and contract, is a pattern" with three phases: expand, migrate, contract | Parallel | high. Our seven steps are a finer cut of the three |
| Stripe moved subscriptions the same way | "Dual writing to the existing and new tables to keep them in sync. Changing all read paths ... Changing all write paths ... Removing old data" and "We'll use GitHub's Scientist to help us verify our read paths." | Stripe | high |
| Flags are inventory | "Savvy teams view the Feature Toggles in their codebase as inventory which comes with a carrying cost and seek to keep that inventory as low as possible." | Toggles | high |
| Knight Capital | "Although this function was not meant to be used, Knight left it in the router." First 45 minutes on 1 August 2012; over 4 million orders while filling 212 customer orders; "a loss of more than $460 million" | SEC | high for the facts. The page was read three times through WebFetch, whose small model quotes in part and paraphrases the rest. The sentence could not be checked word for word, so the chapter says it in our own words and without quotation marks. A web search on 24 December 2026 and WilmerHale's client alert confirm the numbers. The SEC's order itself (PDF) answered 403 and wasn't read |
| Refactoring | "a change made to the internal structure of software to make it easier to understand and cheaper to modify without changing its observable behavior" | Refactoring | high |
| Bubble | "A 'bubble' is a small bounded context established using an Anticorruption Layer" and "you need to choose an important, yet modest-sized, business related problem with some intricacy" | Evans, Strategy 1 | high. |
| Payment companies usually charge a fee for each dispute | `audit/claims/disputes-track.md`, section 8 | there | high. No real amount is printed |

## Go facts, checked with go1.27.4

- Go's own `gofmt` test has `flag.Bool("update", false, "update .golden files")` (`src/cmd/gofmt/gofmt_test.go`).
- `recover` stops only a panic of its own goroutine: the Go specification, "Handling panics".
- 0.35% of $1,700.00 as a `float64`, cut to an `int64`, is 594: `out/ch14/show.txt`. The same mistake shows at $3,400.00 and not at $1,100.00, $1,000.01 or $1,234.56.

## Numbers

All from `modules/track-disputes/out/ch14/`: `compare.txt` (60,181 disputes, every count and amount), `cost.txt` (times),
`notice.txt` (14 changes), `cover.txt` (56.5% twice; `cmp` showed that the two profiles are the same file), `clock.txt`, `show.txt`.
Exercise 2 (75 lines) and exercise 4 (182 and 122) were run by hand in a copy of the system after step 14-4.
79 of 526 fees: a comparison of the recordings in steps 14-1 and 14-5.

## Invented

The fees, contracts, merchants and people, the year of disputes,
and the story of the night job that skips merchants after its old code is gone. The chapter says that prices,
contracts, special merchants and all amounts are invented.

## Not used

- "Legacy code is code without tests" is Feathers's known definition. We found it only second-hand (understandlegacycode.com), so the chapter doesn't quote it.
- That Knight reused an old flag, and the name of the old function: not confirmed in a source we could open.
