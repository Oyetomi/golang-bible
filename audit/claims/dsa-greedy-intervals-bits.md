# Fact check — dsa-greedy-intervals-bits

Chapter: `content/appendix/11-dsa-greedy-intervals-bits.mdx`
Date: 2026-12-26

| Claim / check | Verdict | Source / Verification | Action |
|---|---|---|---|
| Stop 3 prose & `<Recap>` wrote power-of-two check as `x & (x-1) == 0` without `x > 0` | Incomplete / inconsistent with code | `0 & (0-1) == 0` is true (and signed `math.MinInt & (math.MinInt-1) == 0`), while the code snippets correctly guard `x > 0`. | Updated prose and `<Recap>` to `x > 0 && x & (x-1) == 0` and noted why `x > 0` is required. |
| Stop 1 Assign Cookies complexity `O(n log n)` / `O(n)` for two separate slices | Imprecise | `greed` (`n`) and `sizes` (`m`) can have different lengths ⇒ `O(n log n + m log m)` sort and `O(n + m)` sweep. | Updated complexity line. |
| `<PredictLab>` explain said `bits.OnesCount` is "a single CPU POPCNT instruction" | Slightly x86-specific | Compiler lowers `bits.OnesCount` to hardware instructions where available (e.g. x86 `POPCNT`, ARM64 `VCNT`+`VUADDLV`). | Generalized phrasing to "hardware bit-count instruction such as x86 POPCNT where supported". |
| Unexplained `ACH` in Stop 2 `<Define>` | Unexplained jargon | First occurrence in chapter. | Expanded to `Automated Clearing House (ACH)`. |
| Stop 4 bitmask subset enumeration `1 << n` shift width | Missing bound | Overflows `int` at `n ≥ 63` on 64-bit platforms (and exponential well before that). | Added brief bound note. |
| All 3 `<CodeWalk>` line ranges (`canJump`, `merge`, `minMeetingRooms`) | Verified | Counted every line in all 3 code blocks; all step line ranges match exactly. | None needed. |
| XOR swap self-aliasing demo, `countBits`, `missingNumber`, `eraseOverlapIntervals`, `minMeetingRoomsSweep` | Verified | Traced and checked by `test-snippets --strict --vet`. | None needed. |
| `<Lab>` starter & solution | Verified | Tested on Go 1.27.4: starter fails all 9 checks; solution prints `ALL CHECKS PASS`. | Verified. |
