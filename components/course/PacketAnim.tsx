"use client";

import { useEffect, useMemo, useRef, useState, type CSSProperties } from "react";
import { Gopher, type GopherRole } from "./Gopher";
import "./packetanim.css";

/* ════════════════════════════════════════════════════════════════════
   PacketAnim — one packet's trip through a network, hop by hop.

   The stage is a small map: subnets drawn as dashed zones, machines and
   network devices (client, DNS server, load balancer, router, bridge,
   pod) as boxes, cables between them. Each frame moves the packet along
   one cable (from → to), and the header inspector under the map shows
   the packet's addresses as they are at that moment: when NAT rewrites
   a source or destination, the old value is struck through beside the
   new one. A gopher stands at the hop that is handling the packet.
   Frames can also carry the tcpdump line that the real run printed.
   ════════════════════════════════════════════════════════════════════ */

export type PacketHop = {
  id: string;
  label: string;
  /** a second line: an address, a port, an interface */
  sub?: string;
  /** centre, as a percentage of the stage's width and height */
  x: number;
  y: number;
  kind?: "client" | "dns" | "lb" | "router" | "bridge" | "pod" | "server" | "internet" | "nat";
  role?: GopherRole;
};

export type PacketZone = {
  id: string;
  label: string;
  /** top-left corner and size, as percentages of the stage */
  x: number;
  y: number;
  w: number;
  h: number;
  kind?: "public" | "private" | "host" | "internet";
};

export type PacketLink = { from: string; to: string; label?: string; dashed?: boolean };

export type PacketHeader = {
  src?: string;
  dst?: string;
  /** protocol and flags: "UDP · DNS query", "TCP · SYN" */
  proto?: string;
  /** what the packet carries, in a few words */
  body?: string;
};

export type PacketFrame = {
  note: string;
  beat?: "problem" | "solution" | "neutral";
  /** the packet travels from → to in this frame; without from it sits at to */
  from?: string;
  to?: string;
  /** a short label on the packet itself: "SYN", "A?", "GET /" */
  tag?: string;
  pkt?: PacketHeader;
  /** earlier values of fields this frame rewrote (NAT), shown struck through */
  was?: { src?: string; dst?: string };
  /** the packet is dropped at `to` */
  lost?: boolean;
  /** hop, link ("a>b") or zone ids lit up in this frame */
  hot?: string[];
  /** ids drawn as broken */
  bad?: string[];
  /** where the gopher stands (default: to), and what it says */
  at?: string;
  say?: string;
  /** the line tcpdump printed for this packet in the real run */
  dump?: string;
};

const W = 720;
const NARROW_BP = 560;
const SPEEDS = [1, 0.5, 2] as const;

type NarrowPoint = { x: number; y: number };
type NarrowZoneRect = { id: string; label: string; kind?: PacketZone["kind"]; x: number; y: number; w: number; h: number };
type PacketNarrowLayout = {
  width: number;
  height: number;
  pos: Map<string, NarrowPoint>;
  zones: NarrowZoneRect[];
};

