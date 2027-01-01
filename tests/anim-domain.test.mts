import assert from "node:assert/strict";
import { test } from "node:test";
import { createRequire } from "node:module";
import * as React from "react";
import { renderToStaticMarkup } from "react-dom/server";
import type * as Domain from "../components/course/anim-domain";
import type * as Chart from "../components/course/MeasuredChart";

/* The components are loaded with require, so two things Next does have to be
   done here: stylesheets are skipped, and JSX finds React. tsconfig keeps
   "jsx": "preserve" for Next, which makes tsx compile to React.createElement. */
const require = createRequire(import.meta.url);
require.extensions[".css"] = () => {};
(globalThis as { React?: typeof React }).React = React;
const D = require("../components/course/anim-domain.tsx") as typeof Domain;
const { MeasuredChart, exactNumber } = require("../components/course/MeasuredChart.tsx") as typeof Chart;
const { mdxComponents } = require("../mdx-components.tsx") as { mdxComponents: Record<string, unknown> };

const h = React.createElement;
const render = (node: React.ReactElement) => renderToStaticMarkup(node);
const text = (html: string) =>
  html.replace(/<[^>]+>/g, "").replaceAll("&#x27;", "'").replaceAll("&quot;", '"').replaceAll("&amp;", "&");

/** `ids` all exist in `known`. */
function known(where: string, ids: (string | undefined)[], all: Iterable<string>) {
  const set = new Set(all);
  for (const id of ids) if (id !== undefined) assert.ok(set.has(id), `${where}: id "${id}" doesn't exist`);
}
const ids = (list: { id: string }[]) => list.map((x) => x.id);

type AnyFrame = { note: string; beat?: string };
type Any = React.ComponentType<{ frames?: AnyFrame[]; caption?: string }>;
const ANIMS: [name: string, component: Any, frames: AnyFrame[]][] = [
  ["EventStormAnim", D.EventStormAnim as Any, D.DEFAULT_STORM_FRAMES],
  ["ContextMapAnim", D.ContextMapAnim as Any, D.DEFAULT_CONTEXT_FRAMES],
  ["AggregateAnim", D.AggregateAnim as Any, D.DEFAULT_AGGREGATE_FRAMES],
  ["PartitionAnim", D.PartitionAnim as Any, D.DEFAULT_PARTITION_FRAMES],
  ["UpcastAnim", D.UpcastAnim as Any, D.DEFAULT_UPCAST_FRAMES],
  ["ReadModelAnim", D.ReadModelAnim as Any, D.DEFAULT_READMODEL_FRAMES],
  ["ProcessManagerAnim", D.ProcessManagerAnim as Any, D.DEFAULT_PROCESS_FRAMES],
  ["KilledAnim", D.KilledAnim as Any, D.DEFAULT_KILL_FRAMES],
  ["TraceAnim", D.TraceAnim as Any, D.DEFAULT_TRACE_FRAMES],
];

for (const [name, Component, frames] of ANIMS) {
  test(`${name} renders with no props, and every default frame renders on its own`, () => {
    const html = render(h(Component));
    assert.match(html, /<figure class="anim">/);
    assert.equal(html.match(/class="anim-dot[ "]/g)?.length, frames.length, "one dot per frame");
    assert.ok(text(html).includes(frames[0].note), "starts on the first note");
    assert.match(html, /aria-label="Step backward"/);
    frames.forEach((f, i) => {
      const one = render(h(Component, { frames: [f] }));
      assert.ok(text(one).includes(f.note), `frame ${i + 1} shows its note`);
      assert.doesNotMatch(one, /undefined|NaN|\[object/, `frame ${i + 1}`);
    });
  });
  test(`${name} and MeasuredChart are registered for MDX`, () => {
    assert.equal(mdxComponents[name], Component);
    assert.equal(mdxComponents.MeasuredChart, MeasuredChart);
  });
}

/* ── every id exists, and the claims hold ─────────────────────────── */

