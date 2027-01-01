# Writing exercises

Readers use these through the runner in `tools/bible`:

```sh
go run -C tools/bible . start    # from the repository root
go run -C tools/bible . verify   # maintainers: check every exercise, or one track by name
```

The runner copies files into `my-work/`. Nothing in this folder is edited by a reader.

## Layout

```
exercises/<track>/track.json                 title, order, kind, about
exercises/<track>/go.mod                     only for kind "exercises"
exercises/<track>/<nn-slug>/exercise.json    title, lesson, task, example, edit, race, hints, explain
exercises/<track>/<nn-slug>/starter/         files the reader begins with
exercises/<track>/<nn-slug>/given/           files that replace the reader's own (projects only)
exercises/<track>/<nn-slug>/tests/           acceptance tests, restored before every run
exercises/<track>/<nn-slug>/reference/       one correct version of the files that change
```

- `kind: "exercises"`: every folder is a separate package in one module.
- `kind: "project"`: every folder is a step of one program. Files keep their path from
  the project root. The first step's `starter/` holds `go.mod`. A later `starter/` or
  `tests/` may only add files that no earlier step has, so name tests by step:
  `step03_test.go`. `reference/` holds the full new version of each changed file.
- When a step changes something that earlier steps settled, such as a type, three things
  help. `given/` holds files that the runner puts over the reader's; use it for mechanical
  edits, never for the idea the step teaches. `"remove"` in `exercise.json` lists files to
  take away. And `tests/` may hold a new version of an earlier test. The runner saves the
  reader's files before it replaces any of their code.
- In a long project, name steps `<chapter>-<step>-<name>`, such as `02-1-the-contract`.
  `verify disputes/02` then checks one chapter's steps only. `verify -share 3/10` takes the third of ten shares,
  which is how GitHub divides the work among ten machines.
- `lesson` is a chapter link from `content/_manifest.json`.
- `edit` lists the files to change. The reference must contain each of them.

## What makes a good one

1. One idea. If the task needs "and also", split it.
2. The starter compiles, fails at least one rule, and never panics. A reader's first
   run must show readable failures.
3. The starter is the natural mistake or the natural gap, not code bent to fit a test.
4. Every rule is a subtest named as a plain sentence: `t.Run("a refund has its minus
   before the dollar sign", ...)`. Failure messages say what was called, what came back
   and what was wanted.
5. Rules check behaviour, not one particular solution. A different correct answer passes.
6. Two or three hints, from a nudge to nearly the answer.
7. `explain` asks why, not what. The answer is not in the task.
8. Short, plain sentences. Define a word before using it. Money is whole cents.
9. Time in tests comes from a fake clock or `testing/synctest`, never a real wait.

## Originality

Write every task, program and test from scratch. Never open or adapt another course's
exercises, solutions or lesson text, including copies in student repositories.
