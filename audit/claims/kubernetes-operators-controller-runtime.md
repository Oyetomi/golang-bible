# Claims Audit — `appendix/43-kubernetes-operators-controller-runtime`

## Proofread pass (2026-12-26)
- **`controller-runtime` & `client-go` APIs verified against upstream `main`:**
  - `reconcile.Result.Requeue`: verified deprecated in favor of `RequeueAfter` (`pkg/reconcile/reconcile.go:41`).
  - `admission.CustomValidator` (`= Validator[runtime.Object]`): verified deprecated in favor of generic `admission.Validator[T]` (`pkg/webhook/admission/validator_custom.go:36-56`).
  - `events.EventRecorder.Eventf(regarding, related, eventtype, reason, action, note, args...)`: verified signature against `kubernetes/client-go` `tools/events/event_recorder.go:45`.
- **Kubernetes `/status` subresource mechanics (line 342):** clarified that `/status` keeps `metadata.generation` unchanged (enabling `GenerationChangedPredicate` / generation checks), while status writes still bump `metadata.resourceVersion`, so controllers pair `/status` with a generation predicate or skip no-op status writes.
- **Cross-chapter refs & CodeWalks:** fixed stale `<SpacedRecall>` chapter numbers (`part 1, ch28` → `part 1, ch27` for `deployment-cicd-kubernetes`; `part 2, ch27` → `part 2, ch23` for `The Trouble with Distributed Systems` per filenames); removed unused imports from `<CodeWalk>` #2 (`fmt`, `appsv1`, `corev1`, `metav1`, `controllerutil`, shifting step ranges by `-5` to `16-22`/`24-35`/`37-40`/`42-50`/`52-59`) and `<CodeWalk>` #3 (`ctrl`, shifting step ranges by `-1` to `16-24`/`26-42`/`44-50`/`52-60`/`62-75`); verified `<CodeWalk>` #1 ranges (`7-37`, `39-48`, `50-70`, `72-87`, `89-96`).
- **Formatting & Jargon:** replaced raw LaTeX `$\ge 3$` with `≥ 3` (line 1291); stripped literal backticks from plain-text JSX props (`<SpacedRecall>`, `<PredictLab>`, `<QuickCheck>` #1–#4, and `<Lab>` `hints`); expanded `RBAC`, `SRE`, `AZ`, `SIGs`, `KMS`, `IAM`, and `EBS`.
- **Lab & Snippets:** verified Lab starter (fails all 3 checks), Lab solution (`ALL CHECKS PASS`), `lint-mdx.mjs`, `test-snippets.mjs --strict --vet --file`, and `validate-content.mjs` on `go1.27.4`.
