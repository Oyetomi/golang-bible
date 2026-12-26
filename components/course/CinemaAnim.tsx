"use client";

import { useEffect, useMemo, useRef, useState, type CSSProperties } from "react";
import { Gopher, type GopherPose, type GopherRole, type GopherState } from "./Gopher";

/* ════════════════════════════════════════════════════════════════════
   CinemaAnim — the booking chapter's world, drawn as a cinema.

   One or more auditoriums (halls) with a curved screen and a real seat
   grid; a lobby where gopher customers wait; a payment desk. A script of
   timed events moves customers to seats, changes seat states (held with a
   draining countdown ring, booked, a red "sold twice" clash), puts speech
   bubbles over customers and banners over halls ("fatal error: …").

   Several halls side by side model replicas: each is that replica's own
   idea of the seat map. The same clock / scrubber model as RuntimeStage:
   the world at time t is a pure function of the script, so it rewinds.
   ════════════════════════════════════════════════════════════════════ */

export type CinemaSeatState = "free" | "held" | "booked" | "clash";

export type CinemaCustomer = { id: string; label: string; role?: GopherRole; look?: "pink" };

export type CinemaHall = { label: string; sub?: string };

export type CinemaEvent = {
  at: number;
  note?: string;
  beat?: "problem" | "solution" | "neutral";
  clock?: string;
  /* move a customer: "lobby", "pay", "" (leave), or a seat "A7" / "A7@1" (hall 1) */
  who?: string;
  to?: string;
  say?: string | null; // speech bubble over the customer (null clears)
  mood?: "ok" | "bad" | "wait"; // tints the customer
  /* change a seat */
  seat?: string; // "A7" or "A7@1"
  state?: CinemaSeatState;
  by?: string; // shown as the holder's initial, in the seat's tooltip
  ttl?: number; // stage seconds a hold lasts: draws a draining ring
  /* hall banner */
  hall?: number;
  banner?: string | null;
};

const MOVE = 0.6;
const SPEEDS = [1, 0.5, 2] as const;
const W = 760;
const NARROW_W = 500;
const NARROW_BP = 560;
const NARROW_PAD = 10;
const NARROW_GAP = 12;
const NARROW_FULL = NARROW_W - NARROW_PAD * 2; // 480

type Seat = { state: CinemaSeatState; by?: string; since: number; ttl?: number };
type Cust = { to: string; from: string | null; since: number; say: string | null; mood?: string; order: number };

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
      } else cur = word.length;
    } else if (cur + 1 + word.length <= cap) {
      cur += 1 + word.length;
    } else {
      lines++;
      if (word.length > cap) {
        lines += Math.floor((word.length - 1) / cap);
        cur = ((word.length - 1) % cap) + 1;
      } else cur = word.length;
    }
  }
  return lines;
}

type PlaceStats = { maxCount: number; maxSay: number; maxName: number };
type HallStats = { maxBanner: number; maxRow0Say: number; maxRow0SpeakClash: number };
type CinemaStats = {
  halls: HallStats[];
  lobby: PlaceStats;
  pay: PlaceStats;
  hasClock: boolean;
};

