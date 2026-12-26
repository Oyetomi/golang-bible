/* ════════════════════════════════════════════
   In-Page Bug Bounty Server Simulator
   Mirrors range/ modules in pure TypeScript for
   zero-install, in-browser hacking.
   ════════════════════════════════════════════ */

export type Req = {
  method: string;
  path: string;
  origin?: string;
  headers?: Record<string, string>;
  body: string;
};

export type Res = {
  status: number;
  headers: Record<string, string>;
  body: string;
  ms: number;
  note?: string;
};

export const BOUNTY_FLAGS = {
  race: "FLAG{toctou_race_balance_overrun_9412}",
  ssrf: "FLAG{ssrf_imds_v1_stolen_iam_creds_8130}",
  cors: "FLAG{cors_credentialed_data_theft_8491}",
  poison: "FLAG{cache_poisoning_unkeyed_host_5914}",
  smuggle: "FLAG{smuggle_cl_te_pipeline_desync_4921}",
  oauth: "FLAG{oauth_redirect_tampering_code_theft_7109}",
  clickjacking: "FLAG{clickjacking_unframed_transfer_portal_6201}",
  csp: "FLAG{csp_unsafe_inline_script_injection_9420}",
} as const;

export type BountyLabId = keyof typeof BOUNTY_FLAGS;

/* ── Flag discovery ────────────────────────────────────────
   Every flag the sim hands out uses the repo's FLAG{snake_case}
   token shape. Detect that shape — never a bare lowercase "flag"
   substring (which misses FLAG{...} in HTML bodies and matches
   prose), so "captured" is reported consistently everywhere. */
export const FLAG_PATTERN = /FLAG\{[A-Za-z0-9_]+\}/;
export function findFlag(body: string): string | null {
  const m = body.match(FLAG_PATTERN);
  return m ? m[0] : null;
}
export function hasFlag(body: string): boolean {
  return FLAG_PATTERN.test(body);
}

/** Random per-session token from the platform CSPRNG (crypto.getRandomValues). */
function randomB64(bytes = 16): string {
  const buf = new Uint8Array(bytes);
  crypto.getRandomValues(buf);
  let bin = "";
  for (const b of buf) bin += String.fromCharCode(b);
  return btoa(bin).replace(/=+$/, "");
}

/* ── SSRF destination classification ───────────────────────
   The guard mirrors Go's net.IP checks (IsLoopback, IsLinkLocalUnicast,
   IsPrivate, ULA) at the level a browser sim can honestly model. */

/** Parse a dotted-quad IPv4 literal → [a,b,c,d] or null. */
function parseIPv4(host: string): [number, number, number, number] | null {
  const m = /^(\d{1,3})\.(\d{1,3})\.(\d{1,3})\.(\d{1,3})$/.exec(host);
  if (!m) return null;
  const parts = [Number(m[1]), Number(m[2]), Number(m[3]), Number(m[4])] as [number, number, number, number];
  return parts.some((p) => p > 255) ? null : parts;
}

/** Parse an IPv6 literal (brackets/zone optional) → eight 16-bit groups or null. */
function parseIPv6(host: string): number[] | null {
  let h = host;
  if (h.startsWith("[") && h.endsWith("]")) h = h.slice(1, -1);
  const zone = h.indexOf("%");
  if (zone !== -1) h = h.slice(0, zone); // strip zone id (fe80::1%eth0)
  if (!h.includes(":")) return null;

  // Embedded / IPv4-mapped tail: fold the dotted quad into two hextets.
  const lastColon = h.lastIndexOf(":");
  const tail = h.slice(lastColon + 1);
  if (tail.includes(".")) {
    const v4 = parseIPv4(tail);
    if (!v4) return null;
    h =
      h.slice(0, lastColon + 1) +
      ((v4[0] << 8) | v4[1]).toString(16) +
      ":" +
      ((v4[2] << 8) | v4[3]).toString(16);
  }

  const halves = h.split("::");
  if (halves.length > 2) return null;
  const side = (s: string): number[] | null => {
    if (s === "") return [];
    const out: number[] = [];
    for (const part of s.split(":")) {
      if (!/^[0-9a-f]{1,4}$/.test(part)) return null;
      out.push(parseInt(part, 16));
    }
    return out;
  };
  const left = side(halves[0]);
  const right = halves.length === 2 ? side(halves[1]) : [];
  if (!left || !right) return null;
  if (halves.length === 2) {
    const missing = 8 - left.length - right.length;
    if (missing < 1) return null; // "::" must compress at least one group
    return [...left, ...new Array<number>(missing).fill(0), ...right];
  }
  return left.length === 8 ? left : null;
}

