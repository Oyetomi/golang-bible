"use client";

import { Icon } from "@/components/ui/Icon";
import { openDojo, useDojo } from "./store";

/** An exercise at the place in a chapter where you can solve it. Placed by lib/dojo-places.mjs. */
export function DojoCard({ id, title, note }: { id: string; title: string; note?: string }) {
  const { open, done } = useDojo();
  const solved = done.has(id);
  return (
    <aside className="dojo-card" data-dojo-card={id} data-note={note} data-open={open?.id === id || undefined} data-solved={solved || undefined}>
      <span className={solved ? "is-done" : ""}><Icon name={solved ? "check" : "code"} size={16} /></span>
      <div>
        <strong>{solved ? "Solved" : "Your turn"}: {title}</strong>
        <small>{open?.id === id ? "Open on the right." : "Write it here, next to the text."}</small>
      </div>
      <button type="button" className="btn btn-outline" title="The key D opens the nearest one" onClick={() => openDojo(id, note)}>{solved ? "Open again" : "Write it"}</button>
    </aside>
  );
}
