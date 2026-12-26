import fs from "node:fs";
import path from "node:path";
import { gzipSync } from "node:zlib";
import { readTracks } from "../lib/practice.mjs";
import { ustarEntry } from "../lib/ustar.mjs";

// Builds the one practice download: the runner, a README for readers and every
// finished exercise. The same files always give the same archive.
const FOLDER = "go-bible-practice";
const output = path.resolve("public/practice", `${FOLDER}.tar.gz`);

/** @type {Map<string, string>} path in the archive → file on disk */
const files = new Map([["README.md", "scripts/practice-readme.md"]]);
for (const name of fs.readdirSync("tools/bible")) {
  if (name === "go.mod" || (name.endsWith(".go") && !name.endsWith("_test.go"))) files.set(name, `tools/bible/${name}`);
}

const { tracks, unfinished } = readTracks();
for (const reason of unfinished) console.warn(`Not in the practice download yet: ${reason}`);
if (tracks.length === 0) throw new Error("No finished practice track to put in the download.");
for (const track of tracks) {
  const dir = `exercises/${track.id}`;
  for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
    if (entry.isFile()) add(`${dir}/${entry.name}`);
  }
  for (const { slug } of track.exercises) {
    for (const name of fs.readdirSync(`${dir}/${slug}`, { recursive: true, encoding: "utf8" })) {
      const file = `${dir}/${slug}/${name.replaceAll(path.sep, "/")}`;
      if (fs.statSync(file).isFile()) add(file);
    }
  }
}

function add(/** @type {string} */ file) {
  if (!path.basename(file).startsWith(".")) files.set(file, file); // no .DS_Store
}

const chunks = [];
for (const name of [...files.keys()].sort()) {
  chunks.push(...ustarEntry(`${FOLDER}/${name}`, fs.readFileSync(/** @type {string} */ (files.get(name)))));
}
chunks.push(Buffer.alloc(1024));
fs.mkdirSync(path.dirname(output), { recursive: true });
fs.writeFileSync(output, gzipSync(Buffer.concat(chunks)));
console.log(`Built the practice download: ${tracks.length} tracks, ${files.size} files.`);
