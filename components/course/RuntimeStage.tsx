"use client";

import { useEffect, useMemo, useRef, useState, type CSSProperties } from "react";
import { Gopher, type GopherPose, type GopherRole, type GopherState } from "./Gopher";

/* ════════════════════════════════════════════════════════════════════
   RuntimeStage — a continuous-time stage, not a slideshow.

   The chapter describes a *world* (zones: run queues, CPUs, a channel's
   wait queues, the timer heap…) and a *script* of events on a clock
   ("at 3.6s, main moves to quotes.recvq and parks"). The stage replays
   the script at any time t, so:
     • many actors move AT THE SAME TIME, each on its own arc;
     • queues shuffle forward when the head leaves (positions are derived
       from arrival order, then eased — nothing teleports);
     • the scrubber is continuous: drag time backwards and the whole world
       rewinds, because position is a pure function of t plus easing.

   Positions live in a fixed design space (default 760×452) that scales to
   the column width on wide screens. When a wide stage (width > 500) sits in
   a narrow container (< 560px) and doesn't opt out via keepLayout, zones
   automatically reflow into a 2-column reading-order grid on a 500-wide
   stage with readable (>= 11px on screen) labels, and actors follow zones.
   ════════════════════════════════════════════════════════════════════ */

export type StageZoneKind = "cpu" | "queue" | "chan" | "wait" | "exit" | "plain";
export type StageZone = {
  id: string;
  label: string;
  sub?: string; // small caption under the label, e.g. "local run queue"
  x: number;
  y: number;
  w: number;
  h: number;
  kind?: StageZoneKind;
};
export type StageActor = {
  id: string;
  label: string; // shown under the gopher / inside the chip
  kind?: "g" | "value";
  role?: GopherRole;
  tag?: string; // chest badge, e.g. "1" for G1
};
export type ActorState = "running" | "runnable" | "parked" | "sleeping" | "done" | "value";
export type StageEvent = {
  at: number; // seconds on the stage clock
  id?: string; // actor to move (omit for a narration-only event)
  to?: string; // zone id ("" = hide the actor)
  state?: ActorState;
  carry?: string | null; // payload box the gopher carries from now on
  note?: string; // narration shown from this moment
  clock?: string; // program-time label, e.g. "t ≈ 50 ms"
  beat?: "problem" | "solution" | "neutral";
  hot?: string[]; // zones to highlight from this moment
};

const MOVE = 0.55; // seconds a move takes on the stage clock
const SPEEDS = [1, 0.5, 2] as const;

type Placed = {
  zone: string;
  state: ActorState;
  carry: string | null;
  since: number; // stage time of the last zone change
  from: string | null; // previous zone
  order: number; // arrival stamp inside the zone
};

/* Replay the script up to time t: where is everyone, in what state? */
function worldAt(events: StageEvent[], actors: StageActor[], t: number) {
  const placed = new Map<string, Placed>();
  let note = "";
  let clock = "";
  let beat: StageEvent["beat"] = "neutral";
  let hot: string[] = [];
  let stamp = 0;
  for (const e of events) {
    if (e.at > t) break;
    if (e.note !== undefined) {
      note = e.note;
      beat = e.beat ?? "neutral";
    }
    if (e.clock !== undefined) clock = e.clock;
    if (e.hot !== undefined) hot = e.hot;
    if (!e.id) continue;
    const prev = placed.get(e.id);
    const actor = actors.find((a) => a.id === e.id);
    const moved = e.to !== undefined && e.to !== prev?.zone;
    placed.set(e.id, {
      zone: e.to ?? prev?.zone ?? "",
      state: e.state ?? prev?.state ?? (actor?.kind === "value" ? "value" : "runnable"),
      carry: e.carry !== undefined ? e.carry : prev?.carry ?? null,
      since: moved ? e.at : prev?.since ?? e.at,
      from: moved ? prev?.zone ?? null : prev?.from ?? null,
      order: moved ? ++stamp : prev?.order ?? ++stamp,
    });
  }
  return { placed, note, clock, beat, hot };
}

