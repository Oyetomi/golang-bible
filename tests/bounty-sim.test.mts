import assert from "node:assert/strict";
import { test } from "node:test";
import * as bountyModule from "../lib/range/bounty";
import type { Req } from "../lib/range/bounty";

/* tsx loads lib/range/bounty.ts as a CJS-wrapped module in this test runner;
   the named exports live on the default object (same pattern as
   tests/lab-scoreboard.test.mts). */
const bounty = ((bountyModule as { default?: typeof bountyModule }).default ?? bountyModule) as typeof bountyModule;
const { BountyServer, BOUNTY_FLAGS, findFlag, hasFlag } = bounty;

/* These tests exercise the in-page bug-bounty simulator the same way a reader
   does: send the exploit request to v0, prove the flag is reachable, then send
   the same request to v1 / deploy the fix and prove it is blocked. They also
   pin the bypass cases the chapters name. A lab that cannot fail is not a lab;
   a fix that still leaks is not a fix. */

const post = (path: string, body: unknown, headers?: Record<string, string>): Req => ({
  method: "POST",
  path,
  body: JSON.stringify(body),
  headers,
});
const get = (path: string, extra: Partial<Req> = {}): Req => ({ method: "GET", path, body: "", ...extra });

test("all bounty flags are unique FLAG{snake_case} tokens", () => {
  const flags = Object.values(BOUNTY_FLAGS);
  assert.equal(new Set(flags).size, flags.length);
  for (const flag of flags) assert.match(flag, /^FLAG\{[a-z0-9_]+\}$/);
  assert.equal(findFlag(`prefix ${BOUNTY_FLAGS.race} suffix`), BOUNTY_FLAGS.race);
  assert.equal(hasFlag("no token here"), false);
  // A bare lowercase "flag" in prose must never count as a captured flag.
  assert.equal(hasFlag("the flag is described below"), false);
});

test("race v0: a 10x burst overdraws $10 and exposes the flag", async () => {
  const s = new BountyServer();
  const results = await s.handleBurst(post("/v0/withdraw", { amount: 10 }), 10);
  const flagged = results.filter((r) => r.body.includes(BOUNTY_FLAGS.race));
  assert.ok(flagged.length >= 1, "expected at least one response to carry the race flag");
  assert.ok(s.v0Balance < 0, `expected a negative balance, got ${s.v0Balance}`);
  assert.ok(results.filter((r) => r.status === 200).length > 1, "expected multiple successful withdrawals");
});

test("race v1: the lock admits exactly one withdrawal and never overdraws", async () => {
  const s = new BountyServer();
  const results = await s.handleBurst(post("/v1/withdraw", { amount: 10 }), 10);
  assert.equal(results.filter((r) => r.status === 200).length, 1);
  assert.equal(results.filter((r) => r.status === 400).length, 9);
  assert.equal(s.v1Balance, 0);
  assert.equal(results.some((r) => r.body.includes(BOUNTY_FLAGS.race)), false);
});

test("ssrf v0: an unchecked fetch reaches IMDS and leaks credentials", async () => {
  const s = new BountyServer();
  const res = await s.handle(
    post("/v0/fetch", { url: "http://127.0.0.1:8626/latest/meta-data/iam/security-credentials/production-role" })
  );
  assert.equal(res.status, 200);
  assert.ok(res.body.includes(BOUNTY_FLAGS.ssrf));
  assert.ok(res.body.includes("SecretAccessKey"));
});

test("ssrf v1: loopback, link-local, IPv6, mapped IPv4 and metadata names are blocked", async () => {
  const s = new BountyServer();
  const blocked = [
    "http://127.0.0.1:8626/latest/meta-data/",
    "http://169.254.169.254/latest/meta-data/",
    "http://[::1]:6379/",
    "http://[::ffff:127.0.0.1]/",
    "http://metadata.google.internal./computeMetadata/v1/",
    "file:///etc/passwd",
  ];
  for (const url of blocked) {
    const res = await s.handle(post("/v1/fetch", { url }));
    assert.equal(res.status, 403, `${url} should be blocked`);
    assert.equal(res.body.includes(BOUNTY_FLAGS.ssrf), false, `${url} must not leak the flag`);
  }
  const allowed = await s.handle(post("/v1/fetch", { url: "https://example.com/avatar.png" }));
  assert.equal(allowed.status, 200);
});

test("cors v0 reflects an untrusted origin with credentials; v1 allowlists exactly", async () => {
  const s = new BountyServer();
  const leak = await s.handle(get("/v0/api/account", { origin: "https://attacker.evil" }));
  assert.equal(leak.status, 200);
  assert.equal(leak.headers["access-control-allow-origin"], "https://attacker.evil");
  assert.equal(leak.headers["access-control-allow-credentials"], "true");
  assert.ok(leak.body.includes(BOUNTY_FLAGS.cors));

  const denied = await s.handle(get("/v1/api/account", { origin: "https://attacker.evil" }));
  assert.equal(denied.status, 403);
  assert.equal(denied.headers["access-control-allow-origin"], undefined);
  assert.equal(denied.body.includes(BOUNTY_FLAGS.cors), false);

  const trusted = await s.handle(get("/v1/api/account", { origin: "https://meridian.bank" }));
  assert.equal(trusted.status, 200);
  assert.equal(trusted.headers["access-control-allow-origin"], "https://meridian.bank");
  assert.equal(trusted.headers["vary"], "Origin");
});

