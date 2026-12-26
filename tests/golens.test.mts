import assert from "node:assert/strict";
import { test } from "node:test";
import * as golensModule from "../lib/golens";

/* The same import pattern as tests/bounty-sim.test.mts, which says why. */
const { PATTERNS, scanLine } = ((golensModule as { default?: typeof golensModule }).default ?? golensModule) as typeof golensModule;

/** The first of these two patterns that explains the line. */
function explains(line: string): string | undefined {
  return PATTERNS.filter((p) => ["as-type", "comma-ok-map"].includes(p.id)).find((p) => {
    p.re.lastIndex = 0;
    return p.re.test(line);
  })?.id;
}

test("the syntax helper tells a map lookup from a call with a type in brackets", () => {
  assert.equal(explains("d, ok := s.byID[id]"), "comma-ok-map");
  assert.equal(explains("if v, ok := prices[key(id)]; ok {"), "comma-ok-map");
  assert.equal(explains("if invalid, ok := errors.AsType[*disputes.ValidationError](err); ok {"), "as-type");
  assert.equal(explains("req, ok := decode[CreateAccount](w, r)"), undefined);
});

test("the syntax helper doesn't take a keyword for a channel", () => {
  const ids = (line: string) => scanLine(line).map((hit) => hit.id).filter((id) => id === "send" || id === "recv");
  assert.deepEqual(ids("case <-ctx.Done():"), ["recv"]);
  assert.deepEqual(ids("return <-done"), ["recv"]);
  assert.deepEqual(ids("jobs <- 1"), ["send"]);
  assert.deepEqual(ids("case s.queue <- job:"), ["send"]);
});
