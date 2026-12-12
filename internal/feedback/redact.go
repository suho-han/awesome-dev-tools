package feedback

import (
	"regexp"
	"strings"
)

// Redactor masks values that commonly leak into logs: the home directory and
// user names inside paths, e-mail addresses, and credential-shaped tokens.
// It is best-effort; the user still reviews the bundle before it is sent.
type Redactor struct {
	home string
}

func NewRedactor(home string) *Redactor { return &Redactor{home: home} }

var redactRules = []struct {
	re   *regexp.Regexp
	repl string
}{
	// key=value / key: value pairs whose key names a secret.
	{regexp.MustCompile(`(?i)\b((?:[a-z0-9_]*_)?(?:api[_-]?key|access[_-]?token|refresh[_-]?token|auth[_-]?token|token|secret|password|passwd|cookie|session[_-]?key)["']?\s*[:=]\s*["']?)[^\s"',;]+`), `${1}<redacted>`},
	{regexp.MustCompile(`(?i)\b(authorization["']?\s*[:=]\s*["']?)(?:bearer|basic|token)?\s*[^\s"',;]+`), `${1}<redacted>`},
	{regexp.MustCompile(`(?i)\b(bearer)\s+[A-Za-z0-9._~+/=-]{8,}`), `${1} <redacted>`},
	// Provider-specific token shapes.
	{regexp.MustCompile(`\bsk-[A-Za-z0-9_-]{16,}`), `<redacted-key>`},
	{regexp.MustCompile(`\b(?:gh[pousr]_[A-Za-z0-9]{20,}|github_pat_[A-Za-z0-9_]{20,})`), `<redacted-key>`},
	{regexp.MustCompile(`\bAIza[0-9A-Za-z_-]{30,}`), `<redacted-key>`},
	{regexp.MustCompile(`\bxox[abprs]-[A-Za-z0-9-]{10,}`), `<redacted-key>`},
	{regexp.MustCompile(`\beyJ[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}`), `<redacted-jwt>`},
	// E-mail addresses (account labels, git identities).
	{regexp.MustCompile(`[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}`), `<email>`},
	// User names inside home-directory paths on every platform.
	{regexp.MustCompile(`(?i)([/\\](?:Users|home)[/\\])[^/\\\s"':]+`), `${1}<user>`},
}

// Redact returns text with sensitive values masked.
func (r *Redactor) Redact(text string) string {
	if r != nil && r.home != "" && len(r.home) > 1 {
		text = strings.ReplaceAll(text, r.home, "~")
		if alt := strings.ReplaceAll(r.home, `\`, `/`); alt != r.home {
			text = strings.ReplaceAll(text, alt, "~")
		}
		if alt := strings.ReplaceAll(r.home, `\`, `\\`); alt != r.home {
			text = strings.ReplaceAll(text, alt, "~")
		}
	}
	for _, rule := range redactRules {
		text = rule.re.ReplaceAllString(text, rule.repl)
	}
	return text
}
