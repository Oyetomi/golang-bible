"use client";

import { useId, useLayoutEffect, useRef, type CSSProperties, type ReactNode } from "react";
import { AnimShell, useStepper } from "./anim";
import { Gopher, type GopherRole } from "./Gopher";
import "./anim-domain.css";

/* ════════════════════════════════════════════════════════════════════
   Animations for the domain-driven and event-driven chapters. All are
   set in Meridian, a payments company that handles card disputes.

   Every frame is a complete picture of the stage, never a change from
   the one before, so stepping backwards and jumping with the dots always
   lands on the right state. Movement is worked out afterwards: `useGlide`
   compares where each marked element was with where it is now.

   Each component runs with no props. Its default script and ids are
   checked by tests/anim-domain.test.mts, which also checks the claims:
   a refused save never succeeds without a reload, a replay sends
   nothing, order holds within a partition, and so on.
   ════════════════════════════════════════════════════════════════════ */

export type DomainBeat = "problem" | "solution" | "neutral";
type FrameBase = { note: string; beat?: DomainBeat };

/* ── shared: movement ─────────────────────────────────────────────── */

const GLIDE = { duration: 520, easing: "cubic-bezier(.3,.8,.3,1)" };

/** Move every `data-glide` element from its last position to its new one.
 *  A new element fades in, starting from `data-from` (another element's
 *  glide id) when that is given. Does nothing under reduced motion. */
function useGlide(step: number) {
  const root = useRef<HTMLDivElement>(null);
  const last = useRef<Map<string, { x: number; y: number }> | null>(null);
  const running = useRef<Animation[]>([]);
  useLayoutEffect(() => {
    const el = root.current;
    if (!el) return;
    running.current.forEach((a) => a.cancel());
    running.current = [];
    const base = el.getBoundingClientRect();
    /* the reader's A-/A+ buttons zoom the column; rectangles come back zoomed */
    const zoom = (el as { currentCSSZoom?: number }).currentCSSZoom || 1;
    const items = [...el.querySelectorAll<HTMLElement>("[data-glide]")].filter((n) => n.offsetParent !== null);
    const now = new Map<string, { x: number; y: number }>();
    for (const n of items) {
      const r = n.getBoundingClientRect();
      now.set(n.dataset.glide!, { x: (r.left - base.left) / zoom, y: (r.top - base.top) / zoom });
    }
    const before = last.current;
    last.current = now;
    if (!before || window.matchMedia("(prefers-reduced-motion: reduce)").matches) return;
    for (const n of items) {
      const to = now.get(n.dataset.glide!)!;
      const known = before.get(n.dataset.glide!);
      const from = known ?? before.get(n.dataset.from ?? "") ?? now.get(n.dataset.from ?? "");
      const dx = from ? from.x - to.x : 0;
      const dy = from ? from.y - to.y : 0;
      if (known && Math.abs(dx) < 1 && Math.abs(dy) < 1) continue;
      running.current.push(
        n.animate(
          [
            { translate: `${dx}px ${dy}px`, opacity: known ? 1 : 0, scale: known || from ? "1" : ".9" },
            { translate: "0 0", opacity: 1, scale: "1" },
          ],
          GLIDE,
        ),
      );
    }
  }, [step]);
  return root;
}

/* ── shared: the stepped stage ────────────────────────────────────── */

function Stage<F extends FrameBase>({
  title,
  kicker,
  frames,
  ms,
  caption,
  children,
}: {
  title: string;
  kicker: string;
  frames: F[];
  ms: number;
  caption?: string;
  children: (f: F) => ReactNode;
}) {
  const st = useStepper(frames.length, ms);
  const f = frames[st.cur] ?? frames[0];
  const ref = useGlide(st.cur);
  return (
    <AnimShell
      title={title}
      kicker={kicker}
      note={<span aria-live={st.playing ? "off" : "polite"}>{f.note}</span>}
      beat={f.beat ?? "neutral"}
      cur={st.cur}
      total={frames.length}
      playing={st.playing}
      speed={st.speed}
      onSpeed={st.cycleSpeed}
      onReset={st.reset}
      onStep={st.step}
      onToggle={st.toggle}
      onGo={st.go}
      caption={caption}
    >
      <div className="dm" ref={ref}>
        {children(f)}
      </div>
    </AnimShell>
  );
}

/** A sign on a card, with the words for it for screen readers. */
function Mark({ sign, says }: { sign: string; says: string }) {
  return (
    <span className="dm-mark">
      <span aria-hidden="true">{sign}</span>
      <span className="dm-sr">, {says}</span>
    </span>
  );
}

const cx = (...parts: (string | false | null | undefined)[]) => parts.filter(Boolean).join(" ");

/* ── shared: boxes joined by arrows ───────────────────────────────── */

type Spot = {
  id: string;
  /** centre of the box, in percent of the map's width and height */
  x: number;
  y: number;
  /** centre on a phone; leave it out to turn the wide map on its side */
  narrow?: [number, number];
};
type Size = { hw: number; hh: number };
type Line = { id: string; from: string; to: string; cls?: string; plain?: boolean };

const onPhone = (s: Spot): [number, number] => s.narrow ?? [s.y, s.x];
const spotStyle = (s: Spot) => {
  const [nx, ny] = onPhone(s);
  return { "--x": `${s.x}%`, "--y": `${s.y}%`, "--nx": `${nx}%`, "--ny": `${ny}%` } as CSSProperties;
};

/** The part of the line between two boxes that isn't hidden behind them. */
function clip(a: [number, number], b: [number, number], s: Size) {
  const dx = b[0] - a[0];
  const dy = b[1] - a[1];
  const t = Math.min(dx ? s.hw / Math.abs(dx) : 1, dy ? s.hh / Math.abs(dy) : 1, 0.48);
  const on = (k: number): [number, number] => [a[0] + dx * k, a[1] + dy * k];
  return { at: (k: number) => on(t + (1 - 2 * t) * k) };
}

/** One SVG for the wide map and one for the phone map; CSS shows one. */
function MapLines({ spots, lines, wide, narrow }: { spots: Spot[]; lines: Line[]; wide: Size; narrow: Size }) {
  const id = useId();
  const byId = new Map(spots.map((s) => [s.id, s]));
  return (
    <>
      {(["wide", "narrow"] as const).map((v) => (
        <svg key={v} className={`dm-lines dm-only-${v}`} width="100%" height="100%" aria-hidden="true">
          <defs>
            <marker id={`${id}${v}`} viewBox="0 0 10 10" refX="9" refY="5" markerWidth="9" markerHeight="9" markerUnits="userSpaceOnUse" orient="auto">
              <path d="M0 0 L10 5 L0 10 z" fill="context-stroke" />
            </marker>
          </defs>
          {lines.map((l) => {
            const a = byId.get(l.from);
            const b = byId.get(l.to);
            if (!a || !b || a === b) return null;
            const pt = v === "wide" ? (s: Spot): [number, number] => [s.x, s.y] : onPhone;
            const c = clip(pt(a), pt(b), v === "wide" ? wide : narrow);
            const [x1, y1] = c.at(0);
            const [x2, y2] = c.at(1);
            return (
              <line
                key={l.id}
                className={cx("dm-line", l.cls)}
                x1={`${x1}%`}
                y1={`${y1}%`}
                x2={`${x2}%`}
                y2={`${y2}%`}
                markerEnd={l.plain ? undefined : `url(#${id}${v})`}
              />
            );
          })}
        </svg>
      ))}
    </>
  );
}

/** A point part-way along a line, for labels, as a Spot of its own. */
function along(spots: Spot[], from: string, to: string, k: number, wide: Size, narrow: Size): Spot | null {
  const a = spots.find((s) => s.id === from);
  const b = spots.find((s) => s.id === to);
  if (!a || !b) return null;
  const [x, y] = clip([a.x, a.y], [b.x, b.y], wide).at(k);
  return { id: `${from}>${to}`, x, y, narrow: clip(onPhone(a), onPhone(b), narrow).at(k) };
}

/* ════════════════════════════════════════════════════════════════════
   EventStormAnim — a wall of sticky notes. Notes appear in no order,
   slide into time order, then gather into areas. Each note prints its
   kind, so its colour is never the only clue.
   ════════════════════════════════════════════════════════════════════ */
export type StormKind = "event" | "command" | "person" | "rule" | "system" | "question";

export type StormNote = {
  id: string;
  kind: StormKind;
  text: string;
  /** its place in time: 1 is first. Notes in one slot belong together. */
  slot: number;
  /** the area it ends up in; leave it out for a note nobody has placed */
  area?: string;
};

export type StormArea = { id: string; label: string };

export type StormFrame = FrameBase & {
  /** loose: no order yet. time: sorted by slot. areas: grouped. */
  layout: "loose" | "time" | "areas";
  /** ids of the notes on the wall */
  show: string[];
  hot?: string[];
};

const STORM_KIND: Record<StormKind, string> = {
  event: "event",
  command: "command",
  person: "person",
  rule: "policy",
  system: "outside system",
  question: "open question",
};
const STORM_CAUSES: StormKind[] = ["person", "system", "rule", "command"];

export const DEFAULT_STORM_AREAS: StormArea[] = [
  { id: "disputes", label: "Disputes" },
  { id: "ledger", label: "Ledger" },
  { id: "notify", label: "Notifications" },
];

export const DEFAULT_STORM_NOTES: StormNote[] = [
  { id: "opened", kind: "event", text: "Dispute opened", slot: 1, area: "disputes" },
  { id: "held", kind: "event", text: "Money held", slot: 2, area: "ledger" },
  { id: "told", kind: "event", text: "Merchant told", slot: 3, area: "notify" },
  { id: "evidence", kind: "event", text: "Evidence submitted", slot: 4, area: "disputes" },
  { id: "decided", kind: "event", text: "Dispute decided", slot: 5, area: "disputes" },
  { id: "settled", kind: "event", text: "Money settled", slot: 6, area: "ledger" },
  { id: "c-open", kind: "command", text: "Open dispute", slot: 1, area: "disputes" },
  { id: "c-submit", kind: "command", text: "Submit evidence", slot: 4, area: "disputes" },
  { id: "merchant", kind: "person", text: "Merchant", slot: 4, area: "disputes" },
  { id: "network", kind: "system", text: "Card network", slot: 1, area: "disputes" },
  { id: "r-hold", kind: "rule", text: "When a dispute opens, hold the money", slot: 2, area: "ledger" },
  { id: "r-due", kind: "rule", text: "Evidence is due in 7 days", slot: 4, area: "disputes" },
  { id: "q-case", kind: "question", text: "Is a “case” a dispute?", slot: 1, area: "disputes" },
  { id: "q-fee", kind: "question", text: "Who pays the dispute fee?", slot: 6 },
];

