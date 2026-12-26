// Compares the code that the disputes chapters quote with the program as it is
// at the end of that chapter:  node scripts/check-excerpts.mjs [chapter number...]
// It reads blocks whose first line is a path, such as "// internal/disputes/dispute.go".
// A line with only "// ..." (or "# ..." or "-- ...") stands for lines that are left out.
// A block with title="internal/fees/night.go" shows code from the middle of a chapter, so
// it may match the file as any step of that chapter has it, and may be moved to the left.
import fs from "node:fs";
import path from "node:path";
import { STEPS, finished, readTree, stepNames } from "../lib/disputes-steps.mjs";

const DIR = "content/track-disputes";
const only = process.argv.slice(2).map(Number);
let checked = 0;
const problems = [];
for (const file of fs.readdirSync(DIR).filter((name) => name.endsWith(".mdx")).sort()) {
  const chapter = Number(file.slice(0, 2));
  if (only.length > 0 && !only.includes(chapter)) continue;
  // Another chapter may have a step that's still being written, and has no exercise.json yet.
  const ready = stepNames().filter((step) => Number(step.slice(0, 2)) === chapter || fs.existsSync(path.join(STEPS, step, "exercise.json")));
  const system = finished(undefined, { through: chapter, only: new Set(ready) });
  const measure = `modules/track-disputes/_measure/ch${String(chapter).padStart(2, "0")}`;
  for (const [name, text] of readTree(measure)) system.set(`measure/${name}`, text);
  const text = fs.readFileSync(`${DIR}/${file}`, "utf8");
  for (const block of text.matchAll(/^```[a-z]+[^\n]*title="([\w./-]+\/[\w.-]+\.\w+)"[^\n]*\n([\s\S]*?)^```$/gm)) {
    const where = `${DIR}/${file}:${text.slice(0, block.index).split("\n").length} (${block[1]})`;
    const versions = everyVersion(chapter, system, block[1]);
    checked++;
    if (versions.length === 0) problems.push(`${where}: no step of chapter ${chapter} has this file`);
    else {
      const wrong = versions.map((source) => firstDifference(toTheLeft(block[2].replace(/\n$/, "")), toTheLeft(source)));
      if (wrong.every(Boolean)) problems.push(`${where}: ${wrong[0]}`);
    }
  }
  for (const block of text.matchAll(/^```[a-z]+[^\n]*\n(?:\/\/|#|--) ([\w./-]+\.\w+)\n([\s\S]*?)^```$/gm)) {
    const where = `${DIR}/${file}:${text.slice(0, block.index).split("\n").length} (${block[1]})`;
    const source = system.get(block[1]);
    checked++;
    if (source === undefined) problems.push(`${where}: the system has no such file at the end of chapter ${chapter}`);
    else {
      const wrong = firstDifference(block[2].replace(/\n$/, ""), source);
      if (wrong) problems.push(`${where}: ${wrong}`);
    }
  }
}
for (const problem of problems) console.error(`✗ ${problem}`);
console.log(`${checked} quoted blocks, ${problems.length} that differ from the program`);
process.exit(problems.length ? 1 : 0);

/** @param {number} chapter @param {Map<string, string>} system @param {string} name @returns {string[]} */
function everyVersion(chapter, system, name) {
  const steps = stepNames().filter((step) => Number(step.slice(0, 2)) === chapter);
  const found = steps.flatMap((step) => ["reference", "given", "starter", "tests"].map((part) => readTree(path.join(STEPS, step, part)).get(name)));
  return [system.get(name), ...found].filter((text) => text !== undefined);
}

/** @param {string} text */
function toTheLeft(text) {
  return text.replace(/^[ \t]+/gm, "");
}

/** Finds each piece between the gaps, in order. @param {string} quote @param {string} source */
function firstDifference(quote, source) {
  const pieces = quote.split(/^[ \t]*(?:\/\/|#|--) \.\.\.[ \t]*\n?/m).map((piece) => piece.replace(/^\n+|\n+$/g, "")).filter(Boolean);
  let from = 0;
  const padded = `\n${source}\n`;
  for (const piece of pieces) {
    const found = padded.indexOf(`\n${piece}\n`, from);
    if (found >= 0) {
      from = found + piece.length + 1;
      continue;
    }
    const lines = piece.split("\n");
    const missing = lines.find((line) => !padded.includes(`\n${line}\n`));
    return missing === undefined
      ? `these lines exist, but not together or not in this order: ${JSON.stringify(lines[0])}`
      : `no such line: ${JSON.stringify(missing)}`;
  }
  return "";
}
