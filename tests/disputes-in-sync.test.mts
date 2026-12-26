import assert from "node:assert/strict";
import { after, test } from "node:test";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";

// The disputes system exists twice. exercises/disputes holds it as steps, for
// readers. modules/track-disputes holds the finished system, which is generated
// by scripts/assemble-disputes.mjs. These tests fail when the two differ.
const loaded = await import("../lib/disputes-steps.mjs");
const { EXTRA, STEPS, SYSTEM, finished, readTree: read } = (loaded as any).default ?? loaded;

/** Says in words how the module differs from the steps. An empty list means it doesn't. */
function differences(steps: string, system: string): string[] {
  const want: Map<string, string> = finished(steps);
  const got = new Map<string, string>([...read(system)].filter(([name]: [string, string]) => !EXTRA.test(name)));
  return [...new Set([...want.keys(), ...got.keys()])].sort().flatMap((name) => {
    if (!got.has(name)) return `${name} is in the steps but not in the module`;
    if (!want.has(name)) return `${name} is in the module but in no step`;
    if (got.get(name) === want.get(name)) return [];
    const [a, b] = [want.get(name)!.split("\n"), got.get(name)!.split("\n")];
    const line = a.findIndex((text, i) => text !== b[i]);
    return `${name} differs from line ${(line < 0 ? a.length : line) + 1}`;
  });
}

const temp = fs.mkdtempSync(path.join(os.tmpdir(), "disputes-in-sync-"));
after(() => fs.rmSync(temp, { recursive: true, force: true }));

test("the disputes steps, applied in order, give exactly the system in modules/track-disputes", () => {
  assert.ok(finished(STEPS).size > 0, `no steps found in ${STEPS}`);
  assert.deepEqual(differences(STEPS, SYSTEM), [], "Run node scripts/assemble-disputes.mjs.");
});

test("a change on one side only is noticed, wherever it is", () => {
  const copy = path.join(temp, "system");
  const damage: [string, () => void, string][] = [
    ["one word in the rules", () => {
      const file = path.join(copy, "internal/disputes/evidence.go");
      const before = fs.readFileSync(file, "utf8");
      const damaged = before.replace(/\breturn\b/, "retrun");
      assert.notEqual(damaged, before, "the damage must change the file");
      fs.writeFileSync(file, damaged);
    }, "internal/disputes/evidence.go differs from line"],
    ["a line at the end of a test", () => fs.appendFileSync(path.join(copy, "cmd/disputesd/step04_test.go"), "// more\n"), "cmd/disputesd/step04_test.go differs from line"],
    ["a missing file", () => fs.rmSync(path.join(copy, "internal/disputes/service.go")), "internal/disputes/service.go is in the steps but not in the module"],
    ["a file of its own", () => fs.writeFileSync(path.join(copy, "internal/disputes/extra.go"), "package disputes\n"), "internal/disputes/extra.go is in the module but in no step"],
  ];
  for (const [what, breakIt, expected] of damage) {
    fs.rmSync(copy, { recursive: true, force: true });
    fs.cpSync(SYSTEM, copy, { recursive: true });
    assert.deepEqual(differences(STEPS, copy), [], "the copy starts out the same");
    breakIt();
    const found = differences(STEPS, copy);
    assert.equal(found.length, 1, `${what}: ${JSON.stringify(found)}`);
    assert.ok(found[0].startsWith(expected), `${what}: ${found[0]}`);
  }
});