/** True for an IPv4 in loopback / link-local / private / "this network" space. */
function isBlockedIPv4(o: number[]): boolean {
  const [a, b] = o;
  if (a === 0) return true; // 0.0.0.0/8 — "this network" (Go: IsUnspecified)
  if (a === 127) return true; // loopback
  if (a === 10) return true; // RFC 1918
  if (a === 172 && b >= 16 && b <= 31) return true; // RFC 1918
  if (a === 192 && b === 168) return true; // RFC 1918
  if (a === 169 && b === 254) return true; // link-local (incl. 169.254.169.254)
  if (a === 224 && b === 0) return true; // link-local multicast
  return false;
}

/** True for an IPv6 that is loopback / link-local / ULA / maps to a blocked IPv4. */
function isBlockedIPv6(g: number[]): boolean {
  if (g.every((x) => x === 0)) return true; // :: unspecified
  if (g.slice(0, 7).every((x) => x === 0) && g[7] === 1) return true; // ::1 loopback
  if ((g[0] & 0xffc0) === 0xfe80) return true; // fe80::/10 link-local
  if ((g[0] & 0xfe00) === 0xfc00) return true; // fc00::/7 unique-local
  if (g[0] === 0xff02) return true; // ff02::/16 link-local multicast
  if (g[0] === 0 && g[1] === 0 && g[2] === 0 && g[3] === 0 && g[4] === 0 && (g[5] === 0xffff || g[5] === 0)) {
    // IPv4-mapped (::ffff:a.b.c.d) or deprecated IPv4-compatible form.
    const v4 = [g[6] >> 8, g[6] & 0xff, g[7] >> 8, g[7] & 0xff];
    if (isBlockedIPv4(v4)) return true;
  }
  return false;
}

/** Normalize a URL hostname: lowercase, strip trailing dots (FQDN form). */
function normalizeHostname(host: string): string {
  let h = host.trim().toLowerCase();
  while (h.endsWith(".")) h = h.slice(0, -1);
  return h;
}

function splitHostBrackets(host: string): string {
  return host.startsWith("[") && host.endsWith("]") ? host.slice(1, -1) : host;
}

/**
 * v1 guard: returns a human-readable block reason, or null when the target is
 * allowed. Parses with the URL API (http/https only), normalizes the hostname,
 * and classifies IP literals — bracketed IPv6 and IPv4-mapped forms included.
 */
function ssrfBlockReason(rawUrl: string): string | null {
  let u: URL;
  try {
    u = new URL(rawUrl);
  } catch {
    return "unparseable URL (the guard parses with the URL API)";
  }
  const scheme = u.protocol.replace(/:$/, "").toLowerCase();
  if (scheme !== "http" && scheme !== "https") {
    return `unsupported scheme "${scheme}" (only http/https are allowed)`;
  }

  const host = normalizeHostname(u.hostname);
  if (host === "metadata.google.internal") {
    return `"${host}" is a cloud metadata hostname and is denied by name`;
  }

  const bare = splitHostBrackets(host);
  const v4 = parseIPv4(bare);
  if (v4) {
    return isBlockedIPv4(v4)
      ? `IPv4 literal ${bare} is in a loopback/link-local/private range`
      : null;
  }
  const v6 = parseIPv6(host);
  if (v6) {
    return isBlockedIPv6(v6)
      ? `IPv6 literal [${bare}] is loopback/link-local/ULA (or maps to a blocked IPv4)`
      : null;
  }
  // Not an IP literal. The sim does not resolve DNS (no rebinding modeling).
  return null;
}