/* Slot position of the i-th of n actors inside a zone (design space).
   Actors stand on a lane near the zone's bottom edge, below its label. */
function slot(z: StageZone, i: number, n: number, kind: "g" | "value") {
  const step = kind === "value" ? 96 : 82;
  const cx = z.x + z.w / 2;
  const lane = z.y + z.h - (kind === "value" ? 30 : 14);
  const cols = Math.max(1, Math.floor((z.w - 12) / step));
  const row = Math.floor(i / cols);
  const col = i % cols;
  const inRow = Math.min(cols, n - row * cols);
  const x0 = cx - ((inRow - 1) * step) / 2;
  return { x: x0 + col * step, y: lane - row * 56 };
}

const NARROW_STAGE_W = 500;
const NARROW_BREAKPOINT = 560;
const NARROW_GAP = 10;
const NARROW_COL_W = (NARROW_STAGE_W - NARROW_GAP * 3) / 2; // 235
const NARROW_FULL_W = NARROW_STAGE_W - NARROW_GAP * 2; // 480
const NARROW_MIN_H = 135;

type ZoneStats = {
  maxG: number;
  maxV: number;
  maxGChars: number;
  valLabels: Set<string>;
  maxCarryChars: number;
};

type NarrowMetrics = {
  gStep: number;
  gCols: number;
  gRowH: number;
  gBottom: number;
  vStep: number;
  vCols: number;
  vChipH: number;
  vRowH: number;
};

function countLines(text: string, maxChars: number): number {
  if (!text) return 0;
  const cap = Math.max(6, maxChars);
  let lines = 1;
  let cur = 0;
  for (const word of text.split(/\s+/)) {
    if (!word) continue;
    if (cur === 0) {
      if (word.length > cap) {
        lines += Math.floor((word.length - 1) / cap);
        cur = ((word.length - 1) % cap) + 1;
      } else {
        cur = word.length;
      }
    } else if (cur + 1 + word.length <= cap) {
      cur += 1 + word.length;
    } else {
      lines++;
      if (word.length > cap) {
        lines += Math.floor((word.length - 1) / cap);
        cur = ((word.length - 1) % cap) + 1;
      } else {
        cur = word.length;
      }
    }
  }
  return lines;
}

/* Top-to-bottom, then left-to-right reading order (merging y within 28px into one row). */
function readingOrder(zones: StageZone[]): StageZone[] {
  const byY = [...zones].sort((a, b) => a.y - b.y || a.x - b.x);
  const rows: StageZone[][] = [];
  for (const z of byY) {
    const cur = rows[rows.length - 1];
    if (cur && z.y - cur[0].y <= 28) cur.push(z);
    else rows.push([z]);
  }
  return rows.flatMap((r) => r.sort((a, b) => a.x - b.x));
}

function computeZoneStats(sorted: StageEvent[], actors: StageActor[], zones: StageZone[]) {
  const stats = new Map<string, ZoneStats>();
  for (const z of zones) {
    stats.set(z.id, { maxG: 0, maxV: 0, maxGChars: 0, valLabels: new Set(), maxCarryChars: 0 });
  }
  const actorById = new Map(actors.map((a) => [a.id, a]));
  const times = [...new Set([0, ...sorted.map((e) => e.at)])];
  let hasClock = false;
  for (const t of times) {
    const w = worldAt(sorted, actors, t);
    if (w.clock) hasClock = true;
    const gCounts = new Map<string, number>();
    const vCounts = new Map<string, number>();
    for (const [id, p] of w.placed) {
      if (!p.zone) continue;
      const st = stats.get(p.zone);
      const a = actorById.get(id);
      if (!st || !a) continue;
      if ((a.kind ?? "g") === "value") {
        vCounts.set(p.zone, (vCounts.get(p.zone) ?? 0) + 1);
        st.valLabels.add(a.label);
      } else {
        gCounts.set(p.zone, (gCounts.get(p.zone) ?? 0) + 1);
        if (a.label.length > st.maxGChars) st.maxGChars = a.label.length;
        if (p.carry && p.carry.length > st.maxCarryChars) st.maxCarryChars = p.carry.length;
      }
    }
    for (const [zid, c] of gCounts) {
      const st = stats.get(zid);
      if (st && c > st.maxG) st.maxG = c;
    }
    for (const [zid, c] of vCounts) {
      const st = stats.get(zid);
      if (st && c > st.maxV) st.maxV = c;
    }
  }
  return { stats, hasClock };
}

