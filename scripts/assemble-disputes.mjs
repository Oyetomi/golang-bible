// Builds the disputes system from its runner steps.
//   node scripts/assemble-disputes.mjs                       rewrites modules/track-disputes
//   node scripts/assemble-disputes.mjs --through 04 <dir>    the system after chapter 4, in a new folder
//   node scripts/assemble-disputes.mjs --added               modules/track-disputes from the steps that are
//                                                             added to git, while others are being written
import { execFileSync } from "node:child_process";
import fs from "node:fs";
import path from "node:path";
import { EXTRA, STEPS, SYSTEM, finished, readTree, writeTree } from "../lib/disputes-steps.mjs";

const args = process.argv.slice(2);
const at = args.indexOf("--through");
const through = at < 0 ? Infinity : Number(args.splice(at, 2)[1]);
if (Number.isNaN(through)) throw new Error("--through takes a chapter number");
/** @type {Set<string> | undefined} */
let only;
if (args.includes("--added")) {
  args.splice(args.indexOf("--added"), 1);
  const added = execFileSync("git", ["ls-files", STEPS], { encoding: "utf8" }).trim().split("\n");
  only = new Set(added.map((name) => name.slice(STEPS.length + 1).split("/")[0]));
}
const files = finished(undefined, { through, only });

if (args[0]) {
  if (fs.existsSync(args[0]) && fs.readdirSync(args[0]).length > 0) throw new Error(`${args[0]} isn't empty`);
  writeTree(args[0], files);
} else {
  if (at >= 0) throw new Error("name a folder to write to; modules/track-disputes holds every chapter");
  // Only files that a step once brought can go. Measuring programs and their output stay.
  for (const name of readTree(SYSTEM).keys()) if (!EXTRA.test(name) && !files.has(name)) fs.rmSync(path.join(SYSTEM, name));
  writeTree(SYSTEM, files);
}
console.log(`${files.size} files in ${args[0] ?? SYSTEM}`);
