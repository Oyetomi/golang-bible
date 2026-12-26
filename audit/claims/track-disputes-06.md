# Claims: chapter 6, Event Storming (`/track-disputes/event-storming`)

All pages below were opened and read on 23 December 2026, unless a line says otherwise.
"Quote" is the source's own text. Everything about Meridian, D-9 and the six people is invented,
and the chapter says so.

## Event Storming

**1. Brandolini came up with it; an early version was shown in 2012; the introduction is dated 18 November 2013.**
- Source: Alberto Brandolini, "Introducing Event Storming", Monday, November 18, 2013,
  https://ziobrando.blogspot.com/2013/11/introducing-event-storming.html
- Quote: "a thing called Event-Based modelling workshop that I presented at Italian Agile Day 2012"
- Quote: "EventStorming is a workshop format for quickly exploring complex business domains."
- Quote (later note at the top): "EventStorming has evolved a lot since I wrote this article [...]
  In fact, there's not a single EventStorming format"
- "Software consultant": his author line on the 2020 article below says "principal consultant at Avanscoperta".

**2. Six to eight people (2013); 20 to 30 for a big picture; 5 to 15 for a process.**
- 2013 article: "Ideally you'll want a large meeting room with 6..8 people"
- Brandolini, "Remote EventStorming", 26 March 2020,
  https://blog.avanscoperta.it/2020/03/26/remote-eventstorming/ :
  Big Picture "involves 20-30 people on average"; Process Modelling "5-15 people".
- "Take four to six for your first one" is our advice, not a source's.

**3. A big picture takes a day, a process about half a day.**
- 2020 article: "deliver within the one-day time-box"; "A good Process Modelling session can be performed in half a day".

**4. The colours.** Orange event, blue command, small yellow person, lilac policy, pink outside system, green read model, bright pink hot spot.
- Brandolini, *Introducing EventStorming*, free sample, version 2021-08-26,
  https://leanpub.com/introducing_eventstorming/sample.pdf : "orange for Domain Events, magenta for
  Hot Spots, blue for Commands"; "little yellow stickies" (people); "larger pink stickies" (external
  systems); "Lilac is the color for this reactive logic"; "Read Models (green stickies [...])".
- Same source: events use "a verb in past tense form"; reactions "mostly start with the word 'whenever'".
- Second source (community): https://github.com/ddd-crew/eventstorming-glossary-cheat-sheet .
  "whenever X happens, we do Y"; pivotal events are "the few most significant events in the flow".

**5. In the 2013 article, outside systems were purple.**
- 2013 article, on external systems and time: "we'll use a purple sticky note for them".

**6. An event has four possible causes** (a person, an outside system, a date, another event).
- The book sample lists the same four origins. The wording is ours.

**7. What you lose online, and the advice four years later.**
- 2020 article: its list includes parallel conversation, body language, full immersion and freedom from interruptions.
- Brandolini, slides "1 Million Orange Stickies Later", Devoxx Poland 2024,
  https://speakerdeck.com/ziobrando/1-million-orange-stickies-later-devoxx-poland-2024 :
  "Do yourselves a favour: run it in-person"; "Still Nowhere close to the in-person interaction";
  for process and design formats, "Reduced loss compared to big Picture".
- The four tips for online sessions are our advice. Only "prepare the pivotal events" has a source
  (2020 article: "Seed structure in advance: Pivotal Events").

## Words

**8. Ubiquitous language is Evans's phrase.**
- Eric Evans, *Domain-Driven Design Reference*, 2015, pages 3 and 4,
  https://domainlanguage.com/wp-content/uploads/2016/05/DDD_Reference_2015-03.pdf
- Quote: "Commit the team to exercising that language relentlessly in all communication within the team and in the code."
- Quote: "Recognize that a change in the language is a change to the model."

**9. In US rules, "provisional credit" is the cardholder's.**
- 12 CFR 1005.11(c)(2)(i), https://www.ecfr.gov/current/title-12/section-1005.11 :
  "Provisionally credits the consumer's account".
- Taken from `disputes-track.md`, section 4b. This page was not opened again for this chapter.
- The chapter only uses the wording. It doesn't say that the rule covers goods that never arrived.

## Cost and saving

**10. Late fixes weren't found to cost much more, in 171 projects.**
- Menzies, Nichols, Shull, Layman, arXiv 1609.04886, 16 September 2016, https://arxiv.org/abs/1609.04886
- Quote: "the effort to resolve issues in a later phase was not consistently or substantially greater
  than when issues were resolved soon after their introduction"
- 171 projects from 2006 to 2014. All used the Team Software Process, and the chapter says that they
  "all used the same way of working".

**11. 19.5 hours** is our sum: 6 people x 3.25 hours (13:30 to 16:45). Dina's half hour of setting up isn't in it.

## Mob programming

**12. The term is from 2003, and spread from 2013.**
- Buchan and Pearl, arXiv 1907.11352, 26 July 2019, https://arxiv.org/abs/1907.11352
- Quote: "first coined in the Extreme Programming (XP) community in 2003 by Moses Hohman"; it "largely
  fell into obscurity until Woody Zuill began popularizing it again from 2013"
- The same report covers one team over 18 months. Quote: "Some quantitative empirical evidence of the
  benefits of mobbing (or otherwise) would be informative."

**13. What Zuill's team did and claimed.**
- Woody Zuill, "Mob Programming: A Whole Team Approach", Agile2014 experience report,
  https://www.agilealliance.org/wp-content/uploads/2015/12/ExperienceReport.2014.Zuill_.pdf
- Quote: "more or less all day long, every day"; swaps "typically 10 to 15 minutes"
- Quote: "we feel we have become a great deal more productive working in this manner, there is no easy
  way for us to prove this is due solely to Mob Programming"
- Quote: "we do not insist that people participate"

## What our own programs printed (Go 1.27.4)

- Playground: `no way out: won`, `no way in:  expired`, 14 questions. The same output 3 times.
- With the two rows added: no complaints, 12 questions.
- `for i := range reached` stops after the first state (1 turn; the chapter's loop makes 4).
- Exercise 3 prints three lines of drift.
- Lab: the starter never prints ALL CHECKS PASS (5 runs), the fix always does (5 runs).

## Left out, because we found no good source

- That a late mistake costs "100 times more". The chapter warns about it instead.
- The year of Evans's book. `/part-1/microservices` says 2003, and Evans's own reference says "my 2004 book".
- Any number for what event storming or mob programming saves.
- Refused or missing, so not used: medium.com, core.ac.uk, avanscoperta.it/en/eventstorming.
