import { compileMDX } from "next-mdx-remote/rsc";
import fs from "node:fs/promises";
import path from "node:path";
import { createHash } from "node:crypto";
import type { ReactElement } from "react";
import remarkGfm from "remark-gfm";
import rehypeSlug from "rehype-slug";
import rehypePrettyCode from "rehype-pretty-code";
import { mdxComponents } from "@/mdx-components";
import frontmatter from "@/lib/frontmatter.mjs";
import { remarkLiteralDataKeys } from "@/lib/mdx-data-keys.mjs";
import { remarkKeepIndent } from "@/lib/mdx-keep-indent.mjs";
import { rehypeWholeCodes } from "@/lib/mdx-whole-codes.mjs";
import { rehypeDojoCards } from "@/lib/dojo-places.mjs";

export type Frontmatter = {
  title: string;
  part: number;
  order: number;
  type: "course" | "project";
  description?: string;
  prerequisites?: string[];
};

const CONTENT_DIR = path.join(process.cwd(), "content");

const prettyCodeOptions = {
  theme: "one-dark-pro",
  keepBackground: false,
};

export async function chapterExists(relPath: string): Promise<boolean> {
  try {
    await fs.access(path.join(CONTENT_DIR, relPath));
    return true;
  } catch {
    return false;
  }
}

/** Prose words a reader actually reads: JSX props, fenced code and MDX
 *  expressions are stripped, so the estimate reflects reading, not file size. */
export function proseStats(source: string) {
  const body = source
    .replace(/^---[\s\S]*?---/, "")           // frontmatter
    .replace(/```[\s\S]*?```/g, "")           // fenced code
    .replace(/<([A-Z][A-Za-z0-9]*)[^>]*\/>/g, "") // self-closing components incl. props
    .replace(/<\/?[A-Za-z][^>]*>/g, "")        // remaining tags and their props
    .replace(/\{[^{}]*\}/g, "");              // stray MDX expressions

  const words = body.split(/\s+/).filter((w) => /[A-Za-z0-9]/.test(w)).length;
  const anims = (
    source.match(/<(ExecTimeline|Scene|RuntimeStage|FundamentalsWorkbench|SliceWorkbench|ConcurrencyWorkbench|[A-Z][A-Za-z]*Anim|AlgoGrid|CodeWalk|HackLab|PredictLab)\b/g) ?? []
  ).length;
  return { words, anims };
}

type Rendered = { content: ReactElement; frontmatter: Frontmatter; stats: ReturnType<typeof proseStats>; sourceHash: string };

/* `pnpm dev` renders a page again on every click, and compiling a long chapter
   takes a third of a second. So it keeps the chapters it has compiled, for as
   long as their text stays the same. The published site compiles once, during
   the build, and needs none of this. */
const dev = process.env.NODE_ENV === "development";
const KEEP = 30;
const compiled = new Map<string, Promise<Rendered>>();

export async function renderChapter(relPath: string): Promise<Rendered> {
  const source = await fs.readFile(path.join(CONTENT_DIR, relPath), "utf8");
  const sourceHash = createHash("sha256").update(source).digest("hex");
  if (!dev) return compileChapter(source, sourceHash, relPath);

  const key = `${relPath}:${sourceHash}`;
  const known = compiled.get(key);
  if (known) return known;
  const fresh = compileChapter(source, sourceHash, relPath);
  compiled.set(key, fresh);
  fresh.catch(() => compiled.delete(key));
  if (compiled.size > KEEP) compiled.delete(compiled.keys().next().value!);
  return fresh;
}

/** In dev, compiles the chapters a reader is likely to open next. */
export function prepareChapters(relPaths: string[]) {
  if (!dev) return;
  setTimeout(async () => {
    for (const relPath of relPaths) await renderChapter(relPath).catch(() => {});
  }, 800);
}

async function compileChapter(source: string, sourceHash: string, relPath: string): Promise<Rendered> {
  const stats = proseStats(source);
  const parsed = frontmatter(source);
  const { content } = await compileMDX<Frontmatter>({
    source: parsed.content,
    // GoPlayground is an async server component; the MDXComponents type is
    // synchronous-only, so widen here. RSC renders async components fine.
    // eslint-disable-next-line @typescript-eslint/no-explicit-any
    components: mdxComponents as any,
    options: {
      parseFrontmatter: false,
      // Only manifest-selected, repository-owned chapters reach this compiler.
      // Authored animation arrays need expressions; never use this configuration
      // for submitted or remotely fetched MDX. Keep the additional JS filter.
      blockJS: false,
      blockDangerousJS: true,
      mdxOptions: {
        remarkPlugins: [remarkGfm, remarkKeepIndent, remarkLiteralDataKeys],
        // eslint-disable-next-line @typescript-eslint/no-explicit-any
        rehypePlugins: [rehypeSlug, [rehypeDojoCards, { path: relPath }], [rehypePrettyCode, prettyCodeOptions], rehypeWholeCodes] as any,
      },
    },
  });
  return { content, frontmatter: parsed.data as Frontmatter, stats, sourceHash };
}