test("event storm: notes, areas and highlights exist, and notes never leave the wall", () => {
  const notes = ids(D.DEFAULT_STORM_NOTES);
  known("areas", D.DEFAULT_STORM_NOTES.map((n) => n.area), ids(D.DEFAULT_STORM_AREAS));
  let before: string[] = [];
  D.DEFAULT_STORM_FRAMES.forEach((f, i) => {
    known(`frame ${i + 1} show`, f.show, notes);
    known(`frame ${i + 1} hot`, f.hot ?? [], f.show);
    known(`frame ${i + 1} keeps earlier notes`, before, f.show);
    before = f.show;
    const html = render(h(D.EventStormAnim, { frames: [f] }));
    for (const n of D.DEFAULT_STORM_NOTES) {
      assert.equal(html.split(`data-glide="${n.id}"`).length - 1, f.show.includes(n.id) ? 1 : 0, `frame ${i + 1}: ${n.id} drawn once or not at all`);
    }
  });
});

test("event storm: the time layout puts events in slot order", () => {
  const f = D.DEFAULT_STORM_FRAMES.find((x) => x.layout === "time")!;
  const html = render(h(D.EventStormAnim, { frames: [f] }));
  const events = D.DEFAULT_STORM_NOTES.filter((n) => n.kind === "event").sort((a, b) => a.slot - b.slot);
  const at = events.map((n) => html.indexOf(`data-glide="${n.id}"`));
  assert.deepEqual(at, [...at].sort((a, b) => a - b));
});

test("context map: ids exist, and words change only through a translation layer", () => {
  const areas = ids(D.DEFAULT_CONTEXT_AREAS);
  const links = ids(D.DEFAULT_CONTEXT_LINKS);
  for (const l of D.DEFAULT_CONTEXT_LINKS) known(`link ${l.id}`, [l.from, l.to], areas);
  D.DEFAULT_CONTEXT_FRAMES.forEach((f, i) => {
    const where = `frame ${i + 1}`;
    known(`${where} links`, f.links, links);
    known(`${where} noLayer`, f.noLayer ?? [], f.links);
    known(`${where} hot/bad`, [...(f.hot ?? []), ...(f.bad ?? [])], [...areas, ...f.links]);
    known(`${where} message`, [f.message?.at], [...areas, ...f.links]);
    if (f.message?.was) {
      const link = D.DEFAULT_CONTEXT_LINKS.find((l) => l.id === f.message!.at);
      assert.equal(link?.kind, "translated", `${where}: only a translation layer rewrites words`);
      assert.ok(!f.noLayer?.includes(link!.id), `${where}: the layer is drawn`);
      assert.equal(f.message.was.length, f.message.words.length);
    }
    // with no layer drawn, Disputes must be reading the network's own words
    if (f.noLayer?.length && f.message) assert.equal(f.message.name, "chargeback.filed", where);
  });
});

test("aggregate: a save works only on the current version, and a refusal is followed by a reload", () => {
  const frames = D.DEFAULT_AGGREGATE_FRAMES;
  const refusedAt = new Map<string, number>();
  frames.forEach((f, i) => {
    const where = `frame ${i + 1}`;
    known(`${where} writers`, ids(f.writers), ids(D.DEFAULT_AGGREGATE_WRITERS));
    known(`${where} hot`, f.hot ?? [], f.boundaries.flatMap((b) => ids(b.parts)));
    for (const w of f.writers) {
      known(`${where} target`, [w.target], ids(f.boundaries));
      const now = f.boundaries.find((b) => b.id === w.target)!.version;
      if (w.state === "saved") assert.equal(now, w.copy! + 1, `${where}: ${w.id}'s save moves its own version on by one`);
      if (w.state === "refused") {
        assert.ok(w.copy! < now, `${where}: ${w.id} is refused because its copy is old`);
        const before = frames[i - 1].boundaries.find((b) => b.id === w.target)!;
        assert.deepEqual(f.boundaries.find((b) => b.id === w.target), before, `${where}: a refused save changes nothing`);
        refusedAt.set(`${w.id}/${w.target}`, i);
      }
      if (w.state === "loaded" || w.state === "reloaded") assert.ok(w.copy! <= now, where);
      if (w.state === "reloaded") assert.equal(w.copy, now, `${where}: a reload gets the current version`);
      const refused = refusedAt.get(`${w.id}/${w.target}`);
      if (w.state === "saved" && refused !== undefined) {
        const reload = frames.slice(refused + 1, i).some((x) => x.writers.some((y) => y.id === w.id && y.state === "reloaded" && y.copy === w.copy));
        assert.ok(reload, `${where}: ${w.id} reloads between the refusal and the save`);
      }
    }
  });
  assert.equal(refusedAt.size, 2, "one refusal in the narrow boundary, one in the wide one");
  // the wide-boundary refusal is a false conflict: the part Ben wants hasn't changed
  const wide = frames.filter((f) => f.boundaries[0].id === "m4");
  const d18 = wide.map((f) => f.boundaries[0].parts.find((p) => p.id === "m-d18")!.value);
  assert.equal(new Set(d18).size, 1);
});

