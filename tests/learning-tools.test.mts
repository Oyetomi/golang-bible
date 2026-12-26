import assert from "node:assert/strict";
import { test } from "node:test";
import { readFile } from "node:fs/promises";
import { execFileSync } from "node:child_process";
import * as gofmtModule from "../lib/gofmt";
const { formatGo } = (gofmtModule as { default?: typeof gofmtModule }).default ?? gofmtModule;
import { extractTasks, courseElements, literalProp } from "../lib/course-facts.mjs";
import { progressKey, taskSolved } from "../lib/progress-keys.mjs";
import { hasCurrentBuild } from "../lib/verification.mjs";
import { createRace, stepRace } from "../lib/concurrency-model.mjs";
import { createSlice, appendSlice, mutateSlice } from "../lib/slice-model.mjs";

test("real formatter preserves raw-string bytes and agrees with native gofmt", async () => {
  const originalFetch = globalThis.fetch;
  globalThis.fetch = async (input) => {
    const url = new URL(String(input));
    assert.equal(url.protocol, "file:");
    assert.equal(url.pathname.split("/").at(-1), "gofmt.wasm");
    return new Response(await readFile(url), { headers: { "Content-Type": "application/wasm" } });
  };
  try {
    const source = 'package main\nimport "fmt"\nfunc main(){ x:=`first\n    indented\n\nlast`;fmt.Println(x) }\n';
    const result = await formatGo(source);
    assert.equal(result.error, undefined);
    assert.equal(result.formatted.match(/`([^`]*)`/)?.[1], source.match(/`([^`]*)`/)?.[1]);
    // CI has Go; this independently checks the WebAssembly formatter against it.
    const native = execFileSync("gofmt", [], { input: source, encoding: "utf8" });
    assert.equal(result.formatted, native);
    const invalid = "package main\nfunc main( {";
    const failure = await formatGo(invalid);
    assert.ok(failure.error);
    assert.equal(failure.formatted, invalid);
    assert.equal(failure.changed, false);
  } finally { globalThis.fetch = originalFetch; }
});

test("chapter extraction handles expressions, > signs, and template literals without evaluation", () => {
  const source = '<QuickCheck question={"Is x > 0?"} />\n\n<PredictLab code={`fmt.Println(1)`} />\n\n<Lab title="expiry" starter={`package main\\nfunc main() {}`} />';
  const tasks = extractTasks("basics", source);
  assert.equal(tasks.length, 3);
  assert.equal(tasks[0].label, "Is x > 0?");
  assert.equal(tasks[1].id, progressKey("basics", "check", "What does this print?", "fmt.Println(1)"));
  const node = courseElements(source, ["Lab"])[0];
  assert.equal(literalProp(node, "starter"), "package main\nfunc main() {}");
  const expression = courseElements('<Lab starter={process.exit(1)} />', ["Lab"])[0];
  assert.equal(literalProp(expression, "starter"), undefined);
});

test("identical prompts in different chapters or prediction programs do not share credit", () => {
  const a = progressKey("a", "check", "Predict", "fmt.Println(1)");
  assert.notEqual(a, progressKey("b", "check", "Predict", "fmt.Println(1)"));
  assert.notEqual(a, progressKey("a", "check", "Predict", "fmt.Println(2)"));
  const profile = { solvedQuickChecks: ["Predict"], solvedExercises: [], solvedLabs: [] };
  assert.equal(taskSolved({ id: a, kind: "check" }, profile), false);
  assert.equal(taskSolved({ id: a, kind: "check", legacyKey: "Predict" }, profile), true);
  assert.equal(taskSolved({ id: "lab-a", kind: "lab" }, { ...profile, solvedLabs: ["lab-a:FLAG{ok}"] }), true);
});

test("a badge requires compiled programs, no failures and the exact current source", () => {
  const entry = { built: 3, failed: 0, sourceHash: "current" };
  assert.equal(hasCurrentBuild(entry, "current"), true);
  assert.equal(hasCurrentBuild(entry, "edited"), false);
  assert.equal(hasCurrentBuild({ ...entry, built: 0 }, "current"), false);
  assert.equal(hasCurrentBuild({ ...entry, failed: 1 }, "current"), false);
  assert.equal(hasCurrentBuild({ built: 3, failed: 0 }, "current"), false);
});

test("the race model exposes a lost update and the mutex blocks the stale read", () => {
  const unsafe = [0, 1, 0, 1].reduce(stepRace, createRace());
  assert.equal(unsafe.balance, 1100);
  assert.ok(unsafe.workers.every((w: { phase: string }) => w.phase === "done"));
  const aRead = stepRace(createRace("mutex"), 0);
  const bBlocked = stepRace(aRead, 1);
  assert.equal(bBlocked.workers[1].snapshot, null);
  assert.equal(bBlocked.owner, 0);
  const finished = [0, 1, 1].reduce(stepRace, bBlocked);
  assert.equal(finished.balance, 1200);
  assert.equal(finished.owner, null);
});

test("all two-worker schedules preserve both deposits when protected", () => {
  for (const schedule of [[0, 0, 1, 1], [0, 1, 0, 1], [0, 1, 1, 0], [1, 0, 0, 1], [1, 0, 1, 0], [1, 1, 0, 0]]) {
    let state = schedule.reduce(stepRace, createRace("mutex"));
    // Blocked attempts did not execute a read. Let their workers retry.
    for (let i = 0; i < 4; i++) state = stepRace(state, i % 2);
    assert.equal(state.balance, 1200);
  }
});

test("append with room shares storage but does not extend the original header", () => {
  const original = createSlice(4);
  const appended = appendSlice(original);
  const changed = mutateSlice(appended);
  assert.equal(changed.original[0], 77);
  assert.equal(changed.original[2], 99);
  assert.equal(changed.detached, null);
  assert.deepEqual(original.original, [10, 20, 0, 0]);
});

test("append to a full slice detaches the elements before a later mutation", () => {
  const changed = mutateSlice(appendSlice(createSlice(2)));
  assert.deepEqual(changed.original, [10, 20]);
  assert.deepEqual(changed.detached, [77, 20, 99]);
});

test("the slice model records the actual order when mutation happens before append", () => {
  const changed = appendSlice(mutateSlice(createSlice(2)));
  assert.deepEqual(changed.original, [77, 20]);
  assert.deepEqual(changed.detached, [77, 20, 99]);
  assert.deepEqual(changed.operations, ["alias[0] = 77", "alias = append(alias, 99)"]);
});
