"use client";

import { useEffect, useMemo, useRef, useState, type CSSProperties } from "react";
import { Gopher, type GopherPose, type GopherRole, type GopherState } from "./Gopher";

/* ════════════════════════════════════════════════════════════════════
   PostRoomAnim — the cinema's back office, where background jobs run.

   Left: the bookings ledger (Postgres). Top: the queue, a conveyor belt
   of envelopes (jobs). Middle: worker desks. Right: each customer's
   mailbox, counting the emails that reach it (two for one booking turns
   it red). Bottom: the retry shelf and the dead-letter bin, or, for the
   scheduler scenes, a strip of clock ticks showing who ran each one.

   Envelopes move between "queue", "w:<worker>", "retry", "dead",
   "mail:<customer>" and "" (gone). Workers can be working, dead (kill -9)
   or frozen (SIGSTOP), and one of them can wear the leader's crown.
   Same continuous clock and scrubber as BankAnim and CinemaAnim.
   ════════════════════════════════════════════════════════════════════ */

export type PostWorker = { id: string; label: string; role?: GopherRole; look?: "pink" };
export type PostCustomer = { id: string; label: string; look?: "pink" };
export type PostJob = { id: string; label: string };
export type PostBooking = { id: string; label: string };

export type PostEvent = {
  at: number;
  note?: string;
  beat?: "problem" | "solution" | "neutral";
  clock?: string;
  banner?: string | null;
  /* an envelope */
  job?: string;
  to?: string;
  tag?: string | null;
  /* a worker */
  worker?: string;
  wstate?: "idle" | "working" | "dead" | "frozen";
  say?: string | null;
  /* the leader's crown */
  lease?: string | null;
  /* a customer at their mailbox */
  cust?: string;
  csay?: string | null;
  mood?: "ok" | "bad" | "wait";
  /* a row in the bookings ledger */
  booking?: string;
  bstate?: "ok" | "pending" | "gone";
  /* a clock tick in the scheduler strip: who ran it ("r1 r3") */
  tick?: string;
  ran?: string;
};

const MOVE = 0.6;
const SPEEDS = [1, 0.5, 2] as const;
const W = 760;
const H = 440;
const NARROW_W = 500;
const NARROW_BP = 560;
const NARROW_PAD = 10;
const NARROW_GAP = 10;
const NARROW_FULL = NARROW_W - NARROW_PAD * 2; // 480
const NARROW_COL = (NARROW_FULL - NARROW_GAP) / 2; // 235

type Env = { to: string; from: string | null; since: number; tag: string | null; order: number };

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

type ZoneEnvStats = { maxCount: number; maxTag: number; maxLabel: number };
type WorkerStats = { maxEnv: number; maxTag: number; maxLabel: number; maxSay: number; hasMark: boolean; hasLease: boolean };
type PostStats = {
  queue: ZoneEnvStats;
  retry: ZoneEnvStats;
  dead: ZoneEnvStats;
  workers: WorkerStats[];
  maxTicks: number;
  maxBanner: number;
  maxCustSay: number;
  hasClock: boolean;
};

function emptyEnvStats(): ZoneEnvStats {
  return { maxCount: 0, maxTag: 0, maxLabel: 0 };
}

