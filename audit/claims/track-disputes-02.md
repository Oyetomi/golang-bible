# Claims: chapter 2, Contract First (`/track-disputes/contract-first`)

Web pages were opened and read on 23 December 2026. Tool facts come from the source of the pinned
version in the module cache, read on 23 and 24 December 2026. "Quote" is the source's own text.
Meridian, Acme Coffee, Ana, Ben, Dele and all disputes are invented.

## OpenAPI and the generator

**1. What OpenAPI is, in its own words.** Version 3.1.2, 19 September 2025, https://spec.openapis.org/oas/
- Quote: "defines a standard, programming language-agnostic interface description for HTTP APIs"

**2. Our contract says 3.1.2, and oapi-codegen v2.9.0 supports it.** README.md of v2.9.0, "Does `oapi-codegen` support OpenAPI 3.1?"
- Quote: "Yes. Initial OpenAPI 3.1 support landed with #2336"

**3. oapi-codegen recommends committing the generated code.** README.md, "Should I commit the generated code?"
- Quote: "We recommend doing so, yes"

**4. The generated code doesn't check requests against the contract.** README.md, line 565.
- Quote: "This doesn't include validation of incoming requests"

**5. The strict interface makes one type for each answer in the contract.**
- `pkg/codegen/templates/strict/strict-interface.tmpl`. The answer's interface has an exported method, so
  a program could write its own type. That's why the chapter doesn't say that a 418 is impossible.

**6. The strict interface has one hook for reading JSON, and it's for the whole program.**
- `SetJSONCodec` in `runtime` v1.10.0, `jsoncodec.go`: "JSONCodec encodes and decodes JSON for this package and for the code [...]".

**7. OpenAPI Generator's Java client fails on a new enum value by default.**
- https://openapi-generator.tech/docs/generators/java , option `enumUnknownDefaultCase`, default false.
- Quote: "the client will fail to parse the network response."

## Changing a contract

**8. oasdiff v1.46.0 has 815 checks.** `oasdiff checks changelog -f json`, run on 24 December 2026: 815 entries
(375 error, 24 warning, 416 info). They cover breaking changes and the list of all changes.

**9. A deprecated name can go; with `x-sunset`, not before that day.** `docs/DEPRECATION.md` of v1.46.0.
- Quote: "At the sunset date or anytime later, the resource can be removed without triggering a breaking
  change error. An earlier removal will be considered a breaking change."

**10. Hyrum's Law.** https://www.hyrumslaw.com/ . The chapter quotes the whole sentence.

**11. GitHub counts a new enum value as additive, names versions by date, and supports the previous one for 24 more months.**
- https://docs.github.com/en/rest/about-the-rest-api/breaking-changes
- Quotes: "Adding enum values" (in the additive list); "for at least 24 more months"

**12. Stripe kept every version since 2011, with small modules that turn an answer back.**
- https://stripe.com/blog/api-versioning , 5 August 2017. It's a claim about 2017, and the chapter says "wrote in 2017".
- Quote: "we've maintained compatibility with every version of our API since the company's inception in 2011"

**13. Zalando: servers should refuse undefined fields, and the contract must not declare `additionalProperties: false`.**
- https://opensource.zalando.com/restful-api-guidelines/

**14. The headers `Deprecation` and `Sunset`.** RFC 9745 (March 2025, Standards Track); RFC 8594 (May 2019, Informational).

## Go's `encoding/json`
**15. It takes `MERCHANT_ID` for `merchant_id`, and refuses `4250.0` for an `int64`.** Seen in our own runs.
- `4250.0`: a 400, printed in `out/ch02/wire.txt`.
- `MERCHANT_ID`: one of the 37 requests in `_measure/ch02/record/main.go`. `wire.txt` prints only answers that
  differ, and this one didn't. Sent again by hand on 24 December 2026: 201, with `"merchant_id":"M-4"`.
- OpenAPI calls 4250.0 an integer, because it uses JSON Schema's rule.

## Measured by us
Programs in `modules/track-disputes/_measure/ch02`, output in `modules/track-disputes/out/ch02`,
all from one run on 24 December 2026 (Apple M1, macOS 26.3.1, go1.27.4). Run again: `sh modules/track-disputes/measure.sh 02`.
- `wire.txt`: 37 requests, 33 answers the same byte for byte, 4 different (a Go type's name in a message).
- `rename.txt`: 7 renames in chapter 1's program, 2 broke the caller unnoticed; 9 in this one, 1 did.
- `changes.txt`: every verdict in the tables of stop 6, and the quote about anonymous access.
- `strict.txt`, `four.txt`, `four-nullable.txt`, `session.txt`: the other printed results.
- `mapping.txt`: medians of 20 runs. The machine was busy (load 9.78), and the output says so. The slowest
  copy took 146.9 ns against a median of 47.0. The chapter's point, a tiny share of the call, doesn't depend on it.

## Tried by hand, not saved in `out/`
- The build error for `acceptDispute` (stop 3).
- Exercise 2's struct, exercise 3's test with and without the line for `Reason`, exercise 4 with oasdiff.

## Our judgement, not a source's
The tables "contract or code first" and "share or copy", "if you're unsure, copy", and "release the service first, then the callers".