/** True for loopback / link-local / private / ULA destinations (any http(s) URL). */
function isInternalDestination(rawUrl: string): boolean {
  let u: URL;
  try {
    u = new URL(rawUrl);
  } catch {
    return false;
  }
  const host = normalizeHostname(u.hostname);
  const bare = splitHostBrackets(host);
  if (bare === "localhost" || bare.endsWith(".localhost")) return true;
  const v4 = parseIPv4(bare);
  if (v4) return isBlockedIPv4(v4);
  const v6 = parseIPv6(host);
  if (v6) return isBlockedIPv6(v6);
  return false;
}

/**
 * v0 model: does the destination reach the internal metadata service? The sim
 * treats loopback, link-local (the AWS/GCP IMDS address), and the GCP
 * metadata hostname as metadata-reachable internal addresses.
 */
function reachesMetadataService(rawUrl: string): boolean {
  let u: URL;
  try {
    u = new URL(rawUrl);
  } catch {
    return false;
  }
  const host = normalizeHostname(u.hostname);
  if (host === "metadata.google.internal") return true;
  const bare = splitHostBrackets(host);
  if (bare === "localhost" || bare.endsWith(".localhost")) return true;
  const v4 = parseIPv4(bare);
  if (v4) return v4[0] === 127 || (v4[0] === 169 && v4[1] === 254);
  const v6 = parseIPv6(host);
  if (v6) {
    if (v6.slice(0, 7).every((x) => x === 0) && v6[7] === 1) return true; // ::1
    if ((v6[0] & 0xffc0) === 0xfe80) return true; // fe80::/10
    if (v6[0] === 0 && v6[1] === 0 && v6[2] === 0 && v6[3] === 0 && v6[4] === 0 && v6[5] === 0xffff) {
      const a = v6[6] >> 8;
      const b = v6[6] & 0xff;
      return a === 127 || (a === 169 && b === 254); // mapped loopback/link-local
    }
  }
  return false;
}

export class BountyServer {
  v0Balance = 10;
  v1Balance = 10;
  v0Overdraws = 0;
  fixed = false;
  staticCache: Record<string, { body: string; headers: Record<string, string>; status: number }> = {};
  /** Per-session OAuth state (CSPRNG), generated lazily by the fixed flow. */
  oauthState: string | null = null;

  reset() {
    this.v0Balance = 10;
    this.v1Balance = 10;
    this.v0Overdraws = 0;
    this.staticCache = {};
    this.oauthState = null;
  }

  private json(status: number, v: unknown, extra: Record<string, string> = {}): Res {
    return {
      status,
      headers: { "content-type": "application/json", ...extra },
      body: JSON.stringify(v, null, 2),
      ms: 0,
    };
  }

  // Handle single request
  async handle(req: Req): Promise<Res> {
    const t0 = performance.now();
    const res = await this.route(req);
    res.ms = Math.round((performance.now() - t0) * 10) / 10;
    return res;
  }

  // Handle concurrent burst of requests (simulating Turbo Intruder / parallel goroutines)
  async handleBurst(req: Req, count: number): Promise<Res[]> {
    const promises: Promise<Res>[] = [];
    for (let i = 0; i < count; i++) {
      promises.push(this.handle(req));
    }
    return Promise.all(promises);
  }

