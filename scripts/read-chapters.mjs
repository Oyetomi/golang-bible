// Reads every chapter once before the site starts, so that no page has to wait
// for it. Only chapters that changed since the last time are parsed again.
import { existsSync, readFileSync } from "node:fs";
import { join } from "node:path";
import { buildGlossary } from "../lib/glossary.mjs";
import { chapterFacts, saveChapterFacts } from "../lib/lesson-facts.mjs";

const chapters = JSON.parse(readFileSync("content/_manifest.json", "utf8"));
for (const { slug, path } of chapters) {
  const file = join("content", path);
  if (existsSync(file)) chapterFacts(slug, readFileSync(file, "utf8"));
}
saveChapterFacts();
buildGlossary(chapters);
