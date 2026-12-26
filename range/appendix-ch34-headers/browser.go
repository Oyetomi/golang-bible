package headersrange

import (
	"regexp"
	"strings"
)

// This file implements the range's simulated browser: a CSP-enforcing script
// executor. It exists so the CSP lab is honest — the flag is revealed only when
// the deployed policy would let an attacker-injected script actually execute,
// not printed into the page source.
//
// Scope note: the model evaluates <script> elements (inline scripts with or
// without a nonce). Event-handler attributes (onerror=...) and javascript: URLs
// are not modeled.

// ScriptPolicy is the script-src directive parsed from a CSP header.
type ScriptPolicy struct {
	Directive    string   `json:"directive"`
	UnsafeInline bool     `json:"unsafe_inline"`
	Nonce        string   `json:"nonce,omitempty"`
	HasNonce     bool     `json:"has_nonce"`
	Sources      []string `json:"sources,omitempty"`
}

var scriptSrcRe = regexp.MustCompile(`(?i)script-src([^;]*)`)

// ParseScriptPolicy extracts the script-src directive from a CSP header.
func ParseScriptPolicy(csp string) ScriptPolicy {
	m := scriptSrcRe.FindStringSubmatch(csp)
	if m == nil {
		return ScriptPolicy{}
	}
	policy := ScriptPolicy{Directive: strings.TrimSpace("script-src" + m[1])}
	for _, tok := range strings.Fields(m[1]) {
		// CSP tokens are single-quoted: 'unsafe-inline', 'nonce-…', 'self'.
		norm := strings.Trim(tok, "'")
		switch {
		case strings.EqualFold(norm, "unsafe-inline"):
			policy.UnsafeInline = true
		case strings.HasPrefix(strings.ToLower(norm), "nonce-"):
			policy.HasNonce = true
			policy.Nonce = norm[len("nonce-"):]
		default:
			policy.Sources = append(policy.Sources, tok)
		}
	}
	return policy
}

var (
	scriptTagRe = regexp.MustCompile(`(?is)<script\b([^>]*)>(.*?)</script>`)
	nonceAttrRe = regexp.MustCompile(`(?i)\bnonce\s*=\s*("([^"]*)"|'([^']*)')`)
	srcAttrRe   = regexp.MustCompile(`(?i)\bsrc\s*=`)
)

// ScriptDecision is what the simulated browser did with one <script> element.
type ScriptDecision struct {
	Inline      bool   `json:"inline"`
	Nonce       string `json:"nonce,omitempty"`
	FromInject  bool   `json:"from_inject"`
	Executed    bool   `json:"executed"`
	Reason      string `json:"reason"`
	CodePreview string `json:"code_preview,omitempty"`
}

// BrowserReport is the simulated browser's evaluation of one document.
type BrowserReport struct {
	Policy                 ScriptPolicy     `json:"policy"`
	Scripts                []ScriptDecision `json:"scripts"`
	ExecutedCount          int              `json:"executed_count"`
	BlockedCount           int              `json:"blocked_count"`
	AttackerScriptExecuted bool             `json:"attacker_script_executed"`
}

// EvaluateScripts runs the browser's CSP enforcement over an HTML document.
//
// Rules (matching how browsers enforce CSP for inline scripts):
//   - a script whose nonce attribute matches the policy nonce executes once,
//     provided the nonce is still valid; the nonce is then consumed
//     (single use), so the same nonce cannot run a second script;
//   - otherwise 'unsafe-inline' permits the script only when the directive
//     contains no nonce at all (a nonce in the directive disables
//     'unsafe-inline', exactly as browsers do);
//   - everything else is blocked.
//
// consume reports whether a nonce is valid and atomically marks it used.
func EvaluateScripts(policy ScriptPolicy, body, inject string, consume func(string) bool) BrowserReport {
	report := BrowserReport{Policy: policy}
	for _, m := range scriptTagRe.FindAllStringSubmatch(body, -1) {
		attrs, code := m[1], m[2]
		d := ScriptDecision{
			Inline:      !srcAttrRe.MatchString(attrs),
			Nonce:       nonceFromAttrs(attrs),
			CodePreview: previewCode(code),
		}
		if strings.TrimSpace(inject) != "" && strings.TrimSpace(code) != "" && strings.Contains(inject, code) {
			d.FromInject = true
		}

		switch {
		case d.Nonce != "" && policy.HasNonce && d.Nonce == policy.Nonce:
			if consume(d.Nonce) {
				d.Executed = true
				d.Reason = "nonce matched the policy nonce and was still valid; consumed as single-use"
			} else {
				d.Reason = "nonce matched but had already been consumed (single-use); replay blocked"
			}
		case policy.UnsafeInline && !policy.HasNonce:
			d.Executed = true
			d.Reason = "'unsafe-inline' allows inline scripts (the directive contains no nonce)"
		case policy.UnsafeInline && policy.HasNonce:
			d.Reason = "'unsafe-inline' is ignored because the directive contains a nonce; script has no matching nonce"
		default:
			d.Reason = "blocked: no matching nonce and 'unsafe-inline' is not allowed"
		}

		if d.Executed {
			report.ExecutedCount++
			if d.FromInject {
				report.AttackerScriptExecuted = true
			}
		} else {
			report.BlockedCount++
		}
		report.Scripts = append(report.Scripts, d)
	}
	return report
}

func nonceFromAttrs(attrs string) string {
	m := nonceAttrRe.FindStringSubmatch(attrs)
	if m == nil {
		return ""
	}
	if m[2] != "" {
		return m[2]
	}
	return m[3]
}

func previewCode(code string) string {
	c := strings.Join(strings.Fields(code), " ")
	if len(c) > 80 {
		c = c[:80] + "…"
	}
	return c
}