function computePostStats(sorted: PostEvent[], workers: PostWorker[], jobs: PostJob[]): PostStats {
  const queue = emptyEnvStats();
  const retry = emptyEnvStats();
  const dead = emptyEnvStats();
  const wStats: WorkerStats[] = workers.map(() => ({
    maxEnv: 0,
    maxTag: 0,
    maxLabel: 0,
    maxSay: 0,
    hasMark: false,
    hasLease: false,
  }));
  const wIdx = new Map(workers.map((w, i) => [w.id, i]));
  const jobLen = new Map(jobs.map((j) => [j.id, j.label.length]));
  let maxTicks = 0;
  let maxBanner = 0;
  let maxCustSay = 0;
  let hasClock = false;

  const times = [...new Set([0, ...sorted.map((e) => e.at)])];
  for (const t of times) {
    const w = worldAt(sorted, t);
    if (w.clock) hasClock = true;
    if (w.banner && w.banner.length > maxBanner) maxBanner = w.banner.length;
    if (w.ticks.length > maxTicks) maxTicks = Math.min(9, w.ticks.length);
    if (w.lease && wIdx.has(w.lease)) wStats[wIdx.get(w.lease)!].hasLease = true;
    for (const [wid, st] of w.wk) {
      const i = wIdx.get(wid);
      if (i === undefined) continue;
      if (st.say && st.say.length > wStats[i].maxSay) wStats[i].maxSay = st.say.length;
      if (st.state === "dead" || st.state === "frozen") wStats[i].hasMark = true;
    }
    for (const st of w.cu.values()) {
      if (st.say && st.say.length > maxCustSay) maxCustSay = st.say.length;
    }
    const counts = new Map<string, number>();
    for (const [jid, e] of w.env) {
      if (!e.to) continue;
      counts.set(e.to, (counts.get(e.to) ?? 0) + 1);
      const jl = jobLen.get(jid) ?? 4;
      const tl = e.tag?.length ?? 0;
      if (e.to === "queue") {
        if (jl > queue.maxLabel) queue.maxLabel = jl;
        if (tl > queue.maxTag) queue.maxTag = tl;
      } else if (e.to === "retry") {
        if (jl > retry.maxLabel) retry.maxLabel = jl;
        if (tl > retry.maxTag) retry.maxTag = tl;
      } else if (e.to === "dead") {
        if (jl > dead.maxLabel) dead.maxLabel = jl;
        if (tl > dead.maxTag) dead.maxTag = tl;
      } else if (e.to.startsWith("w:")) {
        const i = wIdx.get(e.to.slice(2));
        if (i !== undefined) {
          if (jl > wStats[i].maxLabel) wStats[i].maxLabel = jl;
          if (tl > wStats[i].maxTag) wStats[i].maxTag = tl;
        }
      }
    }
    for (const [where, cnt] of counts) {
      if (where === "queue" && cnt > queue.maxCount) queue.maxCount = cnt;
      else if (where === "retry" && cnt > retry.maxCount) retry.maxCount = cnt;
      else if (where === "dead" && cnt > dead.maxCount) dead.maxCount = cnt;
      else if (where.startsWith("w:")) {
        const i = wIdx.get(where.slice(2));
        if (i !== undefined && cnt > wStats[i].maxEnv) wStats[i].maxEnv = cnt;
      }
    }
  }
  return { queue, retry, dead, workers: wStats, maxTicks, maxBanner, maxCustSay, hasClock };
}

type Rect = { x: number; y: number; w: number; h: number };
type EnvMetrics = { cols: number; step: number; rowH: number; topY: number; margin: number; envH: number };
type DeskNarrow = {
  rect: Rect;
  envMetrics: EnvMetrics;
  tableBottom: number;
  markTop: number;
};

type PostNarrowLayout = {
  ledgerRect: Rect | null;
  ledgerRowTop: number;
  ledgerRowH: number;
  beltRect: Rect | null;
  queueMetrics: EnvMetrics;
  bannerTop: number | null;
  desks: DeskNarrow[];
  retryRect: Rect | null;
  retryMetrics: EnvMetrics;
  deadRect: Rect | null;
  deadMetrics: EnvMetrics;
  ticksRect: Rect | null;
  mailLabelTop: number | null;
  mailRowRects: Rect[];
  height: number;
};

