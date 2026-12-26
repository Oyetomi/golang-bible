"use client";

import { useEffect, useState } from "react";
import { usePathname } from "next/navigation";

type Entry = { id: string; text: string; sub: boolean };

/** The sections a reader can see now. Chapters hide some behind tabs. */
function readSections(): Entry[] {
  return [...document.querySelectorAll<HTMLElement>(".prose h2[id], .prose h3[id]")]
    .filter((h) => h.offsetParent !== null)
    .map((h) => ({ id: h.id, text: (h.textContent ?? "").trim(), sub: h.tagName === "H3" }));
}

export function OnThisPage() {
  const pathname = usePathname();
  const [entries, setEntries] = useState<Entry[]>([]);
  const [here, setHere] = useState("");

  useEffect(() => {
    let frame = 0;
    const mark = () => {
      frame = 0;
      const all = readSections();
      setEntries((old) => (old.length === all.length && old.every((e, i) => e.id === all[i].id) ? old : all));
      const passed = all.filter((e) => (document.getElementById(e.id)?.getBoundingClientRect().top ?? 1e9) < 140);
      setHere(passed[passed.length - 1]?.id ?? all[0]?.id ?? "");
    };
    const soon = () => {
      if (!frame) frame = requestAnimationFrame(mark);
    };
    // A tab shows its sections only after the click has been handled.
    const later = () => window.setTimeout(soon, 60);
    soon();
    window.addEventListener("scroll", soon, { passive: true });
    window.addEventListener("click", later);
    return () => {
      cancelAnimationFrame(frame);
      window.removeEventListener("scroll", soon);
      window.removeEventListener("click", later);
    };
  }, [pathname]);

  // Subsections show only under the section you're in.
  const at = entries.findIndex((e) => e.id === here);
  let top = at;
  while (top > 0 && entries[top].sub) top--;
  const shown = entries.filter((e, i) => {
    if (!e.sub) return true;
    let own = i;
    while (own > 0 && entries[own].sub) own--;
    return own === top;
  });

  return (
    <aside className="toc" aria-label="On this page">
      {shown.length > 1 && (
        <>
          <p>On this page</p>
          <ul>
            {shown.map((e) => (
              <li key={e.id} className={e.sub ? "is-sub" : ""}>
                <a href={`#${e.id}`} className={e.id === here ? "active" : ""}>
                  {e.text}
                </a>
              </li>
            ))}
          </ul>
        </>
      )}
    </aside>
  );
}
