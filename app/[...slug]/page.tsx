import { notFound } from "next/navigation";
import { MarkRead } from "@/components/nav/MarkRead";
import { chapters, chapterByHref } from "@/lib/manifest";
import { chapterExists, prepareChapters, renderChapter } from "@/lib/content";
import { ComingSoon } from "@/components/course/server";
import { ChapterPagination } from "@/components/nav/ChapterPagination";
import { ReaderBar } from "@/components/course/ReaderBar";
import { ChapterMeta } from "@/components/nav/ChapterMeta";
import { ChapterProgress } from "@/components/course/Progress";
import { OnThisPage } from "@/components/nav/OnThisPage";
import { ProseEnhancers } from "@/components/ProseEnhancers";
import { lessonFacts } from "@/lib/outline";

export const dynamicParams = true;

export async function generateStaticParams() {
  const params: { slug: string[] }[] = [];
  for (const c of chapters) {
    if (await chapterExists(c.path)) {
      params.push({ slug: c.href.replace(/^\//, "").split("/") });
    }
  }
  return params;
}

export async function generateMetadata({
  params,
}: {
  params: Promise<{ slug: string[] }>;
}) {
  const { slug } = await params;
  const href = "/" + slug.join("/");
  const ch = chapterByHref(href);
  if (!ch) return {};
  // The root layout applies a "%s — The Go Bible" template, so the bare
  // chapter title goes to `title`; the social cards get the full string
  // because no template is applied to them.
  const socialTitle = `${ch.title} — The Go Bible`;
  return {
    title: ch.title,
    description: ch.description,
    openGraph: {
      title: socialTitle,
      description: ch.description,
      type: "article",
      url: href,
      siteName: "The Go Bible",
    },
    twitter: {
      card: "summary_large_image",
      title: socialTitle,
      description: ch.description,
    },
  };
}

export default async function ChapterPage({
  params,
}: {
  params: Promise<{ slug: string[] }>;
}) {
  const { slug } = await params;
  const href = "/" + slug.join("/");
  const chapter = chapterByHref(href);
  if (!chapter) notFound();

  if (!(await chapterExists(chapter.path))) {
    return (
      <article className="prose">
        <ComingSoon title={chapter.title} />
      </article>
    );
  }

  const { content, stats, sourceHash } = await renderChapter(chapter.path);
  const currentIndex = chapters.findIndex((c) => c.href === chapter.href);
  const prev = currentIndex > 0 ? chapters[currentIndex - 1] : null;
  const next = currentIndex < chapters.length - 1 ? chapters[currentIndex + 1] : null;
  prepareChapters([next, prev].flatMap((c) => (c ? [c.path] : [])));

  return (
    <div className="reader">
    <article className="prose">
      <ReaderBar wordCount={stats.words} animCount={stats.anims} />
      <ChapterMeta chapter={chapter} sourceHash={sourceHash} />
      <ChapterProgress key={chapter.slug} slug={chapter.slug} tasks={lessonFacts()[chapter.slug].tasks}>
        {content}
      </ChapterProgress>
      <MarkRead slug={chapter.slug} />
      <ChapterPagination prev={prev} next={next} />
      <ProseEnhancers />
    </article>
    <OnThisPage />
    </div>
  );
}
