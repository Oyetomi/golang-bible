import data from "@/content/_manifest.json";

export type Part = 1 | 2 | 3 | 4 | "redis" | "disputes" | "appendix";

export type Chapter = {
  slug: string;
  title: string;
  part: Part;
  order: number;
  type: "course" | "project";
  description: string;
  prerequisites: string[];
  next: string | null;
  path: string;
  href: string;
  heavy?: boolean;
  // Tracks group lessons into numbered modules ("Building the Store"), and
  // mark practice lessons: a workshop builds something, a sidequest is an
  // optional challenge.
  module?: string;
  kind?: "lesson" | "workshop" | "sidequest";
};

const specialistModule = (order: number) => order <= 12 ? "Algorithms and interviews"
  : order <= 18 ? "Go correctness and common mistakes"
  : order <= 36 ? "Security engineering and practice ranges"
  : order <= 38 ? "Backend case studies" : "Advanced systems and platforms";
export const chapters = (data as Chapter[]).map((chapter) => chapter.part === "appendix"
  ? { ...chapter, module: specialistModule(chapter.order) } : chapter);

// Two project tracks, each placed where its reader is ready for it. Redis comes
// straight after Part 1: it needs only Part 1, practises its material as one
// project, and Part 4 builds on the server it produces. Disputes comes after
// Part 3, because it grows one service out of that part's money and events.
export const PART_ORDER: Part[] = [1, "redis", 2, 3, "disputes", 4, "appendix"];

export const PART_TITLES: Record<string, string> = {
  "1": "The Language",
  "2": "Becoming a Badass Go Engineer",
  "3": "Fintech in Go",
  "4": "Infrastructure",
  redis: "Build Your Own Redis",
  disputes: "Domain-Driven and Event-Driven Go",
  appendix: "Specialist Tracks",
};

export const PART_SUBTITLES: Record<string, string> = {
  "1": "Zero to Backend",
  "2": "Production-grade engineering",
  "3": "The domain capstone",
  "4": "From process to platform",
  redis: "The project track after Part 1: one server, grown lesson by lesson until the real redis-cli talks to it",
  disputes: "The project track after Part 3: one card-disputes service, grown from its first request to an event-driven system",
  appendix: "Choose a track: interviews, security, backend case studies or advanced systems",
};

export function partLabel(part: Part): string {
  if (part === "appendix") return "Appendix";
  return typeof part === "number" ? `Part ${part}` : "Project Track";
}

/** The name that fits a narrow place: a folder in the sidebar, a tab, a crumb. */
export function partShort(part: Part): string {
  return part === "redis" ? "Redis" : part === "disputes" ? "Disputes" : part === "appendix" ? "Appendix" : `Part ${part}`;
}

/** The folder in content/, which is also the first part of the URL. */
export function partDir(part: Part): string {
  if (part === "appendix") return "appendix";
  return typeof part === "number" ? `part-${part}` : `track-${part}`;
}

export function chapterByHref(href: string): Chapter | undefined {
  return chapters.find((c) => c.href === href);
}

export function chapterBySlug(slug: string): Chapter | undefined {
  return chapters.find((c) => c.slug === slug);
}

export function partGroups() {
  return PART_ORDER.map((p) => ({
    part: p,
    label: partLabel(p),
    title: PART_TITLES[String(p)],
    subtitle: PART_SUBTITLES[String(p)],
    chapters: chapters
      .filter((c) => c.part === p)
      .sort((a, b) => a.order - b.order),
  }));
}