function computeCinemaStats(
  sorted: CinemaEvent[],
  halls: CinemaHall[],
  customers: CinemaCustomer[],
): CinemaStats {
  const hallStats: HallStats[] = halls.map(() => ({ maxBanner: 0, maxRow0Say: 0, maxRow0SpeakClash: 0 }));
  const lobby: PlaceStats = { maxCount: 0, maxSay: 0, maxName: 0 };
  const pay: PlaceStats = { maxCount: 0, maxSay: 0, maxName: 0 };
  let hasClock = false;
  const custName = new Map(customers.map((c) => [c.id, c.label]));
  const times = [...new Set([0, ...sorted.map((e) => e.at)])];

  for (const t of times) {
    const w = worldAt(sorted, t);
    if (w.clock) hasClock = true;
    for (const [hi, b] of w.banners) {
      if (hallStats[hi] && b.length > hallStats[hi].maxBanner) hallStats[hi].maxBanner = b.length;
    }
    let lCnt = 0;
    let pCnt = 0;
    const seatSpeakers = new Map<string, number>();
    for (const [cid, c] of w.cust) {
      if (!c.to) continue;
      const nLen = custName.get(cid)?.length ?? 0;
      const sLen = c.say?.length ?? 0;
      if (c.to === "lobby") {
        lCnt++;
        if (nLen > lobby.maxName) lobby.maxName = nLen;
        if (sLen > lobby.maxSay) lobby.maxSay = sLen;
      } else if (c.to === "pay") {
        pCnt++;
        if (nLen > pay.maxName) pay.maxName = nLen;
        if (sLen > pay.maxSay) pay.maxSay = sLen;
      } else if (sLen > 0) {
        const { id: seatId, hall } = parseSeat(c.to);
        const row = seatId.charCodeAt(0) - 65;
        if (row === 0 && hallStats[hall]) {
          if (sLen > hallStats[hall].maxRow0Say) hallStats[hall].maxRow0Say = sLen;
          const k = `${hall}:${seatId}`;
          const cnt = (seatSpeakers.get(k) ?? 0) + 1;
          seatSpeakers.set(k, cnt);
          if (cnt > hallStats[hall].maxRow0SpeakClash) hallStats[hall].maxRow0SpeakClash = cnt;
        }
      }
    }
    if (lCnt > lobby.maxCount) lobby.maxCount = lCnt;
    if (pCnt > pay.maxCount) pay.maxCount = pCnt;
  }
  return { halls: hallStats, lobby, pay, hasClock };
}

type Rect = { x: number; y: number; w: number; h: number };
type CrowdMetrics = { cols: number; step: number; rowH: number; bottomPad: number; margin: number };
type HallNarrow = {
  rect: Rect;
  screenTop: number;
  screenH: number;
  gridTop: number;
  seatStep: number;
  seatSize: number;
  gridW: number;
};

type CinemaNarrowLayout = {
  halls: HallNarrow[];
  lobbyRect: Rect;
  lobbyMetrics: CrowdMetrics;
  payRect: Rect | null;
  payMetrics: CrowdMetrics;
  height: number;
};