function buildPacketNarrow(
  hops: PacketHop[],
  zones: PacketZone[],
  frames: PacketFrame[],
  stageW: number,
): PacketNarrowLayout {
  const padX = 10;
  const innerW = Math.max(240, stageW - padX * 2);

  // Determine which hops get a gopher or speech bubble in any frame.
  const hasGopher = new Set<string>();
  const hasSay = new Set<string>();
  const hasPacket = new Set<string>();
  for (const f of frames) {
    const atId = f.at ?? f.to;
    if (atId) {
      hasGopher.add(atId);
      if (f.say) hasSay.add(atId);
    }
    if (f.to && f.tag) hasPacket.add(f.to);
    if (f.from && f.tag) hasPacket.add(f.from);
  }

  // Map each hop to its containing desktop zone (if any).
  const hopZone = new Map<string, string>();
  for (const h of hops) {
    for (const z of zones) {
      if (h.x >= z.x && h.x <= z.x + z.w && h.y >= z.y && h.y <= z.y + z.h) {
        hopZone.set(h.id, z.id);
        break;
      }
    }
  }

  // Group hops into vertical rows by desktop x (merge within 8% into the same row),
  // splitting any row with >2 hops into sub-rows of at most 2 so every hop has room.
  const byX = [...hops].sort((a, b) => a.x - b.x || a.y - b.y);
  const rawRows: PacketHop[][] = [];
  for (const h of byX) {
    const cur = rawRows[rawRows.length - 1];
    if (cur && Math.abs(h.x - cur[0].x) <= 8) cur.push(h);
    else rawRows.push([h]);
  }
  const rows: PacketHop[][] = [];
  for (const r of rawRows) {
    r.sort((a, b) => a.y - b.y);
    for (let i = 0; i < r.length; i += 2) rows.push(r.slice(i, i + 2));
  }

  // Identify first row of each zone so we reserve header room for .pk-zlabel.
  const firstRowOfZone = new Map<string, number>();
  rows.forEach((r, ri) => {
    for (const h of r) {
      const zid = hopZone.get(h.id);
      if (zid && !firstRowOfZone.has(zid)) firstRowOfZone.set(zid, ri);
    }
  });
  const rowStartsZone = new Set(firstRowOfZone.values());

  const pos = new Map<string, NarrowPoint>();
  const rowExtents: { y: number; top: number; bottom: number; row: PacketHop[] }[] = [];
  let cursorY = 14;

  rows.forEach((r, ri) => {
    const needsZoneHead = rowStartsZone.has(ri);
    const anyPacket = r.some((h) => hasPacket.has(h.id));
    const anyGopher = r.some((h) => hasGopher.has(h.id));
    const anySay = r.some((h) => hasSay.has(h.id));

    if (needsZoneHead) cursorY += 32;
    const above = anyPacket ? 54 : 32;
    const below = anySay ? 84 : anyGopher ? 62 : 34;
    const cy = cursorY + above;

    const n = r.length;
    r.forEach((h, ci) => {
      const cx = n === 1 ? stageW / 2 : padX + (innerW / (n * 2)) * (ci * 2 + 1);
      pos.set(h.id, { x: Math.round(cx), y: Math.round(cy) });
    });

    rowExtents.push({ y: cy, top: cy - above, bottom: cy + below, row: r });
    cursorY = cy + below + 20;
  });

  // Build bounding boxes for zones around their member hops.
  const narrowZones: NarrowZoneRect[] = [];
  for (const z of zones) {
    const members = hops.filter((h) => hopZone.get(h.id) === z.id);
    if (!members.length) continue;
    let minTop = Infinity;
    let maxBot = -Infinity;
    for (const ext of rowExtents) {
      if (ext.row.some((h) => hopZone.get(h.id) === z.id)) {
        if (ext.top < minTop) minTop = ext.top;
        if (ext.bottom > maxBot) maxBot = ext.bottom;
      }
    }
    narrowZones.push({
      id: z.id,
      label: z.label,
      kind: z.kind,
      x: 6,
      y: Math.max(4, minTop - 28),
      w: stageW - 12,
      h: maxBot - minTop + 34,
    });
  }

  return {
    width: stageW,
    height: Math.max(180, cursorY + 4),
    pos,
    zones: narrowZones,
  };
}

