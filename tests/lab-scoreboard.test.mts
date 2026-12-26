import assert from "node:assert/strict";
import { test } from "node:test";
import { readFileSync, readdirSync, statSync } from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { courseElements, extractTasks, literalProp } from "../lib/course-facts.mjs";
import { BOUNTY_LAB_TITLES, RANGE_LAB_TITLES, progressKey, rangeLabChapter, taskSolved } from "../lib/progress-keys.mjs";
import * as bountyModule from "../lib/range/bounty";
import * as aclModule from "../lib/range/acl";
const { BOUNTY_FLAGS } = (bountyModule as { default?: typeof bountyModule }).default ?? bountyModule;
const { FLAGS } = (aclModule as { default?: typeof aclModule }).default ?? aclModule;

/* BountyLab / RangeLab / HackLab record straight into profile.solvedLabs as
   `<chapter>:<flag>` (the range labs use the chapter `Range: <title>`) and
   never went through progressKey. These tests pin the extractor's task ids to
   exactly those recorded prefixes, and pin the id→title maps so a title edit
   cannot silently orphan captures already stored in readers' profiles. */

const read = (rel: string) => readFileSync(new URL(`../${rel}`, import.meta.url), "utf8");
const compact = (s: string) => s.replace(/\s+/g, " ");

const contentDir = fileURLToPath(new URL("../content", import.meta.url));
function walk(dir: string): string[] {
  return readdirSync(dir).flatMap((name) => {
    const file = path.join(dir, name);
    return statSync(file).isDirectory() ? walk(file) : file.endsWith(".mdx") ? [file] : [];
  });
}

test("lab task ids are exactly the stored-key prefixes the components record", () => {
  const [bounty] = extractTasks("ch", '<BountyLab lab="race" />');
  assert.equal(bounty.kind, "lab");
  assert.equal(bounty.points, 50);
  assert.equal(bounty.label, BOUNTY_LAB_TITLES.race);
  assert.equal(bounty.id, rangeLabChapter(BOUNTY_LAB_TITLES.race));
  // recordLab(`Range: ${def.title}`, BOUNTY_FLAGS[lab]) stores chapter:flag
  assert.equal(taskSolved(bounty, { solvedLabs: [`${bounty.id}:${BOUNTY_FLAGS.race}`] }), true);
  assert.equal(taskSolved(bounty, { solvedLabs: [bounty.id] }), true); // recordLab without a flag
  assert.equal(taskSolved(bounty, { solvedLabs: [`Range: Something Else:${BOUNTY_FLAGS.race}`] }), false);

  const [range] = extractTasks("ch", '<RangeLab lab="bola" />');
  assert.equal(range.id, rangeLabChapter(RANGE_LAB_TITLES.bola));
  assert.equal(range.points, 50);
  assert.equal(taskSolved(range, { solvedLabs: [`${range.id}:${FLAGS.bola}`] }), true);

  const [hack] = extractTasks("ch", '<HackLab title="IDOR Lab" category="Server-Side" mode="idor" flag="GO{idor_no_ownership_check}" />');
  assert.equal(hack.id, "IDOR Lab");
  assert.equal(hack.label, "IDOR Lab");
  assert.equal(hack.points, 50);
  assert.equal(taskSolved(hack, { solvedLabs: ["IDOR Lab:GO{idor_no_ownership_check}"] }), true);

  // Existing task kinds keep their progressKey ids when labs sit in the same chapter.
  const mixed = extractTasks("ch", [
    '<QuickCheck question="Q?" options={["a", "b"]} answer={0} />',
    '<BountyLab lab="ssrf" />',
    '<Lab title="CLI" flag="FLAG{x}" />',
  ].join("\n"));
  assert.equal(mixed[0].id, progressKey("ch", "check", "Q?", ""));
  assert.equal(mixed[2].id, progressKey("ch", "lab", "CLI", ""));
});

