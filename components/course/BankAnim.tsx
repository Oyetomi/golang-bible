"use client";

import { useEffect, useMemo, useRef, useState, type CSSProperties } from "react";
import { Gopher, type GopherPose, type GopherRole, type GopherState } from "./Gopher";

/* ════════════════════════════════════════════════════════════════════
   BankAnim — a bank hall: teller windows along the top, a queue rope in
   the middle, a vault of account jars on the right, and the street door.

   Customers (gophers) walk between the street, the queue, a teller
   window and the vault. Windows can be labelled (the CPUs a service has,
   "P0"…"P3"), reserved (a cap), or closed. Account jars show a balance
   that changes on the script's clock and can flash green (applied) or
   red (a lost update). Same continuous clock and scrubber as
   RuntimeStage and CinemaAnim.
   ════════════════════════════════════════════════════════════════════ */

export type BankCustomer = { id: string; label: string; role?: GopherRole; look?: "pink" };
export type BankWindow = { label: string; sub?: string };
export type BankAccount = { id: string; label: string; balance: string };

export type BankEvent = {
  at: number;
  note?: string;
  beat?: "problem" | "solution" | "neutral";
  clock?: string;
  /* move a customer: "street", "queue", "w0".."wN" (teller window), "vault", "" (gone) */
  who?: string;
  to?: string;
  say?: string | null;
  mood?: "ok" | "bad" | "wait" | null; // null clears it
  carry?: string | null; // a slip the customer holds ("+1¢", "login")
  /* an account jar */
  account?: string;
  balance?: string;
  flash?: "ok" | "bad" | null;
  /* a teller window */
  window?: number;
  state?: "open" | "reserved" | "closed";
  tag?: string | null; // small label under the window ("logins only")
  banner?: string | null; // over the whole hall
};

const MOVE = 0.6;
const SPEEDS = [1, 0.5, 2] as const;
const W = 760;
const H = 430;
const NARROW_W = 500;
const NARROW_BP = 560;
const NARROW_PAD = 10;
const NARROW_GAP = 10;
const NARROW_FULL = NARROW_W - NARROW_PAD * 2; // 480
const NARROW_COL = (NARROW_FULL - NARROW_GAP) / 2; // 235

type Cust = { to: string; from: string | null; since: number; say: string | null; mood?: string; carry: string | null; order: number };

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

type PlaceStats = { maxCount: number; maxSay: number; maxCarry: number; maxName: number };
type BankStats = {
  win: PlaceStats[];
  winHasTag: boolean[];
  queue: PlaceStats;
  street: PlaceStats;
  vault: PlaceStats;
  maxBanner: number;
  maxAccLabel: number;
  maxAccBal: number;
  hasClock: boolean;
};

function emptyPlace(): PlaceStats {
  return { maxCount: 0, maxSay: 0, maxCarry: 0, maxName: 0 };
}

function computeBankStats(
  sorted: BankEvent[],
  windows: BankWindow[],
  accounts: BankAccount[],
  customers: BankCustomer[],
): BankStats {
  const win = windows.map(() => emptyPlace());
  const winHasTag = windows.map(() => false);
  const queue = emptyPlace();
  const street = emptyPlace();
  const vault = emptyPlace();
  let maxBanner = 0;
  let maxAccLabel = accounts.reduce((m, a) => Math.max(m, a.label.length), 0);
  let maxAccBal = accounts.reduce((m, a) => Math.max(m, a.balance.length), 0);
  let hasClock = false;

  const custName = new Map(customers.map((c) => [c.id, c.label]));
  const times = [...new Set([0, ...sorted.map((e) => e.at)])];

  const slotOf = (where: string): PlaceStats | null => {
    if (where === "queue") return queue;
    if (where === "street") return street;
    if (where === "vault") return vault;
    if (where.startsWith("w")) {
      const idx = Number(where.slice(1));
      return win[idx] ?? null;
    }
    return null;
  };

  for (const t of times) {
    const w = worldAt(sorted, accounts, t);
    if (w.clock) hasClock = true;
    if (w.banner && w.banner.length > maxBanner) maxBanner = w.banner.length;
    for (const [wi, wst] of w.win) {
      if (wst.tag && winHasTag[wi] !== undefined) winHasTag[wi] = true;
    }
    for (const b of w.bal.values()) {
      if (b.balance.length > maxAccBal) maxAccBal = b.balance.length;
    }
    const counts = new Map<string, number>();
    for (const [cid, c] of w.cust) {
      if (!c.to) continue;
      counts.set(c.to, (counts.get(c.to) ?? 0) + 1);
      const st = slotOf(c.to);
      if (!st) continue;
      const nameLen = custName.get(cid)?.length ?? 0;
      if (nameLen > st.maxName) st.maxName = nameLen;
      if (c.say && c.say.length > st.maxSay) st.maxSay = c.say.length;
      if (c.carry && c.carry.length > st.maxCarry) st.maxCarry = c.carry.length;
    }
    for (const [where, cnt] of counts) {
      const st = slotOf(where);
      if (st && cnt > st.maxCount) st.maxCount = cnt;
    }
  }
  return { win, winHasTag, queue, street, vault, maxBanner, maxAccLabel, maxAccBal, hasClock };
}