export function PacketAnim({
  title,
  kicker = "a packet's journey",
  hops,
  zones = [],
  links = [],
  frames,
  role = "operator",
  height = 46,
  caption,
}: {
  title: string;
  kicker?: string;
  hops: PacketHop[];
  zones?: PacketZone[];
  links?: PacketLink[];
  frames: PacketFrame[];
  role?: GopherRole;
  /** stage height as a percentage of its width */
  height?: number;
  caption?: string;
}) {
  const [cur, setCur] = useState(0);
  const [playing, setPlaying] = useState(false);
  const [speed, setSpeed] = useState<(typeof SPEEDS)[number]>(1);
  const [boxW, setBoxW] = useState(W);
  const wrap = useRef<HTMLDivElement>(null);
  const H = (height / 100) * W;
  const total = frames.length;

  useEffect(() => {
    if (!playing) return;
    const id = setInterval(() => {
      setCur((c) => {
        if (c >= total - 1) {
          setPlaying(false);
          return c;
        }
        return c + 1;
      });
    }, 2600 / speed);
    return () => clearInterval(id);
  }, [playing, speed, total]);

  useEffect(() => {
    const el = wrap.current;
    if (!el) return;
    const sync = (w: number) => {
      if (w > 0) setBoxW(w);
    };
    sync(el.clientWidth);
    const ro = new ResizeObserver(([e]) => sync(e.contentRect.width));
    ro.observe(el);
    return () => ro.disconnect();
  }, []);

  const narrow = boxW > 0 && boxW < NARROW_BP;
  const nLayout = useMemo(
    () => (narrow ? buildPacketNarrow(hops, zones, frames, Math.max(300, Math.floor(boxW))) : null),
    [narrow, hops, zones, frames, boxW],
  );
  const stageW = nLayout ? nLayout.width : W;
  const stageH = nLayout ? nLayout.height : H;
  const scale = nLayout ? 1 : Math.max(0.6, Math.min(1, boxW / W));

  const f = frames[cur] ?? frames[0];
  const byId = new Map(hops.map((h) => [h.id, h]));
  const px = (h: PacketHop) =>
    nLayout?.pos.get(h.id) ?? { x: (h.x / 100) * W, y: (h.y / 100) * H };
  const to = f.to ? byId.get(f.to) : undefined;
  const from = f.from ? byId.get(f.from) : undefined;
  const at = byId.get(f.at ?? f.to ?? "");
  const lit = (id: string) => f.hot?.includes(id);
  const broken = (id: string) => f.bad?.includes(id);
  const moving = from && to ? `${from.id}>${to.id}` : "";

  // the packet's pill, sitting a little above the hop's centre
  const end = to ? px(to) : null;
  const start = from ? px(from) : end;
  const pktYOff = nLayout ? 38 : 30;
  const clampPktX = (rawX: number) => {
    if (!nLayout || !f.tag) return rawX;
    const half = Math.min(110, f.tag.length * 3.8 + 26);
    return Math.max(half + 6, Math.min(stageW - half - 6, rawX));
  };
  const pktStyle = end
    ? ({
        "--x0": `${clampPktX(start!.x)}px`,
        "--y0": `${start!.y - pktYOff}px`,
        "--x1": `${clampPktX(end.x)}px`,
        "--y1": `${end.y - pktYOff}px`,
      } as CSSProperties)
    : undefined;

  const toggle = () => {
    if (cur >= total - 1) setCur(0);
    setPlaying((p) => !p);
  };

  return (
    <figure className="anim pk">
      <div className="anim-head">
        <span className="anim-kicker">{kicker}</span>
        <span className="anim-title">{title}</span>
        <div className="anim-ctrls">
          <button className="anim-btn" onClick={() => setSpeed(SPEEDS[(SPEEDS.indexOf(speed) + 1) % SPEEDS.length])} aria-label="Playback speed" title="Playback speed">
            {speed === 0.5 ? "½×" : `${speed}×`}
          </button>
          <button className="anim-btn" onClick={() => { setPlaying(false); setCur(0); }} aria-label="Reset" title="Reset">
            <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.2" strokeLinecap="round" strokeLinejoin="round">
              <path d="M3 12a9 9 0 1 0 9-9 9.75 9.75 0 0 0-6.74 2.74L3 8" />
              <path d="M3 3v5h5" />
            </svg>
          </button>
          <button className="anim-btn" onClick={() => { setPlaying(false); setCur((c) => Math.max(0, c - 1)); }} disabled={cur === 0} aria-label="Step backward" title="Step backward">
            <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.2" strokeLinecap="round" strokeLinejoin="round">
              <polygon points="19 4 9 12 19 20 19 4" fill="currentColor" />
              <line x1="5" y1="5" x2="5" y2="19" />
            </svg>
          </button>
          <button className="anim-btn" onClick={() => { setPlaying(false); setCur((c) => Math.min(c + 1, total - 1)); }} disabled={cur >= total - 1} aria-label="Step forward" title="Step forward">
            <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.2" strokeLinecap="round" strokeLinejoin="round">
              <polygon points="5 4 15 12 5 20 5 4" fill="currentColor" />
              <line x1="19" y1="5" x2="19" y2="19" />
            </svg>
          </button>
          <button className="anim-btn anim-play" onClick={toggle}>
            {playing ? "Pause" : cur >= total - 1 && cur > 0 ? "Replay" : "Play"}
          </button>
        </div>
      </div>

      <div className="pk-scroll" ref={wrap}>
        <div className="pk-viewport" style={{ width: stageW * scale, height: stageH * scale }}>
          <div className={`pk-world ${narrow ? "pk-narrow" : ""}`} style={{ width: stageW, height: stageH, transform: `scale(${scale})` }}>
            {nLayout
              ? nLayout.zones.map((z) => (
                  <div
                    key={z.id}
                    className={`pk-zone pk-zone-${z.kind ?? "host"} ${lit(z.id) ? "hot" : ""} ${broken(z.id) ? "bad" : ""}`}
                    style={{ left: z.x, top: z.y, width: z.w, height: z.h }}
                  >
                    <span className="pk-zlabel">{z.label}</span>
                  </div>
                ))
              : zones.map((z) => (
                  <div
                    key={z.id}
                    className={`pk-zone pk-zone-${z.kind ?? "host"} ${lit(z.id) ? "hot" : ""} ${broken(z.id) ? "bad" : ""}`}
                    style={{ left: `${z.x}%`, top: `${z.y}%`, width: `${z.w}%`, height: `${z.h}%` }}
                  >
                    <span className="pk-zlabel">{z.label}</span>
                  </div>
                ))}

            <svg className="pk-svg" viewBox={`0 0 ${stageW} ${stageH}`} aria-hidden>
              {links.map((l) => {
                const a = byId.get(l.from);
                const b = byId.get(l.to);
                if (!a || !b) return null;
                const id = `${l.from}>${l.to}`;
                const rid = `${l.to}>${l.from}`;
                const A = px(a), B = px(b);
                const on = moving === id || moving === rid || lit(id) || lit(rid);
                const vertical = nLayout && Math.abs(A.x - B.x) < 24;
                return (
                  <g key={id} className={`pk-link ${on ? "hot" : ""} ${broken(id) || broken(rid) ? "bad" : ""} ${l.dashed ? "dashed" : ""}`}>
                    <line x1={A.x} y1={A.y} x2={B.x} y2={B.y} />
                    {l.label && (
                      <text
                        x={vertical ? (A.x + B.x) / 2 + 12 : (A.x + B.x) / 2}
                        y={vertical ? (A.y + B.y) / 2 + 4 : (A.y + B.y) / 2 + 20}
                        textAnchor={vertical ? "start" : "middle"}
                      >
                        {l.label}
                      </text>
                    )}
                  </g>
                );
              })}
            </svg>

            {hops.map((h) => {
              const p = nLayout?.pos.get(h.id);
              return (
                <div
                  key={h.id}
                  className={`pk-hop pk-${h.kind ?? "server"} ${lit(h.id) ? "hot" : ""} ${broken(h.id) ? "bad" : ""} ${f.to === h.id ? "here" : ""}`}
                  style={p ? { left: p.x, top: p.y } : { left: `${h.x}%`, top: `${h.y}%` }}
                >
                  <span className="pk-hlabel">{h.label}</span>
                  {h.sub && <span className="pk-hsub">{h.sub}</span>}
                </div>
              );
            })}

            {at && (() => {
              const p = nLayout?.pos.get(at.id);
              let sayStyle: CSSProperties | undefined;
              if (nLayout && p && f.say) {
                const half = Math.min(120, f.say.length * 3.8 + 14);
                let dx = 0;
                if (p.x - half < 8) dx = 8 - (p.x - half);
                else if (p.x + half > stageW - 8) dx = stageW - 8 - (p.x + half);
                if (dx !== 0) sayStyle = { translate: `${Math.round(dx)}px 0` };
              }
              return (
                <div
                  className="pk-gopher"
                  style={p ? { left: p.x, top: p.y } : { left: `${at.x}%`, top: `${at.y}%` }}
                >
                  {f.say && <span className="pk-say" style={sayStyle}>{f.say}</span>}
                  <Gopher
                    role={at.role ?? role}
                    pose={f.lost || f.beat === "problem" ? "blocked" : f.beat === "solution" ? "happy" : from ? "carry" : "idle"}
                    state={f.lost || f.beat === "problem" ? "bad" : f.beat === "solution" ? "ok" : "active"}
                    size={nLayout ? 30 : 34}
                  />
                </div>
              );
            })()}

            {end && f.tag && (
              <div key={`p${cur}`} className={`pk-packet ${from ? "fly" : ""} ${f.lost ? "lost" : ""} ${f.was ? "rewritten" : ""}`} style={pktStyle}>
                <span className="pk-env" aria-hidden />
                <span className="pk-tag">{f.tag}</span>
                {f.lost && <span className="pk-x" aria-hidden>✕</span>}
              </div>
            )}
          </div>
        </div>
      </div>

      {(f.pkt || f.dump) && (
        <div className={`pk-inspect ${f.was ? "rewritten" : ""}`}>
          {f.pkt && (
            <div className="pk-fields">
              {(["src", "dst"] as const).map((k) =>
                f.pkt![k] ? (
                  <div key={k} className={`pk-field ${f.was?.[k] ? "changed" : ""}`}>
                    <span className="pk-fk">{k === "src" ? "source" : "destination"}</span>
                    <span className="pk-fv">
                      {f.was?.[k] && <s>{f.was[k]}</s>}
                      {f.pkt![k]}
                    </span>
                  </div>
                ) : null
              )}
              {f.pkt.proto && (
                <div className="pk-field">
                  <span className="pk-fk">protocol</span>
                  <span className="pk-fv">{f.pkt.proto}</span>
                </div>
              )}
              {f.pkt.body && (
                <div className="pk-field">
                  <span className="pk-fk">carrying</span>
                  <span className="pk-fv">{f.pkt.body}</span>
                </div>
              )}
            </div>
          )}
          {f.dump && (
            <div className="pk-dump">
              <span className="pk-fk">tcpdump saw</span>
              <code>{f.dump}</code>
            </div>
          )}
        </div>
      )}

      <div className={`anim-note anim-beat-${f.beat ?? "neutral"}`}>
        <span className="anim-frameno">
          {cur + 1}/{total}
        </span>
        <span>{f.note}</span>
      </div>
      <div className="anim-dots">
        {frames.map((_, i) => (
          <button
            key={i}
            className={`anim-dot ${i === cur ? "on" : ""} ${i < cur ? "past" : ""}`}
            onClick={() => { setPlaying(false); setCur(i); }}
            aria-label={`Step ${i + 1}`}
          />
        ))}
      </div>
      {caption && <figcaption className="anim-cap">{caption}</figcaption>}
    </figure>
  );
}
