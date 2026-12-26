# Accuracy audit — http-servers

Chapter: `content/part-1/19-http-servers.mdx`
Mode: REPORT ONLY (prior audit below) + proofread pass updates (2026-12-25).

## Proofread pass updates (2026-12-25)

| Claim / item | Verdict | Source / verification | Status |
|---|---|---|---|
| Prior audit: `nhooyr.io/websocket` stale import path vs `github.com/coder/websocket` | ALREADY FIXED | Chapter lines 1423, 2041, 2046, 2056–2057, 2108 already use `github.com/coder/websocket` (and `.../wsjson`) and note the former path; verified `CloseNow`, `CloseRead`, `OriginPatterns` on `pkg.go.dev/github.com/coder/websocket`. | ALREADY FIXED |
| Prior audit: `http.MaxBytesReader` "writes the 413 for you" | ALREADY FIXED | CodeWalk 3 step 1 now accurately says `Read` returns `*http.MaxBytesError` and the server closes the connection after responding; verified via `go doc net/http.MaxBytesReader`. | ALREADY FIXED |
| Cross-chapter `Middleware` definition alignment (`part-1/19` vs `part-3/08:14`) | ALIGNED | Updated `<Define term="Middleware">` and Recap to state the general handler-wrapper pattern, `func(http.Handler) http.Handler` as the HTTP form here, Part 3 messaging middleware using the same wrapper pattern, and layered execution/error ordering matching `part-3/08-watermill.mdx:14`. | FIXED |
| Prose line reference before CodeWalk 1 ("Watch lines 30–31: the process waits there for a signal") | WRONG | Counted lines in CodeWalk 1 fenced block: lines 30–31 call `signal.NotifyContext` / `defer stop()`, while line 41 (`<-ctx.Done()`) is where `main` waits for the signal. | FIXED |
| Prose line reference before CodeWalk 3 ("Watch lines 8–10") | IMPRECISE | Counted lines in CodeWalk 3 fenced block: lines 7–13 contain `var tooBig *http.MaxBytesError`, the 413 branch, and the 400 fallback. | FIXED |
| `Server.Shutdown` polling explanation ("The extra 100 ms is Shutdown's polling interval") | IMPRECISE | Verified `$GOROOT/src/net/http/server.go:3254-3310` (Go 1.27.4): `Shutdown` polls with exponential backoff from 1 ms up to `shutdownPollIntervalMax = 500ms` (+10% jitter), and the example rounds elapsed time to 100 ms. | FIXED |
| `sseHandler` negative `Last-Event-ID` bounds guard | HARDENED | Added `&& last >= 0` in `sseHandler` so a negative `Last-Event-ID` header cannot trigger an out-of-range slice index; re-ran example on Go 1.27.4, output unchanged. | FIXED |
| HTTP/2 WebSocket extended CONNECT (RFC 8441) | IMPRECISE | Verified `$GOROOT/src/net/http/internal/http2/http2.go:44,60` (Go 1.27.4): `disableExtendedConnectProtocol = true` by default (opt-in via `GODEBUG=http2xconnect=1`). Clarified "disables by default". | FIXED |
| Go 1.27 `encoding/json/v2` + `jsontext` enabled by default, duplicate keys rejected, map keys unsorted | CORRECT | Verified `$GOROOT/src/internal/buildcfg/exp.go:87` (`JSONv2: true` in baseline) and ran live Go 1.27.4 probe (`v1 dup key err: <nil>`, `v2 dup key err: jsontext: duplicate object member name "a"`, v1 sorted vs v2 unsorted map keys). | Verified |
| Go 1.26 `ServeMux` subtree trailing-slash redirect returns 307 | CORRECT | Verified `$GOROOT/src/net/http/server.go:2747,2763,2772` (`StatusTemporaryRedirect`), `go.dev/doc/go1.26`, and live Go 1.27.4 probe (`GET /assets` and `POST /assets` both return `307 /assets/`). | Verified |
| Go 1.25 `http.CrossOriginProtection` (`Sec-Fetch-Site`, `Origin` hostname vs `Host`, safe methods GET/HEAD/OPTIONS) | CORRECT | Verified `go doc net/http.CrossOriginProtection` on Go 1.27.4 and `go.dev/doc/go1.25`; added plain-English CSRF/CORS glosses and clarified "hostname of `Origin`". | Verified |
| Go 1.24 `omitzero`, Go 1.20 `ResponseController`, `ResponseWriter` ~4 KB buffer, `ParseMultipartForm` temp-file cleanup, `ErrAbortHandler`, `http.StatusText(418)` | CORRECT | Verified `go doc net/http.ResponseController`, `go doc net/http.ErrAbortHandler`, `go doc net/http.Request.ParseMultipartForm`, `$GOROOT/src/net/http/server.go:1657-1661,1743-1745` (`conn.bufw` 4 KB, `finishRequest` calls `MultipartForm.RemoveAll()`), and Go 1.27.4 probes (`StatusText(418) == "I'm a teapot"`, `omitzero` + `*string` `omitempty`, `WriteTimeout` vs `SetWriteDeadline`). | Verified |
| `go-chi/chi/v5@v5.5.0` (`r.PathValue`, `middleware.GetHead`, `r.Use` panic after routes, inline group chain) & RFC 6455 handshake accept hash | CORRECT | Verified `github.com/go-chi/chi` v5.5.0 docs/releases and computed `base64(sha1("dGhlIHNhbXBsZSBub25jZQ==258EAFA5-E914-47DA-95CA-C5AB0DC85B11")) == "s3pPLMBiTxaQ9kYGzzhZRbK+xOo="`. | Verified |
| All 9 `<GoPlayground>` programs, Exercises 1–4, `<Lab>` starter & solution | CORRECT | Ran all 9 `<GoPlayground>` blocks and Exercises 1–4 on Go 1.27.4 (all matched printed output verbatim; added real captured output block for `<GoPlayground>` #9 `secureHeaders`). Verified `<Lab>` starter fails 4/5 checks (no `ALL CHECKS PASS`) and solution prints `ALL CHECKS PASS`. | Verified / FIXED |
| Rules without reasons, jargon glosses, stale `RuntimeStage` `hot` highlights | IMPROVED | Added "why" for avoiding `map[string]any` (Stop 2 Step 4) and not buffering multipart uploads in RAM (Stop 6 Step 4); added plain-English glosses for polymorphic payloads, CSRF, CORS, chunked transfer encoding, SSE `retry` units (ms), backpressure, file descriptors, CSP; cleared stale `hot` highlights in 3 RuntimeStages. | FIXED |

---

## Flagged rows (prior audit)

| Claim (as written) | Verdict | Source (quoted) | Proposed fix (NOT applied) |
|---|---|---|---|
| Go 1.22 ServeMux: `"GET /api/accounts/{id}"` matches by method + extracts `{id}` via `r.PathValue`; trailing `{id...}` matches remaining segments; precedence = most specific wins, registration order irrelevant. | CORRECT | go.dev/doc/go1.22: "Registering a handler with a method … restricts invocations … to requests with the given method." / "Wildcards in patterns, like `/items/{id}`, match segments … accessed by calling Request.PathValue" / `/files/{path...}` "matches all the remaining segments" / "the more specific pattern takes precedence … order in which patterns are registered does not matter." | none |
| "Go 1.26 changes … ServeMux's automatic subtree-root redirects … to **307 Temporary Redirect** instead of 301." (intro + Callout + Recap) | CORRECT | go.dev/doc/go1.26: "ServeMux trailing slash redirects now use HTTP status 307 (Temporary Redirect) instead of 301 (Moved Permanently)." | none |
| Callout: "Go 1.25 added `net/http.CrossOriginProtection` … `http.NewCrossOriginProtection()` … `cop.Handler(...)`." (KNOWN-ITEM from task) | CORRECT | go.dev/doc/go1.25: "The new CrossOriginProtection implements protections against Cross-Site Request Forgery (CSRF) …" + pkg.go.dev/net/http: `func NewCrossOriginProtection() *CrossOriginProtection`; methods incl. `Handler(h Handler) Handler`, `AddTrustedOrigin`. | none — the flagged `http.NewCrossOriginProtection` IS the real API name. Constructor and `.Handler()` both verified. |
| `http.MaxBytesReader` caps body and writes the 413 / aborts decode mid-stream | CORRECT (behavioral) | Consistent with net/http MaxBytesReader semantics (wraps Read, errors past the limit). CodeWalk says it "also writes the 413 response for you when tripped" — MaxBytesReader sets a flag/closes; the 413 surfacing is driver/handler-mediated. Minor imprecision, not load-bearing. | Optional: soften "writes the 413 for you" to "trips the limit so your handler returns 413/400." |
| `DisallowUnknownFields()` returns an error on unknown JSON keys (default silently ignores) | CORRECT | encoding/json documented behavior; matches the chapter. | none |
| UnderTheHood: ResponseWriter "backed by a `bufio.Writer` (typically 4 KB)"; flush via `http.Flusher`/`bufio.Writer.Flush`; Go 1.8+ guarantees Flusher for HTTP/1.1 | UNVERIFIABLE (numbers/internals) | No primary fetched for the "4 KB" buffer size or the "Go 1.8+" Flusher guarantee; these are runtime-source/changelog facts. Chapter already hedges ("conceptual model … implementation-defined"). | Keep the existing hedge; optionally drop the precise "4 KB" or mark it "~4 KB, implementation-defined." |
| `http.ResponseController` (Go 1.20+) exposes `Flush()`, `SetReadDeadline()`, `SetWriteDeadline()` and works through wrapped ResponseWriters | CORRECT (version not independently re-fetched) | pkg.go.dev/net/http lists `ResponseController` with `Flush() error`; ResponseController was added in Go 1.20 (widely documented). Version 1.20 not re-confirmed against a fetched release note → treat the "1.20+" as lightly unverified but consistent. | none needed; if strict, hedge the version. |
| `encoding/json/v2` shipped behind `GOEXPERIMENT=jsonv2` in Go 1.25; not default in 1.26 | UNVERIFIABLE (not re-fetched) | Plausible and consistent with the experiment timeline, but no go1.25/go1.26 release note line was fetched specifically for jsonv2. | Lightly hedge ("experimental as of Go 1.25; still behind GOEXPERIMENT in 1.26") — already framed as a forward-look. |
| WebSocket section uses **"coder/websocket"** in prose but imports **`nhooyr.io/websocket`** in all code blocks (and Exercise 5). | OUTDATED / INCONSISTENT | pkg.go.dev/github.com/coder/websocket: "Coder now maintains this project …" — `nhooyr.io/websocket` was moved to `github.com/coder/websocket` (nhooyr maintained 2019–2024; Coder 2024+). The old import path is deprecated. | Update import paths to `github.com/coder/websocket` (and `…/websocket/wsjson`) to match the prose name "coder/websocket". The prose is right; the code import paths are stale. |
| UnderTheHood: WebSocket uses `http.Hijacker`; after 101 the conn leaves net/http control, `WriteTimeout`/`ReadTimeout` no longer apply; HTTP/2 not hijackable; "As of Go 1.26, net/http does not natively support WebSockets over HTTP/2." | CORRECT (mechanism) | Matches documented Hijacker semantics (HTTP/1.1 only) and RFC 6455 framing; the post-upgrade timeout statement is accurate. The "Go 1.26 no native HTTP/2 WS" is a true negative, not independently fetched but uncontested. | none |
| Server hardening: "`http.Server` exposes five timeout fields. None of them have a default." | CORRECT | net/http Server zero-value has no timeouts set (well-documented); ReadHeaderTimeout/ReadTimeout/WriteTimeout/IdleTimeout all default to no limit. | none |
| UnderTheHood: timeouts implemented via `net.Conn.SetDeadline`/`SetReadDeadline`/`SetWriteDeadline`; fire at OS level returning `net.Error` Timeout()==true | CORRECT (mechanism) | Consistent with net/http server implementation model; chapter hedges "conceptual model … subject to change." | none |
| Secure headers (`X-Content-Type-Options: nosniff`, CSP `default-src 'none'`, `X-Frame-Options: DENY`, `Referrer-Policy`) set in middleware before body write | CORRECT | Standard browser-security semantics; headers must precede first Write (frozen on WriteHeader/Write). | none |

## CORRECT (verified, not individually tabled)

`http.Handler`/`HandlerFunc` one-method interface, middleware `func(http.Handler) http.Handler` onion ordering, `Server.Shutdown(ctx)` drains in-flight + refuses new conns, custom `MarshalJSON`/`UnmarshalJSON`, `json.RawMessage` deferred/polymorphic decode, `omitempty` does not omit non-pointer structs / `time.Time` zero value, NDJSON one-object-per-line + `Flush` for streaming, SSE `text/event-stream` + `Last-Event-ID` reconnect, one-goroutine-per-connection model. These align with net/http + encoding/json docs.

**CORRECT count (verified claims): ~22** (11 tabled CORRECT + ~11 swept).

## Worst finding

**OUTDATED/INCONSISTENT import path**: the WebSocket code blocks import `nhooyr.io/websocket` while the prose correctly calls it "coder/websocket." The module moved to `github.com/coder/websocket` (nhooyr.io path deprecated). Readers copy-pasting the code get a deprecated/possibly-unresolvable dependency. Recommend swapping all `nhooyr.io/websocket` imports to `github.com/coder/websocket`.

## Sources fetched
- https://go.dev/doc/go1.22 (ServeMux method+wildcard routing)
- https://go.dev/doc/go1.25 (CrossOriginProtection)
- https://go.dev/doc/go1.26 (ServeMux 307 redirect)
- https://pkg.go.dev/net/http (NewCrossOriginProtection constructor + methods, ResponseController)
- https://pkg.go.dev/github.com/coder/websocket (nhooyr.io → coder rename)

## Tally
- Flagged rows: 14 (1 OUTDATED/INCONSISTENT to fix; 3 UNVERIFIABLE to hedge; 10 CORRECT-but-tabled)
- CORRECT (verified): ~22
- WRONG: 0 · OUTDATED: 1 (websocket import path) · IMPRECISE: 1 (MaxBytesReader "writes 413") · UNVERIFIABLE: 3
- Content file edited: NO (report-only)