function buildCinemaNarrow(
  halls: CinemaHall[],
  rows: number,
  cols: number,
  pay: boolean,
  stats: CinemaStats,
  fs: number,
): CinemaNarrowLayout {
  const charW = fs * 0.62;
  const lineH = fs * 1.24;

  const measureCrowd = (st: PlaceStats, boxW: number): { bodyH: number; metrics: CrowdMetrics } => {
    const maxSayW = Math.min(205, boxW - 16);
    const nameW = Math.min(boxW - 16, Math.max(52, st.maxName * charW + 18));
    const sayW = st.maxSay > 0 ? Math.min(maxSayW, st.maxSay * charW + 22) : 0;
    const itemW = Math.min(boxW - 14, Math.max(58, nameW, sayW));
    const step = Math.min(boxW - 14, Math.max(88, Math.ceil(itemW + 12)));
    const margin = Math.min(boxW / 2 - 4, Math.max(38, Math.ceil(itemW / 2 + 8)));
    const usableW = Math.max(0, boxW - margin * 2);
    const cCols = Math.max(1, Math.floor(usableW / step) + 1);
    const cRows = st.maxCount > 0 ? Math.ceil(st.maxCount / cCols) : 0;

    const nameLines = Math.max(1, countLines("M".repeat(st.maxName), Math.max(6, Math.floor((Math.min(180, boxW - 16) - 12) / charW))));
    const nameH = Math.ceil(nameLines * lineH + 4);
    const sayLines = st.maxSay > 0 ? countLines("M".repeat(st.maxSay), Math.max(6, Math.floor((maxSayW - 16) / charW))) : 0;
    const sayH = sayLines > 0 ? Math.ceil(sayLines * lineH + 10) : 0;

    const actorBaseH = 38 + nameH;
    const bottomPad = Math.ceil(actorBaseH * 0.24 + 8);
    const aboveY = Math.ceil(actorBaseH * 0.8 + sayH + 8);
    const rowH = actorBaseH + sayH + 10;
    const bodyH = cRows > 0 ? bottomPad + (cRows - 1) * rowH + aboveY : 48;
    return { bodyH, metrics: { cols: cCols, step, rowH, bottomPad, margin } };
  };

  let y = NARROW_PAD;
  const hallLayouts: HallNarrow[] = [];
  const seatStep = Math.min(54, Math.floor((NARROW_FULL - 24) / cols));
  const seatSize = seatStep - 6;
  const gridW = seatStep * cols;
  const screenH = 30;

  halls.forEach((h, hi) => {
    const hs = stats.halls[hi];
    const innerChars = Math.max(10, Math.floor((NARROW_FULL - 24) / charW));
    const lLines = countLines(h.label, innerChars);
    const sLines = h.sub ? countLines(h.sub, innerChars) : 0;
    const headH = 8 + lLines * lineH + (sLines > 0 ? 2 + sLines * lineH : 0) + 6;
    const screenTop = Math.ceil(headH);
    const row0SayLines = hs.maxRow0Say > 0 ? countLines("M".repeat(hs.maxRow0Say), Math.max(8, Math.floor(190 / charW))) : 0;
    const row0BubbleExtra =
      row0SayLines > 0 ? Math.ceil((row0SayLines * lineH + 12) * Math.max(1, hs.maxRow0SpeakClash) + 6) : 0;
    const gridTop = Math.ceil(screenTop + Math.max(screenH + 8, row0BubbleExtra + 22));
    const bannerLines = hs.maxBanner > 0 ? countLines("M".repeat(hs.maxBanner), Math.max(12, Math.floor((NARROW_FULL - 36) / charW))) : 0;
    const bottomSpace = bannerLines > 0 ? Math.ceil(bannerLines * lineH + 26) : 20;
    const hallH = gridTop + rows * seatStep + bottomSpace;
    hallLayouts.push({
      rect: { x: NARROW_PAD, y, w: NARROW_FULL, h: hallH },
      screenTop,
      screenH,
      gridTop,
      seatStep,
      seatSize,
      gridW,
    });
    y += hallH + NARROW_GAP;
  });

  // Lobby (full width)
  const lHeadH = Math.ceil(8 + lineH + 8);
  const lCrowd = measureCrowd(stats.lobby, NARROW_FULL);
  const lobbyH = Math.max(94, Math.ceil(lHeadH + lCrowd.bodyH));
  const lobbyRect: Rect = { x: NARROW_PAD, y, w: NARROW_FULL, h: lobbyH };
  y += lobbyH + NARROW_GAP;

  // Payment desk (full width below lobby, when enabled)
  let payRect: Rect | null = null;
  const pCrowd = measureCrowd(stats.pay, NARROW_FULL);
  if (pay) {
    const pHeadH = Math.ceil(8 + lineH + 8);
    const payH = Math.max(94, Math.ceil(pHeadH + pCrowd.bodyH));
    payRect = { x: NARROW_PAD, y, w: NARROW_FULL, h: payH };
    y += payH + NARROW_GAP;
  }

  return {
    halls: hallLayouts,
    lobbyRect,
    lobbyMetrics: lCrowd.metrics,
    payRect,
    payMetrics: pCrowd.metrics,
    height: y + (stats.hasClock ? 38 : 2),
  };
}

