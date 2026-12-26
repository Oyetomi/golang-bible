#!/usr/bin/env node
/* Validates the manifest, any authored chapter MDX against it, and the chapter
 * counts in README.md. Structural manifest problems are ERRORS (exit 1).
 * Missing files / missing sections are WARNINGS (so it passes pre-fan-out).
 *
 *   node scripts/validate-content.mjs
 */
import fs from "node:fs";
import path from "node:path";
import vm from "node:vm";
import { fileURLToPath } from "node:url";
import { createProcessor } from "@mdx-js/mdx";
import remarkGfm from "remark-gfm";
import matter from "../lib/frontmatter.mjs";

const mdxProc = createProcessor({ remarkPlugins: [remarkGfm] });

function jsxProp(node, name) {
  const attr = node.attributes?.find((a) => a.type === "mdxJsxAttribute" && a.name === name);
  if (!attr) return undefined;
  if (typeof attr.value === "string") return attr.value;
  if (attr.value?.type === "mdxJsxAttributeValueExpression") {
    try {
      return vm.runInNewContext("(" + attr.value.value + ")", {});
    } catch {
      return undefined;
    }
  }
  return undefined;
}

function walkAst(node, visit) {
  visit(node);
  if (Array.isArray(node.children)) for (const child of node.children) walkAst(child, visit);
}

function parseWalkLines(spec) {
  if (Array.isArray(spec)) return spec;
  const out = [];
  for (const part of String(spec ?? "").split(",")) {
    const m = part.trim().match(/^(\d+)(?:-(\d+))?$/);
    if (!m) continue;
    const a = +m[1];
    const b = m[2] ? +m[2] : a;
    for (let i = a; i <= b; i++) out.push(i);
  }
  return out;
}

const here = path.dirname(fileURLToPath(import.meta.url));
const contentDir = path.join(here, "..", "content");
const manifest = JSON.parse(
  fs.readFileSync(path.join(contentDir, "_manifest.json"), "utf8")
);

const errors = [];
const warns = [];
const E = (m) => errors.push(m);
const W = (m) => warns.push(m);

// ── Manifest integrity ────────────────────────────────
const bySlug = new Map();
for (const c of manifest) {
  if (bySlug.has(c.slug)) E(`duplicate slug: ${c.slug}`);
  bySlug.set(c.slug, c);
}

// Where each part lives in content/ and in the URL, in reading order. Keep the
// keys in the same order as PART_ORDER in lib/manifest.ts.
const PART_DIRS = new Map([
  [1, "part-1"], ["redis", "track-redis"], [2, "part-2"], [3, "part-3"],
  ["disputes", "track-disputes"], [4, "part-4"], ["appendix", "appendix"],
]);
const partRank = [...PART_DIRS.keys()];

// "Previous" and "Next" follow the order of the manifest itself, and the sidebar
// sorts by part and order. They must agree, or a reader is sent the wrong way.
manifest.forEach((c, i) => {
  const before = manifest[i - 1];
  if (!before) return;
  const step = partRank.indexOf(c.part) - partRank.indexOf(before.part) || c.order - before.order;
  if (step <= 0) E(`${c.slug}: comes after ${before.slug} in the manifest, but before it in reading order`);
  if (before.next !== null && before.next !== c.slug) E(`${before.slug}: next is "${before.next}", but "${c.slug}" follows it`);
});

const hrefs = new Set();
const partOrder = new Set();
for (const c of manifest) {
  if (hrefs.has(c.href)) E(`duplicate href: ${c.href}`);
  hrefs.add(c.href);

  const k = `${c.part}/${c.order}`;
  if (partOrder.has(k)) E(`duplicate part/order ${k} (${c.slug})`);
  partOrder.add(k);

  const dir = PART_DIRS.get(c.part);
  if (!dir) {
    E(`${c.slug}: unknown part "${c.part}"`);
    continue;
  }

  const expectHref = `/${dir}/${c.slug}`;
  if (c.href !== expectHref) E(`${c.slug}: href "${c.href}" should be "${expectHref}"`);

  const expectPath = `${dir}/${String(c.order).padStart(2, "0")}-${c.slug}.mdx`;
  if (c.path !== expectPath) E(`${c.slug}: path "${c.path}" should be "${expectPath}"`);

  for (const p of c.prerequisites || []) {
    if (!bySlug.has(p)) E(`${c.slug}: prerequisite "${p}" not in manifest`);
  }
  if (c.next !== null && !bySlug.has(c.next)) {
    E(`${c.slug}: next "${c.next}" not in manifest`);
  }
}