test("partitions: ids exist, order holds inside a partition, and lost progress means a second delivery", () => {
  const events = D.DEFAULT_PARTITION_EVENTS;
  const parts = ids(D.DEFAULT_PARTITIONS);
  const people = ids(D.DEFAULT_PARTITION_CONSUMERS);
  known("event keys", events.map((e) => e.key), D.DEFAULT_PARTITION_KEYS.map((k) => k.key));
  known("key partitions", D.DEFAULT_PARTITION_KEYS.map((k) => k.partition), parts);
  assert.equal(new Set(D.DEFAULT_PARTITION_KEYS.map((k) => k.key)).size, D.DEFAULT_PARTITION_KEYS.length, "a key has one partition");
  const home = (id: string) => D.DEFAULT_PARTITION_KEYS.find((k) => k.key === events.find((e) => e.id === id)!.key)!.partition;
  D.DEFAULT_PARTITION_FRAMES.forEach((f, i, all) => {
    const where = `frame ${i + 1}`;
    known(`${where} handled`, f.handled.map((x) => x.event), ids(events.slice(0, f.produced)));
    known(`${where} consumers`, [...f.handled.map((x) => x.by), ...Object.values(f.assign), ...(f.down ?? [])], people);
    known(`${where} partitions`, [...Object.keys(f.assign), ...Object.keys(f.recorded)], parts);
    for (const p of parts) {
      const log = events.slice(0, f.produced).filter((e) => home(e.id) === p).map((e) => e.id);
      const done = f.handled.map((x) => x.event).filter((id) => home(id) === p);
      assert.deepEqual([...new Set(done)], log.slice(0, new Set(done).size), `${where}: ${p} is handled in log order`);
      assert.ok(f.recorded[p] <= new Set(done).size, `${where}: progress is recorded after the work`);
      // whoever takes over starts at the recorded progress
      const before = all[i - 1];
      if (before && before.assign[p] !== f.assign[p]) {
        const fresh = f.handled.slice(before.handled.length).filter((x) => home(x.event) === p);
        assert.equal(fresh[0].event, log[before.recorded[p]], `${where}: the new reader starts from recorded progress`);
        assert.ok(before.handled.some((x) => x.event === fresh[0].event), `${where}: which repeats the unrecorded event`);
      }
    }
  });
  const order = D.DEFAULT_PARTITION_FRAMES.at(-1)!.handled.map((x) => events.findIndex((e) => e.id === x.event));
  assert.notDeepEqual(order, [...order].sort((a, b) => a - b), "across partitions the order is not kept");
});

