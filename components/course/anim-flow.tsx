"use client";

import type { ReactNode } from "react";
import { AnimShell, useStepper } from "./anim";

/* ──────────────────────────────────────────────
   Campaign additions: mechanism animations for
   concepts the course previously explained only
   in prose — SSRF, CORS, cache poisoning, request
   smuggling, OAuth redirect tampering, IDOR/BOLA,
   and closures. They reuse AnimShell/useStepper so
   controls, beats and reduced-motion behaviour are
   identical to every other mechanism visual.

   Everything drawn here is the actual mechanism:
   a request's wire bytes, the two HTTP parsers,
   the cache key, the browser's CORS decision, the
   resolver result, or the captured variable cell.
   ────────────────────────────────────────────── */

type Beat = "problem" | "solution" | "neutral";
type Tone = "ok" | "bad" | "warn" | "idle" | "on";

type FxNode = { id: string; label: string; sub?: string; state?: Tone };

function stateClass(s: Tone = "idle") {
  return `fx-node fx-${s}`;
}

function NodeRow({ nodes }: { nodes: FxNode[] }) {
  return (
    <div className="fx-row">
      {nodes.map((n, i) => (
        <div className="fx-slot" key={n.id}>
          <div className={stateClass(n.state)}>
            <span className="fx-node-label">{n.label}</span>
            {n.sub && <span className="fx-node-sub">{n.sub}</span>}
          </div>
          {i < nodes.length - 1 && <span className="fx-arrow" aria-hidden="true">→</span>}
        </div>
      ))}
    </div>
  );
}

function Verdict({ tone, children }: { tone: Exclude<Tone, "on" | "idle">; children: ReactNode }) {
  return <div className={`fx-verdict fx-${tone}`}>{children}</div>;
}

/* ════════════════════════════════════════════
   SsrfAnim — the URL the user typed, the name
   the resolver looked up, the address the socket
   actually reached. The exploit lives in the gap
   between those three things.
   ════════════════════════════════════════════ */
export type SsrfFrame = {
  note: string;
  beat?: Beat;
  url: string;
  active: "client" | "fetcher" | "resolver" | "dest";
  ip?: string;
  verdict: string;
  tone: "ok" | "bad" | "warn";
  creds?: boolean;
  bypass?: string;
};

export function SsrfAnim({
  title = "SSRF: a URL is a destination, not a string",
  frames,
  caption,
}: {
  title?: string;
  frames: SsrfFrame[];
  caption?: string;
}) {
  const st = useStepper(frames.length, 2300);
  const f = frames[st.cur] ?? frames[0];
  const node = (id: SsrfFrame["active"], base: Omit<FxNode, "state">, hot: Tone, rest: Tone = "idle"): FxNode => ({
    ...base,
    state: f.active === id ? hot : rest,
  });
  return (
    <AnimShell
      title={title}
      kicker="ssrf · destination"
      note={f.note}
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
      <div className="fx-board" key={st.cur}>
        <div className="fx-url">
          <span className="fx-k">GET</span>
          <code>{f.url}</code>
        </div>
        <NodeRow
          nodes={[
            node("client", { id: "client", label: "attacker", sub: "controls the URL" }, "on"),
            node("fetcher", { id: "fetcher", label: "your server", sub: "fetches it server-side" }, f.tone === "bad" ? "bad" : "on"),
            node("resolver", { id: "resolver", label: "resolver", sub: f.ip ? `name → ${f.ip}` : "name → address" }, "on"),
            node(
              "dest",
              { id: "dest", label: "destination", sub: f.creds ? "cloud metadata service" : "public or internal" },
              f.tone === "bad" ? "bad" : "ok",
              f.tone === "bad" ? "idle" : "idle",
            ),
          ]}
        />
        {f.bypass && (
          <div className="fx-note">
            bypass attempt: <code>{f.bypass}</code>
          </div>
        )}
        <Verdict tone={f.tone}>{f.verdict}</Verdict>
        {f.creds && (
          <div className="fx-creds">
            <span className="fx-creds-h">IMDS response · IAM role credentials</span>
            <code>AccessKeyId: ASIA…</code>
            <code>SecretAccessKey: wJalr…</code>
            <code>Token: FLAG&#123;ssrf_imds_v1_stolen_iam_creds&#125;</code>
          </div>
        )}
      </div>
    </AnimShell>
  );
}

