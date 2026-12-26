# Claims — `appendix/52-nats-jetstream-cloud-native-streaming`

## Proofread pass (2026-12-26)

| Claim / Fact | Location | Verification | Status |
| --- | --- | --- | --- |
| JetStream KV CAS mismatch sentinel error (`jetstream.ErrKeyModified` vs `jetstream.ErrKeyRevisionMismatch`) | Stop 5 `<Define>`, code snippet, `<BeforeAfter>` | Verified in `~/go/pkg/mod/github.com/nats-io/nats.go@v1.56.0/jetstream/errors.go:405` and `kv.go:127,1112`: the real sentinel is `jetstream.ErrKeyRevisionMismatch` (`ErrKeyModified` does not exist) | Fixed |
| JetStream KV stream subject pattern (`$KV.<bucket>.*` vs `$KV.<bucket>.>`) & tombstone header (`KV-Operation: DEL`) | Stop 5 (line 1283) & `<Recap>` (line 1876) | Verified in `nats.go@v1.56.0/jetstream/kv.go:486-499`: `kvBucketNameTmpl = "KV_%s"`, `kvSubjectsTmpl = "$KV.%s.>"`, `kvop = "KV-Operation"`, `kvdel = "DEL"`. Fixed `*` → `>` so dotted keys match | Fixed |
| Stop 4 `<CodeWalk>` unused import `"github.com/nats-io/nats.go"` & 1-indexed line ranges | Stop 4 `<CodeWalk>` (lines 1053–1137) | Removed unused `"github.com/nats-io/nats.go"` import and shifted `<CodeWalk>` steps by `-1` (`12-24`, `26-45`, `47-50`, `52-65`) | Fixed |
| `<ELI5>` & `<Recap>` performance claims contradicting chapter's own benchmark | Stop 1 `<ELI5>` (line 384) & `<Recap>` (line 1872) | Aligned `<ELI5>` ("single-digit microsecond" → "tens of microseconds") and `<Recap>` ("10M+ msgs/sec" → "millions of messages per second") with the chapter's measured 2.7–2.9M msgs/s and 64 µs median / 124 µs p99 | Fixed |
| Exercise 1 `MatchSubject` unreachable post-loop branch & terminal `>` check | Exercise 1 (lines 1522–1551) | Changed `if pToken == ">"` to `return pEnd == pLen` (enforcing terminal `>`) and removed unreachable `if sStart < sLen && pStart < pLen` dead branch after loop | Fixed |
| Raw LaTeX `$O(1)$` in Exercise 2 | Exercise 2 (line 1661) | Replaced `$O(1)$` with `` `O(1)` `` | Fixed |
| `<SpacedRecall>` chapter references (`Part 3 ch07`, `Appendix ch41`, `Part 3 ch08`) | Lines 51, 63, 75 | Verified against `content/part-3/07-event-driven-kafka.mdx`, `appendix/41-zero-allocation-high-frequency-go.mdx`, `part-3/08-watermill.mdx` | Verified |
| `<Lab>` starter fails & solution passes all 6 checks | Lines 1884–2030 | Executed via `go run` on `go1.27.4` (see proofread report) | Verified |