test("upcasting: ids exist, converters form a chain, and the handler finishes only version 3", () => {
  const steps = D.DEFAULT_UPCAST_STEPS;
  const newest = Math.max(...steps.map((s) => s.to));
  steps.forEach((s, i) => {
    assert.equal(s.to, s.from + 1);
    if (i) assert.equal(s.from, steps[i - 1].to);
  });
  let done: string[] = [];
  D.DEFAULT_UPCAST_FRAMES.forEach((f, i) => {
    const where = `frame ${i + 1}`;
    known(`${where} at`, [f.at], ["store", "handler", ...ids(steps)]);
    known(`${where} events`, [f.event, ...f.handled], ids(D.DEFAULT_UPCAST_EVENTS));
    known(`${where} fields`, [...(f.changed ?? []), ...(f.wrong ?? [])], (f.fields ?? []).map(([k]) => k));
    const step = steps.find((s) => s.id === f.at);
    if (step) {
      assert.equal(f.version, step.to, `${where}: a converter hands on its own version`);
      const stored = D.DEFAULT_UPCAST_EVENTS.find((e) => e.id === f.event)!.version;
      assert.ok(stored <= step.from, `${where}: newer events skip this converter`);
    }
    if (f.at === "handler" && f.version !== newest) assert.ok(f.wrong?.length, `${where}: an old shape at the handler is shown as wrong`);
    if (f.handled.length > done.length && f.at === "handler") assert.equal(f.version, newest, where);
    known(`${where} keeps what was handled`, done, f.handled);
    done = f.handled;
  });
  assert.deepEqual(done, ids(D.DEFAULT_UPCAST_EVENTS));
});

test("read model: the rows match the log, a replay sends nothing, and reads move only when caught up", () => {
  /* the same two tables, worked out here from the event text */
  const project = (n: number) => {
    const open = new Map<string, number>();
    const closed = new Map<string, number>();
    for (const e of D.DEFAULT_READMODEL_EVENTS.slice(0, n)) {
      const [, id, what, amount] = e.label.match(/^(\S+) (\w+)(?: \$(\d+))?$/)!;
      if (what === "opened") open.set(id, Number(amount));
      else {
        closed.set(id, open.get(id)!);
        open.delete(id);
      }
    }
    const sum = (m: Map<string, number>) => [...m.values()].reduce((a, b) => a + b, 0);
    return { v1: [`${open.size}`, `${closed.size}`], v2: [`${open.size}, $${sum(open)}`, `${closed.size}, $${sum(closed)}`] };
  };
  D.DEFAULT_READMODEL_FRAMES.forEach((f, i, all) => {
    const where = `frame ${i + 1}`;
    known(`${where} reads`, [f.reads], ids(f.tables));
    assert.ok(f.log <= D.DEFAULT_READMODEL_EVENTS.length);
    for (const t of f.tables) {
      assert.ok(t.at <= f.log, where);
      assert.deepEqual(t.rows.map(([, v]) => v), project(t.at)[t.id as "v1" | "v2"], `${where}: ${t.id} after ${t.at} events`);
    }
    assert.equal(f.sender!.sent, f.log, `${where}: one email per event, however often tables are rebuilt`);
    const before = all[i - 1];
    if (before) {
      assert.equal(f.sender!.sent - before.sender!.sent, f.log - before.log, `${where}: only new events send email`);
      if (before.reads !== f.reads) assert.equal(before.tables.find((t) => t.id === f.reads)!.at, before.log, `${where}: switch only after catching up`);
    }
    const live = f.tables.filter((t) => t.state === "live");
    assert.deepEqual(ids(live), [f.reads], `${where}: the live table is the one being read`);
  });
});

