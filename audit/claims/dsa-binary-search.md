# Fact check — dsa-binary-search

Chapter: `content/appendix/08-dsa-binary-search.mdx`
Date: 2026-12-26

| Claim / check | Verdict | Source / Verification | Action |
|---|---|---|---|
| Stop 4 intro & `<Lab>` title / `<Scoreboard>` label said "minimum days to ship all packages" given capacity `W` | Wrong / backwards | `shipWithinDays` finds the **minimum ship capacity** given `D` days (finding days given capacity is a linear greedy scan, not binary search). | Fixed Stop 4 intro, `<Lab title>`, and `<Scoreboard>` flag label to "minimum ship capacity". |
| Stop 1 `<ConceptCard>` said `lo = mid` spins forever "on two equal elements" | Imprecise | `mid := lo + (hi-lo)/2` rounds down to `lo` whenever `lo == hi - 1` (any two remaining elements where `nums[mid] < target`) or `lo == hi`. | Clarified to "when two elements remain" and aligned `<UnderTheHood>` to mention both `lo == hi - 1` and `lo == hi`. |
| Unexplained `TLE` in Stop 4 `<Define>` | Unexplained jargon | First occurrence in chapter. | Expanded to `timeout (TLE, Time Limit Exceeded)`. |
| Stop 4 `splitArray` precondition | Missing assumption | Greedy split check requires non-negative integers in `nums`. | Added "(of non-negative integers)". |
| Exercise 2 prompt said "two-element slice" while solution returns `[2]int` | Inconsistent | `[2]int` is a fixed-size array, not a slice. | Updated prompt to "two-element array `[2]int`". |
| All 4 `<CodeWalk>` line ranges (Stop 1–4) | Verified | Counted every line in all 4 code blocks; all step line ranges match exactly. | None needed. |
| `mySqrt` upper bound `hi = n/2` for `n >= 2`, ceil division `(p+speed-1)/speed`, `aggressiveCows` test cases | Verified | Checked `n = 0,1,2,3,4,8,9,100`; integer ceil proof; `[1,2,8,4,9]/3 -> 3` and `[0,3,4,7,10,9]/4 -> 3`. | None needed. |
| `<Lab>` starter & solution | Verified | Tested on Go 1.27.4: starter fails all 10 checks; solution prints `ALL CHECKS PASS`. | Verified. |
