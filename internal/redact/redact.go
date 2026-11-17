// Package redact masks credentials before text leaves the machine.
//
// It is best effort: it catches well-known token formats and obvious
// "key = value" assignments, not every possible secret. A URL password
// holding a raw "/" or "@" (not percent-encoded) is not recognised.
package redact

import "regexp"

type rule struct {
	kind string
	re   *regexp.Regexp
	// group is the capture group to mask; 0 masks the whole match.
	group int
}

var rules = []rule{
	{"private-key", regexp.MustCompile(`(?s)-----BEGIN [A-Z ]*PRIVATE KEY( BLOCK)?-----.*?(-----END [A-Z ]*PRIVATE KEY( BLOCK)?-----|\z)`), 0},
	{"anthropic-key", regexp.MustCompile(`\bsk-ant-[A-Za-z0-9_-]{20,}`), 0},
	{"openai-key", regexp.MustCompile(`\bsk-(proj-)?[A-Za-z0-9_-]{32,}`), 0},
	{"github-token", regexp.MustCompile(`\b(gh[pousr]_[A-Za-z0-9]{30,}|github_pat_[A-Za-z0-9_]{30,})`), 0},
	{"gitlab-token", regexp.MustCompile(`\bglpat-[A-Za-z0-9_-]{20,}`), 0},
	{"slack-token", regexp.MustCompile(`\bxox[abeoprs]-[A-Za-z0-9-]{10,}`), 0},
	{"aws-access-key", regexp.MustCompile(`\b(AKIA|ASIA)[0-9A-Z]{16}\b`), 0},
	{"google-api-key", regexp.MustCompile(`\bAIza[0-9A-Za-z_-]{35}\b`), 0},
	{"stripe-key", regexp.MustCompile(`\b[sr]k_(live|test)_[A-Za-z0-9]{20,}`), 0},
	{"jwt", regexp.MustCompile(`\beyJ[A-Za-z0-9_-]{8,}\.eyJ[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}`), 0},
	{"bearer", regexp.MustCompile(`(?i)\b(?:bearer|basic)\s+([A-Za-z0-9._~+/=-]{20,})`), 1},
	{"url-password", regexp.MustCompile(`[a-zA-Z][a-zA-Z0-9+.-]*://[^\s:/@]+:([^\s@/]+)@`), 1},
	{"assignment", regexp.MustCompile(`(?i)\b[A-Za-z0-9_.-]*(?:password|passwd|secret|token|api[_-]?key|access[_-]?key|private[_-]?key)(?:_[A-Za-z0-9]+)*["']?\s*[:=]\s*["']?([^\s"',;]{8,})`), 1},
}

// Text returns s with every detected secret replaced by "[REDACTED:<kind>]",
// and the number of replacements made.
func Text(s string) (string, int) {
	n := 0
	for _, r := range rules {
		s = replace(s, r, &n)
	}
	return s, n
}

func replace(s string, r rule, n *int) string {
	locs := r.re.FindAllStringSubmatchIndex(s, -1)
	if len(locs) == 0 {
		return s
	}
	mask := "[REDACTED:" + r.kind + "]"
	out := make([]byte, 0, len(s))
	last := 0
	for _, loc := range locs {
		start, end := loc[2*r.group], loc[2*r.group+1]
		if start < 0 || start < last {
			continue
		}
		// Do not mask a value a previous rule already masked.
		if len(s[start:end]) >= 10 && s[start:start+10] == "[REDACTED:" {
			continue
		}
		out = append(out, s[last:start]...)
		out = append(out, mask...)
		last = end
		*n++
	}
	out = append(out, s[last:]...)
	return string(out)
}
