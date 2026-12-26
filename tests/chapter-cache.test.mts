import assert from "node:assert/strict";
import { mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { test } from "node:test";
import { chapterCache } from "../lib/chapter-cache.mjs";

test("a chapter is read again only when its text or the reading code changes", () => {
  const home = process.cwd();
  const dir = mkdtempSync(join(tmpdir(), "chapter-cache-"));
  try {
    mkdirSync(join(dir, "lib"));
    for (const f of ["package.json", "lib/chapter-cache.mjs", "lib/reader.mjs"]) writeFileSync(join(dir, f), "one");
    process.chdir(dir);
    let reads = 0;
    const get = (text: string) => {
      const cache = chapterCache("facts", ["lib/reader.mjs"]); // as after a restart
      const value = cache.get("ch", text, () => `${text}, read ${++reads}`);
      cache.save();
      return value;
    };
    assert.equal(get("a"), "a, read 1");
    assert.equal(get("a"), "a, read 1", "the saved value is used");
    assert.equal(get("b"), "b, read 2", "new text is read");
    writeFileSync(join(dir, "lib/reader.mjs"), "two");
    assert.equal(get("b"), "b, read 3", "new code reads again");
    writeFileSync(join(dir, ".cache/facts.json"), "{ broken");
    assert.equal(get("b"), "b, read 4", "a broken file is ignored");
    assert.equal(JSON.parse(readFileSync(join(dir, ".cache/facts.json"), "utf8")).entries.ch.value, "b, read 4");
  } finally {
    process.chdir(home);
    rmSync(dir, { recursive: true, force: true });
  }
});
