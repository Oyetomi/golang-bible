# Fact check — dsa-dynamic-programming

Chapter: `content/appendix/10-dsa-dynamic-programming.mdx`
Date: 2026-12-26

| Claim / check | Verdict | Source / Verification | Action |
|---|---|---|---|
| Stop 2 `fibMemo(80, memo)` output comment `// 23416728348161920` | Wrong | Computed exact integer `F(80) = 23416728348467685` in Python/Go (previous value was rounded/corrupted beyond 53-bit float range). | Fixed comment to `23416728348467685`. |
| Stop 1 `<ExecTimeline>` label `"Total calls: 2ⁿ − 1"` for naive recursive `fib(n)` | Wrong | Exact call count is `C(n) = 2·F(n+1) − 1 ≈ 1.618^n` (15 for n=5, 331,160,281 for n=40, 40,730,022,147 for n=50; `2^5 - 1 = 31`). Also Stop 2 `fibMemo(5)` computes 6 unique inputs (0..5), not 5. | Fixed label to `2·F(n+1) − 1 (≈ 1.62ⁿ)` and updated `fibMemo(5)` note to 6 unique inputs. |
| `<AlgoTrace>` (`trace:coinchange`, `trace:lcs`) nested inside `<CodeWalk>` | Broken widget nesting | `CodeWalk.tsx` queries `[data-line]` inside its `.cwk` container and wraps a single code block; nesting `<AlgoTrace>` inside `<CodeWalk>` stacked interactive widgets awkwardly. | Moved both `<AlgoTrace>` blocks cleanly before their `<CodeWalk>` blocks. |
| Stop 5 `knapsack` `main()` contained raw scratchpad comment (`// ... 12? no // Let's verify: ...`) | Unfinished draft comment | Leftover author scratch notes in code. | Replaced with crisp comment `// 10 (items 1+3: weight 3+5=8, value 4+6=10)`. |
| Stop 6 `<UnderTheHood>` claimed Go 1.22 `range n` makes descending knapsack loop direction explicit | Inaccurate | `for w := range n` only iterates ascending `0..n-1`; descending loops require classic 3-clause `for w := W; w >= wi; w--`. | Updated to show explicit loop bounds for 0/1 vs unbounded. |
| Exercise 5 `wordBreak` complexity stated as `O(n²)` time, `O(n)` space | Imprecise / wrong | `words[s[j:i]]` hashes up to `n` bytes per lookup ⇒ `O(n³)` worst-case time (`O(n·L²)` if bounded by max dict word length `L`) and `O(n + |wordDict|)` space. | Corrected complexity statement. |
| Exercise 4 `longestPalindromeSubseq("")` empty-string panic & Stop 4 Decode Ways intro (`"12" = 'AB'`) & `<Define term="DP state">` unexpanded `LCS` | Minor edge/clarity issues | Empty string indexed `dp[0][-1]`; `"12"` decodes to `'L'` or `'AB'`. | Added `if n == 0 { return 0 }`, clarified `"12"`, expanded `longest common subsequence (LCS)`. |
| All 3 `<CodeWalk>` line ranges (`coinChange`, `lcs`, `lcsOpt`) & `<ExecTimeline>` `editDistance("cat","cut")` | Verified | Counted every line in all 3 code blocks and verified every DP cell in `"cat"->"cut"`. | None needed. |
| `<Lab>` starter & solution | Verified | Tested on Go 1.27.4: starter fails 8/12 cases; solution prints `ALL CHECKS PASS`. | Verified. |
