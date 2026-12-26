package oauthrange

import (
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

const (
	FlagRedirectTampering = "FLAG{oauth_redirect_tampering_code_theft_7109}"
	FlagMissingState      = "FLAG{oauth_missing_state_csrf_linking_3821}"
)

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func wantsJSON(r *http.Request) bool {
	format := r.URL.Query().Get("format")
	return format == "json" || strings.Contains(r.Header.Get("Accept"), "application/json")
}

func tokenResponse(t *Token) map[string]any {
	return map[string]any{
		"access_token":  t.AccessToken,
		"token_type":    t.TokenType,
		"refresh_token": t.RefreshToken,
		"expires_in":    t.ExpiresIn,
		"scope":         t.Scope,
		"user":          t.User,
	}
}

func RegisterRoutes(mux *http.ServeMux, s *Store) *http.ServeMux {
	// Diagnostic endpoints
	mux.HandleFunc("GET /labs", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{
			"status":  "ready",
			"chapter": 35,
			"title":   "OAuth 2.1 & OpenID Connect: Flows, Redirect Matching, and PKCE",
			"challenges": []map[string]string{
				{
					"id":          "redirect",
					"title":       "Redirect URI Prefix Tampering -> Authorization Code Exfiltration",
					"description": "v0 /authorize matches redirect_uri by prefix, so https://app.meridian.bank.attacker.evil passes. The endpoint responds with a real 302 whose Location carries the code to the attacker host; steal the code and redeem it at /v0/token (no PKCE, code reusable).",
				},
				{
					"id":          "csrf",
					"title":       "Missing State & CSRF Account Linking",
					"description": "v0 /callback links an external OAuth identity to the victim session without issuing or verifying any state. v1 generates a fresh state per session, stores it in an HttpOnly cookie, and compares it in constant time.",
				},
			},
			"endpoints": map[string]string{
				"v0_authorize": "GET /v0/authorize?client_id=meridian-mobile-app&response_type=code&redirect_uri=...  (real 302; ?format=json for PoC diagnostics)",
				"v0_token":     "POST /v0/token  (authorization_code | refresh_token; PKCE never enforced, code reusable, no rotation)",
				"v0_callback":  "POST /v0/callback  (links without any state verification)",
				"v1_authorize": "GET /v1/authorize  (exact redirect match, PKCE S256 required, per-session state cookie)",
				"v1_token":     "POST /v1/token  (PKCE S256 enforced, single-use codes, refresh rotation + reuse detection)",
				"v1_callback":  "POST /v1/callback  (validates state against the oauth_state cookie, redeems the code)",
			},
		})
	})

	mux.HandleFunc("POST /reset", func(w http.ResponseWriter, r *http.Request) {
		s.Reset()
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{
			"status":  "reset",
			"message": "OAuth client store, authorization codes, and token families reset to default state",
		})
	})

	mux.HandleFunc("GET /verify", func(w http.ResponseWriter, r *http.Request) {
		lab := r.URL.Query().Get("lab")
		flag := r.URL.Query().Get("flag")

		w.Header().Set("Content-Type", "application/json")
		switch lab {
		case "redirect":
			if flag == FlagRedirectTampering {
				json.NewEncoder(w).Encode(map[string]any{
					"lab":     "redirect",
					"solved":  true,
					"message": "Challenge solved! Leaky redirect_uri prefix matching exploited.",
				})
				return
			}
		case "csrf":
			if flag == FlagMissingState {
				json.NewEncoder(w).Encode(map[string]any{
					"lab":     "csrf",
					"solved":  true,
					"message": "Challenge solved! Missing state parameter allowed CSRF account linking.",
				})
				return
			}
		}

		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]any{
			"lab":    lab,
			"solved": false,
			"error":  "invalid flag for challenge",
		})
	})

	// ── CHAPTER 35: REDIRECT URI TAMPERING (VULNERABLE V0) ────
	// Leaky v0: prefix matching instead of exact comparison. The endpoint is a
	// REAL authorization endpoint: it replies with a 302 whose Location is the
	// client's redirect_uri carrying code + state — so a tampered URI really
	// ships the code to the attacker host. ?format=json mirrors what was sent
	// (range diagnostics for the PoC; the flag is included when, and only when,
	// the redirect actually lands on an attacker host).
	mux.HandleFunc("GET /v0/authorize", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		clientID := q.Get("client_id")
		redirectURI := q.Get("redirect_uri")
		responseType := q.Get("response_type")
		state := q.Get("state")
		challenge := q.Get("code_challenge")
		method := q.Get("code_challenge_method")

		if _, exists := s.GetClient(clientID); !exists {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "unauthorized_client"})
			return
		}
		if responseType != "code" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "unsupported_response_type"})
			return
		}

		// BUG: prefix match allows https://app.meridian.bank.attacker.evil/...
		registeredBase := "https://app.meridian.bank"
		if !strings.HasPrefix(redirectURI, registeredBase) {
			writeJSON(w, http.StatusBadRequest, map[string]string{
				"error":   "invalid_redirect_uri",
				"message": "redirect_uri must start with the registered base (prefix matching is the flaw)",
			})
			return
		}

		code, err := s.CreateCode(clientID, redirectURI, "alice@meridian.bank", challenge, method, state)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "server_error"})
			return
		}

		u, err := url.Parse(redirectURI)
		isAttackerHost := err == nil && u.Hostname() != "app.meridian.bank"
		redirectTarget := fmt.Sprintf("%s?code=%s&state=%s", redirectURI, url.QueryEscape(code), url.QueryEscape(state))

		if wantsJSON(r) {
			resp := map[string]any{
				"status":         "redirect_issued",
				"http_status":    http.StatusFound,
				"location":       redirectTarget,
				"code":           code,
				"state":          state,
				"victim_user":    "alice@meridian.bank",
				"is_exfiltrated": isAttackerHost,
				"note":           "diagnostics mirror: the default response is a real 302 with this exact Location",
			}
			if isAttackerHost {
				resp["alert"] = "Vulnerability triggered: authorization code redirected to attacker-controlled domain!"
				resp["flag"] = FlagRedirectTampering
			}
			writeJSON(w, http.StatusOK, resp)
			return
		}

		w.Header().Set("Location", redirectTarget)
		w.WriteHeader(http.StatusFound)
	})

	// ── CHAPTER 35: EXACT MATCH REDIRECT (FIXED V1) ───────────
	// Fixed v1: OAuth 2.1 exact-match comparison + mandatory PKCE S256 + a
	// fresh per-session state value bound to an HttpOnly cookie.
	mux.HandleFunc("GET /v1/authorize", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		clientID := q.Get("client_id")
		redirectURI := q.Get("redirect_uri")
		responseType := q.Get("response_type")
		challenge := q.Get("code_challenge")
		method := q.Get("code_challenge_method")

		client, exists := s.GetClient(clientID)
		if !exists {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "unauthorized_client"})
			return
		}
		if responseType != "code" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "unsupported_response_type"})
			return
		}

		// OAuth 2.1 Defense: EXACT string comparison against client.RedirectURI
		if subtle.ConstantTimeCompare([]byte(redirectURI), []byte(client.RedirectURI)) != 1 {
			writeJSON(w, http.StatusBadRequest, map[string]any{
				"error":      "invalid_request",
				"detail":     "redirect_uri does not match registered URI character for character",
				"registered": client.RedirectURI,
				"presented":  redirectURI,
				"defense":    "OAuth 2.1 mandates exact string matching to defeat redirect tampering",
			})
			return
		}

		// OAuth 2.1 Defense: PKCE is mandatory for the authorization code flow.
		if challenge == "" {
			writeJSON(w, http.StatusBadRequest, map[string]any{
				"error":   "invalid_request",
				"detail":  "PKCE required: code_challenge is missing",
				"defense": "OAuth 2.1 requires PKCE; a stolen code is useless without the verifier",
			})
			return
		}
		if method != "S256" {
			writeJSON(w, http.StatusBadRequest, map[string]any{
				"error":   "invalid_request",
				"detail":  "code_challenge_method must be S256 ('plain' is forbidden)",
				"defense": "S256 binds the secret verifier to the challenge by SHA-256",
			})
			return
		}

		state, err := NewState()
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "server_error"})
			return
		}

		code, err := s.CreateCode(clientID, client.RedirectURI, "alice@meridian.bank", challenge, method, state)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "server_error"})
			return
		}

		// Per-session cryptographic state, delivered as an HttpOnly cookie and
		// echoed in the redirect. /v1/callback compares the two in constant
		// time; an attacker-triggered callback has neither the cookie nor the
		// matching value.
		http.SetCookie(w, &http.Cookie{
			Name:     "oauth_state",
			Value:    state,
			Path:     "/",
			HttpOnly: true,
			SameSite: http.SameSiteLaxMode,
		})

		location := fmt.Sprintf("%s?code=%s&state=%s", client.RedirectURI, url.QueryEscape(code), url.QueryEscape(state))
		w.Header().Set("Location", location)
		w.WriteHeader(http.StatusFound)
	})

	// ── CHAPTER 35: TOKEN ENDPOINT (VULNERABLE V0) ────────────
	// Leaky v0 /token: PKCE is never verified, the authorization code is
	// reusable, and refresh tokens never rotate (replay is never detected).
	mux.HandleFunc("POST /v0/token", func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_request"})
			return
		}
		grant := r.FormValue("grant_type")
		clientID := r.FormValue("client_id")
		if _, ok := s.GetClient(clientID); !ok {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid_client"})
			return
		}

		switch grant {
		case "authorization_code":
			code := r.FormValue("code")
			redirectURI := r.FormValue("redirect_uri")
			verifier := r.FormValue("code_verifier")

			tok, reused, err := s.RedeemCodeLenient(code, clientID, redirectURI, verifier)
			if err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid_grant", "error_description": err.Error()})
				return
			}
			resp := tokenResponse(tok)
			resp["pkce_enforced"] = false
			resp["code_single_use"] = false
			resp["code_reused"] = reused
			resp["note"] = "v0: code_verifier is never checked and the authorization code can be redeemed again and again"
			writeJSON(w, http.StatusOK, resp)

		case "refresh_token":
			rt := r.FormValue("refresh_token")
			tok, err := s.RefreshLenient(rt, clientID)
			if err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid_grant", "error_description": err.Error()})
				return
			}
			resp := tokenResponse(tok)
			resp["refresh_rotated"] = false
			resp["reuse_detected"] = false
			resp["note"] = "v0: the refresh token never rotates; replaying it is never detected"
			writeJSON(w, http.StatusOK, resp)

		default:
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "unsupported_grant_type"})
		}
	})

	// ── CHAPTER 35: TOKEN ENDPOINT (FIXED V1) ─────────────────
	// Strict v1 /token: PKCE S256 verified, codes single-use, refresh rotation
	// with reuse detection revoking the whole token family.
	mux.HandleFunc("POST /v1/token", func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_request"})
			return
		}
		grant := r.FormValue("grant_type")
		clientID := r.FormValue("client_id")
		if _, ok := s.GetClient(clientID); !ok {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid_client"})
			return
		}

		switch grant {
		case "authorization_code":
			code := r.FormValue("code")
			redirectURI := r.FormValue("redirect_uri")
			verifier := r.FormValue("code_verifier")

			tok, err := s.RedeemCodeStrict(code, clientID, redirectURI, verifier)
			if err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid_grant", "error_description": err.Error()})
				return
			}
			resp := tokenResponse(tok)
			resp["pkce_enforced"] = true
			resp["code_single_use"] = true
			writeJSON(w, http.StatusOK, resp)

		case "refresh_token":
			rt := r.FormValue("refresh_token")
			tok, err := s.RefreshStrict(rt, clientID)
			if err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid_grant", "error_description": err.Error()})
				return
			}
			resp := tokenResponse(tok)
			resp["refresh_rotated"] = true
			resp["reuse_detected"] = false
			writeJSON(w, http.StatusOK, resp)

		default:
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "unsupported_grant_type"})
		}
	})

	// ── CHAPTER 35: CSRF ACCOUNT LINKING (VULNERABLE V0) ──────
	// Leaky v0 /callback: the server never issued or stored a state value, so
	// it has nothing to compare against — every callback is accepted and the
	// external identity is linked to the victim session. That is the CSRF:
	// an attacker can make the victim's browser complete the attacker's OAuth
	// flow and bind the attacker's identity to the victim account.
	mux.HandleFunc("POST /v0/callback", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Code          string `json:"code"`
			State         string `json:"state"`
			AttackerOAuth string `json:"attacker_oauth_sub"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_json"})
			return
		}

		externalSub := req.AttackerOAuth
		if externalSub == "" {
			externalSub = "attacker-oauth-sub-88201"
		}

		resp := map[string]any{
			"status":          "account_linked",
			"linked":          true,
			"user":            "alice@meridian.bank",
			"linked_identity": externalSub,
			"state_verified":  false,
			"state_presented": req.State,
			"flag":            FlagMissingState,
			"note":            "v0 never issues or stores state, so nothing can be verified: every callback links",
		}
		if req.State == "" {
			resp["alert"] = "CSRF exploited: external OAuth account linked to the victim session with no state parameter at all!"
		} else {
			resp["alert"] = "CSRF exploited: the supplied state was accepted without any verification (the server never issued it)."
		}
		writeJSON(w, http.StatusOK, resp)
	})

	// Fixed v1: enforces cryptographic state validation against the session
	// cookie set by /v1/authorize, then (when the callback carries the code)
	// redeems it with the strict single-use + PKCE exchange.
	mux.HandleFunc("POST /v1/callback", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Code         string `json:"code"`
			State        string `json:"state"`
			CodeVerifier string `json:"code_verifier"`
			ClientID     string `json:"client_id"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_json"})
			return
		}

		cookie, cookieErr := r.Cookie("oauth_state")
		if cookieErr != nil || req.State == "" || cookie == nil ||
			subtle.ConstantTimeCompare([]byte(req.State), []byte(cookie.Value)) != 1 {
			writeJSON(w, http.StatusForbidden, map[string]any{
				"error":   "csrf_detected",
				"detail":  "state parameter is missing or does not match the oauth_state session cookie issued by /v1/authorize",
				"defense": "a fresh cryptographic state value is bound to the session cookie and compared in constant time",
			})
			return
		}

		// Consume the state: one callback per authorization request.
		http.SetCookie(w, &http.Cookie{
			Name:     "oauth_state",
			Value:    "",
			Path:     "/",
			HttpOnly: true,
			MaxAge:   -1,
			SameSite: http.SameSiteLaxMode,
		})

		if req.Code != "" {
			clientID := req.ClientID
			if clientID == "" {
				writeJSON(w, http.StatusBadRequest, map[string]any{
					"error":  "invalid_request",
					"detail": "client_id is required to redeem the authorization code carried by the callback",
				})
				return
			}
			client, ok := s.GetClient(clientID)
			if !ok {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "unauthorized_client"})
				return
			}
			tok, err := s.RedeemCodeStrict(req.Code, clientID, client.RedirectURI, req.CodeVerifier)
			if err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid_grant", "error_description": err.Error()})
				return
			}
			resp := tokenResponse(tok)
			resp["status"] = "callback_verified"
			resp["state_verified"] = true
			writeJSON(w, http.StatusOK, resp)
			return
		}

		writeJSON(w, http.StatusOK, map[string]any{
			"status":         "callback_verified",
			"user":           "alice@meridian.bank",
			"state_verified": true,
		})
	})

	return mux
}
