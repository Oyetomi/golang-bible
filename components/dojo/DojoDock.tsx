"use client";

import dynamic from "next/dynamic";
import { usePathname } from "next/navigation";
import { useEffect, useLayoutEffect, useRef } from "react";
import { isTyping } from "@/lib/use-profile";
import { closeDojo, openDojo, useDojo } from "./store";

const Beside = dynamic(() => import("./Workbench").then((m) => m.Beside), { ssr: false, loading: () => <div className="wb-wait" role="status">Opening your exercise…</div> });

const cards = () => [...document.querySelectorAll<HTMLElement>("[data-dojo-card]")];

/** The exercise beside the chapter. D opens the one nearest to where you're
    reading and closes it again; the text stays where it was. */
export function DojoDock() {
  const { open } = useDojo();
  const pathname = usePathname();
  const line = useRef<{ el: Element; top: number } | null>(null); // the text at the top of the window
  const g = useRef(0); // G, then D goes to the page /dojo

  // Remember what you're reading before the column gets narrower or wider.
  const mark = () => {
    const top = 72;
    const el = [...document.querySelectorAll(".prose > *, .prose [id], .prose p, .prose li")].find((x) => {
      const box = x.getBoundingClientRect();
      return box.height > 0 && box.bottom > top;
    });
    line.current = el ? { el, top: el.getBoundingClientRect().top } : null;
  };
  // Runs before every click on a card and before the keys below.
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.metaKey || e.ctrlKey || e.altKey || isTyping(e) || document.querySelector("dialog[open], [role=dialog]")) return;
      if (e.key === "Escape" && document.documentElement.dataset.dock !== undefined) { mark(); closeDojo(); }
      if (e.key.toLowerCase() === "g") g.current = Date.now();
      if (e.key.toLowerCase() !== "d" || Date.now() - g.current < 1200) return;
      const all = cards();
      if (document.documentElement.dataset.dock !== undefined) { mark(); closeDojo(); return; }
      const seen = all.filter((c) => { const b = c.getBoundingClientRect(); return b.bottom > 0 && b.top < innerHeight; });
      const near = seen.find((c) => !c.hasAttribute("data-solved")) ?? seen[0] ?? all.filter((c) => c.getBoundingClientRect().top < 0).at(-1) ?? all[0];
      if (near) { mark(); openDojo(near.dataset.dojoCard!, near.dataset.note); }
    };
    const onPointer = (e: Event) => { if ((e.target as Element).closest?.("[data-dojo-card] button, [data-dock-close], [data-dock-open]")) mark(); };
    window.addEventListener("keydown", onKey);
    window.addEventListener("click", onPointer, true);
    return () => { window.removeEventListener("keydown", onKey); window.removeEventListener("click", onPointer, true); };
  }, []);

  const shown = open !== null;
  useLayoutEffect(() => {
    if (shown) document.documentElement.dataset.dock = "";
    else delete document.documentElement.dataset.dock;
    const at = line.current;
    if (at?.el.isConnected) window.scrollBy({ top: at.el.getBoundingClientRect().top - at.top, behavior: "instant" });
    line.current = null;
  }, [shown]);

  useEffect(() => closeDojo, [pathname]); // another page, another exercise
  if (!open) return null;
  return <aside className="dock" aria-label="Exercise"><Beside key={open.id} id={open.id} note={open.note} /></aside>;
}