test("process manager: every reaction follows a rule, and a late deadline does nothing", () => {
  const rules = D.DEFAULT_PROCESS_RULES;
  const states = ids(D.DEFAULT_PROCESS_STATES);
  for (const r of rules) known(`rule ${r.id}`, [r.in, r.to], states);
  assert.equal(new Set(rules.map((r) => `${r.in}/${r.on}`)).size, rules.length, "at most one rule per state and message");
  const at = new Map<string, string>();
  D.DEFAULT_PROCESS_FRAMES.forEach((f, i) => {
    const where = `frame ${i + 1}`;
    known(`${where} state`, [f.state], states);
    known(`${where} rule`, [f.rule], ids(rules));
    // D-22 joins the story while it is waiting, having opened off stage
    const from = at.get(f.subject) ?? (f.arrives?.name === "DisputeOpened" ? "new" : "waiting");
    const match = rules.find((r) => r.in === from && r.on === f.arrives?.name);
    assert.equal(f.rule, match?.id, `${where}: the rule for "${from}" on ${f.arrives?.name}`);
    assert.equal(f.state, match?.to ?? from, `${where}: ends in the right state`);
    at.set(f.subject, f.state);
  });
  const late = D.DEFAULT_PROCESS_FRAMES.find((f) => f.arrives?.timer && f.state === "sent")!;
  assert.equal(late.rule, undefined);
  const html = text(render(h(D.ProcessManagerAnim, { frames: [late] })));
  assert.match(html, /sendsnothing/);
  assert.ok(D.DEFAULT_PROCESS_FRAMES.some((f) => f.arrives?.timer && f.rule), "and the deadline can also win");
});

test("killed: places exist, what's in a file survives, and the news is always somewhere", () => {
  const places = ids(D.DEFAULT_KILL_PLACES);
  const at = (f: (typeof D.DEFAULT_KILL_FRAMES)[number], id: string) => f.things.find((t) => t.id === id);
  D.DEFAULT_KILL_FRAMES.forEach((f, i) => {
    known(`frame ${i + 1}`, [...f.things.map((t) => t.in), f.down, f.back], places);
    assert.equal(new Set(ids(f.things)).size, f.things.length);
    const before = D.DEFAULT_KILL_FRAMES[i - 1];
    if (!before) return;
    if (before.down) assert.equal(f.back, before.down, `frame ${i + 1}: what died comes back`);
    for (const t of before.things) if (["database", "mail"].includes(t.in)) assert.ok(at(f, t.id), `frame ${i + 1}: ${t.id} is still there`);
    if (at(before, "news")) assert.ok(at(f, "msg") || at(f, "inbox") || at(f, "news")?.tone === "wait", `frame ${i + 1}: the news isn't lost`);
  });
  assert.equal(D.DEFAULT_KILL_FRAMES.filter((f) => f.down).length, 3, "three kills, as the title says");
});

test("trace: ids exist, spans start inside their parents' time, and the wait fills the gap", () => {
  const spans = D.DEFAULT_TRACE_SPANS;
  const get = (id: string) => spans.find((s) => s.id === id)!;
  known("parents", spans.map((s) => s.parent), ids(spans));
  for (const s of spans) if (s.parent) assert.ok(s.start >= get(s.parent).start, `${s.id} starts after ${s.parent}`);
  assert.equal(get("wait").start, get("tx").start + get("tx").ms, "the wait starts when the transaction commits");
  assert.equal(get("wait").start + get("wait").ms, get("pub").start, "and ends when the relay picks the row up");
  const end = Math.max(...spans.map((s) => s.start + s.ms));
  D.DEFAULT_TRACE_FRAMES.forEach((f, i) => {
    known(`frame ${i + 1} show`, f.show, ids(spans));
    known(`frame ${i + 1} hot/split`, [...(f.hot ?? []), ...(f.split ?? [])], f.show);
    assert.ok((f.now ?? 0) <= end);
    const html = render(h(D.TraceAnim, { frames: [f] }));
    assert.equal(html.match(/class="dm-trace[ "]/g)?.length, f.split?.length ? 2 : 1, `frame ${i + 1}: number of traces`);
  });
  // a span that lost its trace starts the new one, so it is drawn as a root
  const broken = render(h(D.TraceAnim, { frames: [D.DEFAULT_TRACE_FRAMES[5]] }));
  assert.deepEqual([...broken.matchAll(/--d:\s*(\d)/g)].map((m) => Number(m[1])), [0, 1, 0, 1, 2]);
  // the numbers quoted in the notes are the numbers drawn
  const told = D.DEFAULT_TRACE_FRAMES[4].note;
  assert.ok(told.includes(`${get("call").start + get("call").ms} ms`) && told.includes(`${get("wait").ms} of those`));
  assert.ok(D.DEFAULT_TRACE_FRAMES[2].note.includes(`${get("req").ms} ms`));
});