function crowdPos(rect: Rect, m: CrowdMetrics, k: number, total: number): { x: number; y: number } {
  const row = Math.floor(k / m.cols);
  const col = k % m.cols;
  const inRow = Math.min(m.cols, total - row * m.cols);
  const cx = rect.x + rect.w / 2;
  const span = inRow > 1 ? Math.min((inRow - 1) * m.step, Math.max(0, rect.w - m.margin * 2)) : 0;
  const gap = inRow > 1 ? span / (inRow - 1) : 0;
  const x = cx - span / 2 + col * gap;
  const y = rect.y + rect.h - m.bottomPad - row * m.rowH;
  return { x, y };
}

function parseSeat(s: string): { id: string; hall: number } {
  const [id, h] = s.split("@");
  return { id, hall: h ? Number(h) : 0 };
}

function worldAt(events: CinemaEvent[], t: number) {
  const seats = new Map<string, Seat>();
  const cust = new Map<string, Cust>();
  const banners = new Map<number, string>();
  let note = "";
  let beat: CinemaEvent["beat"] = "neutral";
  let clock = "";
  let stamp = 0;
  for (const e of events) {
    if (e.at > t) break;
    if (e.note !== undefined) {
      note = e.note;
      beat = e.beat ?? "neutral";
    }
    if (e.clock !== undefined) clock = e.clock;
    if (e.seat) {
      const { id, hall } = parseSeat(e.seat);
      seats.set(`${hall}:${id}`, { state: e.state ?? "held", by: e.by, since: e.at, ttl: e.ttl });
    }
    if (e.hall !== undefined && e.banner !== undefined) {
      if (e.banner === null) banners.delete(e.hall);
      else banners.set(e.hall, e.banner);
    }
    if (e.who) {
      const prev = cust.get(e.who);
      const to = e.to ?? prev?.to ?? "lobby";
      const moved = to !== prev?.to;
      cust.set(e.who, {
        to,
        from: moved ? prev?.to ?? null : prev?.from ?? null,
        since: moved ? e.at : prev?.since ?? e.at,
        say: e.say !== undefined ? e.say : prev?.say ?? null,
        mood: e.mood ?? prev?.mood,
        order: moved ? ++stamp : prev?.order ?? ++stamp,
      });
    }
  }
  return { seats, cust, banners, note, beat, clock };
}