const STORM_EVENTS = ["opened", "held", "told", "evidence", "decided", "settled"];
const STORM_ASKED = [...STORM_EVENTS, "c-open", "c-submit", "merchant"];
const STORM_RULED = [...STORM_ASKED, "network", "r-hold", "r-due"];
const STORM_ALL = [...STORM_RULED, "q-case", "q-fee"];

export const DEFAULT_STORM_FRAMES: StormFrame[] = [
  {
    layout: "loose",
    show: STORM_EVENTS,
    note: "Everyone writes down things that happened, in the past tense, one per note. Nobody sorts them yet.",
  },
  {
    layout: "time",
    show: STORM_EVENTS,
    note: "The notes move into time order. Arguing about what comes first is where people find out they disagree.",
  },
  {
    layout: "time",
    show: STORM_ASKED,
    hot: ["c-open", "c-submit", "merchant"],
    note: "Now ask what caused each event. A command is a request to do something, and a person can be the one asking. A command can be refused. An event can't, because it already happened.",
  },
  {
    layout: "time",
    show: STORM_RULED,
    hot: ["network", "r-hold", "r-due"],
    note: "Not every cause is a person. The card network is an outside system Meridian doesn't control. A policy says what must follow an event without anyone asking.",
  },
  {
    layout: "time",
    show: STORM_ALL,
    hot: ["q-case", "q-fee"],
    beat: "problem",
    note: "Two questions nobody in the room can answer. They go on the wall as they are. Guessing now would put the guess in the code.",
  },
  {
    layout: "areas",
    show: STORM_ALL,
    beat: "solution",
    note: "Notes that share words and change together gather into areas. Each area is a candidate for its own model and its own package.",
  },
  {
    layout: "areas",
    show: STORM_ALL,
    hot: ["opened", "r-hold", "q-fee"],
    note: "“Dispute opened” happens in Disputes, but the policy that reacts to it lives in Ledger. That event has to cross a border, so it needs a clear contract. The fee question still belongs to nobody.",
  },
];

/* a fixed shuffle, so the first frame is out of order but always the same */
const stormMix = (id: string) => [...id].reduce((h, c) => (h * 131 + c.charCodeAt(0)) % 1009, 7);

export function EventStormAnim({
  title = "Event storming: from loose notes to areas",
  notes = DEFAULT_STORM_NOTES,
  areas = DEFAULT_STORM_AREAS,
  frames = DEFAULT_STORM_FRAMES,
  caption = "Simplified: a real wall has hundreds of notes, and the sorting and grouping take hours of talk. These areas are a first guess, not a final design.",
}: {
  title?: string;
  notes?: StormNote[];
  areas?: StormArea[];
  frames?: StormFrame[];
  caption?: string;
}) {
  const card = (n: StormNote, hot: boolean, style?: CSSProperties) => (
    <span key={n.id} data-glide={n.id} className={cx("dm-note", `dm-k-${n.kind}`, hot && "hot")} style={style}>
      <span className="dm-note-kind">{STORM_KIND[n.kind]}</span>
      <span className="dm-note-text">{n.text}</span>
    </span>
  );
  const wall = (f: StormFrame) => {
    const shown = notes.filter((n) => f.show.includes(n.id));
    const hot = (n: StormNote) => !!f.hot?.includes(n.id);
    if (f.layout === "loose") {
      const mixed = [...shown].sort((a, b) => stormMix(a.id) - stormMix(b.id));
      return (
        <div className="dm-wall">
          {mixed.map((n) => {
            const m = stormMix(n.id);
            return card(n, hot(n), { rotate: `${(m % 9) - 4}deg`, marginTop: m % 26 });
          })}
        </div>
      );
    }
    if (f.layout === "areas") {
      const groups = [...areas.map((a) => ({ ...a, none: false })), { id: "", label: "No area yet", none: true }]
        .map((a) => ({
          ...a,
          notes: shown.filter((n) => (a.none ? !areas.some((x) => x.id === n.area) : n.area === a.id)).sort((x, y) => x.slot - y.slot),
        }))
        .filter((a) => a.notes.length);
      return (
        <div className="dm-areas">
          {groups.map((a) => (
            <div key={a.id} className={cx("dm-area", a.none && "none")} style={{ flexGrow: Math.ceil(a.notes.length / 2) }}>
              <span className="dm-area-name">{a.label}</span>
              <div className="dm-area-notes">{a.notes.map((n) => card(n, hot(n)))}</div>
            </div>
          ))}
        </div>
      );
    }
    /* time order: causes stack above their event, questions below it */
    const slots = [...new Set(notes.map((n) => n.slot))].sort((a, b) => a - b);
    const pick = (slot: number, kinds: StormKind[]) =>
      shown.filter((n) => n.slot === slot && kinds.includes(n.kind)).sort((a, b) => kinds.indexOf(a.kind) - kinds.indexOf(b.kind));
    return (
      <div className="dm-time">
        <div className="dm-slots" style={{ "--cols": slots.length } as CSSProperties}>
          {slots.map((slot, i) => (
            <div key={slot} className="dm-slot">
              <span className="dm-slot-n">{i + 1}</span>
              <div className="dm-stack causes">{pick(slot, STORM_CAUSES).map((n) => card(n, hot(n)))}</div>
              <div className="dm-stack">{pick(slot, ["event"]).map((n) => card(n, hot(n)))}</div>
              <div className="dm-stack">{pick(slot, ["question"]).map((n) => card(n, hot(n)))}</div>
            </div>
          ))}
        </div>
        <span className="dm-time-axis">time</span>
      </div>
    );
  };
  return (
    <Stage title={title} kicker="event storming" frames={frames} ms={3200} caption={caption}>
      {(f) => <div className="dm-storm">{wall(f)}</div>}
    </Stage>
  );
}

/* ════════════════════════════════════════════════════════════════════
   ContextMapAnim — named areas and who sets the terms between them. The
   arrow runs from upstream (U) to downstream (D). A translation layer
   belongs to the downstream side, and the message panel shows the same
   message in different words before and after it.
   ════════════════════════════════════════════════════════════════════ */
export type ContextArea = Spot & { label: string; sub?: string; outside?: boolean };

export type ContextLink = {
  id: string;
  /** the upstream area: it sets the terms */
  from: string;
  /** the downstream area: it lives with them */
  to: string;
  /** direct: downstream uses upstream's words. translated: downstream has
   *  a translation layer. shared: both own a small common part. */
  kind: "direct" | "translated" | "shared";
  /** for a shared link, what is shared */
  label?: string;
};

export type ContextMessage = {
  /** an area id, or a translated link's id for "inside the layer" */
  at: string;
  /** the message's name as it reads there */
  name: string;
  /** its fields as they read there */
  words: [field: string, value: string][];
  /** inside the layer: what each field said before, one per field */
  was?: string[];
};

export type ContextFrame = FrameBase & {
  /** ids of the links drawn in this frame; areas are always drawn */
  links: string[];
  /** translated links drawn without their layer, to show what goes wrong */
  noLayer?: string[];
  hot?: string[];
  bad?: string[];
  message?: ContextMessage;
};

export const DEFAULT_CONTEXT_AREAS: ContextArea[] = [
  { id: "network", label: "Card network", sub: "outside Meridian", outside: true, x: 13, y: 27, narrow: [50, 10] },
  { id: "disputes", label: "Disputes", sub: "claims with a deadline", x: 62, y: 27, narrow: [50, 50] },
  { id: "ledger", label: "Ledger", sub: "who is owed what", x: 38, y: 82, narrow: [25, 91] },
  { id: "notify", label: "Notifications", sub: "emails and texts", x: 86, y: 82, narrow: [75, 91] },
];

export const DEFAULT_CONTEXT_LINKS: ContextLink[] = [
  { id: "net-disp", from: "network", to: "disputes", kind: "translated" },
  { id: "disp-ledger", from: "disputes", to: "ledger", kind: "shared", label: "Money" },
  { id: "disp-notify", from: "disputes", to: "notify", kind: "direct" },
];

const NETWORK_WORDS: ContextMessage["words"] = [
  ["case_ref", "88-1042"],
  ["rsn_cd", "31"],
  ["txn_amt", "000004250"],
  ["ccy", "840"],
];
const DISPUTE_WORDS: ContextMessage["words"] = [
  ["NetworkCase", "88-1042"],
  ["Reason", "goods not received"],
  ["Amount", "42.50 USD"],
];

