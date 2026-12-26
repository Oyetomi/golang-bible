# Accuracy audit: track-disputes chapter 7, core and supporting

Chapter: `content/track-disputes/07-core-and-supporting.mdx`. All sources were opened on 23 December 2026.
PDFs were saved and converted to text; web pages were saved and searched for the exact words.

## Sources

| Short name | Document | Date | URL |
|---|---|---|---|
| Evans | Eric Evans, Domain-Driven Design Reference: Definitions and Pattern Summaries | March 2015 | https://www.domainlanguage.com/wp-content/uploads/2016/05/DDD_Reference_2015-03.pdf |
| Brooks | Frederick P. Brooks, No Silver Bullet: Essence and Accidents of Software Engineering, UNC report TR86-020 | September 1986 | https://www.cs.unc.edu/techreports/86-020.pdf |
| Tar Pit | Ben Moseley and Peter Marks, Out of the Tar Pit | 6 February 2006 | https://curtclifton.net/papers/MoseleyMarks06a.pdf |
| Fowler | Martin Fowler, Utility Vs Strategic Dichotomy | 29 July 2010, updated 7 April 2016 | https://martinfowler.com/bliki/UtilityVsStrategicDichotomy.html |
| McKinley | Dan McKinley, Choose Boring Technology | 30 March 2015 | https://mcfunley.com/choose-boring-technology |
| Khononov | Vladik Khononov, Revisiting the Basics of Domain-Driven Design | 26 January 2018 | https://vladikk.com/2018/01/26/revisiting-the-basics-of-ddd/ |
| Kaiser | Susanne Kaiser, extract from Architecture for Flow, page 3 of 5 | 25 February 2026 | https://www.informit.com/articles/article.aspx?p=3222355&seqNum=3 |
| Microsoft | Use domain analysis to model microservices | page date 23 February 2026 | https://learn.microsoft.com/en-us/azure/architecture/microservices/model/domain-analysis |

## Claims

| In the chapter | Exact words in the source | Where | Confidence |
|---|---|---|---|
| Good people pick the tidy puzzles | "But scarce, highly skilled developers tend to gravitate to technical infrastructure or neatly definable domain problems that can be understood without specialized domain knowledge." | Evans, Core Domain, p. 40 | high |
| Make the core small, give it your best people | "Make the core small." "Apply top talent to the core domain, and recruit accordingly." "Justify investment in any other part by how it supports the distilled core." | Evans, p. 40 | high |
| Evans's summary has two patterns, and speaks of supporting parts only in passing | Pattern headings "Core Domain" (p. 40) and "Generic Subdomains" (p. 41). "Supporting" appears only as an adjective: "the mass of supporting model and code", "play a supporting role", "supporting players" | Evans, whole text searched | high for this document. The 2003 book was not opened, so the chapter says "his own summary of his book" |
| Later writers made supporting the third kind | "They can be categorized into three types: Generic, Core, and Supporting." Also three kinds in Kaiser and Microsoft | Khononov; Kaiser; Microsoft | high that later writers use three. Who was first was not checked, and the chapter doesn't say |
| Supporting: needed, special, not a reason to choose you | "In essence, the supporting subdomain is specialized but non-differentiating." | Kaiser | high |
| Fowler's names, and the risk in utility work | "For utility projects the biggest risk is some kind of catastrophic error - you don't want the sewage pipe to break, or to miss payroll." | Fowler | high |
| The answer changes | "Business activities that are strategic can become a utility as time passes. Less often, a utility can become strategic if a company figures out how to make that activity a differentiator." | Fowler | high |
| Don't buy what makes you different | "For a strategic function you don't want the same software as your competitors because that would cripple your ability to differentiate." | Fowler | high |
| Bend yourself, not the product | "Often people realize this and buy a package for a utility function, but then spend huge amounts of money customizing this - which is just as wasteful." | Fowler | high |
| Essence and accidents, after Aristotle | "Following Aristotle, I divide them into essence, the difficulties inherent in the nature of the software, and accidents, those difficulties which today attend its production but which are not inherent." | Brooks, p. 2 | high. The 1987 magazine version words it slightly differently |
| No single invention makes it ten times easier within ten years | "There is no single development, in either technology or management technique, which by itself promises even one order-of-magnitude improvement within a decade in productivity, in reliability, in simplicity." | Brooks, summary at the end; p. 1 has the same without "within a decade" | high |
| Better tools remove accidents only | "such advances can do no more than to remove all the accidental difficulties from the expression of the design" | Brooks, section 4 (said of object-oriented programming) | high |
| Other people's formats belong to the essence | "Much of the complexity he must master is arbitrary complexity, forced without rhyme or reason by the many human institutions and systems to which his interfaces must conform." "this cannot be simplified out by any redesign of the software alone" | Brooks, section 2.2 Conformity | high |
| The user test | "if the user doesn't even know what something is [...] then it cannot possibly be essential by our definition" | Tar Pit, p. 22 | high. The chapter adds that the test works one way only; that is our reading |
| Avoid and separate | "can be summed up as: Avoid, Separate" | Tar Pit, section 7.3 | high |
| Some accidents are worth keeping | "Required Accidental Complexity" (a heading); performance and ease of expression are its reasons | Tar Pit, section 7.2.3 | high. The database as an example is ours |
| They disagree with Brooks | They quote "The complexity of software is an essential property, not an accidental one" and answer "We disagree." and "much complexity that we do see in existing software is not essential (to the problem)" | Tar Pit, p. 22; Brooks, section 2.1 | high |
| Not to build at all | "The most radical possible solution for constructing software is not to construct it at all." | Brooks, section 5.1 | high |
| The years cost more than the building | "It is basically always the case that the long-term costs of keeping a system working reliably vastly exceed any inconveniences you encounter while building it." | McKinley | high that he says it. It's his judgement, not a measurement, and the chapter names him |

## Go facts

- A `string` is 16 bytes on a 64-bit computer, so three make 48, and 200,000 of them 9.6 million bytes. Checked with `unsafe.Sizeof`, go1.27.4.
- Which file can be forgotten without a compiler error: `modules/track-disputes/out/ch07/changes.txt`.

## Invented, and said to be ours

- Meridian's two sales sentences, the behaviour of its rivals, the numbers in the buy-or-build program, in its quick check and in exercise 3.
- The nine rules in the form test were chosen by us. The chapter says so, and says not to read 7 of 8 as a percentage.

## Not used

- O'Reilly's pages of Khononov's and Vernon's books answer 403, so nothing rests on them.
- A claim that Evans wrote "one application's core domain is another's generic part" could not be confirmed. It isn't in the chapter.
