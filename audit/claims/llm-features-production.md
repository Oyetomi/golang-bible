# Claims: appendix 55, LLM Features in Production

Chapter: `content/appendix/55-llm-features-production.mdx`. Program: `modules/appendix-ch55-llm/`.
Every page below was read on **23 December 2026**.

**No real model was called.** Every number printed as measured comes from the program, which runs the real Go SDK against a local stand-in with scripted answers (`modules/appendix-ch55-llm/results/*.txt`, rebuilt by `run_all.sh`). Those numbers describe the code around a model. They say nothing about how good a model is.

`DOCS` below is `https://platform.claude.com/docs/en`.

## 1. Statements that depend on provider docs (recheck these first)

| Where | Statement in the chapter | Source |
|---|---|---|
| Lab bench | `anthropic-sdk-go` v2.27.0 is the Go library; module path `/v2`, needs Go 1.25 or later | DOCS/cli-sdks-libraries/sdks/go and the module's `go.mod` |
| Stop 1 | At temperature 0, results "will not be fully deterministic" | DOCS/about-claude/glossary |
| Stop 1 | API version 2026-10-21 refuses `temperature`, `top_p` and `top_k` for every model | DOCS/api/migration-2026-10-21 |
| Stop 2 | A JSON schema goes in `output_config.format`; it is compiled into a grammar before the model runs | DOCS/build-with-claude/structured-outputs |
| Stop 2 | `additionalProperties: false` is required; required properties keep the schema's order; string lengths are accepted and not enforced | DOCS/build-with-claude/structured-outputs/schema-rules |
| Stop 2 | Don't end an array item with long free text; a required field that can't be null may get a made-up value | DOCS/build-with-claude/structured-outputs/troubleshooting |
| Stop 2 | Earlier `assistant` turns may be written by the caller | DOCS/build-with-claude/working-with-messages |
| Stop 2 | Text may follow a `tool_result` in the same user turn; `tool_choice: none` stops tool calls | DOCS/agents-and-tools/tool-use/handle-tool-calls and /define-tools |
| Stop 2 | On `claude-opus-5-6`, a thinking block sent back after an earlier turn was edited returns a 400 | DOCS/models/opus-5-6/whats-new-opus-5-6 |
| Stop 2 | Citations return reliable pointers and can't be combined with `output_config.format` | DOCS/build-with-claude/citations and /structured-outputs |
| Stop 3 | "Test to ensure reliability first, then scale"; code grading comes first; a different model should grade | DOCS/test-and-evaluate/develop-tests |
| Stop 3, 5 | Batches cost half; most finish within an hour; results are kept 29 days | DOCS/build-with-claude/batch-processing |
| Stop 5 | Thinking is billed as output, shown or not | DOCS/build-with-claude/thinking/pricing |
| Stop 5 | Prices for `claude-opus-5-6` (4.00 / 5.00 / 8.00 / 0.20 / 20.00) and `claude-sonnet-5-6` (2.00 / 2.50 / 4.00 / 0.10 / 10.00), dollars per million tokens. Also in `budget.go`, and behind every dollar figure in the chapter | DOCS/about-claude/pricing |
| Stop 5 | Cache order is tools, system, messages; a hit needs an identical prefix; the minimum is 512 tokens on these two models, and shorter text gives no error; entries live 5 minutes after last use, or 1 hour; an entry is usable once the first answer has begun; look-back of 20 blocks; schema or tool changes invalidate it; `input_tokens` counts only what follows the last mark | DOCS/build-with-claude/prompt-caching |
| Stop 5 | A stream can fail after a 200 with an `error` event | DOCS/build-with-claude/streaming |
| Stop 6 | Put outsiders' text in a tool result, encode it as JSON, say where it comes from, give least privilege | DOCS/test-and-evaluate/strengthen-guardrails/mitigate-jailbreaks |
| Stop 6 | Claude Opus 5.6 needs 30-day retention unless the organization qualifies for an exception | DOCS/manage-claude/api-and-data-retention |
| Stop 7 | `end_turn`, `max_tokens`, `refusal` and `schema_enforcement_failed` arrive with HTTP 200 | DOCS/build-with-claude/handling-stop-reasons and /structured-outputs/troubleshooting |
| Stop 7 | The same model usually declines a refused request again, and another one can usually answer; server-side fallback is in beta | DOCS/build-with-claude/refusals-and-fallback |
| Stop 7 | 429 with `retry-after`; 529 means overloaded; a 429 for our own spending limit doesn't clear by waiting (`service.go`) | DOCS/api/errors and DOCS/api/rate-limits |
| Stop 7 | The Go SDK retries twice by default; `option.WithMaxRetries(0)` turns that off | DOCS/cli-sdks-libraries/sdks/go |

## 2. Other outside facts

| Statement | Source |
|---|---|
| "it is unclear if there are fool-proof methods of prevention for prompt injection" | OWASP LLM01:2025, https://genai.owasp.org/llmrisk/llm01-prompt-injection/ |
| Reciprocal rank fusion scores 1 ÷ (k + position), with k = 60, which limits the weight of one high position | Cormack, Clarke and Büttcher, SIGIR 2009, https://cormack.uwaterloo.ca/cormacksigir09-rrf.pdf |
| Useful passages missing from the top 20: 5.7%, then 3.7% with contextual embeddings, 2.9% with contextual keyword search added, 1.9% with a reranker | https://www.anthropic.com/engineering/contextual-retrieval |
| Wilson interval for a pass rate (`stats.go`, used for drift and single rates) | NIST/SEMATECH e-Handbook, https://www.itl.nist.gov/div898/handbook/prc/section2/prc241.htm |
| The issuer raises a dispute, the acquirer passes on the merchant's evidence, and the issuer usually decides | `audit/claims/disputes-track.md`, sections 1 and 2 |

The interval for a difference between two rates, the sign test and Cohen's kappa are textbook formulas. The chapter shows the arithmetic for each, and `llm_test.go` checks the results.

## 3. Invented for the chapter

The card network and its codes (K-31, K-26, K-10, MD-9), every merchant, document, label and question, the 60 grader pairs with their verdicts, the five attacks, and all scripted answers. The stand-in counts one token for four bytes and never "thinks", so real token counts and bills will differ.

## 4. Not checked

- Nothing was run against the real API, so the request was never accepted or refused by it. Its fields were checked against the docs and the SDK's types only.
- Real latency, real token counts and real refusal rates.
- Other providers' names for the same features. The chapter says only that the ideas carry over.


## Proofread pass (2026-12-26)

- Verified all 9 code excerpts match `modules/appendix-ch55-llm/*.go` line ranges (`prompt.go`, `check.go`, `evals.go`, `budget.go`, `mask.go`, `service.go`) and `cd modules/appendix-ch55-llm && go test ./...` passes (`ok disputesummary`).
- Verified both `<CodeWalk>` blocks (Stop 2 `3-9, 16-19, 20-23, 24-33, 34-37` and Stop 7 `2-5, 6-7, 9-17, 18-19, 20-21, 22-26, 27-39, 42`), all arithmetic (Cohen's kappa, confidence intervals, sign test, recall@1/recall@3, RRF scores, token pricing), `<SpacedRecall>` references (`Part 2 ch12`, `Appendix ch50`), and plain-text JSX props.
- Verified `<Lab>` starter (fails expected checks) and `<Lab>` solution under `-race` (`ALL CHECKS PASS`), plus `lint-mdx`, `test-snippets --strict --vet --file`, and `validate-content`. No MDX changes needed.