export const DEFAULT_CONTEXT_FRAMES: ContextFrame[] = [
  {
    links: [],
    note: "Four areas. Each has its own words, and a word is only guaranteed to mean one thing inside its own area.",
  },
  {
    links: ["net-disp"],
    noLayer: ["net-disp"],
    hot: ["network", "net-disp"],
    note: "The arrow runs from the area that sets the terms (U, upstream) to the one that lives with them (D, downstream). Meridian can't ask the card network to rename a field.",
  },
  {
    links: ["net-disp"],
    noLayer: ["net-disp"],
    hot: ["network"],
    message: { at: "network", name: "chargeback.filed", words: NETWORK_WORDS },
    note: "The network sends a message in its own words. Reason 31 and currency 840 mean something there.",
  },
  {
    links: ["net-disp"],
    noLayer: ["net-disp"],
    bad: ["disputes"],
    beat: "problem",
    message: { at: "disputes", name: "chargeback.filed", words: NETWORK_WORDS },
    note: "With nothing in between, those words spread through Disputes. Every function there has to know what rsn_cd 31 means, and breaks when the network changes it.",
  },
  {
    links: ["net-disp"],
    hot: ["net-disp"],
    message: {
      at: "net-disp",
      name: "chargeback.filed → DisputeOpened",
      words: DISPUTE_WORDS,
      was: ["case_ref 88-1042", "rsn_cd 31", "txn_amt 000004250, ccy 840"],
    },
    note: "A translation layer at the edge of Disputes turns the network's message into Meridian's words. It is the only code that knows both languages, and the Disputes team owns it.",
  },
  {
    links: ["net-disp"],
    hot: ["disputes"],
    beat: "solution",
    message: { at: "disputes", name: "DisputeOpened", words: DISPUTE_WORDS },
    note: "Inside Disputes the message uses Disputes' words. If the network renames a field, one file changes.",
  },
  {
    links: ["net-disp", "disp-ledger"],
    hot: ["disputes", "ledger", "disp-ledger"],
    note: "Disputes and Ledger share one small package, Money. This is a shared kernel: neither team changes it alone, so keep it small.",
  },
  {
    links: ["net-disp", "disp-ledger", "disp-notify"],
    hot: ["notify", "disp-notify"],
    message: { at: "notify", name: "DisputeOpened", words: DISPUTE_WORDS },
    note: "Toward Notifications, Disputes is the upstream side: it sets the terms and Notifications uses its words as they are. Upstream describes one relationship, not an area.",
  },
];

const CTX_WIDE: Size = { hw: 12.5, hh: 13 };
const CTX_NARROW: Size = { hw: 24, hh: 8.5 };

export function ContextMapAnim({
  title = "A context map, and a message that changes its words",
  areas = DEFAULT_CONTEXT_AREAS,
  links = DEFAULT_CONTEXT_LINKS,
  frames = DEFAULT_CONTEXT_FRAMES,
  caption = "Field names and codes are made up. Arrows show who sets the terms, which is often, but not always, the way messages travel.",
}: {
  title?: string;
  areas?: ContextArea[];
  links?: ContextLink[];
  frames?: ContextFrame[];
  caption?: string;
}) {
  const mid = (l: ContextLink, k: number) => along(areas, l.from, l.to, k, CTX_WIDE, CTX_NARROW);
  return (
    <Stage title={title} kicker="context map" frames={frames} ms={3200} caption={caption}>
      {(f) => {
        const drawn = links.filter((l) => f.links.includes(l.id));
        const layered = (l: ContextLink) => l.kind === "translated" && !f.noLayer?.includes(l.id);
        const m = f.message;
        const area = m && areas.find((a) => a.id === m.at);
        const link = m && links.find((l) => l.id === m.at);
        /* the envelope sits on a box's top edge, or above the layer */
        const seat = area ?? (link && mid(link, 0.47));
        return (
          <div className="dm-ctx">
            <div className="dm-map dm-ctx-map">
              <MapLines
                spots={areas}
                wide={CTX_WIDE}
                narrow={CTX_NARROW}
                lines={drawn.map((l) => ({
                  id: l.id,
                  from: l.from,
                  to: l.to,
                  plain: l.kind === "shared",
                  cls: cx(l.kind === "shared" && "shared", f.hot?.includes(l.id) && "hot"),
                }))}
              />
              {areas.map((a) => (
                <div
                  key={a.id}
                  className={cx("dm-box", a.outside && "outside", f.hot?.includes(a.id) && "hot", f.bad?.includes(a.id) && "bad")}
                  style={spotStyle(a)}
                >
                  <b>{a.label}</b>
                  {a.sub && <span>{a.sub}</span>}
                </div>
              ))}
              {drawn.map((l) => {
                if (l.kind === "shared") {
                  const c = mid(l, 0.5);
                  return (
                    c && (
                      <span key={l.id} className={cx("dm-tag dm-shared", f.hot?.includes(l.id) && "hot")} style={spotStyle(c)}>
                        shared kernel{l.label && `: ${l.label}`}
                      </span>
                    )
                  );
                }
                const u = mid(l, 0.1);
                const d = mid(l, 0.87);
                const c = mid(l, 0.47);
                return (
                  <span key={l.id} className="dm-contents">
                    {u && <abbr className="dm-end" title="upstream" style={spotStyle(u)}>U</abbr>}
                    {layered(l) && c && (
                      <span className={cx("dm-tag dm-layer", f.hot?.includes(l.id) && "hot")} style={spotStyle(c)}>
                        translation layer
                      </span>
                    )}
                    {d && <abbr className="dm-end" title="downstream" style={spotStyle(d)}>D</abbr>}
                  </span>
                );
              })}
              {m && seat && (
                <span className={cx("dm-env", area ? "on-box" : "on-layer")} style={spotStyle(seat)} aria-hidden="true">
                  <svg width="26" height="19" viewBox="0 0 26 19">
                    <rect x="1" y="1" width="24" height="17" rx="2.5" />
                    <path d="M2 3 L13 11 L24 3" />
                  </svg>
                </span>
              )}
            </div>
            <div className="dm-msg">
              {m ? (
                <>
                  <span className="dm-k">
                    message, as read in {area ? area.label : "the translation layer"}
                  </span>
                  <b className="dm-msg-name">{m.name}</b>
                  <div className={cx("dm-words", m.was && "both")}>
                    {m.words.map(([k, v], i) => (
                      <span key={k} className="dm-word">
                        {m.was && <span className="dm-was">{m.was[i]} →</span>}
                        <span>
                          <i>{k}</i> {v}
                        </span>
                      </span>
                    ))}
                  </div>
                </>
              ) : (
                <span className="dm-k">no message in this step</span>
              )}
            </div>
            <span className="dm-legend">
              <b>U</b> upstream, sets the terms <b>D</b> downstream, lives with them
            </span>
          </div>
        );
      }}
    </Stage>
  );
}

/* ════════════════════════════════════════════════════════════════════
   AggregateAnim — one consistency boundary, two writers. Both load the
   same version; the first save wins and moves the version on; the second
   is refused because its version is old, so it loads again, decides
   again and saves. A boundary drawn too wide refuses changes that have
   nothing to do with each other.
   ════════════════════════════════════════════════════════════════════ */
export type AggregateBoundary = {
  id: string;
  label: string;
  version: number;
  parts: { id: string; label: string; value: string }[];
};

export type AggregateWriter = { id: string; name: string; role?: GopherRole; look?: "pink" };

export type AggregateWriterState = {
  id: string;
  /** what it is trying to do; leave it out once it has finished */
  wants?: string;
  /** loaded and reloaded: holds a fresh copy. saved: its save changed the
   *  stored version. refused: its save changed nothing. */
  state: "idle" | "loaded" | "saved" | "refused" | "reloaded";
  /** the boundary it works on */
  target: string;
  /** the version its copy came from */
  copy?: number;
  /** what the copy says */
  copyText?: string;
};

export type AggregateFrame = FrameBase & {
  boundaries: AggregateBoundary[];
  writers: AggregateWriterState[];
  /** part ids that just changed */
  hot?: string[];
};

export const DEFAULT_AGGREGATE_WRITERS: AggregateWriter[] = [
  { id: "ana", name: "Ana", role: "reader" },
  { id: "ben", name: "Ben", role: "scribe", look: "pink" },
];

const d17 = (version: number, credited: string): AggregateBoundary => ({
  id: "d17",
  label: "Dispute D-17",
  version,
  parts: [
    { id: "disputed", label: "disputed", value: "$100" },
    { id: "credited", label: "credited", value: credited },
  ],
});
const merchant = (version: number, a: string, b: string): AggregateBoundary => ({
  id: "m4",
  label: "Merchant M-4, all its disputes",
  version,
  parts: [
    { id: "m-d17", label: "D-17 handled by", value: a },
    { id: "m-d18", label: "D-18 handled by", value: b },
  ],
});
const own = (id: string, label: string, version: number, who: string): AggregateBoundary => ({
  id,
  label,
  version,
  parts: [{ id: `${id}-by`, label: "handled by", value: who }],
});

export const DEFAULT_AGGREGATE_FRAMES: AggregateFrame[] = [
  {
    boundaries: [d17(7, "$0")],
    writers: [
      { id: "ana", wants: "credit $60", state: "loaded", target: "d17", copy: 7, copyText: "credited $0" },
      { id: "ben", wants: "credit $30", state: "loaded", target: "d17", copy: 7, copyText: "credited $0" },
    ],
    note: "Ana and Ben both open dispute D-17 at version 7, and each works on a copy. The boundary protects one rule: credits never add up to more than the disputed $100.",
  },
  {
    boundaries: [d17(8, "$60")],
    hot: ["credited"],
    writers: [
      { id: "ana", wants: "credit $60", state: "saved", target: "d17", copy: 7, copyText: "credited $0" },
      { id: "ben", wants: "credit $30", state: "loaded", target: "d17", copy: 7, copyText: "credited $0" },
    ],
    note: "Ana saves first. Her save says “only if the version is still 7”. It is, so the change goes in and the version becomes 8.",
  },
  {
    boundaries: [d17(8, "$60")],
    writers: [
      { id: "ana", state: "idle", target: "d17" },
      { id: "ben", wants: "credit $30", state: "refused", target: "d17", copy: 7, copyText: "credited $0" },
    ],
    beat: "problem",
    note: "Ben's copy still says $0, so his save would write $30 and wipe out Ana's $60. His save also says “only if 7”. The version is 8, so nothing changes and he is refused.",
  },
  {
    boundaries: [d17(8, "$60")],
    writers: [
      { id: "ana", state: "idle", target: "d17" },
      { id: "ben", wants: "credit $30", state: "reloaded", target: "d17", copy: 8, copyText: "credited $60" },
    ],
    note: "Ben loads the dispute again before he does anything else. Sending his old change with a newer version number would wipe out the $60 after all.",
  },
  {
    boundaries: [d17(9, "$90")],
    hot: ["credited"],
    writers: [
      { id: "ana", state: "idle", target: "d17" },
      { id: "ben", wants: "credit $30", state: "saved", target: "d17", copy: 8, copyText: "credited $60" },
    ],
    beat: "solution",
    note: "He checks the rule again with fresh numbers: 60 + 30 = 90, still within 100. He saves “only if 8”, and it works. Both credits count.",
  },
  {
    boundaries: [merchant(31, "nobody", "nobody")],
    writers: [
      { id: "ana", wants: "take D-17", state: "loaded", target: "m4", copy: 31, copyText: "whole merchant" },
      { id: "ben", wants: "take D-18", state: "loaded", target: "m4", copy: 31, copyText: "whole merchant" },
    ],
    note: "Now draw the boundary round the whole merchant instead. Ana and Ben want different disputes, but both must load, and save, the same big thing.",
  },
  {
    boundaries: [merchant(32, "Ana", "nobody")],
    hot: ["m-d17"],
    writers: [
      { id: "ana", wants: "take D-17", state: "saved", target: "m4", copy: 31, copyText: "whole merchant" },
      { id: "ben", wants: "take D-18", state: "loaded", target: "m4", copy: 31, copyText: "whole merchant" },
    ],
    note: "Ana takes D-17. There's one version number for everything, so the whole merchant moves to version 32.",
  },
  {
    boundaries: [merchant(32, "Ana", "nobody")],
    writers: [
      { id: "ana", state: "idle", target: "m4" },
      { id: "ben", wants: "take D-18", state: "refused", target: "m4", copy: 31, copyText: "whole merchant" },
    ],
    beat: "problem",
    note: "Ben is refused, though nobody touched D-18. The two changes have nothing to do with each other. The busier the merchant, the more often this happens.",
  },
  {
    boundaries: [own("b17", "Dispute D-17", 10, "Ana"), own("b18", "Dispute D-18", 4, "Ben")],
    hot: ["b17-by", "b18-by"],
    writers: [
      { id: "ana", wants: "take D-17", state: "saved", target: "b17", copy: 9, copyText: "D-17 only" },
      { id: "ben", wants: "take D-18", state: "saved", target: "b18", copy: 3, copyText: "D-18 only" },
    ],
    beat: "solution",
    note: "One boundary per dispute, each with its own version. Both saves work first time. The price: a rule that covers two disputes can no longer be checked in a single save.",
  },
];