test("cache poison v0: an unkeyed X-Forwarded-Host poisons the shared entry; v1 keeps it clean", async () => {
  const s = new BountyServer();
  const prime = await s.handle(
    get("/v0/static/config.js", { headers: { "X-Forwarded-Host": "evil-cdn.attacker.com" } })
  );
  assert.ok(prime.body.includes("evil-cdn.attacker.com"));
  assert.ok(prime.body.includes(BOUNTY_FLAGS.poison));
  assert.equal(prime.headers["x-cache"], "MISS");

  const victim = await s.handle(get("/v0/static/config.js"));
  assert.equal(victim.headers["x-cache"], "HIT");
  assert.ok(victim.body.includes(BOUNTY_FLAGS.poison), "victim should receive the poisoned body");

  const fixed = await s.handle(
    get("/v1/static/config.js", { headers: { "X-Forwarded-Host": "evil-cdn.attacker.com" } })
  );
  assert.equal(fixed.body.includes(BOUNTY_FLAGS.poison), false);
  assert.equal(fixed.body.includes("evil-cdn.attacker.com"), false);
  assert.equal(fixed.headers["vary"], "X-Forwarded-Host");
});

test("smuggling v0: CL+TE desyncs; v1 rejects the ambiguous framing", async () => {
  const s = new BountyServer();
  const req = post("/v0/smuggle", "0", { "Content-Length": "1", "Transfer-Encoding": "chunked" });
  const res = await s.handle(req);
  assert.equal(res.status, 200);
  assert.ok(res.body.includes(BOUNTY_FLAGS.smuggle));

  const fixed = await s.handle(
    post("/v1/smuggle", "0", { "Content-Length": "1", "Transfer-Encoding": "chunked" })
  );
  assert.equal(fixed.status, 400);
  assert.equal(fixed.body.includes(BOUNTY_FLAGS.smuggle), false);
});

test("oauth v0: the prefix check leaks the code; v1 rejects anything but the registered URI", async () => {
  const s = new BountyServer();
  const tampered =
    "/v0/authorize?client_id=meridian-mobile-app&response_type=code&redirect_uri=https://app.meridian.bank.evil-attacker.com/oauth/callback&state=sec_alice_7721";
  const leak = await s.handle(get(tampered));
  assert.equal(leak.status, 200);
  assert.ok(leak.body.includes(BOUNTY_FLAGS.oauth));
  assert.ok(leak.body.includes("evil-attacker.com"));

  const fixedTampered = await s.handle(
    get(tampered.replace("/v0/", "/v1/"))
  );
  assert.equal(fixedTampered.status, 400);
  assert.equal(fixedTampered.body.includes(BOUNTY_FLAGS.oauth), false);

  const fixedLegit = await s.handle(
    get("/v1/authorize?client_id=meridian-mobile-app&response_type=code&redirect_uri=https://app.meridian.bank/oauth/callback")
  );
  assert.equal(fixedLegit.status, 200);
  const body = JSON.parse(fixedLegit.body) as { per_session_state?: string; redirect_to?: string };
  assert.match(body.per_session_state ?? "", /^[A-Za-z0-9+/]+$/);
  assert.match(body.redirect_to ?? "", /state=/);
});

test("clickjacking v0: only a framed render exposes the token; v1 sends anti-framing headers", async () => {
  const s = new BountyServer();
  const top = await s.handle(get("/v0/portal"));
  assert.equal(top.body.includes(BOUNTY_FLAGS.clickjacking), false, "top-level navigation is not the exploit");

  const framed = await s.handle(get("/v0/portal", { headers: { "Sec-Fetch-Dest": "iframe" } }));
  assert.ok(framed.body.includes(BOUNTY_FLAGS.clickjacking));

  const fixed = await s.handle(
    get("/v1/portal", { headers: { "Sec-Fetch-Dest": "iframe" } })
  );
  assert.equal(fixed.body.includes(BOUNTY_FLAGS.clickjacking), false);
  assert.equal(fixed.headers["x-frame-options"], "DENY");
  assert.match(fixed.headers["content-security-policy"] ?? "", /frame-ancestors 'none'/);
});

test("csp v0: unsafe-inline executes the payload; v1 escapes it and adds a fresh nonce", async () => {
  const s = new BountyServer();
  const payload = encodeURIComponent("<script>alert(1)</script>");
  const leak = await s.handle(get(`/v0/app?inject=${payload}`));
  assert.ok(leak.body.includes("<script>alert(1)</script>"));
  assert.ok(leak.body.includes(BOUNTY_FLAGS.csp));
  assert.match(leak.headers["content-security-policy"] ?? "", /unsafe-inline/);

  const fixed = await s.handle(get(`/v1/app?inject=${payload}`));
  assert.equal(fixed.body.includes("<script>alert(1)</script>"), false);
  assert.equal(fixed.body.includes(BOUNTY_FLAGS.csp), false);
  assert.match(fixed.headers["content-security-policy"] ?? "", /'nonce-[A-Za-z0-9+/]+'/);
  assert.equal(fixed.headers["x-content-type-options"], "nosniff");
  assert.match(fixed.headers["strict-transport-security"] ?? "", /max-age=/);

  const fixed2 = await s.handle(get(`/v1/app?inject=${payload}`));
  const nonce1 = fixed.headers["content-security-policy"]?.match(/'nonce-([^']+)'/)?.[1];
  const nonce2 = fixed2.headers["content-security-policy"]?.match(/'nonce-([^']+)'/)?.[1];
  assert.ok(nonce1 && nonce2 && nonce1 !== nonce2, "each response must mint a fresh nonce");
});

test("an unknown route is a 404, never a silent success", async () => {
  const s = new BountyServer();
  const res = await s.handle(get("/v0/does-not-exist"));
  assert.equal(res.status, 404);
  assert.equal(hasFlag(res.body), false);
});