type Rect = { x: number; y: number; w: number; h: number };
type CrowdMetrics = { cols: number; step: number; rowH: number; bottomPad: number; margin: number };

type BankNarrowLayout = {
  winRects: Rect[];
  winMetrics: CrowdMetrics[];
  bannerTop: number | null;
  queueRect: Rect;
  queueMetrics: CrowdMetrics;
  streetRect: Rect;
  streetMetrics: CrowdMetrics;
  vaultRect: Rect | null;
  jarRects: Rect[];
  vaultMetrics: CrowdMetrics;
  height: number;
};

function buildBankNarrow(
  windows: BankWindow[],
  accounts: BankAccount[],
  stats: BankStats,
  queueLabel: string,
  streetLabel: string,
  fs: number,
): BankNarrowLayout {
  const charW = fs * 0.62;
  const lineH = fs * 1.24;

  const measureCrowd = (st: PlaceStats, boxW: number, isWindow: boolean): { bodyH: number; metrics: CrowdMetrics } => {
    const maxSayW = Math.min(205, boxW - 14);
    const nameW = Math.min(boxW - 16, Math.max(52, st.maxName * charW + 18));
    const sayW = st.maxSay > 0 ? Math.min(maxSayW, st.maxSay * charW + 22) : 0;
    const carryW = st.maxCarry > 0 ? Math.min(maxSayW, st.maxCarry * charW + 18) : 0;
    const itemW = Math.min(boxW - 14, Math.max(58, nameW, sayW, carryW));
    const step = Math.min(boxW - 14, Math.max(isWindow ? 96 : 86, Math.ceil(itemW + 12)));
    const margin = Math.min(boxW / 2 - 4, Math.max(38, Math.ceil(itemW / 2 + 8)));
    const usableW = Math.max(0, boxW - margin * 2);
    const cols = Math.max(1, Math.floor(usableW / step) + 1);
    const rows = st.maxCount > 0 ? Math.ceil(st.maxCount / cols) : 0;

    const nameLines = Math.max(1, countLines("M".repeat(st.maxName), Math.max(6, Math.floor((Math.min(180, boxW - 16) - 12) / charW))));
    const nameH = Math.ceil(nameLines * lineH + 4);
    const sayLines = st.maxSay > 0 ? countLines("M".repeat(st.maxSay), Math.max(6, Math.floor((maxSayW - 16) / charW))) : 0;
    const sayH = sayLines > 0 ? Math.ceil(sayLines * lineH + 10) : 0;
    const carryLines = st.maxCarry > 0 ? countLines("M".repeat(st.maxCarry), Math.max(6, Math.floor((maxSayW - 14) / charW))) : 0;
    const carryH = carryLines > 0 ? Math.ceil(carryLines * lineH + 10) : 0;

    // Customer sits at transform: translate(-50%, -80%), so 20% hangs below y, 80% + say/carry sits above y.
    const actorBaseH = 36 + nameH;
    const bottomPad = Math.ceil(actorBaseH * 0.24 + (isWindow ? 12 : 8));
    const aboveY = Math.ceil(actorBaseH * 0.8 + carryH + sayH + 8);
    const rowH = actorBaseH + carryH + sayH + 10;
    const bodyH = rows > 0 ? bottomPad + (rows - 1) * rowH + aboveY : isWindow ? 64 : 44;

    return { bodyH, metrics: { cols, step, rowH, bottomPad, margin } };
  };

  // 1. Windows: 2-column grid (1 -> full; 2 -> 2; 3 -> 2 + 1 full; 4 -> 2x2)
  const winRows: number[][] = [];
  for (let i = 0; i < windows.length; i += 2) {
    if (i + 1 < windows.length) winRows.push([i, i + 1]);
    else winRows.push([i]);
  }
  const winRects: Rect[] = new Array(windows.length);
  const winMetrics: CrowdMetrics[] = new Array(windows.length);
  let y = NARROW_PAD;

  for (const row of winRows) {
    const isSingle = row.length === 1;
    const zw = isSingle ? NARROW_FULL : NARROW_COL;
    let rowH = 135;
    let rowHasTag = false;
    for (const idx of row) {
      const wd = windows[idx];
      const innerChars = Math.max(8, Math.floor((zw - 20) / charW));
      const lLines = countLines(wd.label, innerChars);
      const sLines = wd.sub ? countLines(wd.sub, innerChars) : 0;
      const headH = 8 + lLines * lineH + (sLines > 0 ? 2 + sLines * lineH : 0) + 10;
      const { bodyH, metrics } = measureCrowd(stats.win[idx], zw, true);
      winMetrics[idx] = metrics;
      rowH = Math.max(rowH, Math.ceil(headH + bodyH));
      if (stats.winHasTag[idx]) rowHasTag = true;
    }
    row.forEach((idx, col) => {
      const x = isSingle ? NARROW_PAD : NARROW_PAD + col * (NARROW_COL + NARROW_GAP);
      winRects[idx] = { x, y, w: zw, h: rowH };
    });
    y += rowH + (rowHasTag ? 28 : NARROW_GAP);
  }

  // 2. Optional banner band so it never collides with windows or queue
  let bannerTop: number | null = null;
  if (stats.maxBanner > 0) {
    const bLines = countLines("M".repeat(stats.maxBanner), Math.max(12, Math.floor((NARROW_FULL - 24) / charW)));
    const bH = Math.ceil(bLines * lineH + 12);
    bannerTop = y;
    y += bH + NARROW_GAP;
  }

  // 3. Queue
  const qHeadLines = countLines(queueLabel, Math.max(10, Math.floor((NARROW_FULL - 20) / charW)));
  const qHeadH = 8 + qHeadLines * lineH + 18;
  const qCrowd = measureCrowd(stats.queue, NARROW_FULL, false);
  const qH = Math.max(92, Math.ceil(qHeadH + qCrowd.bodyH));
  const queueRect: Rect = { x: NARROW_PAD, y, w: NARROW_FULL, h: qH };
  y += qH + NARROW_GAP;

  // 4. Street
  const sHeadLines = countLines(streetLabel, Math.max(10, Math.floor((NARROW_FULL - 20) / charW)));
  const sHeadH = 8 + sHeadLines * lineH + 10;
  const sCrowd = measureCrowd(stats.street, NARROW_FULL, false);
  const sH = Math.max(82, Math.ceil(sHeadH + sCrowd.bodyH));
  const streetRect: Rect = { x: NARROW_PAD, y, w: NARROW_FULL, h: sH };
  y += sH + NARROW_GAP;

  // 5. Optional Vault below street
  let vaultRect: Rect | null = null;
  const jarRects: Rect[] = [];
  const vCrowd = measureCrowd(stats.vault, NARROW_FULL, false);
  if (accounts.length > 0) {
    const vHeadH = Math.ceil(8 + lineH + 8);
    const balFs = Math.max(fs + 2, 19);
    const balCharW = balFs * 0.62;
    const jarCols = accounts.length >= 2 && stats.maxAccBal <= 14 && stats.maxAccLabel <= 16 ? 2 : 1;
    const jarGap = 10;
    const jarPadX = 12;
    const jarW = (NARROW_FULL - jarPadX * 2 - jarGap * (jarCols - 1)) / jarCols;
    const maxLblLines = Math.max(1, countLines("M".repeat(stats.maxAccLabel), Math.max(8, Math.floor((jarW - 14) / charW))));
    const maxBalLines = Math.max(1, countLines("M".repeat(stats.maxAccBal), Math.max(8, Math.floor((jarW - 14) / balCharW))));
    const jarH = Math.max(66, Math.ceil(10 + maxLblLines * lineH + 2 + maxBalLines * (balFs * 1.2) + 10));
    const jarRows = Math.ceil(accounts.length / jarCols);
    for (let i = 0; i < accounts.length; i++) {
      const r = Math.floor(i / jarCols);
      const c = i % jarCols;
      const inThisRow = Math.min(jarCols, accounts.length - r * jarCols);
      const wThis = inThisRow === 1 ? NARROW_FULL - jarPadX * 2 : jarW;
      jarRects.push({
        x: jarPadX + c * (jarW + jarGap),
        y: vHeadH + r * (jarH + jarGap),
        w: wThis,
        h: jarH,
      });
    }
    const jarsBottom = vHeadH + jarRows * jarH + (jarRows - 1) * jarGap + 12;
    const vaultCustArea = stats.vault.maxCount > 0 ? vCrowd.bodyH + 6 : 0;
    const vH = jarsBottom + vaultCustArea;
    vaultRect = { x: NARROW_PAD, y, w: NARROW_FULL, h: vH };
    y += vH + NARROW_GAP;
  }

  return {
    winRects,
    winMetrics,
    bannerTop,
    queueRect,
    queueMetrics: qCrowd.metrics,
    streetRect,
    streetMetrics: sCrowd.metrics,
    vaultRect,
    jarRects,
    vaultMetrics: vCrowd.metrics,
    height: y + (stats.hasClock ? 38 : 2),
  };
}