function buildNarrowLayout(
  zones: StageZone[],
  stats: Map<string, ZoneStats>,
  hasClock: boolean,
  fs: number,
) {
  const ordered = readingOrder(zones);
  const charW = fs * 0.62;
  const lineH = fs * 1.25;

  const wantsFull = (z: StageZone) => {
    const st = stats.get(z.id);
    if (!st) return false;
    const maxValChars = [...st.valLabels].reduce((m, s) => Math.max(m, s.length), 0);
    if (st.maxG >= 5 || st.maxV >= 5) return true;
    if (z.w >= 600) return true;
    if (z.w >= 540 && (st.maxG + st.maxV >= 3 || maxValChars >= 22)) return true;
    return false;
  };

  // Group into rows of 2 (235 wide) or 1 full-width (480 wide).
  const rows: StageZone[][] = [];
  let pending: StageZone | null = null;
  for (const z of ordered) {
    if (wantsFull(z)) {
      if (pending) {
        rows.push([pending]);
        pending = null;
      }
      rows.push([z]);
    } else if (pending) {
      rows.push([pending, z]);
      pending = null;
    } else {
      pending = z;
    }
  }
  if (pending) rows.push([pending]);

  const measureZone = (z: StageZone, zw: number): { neededH: number; metrics: NarrowMetrics } => {
    const st = stats.get(z.id) ?? { maxG: 0, maxV: 0, maxGChars: 0, valLabels: new Set<string>(), maxCarryChars: 0 };
    const innerW = zw - 22;
    const charsPerLine = Math.max(8, Math.floor(innerW / charW));
    const lLines = countLines(z.label, charsPerLine);
    const sLines = z.sub ? countLines(z.sub, charsPerLine) : 0;
    const headH = 9 + lLines * lineH + (sLines > 0 ? 3 + sLines * lineH : 0) + 10;

    // Gopher metrics
    const gLabelLines = Math.max(1, countLines("M".repeat(st.maxGChars), Math.max(6, Math.floor((zw - 24) / charW))));
    const carryMaxW = Math.min(205, zw - 16);
    const carryW = st.maxCarryChars > 0 ? Math.min(carryMaxW, st.maxCarryChars * charW + 16) : 0;
    const carryLines =
      st.maxCarryChars > 0 ? countLines("M".repeat(st.maxCarryChars), Math.max(6, Math.floor((carryMaxW - 14) / charW))) : 0;
    const carryH = carryLines > 0 ? Math.ceil(carryLines * lineH + 12) : 0;
    const gItemW = Math.min(zw - 16, Math.max(58, st.maxGChars * charW + 18, carryW));
    const gStep = Math.min(zw - 12, Math.max(84, Math.ceil(gItemW + 10)));
    const gCols = Math.max(1, Math.floor((zw - 12) / gStep));
    const gRows = st.maxG > 0 ? Math.ceil(st.maxG / gCols) : 0;
    const gLabelH = Math.ceil(gLabelLines * lineH + 4);
    const gActorH = 42 + gLabelH;
    const gBottom = Math.ceil(gActorH * 0.4 + 6);
    const gTopAbove = Math.ceil(gActorH * 0.64 + carryH + 6);
    const gRowH = gActorH + carryH + 10;
    const gAreaH = gRows > 0 ? gBottom + (gRows - 1) * gRowH + gTopAbove : 0;

    // Value chip metrics
    const maxChipInnerW = zw - 30;
    const maxChipCharsPerLine = Math.max(6, Math.floor(maxChipInnerW / charW));
    let maxValChars = 0;
    let maxChipLines = 1;
    for (const lbl of st.valLabels) {
      if (lbl.length > maxValChars) maxValChars = lbl.length;
      const cl = countLines(lbl, maxChipCharsPerLine);
      if (cl > maxChipLines) maxChipLines = cl;
    }
    const estChipW = Math.min(zw - 16, Math.max(54, maxValChars * charW + 20));
    const canTwo = maxChipLines === 1 && estChipW + 10 <= (zw - 12) / 2;
    const vStep = canTwo ? Math.max(96, Math.ceil(estChipW + 10)) : zw - 12;
    const vCols = canTwo ? Math.max(1, Math.floor((zw - 12) / vStep)) : 1;
    const vRows = st.maxV > 0 ? Math.ceil(st.maxV / vCols) : 0;
    const vChipH = Math.ceil(maxChipLines * lineH + 10);
    const vRowH = vChipH + 8;
    const vAreaH = vRows > 0 ? vRows * vRowH + 8 : 0;

    let bodyH = 42;
    if (gRows > 0 && vRows > 0) bodyH = gAreaH + 8 + vAreaH;
    else if (gRows > 0) bodyH = gAreaH;
    else if (vRows > 0) bodyH = vAreaH + 10;

    return {
      neededH: Math.ceil(headH + bodyH),
      metrics: { gStep, gCols, gRowH, gBottom, vStep, vCols, vChipH, vRowH },
    };
  };

  const outZones: StageZone[] = [];
  const metrics = new Map<string, NarrowMetrics>();
  let y = NARROW_GAP;

  for (const row of rows) {
    const isSingle = row.length === 1;
    const zw = isSingle ? NARROW_FULL_W : NARROW_COL_W;
    const measured = row.map((z) => ({ z, ...measureZone(z, zw) }));
    const rowH = Math.max(NARROW_MIN_H, ...measured.map((m) => m.neededH));
    measured.forEach((m, idx) => {
      const x = isSingle ? NARROW_GAP : NARROW_GAP + idx * (NARROW_COL_W + NARROW_GAP);
      outZones.push({ ...m.z, x, y, w: zw, h: rowH });
      metrics.set(m.z.id, m.metrics);
    });
    y += rowH + NARROW_GAP;
  }

  return {
    zones: outZones,
    metrics,
    height: y + (hasClock ? 36 : 4),
  };
}

