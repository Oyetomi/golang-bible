"use client";

import { useMemo, useRef, useState } from "react";
import { BountyServer, BOUNTY_FLAGS, findFlag, hasFlag, type BountyLabId, type Req, type Res } from "@/lib/range/bounty";
import { recordLab } from "@/lib/gamification";
import { BOUNTY_LAB_TITLES, rangeLabChapter } from "@/lib/progress-keys.mjs";
import { playFlag } from "@/lib/sound";
import { triggerConfetti } from "@/lib/confetti";

type LabDef = {
  tag: string;
  goal: string;
  hints: string[];
  starter: Req;
  hasBurst?: boolean;
  hasOriginInput?: boolean;
  customHeader?: {
    label: string;
    name: string;
    placeholder: string;
  };
  fixNote: string;
  fixCode: string;
};

const LABS: Record<BountyLabId, LabDef> = {
  race: {
    tag: "concurrency · race",
    goal: "The account holds $10. Withdrawing checks balance >= 10, then deducts after a simulated 20ms I/O delay. Fire 10 concurrent requests at once using 'Fire 10x Burst' to exploit the TOCTOU window, drive the balance negative, and capture the flag.",
    hints: [
      "A single request reduces the balance from $10 to $0. Click 'Reset lab' to restore $10.",
      "The vulnerable /v0/withdraw route reads the balance, sleeps 20ms to simulate database/payment latency, and then deducts without holding a lock.",
      "Click 'Fire 10x Burst' to send 10 requests at the exact same millisecond. Multiple requests pass the check before any deduction commits, driving the balance negative!",
    ],
    starter: {
      method: "POST",
      path: "/v0/withdraw",
      body: JSON.stringify({ amount: 10 }, null, 2),
    },
    hasBurst: true,
    fixNote: "The v1 route wraps check-and-deduct in an atomic critical section (sync.Mutex / row-level lock). Send a 10x burst again: exactly one request succeeds (200 OK) and the remaining 9 are rejected (400 Bad Request).",
    fixCode: `// Go defense: atomic critical section / DB row lock
s.mu.Lock()
defer s.mu.Unlock()

if s.balance < amount {
    return ErrInsufficientBalance
}
s.balance -= amount`,
  },
  ssrf: {
    tag: "server-side · ssrf",
    goal: "The /v0/fetch endpoint fetches arbitrary URLs without validation. Target the cloud metadata endpoint (http://127.0.0.1:8626/latest/meta-data/iam/security-credentials/production-role) to extract instance IAM credentials and capture the flag. Then deploy the guard and retry the classic bypasses — IPv6 loopback http://[::1]/ and the name http://metadata.google.internal/.",
    hints: [
      "Cloud instances expose credentials at the link-local metadata address (169.254.169.254) or on internal loopback services — the fetcher reaches them because nothing validates the destination.",
      "Send the starter request to POST /v0/fetch. Any destination that lands on the internal metadata service returns the credential document — read the 'Token' field.",
      "Targets to try against the guarded /v1/fetch: http://[::1]/, http://metadata.google.internal/, http://[::ffff:127.0.0.1]/, and http://metadata.google.internal./ — a guard that only greps for '127.0.0.1' misses every one. The real guard parses the URL and blocks by address class, not by spelling.",
    ],
    starter: {
      method: "POST",
      path: "/v0/fetch",
      body: JSON.stringify(
        { url: "http://127.0.0.1:8626/latest/meta-data/iam/security-credentials/production-role" },
        null,
        2
      ),
    },
    hasBurst: false,
    fixNote: "The v1 guard parses the URL, allows only http/https, normalizes the hostname (lowercase, trailing dot stripped), classifies IP literals — bracketed IPv6 and IPv4-mapped forms included — against loopback/link-local/private/ULA ranges, denies metadata.google.internal by name, and never follows redirects. Sim limitation: the sim resolves no DNS, so rebinding tricks (a public name that re-resolves to 169.254.169.254) and redirect chains are not modeled — a real guard must resolve and pin the destination address.",
    fixCode: `// Go defense: parse, allow http/https, then classify the destination.
u, err := url.Parse(targetURL)
if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
    return ErrForbiddenTarget
}
host := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
if host == "metadata.google.internal" {
    return ErrForbiddenTarget // cloud metadata name denied by name
}
ips, err := net.DefaultResolver.LookupIP(ctx, "ip", host)
for _, ip := range ips {
    if ip.IsLoopback() || ip.IsLinkLocalUnicast() ||
        ip.IsPrivate() || isULA(ip) { // ::1, fe80::/10, fc00::/7
        return ErrForbiddenTarget
    }
}
// pin the dial to the checked IP; never follow redirects (rebinding-safe)`,
  },
  cors: {
    tag: "web platform · cors",
    goal: "Alice Sterling is logged into Meridian Bank with session cookie session_token=sess_victim_99182. Send a cross-origin request from an untrusted origin (Origin: https://attacker.evil) to trigger the leaky reflected CORS header, read Alice's authenticated response, and extract her API secret key.",
    hints: [
      "The server inspects the 'Origin' request header and computes its Access-Control response headers.",
      "In Vulnerable mode (/v0/api/account), the server reflects ANY supplied Origin and enables Access-Control-Allow-Credentials: true.",
      "Send the request with Origin: https://attacker.evil. Observe the response headers granting cross-origin read permissions and read the api_secret_key flag!",
      "Deploy the fix (/v1/api/account) and test again: the exact allowlist blocks attacker.evil with 403 Forbidden and strips CORS headers.",
    ],
    starter: {
      method: "GET",
      path: "/v0/api/account",
      origin: "https://attacker.evil",
      body: "",
    },
    hasOriginInput: true,
    hasBurst: false,
    fixNote: "The v1 route verifies incoming Origin headers against an immutable allowlist (https://meridian.bank, https://app.meridian.bank). Untrusted origins are denied cross-origin access and Vary: Origin is attached to protect downstream caches.",
    fixCode: `// Go defense: exact-match allowlist & Vary: Origin
w.Header().Set("Vary", "Origin")
if s.IsTrustedOrigin(origin) {
    w.Header().Set("Access-Control-Allow-Origin", origin)
    w.Header().Set("Access-Control-Allow-Credentials", "true")
} else {
    http.Error(w, "Forbidden by CORS policy", http.StatusForbidden)
    return
}`,
  },
  poison: {
    tag: "caching · poisoning",
    goal: "The static endpoint /v0/static/config.js serves JavaScript cached by edge proxies for 300 seconds. Inject an unkeyed 'X-Forwarded-Host: evil-cdn.attacker.com' header to poison the cache MISS. Then send a benign request to observe the cache HIT serving your malicious CDN domain to victims, capturing the flag.",
    hints: [
      "Unkeyed inputs are HTTP request headers used to generate dynamic responses that the cache does NOT factor into its cache key.",
      "Send a GET request to /v0/static/config.js with X-Forwarded-Host: evil-cdn.attacker.com. The edge records a cache MISS and stores the generated script containing the malicious CDN host.",
      "Send the request again (or remove the forwarded host) to witness a cache HIT delivering the poisoned asset with the flag!",
      "Switch to /v1/static/config.js: observe how adding 'Vary: X-Forwarded-Host' and enforcing an origin allowlist prevents unkeyed injection.",
    ],
    starter: {
      method: "GET",
      path: "/v0/static/config.js",
      headers: { "X-Forwarded-Host": "evil-cdn.attacker.com" },
      body: "",
    },
    customHeader: {
      label: "Unkeyed Request Header",
      name: "X-Forwarded-Host",
      placeholder: "evil-cdn.attacker.com",
    },
    hasBurst: false,
    fixNote: "The v1 route verifies X-Forwarded-Host against an allowlist and attaches 'Vary: X-Forwarded-Host', forcing downstream caches to key on forwarded host headers or discard untrusted values.",
    fixCode: `// Go defense: host allowlist & Vary header
w.Header().Set("Vary", "X-Forwarded-Host")
w.Header().Set("Cache-Control", "public, max-age=300")

host := r.Header.Get("X-Forwarded-Host")
if !isTrustedHost(host) {
    host = "meridian.bank"
}`,
  },
  smuggle: {
    tag: "http/1.1 · desync",
    goal: "The /v0/smuggle endpoint simulates a permissive reverse proxy forwarding requests to a backend. Supply conflicting framing headers (Content-Length and Transfer-Encoding: chunked) to exploit parser disagreement, desynchronize socket streams, and capture the flag. Then deploy the fix and watch it reject the same bytes at the raw-byte layer.",
    hints: [
      "HTTP/1.1 gives two ways to declare a body's length — Content-Length (a byte count) and Transfer-Encoding: chunked (length-prefixed chunks). Send both, contradictorily, and the front-end and back end can disagree.",
      "In a CL.TE attack, the front-end proxy reads Content-Length while the back-end reads Transfer-Encoding: chunked — the attacker's leftover bytes get glued to the NEXT request on the shared connection.",
      "Send a POST to /v0/smuggle with both framing headers (the starter carries Content-Length: 1 plus Transfer-Encoding: chunked) to trigger the desync.",
      "Switch to /v1/smuggle: the only fix that can SEE the conflict is a strict raw-byte/front-end check, because measured Go behavior is NOT what a grep of RFC tags suggests — when CL+TE reach a Go server, net/http follows TE-over-CL, deletes Content-Length, and sets r.ContentLength = -1. A handler cannot detect the conflict after parsing; Go 400s only DUPLICATE Content-Length (and 501s unknown Transfer-Encoding).",
    ],
    starter: {
      method: "POST",
      path: "/v0/smuggle",
      headers: { "Transfer-Encoding": "chunked", "Content-Length": "1" },
      body: "0",
    },
    customHeader: {
      label: "Transfer Header (Conflicting Framing)",
      name: "Transfer-Encoding",
      placeholder: "chunked",
    },
    hasBurst: false,
    fixNote: "Measured on the course's Go sandbox: when Content-Length and Transfer-Encoding: chunked are both present, net/http does NOT return 400 — it follows RFC 9112 (TE-over-CL), deletes the Content-Length header from r.Header, and sets r.ContentLength = -1. (Go 400s duplicate Content-Length and 501s an unknown Transfer-Encoding — different cases.) So the v1 fix lives at the raw-byte layer: the strict front-end inspects the wire request and rejects CL+TE before net/http parses it.",
    fixCode: `// Fix at the FRONT-END / raw-byte layer — before net/http parses.
// Measured: when CL+TE reach a Go handler, net/http has already followed
// TE-over-CL — it DELETES Content-Length and sets r.ContentLength = -1, so
// the handler cannot see the conflict. Reject ambiguity on the raw wire:
if hasRawHeader(raw, "Content-Length") &&
    strings.Contains(strings.ToLower(rawHeader(raw, "Transfer-Encoding")), "chunked") {
    rejectRaw(raw, 400, "ambiguous framing: Content-Length + Transfer-Encoding")
    // the request is never forwarded to the Go back end
}`,
  },
  oauth: {
    tag: "authz · oauth2",
    goal: "The authorization server /v0/authorize uses loose prefix validation on redirect_uri. Submit a tampered redirect_uri pointing to https://app.meridian.bank.evil-attacker.com/oauth/callback to exfiltrate Alice Sterling's authorization code to your attacker server and capture the flag.",
    hints: [
      "The client_id 'meridian-mobile-app' has registered redirect_uri 'https://app.meridian.bank/oauth/callback'.",
      "Vulnerable v0 checks strings.HasPrefix(redirectURI, 'https://app.meridian.bank'), allowing subdomains or attacker suffixes like .evil-attacker.com.",
      "Send a GET request to /v0/authorize?client_id=meridian-mobile-app&response_type=code&redirect_uri=https://app.meridian.bank.evil-attacker.com/oauth/callback.",
      "Inspect the response: the authorization code is redirected to your domain with the flag!",
      "Deploy the defense (/v1): the exact-match allowlist rejects the tampered URI with 400 Bad Request — and on a legitimate flow the per-session `state` is a fresh CSPRNG value (not the hardcoded 'nonce_alice_772189' v0 uses) compared by equality against the value stored before the flow.",
    ],
    starter: {
      method: "GET",
      path: "/v0/authorize?client_id=meridian-mobile-app&response_type=code&redirect_uri=https://app.meridian.bank.evil-attacker.com/oauth/callback&state=sec_alice_7721",
      body: "",
    },
    hasBurst: false,
    fixNote: "OAuth 2.1 mandates exact, character-for-character string matching for redirect_uri against the client's pre-registered allowlist — it is an identifier, compared with `==`. Constant-time comparison (subtle.ConstantTimeCompare) is a tool for SECRETS (tokens, MACs), not identifiers: it buys nothing here and hides that a full equality check is required. The per-session `state` is generated with a CSPRNG and compared by equality against the stored value (missing/foreign state aborts the flow).",
    fixCode: `// Go defense 1 — redirect_uri is an IDENTIFIER: compare with exact equality.
// (Constant-time comparison is for secrets like MACs/tokens — not this.)
if redirectURI != client.RegisteredRedirectURI {
    http.Error(w, "invalid_request: redirect_uri mismatch", http.StatusBadRequest)
    return
}

// Go defense 2 — per-session state via crypto/rand, compared by equality:
state := randomState() // crypto/rand, generated for THIS session, stored client-side
// ...on redirect back:
if returnedState != storedState { // never HasPrefix / Contains
    return errors.New("state mismatch — possible CSRF or redirect tampering")
}`,
  },
  clickjacking: {
    tag: "security headers · clickjacking",
    goal: "The wire transfer portal /v0/portal holds Alice's payment buttons but emits neither X-Frame-Options nor CSP frame-ancestors. The exploit is embedding, not visiting: send the request with Sec-Fetch-Dest: iframe — the framing signal a real browser sets on an iframe subresource load and page JavaScript cannot forge — to simulate the victim's browser rendering the portal inside the attacker's page, and capture the flag.",
    hints: [
      "Clickjacking exploits pages that allow transparent embedding in cross-origin iframes — a plain top-level visit is not the attack.",
      "Vulnerable v0 omits X-Frame-Options and Content-Security-Policy: frame-ancestors, so nothing instructs the browser to refuse the frame.",
      "Set the framing-header input (Sec-Fetch-Dest) to iframe and resend GET /v0/portal — that is the context a browser attaches to an iframe load.",
      "The flag is delivered only for a framed request against a frameable page. A direct navigation (no framing signal) returns the portal without it, even though v0 is vulnerable.",
      "Deploy the defense (/v1): the response gains X-Frame-Options: DENY + frame-ancestors 'none' and the simulated victim browser refuses to render the frame. Note the server still answers 200 — framing defense is enforced by the browser, not by the server sniffing client headers.",
    ],
    starter: {
      method: "GET",
      path: "/v0/portal",
      origin: "https://attacker.evil",
      body: "",
    },
    hasOriginInput: true,
    customHeader: {
      label: "Framing context (browser-set)",
      name: "Sec-Fetch-Dest",
      placeholder: "iframe",
    },
    hasBurst: false,
    fixNote: "The v1 route emits X-Frame-Options: DENY and CSP frame-ancestors 'none'. The server still returns 200 — the defense is enforced by the victim's browser, which refuses to render the page inside any frame. Enforcement is browser-side: a server cannot fix clickjacking by sniffing Sec-Fetch-*/Origin (any HTTP client can set headers), it must send the anti-framing instructions.",
    fixCode: `// Go defense: send anti-framing instructions WITH the response.
// The server never blocks anything here — the BROWSER refuses the frame.
w.Header().Set("X-Frame-Options", "DENY")
w.Header().Set("Content-Security-Policy", "frame-ancestors 'none'")`,
  },
  csp: {
    tag: "security headers · csp",
    goal: "The web application /v0/app deploys a broken CSP containing 'unsafe-inline' and completely omits HSTS and nosniff. Submit a script payload via ?inject=<script>alert(1)</script> to execute arbitrary inline JavaScript, bypass the broken policy, and capture the flag.",
    hints: [
      "A Content-Security-Policy containing 'unsafe-inline' completely nullifies XSS protection for inline scripts.",
      "Inspect the response headers on /v0/app: observe the absence of Strict-Transport-Security and X-Content-Type-Options.",
      "Send a GET request to /v0/app?inject=<script>alert(1)</script> to trigger reflected inline script execution.",
      "Deploy the defense (/v1) and test again: every response now carries a fresh random nonce in both the policy (script-src 'nonce-...') and the script tag — the browser runs an inline script only on an exact nonce match — plus Strict-Transport-Security with preload and X-Content-Type-Options: nosniff.",
    ],
    starter: {
      method: "GET",
      path: "/v0/app?inject=<script>alert(1)</script>",
      body: "",
    },
    hasBurst: false,
    fixNote: "The v1 route generates a fresh CSPRNG nonce per response, enforcing script-src 'nonce-...' (no unsafe-inline); the browser executes an inline script only when its nonce attribute equals a nonce in the policy. It also sets Strict-Transport-Security: max-age=31536000; includeSubDomains; preload and X-Content-Type-Options: nosniff.",
    fixCode: `// Go defense: CSP nonce + HSTS preload + nosniff
nonce := generateCryptoNonce()
w.Header().Set("Content-Security-Policy", fmt.Sprintf("default-src 'self'; script-src 'self' 'nonce-%s' https:; object-src 'none'; base-uri 'none'; frame-ancestors 'none'", nonce))
w.Header().Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains; preload")
w.Header().Set("X-Content-Type-Options", "nosniff")`,
  },
};