/* ════════════════════════════════════════════
   CorsAnim — a cross-origin fetch is not one
   request. It is a request, a set of response
   headers, and a decision the BROWSER makes about
   whether to hand the body to the page's script.
   ════════════════════════════════════════════ */
export type CorsFrame = {
  note: string;
  beat?: Beat;
  origin: string;
  status: number;
  acao?: string;
  acac?: string;
  vary?: string;
  browser: "reads" | "blocks";
  secret?: boolean;
  actor?: "attacker" | "trusted";
};

export function CorsAnim({
  title = "CORS: the browser decides who may read",
  frames,
  caption,
}: {
  title?: string;
  frames: CorsFrame[];
  caption?: string;
}) {
  const st = useStepper(frames.length, 2300);
  const f = frames[st.cur] ?? frames[0];
  const actor = f.actor ?? "attacker";
  return (
    <AnimShell
      title={title}
      kicker="cors · browser gate"
      note={f.note}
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
      <div className="fx-board" key={st.cur}>
        <NodeRow
          nodes={[
            { id: "page", label: actor === "attacker" ? "attacker page" : "bank's own app", sub: "JavaScript", state: "on" },
            { id: "bank", label: "bank API", sub: "reads Origin", state: f.status >= 400 ? "warn" : "on" },
            { id: "browser", label: "victim browser", sub: "enforces CORS", state: f.browser === "reads" ? "bad" : "ok" },
          ]}
        />
        <div className="fx-two">
          <div className="fx-card">
            <span className="fx-card-h">request</span>
            <div className="fx-line">GET /api/account</div>
            <div className="fx-line">Origin: <code>{f.origin}</code></div>
            <div className="fx-line">Cookie: session=victim</div>
          </div>
          <div className="fx-card">
            <span className="fx-card-h">response · {f.status}</span>
            <div className="fx-line">Access-Control-Allow-Origin: <code>{f.acao ?? "(absent)"}</code></div>
            <div className="fx-line">Access-Control-Allow-Credentials: <code>{f.acac ?? "(absent)"}</code></div>
            <div className="fx-line">Vary: <code>{f.vary ?? "(absent)"}</code></div>
          </div>
        </div>
        <div className={`fx-gate fx-${f.browser === "reads" ? "bad" : "ok"}`}>
          <span className="fx-gate-h">browser verdict</span>
          {f.browser === "reads"
            ? "ACAO matches this exact origin and credentials are allowed → page JavaScript may read the body."
            : "No matching ACAO (or credentials denied) → the browser blocks page JavaScript from reading the body."}
        </div>
        {f.secret && (
          <div className="fx-secret">
            attacker reads: <code>api_secret_key = FLAG&#123;cors_credentialed_data_theft&#125;</code>
          </div>
        )}
      </div>
    </AnimShell>
  );
}

/* ════════════════════════════════════════════
   CachePoisonAnim — a cache stores a response
   under a KEY. Any request input that changes the
   body but is not part of that key is unkeyed, and
   an attacker can make the shared copy poisonous
   for everyone else.
   ════════════════════════════════════════════ */
export type CachePoisonFrame = {
  note: string;
  beat?: Beat;
  actor: "attacker" | "victim";
  header?: string;
  value?: string;
  cache: "empty" | "miss" | "hit";
  body: "clean" | "poisoned";
  served?: "attacker" | "victim" | "none";
  vary?: string;
};

