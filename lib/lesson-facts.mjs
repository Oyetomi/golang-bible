import { chapterCache } from "./chapter-cache.mjs";
import { extractTasks } from "./course-facts.mjs";

/** @typedef {import("@/components/course/Progress").CourseTask} CourseTask */
/** @typedef {{ minutes: number, checks: string[], labs: string[], tasks: CourseTask[] }} LessonFacts */

const cache = /** @type {ReturnType<typeof chapterCache<LessonFacts>>} */ (
  chapterCache("lesson-facts", ["lib/lesson-facts.mjs", "lib/course-facts.mjs", "lib/progress-keys.mjs", "lib/frontmatter.mjs"])
);

/** A chapter's reading time and everything a reader can solve in it. @param {string} slug @param {string} source */
export function chapterFacts(slug, source) {
  return cache.get(slug, source, () => {
    const prose = source.replace(/```[\s\S]*?```/g, " ").replace(/<[^>]+>/g, " ");
    const tasks = /** @type {CourseTask[]} */ (extractTasks(slug, source));
    return {
      minutes: Math.max(3, Math.round(prose.split(/\s+/).filter(Boolean).length / 180)),
      checks: tasks.filter((t) => t.kind === "check").map((t) => t.id),
      labs: tasks.filter((t) => t.kind === "lab").map((t) => t.id),
      tasks,
    };
  });
}

export const saveChapterFacts = cache.save;