const AGG_STATE: Record<AggregateWriterState["state"], string> = {
  idle: "finished",
  loaded: "loaded",
  saved: "saved",
  refused: "refused",
  reloaded: "loaded again",
};

export function AggregateAnim({
  title = "One boundary, two writers",
  writers = DEFAULT_AGGREGATE_WRITERS,
  frames = DEFAULT_AGGREGATE_FRAMES,
  caption = "Simplified: the version check and the write are one step in the database, such as UPDATE … WHERE version = 7. A real retry loop also has a limit.",
}: {
  title?: string;
  writers?: AggregateWriter[];
  frames?: AggregateFrame[];
  caption?: string;
}) {
  return (
    <Stage title={title} kicker="aggregate · version check" frames={frames} ms={3600} caption={caption}>
      {(f) => (
        <div className="dm-agg">
          <div className="dm-stores">
            {f.boundaries.map((b) => {
              const by = f.writers.filter((w) => w.target === b.id && w.state === "saved");
              return (
                <div key={b.id} data-glide={b.id} className={cx("dm-store", by.length > 0 && "saved")}>
                  <div className="dm-store-head">
                    <b>{b.label}</b>
                    <span className="dm-ver">version {b.version}</span>
                  </div>
                  {b.parts.map((p) => (
                    <span key={p.id} className={cx("dm-part", f.hot?.includes(p.id) && "hot")}>
                      {p.label} <b>{p.value}</b>
                    </span>
                  ))}
                  <span className="dm-k">
                    {by.length ? `just saved by ${by.map((w) => writers.find((x) => x.id === w.id)?.name).join(", ")}` : "consistency boundary"}
                  </span>
                </div>
              );
            })}
          </div>
          <div className="dm-writers" style={{ "--n": f.writers.length } as CSSProperties}>
            {f.writers.map((w) => {
              const who = writers.find((x) => x.id === w.id);
              if (!who) return null;
              const refused = w.state === "refused";
              const saved = w.state === "saved";
              return (
                <div key={w.id} className={cx("dm-writer", w.state)}>
                  <div className="dm-who">
                    <Gopher
                      size={40}
                      role={who.role}
                      look={who.look}
                      pose={refused ? "blocked" : saved ? "happy" : w.state === "reloaded" ? "run" : "idle"}
                      state={refused ? "bad" : saved ? "ok" : w.state === "idle" ? "done" : "active"}
                      title={who.name}
                    />
                    <div>
                      <b>{who.name}</b>
                      {w.wants && <span className="dm-wants">wants to {w.wants}</span>}
                    </div>
                  </div>
                  <span className={cx("dm-state", w.state)}>{AGG_STATE[w.state]}</span>
                  {w.copy !== undefined && (
                    <span
                      key={`${w.target}-${w.copy}`}
                      data-glide={`${w.id}-${w.target}-${w.copy}`}
                      data-from={w.target}
                      className={cx("dm-copy", refused && "stale")}
                    >
                      copy of version {w.copy}
                      {w.copyText && <i>{w.copyText}</i>}
                    </span>
                  )}
                  {(saved || refused) && (
                    <span className={cx("dm-did", refused && "bad")}>
                      save only if version is {w.copy}: {saved ? "1 row changed" : "0 rows changed"}
                    </span>
                  )}
                </div>
              );
            })}
          </div>
        </div>
      )}
    </Stage>
  );
}

/* ════════════════════════════════════════════════════════════════════
   PartitionAnim — events with a key go to partitions; each partition is
   a log read in order by one consumer. Which partition an event lands in
   is derived from its key, so events with one key can't be split. The
   "handled" strip is the order in which work really happened.
   ════════════════════════════════════════════════════════════════════ */
export type PartitionKey = { key: string; partition: string };
export type PartitionEvent = { id: string; key: string; label: string };
export type PartitionNode = { id: string; label: string };

export type PartitionFrame = FrameBase & {
  /** how many events have been written so far, in the order given */
  produced: number;
  /** every piece of work done so far, in the order it happened */
  handled: { event: string; by: string }[];
  /** recorded progress: how many events of each partition are done */
  recorded: Record<string, number>;
  /** which consumer reads each partition */
  assign: Record<string, string>;
  down?: string[];
};

export const DEFAULT_PARTITIONS: PartitionNode[] = [
  { id: "p0", label: "partition 0" },
  { id: "p1", label: "partition 1" },
];
export const DEFAULT_PARTITION_CONSUMERS: PartitionNode[] = [
  { id: "c1", label: "consumer 1" },
  { id: "c2", label: "consumer 2" },
];
export const DEFAULT_PARTITION_KEYS: PartitionKey[] = [
  { key: "D-17", partition: "p0" },
  { key: "D-22", partition: "p1" },
  { key: "D-31", partition: "p0" },
];
export const DEFAULT_PARTITION_EVENTS: PartitionEvent[] = [
  { id: "e1", key: "D-17", label: "opened" },
  { id: "e2", key: "D-22", label: "opened" },
  { id: "e3", key: "D-17", label: "evidence in" },
  { id: "e4", key: "D-31", label: "opened" },
  { id: "e5", key: "D-22", label: "won" },
  { id: "e6", key: "D-17", label: "lost" },
];

const HANDLED_P1 = [
  { event: "e2", by: "c2" },
  { event: "e5", by: "c2" },
];
const HANDLED_P0 = [
  { event: "e1", by: "c1" },
  { event: "e3", by: "c1" },
  { event: "e4", by: "c1" },
];
const ASSIGN_BOTH = { p0: "c1", p1: "c2" };

export const DEFAULT_PARTITION_FRAMES: PartitionFrame[] = [
  {
    produced: 0,
    handled: [],
    recorded: { p0: 0, p1: 0 },
    assign: ASSIGN_BOTH,
    note: "Six events about three disputes, numbered in the order they happened. Each carries a key: its dispute number.",
  },
  {
    produced: 6,
    handled: [],
    recorded: { p0: 0, p1: 0 },
    assign: ASSIGN_BOTH,
    note: "The key picks the partition, so everything about D-17 lands in partition 0, in order. D-31 lands there too: a partition holds many keys.",
  },
  {
    produced: 6,
    handled: HANDLED_P1,
    recorded: { p0: 0, p1: 2 },
    assign: ASSIGN_BOTH,
    beat: "problem",
    note: "Consumer 2 is quick. It finishes event 5 before anyone has touched event 1. Between partitions there is no order at all, so don't build anything that needs it.",
  },
  {
    produced: 6,
    handled: [...HANDLED_P1, ...HANDLED_P0],
    recorded: { p0: 3, p1: 2 },
    assign: ASSIGN_BOTH,
    beat: "solution",
    note: "Inside partition 0, consumer 1 takes 1, 3, 4: the order they were written. The evidence for D-17 is never handled before D-17 was opened.",
  },
  {
    produced: 6,
    handled: [...HANDLED_P1, ...HANDLED_P0, { event: "e6", by: "c1" }],
    recorded: { p0: 3, p1: 2 },
    assign: ASSIGN_BOTH,
    down: ["c1"],
    beat: "problem",
    note: "Consumer 1 does the work for event 6, then crashes before it records that it's done. The recorded progress for partition 0 is still 3.",
  },
  {
    produced: 6,
    handled: [...HANDLED_P1, ...HANDLED_P0, { event: "e6", by: "c1" }, { event: "e6", by: "c2" }],
    recorded: { p0: 4, p1: 2 },
    assign: { p0: "c2", p1: "c2" },
    down: ["c1"],
    note: "Partition 0 moves to consumer 2, which starts from the recorded progress. Event 6 is handled twice. That is normal, so a handler has to make the second time harmless.",
  },
];

