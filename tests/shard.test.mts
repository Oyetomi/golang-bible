import assert from "node:assert/strict";
import { test } from "node:test";
import { takeShard } from "../lib/shard.mjs";

test("shards cover every item exactly once and no flag keeps everything", () => {
  const items = Array.from({ length: 11 }, (_, i) => i);
  assert.deepEqual(takeShard(items, []), items);
  const seen = [1, 2, 3, 4].flatMap((i) => takeShard(items, ["--shard", `${i}/4`]));
  assert.deepEqual(seen.sort((a, b) => a - b), items);
});

test("a malformed shard is refused instead of silently checking nothing", () => {
  for (const bad of ["0/4", "5/4", "1", "", "a/b"]) {
    assert.throws(() => takeShard([1], ["--shard", bad]), /--shard must look like/);
  }
});
