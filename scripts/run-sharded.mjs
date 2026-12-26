// Run one checker as several processes, each on its own share of the chapters:
//   node scripts/run-sharded.mjs 4 scripts/verify-labs.mjs --runs 3
// Every shard runs to the end, so one failure never hides another. Fails if
// any shard fails.
import os from "node:os";
import { spawn } from "node:child_process";

const [wanted, script, ...args] = process.argv.slice(2);
const requested = Number(wanted);
if (!Number.isInteger(requested) || requested < 1 || !script) {
  throw new Error("usage: node scripts/run-sharded.mjs <processes> <script> [args]");
}
// Some checks have time limits, so never start more processes than CPUs.
const count = Math.min(requested, os.availableParallelism());

const results = await Promise.all(Array.from({ length: count }, (_, i) => new Promise((resolve) => {
  const child = spawn(process.execPath, [script, ...args, "--shard", `${i + 1}/${count}`]);
  let output = "";
  child.stdout.on("data", (chunk) => { output += chunk; });
  child.stderr.on("data", (chunk) => { output += chunk; });
  child.on("error", (error) => resolve({ ok: false, output: String(error) }));
  child.on("close", (code) => resolve({ ok: code === 0, output }));
})));

results.forEach(({ ok, output }, i) => console.log(`── shard ${i + 1}/${count} ${ok ? "passed" : "FAILED"} ──\n${output.trim()}\n`));
const failed = results.filter((r) => !r.ok).length;
console.log(failed ? `✗ ${failed} of ${count} shards failed` : `✓ all ${count} shards passed`);
process.exit(failed ? 1 : 0);