export function PartitionAnim({
  title = "Order holds inside a partition",
  partitions = DEFAULT_PARTITIONS,
  consumers = DEFAULT_PARTITION_CONSUMERS,
  keys = DEFAULT_PARTITION_KEYS,
  events = DEFAULT_PARTITION_EVENTS,
  frames = DEFAULT_PARTITION_FRAMES,
  caption = "Simplified: real brokers pick the partition by hashing the key; this mapping is made up. Adding partitions changes the mapping, so one key's order can break across that change.",
}: {
  title?: string;
  partitions?: PartitionNode[];
  consumers?: PartitionNode[];
  keys?: PartitionKey[];
  events?: PartitionEvent[];
  frames?: PartitionFrame[];
  caption?: string;
}) {
  const tone = (key: string) => `dm-t${(Math.max(0, keys.findIndex((k) => k.key === key)) % 4) + 1}`;
  const num = (id: string) => events.findIndex((e) => e.id === id) + 1;
  const home = (e: PartitionEvent) => keys.find((k) => k.key === e.key)?.partition;
  return (
    <Stage title={title} kicker="partitions" frames={frames} ms={3200} caption={caption}>
      {(f) => {
        const waiting = events.slice(f.produced);
        return (
          <div className="dm-par">
            {waiting.length > 0 && (
              <div className="dm-strip">
                <span className="dm-k">about to be written</span>
                <div className="dm-chips">
                  {waiting.map((e) => (
                    <span key={e.id} data-glide={e.id} className={cx("dm-ev", tone(e.key))}>
                      <b>{num(e.id)}</b> <i>{e.key}</i> {e.label}
                    </span>
                  ))}
                </div>
              </div>
            )}
            <div className="dm-parts">
              {partitions.map((p) => {
                const log = events.slice(0, f.produced).filter((e) => home(e) === p.id);
                const done = f.recorded[p.id] ?? 0;
                const c = consumers.find((x) => x.id === f.assign[p.id]);
                const down = !!c && !!f.down?.includes(c.id);
                return (
                  <div key={p.id} className="dm-part-row">
                    <div className="dm-log">
                      <span className="dm-k">
                        {p.label}
                        <span className="dm-rec">
                          recorded as done: {done}
                        </span>
                      </span>
                      <div className="dm-chips">
                        {log.map((e, i) => {
                          const times = f.handled.filter((h) => h.event === e.id).length;
                          return (
                            <span key={e.id} data-glide={e.id} className={cx("dm-ev", tone(e.key), i < done && "done", i >= done && times > 0 && "unsure")}>
                              <b>{num(e.id)}</b> <i>{e.key}</i> {e.label}
                              {i < done && <Mark sign="✓" says="recorded as done" />}
                              {i >= done && times > 0 && <Mark sign="?" says="work done, not recorded" />}
                            </span>
                          );
                        })}
                        {log.length === 0 && <span className="dm-quiet">empty</span>}
                      </div>
                    </div>
                    {c && (
                      <div className={cx("dm-reader", down && "down")} data-glide={`${p.id}-reader`}>
                        <Gopher size={36} role="consumer" look={c.id === consumers[0]?.id ? undefined : "pink"} pose={down ? "panic" : "idle"} state={down ? "bad" : "active"} title={c.label} />
                        <span>{down ? `${c.label} crashed` : `read by ${c.label}`}</span>
                      </div>
                    )}
                  </div>
                );
              })}
            </div>
            <div className="dm-strip">
              <span className="dm-k">work done, in the order it happened</span>
              <div className="dm-chips">
                {f.handled.map((h, i) => {
                  const e = events.find((x) => x.id === h.event);
                  if (!e) return null;
                  const again = f.handled.findIndex((x) => x.event === h.event) < i;
                  return (
                    <span key={i} data-glide={`h${i}`} data-from={e.id} className={cx("dm-ev small", tone(e.key), again && "again")}>
                      <b>{num(e.id)}</b> <i>{e.key}</i>
                      {again && " again"}
                    </span>
                  );
                })}
                {f.handled.length === 0 && <span className="dm-quiet">nothing yet</span>}
              </div>
            </div>
            <span className="dm-legend" aria-hidden="true">
              <b>✓</b> recorded as done <b>?</b> work done, not recorded
            </span>
          </div>
        );
      }}
    </Stage>
  );
}

/* ════════════════════════════════════════════════════════════════════
   UpcastAnim — stored events keep the shape they were written in. On the
   way out, each passes through one converter per version step, so the
   handler only ever sees the newest shape.
   ════════════════════════════════════════════════════════════════════ */
export type UpcastEvent = { id: string; label: string; version: number };
export type UpcastStep = { id: string; from: number; to: number; does: string };

export type UpcastFrame = FrameBase & {
  /** where the event is: "store", a converter's id, or "handler" */
  at: string;
  /** which stored event is being read; leave it out for none */
  event?: string;
  /** the shape it has at this point */
  version?: number;
  fields?: [name: string, value: string][];
  /** fields this converter has just added or changed */
  changed?: string[];
  /** fields that are wrong here */
  wrong?: string[];
  /** ids of stored events the handler has finished with */
  handled: string[];
};

export const DEFAULT_UPCAST_EVENTS: UpcastEvent[] = [
  { id: "ev1", label: "D-04 opened, 2023", version: 1 },
  { id: "ev2", label: "D-11 opened, 2024", version: 2 },
  { id: "ev3", label: "D-17 opened, today", version: 3 },
];

export const DEFAULT_UPCAST_STEPS: UpcastStep[] = [
  { id: "1to2", from: 1, to: 2, does: "adds currency: USD, the only one Meridian had then" },
  { id: "2to3", from: 2, to: 3, does: "amount becomes whole cents; reason becomes “unknown”" },
];

export const DEFAULT_UPCAST_FRAMES: UpcastFrame[] = [
  {
    at: "store",
    handled: [],
    note: "Three stored events, written years apart in three shapes. Stored events are history, so nobody edits them. The handler is written for version 3 only.",
  },
  {
    at: "handler",
    event: "ev1",
    version: 1,
    fields: [
      ["amount_cents", "0"],
      ["currency", "\"\""],
      ["reason", "\"\""],
    ],
    wrong: ["amount_cents", "currency", "reason"],
    handled: [],
    beat: "problem",
    note: "Hand the version 1 event straight to the handler. Go's JSON decoder ignores the old amount field and leaves the missing ones at their zero values. No error, and the dispute is for 0 cents.",
  },
  {
    at: "1to2",
    event: "ev1",
    version: 2,
    fields: [
      ["amount", "\"42.50\""],
      ["currency", "\"USD\""],
    ],
    changed: ["currency"],
    handled: [],
    note: "Instead, read it through converters. The first knows one step only: version 1 to 2. It can fill in USD because that was true of every version 1 event.",
  },
  {
    at: "2to3",
    event: "ev1",
    version: 3,
    fields: [
      ["amount_cents", "4250"],
      ["currency", "\"USD\""],
      ["reason", "\"unknown\""],
    ],
    changed: ["amount_cents", "reason"],
    handled: [],
    note: "The second takes 2 to 3. Nobody recorded a reason back then, so it says “unknown”. A converter must not invent facts.",
  },
  {
    at: "handler",
    event: "ev1",
    version: 3,
    fields: [
      ["amount_cents", "4250"],
      ["currency", "\"USD\""],
      ["reason", "\"unknown\""],
    ],
    handled: ["ev1"],
    beat: "solution",
    note: "The handler gets version 3 and never learns the event was old. In the store, the event is still version 1.",
  },
  {
    at: "2to3",
    event: "ev2",
    version: 3,
    fields: [
      ["amount_cents", "1900"],
      ["currency", "\"EUR\""],
      ["reason", "\"unknown\""],
    ],
    changed: ["amount_cents", "reason"],
    handled: ["ev1"],
    note: "A version 2 event joins half-way, at the second converter. Its currency was recorded, so it stays EUR.",
  },
  {
    at: "handler",
    event: "ev3",
    version: 3,
    fields: [
      ["amount_cents", "4250"],
      ["currency", "\"USD\""],
      ["reason", "\"not received\""],
    ],
    handled: ["ev1", "ev2", "ev3"],
    beat: "solution",
    note: "A version 3 event needs no converter. When version 4 comes, you add one converter from 3 to 4 and leave the others alone.",
  },
];

export function UpcastAnim({
  title = "Old events, one current shape",
  events = DEFAULT_UPCAST_EVENTS,
  steps = DEFAULT_UPCAST_STEPS,
  frames = DEFAULT_UPCAST_FRAMES,
  handler = "handler",
  caption = "Simplified: only the fields that change are drawn. Conversion happens in memory each time an event is read, and new events are written in the newest shape.",
}: {
  title?: string;
  events?: UpcastEvent[];
  steps?: UpcastStep[];
  frames?: UpcastFrame[];
  handler?: string;
  caption?: string;
}) {
  const newest = Math.max(...steps.map((s) => s.to));
  return (
    <Stage title={title} kicker="event versions" frames={frames} ms={3400} caption={caption}>
      {(f) => {
        const ev = events.find((e) => e.id === f.event);
        const card = (place: string) =>
          ev && f.at === place ? (
            <div data-glide="card" data-from={ev.id} className={cx("dm-card", !!f.wrong?.length && "bad")}>
              <span className="dm-card-head">
                {ev.label.split(",")[0]} <span className="dm-ver">v{f.version}</span>
              </span>
              {f.fields?.map(([k, v]) => (
                <span key={k} className={cx("dm-field", f.changed?.includes(k) && "new", f.wrong?.includes(k) && "bad")}>
                  <i>{k}</i> {v}
                  {f.changed?.includes(k) && <em>set here</em>}
                  {f.wrong?.includes(k) && <em>wrong</em>}
                </span>
              ))}
            </div>
          ) : null;
        return (
          <div className="dm-up" style={{ "--n": steps.length } as CSSProperties}>
            <div className="dm-station">
              <span className="dm-k">event store, never edited</span>
              {events.map((e) => (
                <span key={e.id} data-glide={e.id} className={cx("dm-stored", e.id === f.event && "hot")}>
                  <span className="dm-ver">v{e.version}</span> {e.label}
                  {f.handled.includes(e.id) && <Mark sign="✓" says="handled" />}
                </span>
              ))}
              {card("store")}
            </div>
            {steps.map((s) => (
              <div key={s.id} className={cx("dm-station conv", f.at === s.id && "on")}>
                <span className="dm-conv-name">
                  v{s.from} → v{s.to}
                </span>
                <span className="dm-does">{s.does}</span>
                {card(s.id)}
              </div>
            ))}
            <div className={cx("dm-station end", f.at === "handler" && (f.wrong?.length ? "bad" : "on"))}>
              <span className="dm-who">
                <Gopher
                  size={36}
                  role="worker"
                  pose={f.at !== "handler" ? "idle" : f.wrong?.length ? "panic" : "happy"}
                  state={f.at !== "handler" ? "idle" : f.wrong?.length ? "bad" : "ok"}
                  title={handler}
                />
                <span>
                  <b>{handler}</b>
                  <span className="dm-does">knows v{newest} only</span>
                </span>
              </span>
              {card("handler")}
            </div>
          </div>
        );
      }}
    </Stage>
  );
}

