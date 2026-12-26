# Claims: chapter 8, Values and Entities That Are Always Valid (`/track-disputes/always-valid`)

Web pages were opened and read on 24 December 2026. "Quote" is the source's own text. Meridian, Acme Coffee, Ana, Ben,
Dele, Sam, Farah and all disputes are invented. Every number about wrong uses, speed or size is ours: see the last part.

## Values, entities, invariants

**1. What a value object and an entity are.** Eric Evans, *Domain-Driven Design Reference* (2015-03),
https://www.domainlanguage.com/ddd/reference/
- Quote, value objects: "When you care only about the attributes and logic of an element of the model, classify it as a value object."
  Also: "Treat the value object as immutable."
- Quote, entities: "The model must define what it means to be the same thing." The chapter quotes it from "must" on.
- Also read there: "Create an entire aggregate as a piece, enforcing its invariants." (factories)

**2. Values are equal when their parts are, and shouldn't change.** Martin Fowler, https://martinfowler.com/bliki/ValueObject.html
- Quote (not in the chapter): "Objects that are equal due to the value of their properties, in this case their x and y coordinates, are
  called value objects."; "value objects should be immutable".

**3. Aliasing bug.** Martin Fowler, 14 November 2016, https://martinfowler.com/bliki/AliasingBug.html
- Two names for one date; changing one changes the other. "A good way to avoid shared updates of value objects is to make value objects immutable."

**4. Anemic domain model.** Martin Fowler, https://martinfowler.com/bliki/AnemicDomainModel.html
- Quote: "little more than bags of getters and setters". He also says that "Domain Models aren't always the best tool"; the chapter gives its
  own list of cases in stop 6.

**5. The banknote** as a value in a shop and an entity at the bank is a common teaching example, in our words, without a source.

## Parse, don't validate

**6. The article.** Alexis King, "Parse, don't validate", 5 November 2019,
https://lexi-lambda.github.io/blog/2019/11/05/parse-don-t-validate/
- Quote: "the difference between validation and parsing lies almost entirely in how information is preserved"
- A parser "is just a function that consumes less-structured input and produces more-structured output".
- As early as possible: "Push the burden of proof upward as far as possible, but no further." and "at the boundary of your system".
- "None of the ideas in this blog post are new."
- Shotgun parsing: King quotes the 2016 paper "The Seven Turrets of Babel": "throwing a cloud of checks at the input, and hoping,
  without any systematic justification, that one or another would catch all the 'bad' cases".

**7. "Make illegal states unrepresentable".** Yaron Minsky, "Effective ML Revisited", https://blog.janestreet.com/effective-ml-revisited/
- It's a heading of that post, about OCaml. The post is from 9 March 2011.

## Go

**8. The specification**, https://go.dev/ref/spec (language version go1.27, May 26, 2026)
- Exported identifiers: "All other identifiers are not exported."
- Variables: "If a variable has not yet been assigned a value, its value is the zero value for its type."
- Composite literals: "A literal may omit the element list; such a literal evaluates to the zero value for its type."
- Integer overflow of signed numbers wraps and isn't an error: section "Integer overflow".
- No enum and no constant structs: section "Constants" lists rune, integer, floating-point, complex, string and boolean constants.

**9. No `Get` in front of a getter.** https://go.dev/doc/effective_go#Getters
- Quote (not in the chapter): "it's neither idiomatic nor necessary to put Get into the getter's name".

**10. Which lines compile** (stop 2, exercise 2): tried with go1.27.4 against the finished system, and the messages are the compiler's.

**11. `encoding/json` writes `{}`, `fmt` prints closed fields, reflect reads and doesn't write, unsafe writes.** Our own run:
`modules/track-disputes/out/ch08/show.txt`.

## Tools

**12. go-playground/validator.** https://pkg.go.dev/github.com/go-playground/validator/v10 (v10.30.6, 29 October 2026)
- "Imported by: 22,871 modules"; a tag `iso4217`; `WithPrivateFieldValidation` "activates validation for unexported fields via the use of
  the `unsafe` package".

**13. The linter exhaustive.** https://pkg.go.dev/github.com/nishanths/exhaustive (v0.18.0, 29 November 2026) and `/passes/exhaustive`
- "The analysis can check expression switches, if the switch expression type is an enumerated type"; the value set is made of the type's constants.
  The documentation of v0.12.0 says it directly: an enum type has "an underlying type of float, string, or integer" and "at least one constant".
  So a struct type isn't covered. We read this and didn't run the linter.

**14. Open and closed enums.** https://protobuf.dev/programming-guides/enum/
- Open enums "will parse the value 2 and store it directly in the field"; closed ones store it "in the message's unknown field set".

## Money

**15. ISO 4217, list one.** https://www.six-group.com/en/products-services/financial-information/data-standards.html, file
`list-one.xml`, published 2026-09-17
- 155 currencies after leaving out funds, metals, units of account, and the codes for tests and for "no currency": 16 without decimals, 132
  with two, 7 with three. Compared by a script with `internal/money/currencies.go`: equal. (iso.org itself answered 403.)

**16. Bulgaria joined the euro on 1 January 2026.** European Central Bank: "Bulgaria joined the euro area on 1 January 2026."; list three of
ISO 4217 (2026-01-01) has BGN as withdrawn in 2026-01.

**17. Stripe counts króna in hundredths.** https://docs.stripe.com/currencies
- Quote (not in the chapter): "ISK transitioned to a zero-decimal currency, but backward compatibility requires you to represent it as a two-decimal value".

## Our own numbers (`modules/track-disputes/out/ch08`, 24 December 2026)

Apple M1, 8 cores, macOS 26.3.1, go1.27.4, PostgreSQL 17.6. Again: `sh modules/track-disputes/measure.sh 08`.
- **Twenty wrong uses** (`wrong.txt`): written down at 20:55, before any code of the chapter. Each was tried once on each program; the result
  doesn't depend on speed. "A test" means `go test ./internal/disputes`, and for number 7 the tests of `httpapi`.
- **Cost** (`cost.txt`): medians of 9 runs with a load of 15 from other programs, so the ranges are wide.
- **605 ns for the first `Restore`**: from a trial run of the same program, before we changed the function. It isn't in `out/`.
- **The session** (`session.txt`): the real programs of chapters 5 and 8 on one database.
- **943 and 1,246 lines**: `internal/{money,disputes,disputes/{memstore,pgstore,httpapi}}` and `cmd/*`, without tests, blank lines, lines that are
  only a comment, and generated folders.
