import assert from "node:assert/strict";
import { test } from "node:test";
import { mkdtempSync, writeFileSync, rmSync, readFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { spawnSync } from "node:child_process";
import { FUNDAMENTALS_LESSONS, fundamentalsTrace } from "../lib/fundamentals-model.mjs";

test("Chapter 1 printed examples match their stated output in real Go", () => {
  const source = readFileSync("content/part-1/01-go-fundamentals.mdx", "utf8");
  const examples = [...source.matchAll(/<GoPlayground>\s*```go\n([\s\S]*?)\n```\s*<\/GoPlayground>(?:\s*<\/CodeWalk>)?\s*Expected output:\s*```text\n([\s\S]*?)\n```/g)];
  assert.equal(examples.length, 8, "every labelled expected-output example must be checked");
  const dir = mkdtempSync(join(tmpdir(), "gb-fundamentals-output-"));
  writeFileSync(join(dir, "go.mod"), "module examplecheck\n\ngo 1.27\n");
  try {
    for (const [, code, output] of examples) {
      writeFileSync(join(dir, "main.go"), code);
      const result = spawnSync("go", ["run", "."], { cwd: dir, encoding: "utf8", timeout: 120000 });
      assert.ifError(result.error);
      assert.equal(result.status, 0, result.stderr);
      assert.equal(result.stdout.trimEnd(), output);
    }
  } finally { rmSync(dir, { recursive: true, force: true }); }
});

test("fundamentals models agree with the Go programs they display", async (t) => {
  const dir = mkdtempSync(join(tmpdir(), "gb-fundamentals-"));
  writeFileSync(join(dir, "go.mod"), "module fundamentalscheck\n\ngo 1.27\n");
  try {
    for (const [lesson, meta] of Object.entries(FUNDAMENTALS_LESSONS)) {
      for (const choice of meta.choices) await t.test(`${lesson}: ${choice.id}`, () => {
        const trace = fundamentalsTrace(lesson, choice.id);
        const final = trace.frames.at(-1)!;
        for (const frame of trace.frames) {
          assert.ok(frame.line === null || (frame.line > 0 && frame.line <= trace.code.trimEnd().split("\n").length));
        }
        writeFileSync(join(dir, "main.go"), trace.code);
        const actual = spawnSync("go", ["run", "."], { cwd: dir, encoding: "utf8", timeout: 120000 });
        assert.ifError(actual.error);
        assert.equal(actual.stdout.trimEnd(), final.output.join("\n"));
        if (final.failed) {
          assert.notEqual(actual.status, 0);
          assert.match(actual.stderr, /panic: runtime error: index out of range \[3\] with length 3/);
        } else {
          assert.equal(actual.status, 0, actual.stderr);
          assert.equal(actual.stderr, "");
        }
        // Independent observation of the scope bindings before and after the block.
        if (lesson === "scope") {
          const inner = trace.frames.find((frame) => frame.phase === "Inside the block")!;
          assert.equal(inner.bindings.length, choice.id === "shadow" ? 2 : 1);
          assert.ok(actual.stdout.includes(`inside: ${inner.bindings.at(-1)!.value}\n`));
          assert.ok(actual.stdout.includes(`after: ${final.bindings[0].value}\n`));
        }
        if (lesson === "loop") {
          // Instrument the actual Go body, rather than recomputing totals in JS.
          writeFileSync(join(dir, "main.go"), trace.code.replace("total += prices[i]", 'total += prices[i]\n\t\tfmt.Printf("TRACE %d %d\\n", i, total)'));
          const observed = spawnSync("go", ["run", "."], { cwd: dir, encoding: "utf8", timeout: 120000 });
          assert.ifError(observed.error);
          const additions = trace.frames.filter((frame) => frame.phase === "Body").map((frame) => `TRACE ${frame.bindings.find((item) => item.name === "i")!.value} ${frame.bindings.find((item) => item.name === "total")!.value}`);
          assert.deepEqual(observed.stdout.split("\n").filter((line) => line.startsWith("TRACE ")), additions);
        }
      });
    }
  } finally { rmSync(dir, { recursive: true, force: true }); }
});

test("Chapter 1 lab starter fails and an intended repair passes its unchanged checks", () => {
  // Authored source is parsed with the same AST extraction used by lab verification.
  return import("../lib/course-facts.mjs").then(({ courseElements, literalProp }) => {
    const source = readFileSync("content/part-1/01-go-fundamentals.mdx", "utf8");
    const lab = courseElements(source, ["Lab"])[0];
    const starter = literalProp(lab, "starter") as string;
    const expect = literalProp(lab, "expect") as string;
    const dir = mkdtempSync(join(tmpdir(), "gb-fundamentals-lab-"));
    try {
      writeFileSync(join(dir, "go.mod"), "module labcheck\n\ngo 1.27\n");
      const run = (code: string) => {
        writeFileSync(join(dir, "main.go"), code);
        const result = spawnSync("go", ["run", "."], { cwd: dir, encoding: "utf8", timeout: 120000 });
        assert.ifError(result.error);
        return result;
      };
      const broken = run(starter);
      assert.notEqual(broken.status, 0);
      assert.ok(!broken.stdout.split("\n").includes(expect));
      const checks = starter.slice(starter.indexOf("// ── checks:"));
      const fixed = `package main
import "fmt"
func cartTotal(prices []int) int {
  var total int
  for _, price := range prices { total += price }
  return total
}
func applyCoupon(total int, code string) (int, error) {
  discount, err := couponCents(code)
  if err != nil { return 0, err }
  return total - discount, nil
}
func couponCents(code string) (int, error) {
  if code != "SAVE10" { return 0, fmt.Errorf("unknown coupon %q", code) }
  return 1000, nil
}
${checks}`;
      const result = run(fixed);
      assert.equal(result.status, 0, result.stderr);
      assert.equal(result.stdout.trim(), expect);
    } finally { rmSync(dir, { recursive: true, force: true }); }
  });
});