export function CachePoisonAnim({
  title = "Cache poisoning: the header that is not in the key",
  frames,
  caption,
}: {
  title?: string;
  frames: CachePoisonFrame[];
  caption?: string;
}) {
  const st = useStepper(frames.length, 2400);
  const f = frames[st.cur] ?? frames[0];
  const key = "GET meridian.bank /static/config.js";
  return (
    <AnimShell
      title={title}
      kicker="cache · key vs body"
      note={f.note}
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
      <div className="fx-board" key={st.cur}>
        <NodeRow
          nodes={[
            { id: "who", label: f.actor === "attacker" ? "attacker" : "victim", sub: f.actor === "attacker" ? "sends the header" : "ordinary request", state: "on" },
            { id: "edge", label: "edge cache", sub: `key: ${key}`, state: f.cache === "hit" ? "warn" : "on" },
            { id: "origin", label: "origin", sub: "builds config.js", state: f.cache === "miss" ? "on" : "idle" },
          ]}
        />
        <div className="fx-two">
          <div className="fx-card">
            <span className="fx-card-h">cache slot</span>
            <div className="fx-line"><code>{key}</code></div>
            <div className="fx-line">unkeyed input: <code>{f.header ? `${f.header}: ${f.value ?? ""}` : "(none)"}</code></div>
            <div className="fx-line">Vary: <code>{f.vary ?? "(absent)"}</code></div>
            <span className={`fx-badge fx-${f.cache === "hit" ? "bad" : f.cache === "miss" ? "warn" : "idle"}`}>{f.cache.toUpperCase()}</span>
          </div>
          <div className="fx-card">
            <span className="fx-card-h">stored body</span>
            <pre className="fx-pre">{f.body === "poisoned"
              ? 'window.APP_CONFIG = {\n  cdnHost: "https://evil-cdn.attacker.com"\n}'
              : 'window.APP_CONFIG = {\n  cdnHost: "https://meridian.bank"\n}'}</pre>
          </div>
        </div>
        <Verdict tone={f.body === "poisoned" ? "bad" : "ok"}>
          {f.served === "victim"
            ? "VICTIM: the shared cache now serves the attacker's script to every visitor."
            : f.served === "attacker"
            ? "ATTACKER: the first request stored the poisoned body under the shared key."
            : "No victim has received this response yet."}
        </Verdict>
      </div>
    </AnimShell>
  );
}

/* ════════════════════════════════════════════
   SmuggleAnim — two HTTP parsers reading one
   socket. When they disagree about where request
   one ends, the leftover bytes become the start of
   request two.
   ════════════════════════════════════════════ */
export type SmuggleWire = { text: string; tone?: "head" | "body" | "left" | "victim" };
export type SmuggleFrame = {
  note: string;
  beat?: Beat;
  segments: SmuggleWire[];
  front: { note: string; state: "ok" | "bad" | "warn" };
  back: { note: string; state: "ok" | "bad" | "warn" };
  leftover?: string;
  victim?: string;
  verdict: string;
  tone: "ok" | "bad" | "warn";
};

export function SmuggleAnim({
  title = "Request smuggling: one socket, two parsers",
  frames,
  caption,
}: {
  title?: string;
  frames: SmuggleFrame[];
  caption?: string;
}) {
  const st = useStepper(frames.length, 2500);
  const f = frames[st.cur] ?? frames[0];
  return (
    <AnimShell
      title={title}
      kicker="http/1.1 · desync"
      note={f.note}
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
      <div className="fx-board" key={st.cur}>
        <div className="fx-tape">
          {f.segments.map((s, i) => (
            <span className={`fx-seg fx-seg-${s.tone ?? "head"}`} key={i}>{s.text}</span>
          ))}
        </div>
        <div className="fx-parsers">
          <div className={`fx-parser fx-${f.front.state}`}>
            <span className="fx-parser-h">front-end parser</span>
            {f.front.note}
          </div>
          <div className={`fx-parser fx-${f.back.state}`}>
            <span className="fx-parser-h">back-end parser</span>
            {f.back.note}
          </div>
        </div>
        {f.leftover && (
          <div className="fx-leftover">
            <span className="fx-card-h">left in the socket</span>
            <code>{f.leftover}</code>
          </div>
        )}
        {f.victim && (
          <div className="fx-victim">
            <span className="fx-card-h">next request on the shared connection</span>
            <code>{f.victim}</code>
          </div>
        )}
        <Verdict tone={f.tone}>{f.verdict}</Verdict>
      </div>
    </AnimShell>
  );
}