// ── The counts README.md states ───────────────────────
const readme = fs.readFileSync(path.join(here, "..", "README.md"), "utf8");
const inPart = (part) => manifest.filter((c) => c.part === part).length;
const stated = [
  ["the badge", /badge\/chapters-(\d+)-/, manifest.length],
  ["the tracks heading", /^## The tracks \((\d+) chapters\)/m, manifest.length],
  ["the Part 1 row", /^\| \*\*Part 1:.*\*\*(\d+)\*\* \|$/m, inPart(1)],
  ["the Part 2 row", /^\| \*\*Part 2:.*\*\*(\d+)\*\* \|$/m, inPart(2)],
  ["the Part 3 row", /^\| \*\*Part 3:.*\*\*(\d+)\*\* \|$/m, inPart(3)],
  ["the Part 4 row", /^\| \*\*Part 4:.*\*\*(\d+)\*\* \|$/m, inPart(4)],
  ["the Redis row", /^\| \*\*Build Your Own Redis\*\*.*\*\*(\d+)\*\* \|$/m, inPart("redis")],
  ["the disputes row", /^\| \*\*Domain-Driven and Event-Driven Go\*\*.*\*\*(\d+)\*\* \|$/m, inPart("disputes")],
  ["the specialist row", /^\| \*\*Specialist tracks\*\*.*\*\*(\d+)\*\* \|$/m, inPart("appendix")],
];
for (const [where, pattern, count] of stated) {
  const found = readme.match(pattern)?.[1];
  if (found === undefined) E(`README.md: can't find ${where}`);
  else if (Number(found) !== count) E(`README.md: ${where} says ${found} chapters, the manifest has ${count}`);
}

// ── Authored content checks ───────────────────────────
const REQUIRED = [
  { re: /<HeroCard/, label: "HeroCard" },
  { re: /<UnderTheHood|Under the Hood/, label: "an Under-the-Hood section" },
  { re: /<(ExecTimeline|ConceptGrid|BeforeAfter|QuickCheck|ChapterTabs)/, label: "at least one visual component" },
  { re: /<Lab\b/, label: "a <Lab> capture-the-flag (Lab Mandate)" },
  { re: /<Scoreboard\b/, label: "a <Scoreboard> panel" },
  { re: /<Recap/, label: "Recap" },
];

let authored = 0;
for (const c of manifest) {
  const fp = path.join(contentDir, c.path);
  if (!fs.existsSync(fp)) {
    W(`pending (not authored): ${c.path}`);
    continue;
  }
  authored++;
  const raw = fs.readFileSync(fp, "utf8");
  let parsed;
  try {
    parsed = matter(raw);
  } catch (e) {
    E(`${c.path}: frontmatter parse error — ${e.message}`);
    continue;
  }
  const fm = parsed.data;
  const body = parsed.content;

  // part may be a number (1/2/3) or the string "appendix" — compare as strings.
  if (String(fm.part) !== String(c.part)) E(`${c.path}: frontmatter part ${fm.part} != manifest ${c.part}`);
  if (Number(fm.order) !== c.order) E(`${c.path}: frontmatter order ${fm.order} != manifest ${c.order}`);
  if (fm.type !== c.type) E(`${c.path}: frontmatter type "${fm.type}" != manifest "${c.type}"`);
  if (!fm.title) E(`${c.path}: frontmatter missing title`);
  if (fm.title && fm.title !== c.title) W(`${c.path}: frontmatter title differs from manifest`);

  for (const r of REQUIRED) if (!r.re.test(body)) W(`${c.path}: missing ${r.label}`);

  const solutions = (body.match(/<Solution/g) || []).length;
  if (solutions < 3) W(`${c.path}: ${solutions} <Solution> block(s) — expect 3–5 exercises`);

  // ChapterTabs navigates by resolving each label to a heading. A label that
  // matches nothing leaves an inert tab — it renders, highlights, and does
  // nothing when clicked, which is invisible until someone tries it. The
  // component falls back to a prefix match, so mirror that here.
  const tabsBlock = body.match(/<ChapterTabs[^>]*tabs=\{\[([\s\S]*?)\]\}/);
  if (tabsBlock) {
    const norm = (v) => v.toLowerCase().replace(/[^a-z0-9]+/g, " ").trim();
    const headings = [...body.matchAll(/^#{2,3} (.+)$/gm)].map((m) =>
      norm(m[1].replace(/[`*_]/g, ""))
    );
    const labels = [...tabsBlock[1].matchAll(/"([^"]+)"/g)].map((m) => m[1]);
    const dead = labels.filter((l) => {
      const want = norm(l);
      return !headings.some((h) => h === want || h.startsWith(want) || h.includes(want));
    });
    if (dead.length) {
      W(`${c.path}: ${dead.length} ChapterTabs label(s) match no heading — ${dead.join(", ")}`);
    }
  }

  // Structural checks on interactive animation/walkthrough MDX components:
  // undefined <Scene> cell IDs, overlong >7-step <ExecTimeline>s, and out-of-bounds <CodeWalk> line ranges.
  try {
    const ast = mdxProc.parse(body);
    walkAst(ast, (node) => {
      if (node.type !== "mdxJsxFlowElement" && node.type !== "mdxJsxTextElement") return;
      const line = node.position?.start?.line ?? "?";
      if (node.name === "Scene") {
        const rows = jsxProp(node, "rows");
        const cols = jsxProp(node, "cols");
        const baseCells = jsxProp(node, "cells") ?? [];
        const frames = jsxProp(node, "frames") ?? [];
        const defined = new Set();
        if (typeof rows === "number" && typeof cols === "number") {
          for (let i = 0; i < rows * cols; i++) {
            defined.add(`${String.fromCharCode(65 + Math.floor(i / cols))}${(i % cols) + 1}`);
          }
        } else if (Array.isArray(baseCells)) {
          for (const cell of baseCells) if (cell?.id) defined.add(cell.id);
        }
        const bad = new Set();
        if (Array.isArray(frames)) {
          for (const frame of frames) {
            for (const fc of frame?.cells ?? []) {
              if (fc?.id && !defined.has(fc.id)) bad.add(fc.id);
            }
          }
        }
        if (bad.size > 0) {
          E(`${c.path}:${line}: <Scene> references undefined cell id(s): ${[...bad].join(", ")}`);
        }
      } else if (node.name === "ExecTimeline") {
        const steps = jsxProp(node, "steps");
        if (Array.isArray(steps) && steps.length > 7) {
          E(`${c.path}:${line}: <ExecTimeline> has ${steps.length} steps (max 7)`);
        }
      } else if (node.name === "CodeWalk") {
        const codes = [];
        walkAst(node, (child) => {
          if (child.type === "code" && typeof child.value === "string") codes.push(child.value);
        });
        const totalLines = codes.reduce((sum, code) => sum + code.replace(/^\n+|\n+$/g, "").split("\n").length, 0);
        const steps = jsxProp(node, "steps") ?? [];
        if (Array.isArray(steps)) {
          for (const s of steps) {
            const nums = parseWalkLines(s?.lines);
            if (!nums.length) {
              E(`${c.path}:${line}: <CodeWalk> step has empty/invalid lines "${s?.lines}"`);
              continue;
            }
            const min = Math.min(...nums);
            const max = Math.max(...nums);
            if (min < 1 || max > totalLines) {
              E(`${c.path}:${line}: <CodeWalk> lines "${s?.lines}" out of bounds [1..${totalLines}]`);
            }
          }
        }
      }
    });
  } catch (err) {
    W(`${c.path}: AST inspection skipped (${err?.message || "parse error"})`);
  }
}

// ── Report ────────────────────────────────────────────
console.log(
  `\nValidated ${manifest.length} manifest entries — ${authored} authored, ${manifest.length - authored} pending.`
);
if (warns.length) {
  console.log(`\n⚠  ${warns.length} warning(s):`);
  for (const w of warns) console.log("   - " + w);
}
if (errors.length) {
  console.log(`\n✖  ${errors.length} error(s):`);
  for (const e of errors) console.log("   - " + e);
  console.log("");
  process.exit(1);
}
console.log("\n✓  Manifest and authored content are structurally valid.\n");