function buildPostNarrow(
  workers: PostWorker[],
  customers: PostCustomer[],
  bookings: PostBooking[] | undefined,
  usesQueue: boolean,
  usesBins: boolean,
  usesTicks: boolean,
  labels: { queue: string; ledger: string; mail: string; retry: string; dead: string },
  stats: PostStats,
  fs: number,
): PostNarrowLayout {
  const charW = fs * 0.62;
  const lineH = fs * 1.24;
  const envH = Math.max(40, Math.ceil(lineH + 20));

  const measureEnvArea = (
    st: ZoneEnvStats,
    boxW: number,
    headH: number,
    bottomExtra: number,
  ): { totalH: number; metrics: EnvMetrics } => {
    const maxTagW = Math.min(220, boxW - 20);
    const envW = Math.min(boxW - 20, Math.max(68, st.maxLabel * charW + 18));
    const tagW = st.maxTag > 0 ? Math.min(maxTagW, st.maxTag * charW + 16) : 0;
    const itemW = Math.max(envW, tagW);
    const step = Math.min(boxW - 14, Math.max(82, Math.ceil(itemW + 14)));
    const margin = Math.min(boxW / 2 - 4, Math.max(42, Math.ceil(itemW / 2 + 10)));
    const usableW = Math.max(0, boxW - margin * 2);
    const cols = Math.max(1, Math.floor(usableW / step) + 1);
    const rows = st.maxCount > 0 ? Math.ceil(st.maxCount / cols) : 0;

    const tagLines = st.maxTag > 0 ? countLines("M".repeat(st.maxTag), Math.max(8, Math.floor((maxTagW - 12) / charW))) : 0;
    const tagH = tagLines > 0 ? Math.ceil(tagLines * lineH + 8) : 0;
    const rowH = envH + tagH + 10;
    const topY = headH + envH / 2 + 4;
    const bodyH = rows > 0 ? rows * rowH : envH + 8;
    return {
      totalH: Math.ceil(headH + 4 + bodyH + bottomExtra),
      metrics: { cols, step, rowH, topY, margin, envH },
    };
  };

  let y = NARROW_PAD;

  // 1. Bookings ledger
  let ledgerRect: Rect | null = null;
  const ledgerRowH = Math.ceil(lineH + 14);
  let ledgerRowTop = 36;
  if (bookings && bookings.length > 0) {
    const lLines = countLines(labels.ledger, Math.max(10, Math.floor((NARROW_FULL - 20) / charW)));
    ledgerRowTop = Math.ceil(8 + lLines * lineH + 10);
    const lH = ledgerRowTop + bookings.length * (ledgerRowH + 6) + 8;
    ledgerRect = { x: NARROW_PAD, y, w: NARROW_FULL, h: lH };
    y += lH + NARROW_GAP;
  }

  // 2. Queue belt
  let beltRect: Rect | null = null;
  let queueMetrics: EnvMetrics = { cols: 1, step: 84, rowH: 52, topY: 40, margin: 44, envH };
  if (usesQueue) {
    const qLines = countLines(labels.queue, Math.max(10, Math.floor((NARROW_FULL - 20) / charW)));
    const qHeadH = Math.ceil(8 + qLines * lineH + 8);
    const qm = measureEnvArea(stats.queue, NARROW_FULL, qHeadH, 24);
    queueMetrics = qm.metrics;
    beltRect = { x: NARROW_PAD, y, w: NARROW_FULL, h: Math.max(104, qm.totalH) };
    y += beltRect.h + NARROW_GAP;
  }

  // 3. Optional Banner band
  let bannerTop: number | null = null;
  if (stats.maxBanner > 0) {
    const bLines = countLines("M".repeat(stats.maxBanner), Math.max(12, Math.floor((NARROW_FULL - 24) / charW)));
    const bH = Math.ceil(bLines * lineH + 12);
    bannerTop = y;
    y += bH + NARROW_GAP;
  }

  // 4. Worker desks (2-column grid; single or odd trailing worker gets full width 480)
  const workerRows: number[][] = [];
  for (let i = 0; i < workers.length; i += 2) {
    if (i + 1 < workers.length) workerRows.push([i, i + 1]);
    else workerRows.push([i]);
  }
  const desks: DeskNarrow[] = new Array(workers.length);
  for (const row of workerRows) {
    const isSingle = row.length === 1;
    const zw = isSingle ? NARROW_FULL : NARROW_COL;
    let rowH = 148;
    const tmp = row.map((idx) => {
      const wd = workers[idx];
      const ws = stats.workers[idx];
      const headChars = Math.max(8, Math.floor((zw - 20 - (ws.hasLease ? 78 : 0)) / charW));
      const dLines = countLines(wd.label, headChars);
      const headH = Math.ceil(8 + Math.max(dLines * lineH, ws.hasLease ? lineH + 6 : 0) + 6);
      const markTop = headH;
      const markH = ws.hasMark ? Math.ceil(lineH + 10) : 0;
      const sayMaxW = Math.min(205, zw - 16);
      const sayLines = ws.maxSay > 0 ? countLines("M".repeat(ws.maxSay), Math.max(6, Math.floor((sayMaxW - 16) / charW))) : 0;
      const sayH = sayLines > 0 ? Math.ceil(sayLines * lineH + 12) : 0;
      const workerAreaH = 48 + sayH + 8;
      const tableBottom = workerAreaH + 4;
      const envZone = measureEnvArea(
        { maxCount: ws.maxEnv, maxTag: ws.maxTag, maxLabel: ws.maxLabel },
        zw,
        headH + markH,
        tableBottom + 14,
      );
      const neededH = ws.maxEnv > 0 ? envZone.totalH : Math.ceil(headH + markH + 18 + workerAreaH + 16);
      rowH = Math.max(rowH, neededH);
      return { idx, envMetrics: envZone.metrics, tableBottom, markTop };
    });
    tmp.forEach((item, col) => {
      const x = isSingle ? NARROW_PAD : NARROW_PAD + col * (NARROW_COL + NARROW_GAP);
      desks[item.idx] = {
        rect: { x, y, w: zw, h: rowH },
        envMetrics: item.envMetrics,
        tableBottom: item.tableBottom,
        markTop: item.markTop,
      };
    });
    y += rowH + NARROW_GAP;
  }

  // 5. Retry and Dead bins (stacked full width so long labels & tags never clip)
  let retryRect: Rect | null = null;
  let deadRect: Rect | null = null;
  let retryMetrics: EnvMetrics = { cols: 1, step: 84, rowH: 52, topY: 40, margin: 44, envH };
  let deadMetrics: EnvMetrics = { cols: 1, step: 84, rowH: 52, topY: 40, margin: 44, envH };
  if (usesBins) {
    const rLines = countLines(labels.retry, Math.max(10, Math.floor((NARROW_FULL - 20) / charW)));
    const rHeadH = Math.ceil(8 + rLines * lineH + 8);
    const rm = measureEnvArea(stats.retry, NARROW_FULL, rHeadH, 10);
    retryMetrics = rm.metrics;
    retryRect = { x: NARROW_PAD, y, w: NARROW_FULL, h: Math.max(96, rm.totalH) };
    y += retryRect.h + NARROW_GAP;

    const dLines = countLines(labels.dead, Math.max(10, Math.floor((NARROW_FULL - 20) / charW)));
    const dHeadH = Math.ceil(8 + dLines * lineH + 8);
    const dm = measureEnvArea(stats.dead, NARROW_FULL, dHeadH, 10);
    deadMetrics = dm.metrics;
    deadRect = { x: NARROW_PAD, y, w: NARROW_FULL, h: Math.max(96, dm.totalH) };
    y += deadRect.h + NARROW_GAP;
  }

  // 6. Scheduler tick strip (3-column grid on narrow)
  let ticksRect: Rect | null = null;
  if (usesTicks) {
    const tHeadH = Math.ceil(8 + lineH + 10);
    const tickRows = Math.max(1, Math.ceil(Math.max(3, stats.maxTicks) / 3));
    const tickCellH = Math.ceil(lineH * 2 + 18);
    const tH = tHeadH + tickRows * tickCellH + (tickRows - 1) * 6 + 12;
    ticksRect = { x: NARROW_PAD, y, w: NARROW_FULL, h: tH };
    y += tH + NARROW_GAP;
  }

  // 7. Customer mailboxes (full width below)
  let mailLabelTop: number | null = null;
  const mailRowRects: Rect[] = [];
  if (customers.length > 0) {
    const mLines = countLines(labels.mail, Math.max(10, Math.floor((NARROW_FULL - 20) / charW)));
    mailLabelTop = y;
    y += Math.ceil(mLines * lineH + 8);
    const sayLines = stats.maxCustSay > 0 ? countLines("M".repeat(stats.maxCustSay), 16) : 1;
    const rowH = Math.max(76, Math.ceil(Math.max(66, sayLines * lineH + 18)));
    for (let i = 0; i < customers.length; i++) {
      mailRowRects.push({ x: NARROW_PAD, y, w: NARROW_FULL, h: rowH });
      y += rowH + 8;
    }
    y += 2;
  }

  return {
    ledgerRect,
    ledgerRowTop,
    ledgerRowH,
    beltRect,
    queueMetrics,
    bannerTop,
    desks,
    retryRect,
    retryMetrics,
    deadRect,
    deadMetrics,
    ticksRect,
    mailLabelTop,
    mailRowRects,
    height: y + (stats.hasClock ? 38 : 2),
  };
}