/* ════════════════════════════════════════════
   OAuthRedirectAnim — the authorization code is
   delivered to whoever owns redirect_uri. A prefix
   check hands it to the attacker.
   ════════════════════════════════════════════ */
export type OAuthFrame = {
  note: string;
  beat?: Beat;
  redirectURI: string;
  check: "prefix" | "exact";
  accepted: boolean;
  codeTo: "app" | "attacker" | "none";
  state?: "none" | "per-session" | "mismatch";
  verdict: string;
  tone: "ok" | "bad" | "warn";
};

export function OAuthRedirectAnim({
  title = "OAuth redirect_uri: an identifier, not a prefix match",
  frames,
  caption,
}: {
  title?: string;
  frames: OAuthFrame[];
  caption?: string;
}) {
  const st = useStepper(frames.length, 2500);
  const f = frames[st.cur] ?? frames[0];
  const destLabel = f.codeTo === "attacker" ? "attacker server" : f.codeTo === "app" ? "registered app" : "no redirect";
  return (
    <AnimShell
      title={title}
      kicker="oauth 2.1 · redirect"
      note={f.note}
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
      <div className="fx-board" key={st.cur}>
        <div className="fx-url">
          <span className="fx-k">GET</span>
          <code>/authorize?client_id=meridian&amp;redirect_uri={f.redirectURI}</code>
        </div>
        <NodeRow
          nodes={[
            { id: "victim", label: "victim browser", sub: "has a live session", state: "on" },
            { id: "authz", label: "authorization server", sub: "checks redirect_uri", state: f.accepted ? "warn" : "ok" },
            { id: "dest", label: destLabel, sub: f.codeTo === "attacker" ? "receives the code" : "owns the URI", state: f.codeTo === "attacker" ? "bad" : f.codeTo === "app" ? "ok" : "idle" },
          ]}
        />
        <div className="fx-two">
          <div className="fx-card">
            <span className="fx-card-h">validation</span>
            <div className="fx-line"><code>{f.check === "prefix" ? "strings.HasPrefix(redirectURI, registeredOrigin)" : "redirectURI == registeredURI"}</code></div>
            <span className={`fx-badge fx-${f.accepted ? "warn" : "ok"}`}>{f.accepted ? "ACCEPTED" : "400 REJECTED"}</span>
          </div>
          <div className="fx-card">
            <span className="fx-card-h">state (CSRF)</span>
            <div className="fx-line">{f.state === "per-session" ? <code>per-session CSPRNG, compared with ==</code> : f.state === "mismatch" ? <code>missing / foreign state → abort</code> : <code>none</code>}</div>
          </div>
        </div>
        {f.codeTo !== "none" && (
          <div className={`fx-code fx-${f.codeTo}`}>
            <span className="fx-card-h">authorization code</span>
            <code>code=authcode_alice_99182 → {f.codeTo === "attacker" ? "attacker" : "the real app"}</code>
          </div>
        )}
        <Verdict tone={f.tone}>{f.verdict}</Verdict>
      </div>
    </AnimShell>
  );
}

/* ════════════════════════════════════════════
   IdorScopeAnim — authorization is a predicate
   over the ROW, evaluated by the query, not a
   check the handler can forget.
   ════════════════════════════════════════════ */
export type IdorRow = {
  id: string;
  tenant: string;
  owner: string;
  memo: string;
  state: "own" | "foreign" | "returned" | "denied";
};

export type IdorFrame = {
  note: string;
  beat?: Beat;
  caller: string;
  query: string;
  rows: IdorRow[];
  result: "leak" | "scoped" | "denied";
};

