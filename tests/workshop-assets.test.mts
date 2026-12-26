import assert from "node:assert/strict";
import { after, test } from "node:test";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { execFileSync, spawnSync } from "node:child_process";
import { gunzipSync } from "node:zlib";
import { readTracks } from "../lib/practice.mjs";
import { FAILING, PASSING, START } from "../lib/practice-demo.mjs";

const ARCHIVE = "public/practice/go-bible-practice.tar.gz";
execFileSync(process.execPath, ["scripts/build-practice.mjs"], { stdio: "inherit" });
const { tracks, unfinished } = readTracks();

const temp = fs.mkdtempSync(path.join(os.tmpdir(), "go-bible-practice-"));
after(() => fs.rmSync(temp, { recursive: true, force: true }));
execFileSync("tar", ["-xzf", path.resolve(ARCHIVE), "-C", temp]);
const folder = path.join(temp, "go-bible-practice");

/** Runs the unpacked runner as a reader does, without the repository around it. */
function bible(...args: string[]) {
  const run = spawnSync("go", ["run", ".", ...args], { cwd: folder, encoding: "utf8", env: { ...process.env, BIBLE_WORK: "" } });
  assert.equal(run.error, undefined);
  return run;
}

test("the practice download holds the runner, a README and every finished exercise", () => {
  const files = fs.readdirSync(folder, { recursive: true, encoding: "utf8" })
    .filter((name) => fs.statSync(path.join(folder, name)).isFile())
    .map((name) => name.split(path.sep).join("/"));
  for (const name of files) {
    const source = name === "README.md" ? "scripts/practice-readme.md" : name.startsWith("exercises/") ? name : `tools/bible/${name}`;
    assert.deepEqual(fs.readFileSync(path.join(folder, name)), fs.readFileSync(source), name);
  }
  const top = files.filter((name) => !name.includes("/"));
  assert.ok(top.includes("go.mod") && top.includes("main.go"));
  assert.ok(!top.some((name) => name.endsWith("_test.go")), "the runner's own tests stay out");
  for (const track of tracks) {
    for (const { slug } of track.exercises) assert.ok(files.includes(`exercises/${track.id}/${slug}/exercise.json`), slug);
  }
  // Other work can leave a track half written on your own computer, but not in CI.
  if (process.env.CI) assert.deepEqual(unfinished, []);
});

test("the same files always build the same archive", () => {
  const first = fs.readFileSync(ARCHIVE);
  execFileSync(process.execPath, ["scripts/build-practice.mjs"], { stdio: "inherit" });
  assert.deepEqual(gunzipSync(fs.readFileSync(ARCHIVE)), gunzipSync(first));
});

test("the unpacked runner lists every track and finds the workshops by name", () => {
  const list = bible("list");
  assert.equal(list.status, 0, list.stderr);
  for (const track of tracks) {
    assert.ok(list.stdout.includes(`${track.title}  ${track.id}`), track.id);
    for (const { slug } of track.exercises) assert.ok(list.stdout.includes(slug), slug);
  }
  // WorkshopCard and the practice page tell readers to type these.
  for (const name of ["checkout", "fanout", "expiring-store"]) {
    const start = bible("start", name);
    assert.equal(start.status, 0, start.stderr);
    assert.match(start.stdout, new RegExp(`my-work/workshops/\\d+-${name}/`));
  }
});

test("the first five minutes on the practice page show what the runner prints", () => {
  fs.rmSync(path.join(folder, "my-work"), { recursive: true, force: true });
  const shown = (run: { stdout: string }) => run.stdout.trim().replace(/(rules hold\.) \S+$/m, "$1");
  assert.equal(shown(bible("start")), START);
  assert.equal(shown(bible("run")), FAILING);
  const file = path.join(folder, "my-work/basics/01-welcome/welcome.go");
  fs.writeFileSync(file, fs.readFileSync(file, "utf8").replace('"Welcome to Meridian."', '"Welcome to Meridian, " + name + "."'));
  assert.equal(shown(bible("run")), PASSING);
});