function narrowSlot(
  z: StageZone,
  m: NarrowMetrics,
  i: number,
  n: number,
  kind: "g" | "value",
  gCountNow: number,
) {
  const cx = z.x + z.w / 2;
  if (kind === "g") {
    const lane = z.y + z.h - m.gBottom;
    const row = Math.floor(i / m.gCols);
    const col = i % m.gCols;
    const inRow = Math.min(m.gCols, n - row * m.gCols);
    const x0 = cx - ((inRow - 1) * m.gStep) / 2;
    return { x: x0 + col * m.gStep, y: lane - row * m.gRowH };
  }
  const gRowsNow = gCountNow > 0 ? Math.ceil(gCountNow / m.gCols) : 0;
  const vBase =
    gRowsNow > 0
      ? z.y + z.h - m.gBottom - (gRowsNow - 1) * m.gRowH - (m.gRowH * 0.68) - 8 - m.vChipH / 2
      : z.y + z.h - 14 - m.vChipH / 2;
  const row = Math.floor(i / m.vCols);
  const col = i % m.vCols;
  const inRow = Math.min(m.vCols, n - row * m.vCols);
  const x0 = cx - ((inRow - 1) * m.vStep) / 2;
  return { x: x0 + col * m.vStep, y: vBase - row * m.vRowH };
}

