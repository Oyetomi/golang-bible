import type { CSSProperties, ReactNode } from "react";
import "./anim-domain.css";

/* ════════════════════════════════════════════════════════════════════
   MeasuredChart — bars and lines for numbers somebody measured.

   Rendered on the server, no chart library and no client JavaScript.
   Marks are SVG drawn in percentages, so a bar stretches with the page
   while text keeps its size. Category names are ordinary HTML, so a long
   one wraps instead of being cut.

   Rules the component keeps so a chapter can't break them by accident:
     • bars always start at 0, and there is no option to change that;
     • a log axis is only for lines, and the chart says when it has one;
     • every series has a name or a marker shape beside its colour;
     • the numbers are always in a table under the chart, unrounded;
     • `source` (how it was measured) is required. MDX isn't type-checked,
       so a missing one throws, and the page build fails.

   Series colours are --mc-1 … --mc-4 in anim-domain.css. They were
   checked for colour-blind separation and contrast on both themes.
   ════════════════════════════════════════════════════════════════════ */

export type ChartSeries = {
  name: string;
  /** one value per category or x value; null means "not measured" */
  values: (number | null)[];
};

export type ChartThreshold = { value: number; label: string };

type ChartCommon = {
  title: string;
  /** what the numbers are, e.g. "ms" or "requests per second" */
  unit: string;
  series: ChartSeries[];
  /** how the numbers were measured: tool, machine, load, date */
  source: string;
  /** a marked limit such as an SLO */
  threshold?: ChartThreshold;
  /** which direction is good, printed beside the unit */
  better?: "lower" | "higher";
  /** what the categories or x values are; heads the table's first column */
  xLabel?: string;
  caption?: string;
};

export type MeasuredBarProps = ChartCommon & { kind?: "bar"; categories: string[] };
export type MeasuredLineProps = ChartCommon & {
  kind: "line";
  /** numbers are placed to scale; strings are spaced evenly */
  x: (number | string)[];
  log?: "x" | "y" | "both";
};
export type MeasuredChartProps = MeasuredBarProps | MeasuredLineProps;

const MAX_SERIES = 4;

/** The number exactly as given, with thousands separators. */
export function exactNumber(n: number): string {
  const s = String(n);
  if (s.includes("e")) return s;
  const [whole, frac] = s.split(".");
  const grouped = whole.replace(/\B(?=(\d{3})+(?!\d))/g, ",");
  return frac === undefined ? grouped : `${grouped}.${frac}`;
}

/** For labels on the chart: exact when it's short, otherwise rounded. */
function shortNumber(n: number): string {
  const exact = exactNumber(n);
  if (exact.length <= 8) return exact;
  const size = Math.abs(n);
  if (size >= 1e6) return new Intl.NumberFormat("en-US", { notation: "compact", maximumSignificantDigits: 4 }).format(n);
  return new Intl.NumberFormat("en-US", { maximumSignificantDigits: size >= 1000 ? 6 : 4 }).format(n);
}

function check(p: MeasuredChartProps): (number | string)[] {
  const where = `MeasuredChart "${p.title}"`;
  const points = p.kind === "line" ? p.x : p.categories;
  if (!p.source?.trim()) throw new Error(`${where} needs a source line that says how the numbers were measured.`);
  if (!points?.length) throw new Error(`${where} has no ${p.kind === "line" ? "x values" : "categories"}.`);
  if (!p.series?.length) throw new Error(`${where} has no series.`);
  if (p.series.length > MAX_SERIES) {
    throw new Error(`${where} has ${p.series.length} series. Use at most ${MAX_SERIES}, or split it into two charts.`);
  }
  if (p.kind !== "line" && "log" in p) throw new Error(`${where}: bars start at 0, so they can't use a log axis. Use kind="line".`);
  for (const s of p.series) {
    if (s.values.length !== points.length) {
      throw new Error(`${where}: series "${s.name}" has ${s.values.length} values for ${points.length} positions.`);
    }
    for (const v of s.values) {
      if (v !== null && !Number.isFinite(v)) throw new Error(`${where}: series "${s.name}" has a value that isn't a number.`);
    }
  }
  return points;
}