/* ── MeasuredChart ────────────────────────────────────────────────── */

const cells = (html: string) => [...html.matchAll(/<td>(.*?)<\/td>/g)].map((m) => m[1]);
const given = (html: string) => cells(html).map((c) => c.match(/^<data value="([^"]*)">/)?.[1] ?? c);

test("chart: the table holds exactly the numbers given", () => {
  const series = [
    { name: "one boundary per merchant", values: [0.1 + 0.2, 1234567.891, -4.5] },
    { name: "one boundary per dispute", values: [0, 1e-7, null] },
  ];
  for (const html of [
    render(h(MeasuredChart, { title: "T", unit: "ms", source: "s", series, categories: ["a", "b", "c"] })),
    render(h(MeasuredChart, { kind: "line", title: "T", unit: "ms", source: "s", series, x: [1, 10, 100] })),
  ]) {
    assert.deepEqual(given(html), ["0.30000000000000004", "0", "1234567.891", "1e-7", "-4.5", "not measured"]);
    assert.deepEqual(cells(html).map(text), ["0.30000000000000004", "0", "1,234,567.891", "1e-7", "-4.5", "not measured"]);
    assert.match(html, /<details class="mc-data"><summary>/);
    assert.match(html, /<th scope="col">one boundary per dispute<\/th>/);
  }
});

test("chart: exactNumber adds separators and never rounds", () => {
  for (const [n, s] of [[1000, "1,000"], [999, "999"], [-1234567, "-1,234,567"], [1234.56789, "1,234.56789"], [0.005, "0.005"], [1e21, "1e+21"]] as const) {
    assert.equal(exactNumber(n), s);
  }
});