function crowdPos(rect: Rect, m: CrowdMetrics, k: number, total: number, rtl = false): { x: number; y: number } {
  const row = Math.floor(k / m.cols);
  const col = k % m.cols;
  const inRow = Math.min(m.cols, total - row * m.cols);
  const cx = rect.x + rect.w / 2;
  const idx = rtl ? inRow - 1 - col : col;
  const span = inRow > 1 ? Math.min((inRow - 1) * m.step, Math.max(0, rect.w - m.margin * 2)) : 0;
  const gap = inRow > 1 ? span / (inRow - 1) : 0;
  const x = cx - span / 2 + idx * gap;
  const y = rect.y + rect.h - m.bottomPad - row * m.rowH;
  return { x, y };
}

function worldAt(events: BankEvent[], accounts: BankAccount[], t: number) {
  const cust = new Map<string, Cust>();
  const bal = new Map(accounts.map((a) => [a.id, { balance: a.balance, flash: null as string | null, since: 0 }]));
  const win = new Map<number, { state: string; tag: string | null }>();
  let banner: string | null = null;
  let note = "";
  let beat: BankEvent["beat"] = "neutral";
  let clock = "";
  let stamp = 0;
  for (const e of events) {
    if (e.at > t) break;
    if (e.note !== undefined) {
      note = e.note;
      beat = e.beat ?? "neutral";
    }
    if (e.clock !== undefined) clock = e.clock;
    if (e.banner !== undefined) banner = e.banner;
    if (e.account) {
      const prev = bal.get(e.account) ?? { balance: "", flash: null, since: 0 };
      bal.set(e.account, {
        balance: e.balance ?? prev.balance,
        flash: e.flash !== undefined ? e.flash : prev.flash,
        since: e.at,
      });
    }
    if (e.window !== undefined) {
      const prev = win.get(e.window) ?? { state: "open", tag: null };
      win.set(e.window, { state: e.state ?? prev.state, tag: e.tag !== undefined ? e.tag : prev.tag });
    }
    if (e.who) {
      const prev = cust.get(e.who);
      const to = e.to ?? prev?.to ?? "street";
      const moved = to !== prev?.to;
      cust.set(e.who, {
        to,
        from: moved ? prev?.to ?? null : prev?.from ?? null,
        since: moved ? e.at : prev?.since ?? e.at,
        say: e.say !== undefined ? e.say : prev?.say ?? null,
        mood: e.mood !== undefined ? (e.mood ?? undefined) : prev?.mood,
        carry: e.carry !== undefined ? e.carry : prev?.carry ?? null,
        order: moved ? ++stamp : prev?.order ?? ++stamp,
      });
    }
  }
  return { cust, bal, win, banner, note, beat, clock };
}

