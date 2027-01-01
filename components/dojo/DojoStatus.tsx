"use client";

import { usePathname, useRouter } from "next/navigation";
import { useEffect, useRef, useState } from "react";
import { Icon } from "@/components/ui/Icon";
import { ask } from "./api";
import { followDojo, openDojo, useDojo, type Now } from "./store";

const says = (n: Now): { text: string; tone: string } => ({
  ready: { text: "opening", tone: "" },
  checking: { text: "checking…", tone: "busy" },
  passed: { text: "solved", tone: "ok" },
  failed: { text: `${n.held} of ${n.total} checks pass`, tone: "bad" },
  build: { text: "Go can't build it yet", tone: "bad" },
  stuck: { text: "the program didn't stop", tone: "bad" },
  problem: { text: "something went wrong", tone: "bad" },
})[n.phase];

/** What dojo is doing, always in the same corner. A click shows the rest. */
export function DojoStatus() {
  const { dojo, now, list, done, open } = useDojo();
  const [shown, setShown] = useState(false);
  const box = useRef<HTMLDivElement | null>(null);
  const router = useRouter();
  const onDesk = usePathname() === "/dojo";
  useEffect(followDojo, []);
  useEffect(() => {
    if (!shown) return;
    const away = (e: PointerEvent) => { if (!box.current?.contains(e.target as Node)) setShown(false); };
    const esc = (e: KeyboardEvent) => { if (e.key === "Escape") { e.stopPropagation(); setShown(false); } };
    window.addEventListener("pointerdown", away);
    window.addEventListener("keydown", esc, true);
    return () => { window.removeEventListener("pointerdown", away); window.removeEventListener("keydown", esc, true); };
  }, [shown]);
  if (dojo === "unknown") return null;

  const all = list?.tracks.flatMap((t) => t.exercises) ?? [];
  const next = all.find((e) => e.id === list?.open && !e.done) ?? all.find((e) => !e.done);
  const on = dojo === "on";
  const state = now && on ? says(now) : null;
  return (
    <div className="dojo-now" ref={box}>
      <button type="button" className="status-item" aria-expanded={shown} onClick={() => setShown(!shown)} title="What is happening">
        <span className={`dot ${!on ? "dot-off" : state?.tone === "bad" ? "dot-bad" : state?.tone === "busy" ? "dot-busy" : "dot-ok"}`} />
        <span role="status">{!on ? "Dojo is off" : state ? <><strong>{now!.title}</strong> {state.text}</> : <>Dojo is on</>}</span>
        {on && !state && <span className="num">{done.size}/{all.length}</span>}
      </button>
      {shown && (
        <div className="menu dojo-menu" role="dialog" aria-label="What is happening">
          <h3>What is happening</h3>
          <dl>
            <dt>The book</dt><dd>{on ? <>Running on this computer, <code>{location.host}</code></> : "Open, but without the part that runs your code"}</dd>
            <dt>Dojo</dt><dd>{on ? `On. It runs your code with Go ${list?.go}` : <>Off. Open <strong>The Go Bible</strong> from your Applications, or type <code>pnpm run dev</code> in its folder</>}</dd>
            {on && <><dt>Exercise</dt><dd>{state ? <>{now!.title}: {state.text}</> : "None is open"}</dd></>}
            {on && now && <><dt>Your code</dt><dd><code>{now.file}</code> {now.saved ? "is saved" : "is being saved"}. The checks run when you stop typing, or when you save in {list?.editor || "another editor"}</dd></>}
            {on && <><dt>Your files</dt><dd><code>{list?.folder}</code></dd></>}
            {on && <><dt>Solved</dt><dd>{done.size} of {all.length}</dd></>}
          </dl>
          {on && !open && !onDesk && next && (
            <button type="button" className="btn btn-outline" data-dock-open onClick={() => { openDojo(next.id); setShown(false); }}>Go on with &ldquo;{next.title}&rdquo; <Icon name="arrow" size={14} /></button>
          )}
          {on && open && <button type="button" className="btn btn-outline" onClick={() => { setShown(false); router.push(`/dojo?x=${open.id}`); }}>Open it on a full page</button>}
          {on && list?.editor && (open || next) && <button type="button" className="btn btn-ghost" onClick={() => void ask("editor", { id: (open ?? next)!.id }).catch(() => {})}>Open in {list.editor}</button>}
        </div>
      )}
    </div>
  );
}
