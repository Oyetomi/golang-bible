"use client";

import { useEffect, useRef } from "react";
import { useRouter, usePathname } from "next/navigation";
import { chapterByHref, chapters } from "@/lib/manifest";
import { isTyping } from "@/lib/use-profile";
import { Icon } from "@/components/ui/Icon";

const KEYS: { group: string; list: [string[], string][] }[] = [
  {
    group: "Anywhere",
    list: [
      [["⌘", "K"], "Search the book"],
      [["⌘", "\\"], "Open or close the sidebar"],
      [["S"], "Open the scratchpad"],
      [["B"], "Open the sticker book"],
      [["?"], "Show these shortcuts"],
    ],
  },
  {
    group: "In a chapter",
    list: [
      [["["], "Previous chapter"],
      [["]"], "Next chapter"],
      [["D"], "Open or close the nearest exercise"],
      [["Z"], "Focus mode"],
      [["⌘", "↵"], "Run the code you're in"],
    ],
  },
  { group: "Go to", list: [[["G", "H"], "Home"], [["G", "D"], "Dojo"], [["G", "P"], "Practice"], [["G", "G"], "Glossary"]] },
];
const PLACES: Record<string, string> = { h: "/", d: "/dojo", p: "/practice", g: "/glossary" };

/** G then a letter opens a page; [ and ] turn the chapter; ? opens the list. */
function useKeys(open: () => void) {
  const router = useRouter();
  const pathname = usePathname();
  useEffect(() => {
    let since = 0;
    const onKey = (e: KeyboardEvent) => {
      if (e.metaKey || e.ctrlKey || e.altKey || isTyping(e) || document.querySelector("dialog[open], [role=dialog]")) return;
      const waiting = Date.now() - since < 1200;
      since = 0;
      const place = PLACES[e.key.toLowerCase()];
      if (waiting && place) return router.push(place);
      if (e.key.toLowerCase() === "g") since = Date.now();
      else if (e.key === "?") open();
      else if (e.key === "[" || e.key === "]") {
        const at = chapters.findIndex((c) => c === chapterByHref(pathname));
        const to = at < 0 ? undefined : chapters[at + (e.key === "]" ? 1 : -1)];
        if (to) router.push(to.href);
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [router, pathname, open]);
}

export function Shortcuts() {
  const box = useRef<HTMLDialogElement | null>(null);
  const open = useRef(() => box.current?.showModal()).current;
  useKeys(open);
  return (
    <>
      <button type="button" className="status-item" onClick={open}>
        <Icon name="keyboard" size={14} />
        Shortcuts <kbd className="kbd">?</kbd>
      </button>
      <dialog ref={box} className="sheet" aria-label="Keyboard shortcuts" onClick={(e) => e.target === box.current && box.current?.close()}>
        <div className="sheet-body">
          <header>
            <h2>Keyboard shortcuts</h2>
            <button type="button" className="btn btn-ghost btn-icon" onClick={() => box.current?.close()} aria-label="Close">
              <Icon name="close" size={14} />
            </button>
          </header>
          <div className="sheet-cols">
            {KEYS.map((g) => (
              <section key={g.group}>
                <h3>{g.group}</h3>
                <ul>
                  {g.list.map(([keys, label]) => (
                    <li key={label}>
                      {label}
                      <span>{keys.map((k, i) => <kbd className="kbd" key={i}>{k}</kbd>)}</span>
                    </li>
                  ))}
                </ul>
              </section>
            ))}
          </div>
        </div>
      </dialog>
    </>
  );
}