function envPos(rect: Rect, m: EnvMetrics, k: number, total: number, rtl = false): { x: number; y: number } {
  const row = Math.floor(k / m.cols);
  const col = k % m.cols;
  const inRow = Math.min(m.cols, total - row * m.cols);
  const cx = rect.x + rect.w / 2;
  const idx = rtl ? inRow - 1 - col : col;
  const span = inRow > 1 ? Math.min((inRow - 1) * m.step, Math.max(0, rect.w - m.margin * 2)) : 0;
  const gap = inRow > 1 ? span / (inRow - 1) : 0;
  return {
    x: cx - span / 2 + idx * gap,
    y: rect.y + m.topY + row * m.rowH,
  };
}

function worldAt(events: PostEvent[], t: number) {
  const env = new Map<string, Env>();
  const wk = new Map<string, { state: string; say: string | null }>();
  const cu = new Map<string, { say: string | null; mood?: string }>();
  const bk = new Map<string, string>();
  const mail = new Map<string, Map<string, number>>(); // customer → job → arrival time
  const ticks: { tick: string; ran: string[] }[] = [];
  let lease: string | null = null;
  let banner: string | null = null;
  let note = "";
  let beat: PostEvent["beat"] = "neutral";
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
    if (e.lease !== undefined) lease = e.lease;
    if (e.booking) bk.set(e.booking, e.bstate ?? "ok");
    if (e.tick) {
      const ran = (e.ran ?? "").split(/\s+/).filter(Boolean);
      const row = ticks.find((r) => r.tick === e.tick);
      if (row) row.ran = ran;
      else ticks.push({ tick: e.tick, ran });
    }
    if (e.worker) {
      const prev = wk.get(e.worker) ?? { state: "idle", say: null };
      wk.set(e.worker, { state: e.wstate ?? prev.state, say: e.say !== undefined ? e.say : prev.say });
    }
    if (e.cust) {
      const prev = cu.get(e.cust) ?? { say: null };
      cu.set(e.cust, { say: e.csay !== undefined ? e.csay : prev.say, mood: e.mood ?? prev.mood });
    }
    if (e.job) {
      const prev = env.get(e.job);
      const to = e.to ?? prev?.to ?? "queue";
      const moved = to !== prev?.to;
      env.set(e.job, {
        to,
        from: moved ? prev?.to ?? null : prev?.from ?? null,
        since: moved ? e.at : prev?.since ?? e.at,
        tag: e.tag !== undefined ? e.tag : prev?.tag ?? null,
        order: moved ? ++stamp : prev?.order ?? ++stamp,
      });
      if (moved && to.startsWith("mail:")) {
        const c = to.slice(5);
        if (!mail.has(c)) mail.set(c, new Map());
        if (!mail.get(c)!.has(e.job)) mail.get(c)!.set(e.job, e.at + MOVE);
      }
    }
  }
  return { env, wk, cu, bk, mail, ticks, lease, banner, note, beat, clock };
}