export function MeasuredChart(props: MeasuredChartProps) {
  const points = check(props);
  const { title, unit, series, source, threshold, better, xLabel, caption } = props;
  const isLine = props.kind === "line";
  const first = xLabel ?? (isLine ? "x" : "Case");
  return (
    <figure className="mc" aria-label={`${title}. ${isLine ? "Line" : "Bar"} chart.`}>
      <div className="mc-head">
        <span className="mc-kicker">measured</span>
        <span className="mc-title">{title}</span>
        <span className="mc-unit">
          {unit}
          {better && `, ${better} is better`}
        </span>
      </div>
      <p className="dm-sr">
        {isLine ? "A line chart" : "A bar chart"} of {series.length === 1 ? "one series" : `${series.length} series`}. Its
        numbers are in the table that follows.
      </p>
      <div className="mc-body" aria-hidden="true">
        {isLine ? <Lines {...props} /> : <Bars {...(props as MeasuredBarProps)} />}
      </div>
      <details className="mc-data">
        <summary>Show the numbers</summary>
        <div className="mc-scroll" tabIndex={0} role="region" aria-label={`${title}: the numbers`}>
          <table>
            <caption>
              {title}, in {unit}
              {threshold && `. ${threshold.label}: ${exactNumber(threshold.value)}`}
            </caption>
            <thead>
              <tr>
                <th scope="col">{first}</th>
                {series.map((s) => (
                  <th key={s.name} scope="col">
                    {s.name}
                  </th>
                ))}
              </tr>
            </thead>
            <tbody>
              {points.map((p, i) => (
                <tr key={i}>
                  <th scope="row">{typeof p === "number" ? exactNumber(p) : p}</th>
                  {series.map((s) => {
                    const v = s.values[i];
                    return <td key={s.name}>{v === null ? "not measured" : <data value={String(v)}>{exactNumber(v)}</data>}</td>;
                  })}
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </details>
      <figcaption className="mc-foot">
        {caption && <span className="mc-cap">{caption}</span>}
        <span className="mc-source">
          <b>How it was measured:</b> {source}
        </span>
      </figcaption>
    </figure>
  );
}

const slotVar = (i: number) => ({ "--mc-c": `var(--mc-${i + 1})` }) as CSSProperties;

/* ── bars ─────────────────────────────────────────────────────────── */

function Bars({ categories, series, threshold }: MeasuredBarProps) {
  const all = series.flatMap((s) => s.values).filter((v): v is number => v !== null);
  if (threshold) all.push(threshold.value);
  const lo = Math.min(0, ...all);
  const hi = Math.max(0, ...all);
  const span = hi - lo || 1;
  const at = (v: number) => ((v - lo) / span) * 100;
  const zero = at(0);
  const labels = series.flatMap((s) => s.values).map((v) => (v === null ? "not measured" : shortNumber(v)));
  const room = `calc(${Math.max(...labels.map((l) => l.length))}ch + 14px)`;
  const grouped = series.length > 1;

  const track = (key: string, value?: number | null, slot = 0, kind = "") => (
    <div key={key} className={`mc-track ${kind}`} style={slotVar(slot)}>
      <svg width="100%" height="100%">
        <line className="mc-base" x1={`${zero}%`} x2={`${zero}%`} y1="0" y2="100%" />
        {typeof value === "number" && value !== 0 && (
          <rect
            className={value < 0 ? "mc-bar neg" : "mc-bar"}
            x={`${Math.min(zero, at(value))}%`}
            y="50%"
            width={`${Math.abs(at(value) - zero)}%`}
            height="16"
          />
        )}
        {threshold && (
          <line className="mc-limit" x1={`${at(threshold.value)}%`} x2={`${at(threshold.value)}%`} y1="0" y2="100%" />
        )}
        {value !== undefined && (
          <text className={value === null ? "mc-none" : "mc-val"} x={`${value === null ? zero : Math.max(zero, at(value))}%`} dx="7" y="50%" dy="4.5">
            {value === null ? "not measured" : shortNumber(value)}
          </text>
        )}
      </svg>
    </div>
  );

  return (
    <div className={`mc-bars ${grouped ? "grouped" : ""}`} style={{ "--mc-room": room } as CSSProperties}>
      {threshold && (
        <div className="mc-limit-row">
          <span
            className="mc-limit-name"
            style={at(threshold.value) > 50 ? { right: `${100 - at(threshold.value)}%` } : { left: `${at(threshold.value)}%` }}
          >
            {threshold.label}: {exactNumber(threshold.value)}
          </span>
        </div>
      )}
      {categories.map((c, i) => {
        if (!grouped) {
          return [
            <span key={`l${i}`} className="mc-label">
              {c}
            </span>,
            track(`t${i}`, series[0].values[i]),
          ];
        }
        return [
          <span key={`g${i}`} className="mc-label mc-group">
            {c}
          </span>,
          track(`gt${i}`, undefined, 0, "mc-spacer"),
          ...series.flatMap((s, k) => [
            <span key={`l${i}-${k}`} className="mc-label mc-name" style={slotVar(k)}>
              <i className="mc-swatch" />
              {s.name}
            </span>,
            track(`t${i}-${k}`, s.values[i], k),
          ]),
        ];
      })}
      <div className="mc-zero" style={{ "--mc-at": `${zero}%` } as CSSProperties}>
        <span>0</span>
      </div>
    </div>
  );
}

/* ── lines ────────────────────────────────────────────────────────── */

const PLOT_H = 240;
const PAD_X = 4; // percent of the plot kept free on each side
/* rough drawn widths of the plot, used only to decide which labels fit */
const FITS = { wide: 560, narrow: 210 };
const CHAR = 7.6;

function niceTicks(hi: number, lo = 0): number[] {
  const raw = (hi - lo || 1) / 4;
  const mag = 10 ** Math.floor(Math.log10(raw));
  const step = [1, 2, 2.5, 5, 10].map((m) => m * mag).find((s) => s >= raw * 0.999) ?? 10 * mag;
  const out: number[] = [];
  for (let i = Math.floor(lo / step); i <= Math.ceil(hi / step - 1e-9); i++) out.push(Number((i * step).toPrecision(12)));
  return out;
}

function logTicks(lo: number, hi: number): number[] {
  const a = Math.floor(Math.log10(lo) + 1e-9);
  const b = Math.max(a + 1, Math.ceil(Math.log10(hi) - 1e-9));
  return Array.from({ length: b - a + 1 }, (_, i) => Number(`1e${a + i}`));
}

/** Walk left to right and keep each label that clears the last one kept. */
function thin(at: number[], text: string[], width: number): boolean[] {
  const half = text.map((t) => (Math.min(t.length, 12) * CHAR) / 2 + 5);
  const px = at.map((p) => (p / 100) * width);
  const keep = at.map(() => false);
  const last = at.length - 1;
  let edge = -Infinity;
  for (let i = 0; i <= last; i++) {
    const clearsEnd = i === last || px[i] + half[i] <= px[last] - half[last];
    if (px[i] - half[i] >= edge && clearsEnd) {
      keep[i] = true;
      edge = px[i] + half[i];
    }
  }
  return keep;
}

const only = (wide: boolean, narrow: boolean) => (wide && narrow ? "" : wide ? "mc-wide" : narrow ? "mc-narrow" : null);

const MARKER: ReactNode[] = [
  <circle key="c" r="4.5" />,
  <rect key="s" x="-4.2" y="-4.2" width="8.4" height="8.4" />,
  <path key="t" d="M0 -5.6 L5.4 4 L-5.4 4 Z" />,
  <path key="d" d="M0 -6 L6 0 L0 6 L-6 0 Z" />,
];
const DASH = [undefined, "8 4", "2 4", "10 4 2 4"];

function Lines({ x, log, series, unit, threshold, xLabel }: MeasuredLineProps) {
  const logX = log === "x" || log === "both";
  const logY = log === "y" || log === "both";
  const scaled = x.every((v): v is number => typeof v === "number");

  /* x positions, in percent of the plot */
  const xs = x.map((v, i) => {
    if (x.length === 1) return 50;
    let t = i / (x.length - 1);
    if (scaled) {
      const f = logX ? Math.log10 : (n: number) => n;
      const nums = (x as number[]).filter((n) => !logX || n > 0).map(f);
      const a = Math.min(...nums);
      const b = Math.max(...nums);
      if (logX && (v as number) <= 0) return null;
      t = b === a ? 0.5 : (f(v as number) - a) / (b - a);
    }
    return PAD_X + t * (100 - 2 * PAD_X);
  });

  /* y scale. A linear axis starts at 0; a log axis starts at a power of ten. */
  const drawable = (v: number | null): v is number => v !== null && (!logY || v > 0);
  const vals = series.flatMap((s) => s.values).filter(drawable);
  if (threshold && drawable(threshold.value)) vals.push(threshold.value);
  if (!vals.length) vals.push(logY ? 1 : 0);
  const ticks = logY ? logTicks(Math.min(...vals), Math.max(...vals)) : niceTicks(Math.max(0, ...vals), Math.min(0, ...vals));
  const f = logY ? Math.log10 : (n: number) => n;
  const y0 = f(ticks[0]);
  const y1 = f(ticks[ticks.length - 1]);
  const y = (v: number) => PLOT_H - ((f(v) - y0) / (y1 - y0 || 1)) * PLOT_H;

  const skipped =
    series.flatMap((s) => s.values).filter((v, i) => v !== null && (!drawable(v) || xs[i % x.length] === null)).length;

  /* label every point of a single short series; otherwise label the ends */
  const longest = Math.max(...series.flatMap((s) => s.values).map((v) => (v === null ? 0 : shortNumber(v).length)));
  const fits = (w: number) => series.length === 1 && x.length * (longest * CHAR + 10) <= w;
  const pointLabels = only(fits(FITS.wide), fits(FITS.narrow));

  const ends = series.map((s, k) => {
    for (let i = x.length - 1; i >= 0; i--) {
      const v = s.values[i];
      if (drawable(v) && xs[i] !== null) return { k, v, y: y(v) };
    }
    return null;
  });
  const roomy = ends.filter((e) => e && !ends.some((o) => o && o.k !== e.k && Math.abs(o.y - e.y) < 20));
  const endLabels = series.length > 1 ? roomy : [];

  const xText = x.map((v) => (typeof v === "number" ? shortNumber(v) : v));
  const placed = xs.map((p) => p ?? 0);
  const wideX = thin(placed, xText, FITS.wide);
  const narrowX = thin(placed, xText, FITS.narrow);

  /* a point's number sits above it, or below when the top edge or the limit line is in the way */
  const limitY = threshold && drawable(threshold.value) ? y(threshold.value) : null;
  const labelY = (py: number) => {
    const blocked = py < 18 || (limitY !== null && py - limitY > 4 && py - limitY < 28);
    return blocked && py < PLOT_H - 24 ? 20 : -11;
  };

  /* each hover column runs halfway to its neighbours, so pointing at a mark always shows that mark */
  const drawn = xs.filter((p) => p !== null).sort((a, b) => a - b);
  const column = (p: number) => {
    const before = drawn.filter((q) => q < p).at(-1);
    const after = drawn.find((q) => q > p);
    const from = before === undefined ? 0 : (before + p) / 2;
    const to = after === undefined ? 100 : (p + after) / 2;
    return { left: `${from}%`, width: `${to - from}%`, "--at": p, "--mark": `${((p - from) / (to - from)) * 100}%` } as CSSProperties;
  };

  const tickText = ticks.map(shortNumber);
  const gut = `${Math.max(...tickText.map((t) => t.length))}ch`;

  return (
    <div className="mc-lines" style={{ "--mc-gut": gut } as CSSProperties}>
      {series.length > 1 && (
        <div className="mc-legend">
          {series.map((s, k) => (
            <span key={s.name} style={slotVar(k)}>
              <svg width="34" height="14">
                <line className="mc-path" x1="1" x2="33" y1="7" y2="7" strokeDasharray={DASH[k]} />
                <g className="mc-dot" transform="translate(17 7)">
                  {MARKER[k]}
                </g>
              </svg>
              {s.name}
            </span>
          ))}
        </div>
      )}
      <span className="mc-axis-y">
        {unit}
        {logY && " (log scale: each gridline is 10 times the one below)"}
      </span>
      <div className="mc-frame" style={{ height: PLOT_H }}>
        <div className="mc-yticks">
          {ticks.map((t, i) => (
            <span key={t} style={{ top: y(t) }}>
              {tickText[i]}
            </span>
          ))}
        </div>
        <div className="mc-plot">
          <svg width="100%" height={PLOT_H}>
            {ticks.map((t) => (
              <line key={t} className={t === 0 || (logY && t === ticks[0]) ? "mc-base" : "mc-grid"} x1="0" x2="100%" y1={y(t)} y2={y(t)} />
            ))}
            {threshold && drawable(threshold.value) && (
              <line className="mc-limit" x1="0" x2="100%" y1={y(threshold.value)} y2={y(threshold.value)} />
            )}
            {series.map((s, k) => {
              let d = "";
              let pen = false;
              s.values.forEach((v, i) => {
                const px = xs[i];
                if (!drawable(v) || px === null) {
                  pen = false;
                  return;
                }
                d += `${pen ? "L" : "M"}${px} ${y(v)}`;
                pen = true;
              });
              return (
                <g key={s.name} style={slotVar(k)}>
                  <svg width="100%" height={PLOT_H} viewBox={`0 0 100 ${PLOT_H}`} preserveAspectRatio="none" overflow="visible">
                    <path className="mc-path" d={d} strokeDasharray={DASH[k]} vectorEffect="non-scaling-stroke" />
                  </svg>
                  {s.values.map((v, i) =>
                    drawable(v) && xs[i] !== null ? (
                      <svg key={i} x={`${xs[i]}%`} y={y(v)} overflow="visible">
                        <g className="mc-dot">{MARKER[k]}</g>
                        {pointLabels !== null && (
                          <text className={`mc-val ${pointLabels}`} y={labelY(y(v))} textAnchor="middle">
                            {shortNumber(v)}
                          </text>
                        )}
                      </svg>
                    ) : null,
                  )}
                </g>
              );
            })}
          </svg>
          {threshold && drawable(threshold.value) && (
            <span className="mc-limit-name" style={{ top: y(threshold.value) }}>
              {threshold.label}: {exactNumber(threshold.value)}
            </span>
          )}
          {x.map((v, i) =>
            xs[i] === null ? null : (
              <div key={i} className={`mc-hit ${xs[i]! > 55 ? "left" : ""}`} style={column(xs[i]!)}>
                <div className="mc-tip">
                  <span className="mc-tip-x">
                    {xLabel ? `${xLabel}: ` : ""}
                    {typeof v === "number" ? exactNumber(v) : v}
                  </span>
                  {series.map((s, k) => {
                    const n = s.values[i];
                    return (
                      <span key={s.name} style={slotVar(k)}>
                        <i className="mc-key" />
                        <b>{n === null ? "not measured" : exactNumber(n)}</b> {s.name}
                      </span>
                    );
                  })}
                </div>
              </div>
            ),
          )}
          <div className="mc-xticks">
            {xText.map((t, i) => {
              const cls = only(wideX[i], narrowX[i]);
              return cls === null || xs[i] === null ? null : (
                <span key={i} className={cls} style={{ left: `${xs[i]}%` }}>
                  {t}
                </span>
              );
            })}
          </div>
        </div>
        {endLabels.length > 0 && (
          <div className="mc-ends">
            {endLabels.map((e) => (
              <span key={e!.k} style={{ top: e!.y }}>
                <b>{shortNumber(e!.v)}</b>
                <span className="mc-end-name"> {series[e!.k].name}</span>
              </span>
            ))}
            {/* holds the column open at the width of its longest label */}
            {endLabels.map((e) => (
              <span key={`w${e!.k}`} className="mc-hold">
                <b>{shortNumber(e!.v)}</b>
                <span className="mc-end-name"> {series[e!.k].name}</span>
              </span>
            ))}
          </div>
        )}
      </div>
      {(xLabel || logX) && (
        <span className="mc-axis-x">
          {xLabel ?? "x"}
          {logX && " (log scale)"}
        </span>
      )}
      {skipped > 0 && (
        <span className="mc-axis-x">
          {skipped === 1 ? "One value is" : `${skipped} values are`} 0 or below and can&apos;t be drawn on a log scale. See the table.
        </span>
      )}
    </div>
  );
}