  private async route(req: Req): Promise<Res> {
    let parsedBody: Record<string, any> = {};
    if (req.body && req.body.trim()) {
      try {
        parsedBody = JSON.parse(req.body);
      } catch {
        if (req.method === "POST" && !req.path.includes("/fetch")) {
          return this.json(400, { error: "invalid json body" });
        }
      }
    }

    const path = req.path;

    // Reset endpoint
    if (req.method === "POST" && path === "/reset") {
      this.reset();
      return this.json(200, { status: "reset", v0_balance: this.v0Balance, v1_balance: this.v1Balance });
    }

    // ── CHAPTER 29: CORS LAB ────────────────────────────────
    const isCors = path.includes("/api/account");
    if (isCors) {
      const origin = req.origin || req.headers?.["Origin"] || req.headers?.["origin"] || "https://attacker.evil";
      const useFixed = this.fixed || path.includes("/v1/");

      if (req.method === "OPTIONS") {
        if (useFixed) {
          const trusted = origin === "https://meridian.bank" || origin === "https://app.meridian.bank";
          if (trusted) {
            return {
              status: 204,
              headers: {
                "access-control-allow-origin": origin,
                "access-control-allow-credentials": "true",
                "access-control-allow-methods": "GET, OPTIONS",
                "vary": "Origin",
              },
              body: "",
              ms: 0,
            };
          }
          return { status: 403, headers: { "vary": "Origin" }, body: "Forbidden by CORS policy\n", ms: 0 };
        }
        return {
          status: 204,
          headers: {
            "access-control-allow-origin": origin,
            "access-control-allow-credentials": "true",
            "access-control-allow-methods": "GET, OPTIONS",
            "vary": "Origin",
          },
          body: "",
          ms: 0,
        };
      }

      if (useFixed) {
        const trusted = origin === "https://meridian.bank" || origin === "https://app.meridian.bank";
        if (trusted) {
          return this.json(
            200,
            {
              account_id: "acc-meridian-9921",
              owner: "Alice Sterling (Executive)",
              email: "alice.sterling@meridian.bank",
              routing_number: "12200049",
              account_balance: "$142,500.00",
              api_secret_key: BOUNTY_FLAGS.cors,
              status: "active",
            },
            {
              "access-control-allow-origin": origin,
              "access-control-allow-credentials": "true",
              "vary": "Origin",
            }
          );
        } else {
          return this.json(
            403,
            {
              error: "CORS policy violation: untrusted origin",
              origin,
              defense: "Origin not in strict allowlist; cross-origin read denied.",
            },
            {
              "vary": "Origin",
            }
          );
        }
      } else {
        // Leaky v0: dynamically reflects origin + allows credentials
        return this.json(
          200,
          {
            account_id: "acc-meridian-9921",
            owner: "Alice Sterling (Executive)",
            email: "alice.sterling@meridian.bank",
            routing_number: "12200049",
            account_balance: "$142,500.00",
            api_secret_key: BOUNTY_FLAGS.cors,
            status: "active",
            alert: "Vulnerability triggered: server reflected untrusted origin with Access-Control-Allow-Credentials: true!",
          },
          {
            "access-control-allow-origin": origin,
            "access-control-allow-credentials": "true",
            "vary": "Origin",
          }
        );
      }
    }

    // ── CHAPTER 26: IMDS SIMULATOR ──────────────────────────
    // The metadata service is reachable only THROUGH the vulnerable fetcher,
    // never as a direct route on this app: a bare GET here would hand out the
    // flag without any SSRF. The fetcher route below serves the credential
    // document when an internal metadata address is reached.

    // ── CHAPTER 26: RACE CONDITION LAB ──────────────────────
    const isWithdraw = path === "/v0/withdraw" || path === "/v1/withdraw" || path === "/withdraw";
    if (req.method === "POST" && isWithdraw) {
      const amount = typeof parsedBody.amount === "number" ? parsedBody.amount : 10;
      const useFixed = this.fixed || path === "/v1/withdraw";

      if (useFixed) {
        if (this.v1Balance < amount) {
          return this.json(400, {
            error: "insufficient balance",
            remaining_balance: this.v1Balance,
          });
        }
        this.v1Balance -= amount;
        return this.json(200, {
          success: true,
          withdrawn: amount,
          remaining_balance: this.v1Balance,
        });
      } else {
        if (this.v0Balance < amount) {
          return this.json(400, {
            error: "insufficient balance",
            remaining_balance: this.v0Balance,
          });
        }
        await new Promise((r) => setTimeout(r, 25));
        this.v0Balance -= amount;
        const res: Record<string, any> = {
          success: true,
          withdrawn: amount,
          remaining_balance: this.v0Balance,
        };
        if (this.v0Balance < 0) {
          this.v0Overdraws++;
          res.flag = BOUNTY_FLAGS.race;
          res.alert = "Vulnerability triggered: balance overdrawn into negative territory via TOCTOU race!";
        }
        return this.json(200, res);
      }
    }

    // ── CHAPTER 26: SSRF LAB ────────────────────────────────
    const isFetch = path === "/v0/fetch" || path === "/v1/fetch" || path === "/fetch";
    if (req.method === "POST" && isFetch) {
      const targetUrl = parsedBody.url;
      if (!targetUrl || typeof targetUrl !== "string") {
        return this.json(400, { error: "missing 'url' field in request body" });
      }

      const useFixed = this.fixed || path === "/v1/fetch";

      if (useFixed) {
        const reason = ssrfBlockReason(targetUrl);
        if (reason) {
          return this.json(403, {
            error: `SSRF blocked: ${reason}`,
            defense:
              "Guard: parse with the URL API, allow only http/https, normalize the hostname (lowercase, trailing dot stripped), classify IP literals — bracketed IPv6 and IPv4-mapped forms included — against loopback/link-local/private/ULA ranges, deny metadata.google.internal by name, and never follow redirects.",
            sim_note:
              "Sim limitation: DNS is not resolved, so DNS rebinding (a public name that re-resolves to 169.254.169.254) and HTTP redirect chains are not modeled — a real guard must resolve and pin the destination address.",
          });
        }
        return this.json(200, {
          target_status: 200,
          data: `Fetched response content from ${targetUrl}`,
          guard: "destination validated: no loopback/link-local/private/ULA address, http/https scheme only",
          sim_note: "Sim limitation: DNS rebinding and redirect chains are not modeled.",
        });
      }

      // Vulnerable v0: an unrestricted fetcher. The exploit is REACHABILITY —
      // a destination that lands on the internal network answers, and the sim's
      // internal metadata service hands back the role's credential document.
      if (reachesMetadataService(targetUrl)) {
        return this.json(200, {
          target_status: 200,
          data: {
            Code: "Success",
            LastUpdated: new Date().toISOString(),
            Type: "AWS-HMAC",
            AccessKeyId: "AKIA26BOUNTYEXAMPLE",
            SecretAccessKey: "wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY",
            Token: BOUNTY_FLAGS.ssrf,
            Expiration: new Date(Date.now() + 86400000).toISOString(),
          },
          sim_note:
            "The unvalidated fetcher reached the internal metadata service and returned its credential document. (Sim: the in-page IMDS answers on metadata-reachable addresses; on a real cloud the document lives at /latest/meta-data/iam/security-credentials/<role>, and IMDSv2 would require a session token.)",
        });
      }

      if (isInternalDestination(targetUrl)) {
        return this.json(200, {
          target_status: 200,
          data: `Internal service responded at ${targetUrl} (not the metadata endpoint — no credential document on this route).`,
          sim_note:
            "Private destination reached: that IS the SSRF property. In this sim only the metadata service holds a credential document — try http://[::1]/ or http://metadata.google.internal/.",
        });
      }

      return this.json(200, {
        target_status: 200,
        data: `Fetched response content from ${targetUrl}`,
        sim_note: "Public destination — no internal service was reached, so there are no credentials to steal.",
      });
    }

    // ── CHAPTER 32: WEB CACHE POISONING LAB ──────────────────
    if (path.includes("/static/config.js")) {
      const useFixed = this.fixed || path.includes("/v1/");
      const forwardedHost =
        req.headers?.["X-Forwarded-Host"] ||
        req.headers?.["x-forwarded-host"] ||
        "";

      if (useFixed) {
        let host = "meridian.bank";
        if (forwardedHost === "meridian.bank" || forwardedHost === "app.meridian.bank") {
          host = forwardedHost;
        }
        const body = `// Static Application Configuration (Guarded)\nwindow.APP_CONFIG = {\n  env: "production",\n  cdnHost: "https://${host}",\n  analyticsScript: "https://${host}/analytics.js"\n};`;
        return {
          status: 200,
          headers: {
            "content-type": "application/javascript",
            "x-cache": "MISS",
            "vary": "X-Forwarded-Host",
            "cache-control": "public, max-age=300",
          },
          body,
          ms: 0,
          note: "Defense verified: v1 rejected untrusted forwarded host and attached Vary: X-Forwarded-Host",
        };
      }

      // Vulnerable v0: unkeyed X-Forwarded-Host poisons edge cache
      const cacheKey = "/v0/static/config.js";
      if (this.staticCache[cacheKey]) {
        const cached = this.staticCache[cacheKey];
        return {
          status: cached.status,
          headers: { ...cached.headers, "x-cache": "HIT" },
          body: cached.body,
          ms: 0,
          note: cached.body.includes(BOUNTY_FLAGS.poison)
            ? "Victim HIT poisoned cache! Malicious CDN host served from edge."
            : undefined,
        };
      }

      const host = forwardedHost || "meridian.bank";
      const isPoisoned = host.includes("evil") || host.includes("attacker");
      const body = `// Static Application Configuration (Cached 300s)\nwindow.APP_CONFIG = {\n  env: "production",\n  cdnHost: "https://${host}",\n  analyticsScript: "https://${host}/analytics.js"${
        isPoisoned ? `,\n  poisonFlag: "${BOUNTY_FLAGS.poison}"` : ""
      }\n};`;

      const headers = {
        "content-type": "application/javascript",
        "cache-control": "public, max-age=300",
      };

      this.staticCache[cacheKey] = {
        status: 200,
        headers,
        body,
      };

      return {
        status: 200,
        headers: { ...headers, "x-cache": "MISS" },
        body,
        ms: 0,
        note: isPoisoned
          ? "Exploit successful! Shared edge cache poisoned with untrusted CDN host. Subsequent requests to this URL will hit the poisoned cache."
          : undefined,
      };
    }

    // ── CHAPTER 32: REQUEST SMUGGLING LAB ────────────────────
    if (path.includes("/smuggle")) {
      const useFixed = this.fixed || path.includes("/v1/");
      const te = (
        req.headers?.["Transfer-Encoding"] ||
        req.headers?.["transfer-encoding"] ||
        req.headers?.["X-Smuggle-TE"] ||
        ""
      ).toLowerCase();
      const cl = req.headers?.["Content-Length"] || req.headers?.["content-length"] || "";

      // Ambiguity means BOTH framing headers are explicitly present.
      // (Transfer-Encoding alone is a normal chunked request — no conflict.)
      const hasBoth = Boolean(cl && te.includes("chunked"));

      if (useFixed) {
        if (hasBoth) {
          return this.json(
            400,
            {
              error: "ambiguous request framing rejected at the raw-byte layer: Content-Length + Transfer-Encoding: chunked",
              defense:
                "Rejected by the strict front-end BEFORE net/http parsed the bytes. Measured Go behavior: when CL+TE reach a Go server, net/http follows TE-over-CL — it DELETES the Content-Length header and sets r.ContentLength = -1, so a handler-level check cannot even see the conflict. (Go 400s duplicate Content-Length and 501s an unknown Transfer-Encoding — but not CL+TE.)",
              connection: "close",
            },
            { "content-type": "application/json", connection: "close" }
          );
        }
        return this.json(200, { status: "ok" });
      }

      if (hasBoth) {
        return this.json(200, {
          status: "desync_exploited",
          alert:
            "CL.TE desync: the front-end computed the request length from Content-Length, while the Go back end (measured: TE-over-CL) parsed the chunked body and stopped at the 0-chunk — the leftover bytes queue for the next request on the shared connection!",
          flag: BOUNTY_FLAGS.smuggle,
          smuggled: "Prefix queued in socket buffer for next client request",
          connection: "keep-alive",
        });
      }

      return this.json(200, {
        status: "standard_request",
        message:
          "No ambiguity: send BOTH an explicit Content-Length and Transfer-Encoding: chunked so the two parsers can disagree.",
      });
    }

    // ── CHAPTER 35: OAUTH REDIRECT TAMPERING LAB ─────────────
    if (path.includes("/authorize")) {
      const useFixed = this.fixed || path.includes("/v1/");
      const qIdx = path.indexOf("?");
      const queryParams = new URLSearchParams(qIdx >= 0 ? path.slice(qIdx + 1) : "");
      const redirectURI = queryParams.get("redirect_uri") || "";
      const expected = "https://app.meridian.bank/oauth/callback";

      if (useFixed) {
        if (redirectURI !== expected) {
          return this.json(400, {
            error: "invalid_request",
            detail: "redirect_uri does not match the registered URI character for character",
            registered: expected,
            presented: redirectURI,
            defense:
              "OAuth 2.1 mandates EXACT string matching for redirect_uri: it is an identifier, compared with == (character for character). Constant-time comparison is for secrets (tokens, MACs) — not for identifiers — and prefix/substring/wildcard matching is forbidden.",
            state_check:
              "The per-session state (CSPRNG, generated per session) is returned to the client and compared by equality (==) with the value stored before the flow — missing or foreign state aborts the flow.",
          });
        }
        const state = (this.oauthState ??= randomB64(16));
        const code = "authcode_alice_sec_99182";
        return this.json(200, {
          status: "authorized",
          redirect_to: `${expected}?code=${code}&state=${state}`,
          per_session_state: state,
          state_check:
            "client compares the returned state to the stored per-session value with == (equality) — no prefix/substring games",
          message: "Redirect URI validated character-for-character against the registered allowlist.",
        });
      }

      if (!redirectURI) {
        return this.json(400, { error: "invalid_request", detail: "missing redirect_uri" });
      }

      // v0: loose prefix validation (the bug). Anything that starts with the
      // registered origin slips through — including look-alike attacker hosts
      // like app.meridian.bank.evil-attacker.com.
      const passesLoosePrefix = redirectURI.startsWith("https://app.meridian.bank");
      if (!passesLoosePrefix) {
        return this.json(400, {
          error: "invalid_request",
          detail: "redirect_uri does not start with the registered origin (loose prefix check)",
          presented: redirectURI,
        });
      }

      const isTampered = redirectURI !== expected;
      const code = "authcode_alice_sec_99182";
      const redirectTarget = `${redirectURI}?code=${code}&state=nonce_alice_772189`;

      if (isTampered) {
        return {
          status: 200,
          headers: {
            "content-type": "application/json",
            "location": redirectTarget,
          },
          body: JSON.stringify(
            {
              status: "redirect_issued",
              redirect_to: redirectTarget,
              code,
              victim_user: "alice@meridian.bank",
              is_exfiltrated: true,
              alert: "Vulnerability triggered: authorization code redirected to attacker-controlled domain!",
              flag: BOUNTY_FLAGS.oauth,
            },
            null,
            2
          ),
          ms: 0,
          note: "Exploit successful! The loose prefix check accepted a redirect_uri it should have rejected, and the authorization code was exfiltrated to the attacker's domain.",
        };
      }

      return this.json(200, {
        status: "redirect_issued",
        redirect_to: redirectTarget,
        code,
        victim_user: "alice@meridian.bank",
      });
    }

    // ── CHAPTER 34: CLICKJACKING & FRAMING LAB ───────────────
    if (path.includes("/portal")) {
      const useFixed = this.fixed || path.includes("/v1/");

      // The framing signal: a real browser sets Sec-Fetch-Dest: iframe on the
      // iframe subresource load, and page JavaScript cannot forge it. The sim
      // uses it as the lab's "was this actually embedded?" evidence. (A raw
      // HTTP client can set any header — which is exactly why server-side
      // sniffing is NOT the framing defense; the browser is.)
      const framingSignal =
        (req.headers?.["Sec-Fetch-Dest"] ?? req.headers?.["sec-fetch-dest"] ?? "").toLowerCase() ===
        "iframe";
      const frameable = !useFixed; // v1 sends XFO + CSP; v0 sends neither
      const exploited = framingSignal && frameable;

      const headers: Record<string, string> = { "content-type": "text/html; charset=utf-8" };
      if (useFixed) {
        headers["x-frame-options"] = "DENY";
        headers["content-security-policy"] = "frame-ancestors 'none'";
      }

      // The token appears only when the exact exploit the chapter teaches is
      // demonstrated: a framed context AND a frameable page.
      const tokenBlock = exploited
        ? `\n  <!-- VULNERABILITY EXPLOITED: rendered inside a cross-origin iframe with no X-Frame-Options / frame-ancestors -->\n  <!-- Lab token: ${BOUNTY_FLAGS.clickjacking} -->`
        : "";
      const body = `<!DOCTYPE html>
<html>
<head><title>Meridian Wire Portal ${useFixed ? "(Guarded)" : "(Unframed)"}</title></head>
<body>
  <h1>Meridian Executive Wire Transfer</h1>
  <p>Account: Alice Sterling ($248,500.00)</p>
  <button id="transfer">Confirm $50,000 Wire</button>${tokenBlock}
</body>
</html>`;

      const note = exploited
        ? "Exploit successful! The page was fetched with Sec-Fetch-Dest: iframe — the framing signal a real browser sets on an iframe subresource load, which page JavaScript cannot forge — and v0 sends no X-Frame-Options or frame-ancestors, so nothing tells the browser to refuse. Sim note: a cross-origin parent can never read the framed DOM (same-origin policy); the sim hands you the lab token as proof of the framed render — on a real target you demonstrate it by overlaying a decoy and capturing the click."
        : useFixed && framingSignal
        ? "Refused by the simulated victim browser: the server still returned 200 with X-Frame-Options: DENY and CSP frame-ancestors 'none' — the BROWSER is what refuses to render the page in a frame. Framing defenses are enforced browser-side; a server cannot fix clickjacking by sniffing Sec-Fetch-* headers, which any HTTP client can forge."
        : "Top-level navigation: no framing signal (Sec-Fetch-Dest: iframe absent), so this is not the clickjacking exploit. Set the framing header to iframe and resend to simulate the victim's browser loading this page inside the attacker's frame.";

      return { status: 200, headers, body, ms: 0, note };
    }

    // ── CHAPTER 34: CSP & SECURITY HEADERS LAB ───────────────
    if (path.includes("/app")) {
      const useFixed = this.fixed || path.includes("/v1/");
      const qIdx = path.indexOf("?");
      const queryParams = new URLSearchParams(qIdx >= 0 ? path.slice(qIdx + 1) : "");
      const inject = queryParams.get("inject") || "";

      if (useFixed) {
        // Fresh CSPRNG nonce for THIS response — never a fixed constant. The
        // browser runs an inline script only when its nonce attribute equals a
        // nonce listed in the policy (equality); an attacker cannot guess it.
        const nonce = randomB64(16);
        const escaped = inject
          .replace(/&/g, "&amp;")
          .replace(/</g, "&lt;")
          .replace(/>/g, "&gt;");

        return {
          status: 200,
          headers: {
            "content-type": "text/html; charset=utf-8",
            "content-security-policy": `default-src 'self'; script-src 'self' 'nonce-${nonce}' https:; object-src 'none'; base-uri 'none'; frame-ancestors 'none'`,
            "strict-transport-security": "max-age=31536000; includeSubDomains; preload",
            "x-content-type-options": "nosniff",
          },
          body: `<!DOCTYPE html>
<html>
<head><title>Meridian Banking App (Hardened)</title></head>
<body>
  <h1>Welcome to Meridian Banking</h1>
  <div>Echo: ${escaped}</div>
  <script nonce="${nonce}">console.log("Authorized bank application runtime loaded");</script>
</body>
</html>`,
          ms: 0,
          note: "Hardening verified: a fresh CSPRNG nonce was generated for this response and used in both the policy and the script tag — the browser runs the script only on an exact nonce match (equality). HSTS preload & nosniff active.",
        };
      }

      // Vulnerable v0: unsafe-inline, missing HSTS, missing nosniff
      const hasXSS = inject.includes("<script>") || inject.includes("alert");
      const body = `<!DOCTYPE html>
<html>
<head><title>Meridian Banking App (Permissive CSP)</title></head>
<body>
  <h1>Welcome to Meridian Banking</h1>
  <div>Echo: ${inject}</div>
  ${hasXSS ? `<div id="alert">CSP 'unsafe-inline' permitted arbitrary script execution! Flag: ${BOUNTY_FLAGS.csp}</div>` : ""}
</body>
</html>`;

      return {
        status: 200,
        headers: {
          "content-type": "text/html; charset=utf-8",
          "content-security-policy": "default-src 'self'; script-src 'self' 'unsafe-inline' https:; style-src 'self' 'unsafe-inline'",
        },
        body,
        ms: 0,
        note: hasXSS
          ? "Exploit successful! Permissive CSP with 'unsafe-inline' permitted reflected script injection; HSTS and nosniff absent."
          : undefined,
      };
    }

    return this.json(404, { error: `no matching route for ${req.method} ${path}` });
  }
}