export function PostRoomAnim({
  title,
  kicker = "background jobs · live",
  workers,
  customers = [],
  jobs = [],
  bookings,
  events,
  caption,
  queueLabel = "queue · Redis",
  ledgerLabel = "bookings · Postgres",
  mailLabel = "customers' inboxes · Mailpit",
  retryLabel = "retry · waiting out backoff",
  deadLabel = "archived · dead letters",
  binTone = "alarm",
  countNoun = "email",
}: {
  title: string;
  kicker?: string;
  queueLabel?: string;
  ledgerLabel?: string;
  mailLabel?: string;
  retryLabel?: string;
  deadLabel?: string;
  binTone?: "alarm" | "neutral"; // "neutral": the bins are just places, not failures
  countNoun?: string;
  workers: PostWorker[];
  customers?: PostCustomer[];
  jobs?: PostJob[];
  bookings?: PostBooking[];
  events: PostEvent[];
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

  // ── layout ──────────────────────────────────────────────────────────
  const hasLedger = Boolean(bookings && bookings.length);
  const hasMail = customers.length > 0;
  const usesTicks = sorted.some((e) => e.tick);
  const usesBins = sorted.some((e) => e.to === "retry" || e.to === "dead");
  const usesQueue = sorted.some((e) => e.to === "queue");

  const narrow = boxW > 0 && boxW < NARROW_BP;
  const stageW = narrow ? NARROW_W : W;
  const scale = boxW > 0 ? Math.min(1, boxW / stageW) : 1;
  const narrowFs = narrow ? Math.max(11.5, Math.ceil((11.4 / Math.max(0.5, scale)) * 2) / 2) : 11;

  const stats = useMemo(() => computePostStats(sorted, workers, jobs), [sorted, workers, jobs]);
  const nLayout = useMemo(
    () =>
      narrow
        ? buildPostNarrow(
            workers,
            customers,
            bookings,
            usesQueue,
            usesBins,
            usesTicks,
            { queue: queueLabel, ledger: ledgerLabel, mail: mailLabel, retry: retryLabel, dead: deadLabel },
            stats,
            narrowFs,
          )
        : null,
    [narrow, workers, customers, bookings, usesQueue, usesBins, usesTicks, queueLabel, ledgerLabel, mailLabel, retryLabel, deadLabel, stats, narrowFs],
  );
  const stageH = nLayout ? nLayout.height : H;

  const ledgerW = hasLedger ? 150 : 0;
  const mailW = hasMail ? 176 : 0;
  const midL = 16 + (hasLedger ? ledgerW + 12 : 0);
  const midR = W - 16 - (hasMail ? mailW + 12 : 0);
  const midW = midR - midL;
  const beltTop = 16;
  const beltH = usesQueue ? 84 : 0;
  const deskTop = usesQueue ? beltTop + beltH + 20 : 16;
  const bottomH = usesTicks && !usesQueue ? 170 : usesTicks || usesBins ? 108 : 0;
  const deskH = H - deskTop - 16 - (bottomH ? bottomH + 14 : 0);
  const bottomTop = deskTop + deskH + 14;
  const nW = Math.max(1, workers.length);
  const deskGap = 10;
  const deskW = (midW - deskGap * (nW - 1)) / nW;
  const mailRowH = hasMail ? Math.min(96, (H - 32 - 24) / customers.length) : 0;

  const w = worldAt(sorted, t);

  const inZone = (where: string) =>
    [...w.env.entries()].filter(([, e]) => e.to === where).sort((a, b) => a[1].order - b[1].order).map(([id]) => id);

  const spotOf = (where: string | null, id: string): { x: number; y: number } | null => {
    if (where === null || where === "") return null;
    if (nLayout) {
      if (where === "queue" && nLayout.beltRect) {
        const here = inZone("queue");
        const k = Math.max(0, here.indexOf(id));
        return envPos(nLayout.beltRect, nLayout.queueMetrics, k, here.length, true);
      }
      if (where.startsWith("w:")) {
        const i = Math.max(0, workers.findIndex((x) => x.id === where.slice(2)));
        const d = nLayout.desks[i];
        if (!d) return null;
        const here = inZone(where);
        const k = Math.max(0, here.indexOf(id));
        return envPos(d.rect, d.envMetrics, k, here.length, false);
      }
      if (where === "retry" && nLayout.retryRect) {
        const here = inZone("retry");
        const k = Math.max(0, here.indexOf(id));
        return envPos(nLayout.retryRect, nLayout.retryMetrics, k, here.length, false);
      }
      if (where === "dead" && nLayout.deadRect) {
        const here = inZone("dead");
        const k = Math.max(0, here.indexOf(id));
        return envPos(nLayout.deadRect, nLayout.deadMetrics, k, here.length, false);
      }
      if (where.startsWith("mail:")) {
        const i = Math.max(0, customers.findIndex((c) => c.id === where.slice(5)));
        const mr = nLayout.mailRowRects[i];
        if (!mr) return null;
        return { x: mr.x + mr.w - 64, y: mr.y + mr.h / 2 };
      }
      return null;
    }
    if (where === "queue") {
      const here = inZone("queue");
      const k = Math.max(0, here.indexOf(id));
      const step = Math.min(58, (midW - 70) / Math.max(1, here.length));
      return { x: midR - 40 - k * step, y: beltTop + beltH - 30 };
    }
    if (where.startsWith("w:")) {
      const i = Math.max(0, workers.findIndex((x) => x.id === where.slice(2)));
      const here = inZone(where);
      const k = Math.max(0, here.indexOf(id));
      return { x: midL + i * (deskW + deskGap) + deskW / 2 + (k - (here.length - 1) / 2) * 30, y: deskTop + deskH - 96 };
    }
    if (where === "retry" || where === "dead") {
      const here = inZone(where);
      const k = Math.max(0, here.indexOf(id));
      const half = (midW - 12) / 2;
      const x0 = where === "retry" ? midL : midL + half + 12;
      return { x: x0 + 40 + k * 56, y: bottomTop + bottomH - 30 };
    }
    if (where.startsWith("mail:")) {
      const i = Math.max(0, customers.findIndex((c) => c.id === where.slice(5)));
      return { x: W - 16 - 44, y: 32 + i * mailRowH + mailRowH / 2 - 6 };
    }
    return null;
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
  const half = (midW - 12) / 2;

  return (
    <figure className="rst post">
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

      <div className="rst-viewport post-viewport" ref={wrap} style={{ height: stageH * scale }}>
        <div
          className={`rst-world ${narrow ? "post-narrow" : ""}`}
          style={{ width: stageW, height: stageH, transform: `scale(${scale})`, ...(narrow ? { "--post-fs": `${narrowFs}px` } : {}) } as CSSProperties}
        >
          {hasLedger && (
            <div
              className="post-ledger"
              style={
                nLayout?.ledgerRect
                  ? { left: nLayout.ledgerRect.x, top: nLayout.ledgerRect.y, width: nLayout.ledgerRect.w, height: nLayout.ledgerRect.h }
                  : { left: 16, top: 16, width: ledgerW, height: H - 32 }
              }
            >
              <span className="post-zlabel">{ledgerLabel}</span>
              {bookings!.map((b, i) => {
                const st = w.bk.get(b.id);
                if (!st) return null;
                const rowStyle: CSSProperties = nLayout
                  ? { top: nLayout.ledgerRowTop + i * (nLayout.ledgerRowH + 6), height: nLayout.ledgerRowH }
                  : { top: 30 + i * 30 };
                return (
                  <div key={b.id} className={`post-brow ${st}`} style={rowStyle}>
                    <span>{b.label}</span>
                    <span className="post-bstate">{st === "ok" ? "committed" : st === "pending" ? "in tx…" : ""}</span>
                  </div>
                );
              })}
            </div>
          )}

          {usesQueue && (
            <div
              className="post-belt"
              style={
                nLayout?.beltRect
                  ? { left: nLayout.beltRect.x, top: nLayout.beltRect.y, width: nLayout.beltRect.w, height: nLayout.beltRect.h }
                  : { left: midL, top: beltTop, width: midW, height: beltH }
              }
            >
              <span className="post-zlabel">{queueLabel}</span>
              <span className="post-rollers" />
            </div>
          )}

          {workers.map((wd, i) => {
            const st = w.wk.get(wd.id) ?? { state: "idle", say: null };
            const d = nLayout?.desks[i];
            const x = d ? d.rect.x : midL + i * (deskW + deskGap);
            const top = d ? d.rect.y : deskTop;
            const width = d ? d.rect.w : deskW;
            const height = d ? d.rect.h : deskH;
            const busy = inZone(`w:${wd.id}`).length > 0;
            const pose: GopherPose = st.state === "dead" ? "sleep" : st.state === "frozen" ? "blocked" : busy || st.state === "working" ? "carry" : "idle";
            const gstate: GopherState = st.state === "dead" ? "bad" : st.state === "frozen" ? "warn" : busy || st.state === "working" ? "active" : "idle";
            return (
              <div key={wd.id} className={`post-desk ${st.state} ${busy ? "busy" : ""}`} style={{ left: x, top, width, height }}>
                {narrow ? (
                  <div className="post-dhead">
                    <span className="post-dlabel">{wd.label}</span>
                    {w.lease === wd.id && <span className="post-crown" title="holds the lease">leader</span>}
                  </div>
                ) : (
                  <>
                    <span className="post-dlabel">{wd.label}</span>
                    {w.lease === wd.id && <span className="post-crown" title="holds the lease">leader</span>}
                  </>
                )}
                <span className="post-table" style={d ? { bottom: d.tableBottom } : undefined} />
                <div className="post-worker">
                  {st.say && <span className="cin-say">{st.say}</span>}
                  <Gopher pose={pose} state={gstate} size={40} role={wd.role ?? "courier"} look={wd.look} title={wd.label} />
                </div>
                {st.state === "dead" && <span className="post-mark dead" style={d ? { top: d.markTop } : undefined}>kill -9</span>}
                {st.state === "frozen" && <span className="post-mark frozen" style={d ? { top: d.markTop } : undefined}>SIGSTOP</span>}
              </div>
            );
          })}

          {usesBins && (
            <>
              <div
                className={`post-bin retry ${binTone === "neutral" ? "neutral" : ""}`}
                style={
                  nLayout?.retryRect
                    ? { left: nLayout.retryRect.x, top: nLayout.retryRect.y, width: nLayout.retryRect.w, height: nLayout.retryRect.h }
                    : { left: midL, top: bottomTop, width: half, height: bottomH }
                }
              >
                <span className="post-zlabel">{retryLabel}</span>
              </div>
              <div
                className={`post-bin dead ${binTone === "neutral" ? "neutral" : ""}`}
                style={
                  nLayout?.deadRect
                    ? { left: nLayout.deadRect.x, top: nLayout.deadRect.y, width: nLayout.deadRect.w, height: nLayout.deadRect.h }
                    : { left: midL + half + 12, top: bottomTop, width: half, height: bottomH }
                }
              >
                <span className="post-zlabel">{deadLabel}</span>
              </div>
            </>
          )}

          {usesTicks && (
            <div
              className="post-ticks"
              style={
                nLayout?.ticksRect
                  ? { left: nLayout.ticksRect.x, top: nLayout.ticksRect.y, width: nLayout.ticksRect.w, height: nLayout.ticksRect.h }
                  : { left: midL, top: bottomTop, width: midW, height: bottomH }
              }
            >
              <span className="post-zlabel">every second: who ran the sweep</span>
              <div className="post-tickrow">
                {w.ticks.slice(-9).map((r) => (
                  <div key={r.tick} className={`post-tick ${r.ran.length === 0 ? "none" : r.ran.length > 1 ? "many" : "one"}`}>
                    <span className="post-ticktime">{r.tick}</span>
                    <span className="post-tickran">{r.ran.length ? r.ran.join(" ") : "—"}</span>
                  </div>
                ))}
              </div>
            </div>
          )}

          {hasMail &&
            customers.map((c, i) => {
              const n = [...(w.mail.get(c.id)?.values() ?? [])].filter((arrive) => t >= arrive).length;
              const st = w.cu.get(c.id);
              const mr = nLayout?.mailRowRects[i];
              const y = 16 + i * mailRowH;
              return (
                <div
                  key={c.id}
                  className={`post-mailrow ${n > 1 ? "twice" : n === 1 ? "got" : ""}`}
                  style={
                    mr
                      ? { left: mr.x, top: mr.y, width: mr.w, height: mr.h }
                      : { left: W - 16 - mailW, top: y + 16, width: mailW, height: mailRowH - 8 }
                  }
                >
                  <div className="post-cust">
                    {!narrow && st?.say && <span className={`cin-say ${st.mood ?? ""}`}>{st.say}</span>}
                    <Gopher pose={st?.mood === "bad" ? "panic" : n > 0 ? "happy" : "idle"} state={n > 1 ? "warn" : n === 1 ? "done" : "idle"} size={30} look={c.look} role="browser" title={c.label} />
                    <span className="cin-name">{c.label}</span>
                  </div>
                  {narrow && st?.say && <span className={`cin-say post-maysay ${st.mood ?? ""}`}>{st.say}</span>}
                  <div className="post-box">
                    <span className="post-flag" />
                    <span className="post-count">{n}</span>
                    <span className="post-boxlabel">{n > 1 ? `${n} ${countNoun}s!` : n === 1 ? `1 ${countNoun}` : "inbox"}</span>
                  </div>
                </div>
              );
            })}
          {hasMail && (
            <span
              className="post-zlabel post-maillabel"
              style={
                nLayout && nLayout.mailLabelTop !== null
                  ? { left: NARROW_PAD + 4, top: nLayout.mailLabelTop, right: NARROW_PAD + 4 }
                  : { left: W - 16 - mailW + 10, top: 14 }
              }
            >
              {mailLabel}
            </span>
          )}

          {w.banner && (
            <span className="post-banner" style={nLayout && nLayout.bannerTop !== null ? { top: nLayout.bannerTop } : undefined}>
              {w.banner}
            </span>
          )}

          {jobs.map((j) => {
            const e = w.env.get(j.id);
            if (!e) return null;
            const target = spotOf(e.to, j.id);
            if (!target) return null;
            let { x, y } = target;
            const k = reduced ? 1 : Math.min(1, Math.max(0, (t - e.since) / MOVE));
            const start = k < 1 ? spotOf(e.from, j.id) : null;
            if (start) {
              const q = k < 0.5 ? 2 * k * k : 1 - Math.pow(-2 * k + 2, 2) / 2;
              x = start.x + (target.x - start.x) * q;
              y = start.y + (target.y - start.y) * q - Math.sin(Math.PI * k) * 30;
            }
            const arrived = e.to.startsWith("mail:") && k >= 1;
            return (
              <div
                key={j.id}
                className={`post-env ${start ? "moving" : ""} ${arrived ? "arrived" : ""} ${e.to === "dead" && binTone !== "neutral" ? "dead" : ""} ${e.to === "retry" ? "retry" : ""}`}
                style={{ transform: `translate(${x}px, ${y}px) translate(-50%, -50%)` }}
              >
                <span className="post-envflap" />
                <span className="post-envlabel">{j.label}</span>
                {e.tag && <span className="post-envtag">{e.tag}</span>}
              </div>
            );
          })}

          {w.clock && <span className="rst-clock">{w.clock}</span>}
        </div>
      </div>

      <div className={`anim-note anim-beat-${w.beat ?? "neutral"}`}>
        <span className="anim-frameno">{t.toFixed(1)}s</span>
        <span>{w.note || "Press Play and watch the post room."}</span>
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