/* ════════════════════════════════════════════════════════════════════
   ReadModelAnim — a read model is a table worked out from the event log.
   To change its shape, build a second one beside it from the start of
   the log, wait until it has caught up, then point readers at it. The
   thing that sends emails keeps its own place in the log, so a replay
   sends nothing.
   ════════════════════════════════════════════════════════════════════ */
export type ReadModelEvent = { id: string; label: string };

export type ReadModelTable = {
  id: string;
  label: string;
  /** how many events of the log it has applied */
  at: number;
  rows: [name: string, value: string][];
  state: "live" | "building" | "ready" | "retired";
};

export type ReadModelFrame = FrameBase & {
  /** how many events are in the log */
  log: number;
  tables: ReadModelTable[];
  /** the table readers are sent to */
  reads: string;
  /** the sender: its own place in the log, and how many it has sent */
  sender?: { at: number; sent: number };
};

export const DEFAULT_READMODEL_EVENTS: ReadModelEvent[] = [
  { id: "l1", label: "D-17 opened $40" },
  { id: "l2", label: "D-22 opened $90" },
  { id: "l3", label: "D-17 won" },
  { id: "l4", label: "D-31 opened $25" },
  { id: "l5", label: "D-22 lost" },
];

const v1 = (at: number, state: ReadModelTable["state"]): ReadModelTable => ({
  id: "v1",
  label: "disputes_v1",
  at,
  state,
  rows: [
    ["open", ["0", "1", "2", "1", "2", "1"][at]],
    ["closed", ["0", "0", "0", "1", "1", "2"][at]],
  ],
});
const v2 = (at: number, state: ReadModelTable["state"]): ReadModelTable => ({
  id: "v2",
  label: "disputes_v2",
  at,
  state,
  rows: [
    ["open", ["0, $0", "1, $40", "2, $130", "1, $90", "2, $115", "1, $25"][at]],
    ["closed", ["0, $0", "0, $0", "0, $0", "1, $40", "1, $40", "2, $130"][at]],
  ],
});

export const DEFAULT_READMODEL_FRAMES: ReadModelFrame[] = [
  {
    log: 2,
    tables: [v1(2, "live")],
    reads: "v1",
    sender: { at: 2, sent: 2 },
    note: "The log is the truth. The read model is a table worked out from it, shaped for one screen: how many disputes are open and closed. A sender emails the merchant about each event.",
  },
  {
    log: 4,
    tables: [v1(4, "live")],
    reads: "v1",
    sender: { at: 4, sent: 4 },
    note: "New events arrive and the read model follows, remembering how far it has got. Four events, four emails.",
  },
  {
    log: 4,
    tables: [v1(4, "live"), v2(0, "building")],
    reads: "v1",
    sender: { at: 4, sent: 4 },
    note: "The screen now needs amounts too. Don't change the live table. Create version 2 beside it, empty, starting at event 1. Readers stay on version 1.",
  },
  {
    log: 4,
    tables: [v1(4, "live"), v2(3, "building")],
    reads: "v1",
    sender: { at: 4, sent: 4 },
    beat: "solution",
    note: "Replay: version 2 applies the old events in order. Only the table-building code runs. The sender isn't part of it, so the count stays at 4. No merchant gets a second email.",
  },
  {
    log: 5,
    tables: [v1(5, "live"), v2(4, "building")],
    reads: "v1",
    sender: { at: 5, sent: 5 },
    note: "The world doesn't stop. Event 5 arrives, version 1 applies it, and one email goes out for it. Version 2 is one event behind, so switching now would show an old answer.",
  },
  {
    log: 5,
    tables: [v1(5, "live"), v2(5, "ready")],
    reads: "v1",
    sender: { at: 5, sent: 5 },
    note: "Version 2 has caught up. Before the switch, compare: both say 1 open and 2 closed.",
  },
  {
    log: 5,
    tables: [v1(5, "ready"), v2(5, "live")],
    reads: "v2",
    sender: { at: 5, sent: 5 },
    beat: "solution",
    note: "Reads move to version 2 in one step. Version 1 keeps following the log for a while, so moving back is just as easy.",
  },
  {
    log: 5,
    tables: [v1(5, "retired"), v2(5, "live")],
    reads: "v2",
    sender: { at: 5, sent: 5 },
    note: "Once nobody reads version 1, stop updating it and drop it. Nothing is lost: the log can rebuild it.",
  },
];

const TABLE_STATE: Record<ReadModelTable["state"], string> = {
  live: "answers readers",
  building: "being built",
  ready: "up to date",
  retired: "no longer updated",
};

export function ReadModelAnim({
  title = "Rebuild a read model beside the old one",
  events = DEFAULT_READMODEL_EVENTS,
  frames = DEFAULT_READMODEL_FRAMES,
  caption = "Simplified: five events stand for millions, and a busy log always has a few events on the way, so the real switch happens when the gap is small enough, not zero.",
}: {
  title?: string;
  events?: ReadModelEvent[];
  frames?: ReadModelFrame[];
  caption?: string;
}) {
  return (
    <Stage title={title} kicker="read model · replay" frames={frames} ms={3400} caption={caption}>
      {(f) => (
        <div className="dm-rm">
          <div className="dm-strip">
            <span className="dm-k">event log</span>
            <div className="dm-chips">
              {events.slice(0, f.log).map((e, i) => (
                <span key={e.id} data-glide={e.id} className="dm-ev plain">
                  <b>{i + 1}</b> {e.label}
                </span>
              ))}
            </div>
          </div>
          <div className="dm-tables">
            {f.tables.map((t) => (
              <div key={t.id} data-glide={t.id} className={cx("dm-table", t.state, f.reads === t.id && "reads")}>
                <div className="dm-store-head">
                  <b>{t.label}</b>
                  <span className="dm-state">{TABLE_STATE[t.state]}</span>
                </div>
                <div className="dm-rows">
                  {t.rows.map(([k, v]) => (
                    <span key={k}>
                      <i>{k}</i> <b>{v}</b>
                    </span>
                  ))}
                </div>
                <div className="dm-prog">
                  <span className="dm-bar">
                    <i style={{ width: `${(t.at / Math.max(1, f.log)) * 100}%` }} />
                  </span>
                  <span>
                    {t.at} of {f.log} events
                  </span>
                </div>
                {f.reads === t.id && (
                  <span className="dm-reads" data-glide="reads">
                    <Gopher size={30} role="reader" pose="happy" state="active" title="readers" />
                    reads go here
                  </span>
                )}
              </div>
            ))}
            {f.sender && (
              <div className="dm-table dm-sender">
                <div className="dm-store-head">
                  <b>email sender</b>
                  <span className="dm-state">not replayed</span>
                </div>
                <span className="dm-sent">
                  <b>{f.sender.sent}</b> emails sent
                </span>
                <span className="dm-does">own place in the log: event {f.sender.at}</span>
              </div>
            )}
          </div>
        </div>
      )}
    </Stage>
  );
}

/* ════════════════════════════════════════════════════════════════════
   ProcessManagerAnim — a state machine that receives events, sends
   commands and holds a deadline. The deadline is a message like any
   other: it can win the race, or arrive too late and do nothing.
   ════════════════════════════════════════════════════════════════════ */
export type ProcessState = Spot & { label: string; end?: boolean };

export type ProcessRule = {
  id: string;
  /** the state it applies in */
  in: string;
  /** the message it reacts to */
  on: string;
  /** the state it moves to; the same state means "stay" */
  to: string;
  /** the commands it sends */
  send: string[];
};

export type ProcessFrame = FrameBase & {
  /** which case this is, e.g. "D-17" */
  subject: string;
  /** the state after this step */
  state: string;
  day: number;
  /** the message that arrives in this step */
  arrives?: { name: string; timer?: boolean };
  /** the rule that reacted; with `arrives` and no rule, nothing happens */
  rule?: string;
  /** none: no deadline set. set: stored and waiting. fired: delivered. */
  timer: "none" | "set" | "fired";
};

export const DEFAULT_PROCESS_STATES: ProcessState[] = [
  { id: "new", label: "new", x: 13, y: 50, narrow: [50, 10] },
  { id: "waiting", label: "waiting for evidence", x: 47, y: 50, narrow: [50, 47] },
  { id: "sent", label: "evidence sent", x: 84, y: 21, end: true, narrow: [25, 88] },
  { id: "accepted", label: "loss accepted", x: 84, y: 79, end: true, narrow: [75, 88] },
];

export const DEFAULT_PROCESS_RULES: ProcessRule[] = [
  { id: "open", in: "new", on: "DisputeOpened", to: "waiting", send: ["AskForEvidence", "SetDeadline"] },
  { id: "evidence", in: "waiting", on: "EvidenceSubmitted", to: "sent", send: ["SendEvidenceToNetwork"] },
  { id: "deadline", in: "waiting", on: "DeadlinePassed", to: "accepted", send: ["AcceptLoss"] },
  { id: "late", in: "accepted", on: "EvidenceSubmitted", to: "accepted", send: ["TellMerchantTooLate"] },
];

