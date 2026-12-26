# Fact check — dsa-interview-craft

Chapter: `content/appendix/12-dsa-interview-craft.mdx`
Date: 2026-12-26

| Claim / check | Verdict | Source / Verification | Action |
|---|---|---|---|
| Stop 1 `<ConceptCard>` described Union-Find as "(for static graphs)" | Backwards | Union-Find shines for dynamic/streaming edge additions and undirected connectivity (as taught in `appendix/07`), whereas DFS fits static graphs and directed cycle detection. | Corrected description. |
| Stop 4 `<ConceptCard>` used unexpanded `TSP` | Unexplained jargon | First occurrence in chapter. | Expanded to `Traveling Salesperson Problem (TSP)`. |
| Stop 6 `topKFrequent` allocated `make([]int, k)` and popped `k` times even if `h.Len() < k` | Edge-case panic risk | If `k > len(freq)`, `heap.Pop` panics on empty heap. | Changed to `make([]int, h.Len())` and `len(res) - 1`. |
| Exercise 5 `trap` explanation called elevation map a "sorted array / two ends / squeeze inward" shape | Inaccurate | Elevation heights are not sorted; it is a "two ends / squeeze inward" two-pointer pattern. | Removed "sorted array". |
| `<Lab>` Hint 2 (`maxProfit`) indexed `prices[0]` without empty-slice guard; `<Lab>` prose said "stubs fail every check" | Minor omission / overstatement | `len(prices) < 2` guard matches Stop 5's own empty-input rule; 10 of 13 checks fail on stubs (3 zero/empty cases pass). | Added `len(prices) < 2` guard to hint and updated prose to "every non-trivial check". |
| `<Recap>` said "entire appendix track" | Inaccurate scope | Chapter 12 concludes the DS&A interview prep track (Appendix 1–12), not the whole Appendix (1–55). | Updated to "entire DS&A interview prep track". |
| All 3 `<CodeWalk>` line ranges (`twoSumSorted`/`longestUnique`, `minCapacity`, `lengthOfLongestSubstring`) | Verified | Counted every line in all 3 code blocks; all step line ranges match exactly. | None needed. |
| Go 1.24 Swiss-table map (`<UnderTheHood>`), Go 1.22 range-over-int & loopvar, Go 1.21 `min`/`max`/`slices` | Verified | Verified against Go 1.21/1.22/1.24 release notes and Go 1.27.4 runtime. | None needed. |
| `<Lab>` starter & solution | Verified | Tested on Go 1.27.4: starter fails 10/13 checks; solution prints `ALL CHECKS PASS`. | Verified. |
