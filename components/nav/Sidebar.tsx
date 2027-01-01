"use client";

import { useEffect, useRef, useState } from "react";
import Link, { useLinkStatus } from "next/link";
import { usePathname } from "next/navigation";
import { chapterByHref, partGroups, partShort, type Part } from "@/lib/manifest";
import { openSearch } from "@/lib/search";
import { useProfile } from "@/lib/use-profile";
import { Icon, type IconName } from "@/components/ui/Icon";

/** A small spinner on the clicked link while a long chapter is on its way. */
function LinkPending() {
  const { pending } = useLinkStatus();
  return pending ? <span className="sidebar-pending" role="status" aria-label="Loading chapter" /> : null;
}

const GROUPS = partGroups();
const PLACES: { href: string; label: string; icon: IconName }[] = [
  { href: "/", label: "Home", icon: "home" },
  { href: "/dojo", label: "Dojo", icon: "code" },
  { href: "/practice", label: "Practice", icon: "practice" },
  { href: "/glossary", label: "Glossary", icon: "glossary" },
];

/* The places, then the course as folders. Only the part you're reading is
   open, so the list stays short enough to scan. */
export function Sidebar() {
  const pathname = usePathname();
  const here = chapterByHref(pathname)?.part;
  const [open, setOpen] = useState<Set<Part>>(() => new Set(here ? [here] : []));
  const completed = new Set(useProfile().completedChapters);
  const list = useRef<HTMLDivElement | null>(null);

  useEffect(() => {
    if (here) setOpen((o) => (o.has(here) ? o : new Set([...o, here])));
  }, [here]);

  // Keep the chapter you're reading in view, without an animated jump.
  useEffect(() => {
    const box = list.current;
    const active = box?.querySelector<HTMLElement>(".nav-item.active");
    if (box && active) box.scrollTop = active.offsetTop - box.clientHeight / 2;
  }, [pathname]);

  const toggle = (part: Part) =>
    setOpen((o) => {
      const next = new Set(o);
      if (!next.delete(part)) next.add(part);
      return next;
    });

  return (
    <aside className="sidebar">
      <Link href="/" className="sidebar-brand">
        {/* eslint-disable-next-line @next/next/no-img-element */}
        <img className="mark-day" src="/mark.svg" width={22} height={22} alt="" />
        <img className="mark-night" src="/mark-dark.svg" width={22} height={22} alt="" />
        <span>The Go Bible</span>
      </Link>

      <button className="sidebar-search" onClick={() => openSearch()} type="button">
        <Icon name="search" size={14} />
        <span>Search</span>
        <kbd className="kbd">⌘</kbd>
        <kbd className="kbd">K</kbd>
      </button>

      <nav className="sidebar-places" aria-label="Main">
        {PLACES.map((p) => (
          // No prefetch: the glossary holds every definition in the book.
          <Link key={p.href} href={p.href} prefetch={p.href === "/glossary" ? false : undefined} className={`nav-item ${pathname === p.href ? "active" : ""}`}>
            <Icon name={p.icon} />
            <span>{p.label}</span>
          </Link>
        ))}
        <button type="button" className="nav-item" onClick={() => window.dispatchEvent(new CustomEvent("gb:open-stickers"))}>
          <Icon name="sticker" />
          <span>Sticker book</span>
        </button>
      </nav>

      <p className="sidebar-label">The course</p>
      <div className="sidebar-parts" ref={list}>
        {GROUPS.map((g) => {
          const isOpen = open.has(g.part);
          const done = g.chapters.filter((c) => completed.has(c.slug)).length;
          return (
            <div key={g.part}>
              <button type="button" className={`nav-item nav-part ${here === g.part ? "is-here" : ""}`} aria-expanded={isOpen} onClick={() => toggle(g.part)} title={g.title}>
                <Icon name="chevron" size={12} />
                <span>
                  {partShort(g.part)} <em>{g.title}</em>
                </span>
                <span className="nav-count">{done ? `${done}/${g.chapters.length}` : g.chapters.length}</span>
              </button>
              {isOpen && (
                <div className="nav-chapters">
                  {g.chapters.map((c) => {
                    const isDone = completed.has(c.slug);
                    return (
                      <Link
                        key={c.slug}
                        href={c.href}
                        prefetch={false}
                        title={c.title}
                        className={`nav-item ${pathname === c.href ? "active" : ""} ${isDone ? "is-done" : ""}`}
                      >
                        <span className="nav-num">{isDone ? <Icon name="check" size={12} /> : c.order}</span>
                        <span>{c.title}</span>
                        <LinkPending />
                      </Link>
                    );
                  })}
                </div>
              )}
            </div>
          );
        })}
      </div>
    </aside>
  );
}