test("lab title maps cover the component lab ids and are the only source of titles", () => {
  assert.deepEqual(Object.keys(BOUNTY_LAB_TITLES).sort(), Object.keys(BOUNTY_FLAGS).sort());
  assert.deepEqual(Object.keys(RANGE_LAB_TITLES).sort(), Object.keys(FLAGS).sort());
  // These strings are a persistence contract: profile.solvedLabs entries were
  // recorded as `Range: <title>:<flag>` / `<title>:<flag>`. Renaming a title
  // orphans flags readers already captured under the old one, so a deliberate
  // title change must update both the map and this pin in the same change.
  assert.deepEqual(BOUNTY_LAB_TITLES, {
    race: "TOCTOU Race Condition: Balance Overrun",
    ssrf: "SSRF to Cloud Metadata (IMDSv1)",
    cors: "Reflected Origin & Credential Theft",
    poison: "Web Cache Poisoning: Unkeyed Forwarded Host",
    smuggle: "HTTP Request Smuggling: CL.TE Pipeline Desync",
    oauth: "OAuth 2.1: Redirect URI Tampering & Code Exfiltration",
    clickjacking: "Clickjacking: Unframed Transfer Portal",
    csp: "Permissive CSP & Missing Security Headers",
  });
  assert.deepEqual(RANGE_LAB_TITLES, {
    bola: "One login, every account",
    list: "The list that lists everything",
    tenant: "Whose tenant is it?",
    window: "The permission change in flight",
  });
  for (const map of [BOUNTY_LAB_TITLES, RANGE_LAB_TITLES]) {
    const titles = Object.values(map);
    assert.equal(new Set(titles).size, titles.length, "titles must be unique — ids are the titles");
  }
  assert.equal(new Set([...Object.values(BOUNTY_LAB_TITLES), ...Object.values(RANGE_LAB_TITLES)]).size,
    Object.keys(BOUNTY_LAB_TITLES).length + Object.keys(RANGE_LAB_TITLES).length);

  const bounty = compact(read("components/course/BountyLab.tsx"));
  const range = compact(read("components/course/RangeLab.tsx"));
  const hack = compact(read("components/course/hacklab.tsx"));
  assert.match(bounty, /const title = BOUNTY_LAB_TITLES\[lab\]/);
  assert.match(bounty, /recordLab\(rangeLabChapter\(title\), BOUNTY_FLAGS\[lab\]\)/);
  assert.match(range, /const title = RANGE_LAB_TITLES\[lab\]/);
  assert.match(range, /recordLab\(rangeLabChapter\(title\), FLAGS\[lab\]\)/);
  assert.match(hack, /recordLab\(title, flag\)/);
  for (const title of Object.values(BOUNTY_LAB_TITLES)) {
    assert.equal(bounty.includes(title), false, `title must live in lib/progress-keys.mjs only: ${title}`);
  }
  for (const title of Object.values(RANGE_LAB_TITLES)) {
    assert.equal(range.includes(title), false, `title must live in lib/progress-keys.mjs only: ${title}`);
  }
});

test("every range and hack lab element in content yields one unique chapter task", () => {
  const taskIds = new Map<string, string[]>(); // file -> new-lab task ids

  for (const file of walk(contentDir).sort()) {
    const source = readFileSync(file, "utf8");
    // Only chapters that ship one of the new labs are in scope.
    if (!/<(BountyLab|RangeLab|HackLab)[\s/]/.test(source)) continue;
    const slug = path.relative(contentDir, file).split(path.sep).join("/");
    const tasks = extractTasks(slug, source);
    const labTasks = tasks.filter((t) => t.kind === "lab");

    const plainLabs = courseElements(source, ["Lab"]).length;
    const rangeLabs = courseElements(source, ["BountyLab", "RangeLab"]);
    const hackLabs = courseElements(source, ["HackLab"]);
    // no element may silently drop out of the task list
    assert.equal(labTasks.length, plainLabs + rangeLabs.length + hackLabs.length,
      `lab elements and lab tasks disagree in ${slug}`);

    const ids: string[] = [];
    for (const node of rangeLabs) {
      const isBounty = node.name === "BountyLab";
      const lab = literalProp(node, "lab");
      const titles: Record<string, string> = isBounty ? BOUNTY_LAB_TITLES : RANGE_LAB_TITLES;
      const flags: Record<string, string> = isBounty ? BOUNTY_FLAGS : FLAGS;
      assert.equal(typeof lab, "string", `${slug}: <${node.name}> needs a literal lab id`);
      const title = titles[lab as string];
      assert.equal(typeof title, "string", `${slug}: <${node.name} lab="${lab}"> has no title in the shared map`);
      const task = tasks.find((t) => t.id === rangeLabChapter(title));
      assert.ok(task, `${slug}: no task for ${rangeLabChapter(title)}`);
      assert.equal(taskSolved(task, { solvedLabs: [`${task.id}:${flags[lab as string]}`] }), true);
      ids.push(task.id);
    }
    for (const node of hackLabs) {
      const title = literalProp(node, "title");
      assert.equal(typeof title, "string", `${slug}: <HackLab> needs a literal title prop`);
      const task = tasks.find((t) => t.id === title);
      assert.ok(task, `${slug}: no task for HackLab title ${title}`);
      const flag = literalProp(node, "flag");
      assert.equal(taskSolved(task, { solvedLabs: [typeof flag === "string" ? `${title}:${flag}` : title as string] }), true);
      ids.push(task.id);
    }
    for (const id of ids) {
      assert.equal(labTasks.filter((t) => t.id === id).length, 1, `${slug}: duplicate task id ${id}`);
      for (const other of ids) {
        assert.equal(other.startsWith(id + ":"), false, `${slug}: ${id} would prefix-match ${other}`);
      }
    }
    taskIds.set(slug, ids);
  }

  // Every lab capture credits exactly one chapter's Scoreboard.
  const all = [...taskIds.values()].flat();
  assert.equal(new Set(all).size, all.length, "a lab id must be unique across chapters");

  // Anchors: a security chapter (BountyLab) and the range chapter (RangeLab).
  const cors = taskIds.get("appendix/29-cross-origin-resource-sharing.mdx") ?? [];
  assert.deepEqual(cors, [rangeLabChapter(BOUNTY_LAB_TITLES.cors)]);
  assert.deepEqual(taskIds.get("part-3/13-broken-access-control.mdx"),
    [RANGE_LAB_TITLES.bola, RANGE_LAB_TITLES.list, RANGE_LAB_TITLES.tenant, RANGE_LAB_TITLES.window].map(rangeLabChapter));
  const sec14 = taskIds.get("part-2/14-application-security-baseline.mdx") ?? [];
  assert.deepEqual(sec14, ["SQL Injection Lab", "Path Traversal Lab", "Reflected XSS Lab"]);
});
