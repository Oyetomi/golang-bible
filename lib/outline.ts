import fs from "node:fs";
import path from "node:path";
import { chapters } from "@/lib/manifest";
import { chapterFacts, saveChapterFacts, type LessonFacts } from "@/lib/lesson-facts.mjs";

export type { LessonFacts };
let cache: Record<string, LessonFacts> | null = null;
const files = new Map<string, { signature: string; facts: LessonFacts }>();

export function lessonFacts(): Record<string, LessonFacts> {
  if (cache && process.env.NODE_ENV === "production") return cache;
  const facts: Record<string, LessonFacts> = {};
  const legacyCounts = new Map<string, number>();
  for (const chapter of chapters) {
    const file = path.join(process.cwd(), "content", chapter.path);
    let signature: string;
    try { const stat = fs.statSync(file); signature = `${stat.mtimeMs}:${stat.size}`; }
    catch { facts[chapter.slug] = { minutes: 0, checks: [], labs: [], tasks: [] }; continue; }
    let entry = files.get(file);
    if (entry?.signature !== signature) {
      const source = fs.readFileSync(file, "utf8");
      entry = { signature, facts: chapterFacts(chapter.slug, source) };
      files.set(file, entry);
    }
    const tasks = entry.facts.tasks.map((task) => ({ ...task, legacyKey: task.label }));
    for (const task of tasks) legacyCounts.set(task.label, (legacyCounts.get(task.label) ?? 0) + 1);
    facts[chapter.slug] = { ...entry.facts, tasks };
  }
  saveChapterFacts();
  // Never migrate an ambiguous legacy answer into several unrelated checks.
  for (const fact of Object.values(facts)) for (const task of fact.tasks) {
    if (legacyCounts.get(task.label) !== 1) delete task.legacyKey;
  }
  cache = facts;
  return facts;
}