export const DEFAULT_PROCESS_FRAMES: ProcessFrame[] = [
  {
    subject: "D-17",
    state: "waiting",
    day: 0,
    arrives: { name: "DisputeOpened" },
    rule: "open",
    timer: "set",
    note: "A dispute opens. The process moves to “waiting for evidence” and sends two commands: ask the merchant, and set a deadline seven days away.",
  },
  {
    subject: "D-17",
    state: "waiting",
    day: 4,
    timer: "set",
    note: "Nothing runs while it waits. The state and the deadline are rows in the database, so a restart loses neither. A goroutine that sleeps for a week wouldn't survive one.",
  },
  {
    subject: "D-17",
    state: "sent",
    day: 6,
    arrives: { name: "EvidenceSubmitted" },
    rule: "evidence",
    timer: "set",
    note: "Evidence arrives on day 6. The process sends it to the network and moves on. The deadline is still stored, and it will still fire.",
  },
  {
    subject: "D-17",
    state: "sent",
    day: 7,
    arrives: { name: "DeadlinePassed", timer: true },
    timer: "fired",
    beat: "solution",
    note: "The deadline fires on day 7 and loses the race. No rule covers it in “evidence sent”, so it does nothing: no command, no change. You can try to cancel a timer, but never rely on it.",
  },
  {
    subject: "D-22",
    state: "accepted",
    day: 7,
    arrives: { name: "DeadlinePassed", timer: true },
    rule: "deadline",
    timer: "fired",
    note: "A different dispute, D-22. No evidence came, so here the deadline wins. The process is still waiting, so it accepts the loss.",
  },
  {
    subject: "D-22",
    state: "accepted",
    day: 8,
    arrives: { name: "EvidenceSubmitted" },
    rule: "late",
    timer: "fired",
    beat: "problem",
    note: "Evidence turns up a day late. The loss is already accepted, so nothing goes to the network. The merchant is told instead of being ignored.",
  },
];

const PM_WIDE: Size = { hw: 13, hh: 16 };
const PM_NARROW: Size = { hw: 23, hh: 9 };

export function ProcessManagerAnim({
  title = "A process manager and its deadline",
  states = DEFAULT_PROCESS_STATES,
  rules = DEFAULT_PROCESS_RULES,
  frames = DEFAULT_PROCESS_FRAMES,
  deadline = 7,
  days = 8,
  caption = "Simplified: the new state and the outgoing commands are saved together. If evidence and deadline arrive at the same instant, a version check lets one save win; the other reloads and finds the state has moved.",
}: {
  title?: string;
  states?: ProcessState[];
  rules?: ProcessRule[];
  frames?: ProcessFrame[];
  /** the day the deadline fires */
  deadline?: number;
  /** the last day drawn on the time line */
  days?: number;
  caption?: string;
}) {
  const label = (id: string) => states.find((s) => s.id === id)?.label ?? id;
  const nth = (id: string) => rules.findIndex((r) => r.id === id) + 1;
  const moves = rules.filter((r) => r.in !== r.to);
  return (
    <Stage title={title} kicker="process manager" frames={frames} ms={3600} caption={caption}>
      {(f) => {
        const rule = rules.find((r) => r.id === f.rule);
        const nothing = !!f.arrives && !rule;
        return (
          <div className="dm-pm">
            <div className="dm-inout">
              <span className="dm-k">arrives</span>
              {f.arrives ? (
                <span key={f.arrives.name + f.day} data-glide={`in-${f.subject}-${f.arrives.name}`} className={cx("dm-io in", f.arrives.timer && "timer")}>
                  {f.arrives.name}
                  <i>{f.arrives.timer ? "from the timer" : "an event"}</i>
                </span>
              ) : (
                <span className="dm-quiet">nothing</span>
              )}
            </div>
            <div className="dm-map dm-pm-map">
              <MapLines
                spots={states}
                wide={PM_WIDE}
                narrow={PM_NARROW}
                lines={moves.map((r) => ({ id: r.id, from: r.in, to: r.to, cls: f.rule === r.id ? "hot" : "" }))}
              />
              {states.map((s) => (
                <div key={s.id} className={cx("dm-box", s.end && "end", f.state === s.id && "now")} style={spotStyle(s)}>
                  <b>{s.label}</b>
                  {f.state === s.id && <span>{f.subject} is here</span>}
                </div>
              ))}
              {moves.map((r) => {
                const c = along(states, r.in, r.to, 0.45, PM_WIDE, PM_NARROW);
                return (
                  c && (
                    <span key={r.id} className={cx("dm-end", f.rule === r.id && "hot")} style={spotStyle(c)}>
                      {nth(r.id)}
                    </span>
                  )
                );
              })}
            </div>
            <div className="dm-inout">
              <span className="dm-k">sends</span>
              {(rule?.send ?? []).map((c) => (
                <span key={c} data-glide={`out-${f.subject}-${c}`} className="dm-io out">
                  {c}
                  <i>a command</i>
                </span>
              ))}
              {!rule?.send.length && <span className="dm-quiet">nothing</span>}
            </div>
            <ol className="dm-rules">
              {rules.map((r) => (
                <li key={r.id} className={f.rule === r.id ? "on" : ""}>
                  <b className="dm-rule-n">{nth(r.id)}</b>
                  <span>
                    in <b>{label(r.in)}</b>, on <b>{r.on}</b>:{" "}
                    <span className="dm-rule-send">send {r.send.join(", ")}, </span>
                    {r.in === r.to ? "stay" : `go to ${label(r.to)}`}
                  </span>
                </li>
              ))}
              <li className={nothing ? "on none" : "none"}>
                <b className="dm-rule-n">–</b>
                <span>anything else: do nothing</span>
              </li>
            </ol>
            <div className="dm-clock">
              <span className="dm-k">
                {f.subject}, day {f.day}. Deadline {f.timer === "none" ? "not set" : f.timer === "set" ? `stored for day ${deadline}` : "has fired"}
              </span>
              <span className="dm-days">
                <i className="dm-elapsed" style={{ width: `${(f.day / days) * 100}%` }} />
                {f.timer !== "none" && (
                  <span className={cx("dm-due", f.timer)} style={{ left: `${(deadline / days) * 100}%` }} title={`deadline, day ${deadline}`} />
                )}
                <span className="dm-today" style={{ left: `${(f.day / days) * 100}%` }} />
              </span>
              <span className="dm-day-n">
                <span>day 0</span>
                <span style={{ left: `${(deadline / days) * 100}%` }}>day {deadline}</span>
              </span>
            </div>
          </div>
        );
      }}
    </Stage>
  );
}

/* ════════════════════════════════════════════════════════════════════
   TraceAnim — a waterfall of spans. It begins in an HTTP request, waits
   in an outbox table, and goes on in a consumer. The outbox row carries
   the trace context, which is what keeps it one trace.
   ════════════════════════════════════════════════════════════════════ */
export type TraceSpan = {
  id: string;
  label: string;
  /** the program that did the work */
  service: string;
  /** the span that caused it */
  parent?: string;
  /** milliseconds from the start of the trace */
  start: number;
  ms: number;
  /** wait: time in which no code ran. Drawn hatched; it isn't a span. */
  kind?: "request" | "db" | "wait" | "publish" | "consume" | "call";
};

export type TraceFrame = FrameBase & {
  /** ids of the spans drawn */
  show: string[];
  hot?: string[];
  /** ids of spans that end up in a trace of their own */
  split?: string[];
  /** milliseconds: the moment the frame is about */
  now?: number;
};

export const DEFAULT_TRACE_SPANS: TraceSpan[] = [
  { id: "req", label: "POST /disputes/D-17/evidence", service: "api", start: 0, ms: 120, kind: "request" },
  { id: "tx", label: "save evidence + outbox row", service: "api, Postgres", parent: "req", start: 40, ms: 55, kind: "db" },
  { id: "wait", label: "row waits in the outbox table", service: "nobody", parent: "tx", start: 95, ms: 385, kind: "wait" },
  { id: "pub", label: "publish EvidenceSubmitted", service: "relay", parent: "tx", start: 480, ms: 50, kind: "publish" },
  { id: "con", label: "handle EvidenceSubmitted", service: "network-sender", parent: "pub", start: 570, ms: 190, kind: "consume" },
  { id: "call", label: "send evidence to card network", service: "network-sender", parent: "con", start: 610, ms: 130, kind: "call" },
];

export const DEFAULT_TRACE_FRAMES: TraceFrame[] = [
  {
    show: ["req"],
    hot: ["req"],
    now: 0,
    note: "A merchant sends evidence. The API starts a trace: one id that every later piece of work will share. Each bar is a span, a named piece of work with a start and an end.",
  },
  {
    show: ["req", "tx"],
    hot: ["tx"],
    now: 95,
    note: "Inside the request, one database transaction saves the evidence and an outbox row. The row has a column for the trace id and the id of the current span.",
  },
  {
    show: ["req", "tx", "wait"],
    hot: ["wait"],
    now: 120,
    note: "The merchant has an answer after 120 ms, and nothing has been sent yet. The row waits for the relay's next look. No code runs here, so no span covers it. You see it only as a gap.",
  },
  {
    show: ["req", "tx", "wait", "pub"],
    hot: ["pub"],
    now: 530,
    note: "The relay picks up the row. It reads the ids from it, continues that trace, and puts the same ids in the message's headers.",
  },
  {
    show: ["req", "tx", "wait", "pub", "con", "call"],
    hot: ["con", "call"],
    now: 740,
    beat: "solution",
    note: "The consumer reads the headers and continues too. Three programs, one trace. The network has the evidence 740 ms after the click, and for 385 of those the row just sat in the table.",
  },
  {
    show: ["req", "tx", "pub", "con", "call"],
    split: ["pub", "con", "call"],
    beat: "problem",
    note: "Leave the ids out of the row and the relay has nothing to continue, so it starts a new trace with its own clock. The same work now shows as two traces with nothing to connect them, and the wait can't be seen at all.",
  },
];