export function RuntimeStage({
  title,
  kicker = "runtime",
  zones,
  actors,
  events,
  width = 760,
  height = 452,
  keepLayout = false,
  caption,
}: {
  title: string;
  kicker?: string;
  zones: StageZone[];
  actors: StageActor[];
  events: StageEvent[];
  width?: number;
  height?: number;
  /** Keep the desktop zone layout on phones (for stacks/timelines that lose meaning if reflowed). */
  keepLayout?: boolean;
  caption?: string;
}) {
  const sorted = useMemo(() => [...events].sort((a, b) => a.at - b.at), [events]);
  const end = (sorted[sorted.length - 1]?.at ?? 0) + MOVE + 0.6;
  const [t, setT] = useState(0);
  const [playing, setPlaying] = useState(false);
  const [speed, setSpeed] = useState<(typeof SPEEDS)[number]>(1);
  const [boxW, setBoxW] = useState(width);
  const [reduced, setReduced] = useState(false);
  const wrap = useRef<HTMLDivElement>(null);
  const raf = useRef<number | null>(null);

  useEffect(() => {
    setReduced(window.matchMedia("(prefers-reduced-motion: reduce)").matches);
    const el = wrap.current;
    if (!el) return;
    const sync = (w: number) => {
      if (w > 0) setBoxW(w);
    };
    sync(el.clientWidth);
    const ro = new ResizeObserver(([entry]) => sync(entry.contentRect.width));
    ro.observe(el);
    return () => ro.disconnect();
  }, [width]);

  // The clock. Stage seconds advance with real time × speed.
  useEffect(() => {
    if (!playing) return;
    let last = performance.now();
    const tick = (now: number) => {
      const dt = ((now - last) / 1000) * speed;
      last = now;
      setT((cur) => {
        const next = cur + dt;
        if (next >= end) {
          setPlaying(false);
          return end;
        }
        return next;
      });
      raf.current = requestAnimationFrame(tick);
    };
    raf.current = requestAnimationFrame(tick);
    return () => {
      if (raf.current) cancelAnimationFrame(raf.current);
    };
  }, [playing, speed, end]);

  const reflow = !keepLayout && width > NARROW_STAGE_W && boxW > 0 && boxW < NARROW_BREAKPOINT;
  const stageW = reflow ? NARROW_STAGE_W : width;
  const scale = boxW > 0 ? Math.min(1, boxW / stageW) : 1;
  const narrowFs = reflow ? Math.max(11.5, Math.ceil((11.4 / Math.max(0.5, scale)) * 2) / 2) : 11;

  const zoneStats = useMemo(() => computeZoneStats(sorted, actors, zones), [sorted, actors, zones]);
  const narrowSpec = useMemo(
    () => (reflow ? buildNarrowLayout(zones, zoneStats.stats, zoneStats.hasClock, narrowFs) : null),
    [reflow, zones, zoneStats, narrowFs],
  );

  const activeZones = narrowSpec ? narrowSpec.zones : zones;
  const stageH = narrowSpec ? narrowSpec.height : height;

  const w = worldAt(sorted, actors, t);
  const zoneById = new Map(activeZones.map((z) => [z.id, z]));
  const actorKind = new Map(actors.map((a) => [a.id, a.kind ?? "g"]));

  // Group by zone in arrival order, so queues form (and shuffle) naturally.
  const byZone = new Map<string, string[]>();
  const byZoneG = new Map<string, string[]>();
  const byZoneV = new Map<string, string[]>();
  for (const [id, p] of w.placed) {
    if (!p.zone) continue;
    const list = byZone.get(p.zone) ?? [];
    list.push(id);
    byZone.set(p.zone, list);
    const kindMap = actorKind.get(id) === "value" ? byZoneV : byZoneG;
    const klist = kindMap.get(p.zone) ?? [];
    klist.push(id);
    kindMap.set(p.zone, klist);
  }
  const byOrder = (a: string, b: string) => w.placed.get(a)!.order - w.placed.get(b)!.order;
  for (const list of byZone.values()) list.sort(byOrder);
  for (const list of byZoneG.values()) list.sort(byOrder);
  for (const list of byZoneV.values()) list.sort(byOrder);

  const posOf = (zoneId: string, id: string, kind: "g" | "value") => {
    const z = zoneById.get(zoneId);
    if (!z) return null;
    if (narrowSpec) {
      const m = narrowSpec.metrics.get(zoneId);
      if (!m) return null;
      const list = (kind === "value" ? byZoneV : byZoneG).get(zoneId) ?? [id];
      const gCount = byZoneG.get(zoneId)?.length ?? 0;
      return narrowSlot(z, m, Math.max(0, list.indexOf(id)), list.length, kind, gCount);
    }
    const list = byZone.get(zoneId) ?? [id];
    return slot(z, list.indexOf(id), list.length, kind);
  };

  const toggle = () => {
    if (t >= end) setT(0);
    setPlaying((p) => !p);
  };

  // Stop after each simultaneous or staggered wave has settled, without skipping any note.
  const atGroups: { at: number; hasNote: boolean }[] = [];
  for (const event of sorted) {
    const last = atGroups[atGroups.length - 1];
    if (last && last.at === event.at) {
      if (event.note !== undefined) last.hasNote = true;
    } else {
      atGroups.push({ at: event.at, hasNote: event.note !== undefined });
    }
  }
  const stops: number[] = [0];
  let waveHasNote = false;
  for (let i = 0; i < atGroups.length; i++) {
    const g = atGroups[i];
    if (g.at > 0 && g.hasNote) waveHasNote = true;
    const next = atGroups[i + 1];
    const settledBeforeNext = !next || next.at >= g.at + MOVE;
    const noteWouldBeReplaced = Boolean(next && next.hasNote && waveHasNote);
    if (settledBeforeNext || noteWouldBeReplaced) {
      const stop = Math.max(0, Math.min(g.at + MOVE, (next?.at ?? end + 0.001) - 0.001, end));
      if (stop > stops[stops.length - 1] + 0.001) stops.push(stop);
      waveHasNote = false;
    }
  }
  const previousStop = [...stops].reverse().find((stop) => stop < t - 0.001) ?? 0;
  const nextStop = stops.find((stop) => stop > t + 0.001) ?? end;

  return (
    <figure className="rst">
      <div className="anim-head">
        <span className="anim-kicker">{kicker}</span>
        <span className="anim-title">{title}</span>
        <div className="anim-ctrls">
          <button
            className="anim-btn"
            onClick={() => setSpeed(SPEEDS[(SPEEDS.indexOf(speed) + 1) % SPEEDS.length])}
            aria-label="Playback speed"
            title="Playback speed"
          >
            {speed === 0.5 ? "½×" : `${speed}×`}
          </button>
          <button className="anim-btn" onClick={() => { setPlaying(false); setT(0); }} aria-label="Restart" title="Restart">
            <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.2" strokeLinecap="round" strokeLinejoin="round">
              <path d="M3 12a9 9 0 1 0 9-9 9.75 9.75 0 0 0-6.74 2.74L3 8" />
              <path d="M3 3v5h5" />
            </svg>
          </button>
          <button type="button" className="anim-btn" disabled={t === 0} aria-label="Previous event" onClick={() => { setPlaying(false); setT(previousStop); }}>Back</button>
          <button type="button" className="anim-btn" disabled={t >= end} aria-label="Next event" onClick={() => { setPlaying(false); setT(nextStop); }}>Step</button>
          <button className="anim-btn anim-play" onClick={toggle}>
            {playing ? "Pause" : t >= end ? "Replay" : t > 0 ? "Resume" : "Play"}
          </button>
        </div>
      </div>

      <div className="rst-viewport" ref={wrap} style={{ height: stageH * scale }}>
        <div
          className={`rst-world ${reflow ? "rst-narrow" : ""}`}
          style={{ width: stageW, height: stageH, transform: `scale(${scale})`, ...(reflow ? { "--rst-fs": `${narrowFs}px` } : {}) } as CSSProperties}
        >
          {activeZones.map((z) => (
            <div
              key={z.id}
              className={`rst-zone ${z.kind ?? "plain"} ${w.hot.includes(z.id) ? "hot" : ""} ${
                z.kind === "cpu" && (byZone.get(z.id)?.length ?? 0) > 0 ? "busy" : ""
              }`}
              style={{ left: z.x, top: z.y, width: z.w, height: z.h }}
            >
              <div className="rst-zhead">
                <span className="rst-zlabel">{z.label}</span>
                {z.sub && <span className="rst-zsub">{z.sub}</span>}
              </div>
            </div>
          ))}

          {actors.map((a) => {
            const p = w.placed.get(a.id);
            if (!p || !p.zone) return null;
            const kind = a.kind ?? "g";
            const target = posOf(p.zone, a.id, kind);
            if (!target) return null;
            const tz = zoneById.get(p.zone);
            // Travel: glide from where it was (slot at departure) along an arc.
            let x = target.x;
            let y = target.y;
            const k = reduced ? 1 : Math.min(1, Math.max(0, (t - p.since) / MOVE));
            if (k < 1 && p.from) {
              const fz = zoneById.get(p.from);
              if (fz) {
                const fm = narrowSpec?.metrics.get(p.from);
                const start = fm ? narrowSlot(fz, fm, 0, 1, kind, 0) : slot(fz, 0, 1, kind);
                const e = k < 0.5 ? 2 * k * k : 1 - Math.pow(-2 * k + 2, 2) / 2; // easeInOutQuad
                x = start.x + (target.x - start.x) * e;
                y = start.y + (target.y - start.y) * e - Math.sin(Math.PI * k) * 46; // the arc
              }
            }
            const moving = k < 1 && Boolean(p.from);
            if (kind === "value") {
              return (
                <span
                  key={a.id}
                  className={`rst-value ${moving ? "moving" : ""}`}
                  style={{
                    transform: `translate(${x}px, ${y}px) translate(-50%, -50%)`,
                    ...(reflow && tz ? { maxWidth: tz.w - 16 } : {}),
                  }}
                >
                  {a.label}
                </span>
              );
            }
            const pose: GopherPose = moving
              ? p.carry ? "carry" : "run"
              : p.state === "running" ? (p.carry ? "carry" : "run")
              : p.state === "parked" ? "blocked"
              : p.state === "sleeping" ? "sleep"
              : p.state === "done" ? "happy"
              : "idle";
            const gstate: GopherState =
              p.state === "running" ? "active" : p.state === "parked" ? "warn" : p.state === "done" ? "done" : "idle";
            return (
              <div
                key={a.id}
                className={`rst-actor ${p.state} ${moving ? "moving" : ""}`}
                style={{
                  transform: `translate(${x}px, ${y}px) translate(-50%, -62%)`,
                  ...(reflow && tz ? { maxWidth: tz.w - 12 } : {}),
                }}
              >
                <Gopher pose={pose} state={gstate} size={40} role={a.role} tag={a.tag} payload={p.carry ?? undefined} title={a.label} />
                <span className="rst-alabel">{a.label}</span>
              </div>
            );
          })}

          {w.clock && <span className="rst-clock">{w.clock}</span>}
        </div>
      </div>

      <div className={`anim-note anim-beat-${w.beat ?? "neutral"}`}>
        <span className="anim-frameno">{t.toFixed(1)}s</span>
        <span>{w.note || "Press Play. Everything on this stage moves on one clock, so watch several gophers at once."}</span>
      </div>
      <div className="rst-scrub">
        <input
          type="range"
          min={0}
          max={end}
          step={0.01}
          value={t}
          aria-label="Scrub the timeline"
          onChange={(e) => {
            setPlaying(false);
            setT(Number(e.target.value));
          }}
        />
        <div className="rst-ticks" aria-hidden>
          {sorted.filter((e) => e.note).map((e, i) => (
            <button
              key={i}
              className={`rst-tick ${e.at <= t ? "past" : ""} ${e.beat ?? ""}`}
              style={{ left: `${(e.at / end) * 100}%` }}
              onClick={() => {
                setPlaying(false);
                setT(e.at + MOVE);
              }}
              title={e.note}
              tabIndex={-1}
            />
          ))}
        </div>
      </div>
      {caption && <figcaption className="anim-cap">{caption}</figcaption>}
    </figure>
  );
}
