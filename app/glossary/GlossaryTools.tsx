"use client";

import { useEffect, useRef, useState } from "react";
import { findRows, type Row } from "@/lib/glossary-filter";
import { openSearch } from "@/lib/search";

const ALPHABET = [..."ABCDEFGHIJKLMNOPQRSTUVWXYZ"];

type Shown = { count: number; by: "name" | "text"; letters: Set<string> };

/* The search box and the letter row. The entries are already on the page as
   HTML, so typing only hides and shows them. Without JavaScript the box is
   hidden, and the letters are ordinary links. */
export function GlossaryTools({ letters }: { letters: string[] }) {
  const [query, setQuery] = useState("");
  const [shown, setShown] = useState<Shown | null>(null); // null: every entry
  const entries = useRef<{ nodes: HTMLElement[]; rows: Row[] } | null>(null);
  const input = useRef<HTMLInputElement>(null);
  const bar = useRef<HTMLElement>(null);

  // The bar sticks right under the site's header, whose height changes with the
  // screen and with the reader's level.
  useEffect(() => {
    const main = document.querySelector("main");
    if (!main) return;
    const watch = new ResizeObserver(() => {
      const header = main.querySelector<HTMLElement>(".topbar");
      if (header) bar.current?.closest<HTMLElement>(".gls")?.style.setProperty("--gls-top", `${header.offsetHeight}px`);
    });
    watch.observe(main);
    return () => watch.disconnect();
  }, []);

  useEffect(() => {
    if (!entries.current) {
      if (!query.trim()) return;
      const nodes = [...document.querySelectorAll<HTMLElement>("#glossary-list .gls-entry")];
      entries.current = {
        nodes,
        rows: nodes.map((node) => ({ name: node.querySelector("dt")?.textContent ?? "", text: node.textContent ?? "" })),
      };
    }
    const { nodes, rows } = entries.current;
    const found = findRows(rows, query);
    const visible = new Set(found?.rows);
    nodes.forEach((node, i) => { node.hidden = found !== null && !visible.has(i); });
    const withEntries = new Set<string>();
    document.querySelectorAll<HTMLElement>("#glossary-list .gls-letter").forEach((section) => {
      section.hidden = !section.querySelector(".gls-entry:not([hidden])");
      if (!section.hidden) withEntries.add(section.querySelector("h2")?.textContent ?? "");
    });
    setShown(found && { count: found.rows.length, by: found.by, letters: withEntries });
    // From far down the page, the first result would be out of sight above.
    const top = (document.getElementById("glossary-list")?.getBoundingClientRect().top ?? 0) - (bar.current?.getBoundingClientRect().bottom ?? 0);
    if (top < 0) window.scrollBy({ top, behavior: "instant" });
  }, [query]);

  const clear = () => {
    setQuery("");
    input.current?.focus();
  };

  const word = query.trim();
  const status = !shown ? ""
    : shown.count === 0 ? `Nothing found for “${word}”.`
    : shown.by === "name" ? `${shown.count} ${shown.count === 1 ? "term matches" : "terms match"} “${word}”.`
    : `No term is called “${word}”. ${shown.count} ${shown.count === 1 ? "definition mentions" : "definitions mention"} it.`;

  return (
    <>
      <noscript><style>{".gls-find { display: none; }"}</style></noscript>
      <div className="gls-tools">
        <form className="gls-find" role="search" onSubmit={(event) => event.preventDefault()}>
          <label htmlFor="glossary-search">Find a term</label>
          <input
            ref={input}
            id="glossary-search"
            type="search"
            autoComplete="off"
            spellCheck={false}
            placeholder="mutex, TTL, idempotency…"
            aria-describedby="glossary-status"
            value={query}
            onChange={(event) => setQuery(event.target.value)}
            onKeyDown={(event) => { if (event.key === "Escape") clear(); }}
          />
          <p id="glossary-status" role="status">{status}</p>
        </form>
        <nav className="gls-letters" aria-label="Jump to a letter" ref={bar}>
          {[...ALPHABET, ...letters.filter((letter) => !ALPHABET.includes(letter))].map((letter) =>
            (shown ? shown.letters : new Set(letters)).has(letter)
              ? <a key={letter} href={`#letter-${letter.toLowerCase()}`}>{letter}</a>
              : <span key={letter} aria-hidden="true">{letter}</span>)}
        </nav>
      </div>
      {shown?.count === 0 && (
        <div className="gls-empty">
          <p><strong>The glossary doesn&apos;t have “{word}”.</strong></p>
          <p>Check the spelling or try a shorter word. The book may still explain it somewhere.</p>
          <div className="practice-controls">
            <button type="button" onClick={clear}>Show every term</button>
            <button type="button" onClick={openSearch}>Search the whole book</button>
          </div>
        </div>
      )}
    </>
  );
}