export function TraceAnim({
  title = "One trace, from the request to the consumer",
  spans = DEFAULT_TRACE_SPANS,
  frames = DEFAULT_TRACE_FRAMES,
  traceId = "7c1e…a9",
  splitId = "f20b…43",
  caption = "Times are made up. Some teams start a new trace in the consumer and link it to the first one instead; the outbox row still has to carry the ids.",
}: {
  title?: string;
  spans?: TraceSpan[];
  frames?: TraceFrame[];
  traceId?: string;
  /** the id shown for spans that lose the trace */
  splitId?: string;
  caption?: string;
}) {
  const total = Math.max(...spans.map((s) => s.start + s.ms));
  const pct = (ms: number) => (ms / total) * 100;
  /* counts parents in the same trace only: a span that lost its trace is a root */
  const depth = (s: TraceSpan, trace: TraceSpan[]): number => {
    let d = 0;
    let p = trace.find((x) => x.id === s.parent);
    while (p && d < 6) {
      d++;
      const up = p.parent;
      p = trace.find((x) => x.id === up);
    }
    return d;
  };
  return (
    <Stage title={title} kicker="trace" frames={frames} ms={3400} caption={caption}>
      {(f) => {
        const shown = spans.filter((s) => f.show.includes(s.id));
        const groups = [
          { id: traceId, spans: shown.filter((s) => !f.split?.includes(s.id)), other: false, zero: 0 },
          { id: splitId, spans: shown.filter((s) => f.split?.includes(s.id)), other: true, zero: 0 },
        ].filter((g) => g.spans.length);
        /* a trace of its own is read from its own first moment */
        for (const g of groups) if (g.other) g.zero = Math.min(...g.spans.map((s) => s.start));
        return (
          <div className="dm-tr">
            {groups.map((g) => (
              <div key={g.id} className={cx("dm-trace", g.other && "other")}>
                <span className="dm-trace-id">
                  trace <b>{g.id}</b>
                  {g.other && " (not connected to the first)"}
                </span>
                {g.spans.map((s) => {
                  const left = pct(s.start - g.zero);
                  const right = left + pct(s.ms);
                  const flip = right > 78;
                  /* the time line skips a row where it would run through the label */
                  const line = f.now !== undefined && !(!flip && pct(f.now) > right && pct(f.now) < right + 24) ? pct(f.now) : null;
                  return (
                    <div key={s.id} data-glide={s.id} className={cx("dm-span", `dm-s-${s.kind ?? "call"}`, f.hot?.includes(s.id) && "hot")}>
                      <span className="dm-span-name" style={{ "--d": depth(s, g.spans) } as CSSProperties}>
                        <b>{s.label}</b>
                        <i>{s.kind === "wait" ? "no code running" : s.service}</i>
                      </span>
                      <span className="dm-track">
                        {line !== null && <i className="dm-now" style={{ left: `${line}%` }} />}
                        <i className="dm-span-bar" style={{ left: `${left}%`, width: `${pct(s.ms)}%` }} />
                        <span className="dm-span-ms" style={flip ? { right: `${100 - left}%` } : { left: `${right}%` }}>
                          {s.ms} ms
                        </span>
                      </span>
                    </div>
                  );
                })}
              </div>
            ))}
            <div className="dm-span dm-scale">
              <span className="dm-span-name">{f.now !== undefined ? `at ${f.now} ms` : ""}</span>
              <span className="dm-track">
                <span style={{ left: 0 }}>0</span>
                <span style={{ right: 0 }}>{total} ms</span>
              </span>
            </div>
          </div>
        );
      }}
    </Stage>
  );
}

/* ════════════════════════════════════════════════════════════════════
   KilledAnim — one piece of work on its way through five places, while
   the places die one after the other. What lies on a disk is still there
   after a kill; what a program only had in its head is gone.
   ════════════════════════════════════════════════════════════════════ */
export type KillPlace = { id: string; label: string; sub: string };

export type KillThing = {
  id: string;
  label: string;
  sub?: string;
  in: string;
  /** wait: not finished yet. done: finished. twice: there once more than needed */
  tone?: "wait" | "done" | "twice" | "doubt";
};

export type KillFrame = FrameBase & {
  things: KillThing[];
  /** the place that has just been killed */
  down?: string;
  /** the place that has just started again */
  back?: string;
  /** what the checker finds, at the very end */
  verdict?: string[];
};

export const DEFAULT_KILL_PLACES: KillPlace[] = [
  { id: "ana", label: "Ana", sub: "writes a diary" },
  { id: "program", label: "our program", sub: "keeps nothing" },
  { id: "database", label: "database", sub: "keeps files" },
  { id: "broker", label: "broker", sub: "keeps files" },
  { id: "mail", label: "Acme's mailbox", sub: "isn't ours" },
];

const row: KillThing = { id: "row", label: "D-17: won", in: "database", tone: "done" };
const doubt: KillThing = { id: "diary", label: "D-17 won?", sub: "don't know", in: "ana", tone: "doubt" };

export const DEFAULT_KILL_FRAMES: KillFrame[] = [
  {
    things: [
      { id: "diary", label: "D-17 won?", sub: "asked, no answer yet", in: "ana", tone: "wait" },
      { id: "req", label: "D-17 is won", sub: "a request", in: "program", tone: "wait" },
    ],
    note: "Ana records that Acme has won D-17. Her request has just reached our program.",
  },
  {
    things: [
      { id: "diary", label: "D-17 won?", sub: "asked, no answer yet", in: "ana", tone: "wait" },
      row,
      { id: "news", label: "the news", sub: "in the outbox, waits", in: "database", tone: "wait" },
    ],
    note: "One transaction keeps both: the new status, and the news about it. Ana doesn't know that yet.",
  },
  {
    things: [doubt, row, { id: "news", label: "the news", sub: "in the outbox, waits", in: "database", tone: "wait" }],
    down: "program",
    beat: "problem",
    note: "The program is killed before it can answer. Ana reads “connection reset”. It was done, and she can't know that. So her diary says: don't know.",
  },
  {
    things: [
      doubt,
      row,
      { id: "news", label: "the news", sub: "in the outbox, waits", in: "database", tone: "wait" },
      { id: "fw", label: "the forwarder", sub: "found it in the outbox", in: "program" },
      { id: "msg", label: "the news", sub: "a copy", in: "broker", tone: "wait" },
    ],
    back: "program",
    note: "A new program starts, and it has never heard of Ana. But the outbox has. The forwarder finds the news there and sends it to the broker.",
  },
  {
    things: [
      doubt,
      row,
      { id: "news", label: "the news", sub: "no receipt, so it waits", in: "database", tone: "wait" },
      { id: "fw", label: "the forwarder", sub: "waits for the receipt", in: "program" },
      { id: "msg", label: "the news", sub: "in a file", in: "broker", tone: "wait" },
    ],
    down: "broker",
    beat: "problem",
    note: "The broker writes it into its file and is killed before it can give a receipt. As far as the outbox knows, the news never left.",
  },
  {
    things: [
      doubt,
      row,
      { id: "news", label: "the news", sub: "has a receipt", in: "database", tone: "done" },
      { id: "fw", label: "the forwarder", sub: "has sent it again", in: "program" },
      { id: "msg", label: "the news", sub: "still only one", in: "broker", tone: "wait" },
    ],
    back: "broker",
    beat: "solution",
    note: "The broker comes back with its file. The forwarder sends the news again, with the same ID. The broker recognizes it, keeps only one, and gives the receipt.",
  },
  {
    things: [
      doubt,
      row,
      { id: "news", label: "the news", sub: "has a receipt", in: "database", tone: "done" },
      { id: "li", label: "a listener", sub: "has sent the letter", in: "program" },
      { id: "msg", label: "the news", sub: "handed out, no word yet", in: "broker", tone: "wait" },
      { id: "letter", label: "You've won D\u201117", in: "mail", tone: "done" },
    ],
    down: "database",
    beat: "problem",
    note: "A listener sends the letter. It wants to write into the inbox that this message is done, and at that moment the database is killed. The letter is out, and nobody has written it down.",
  },
  {
    things: [
      doubt,
      row,
      { id: "news", label: "the news", sub: "has a receipt", in: "database", tone: "done" },
      { id: "li", label: "a listener", sub: "knows nothing of the first letter", in: "program" },
      { id: "inbox", label: "the inbox", sub: "this news is done", in: "database", tone: "done" },
      { id: "letter", label: "You've won D\u201117", in: "mail", tone: "done" },
      { id: "letter2", label: "You've won D\u201117", sub: "the same letter again", in: "mail", tone: "twice" },
    ],
    back: "database",
    note: "The database reads its log and is as before. The broker has had no word, so it hands the news out again, and Acme gets the same letter twice. That's the price of “at least once”.",
  },
  {
    things: [
      doubt,
      row,
      { id: "news", label: "the news", sub: "has a receipt", in: "database", tone: "done" },
      { id: "inbox", label: "the inbox", sub: "this news is done", in: "database", tone: "done" },
      { id: "letter", label: "You've won D\u201117", in: "mail", tone: "done" },
      { id: "letter2", label: "You've won D\u201117", sub: "the same letter again", in: "mail", tone: "twice" },
    ],
    verdict: ["Ana doesn't know, and it was done: that fits", "the news has left, and it was handled", "Acme has been told, at least once"],
    beat: "solution",
    note: "Nothing moves any more, so the checker reads the end. Three parts have died on the way, and every promise is kept.",
  },
];

export function KilledAnim({
  title = "Three kills on the way of one dispute",
  places = DEFAULT_KILL_PLACES,
  frames = DEFAULT_KILL_FRAMES,
  caption = "What lies in a file is still there after a kill. What a program only had in its head is gone, and nothing here depends on it.",
}: {
  title?: string;
  places?: KillPlace[];
  frames?: KillFrame[];
  caption?: string;
}) {
  return (
    <Stage title={title} kicker="kill -9" frames={frames} ms={4600} caption={caption}>
      {(f) => (
        <div className="dm-kill">
          {places.map((p) => {
            const things = f.things.filter((t) => t.in === p.id);
            const down = f.down === p.id;
            return (
              <div key={p.id} className={cx("dm-kp", down && "down", f.back === p.id && "back")}>
                <b>{p.label}</b>
                <span className="dm-kp-sub">{p.sub}</span>
                <div className="dm-kp-things">
                  {things.map((t) => (
                    <span key={t.id} data-glide={t.id} data-from={t.id === "msg" ? "news" : t.id === "letter2" ? "msg" : undefined} className={cx("dm-kt", t.tone)}>
                      {t.label}
                      {t.sub && <i>{t.sub}</i>}
                    </span>
                  ))}
                </div>
                <span className="dm-kp-state">{down ? "killed" : f.back === p.id ? "started again" : ""}</span>
              </div>
            );
          })}
          {f.verdict && (
            <ul className="dm-kv">
              {f.verdict.map((v) => (
                <li key={v}>
                  <Mark sign="✓" says="kept" /> {v}
                </li>
              ))}
            </ul>
          )}
        </div>
      )}
    </Stage>
  );
}
