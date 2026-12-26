// Negative verification only: prove shipped Go starters do not earn their flags.
// The local practice exercises are checked by `go run -C tools/bible . verify`.
import fs from "node:fs";
import path from "node:path";
import os from "node:os";
import { spawn, spawnSync } from "node:child_process";
import { courseElements, literalProp } from "../lib/course-facts.mjs";
import { takeShard } from "../lib/shard.mjs";

const INTENTIONAL_INCOMPLETE = new Set([
  "part-1/01-go-fundamentals.mdx",
  "part-1/05-generics.mdx",
  "part-1/10-test-driven-development.mdx",
  "part-1/14-software-design-architecture.mdx",
  "part-2/04-time-clocks-timers.mdx",
  "appendix/01-dsa-complexity-go-toolbox.mdx",
]);

const LIMIT_MS = 8000;

// A non-zero exit is normal for a broken starter; only a hang or a failure to
// start is a problem.
function launch(binary, cwd, maxProcs) {
  return new Promise((resolve) => {
    const child = spawn(binary, [], { cwd, env: { ...process.env, ...(maxProcs ? { GOMAXPROCS: maxProcs } : {}) }, stdio: ["ignore", "pipe", "ignore"] });
    let stdout = "", timedOut = false;
    const timer = setTimeout(() => { timedOut = true; child.kill("SIGKILL"); }, LIMIT_MS);
    child.stdout.on("data", (chunk) => { stdout += chunk; });
    child.on("error", (error) => { clearTimeout(timer); resolve({ stdout, timedOut, error: error.message }); });
    child.on("close", () => { clearTimeout(timer); resolve({ stdout, timedOut, error: null }); });
  });
}

const runsAt = process.argv.indexOf("--runs");
const runs = runsAt < 0 ? 3 : Number(process.argv[runsAt + 1]);
if (!Number.isInteger(runs) || runs < 1 || runs > 10) throw new Error("--runs must be an integer from 1 to 10");
const manifest = takeShard(JSON.parse(fs.readFileSync("content/_manifest.json", "utf8")), process.argv)
  .filter((chapter) => fs.existsSync(path.join("content", chapter.path))); // validate-content lists the unwritten ones
const tmp = fs.mkdtempSync(path.join(os.tmpdir(), "gb-labs-"));
const problems = [];
let compiled = 0, incomplete = 0, nonGo = 0;
try {
  fs.writeFileSync(path.join(tmp, "go.mod"), "module lab\n\ngo 1.27\n");
  fs.writeFileSync(path.join(tmp, "main.go"), "package main\nfunc main() {}\n");
  const warmup = spawnSync("go", ["build", "-o", "lab.bin", "."], { cwd: tmp, encoding: "utf8", timeout: 300000 });
  if (warmup.error || warmup.status !== 0) throw new Error(`Go toolchain unavailable; labs were not checked.\n${warmup.error ?? ""}\n${warmup.stderr}`);
  for (const chapter of manifest) {
    const source = fs.readFileSync(path.join("content", chapter.path), "utf8");
    for (const node of courseElements(source, ["Lab"])) {
      if (literalProp(node, "verify") !== "self-check") continue;
      const expect = literalProp(node, "expect");
      const code = literalProp(node, "starter");
      if (typeof expect !== "string" || typeof code !== "string") { problems.push(`${chapter.path}: self-check requires literal starter and expect attributes`); continue; }
      if (!/^package main\b/m.test(code)) { nonGo++; continue; }
      fs.writeFileSync(path.join(tmp, "main.go"), code);
      const build = spawnSync("go", ["build", "-o", "lab.bin", "."], { cwd: tmp, encoding: "utf8", timeout: 120000 });
      if (build.error) { problems.push(`${chapter.path}: compiler did not finish: ${build.error.message}`); continue; }
      if (build.status !== 0) {
        const stderr = build.stderr ?? "";
        if (!INTENTIONAL_INCOMPLETE.has(chapter.path) || /newline in string|imported and not used|syntax error/i.test(stderr)) {
          problems.push(`${chapter.path}: starter failed to compile unexpectedly:\n${stderr.trim()}`);
        } else {
          incomplete++;
        }
        continue;
      }
      compiled++;
      // Most starters spend their time sleeping or blocked, so the runs of one
      // lab go side by side. Each run is still a separate process.
      const modes = [undefined, "1"].flatMap((maxProcs) => Array.from({ length: runs }, () => maxProcs));
      const outcomes = await Promise.all(modes.map(async (maxProcs) => {
        const scheduler = maxProcs ? "one CPU" : "default scheduler";
        let result = await launch(path.join(tmp, "lab.bin"), tmp, maxProcs);
        // The OS checks a new binary on its first launch, which can take seconds
        // on a busy machine. A starter that really hangs times out twice.
        if (result.timedOut) result = await launch(path.join(tmp, "lab.bin"), tmp, maxProcs);
        if (result.stdout.split(/\r?\n/).some((line) => line.trim() === expect)) return `${chapter.path}: starter already prints ${expect} (${scheduler})`;
        if (result.timedOut) return `${chapter.path}: starter did not finish within ${LIMIT_MS / 1000}s (${scheduler})`;
        if (result.error) return `${chapter.path}: starter could not run (${scheduler}): ${result.error}`;
        return null;
      }));
      problems.push(...new Set(outcomes.filter(Boolean)));
    }
  }
} finally { fs.rmSync(tmp, { recursive: true, force: true }); }
console.log(`[verify-labs] ${compiled} runnable Go starters checked; ${incomplete} incomplete starters do not compile; ${nonGo} non-Go starters not run.`);
if (problems.length) { for (const problem of problems) console.error("✗ " + problem); process.exit(1); }
console.log(`[verify-labs] No checked starter earned its flag (${runs} run(s) per scheduler mode). This does not verify reference fixes or all possible schedules.`);
