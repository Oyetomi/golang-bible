"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { chapterByHref, chapters, partShort } from "@/lib/manifest";
import { BookmarkButton } from "@/components/nav/BookmarkButton";
import { ReadingProgress } from "@/components/nav/ReadingProgress";
import { Icon } from "@/components/ui/Icon";

const PAGES: Record<string, string> = { "/": "Home", "/dojo": "Dojo", "/practice": "Practice", "/glossary": "Glossary" };

/* Where you are on the left, what you can do here on the right. A chapter puts
   its own tools into #topbar-tools (components/course/ReaderBar.tsx). */
export function Topbar({ collapsed, onToggle }: { collapsed: boolean; onToggle: () => void }) {
  const pathname = usePathname();
  const chapter = chapterByHref(pathname);
  const at = chapter ? chapters.indexOf(chapter) : -1;
  const prev = at > 0 ? chapters[at - 1] : null;
  const next = at >= 0 ? chapters[at + 1] ?? null : null;

  return (
    <header className="topbar">
      <button type="button" className="btn btn-ghost btn-icon" onClick={onToggle} aria-label={collapsed ? "Open sidebar" : "Close sidebar"} title={`${collapsed ? "Open" : "Close"} sidebar (⌘\\)`}>
        <Icon name="sidebar" />
      </button>
      {chapter ? (
        <nav className="crumbs" aria-label="Breadcrumb">
          <Link href={`/?part=${chapter.part}#course`}>{partShort(chapter.part)}</Link>
          <span aria-hidden="true">/</span>
          <span className="crumbs-here" title={chapter.title}>{chapter.title}</span>
        </nav>
      ) : (
        <span className="crumbs crumbs-here">{PAGES[pathname] ?? "The Go Bible"}</span>
      )}
      <div className="topbar-actions">
        <div id="topbar-tools" />
        <BookmarkButton />
        {chapter && (
          <div className="btn-pair">
            {prev && (
              <Link className="btn btn-outline btn-icon" href={prev.href} prefetch={false} aria-label={`Previous chapter: ${prev.title}`} title={`Previous: ${prev.title} ( [ )`}>
                <Icon name="left" size={14} />
              </Link>
            )}
            {next && (
              <Link className="btn btn-outline btn-icon" href={next.href} prefetch={false} aria-label={`Next chapter: ${next.title}`} title={`Next: ${next.title} ( ] )`}>
                <Icon name="chevron" size={14} />
              </Link>
            )}
          </div>
        )}
      </div>
      {chapter && <ReadingProgress />}
    </header>
  );
}