export function CinemaAnim({
  title,
  kicker = "cinema · live",
  halls = [{ label: "Screen 1" }],
  rows = 5,
  cols = 8,
  customers,
  events,
  noDesk = false,
  caption,
}: {
  title: string;
  kicker?: string;
  halls?: CinemaHall[];
  rows?: number;
  cols?: number;
  customers: CinemaCustomer[];
  events: CinemaEvent[];
  noDesk?: boolean; // hide the payment desk
  caption?: string;
}) {
  const pay = !noDesk;
  const sorted = useMemo(() => [...events].sort((a, b) => a.at - b.at), [events]);
  const end = (sorted[sorted.length - 1]?.at ?? 0) + MOVE + 0.8;
  const [t, setT] = useState(0);
  const [playing, setPlaying] = useState(false);
  const [speed, setSpeed] = useState<(typeof SPEEDS)[number]>(1);
  const [boxW, setBoxW] = useState(W);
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
  }, []);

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

  const narrow = boxW > 0 && boxW < NARROW_BP;
  const stageW = narrow ? NARROW_W : W;
  const scale = boxW > 0 ? Math.min(1, boxW / stageW) : 1;
  const narrowFs = narrow ? Math.max(11.5, Math.ceil((11.4 / Math.max(0.5, scale)) * 2) / 2) : 11;

  const stats = useMemo(() => computeCinemaStats(sorted, halls, customers), [sorted, halls, customers]);
  const nLayout = useMemo(
    () => (narrow ? buildCinemaNarrow(halls, rows, cols, pay, stats, narrowFs) : null),
    [narrow, halls, rows, cols, pay, stats, narrowFs],
  );

  // ── layout (desktop W × H) ──────────────────────────────────────────
  const n = halls.length;
  const gap = 14;
  const hallW = (W - 32 - gap * (n - 1)) / n;
  const seatStep = Math.min(40, (hallW - 28) / cols);
  const seatSize = seatStep - 5;
  const gridW = seatStep * cols;
  const hallTop = 16;
  const screenH = 46;
  const hallH = screenH + rows * seatStep + 50; // room under the seats for a banner
  const lobbyTop = hallTop + hallH + 16;
  const lobbyH = 118;
  const H = lobbyTop + lobbyH + 14;
  const payW = pay ? 210 : 0;
  const lobbyW = W - 32 - (pay ? payW + gap : 0);

  const stageH = nLayout ? nLayout.height : H;

  const hallX = (h: number) => 16 + h * (hallW + gap);
  const seatXY = (id: string, hall: number) => {
    const row = id.charCodeAt(0) - 65;
    const col = Number(id.slice(1)) - 1;
    if (nLayout) {
      const hl = nLayout.halls[hall] ?? nLayout.halls[0];
      const gx = hl.rect.x + (hl.rect.w - hl.gridW) / 2;
      const gy = hl.rect.y + hl.gridTop;
      return { x: gx + col * hl.seatStep + hl.seatStep / 2, y: gy + row * hl.seatStep + hl.seatStep / 2 };
    }
    const gx = hallX(hall) + (hallW - gridW) / 2;
    const gy = hallTop + screenH + 16;
    return { x: gx + col * seatStep + seatStep / 2, y: gy + row * seatStep + seatStep / 2 };
  };

  const w = worldAt(sorted, t);
  const gSize = narrow ? 36 : n > 1 ? 30 : 36;

  // Where a customer stands: lobby / pay slots by arrival order, or on a seat.
  const lobbyList = [...w.cust.entries()].filter(([, c]) => c.to === "lobby").sort((a, b) => a[1].order - b[1].order).map(([id]) => id);
  const payList = [...w.cust.entries()].filter(([, c]) => c.to === "pay").sort((a, b) => a[1].order - b[1].order).map(([id]) => id);
  const spotOf = (where: string | null, id: string): { x: number; y: number } | null => {
    if (!where) return null;
    if (where === "lobby") {
      const i = Math.max(0, lobbyList.indexOf(id));
      if (nLayout) return crowdPos(nLayout.lobbyRect, nLayout.lobbyMetrics, i, lobbyList.length);
      const step = Math.min(78, (lobbyW - 40) / Math.max(1, lobbyList.length));
      return { x: 16 + 30 + i * step + step / 2, y: lobbyTop + lobbyH - 30 };
    }
    if (where === "pay") {
      const i = Math.max(0, payList.indexOf(id));
      if (nLayout?.payRect) return crowdPos(nLayout.payRect, nLayout.payMetrics, i, payList.length);
      return { x: W - 16 - payW + 40 + i * 64, y: lobbyTop + lobbyH - 30 };
    }
    if (where === "") return null;
    const { id: seat, hall } = parseSeat(where);
    const p = seatXY(seat, hall);
    // Several customers at one seat crowd round it instead of stacking.
    const here = [...w.cust.entries()].filter(([, c]) => c.to === where).sort((a, b) => a[1].order - b[1].order).map(([cid]) => cid);
    const i = Math.max(0, here.indexOf(id));
    const curSeatSize = nLayout ? (nLayout.halls[hall]?.seatSize ?? seatSize) : seatSize;
    return { x: p.x + (i - (here.length - 1) / 2) * (gSize * 0.62), y: p.y + curSeatSize * 0.45 }; // sits on its own seat
  };

  // Stop after each simultaneous or staggered wave settles, without skipping any note.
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

  const toggle = () => {
    if (t >= end) setT(0);
    setPlaying((p) => !p);
  };

  return (
    <figure className="rst cin">
      <div className="anim-head">
        <span className="anim-kicker">{kicker}</span>
        <span className="anim-title">{title}</span>
        <div className="anim-ctrls">
          <button className="anim-btn" onClick={() => setSpeed(SPEEDS[(SPEEDS.indexOf(speed) + 1) % SPEEDS.length])} aria-label="Playback speed" title="Playback speed">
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

      <div className="rst-viewport cin-viewport" ref={wrap} style={{ height: stageH * scale }}>
        <div
          className={`rst-world ${narrow ? "cin-narrow" : ""}`}
          style={{ width: stageW, height: stageH, transform: `scale(${scale})`, ...(narrow ? { "--cin-fs": `${narrowFs}px` } : {}) } as CSSProperties}
        >
          {halls.map((h, hi) => {
            const hl = nLayout?.halls[hi];
            const rx = hl ? hl.rect.x : hallX(hi);
            const ry = hl ? hl.rect.y : hallTop;
            const rw = hl ? hl.rect.w : hallW;
            const rh = hl ? hl.rect.h : hallH;
            const sh = hl ? hl.screenH : screenH;
            const banner = w.banners.get(hi);
            return (
              <div key={hi} className={`cin-hall ${banner ? "alarm" : ""}`} style={{ left: rx, top: ry, width: rw, height: rh }}>
                <svg
                  className="cin-screen"
                  style={hl ? { position: "absolute", left: 0, top: hl.screenTop } : undefined}
                  width={rw}
                  height={sh}
                  viewBox={`0 0 ${rw} ${sh}`}
                  aria-hidden
                >
                  <path d={`M ${rw * 0.12} ${sh - 10} Q ${rw / 2} 6 ${rw * 0.88} ${sh - 10}`} fill="none" strokeWidth="4" strokeLinecap="round" />
                </svg>
                {narrow ? (
                  <div className="cin-hhead">
                    <span className="cin-hlabel">{h.label}</span>
                    {h.sub && <span className="cin-hsub">{h.sub}</span>}
                  </div>
                ) : (
                  <>
                    <span className="cin-hlabel">{h.label}</span>
                    {h.sub && <span className="cin-hsub">{h.sub}</span>}
                  </>
                )}
                {banner && <span className="cin-banner">{banner}</span>}
              </div>
            );
          })}

          {halls.flatMap((_, hi) => {
            const hl = nLayout?.halls[hi];
            const curSeatSize = hl ? hl.seatSize : seatSize;
            return Array.from({ length: rows * cols }, (_, k) => {
              const id = `${String.fromCharCode(65 + Math.floor(k / cols))}${(k % cols) + 1}`;
              const s = w.seats.get(`${hi}:${id}`);
              const state = s?.state ?? "free";
              const { x, y } = seatXY(id, hi);
              let ring: CSSProperties = {};
              let expired = false;
              if (s && state === "held" && s.ttl) {
                const left = Math.max(0, 1 - (t - s.since) / s.ttl);
                expired = left === 0;
                ring = { "--left": `${left * 360}deg` } as CSSProperties;
              }
              const shown = expired ? "free" : state;
              return (
                <div
                  key={`${hi}:${id}`}
                  className={`cin-seat ${shown} ${s?.ttl && !expired && state === "held" ? "timed" : ""}`}
                  style={{ left: x - curSeatSize / 2, top: y - curSeatSize / 2, width: curSeatSize, height: curSeatSize, ...ring }}
                  title={s?.by ? `${id}: ${shown} by ${s.by}` : `${id}: free`}
                >
                  <span className="cin-seat-id">{shown !== "free" && s?.by ? s.by[0].toUpperCase() : id}</span>
                  {shown === "clash" && <span className="cin-clash">×{s?.by?.split(",").length ?? 2}</span>}
                </div>
              );
            });
          })}

          {(() => {
            const lr = nLayout ? nLayout.lobbyRect : { x: 16, y: lobbyTop, w: lobbyW, h: lobbyH };
            const pr = nLayout?.payRect ?? { x: W - 16 - payW, y: lobbyTop, w: payW, h: lobbyH };
            return (
              <>
                <div className="cin-lobby" style={{ left: lr.x, top: lr.y, width: lr.w, height: lr.h }}>
                  <span className="cin-hlabel">lobby</span>
                </div>
                {pay && (
                  <div className="cin-pay" style={{ left: pr.x, top: pr.y, width: pr.w, height: pr.h }}>
                    <span className="cin-hlabel">payment desk</span>
                    <svg className="cin-card" width="34" height="24" viewBox="0 0 34 24" aria-hidden>
                      <rect x="1" y="1" width="32" height="22" rx="4" />
                      <rect x="1" y="6" width="32" height="4" className="stripe" />
                    </svg>
                  </div>
                )}
              </>
            );
          })()}

          {customers.map((c) => {
            const p = w.cust.get(c.id);
            if (!p) return null;
            const target = spotOf(p.to, c.id);
            if (!target) return null;
            let { x, y } = target;
            const k = reduced ? 1 : Math.min(1, Math.max(0, (t - p.since) / MOVE));
            const start = k < 1 ? spotOf(p.from, c.id) : null;
            if (start) {
              const e = k < 0.5 ? 2 * k * k : 1 - Math.pow(-2 * k + 2, 2) / 2;
              x = start.x + (target.x - start.x) * e;
              y = start.y + (target.y - start.y) * e - Math.sin(Math.PI * k) * 40;
            }
            const moving = Boolean(start);
            const seated = p.to !== "lobby" && p.to !== "pay";
            const pose: GopherPose = moving ? "run" : p.mood === "bad" ? "panic" : p.mood === "ok" ? "happy" : p.mood === "wait" ? "blocked" : seated ? "happy" : "idle";
            // Mood shows in the pose and the bubble; fur colour stays the customer's own.
            const gstate: GopherState = p.mood === "ok" ? "done" : p.mood === "wait" ? "warn" : seated ? "active" : "idle";

            // On narrow stages, keep speech bubbles inside [10, 490] and stagger clashing seat bubbles.
            let sayStyle: CSSProperties | undefined;
            if (narrow && p.say) {
              const estW = Math.min(205, p.say.length * (narrowFs * 0.62) + 20);
              const half = estW / 2;
              let dx = 0;
              if (x - half < NARROW_PAD) dx = NARROW_PAD - (x - half);
              else if (x + half > NARROW_W - NARROW_PAD) dx = NARROW_W - NARROW_PAD - (x + half);
              let extraBottom = 0;
              if (seated) {
                const speakersHere = [...w.cust.entries()]
                  .filter(([, oc]) => oc.to === p.to && Boolean(oc.say))
                  .sort((a, b) => a[1].order - b[1].order)
                  .map(([cid]) => cid);
                const si = speakersHere.indexOf(c.id);
                if (si > 0) extraBottom = si * Math.ceil(narrowFs * 1.45 + 14);
              }
              if (dx !== 0 || extraBottom !== 0) {
                sayStyle = {
                  ...(dx !== 0 ? { translate: `${Math.round(dx)}px 0` } : {}),
                  ...(extraBottom !== 0 ? { marginBottom: 2 + extraBottom } : {}),
                };
              }
            }
            return (
              <div
                key={c.id}
                className={`cin-cust ${moving ? "moving" : ""} ${seated ? "seated" : ""}`}
                style={{ transform: `translate(${x}px, ${y}px) translate(-50%, -78%)` }}
              >
                {p.say && (
                  <span className={`cin-say ${p.mood ?? ""}`} style={sayStyle}>
                    {p.say}
                  </span>
                )}
                <Gopher pose={pose} state={gstate} size={gSize} role={c.role ?? "banker"} look={c.look} title={c.label} />
                <span className="cin-name">{c.label}</span>
              </div>
            );
          })}

          {w.clock && <span className="rst-clock">{w.clock}</span>}
        </div>
      </div>

      <div className={`anim-note anim-beat-${w.beat ?? "neutral"}`}>
        <span className="anim-frameno">{t.toFixed(1)}s</span>
        <span>{w.note || "Press Play and watch the seats."}</span>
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