export function BankAnim({
  title,
  kicker = "bank · live",
  windows,
  accounts = [],
  customers,
  events,
  caption,
  queueLabel = "queue",
  streetLabel = "street",
}: {
  title: string;
  kicker?: string;
  queueLabel?: string;
  streetLabel?: string;
  windows: BankWindow[];
  accounts?: BankAccount[];
  customers: BankCustomer[];
  events: BankEvent[];
  caption?: string;
}) {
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

  const stats = useMemo(() => computeBankStats(sorted, windows, accounts, customers), [sorted, windows, accounts, customers]);
  const nLayout = useMemo(
    () => (narrow ? buildBankNarrow(windows, accounts, stats, queueLabel, streetLabel, narrowFs) : null),
    [narrow, windows, accounts, stats, queueLabel, streetLabel, narrowFs],
  );
  const stageH = nLayout ? nLayout.height : H;

  // ── layout (desktop W × H) ──────────────────────────────────────────
  const hasVault = accounts.length > 0;
  const vaultW = hasVault ? 190 : 0;
  const hallW = W - 32 - (hasVault ? vaultW + 14 : 0);
  const winTop = 16;
  const winH = 120;
  const n = windows.length;
  const winGap = 10;
  const winW = (hallW - winGap * (n - 1)) / n;
  const queueTop = winTop + winH + 26;
  const queueH = 120;
  const streetTop = queueTop + queueH + 16;
  const streetH = H - streetTop - 14;

  const w = worldAt(sorted, accounts, t);

  const inList = (where: string) =>
    [...w.cust.entries()].filter(([, c]) => c.to === where).sort((a, b) => a[1].order - b[1].order).map(([id]) => id);
  const queue = inList("queue");
  const street = inList("street");
  const vault = inList("vault");

  const spotOf = (where: string | null, id: string): { x: number; y: number } | null => {
    if (where === null || where === "") return null;
    if (nLayout) {
      if (where.startsWith("w")) {
        const i = Number(where.slice(1));
        const r = nLayout.winRects[i];
        const m = nLayout.winMetrics[i];
        if (!r || !m) return null;
        const here = inList(where);
        const k = Math.max(0, here.indexOf(id));
        return crowdPos(r, m, k, here.length, false);
      }
      if (where === "queue") {
        const k = Math.max(0, queue.indexOf(id));
        return crowdPos(nLayout.queueRect, nLayout.queueMetrics, k, queue.length, true);
      }
      if (where === "vault" && nLayout.vaultRect) {
        const k = Math.max(0, vault.indexOf(id));
        return crowdPos(nLayout.vaultRect, nLayout.vaultMetrics, k, vault.length, false);
      }
      const k = Math.max(0, street.indexOf(id));
      return crowdPos(nLayout.streetRect, nLayout.streetMetrics, k, street.length, false);
    }
    if (where.startsWith("w")) {
      const i = Number(where.slice(1));
      const here = inList(where);
      const k = Math.max(0, here.indexOf(id));
      return { x: 16 + i * (winW + winGap) + winW / 2 + (k - (here.length - 1) / 2) * 26, y: winTop + winH - 8 };
    }
    if (where === "queue") {
      const k = Math.max(0, queue.indexOf(id));
      const step = Math.min(60, (hallW - 60) / Math.max(1, queue.length));
      return { x: 16 + hallW - 40 - k * step, y: queueTop + queueH - 22 };
    }
    if (where === "vault") {
      const k = Math.max(0, vault.indexOf(id));
      return { x: W - 16 - vaultW / 2 + (k - (vault.length - 1) / 2) * 30, y: streetTop + streetH - 16 };
    }
    // street
    const k = Math.max(0, street.indexOf(id));
    const step = Math.min(64, (hallW - 40) / Math.max(1, street.length));
    return { x: 16 + 34 + k * step, y: streetTop + streetH - 16 };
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
    <figure className="rst bank">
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

      <div className="rst-viewport bank-viewport" ref={wrap} style={{ height: stageH * scale }}>
        <div
          className={`rst-world ${narrow ? "bank-narrow" : ""}`}
          style={{ width: stageW, height: stageH, transform: `scale(${scale})`, ...(narrow ? { "--bank-fs": `${narrowFs}px` } : {}) } as CSSProperties}
        >
          {windows.map((wd, i) => {
            const st = w.win.get(i) ?? { state: "open", tag: null };
            const busy = inList(`w${i}`).length > 0;
            const r = nLayout ? nLayout.winRects[i] : { x: 16 + i * (winW + winGap), y: winTop, w: winW, h: winH };
            return (
              <div
                key={i}
                className={`bank-win ${st.state} ${busy ? "busy" : ""}`}
                style={{ left: r.x, top: r.y, width: r.w, height: r.h }}
              >
                {narrow ? (
                  <div className="bank-whead">
                    <span className="bank-wlabel">{wd.label}</span>
                    {wd.sub && <span className="bank-wsub">{wd.sub}</span>}
                  </div>
                ) : (
                  <>
                    <span className="bank-wlabel">{wd.label}</span>
                    {wd.sub && <span className="bank-wsub">{wd.sub}</span>}
                  </>
                )}
                <span className="bank-counter" />
                {st.tag && <span className="bank-wtag">{st.tag}</span>}
              </div>
            );
          })}

          {(() => {
            const qr = nLayout ? nLayout.queueRect : { x: 16, y: queueTop, w: hallW, h: queueH };
            const sr = nLayout ? nLayout.streetRect : { x: 16, y: streetTop, w: hallW, h: streetH };
            return (
              <>
                <div className="bank-queue" style={{ left: qr.x, top: qr.y, width: qr.w, height: qr.h }}>
                  <span className="bank-zlabel">{queueLabel}</span>
                  <svg className="bank-rope" width={qr.w} height="12" viewBox={`0 0 ${qr.w} 12`} aria-hidden>
                    <path d={`M 10 4 Q ${qr.w / 4} 12 ${qr.w / 2} 4 Q ${(3 * qr.w) / 4} 12 ${qr.w - 10} 4`} fill="none" strokeWidth="2" />
                  </svg>
                </div>
                <div className="bank-street" style={{ left: sr.x, top: sr.y, width: sr.w, height: sr.h }}>
                  <span className="bank-zlabel">{streetLabel}</span>
                </div>
              </>
            );
          })()}

          {hasVault && (
            <div
              className="bank-vault"
              style={
                nLayout?.vaultRect
                  ? { left: nLayout.vaultRect.x, top: nLayout.vaultRect.y, width: nLayout.vaultRect.w, height: nLayout.vaultRect.h }
                  : { left: W - 16 - vaultW, top: winTop, width: vaultW, height: H - 30 }
              }
            >
              <span className="bank-zlabel">vault</span>
              {accounts.map((a, i) => {
                const b = w.bal.get(a.id);
                const flashing = b?.flash && t - (b?.since ?? 0) < 2.2;
                const jr = nLayout?.jarRects[i];
                return (
                  <div
                    key={a.id}
                    className={`bank-jar ${flashing ? `flash-${b?.flash}` : ""} ${b?.flash === "bad" ? "wrong" : ""}`}
                    style={jr ? { left: jr.x, right: "auto", top: jr.y, width: jr.w, height: jr.h } : { top: 34 + i * 74 }}
                  >
                    <span className="bank-jar-label">{a.label}</span>
                    <span className="bank-jar-bal">{b?.balance ?? a.balance}</span>
                  </div>
                );
              })}
            </div>
          )}

          {w.banner && (
            <span className="bank-banner" style={nLayout?.bannerTop !== null && nLayout ? { top: nLayout.bannerTop } : undefined}>
              {w.banner}
            </span>
          )}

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
              y = start.y + (target.y - start.y) * e - Math.sin(Math.PI * k) * 36;
            }
            const moving = Boolean(start);
            const atWindow = p.to.startsWith("w");
            const pose: GopherPose = moving ? (p.carry ? "carry" : "run") : p.mood === "bad" ? "panic" : p.mood === "ok" ? "happy" : p.mood === "wait" ? "blocked" : p.carry ? "carry" : "idle";
            // Mood shows in pose and bubble; fur colour is the customer's own.
            const gstate: GopherState = p.mood === "ok" ? "done" : p.mood === "wait" ? "warn" : atWindow ? "active" : "idle";
            return (
              <div
                key={c.id}
                className={`bank-cust ${moving ? "moving" : ""} ${p.carry ? "has-carry" : ""}`}
                style={{ transform: `translate(${x}px, ${y}px) translate(-50%, -80%)` }}
              >
                {p.say && <span className={`cin-say ${p.mood ?? ""}`}>{p.say}</span>}
                <Gopher pose={pose} state={gstate} size={34} role={c.role ?? "banker"} look={c.look} payload={p.carry ?? undefined} title={c.label} />
                <span className="cin-name">{c.label}</span>
              </div>
            );
          })}

          {w.clock && <span className="rst-clock">{w.clock}</span>}
        </div>
      </div>

      <div className={`anim-note anim-beat-${w.beat ?? "neutral"}`}>
        <span className="anim-frameno">{t.toFixed(1)}s</span>
        <span>{w.note || "Press Play and watch the windows."}</span>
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