test("chart: bars start at zero and keep their proportions", () => {
  const bars = (values: number[]) => {
    const html = render(h(MeasuredChart, { title: "T", unit: "ms", source: "s", categories: values.map((_, i) => `c${i}`), series: [{ name: "p99", values }] }));
    return [...html.matchAll(/<rect class="mc-bar[^>]*?x="([\d.]+)%"[^>]*?width="([\d.]+)%"/g)].map((m) => [Number(m[1]), Number(m[2])]);
  };
  const close = bars([980, 990, 1000]);
  assert.ok(close.every(([x]) => x === 0), "values that sit close together still start at zero");
  assert.ok(Math.abs(close[0][1] / close[2][1] - 0.98) < 1e-9);
  assert.deepEqual(bars([42]), [[0, 100]], "a single value works");
  assert.deepEqual(bars([0, 0]), [], "zero draws no bar");
  const mixed = bars([-50, 50]);
  assert.deepEqual(mixed, [[0, 50], [50, 50]], "a negative bar ends at the zero line");
});

test("chart: names, threshold, source and units are all in the text", () => {
  const long = "Rebuild from a snapshot taken every 10 events, then apply the 3 events after it";
  const html = render(
    h(MeasuredChart, {
      title: "Load time", unit: "ms at p99", better: "lower", source: "go test -bench, 10 runs",
      categories: [long], series: [{ name: "before", values: [3] }, { name: "after", values: [1] }],
      threshold: { value: 2.5, label: "SLO" }, caption: "What to notice",
    }),
  );
  const t = text(html);
  for (const s of [long, "before", "after", "SLO: 2.5", "ms at p99, lower is better", "How it was measured: go test -bench, 10 runs", "What to notice"]) {
    assert.ok(t.includes(s), s);
  }
  assert.match(html, /class="mc-limit"/);
});

test("chart: a log axis says so, spaces decades evenly, and admits what it can't draw", () => {
  const props = { kind: "line" as const, title: "T", unit: "ms", source: "s", x: [1, 10, 100], xLabel: "Writers", series: [{ name: "a", values: [1, 100, 10000] }] };
  assert.doesNotMatch(render(h(MeasuredChart, props)), /log scale/);
  const html = render(h(MeasuredChart, { ...props, log: "both" }));
  assert.match(text(html), /ms \(log scale: each gridline is 10 times the one below\)/);
  assert.match(text(html), /Writers \(log scale\)/);
  const points = [...html.matchAll(/<path class="mc-path" d="([^"]+)"/g)][0][1].match(/[\d.]+/g)!.map(Number);
  const [x0, y0, x1, y1, x2, y2] = points;
  assert.ok(Math.abs(x1 - x0 - (x2 - x1)) < 1e-6 && Math.abs(y0 - y1 - (y1 - y2)) < 1e-6, "equal ratios, equal distances");
  const zero = render(h(MeasuredChart, { ...props, log: "y", series: [{ name: "a", values: [0, 5, 50] }] }));
  assert.match(text(zero), /One value is 0 or below and can't be drawn on a log scale/);
  assert.deepEqual(given(zero), ["0", "5", "50"], "the table still has it");
});

test("chart: every line has its own marker and a legend entry", () => {
  const series = ["a", "b", "c", "d"].map((name, i) => ({ name, values: [i + 1, i + 2] }));
  const html = render(h(MeasuredChart, { kind: "line", title: "T", unit: "ms", source: "s", x: ["old", "new"], series }));
  const legend = html.slice(html.indexOf("mc-legend"), html.indexOf("mc-axis-y"));
  const shapes = [...legend.matchAll(/<g class="mc-dot"[^>]*>(.*?)<\/g>/g)].map((m) => m[1]);
  assert.equal(shapes.length, 4);
  assert.equal(new Set(shapes).size, 4);
  assert.equal(render(h(MeasuredChart, { kind: "line", title: "T", unit: "ms", source: "s", x: [5], series: [{ name: "a", values: [7] }] })).includes("NaN"), false);
});

test("chart: pointing at a mark shows that mark, even where marks sit close together", () => {
  const html = render(h(MeasuredChart, { kind: "line", title: "T", unit: "ms", source: "s", x: [1000, 0, 10, 500], series: [{ name: "a", values: [4, 1, 2, 3] }] }));
  const columns = [...html.matchAll(/class="mc-hit[^"]*" style="left:([\d.]+)%;width:([\d.]+)%;--at:([\d.]+)/g)]
    .map((m) => m.slice(1).map(Number))
    .sort((a, b) => a[0] - b[0]);
  assert.equal(columns.length, 4);
  let end = 0;
  for (const [left, width, at] of columns) {
    assert.ok(Math.abs(left - end) < 1e-6, "columns meet and never overlap");
    end = left + width;
    assert.ok(at > left && at < end, "each column holds its own mark");
  }
  assert.ok(Math.abs(end - 100) < 1e-6, "and none leaves the plot");
});

test("chart: mistakes an author can make in MDX stop the build", () => {
  const ok = { title: "T", unit: "ms", source: "s", categories: ["a"], series: [{ name: "p", values: [1] }] };
  const bad = (props: object) => () => render(h(MeasuredChart, { ...ok, ...props } as Chart.MeasuredChartProps));
  assert.throws(bad({ source: "" }), /needs a source line/);
  assert.throws(bad({ source: undefined }), /needs a source line/);
  assert.throws(bad({ series: [{ name: "p", values: [1, 2] }] }), /2 values for 1 positions/);
  assert.throws(bad({ series: [{ name: "p", values: ["12ms"] }] }), /isn't a number/);
  assert.throws(bad({ log: "y" }), /bars start at 0/);
  assert.throws(bad({ series: Array.from({ length: 5 }, (_, i) => ({ name: `${i}`, values: [1] })) }), /at most 4/);
  assert.throws(bad({ categories: [], series: [{ name: "p", values: [] }] }), /no categories/);
});
