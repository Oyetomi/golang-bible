"use client";

import { useCallback, useEffect, useState } from "react";
import { usePathname, useRouter } from "next/navigation";
import { chapterByHref } from "@/lib/manifest";
import {
  getRibbon,
  setRibbon,
  armScrollRestore,
  consumeScrollRestore,
  type RibbonMark,
} from "@/lib/reading";
import { playClick, playSuccess } from "@/lib/sound";
import { Icon } from "@/components/ui/Icon";

export function BookmarkButton() {
  const pathname = usePathname();
  const router = useRouter();
  const [bookmark, setBookmark] = useState<RibbonMark | null>(null);
  const [toast, setToast] = useState<string | null>(null);

  const chapter = chapterByHref(pathname);
  const onChapter = !!chapter;

  // Sync state
  useEffect(() => {
    setBookmark(getRibbon());
    const sync = () => setBookmark(getRibbon());
    window.addEventListener("gb:ribbon", sync);
    window.addEventListener("storage", sync);
    return () => {
      window.removeEventListener("gb:ribbon", sync);
      window.removeEventListener("storage", sync);
    };
  }, []);

  // Restore scroll on arrival
  useEffect(() => {
    if (!onChapter) return;
    const r = consumeScrollRestore(pathname);
    if (!r) return;
    let tries = 0;
    const settle = () => {
      const max = document.documentElement.scrollHeight - window.innerHeight;
      const target = r.y <= max ? r.y : Math.round(r.pct * max);
      window.scrollTo({ top: target, behavior: "auto" });
      if (tries++ < 6) setTimeout(settle, 120);
    };
    const t = setTimeout(settle, 60);
    return () => clearTimeout(t);
  }, [pathname, onChapter]);

  const handleBookmark = useCallback(() => {
    if (!chapter) return;
    playSuccess();
    const max = Math.max(1, document.documentElement.scrollHeight - window.innerHeight);
    const y = window.scrollY;
    setRibbon({
      href: pathname,
      title: chapter.title,
      part: String(chapter.part),
      scrollY: y,
      pct: y / max,
      ts: Date.now(),
    });
    setToast(`Bookmark saved at ${Math.round((y / max) * 100)}%`);
    setTimeout(() => setToast(null), 2400);
  }, [chapter, pathname]);

  const handleJumpToBookmark = useCallback(() => {
    if (!bookmark) return;
    playClick();
    if (bookmark.href === pathname) {
      window.scrollTo({ top: bookmark.scrollY, behavior: "smooth" });
      setToast("Back at your bookmark");
      setTimeout(() => setToast(null), 2000);
    } else {
      armScrollRestore(bookmark.href, bookmark.scrollY, bookmark.pct);
      router.push(bookmark.href);
    }
  }, [bookmark, pathname, router]);

  const handleRemove = useCallback((e: React.MouseEvent) => {
    e.stopPropagation();
    playClick();
    setRibbon(null);
    setToast("Bookmark removed");
    setTimeout(() => setToast(null), 2000);
  }, []);

  if (!onChapter) return null;

  const isHere = bookmark?.href === pathname;

  return (
    <div className="bookmark">
      {isHere ? (
        <div className="btn-pair">
          <button type="button" className="btn btn-outline is-on" onClick={handleBookmark} title="Move the bookmark to where you are now">
            <Icon name="bookmark" size={14} fill />
            Bookmarked
          </button>
          <button type="button" className="btn btn-outline btn-icon" onClick={handleRemove} title="Remove the bookmark" aria-label="Remove the bookmark">
            <Icon name="close" size={12} />
          </button>
        </div>
      ) : bookmark ? (
        <button type="button" className="btn btn-outline" onClick={handleJumpToBookmark} title={`Go back to where you stopped in "${bookmark.title}"`}>
          <Icon name="bookmark" size={14} />
          <span className="bookmark-title">Back to {bookmark.title}</span>
        </button>
      ) : (
        <button type="button" className="btn btn-outline" onClick={handleBookmark} title="Save your place in this chapter">
          <Icon name="bookmark" size={14} />
          Bookmark
        </button>
      )}
      <span role="status">{toast && <span className="bookmark-toast">{toast}</span>}</span>
    </div>
  );
}