export function BountyLab({ lab }: { lab: BountyLabId }) {
  const def = LABS[lab];
  const title = BOUNTY_LAB_TITLES[lab];
  const server = useRef<BountyServer | null>(null);
  if (!server.current) server.current = new BountyServer();

  const [, bump] = useState(0);
  const [req, setReq] = useState<Req>(def.starter);
  const [history, setHistory] = useState<{ req: Req; res: Res; badge?: string }[]>([]);
  const [sel, setSel] = useState<number | null>(null);
  const [hints, setHints] = useState(0);
  const [flag, setFlag] = useState("");
  const [msg, setMsg] = useState<{ ok: boolean; text: string } | null>(null);
  const [solved, setSolved] = useState(false);
  const [fixed, setFixed] = useState(false);
  const [bursting, setBursting] = useState(false);
  const [showTerminal, setShowTerminal] = useState(false);

  const s = server.current;

  const send = async (r = req) => {
    const res = await s.handle(r);
    const badge = hasFlag(res.body)
      ? "FLAG"
      : res.status < 300
      ? "OK"
      : "REJECTED";
    setHistory((h) => [{ req: { ...r }, res, badge }, ...h].slice(0, 40));
    setSel(0);
    bump((n) => n + 1);
  };

  const burst = async (count = 10) => {
    setBursting(true);
    try {
      const results = await s.handleBurst(req, count);
      let exploitIdx = -1;
      const newItems = results.map((res, i) => {
        let badge = `${res.ms}ms`;
        try {
          const parsed = JSON.parse(res.body);
          if (parsed.remaining_balance !== undefined) {
            badge = `$${parsed.remaining_balance}`;
          }
        } catch {}
        if (hasFlag(res.body)) {
          badge = "FLAG";
          if (exploitIdx === -1) exploitIdx = i;
        }
        return { req: { ...req }, res, badge };
      });

      setHistory((h) => [...newItems, ...h].slice(0, 50));
      // Auto-select the exploit response so the learner immediately sees the flag and negative balance
      setSel(exploitIdx >= 0 ? exploitIdx : 0);
      bump((n) => n + 1);
    } finally {
      setBursting(false);
    }
  };

  const win = () => {
    if (solved) return;
    setSolved(true);
    recordLab(rangeLabChapter(title), BOUNTY_FLAGS[lab]);
    playFlag();
    triggerConfetti();
  };

  const submit = () => {
    if (flag.trim() === BOUNTY_FLAGS[lab]) {
      setMsg({
        ok: true,
        text: "Flag accepted! Now toggle 'Deploy the fix' below to watch the attack get blocked.",
      });
      win();
    } else {
      setMsg({ ok: false, text: "Incorrect flag. Inspect the response payload or try a concurrent burst." });
    }
  };

  const deploy = () => {
    s.fixed = !fixed;
    setFixed(!fixed);
    const newPath = !fixed
      ? req.path.replace("/v0/", "/v1/")
      : req.path.replace("/v1/", "/v0/");
    setReq({ ...req, path: newPath });
    bump((n) => n + 1);
  };

  const reset = () => {
    s.reset();
    setHistory([]);
    setSel(null);
    setFixed(false);
    setSolved(false);
    setMsg(null);
    setReq(def.starter);
    bump((n) => n + 1);
  };

  const cur = sel !== null ? history[sel] : null;

  // Extract any flag currently visible in the active response
  const activeFlag = useMemo(() => (cur ? findFlag(cur.res.body) : null), [cur]);

  return (
    <div className="rlab">
      <div className="rl-head">
        <span className="rl-tag">{def.tag}</span>
        <span className="rl-title">{title}</span>

        {lab === "race" && (
          <span
            className={`rl-pill ${
              s.v0Balance < 0
                ? "rl-pill-bad"
                : s.v0Balance === 0
                ? "rl-pill-warn"
                : "rl-pill-good"
            }`}
          >
            Balance: ${fixed ? s.v1Balance : s.v0Balance}
            {s.v0Balance < 0 && !fixed ? " (OVERDRAWN!)" : ""}
          </span>
        )}

        {solved && <span className="rl-solved">✓ solved</span>}

        <button className="rl-reset" onClick={reset}>
          Reset lab
        </button>
      </div>

      <p className="rl-goal">{def.goal}</p>

      <div className="rl-grid">
        {/* Request column */}
        <div className="rl-col">
          <label className="rl-l">Request</label>
          <div className="rl-line">
            <select
              value={req.method}
              onChange={(e) => setReq({ ...req, method: e.target.value })}
            >
              {["POST", "GET"].map((m) => (
                <option key={m}>{m}</option>
              ))}
            </select>
            <input
              value={req.path}
              onChange={(e) => setReq({ ...req, path: e.target.value })}
              spellCheck={false}
              aria-label="path"
            />
          </div>

          {def.hasOriginInput && (
            <div style={{ marginTop: "4px" }}>
              <label className="rl-l">Client Origin Header</label>
              <div className="rl-line">
                <input
                  value={req.origin || ""}
                  onChange={(e) => setReq({ ...req, origin: e.target.value })}
                  spellCheck={false}
                  placeholder="https://attacker.evil"
                  aria-label="origin"
                />
              </div>
            </div>
          )}

          {def.customHeader && (
            <div style={{ marginTop: "4px" }}>
              <label className="rl-l">{def.customHeader.label}</label>
              <div className="rl-line">
                <input
                  value={req.headers?.[def.customHeader.name] ?? ""}
                  onChange={(e) =>
                    setReq({
                      ...req,
                      headers: {
                        ...(req.headers || {}),
                        [def.customHeader!.name]: e.target.value,
                      },
                    })
                  }
                  spellCheck={false}
                  placeholder={def.customHeader.placeholder}
                  aria-label={def.customHeader.name}
                />
              </div>
            </div>
          )}

          {req.method !== "GET" && (
            <>
              <label className="rl-l">Body</label>
              <textarea
                value={req.body}
                onChange={(e) => setReq({ ...req, body: e.target.value })}
                spellCheck={false}
                rows={4}
              />
            </>
          )}

          <div style={{ display: "flex", gap: "8px", flexWrap: "wrap", marginTop: "2px" }}>
            <button className="rl-send" onClick={() => send()}>
              Send ▸
            </button>
            {def.hasBurst && (
              <button
                className="rl-burst-btn"
                disabled={bursting}
                onClick={() => burst(10)}
              >
                {bursting ? "Firing 10x..." : "Fire 10x Burst"}
              </button>
            )}
          </div>

          <div className="rl-hist">
            {history.length === 0 && (
              <span className="rl-dim" style={{ padding: "8px 0" }}>
                Sent requests will appear here.
              </span>
            )}
            {history.map((h, i) => (
              <button
                key={i}
                className={`rl-h ${sel === i ? "on" : ""}`}
                onClick={() => {
                  setSel(i);
                  setReq(h.req);
                }}
              >
                <span>
                  <b
                    className={
                      h.res.status < 300
                        ? "ok"
                        : h.res.status < 500
                        ? "warn"
                        : "bad"
                    }
                  >
                    {h.res.status}
                  </b>{" "}
                  {h.req.method} {h.req.path}
                </span>
                <span
                  style={{
                    fontFamily: "var(--font-mono)",
                    fontSize: "0.72rem",
                    color: h.badge?.includes("FLAG")
                      ? "var(--ok)"
                      : h.badge?.includes("-")
                      ? "var(--danger)"
                      : "var(--text-dim)",
                    fontWeight: 600,
                  }}
                >
                  {h.badge || `${h.res.ms}ms`}
                </span>
              </button>
            ))}
          </div>
        </div>

        {/* Response column */}
        <div className="rl-col">
          <label className="rl-l">Response</label>
          {cur ? (
            <>
              <div className="rl-meta">
                <b
                  className={
                    cur.res.status < 300
                      ? "ok"
                      : cur.res.status < 500
                      ? "warn"
                      : "bad"
                  }
                >
                  {cur.res.status}{" "}
                  {cur.res.status === 200
                    ? "OK"
                    : cur.res.status === 400
                    ? "Bad Request"
                    : cur.res.status === 403
                    ? "Forbidden"
                    : ""}
                </b>
                <span>{cur.res.ms} ms</span>
                <span>{new Blob([cur.res.body]).size} bytes</span>
              </div>
              {cur.res.headers &&
                Object.keys(cur.res.headers).some(
                  (k) =>
                    k.startsWith("access-control") ||
                    k === "vary" ||
                    k === "x-cache" ||
                    k === "cache-control"
                ) && (
                  <div
                    style={{
                      fontFamily: "var(--font-mono)",
                      fontSize: "0.74rem",
                      background: "var(--bg)",
                      border: "1px solid var(--border)",
                      borderRadius: "6px",
                      padding: "6px 10px",
                      margin: "4px 0",
                    }}
                  >
                    {Object.entries(cur.res.headers)
                      .filter(
                        ([k]) =>
                          k.startsWith("access-control") ||
                          k === "vary" ||
                          k === "x-cache" ||
                          k === "cache-control"
                      )
                      .map(([k, v]) => (
                        <div
                          key={k}
                          style={{
                            color:
                              (k.includes("allow-origin") && v.includes("evil")) ||
                              (k === "x-cache" && v === "HIT" && hasFlag(cur.res.body))
                                ? "var(--danger)"
                                : k === "x-cache" && v === "HIT"
                                ? "var(--ok)"
                                : "var(--accent)",
                          }}
                        >
                          <strong>{k}:</strong> {v}
                        </div>
                      ))}
                  </div>
                )}
              {cur.res.note && (
                <div
                  style={{
                    fontFamily: "var(--font-sans)",
                    fontSize: "0.78rem",
                    color: "var(--ok)",
                    background: "rgba(16, 185, 129, 0.08)",
                    border: "1px solid rgba(16, 185, 129, 0.3)",
                    borderRadius: "6px",
                    padding: "6px 10px",
                    margin: "4px 0",
                  }}
                >
                  Note: {cur.res.note}
                </div>
              )}
              <pre className="rl-out">{cur.res.body}</pre>
            </>
          ) : (
            <div className="rl-dim" style={{ padding: "50px 10px", textAlign: "center" }}>
              Send a request to see the live server response.
            </div>
          )}
        </div>
      </div>

      {/* Action controls */}
      <div className="rl-actions">
        <div className="rl-flag">
          <input
            placeholder="FLAG{...}"
            value={flag}
            onChange={(e) => setFlag(e.target.value)}
            spellCheck={false}
            aria-label="flag"
          />
          <button onClick={submit}>Submit flag</button>
          {activeFlag && flag !== activeFlag && (
            <button
              className="rl-link"
              onClick={() => setFlag(activeFlag)}
              title="Copy flag from response into input"
            >
              Fill captured flag
            </button>
          )}
        </div>

        <div style={{ display: "flex", gap: "8px", alignItems: "center", marginLeft: "auto", flexWrap: "wrap" }}>
          {hints < def.hints.length && (
            <button
              className="rl-link"
              style={{ textDecoration: "none" }}
              onClick={() => setHints((h) => Math.min(def.hints.length, h + 1))}
            >
              Hint ({hints}/{def.hints.length})
            </button>
          )}
          <button
            className={fixed ? "done" : ""}
            onClick={deploy}
          >
            {fixed ? "✓ Fixed route active (/v1)" : "Deploy defense (/v1)"}
          </button>
        </div>
      </div>

      {msg && <div className={`rl-msg ${msg.ok ? "ok" : "bad"}`}>{msg.text}</div>}

      {hints > 0 && (
        <ol className="rl-hints">
          {def.hints.slice(0, hints).map((h, i) => (
            <li key={i}>{h}</li>
          ))}
        </ol>
      )}

      {fixed && (
        <div className="rl-fix">
          <strong>Defensive patch active:</strong> {def.fixNote}
          <pre>{def.fixCode}</pre>
        </div>
      )}

      <div style={{ marginTop: "12px", borderTop: "1px dashed var(--border)", paddingTop: "8px" }}>
        <button
          className="rl-link"
          style={{ fontSize: "0.76rem" }}
          onClick={() => setShowTerminal(!showTerminal)}
        >
          {showTerminal ? "▼ Hide local Go terminal instructions" : "▶ Prefer real terminal tools? (curl, Burp, Go tests)"}
        </button>

        {showTerminal && (
          <div style={{ marginTop: "6px", fontFamily: "var(--font-mono)", fontSize: "0.76rem", color: "var(--text-dim)", background: "var(--bg)", padding: "8px 12px", borderRadius: "6px" }}>
            <code>cd {lab === "cors" ? "range/appendix-ch29-cors" : lab === "poison" || lab === "smuggle" ? "range/appendix-ch32-smuggle" : lab === "oauth" ? "range/appendix-ch35-oauth" : lab === "clickjacking" || lab === "csp" ? "range/appendix-ch34-headers" : "range/appendix-ch26-bounty"}</code><br />
            <code>go run ./cmd/range          # http://127.0.0.1:{lab === "cors" ? "8629" : lab === "poison" || lab === "smuggle" ? "8632" : lab === "oauth" ? "8635" : lab === "clickjacking" || lab === "csp" ? "8634" : "8626"}</code><br />
            <code>go test -v .                # runs automated attack and defense suites</code><br />
            <code>./run.sh                    # runs end-to-end curl proof-of-concept</code>
          </div>
        )}
      </div>
    </div>
  );
}