export function IdorScopeAnim({
  title = "IDOR/BOLA: name the caller in the lookup",
  frames,
  caption,
}: {
  title?: string;
  frames: IdorFrame[];
  caption?: string;
}) {
  const st = useStepper(frames.length, 2500);
  const f = frames[st.cur] ?? frames[0];
  return (
    <AnimShell
      title={title}
      kicker="access control · row scope"
      note={f.note}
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
      <div className="fx-board" key={st.cur}>
        <div className="fx-caller">
          <span className="fx-card-h">authenticated caller</span>
          <code>{f.caller}</code>
        </div>
        <pre className="fx-query">{f.query}</pre>
        <table className="fx-table">
          <thead>
            <tr><th>id</th><th>tenant</th><th>owner</th><th>memo</th><th>query result</th></tr>
          </thead>
          <tbody>
            {f.rows.map((r) => (
              <tr key={r.id} className={`fx-row-${r.state}`}>
                <td>{r.id}</td>
                <td>{r.tenant}</td>
                <td>{r.owner}</td>
                <td>{r.memo}</td>
                <td>{r.state === "returned" ? "returned to caller" : r.state === "denied" ? "404 / not yours" : r.state === "foreign" ? "foreign row" : "your row"}</td>
              </tr>
            ))}
          </tbody>
        </table>
        <Verdict tone={f.result === "leak" ? "bad" : f.result === "denied" ? "warn" : "ok"}>
          {f.result === "leak"
            ? "The query returned a row the caller does not own — the handler never named the caller."
            : f.result === "denied"
            ? "Missing row and foreign row are indistinguishable: both return the same not-found result."
            : "The query itself carries the tenant/owner predicate; foreign rows cannot be returned."}
        </Verdict>
      </div>
    </AnimShell>
  );
}

/* ════════════════════════════════════════════
   ClosureAnim — a closure captures the VARIABLE
   CELL, not a snapshot of its value. That is why
   two closures can share state, why two counter()
   calls do not, and why the pre-1.22 loop variable
   was a bug.
   ════════════════════════════════════════════ */
export type ClosureFrame = {
  note: string;
  beat?: Beat;
  call: string;
  cell: { name: string; value: string; state?: Tone };
  closures: { id: string; label: string; captures: boolean; state?: Tone }[];
  goroutines?: { id: string; label: string; sees: string; state?: Tone }[];
  verdict?: string;
  tone?: "ok" | "bad" | "warn";
};

export function ClosureAnim({
  title = "Closures: the function carries the cell",
  frames,
  caption,
}: {
  title?: string;
  frames: ClosureFrame[];
  caption?: string;
}) {
  const st = useStepper(frames.length, 2400);
  const f = frames[st.cur] ?? frames[0];
  return (
    <AnimShell
      title={title}
      kicker="closures · captured state"
      note={f.note}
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
      <div className="fx-board" key={st.cur}>
        <div className="fx-closure">
          <div className="fx-frame">
            <span className="fx-card-h">{f.call}</span>
            <div className={`fx-cell fx-${f.cell.state ?? "on"}`}>
              <span>{f.cell.name}</span>
              <b>{f.cell.value}</b>
            </div>
            <span className="fx-node-sub">a variable cell, not a copy</span>
          </div>
          <span className="fx-arrow" aria-hidden="true">→</span>
          <div className="fx-closures">
            {f.closures.map((c) => (
              <div className={`fx-closure-card ${c.captures ? "fx-captures" : ""} fx-${c.state ?? "idle"}`} key={c.id}>
                <code>{c.label}</code>
                <span>{c.captures ? "holds a pointer to the cell" : "does not capture it"}</span>
              </div>
            ))}
          </div>
        </div>
        {f.goroutines && (
          <div className="fx-goroutines">
            {f.goroutines.map((g) => (
              <div className={`fx-goroutine fx-${g.state ?? "on"}`} key={g.id}>
                <span>{g.label}</span>
                <code>sees {g.sees}</code>
              </div>
            ))}
          </div>
        )}
        {f.verdict && <Verdict tone={f.tone ?? "ok"}>{f.verdict}</Verdict>}
      </div>
    </AnimShell>
  );
}
