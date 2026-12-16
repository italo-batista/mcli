// Package history sanitizes command lines and persists the local, append-only
// command history used for personalization. Nothing in this package ever leaves
// the user's machine.
package history

import "regexp"

// Redacted replaces secret values.
const Redacted = "<redacted>"

const quotedOrBare = `('[^']*'|"[^"]*"|[^\s'"]+)`

type rule struct {
	re   *regexp.Regexp
	repl string
}

// rules are applied in order. All patterns are RE2 (linear time).
var rules = []rule{
	// Authorization headers: "Authorization: Bearer xyz".
	{regexp.MustCompile(`(?i)(authorization:\s*(?:bearer|basic|token|digest)\s+)[^\s'"]+`), "${1}" + Redacted},
	// URL userinfo: scheme://user:pass@host.
	{regexp.MustCompile(`(?i)([a-z][a-z0-9+.-]*://[^/\s:@]+:)[^@\s/]+@`), "${1}" + Redacted + "@"},
	// Secret-looking flags with a separate value: --password x, --token x, --api-key x.
	{regexp.MustCompile(`(?i)((?:^|\s)--?[a-z0-9-]*(?:password|passwd|token|secret|api-?key|passphrase|credential)[a-z0-9-]*\s+)` + quotedOrBare), "${1}" + Redacted},
	// Registry logins: docker/podman/helm login ... -p value.
	{regexp.MustCompile(`(?i)(\blogin\b[^\n]*?\s-p\s+)` + quotedOrBare), "${1}" + Redacted},
	// redis-cli -a value, openssl -k/-pass value.
	{regexp.MustCompile(`(?i)(\bredis-cli\b[^\n]*?\s-a\s+)` + quotedOrBare), "${1}" + Redacted},
	{regexp.MustCompile(`(?i)(\bopenssl\b[^\n]*?\s-(?:k|pass)\s+)` + quotedOrBare), "${1}" + Redacted},
	// KEY=VALUE where KEY looks sensitive (env assignments, --flag=value, literals).
	{regexp.MustCompile(`(?i)\b([A-Za-z0-9_.-]*(?:pass|pwd|token|secret|key|auth|credential)[A-Za-z0-9_.-]*=)` + quotedOrBare), "${1}" + Redacted},
	// Well-known token shapes.
	{regexp.MustCompile(`\bgh[pousr]_[A-Za-z0-9]{20,}\b`), Redacted},
	{regexp.MustCompile(`\bAKIA[0-9A-Z]{16}\b`), Redacted},
	{regexp.MustCompile(`\bxox[abposr]-[A-Za-z0-9-]{10,}`), Redacted},
	{regexp.MustCompile(`\bnpm_[A-Za-z0-9]{16,}\b`), Redacted},
	{regexp.MustCompile(`\beyJ[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+`), Redacted},
	// Long hex strings (hashes, API keys).
	{regexp.MustCompile(`\b[0-9a-fA-F]{32,}\b`), Redacted},
}

var longToken = regexp.MustCompile(`[A-Za-z0-9+/_-]{40,}={0,2}`)
var hasDigit = regexp.MustCompile(`[0-9]`)
var hasUpper = regexp.MustCompile(`[A-Z]`)
var hasLower = regexp.MustCompile(`[a-z]`)

// Sanitize replaces common secret patterns in a command line with Redacted.
// It is applied before anything is persisted or logged.
func Sanitize(line string) string {
	for _, r := range rules {
		line = r.re.ReplaceAllString(line, r.repl)
	}
	// High-entropy base64-like blobs: long and mixing digits, upper and lower case.
	return longToken.ReplaceAllStringFunc(line, func(s string) string {
		if hasDigit.MatchString(s) && hasUpper.MatchString(s) && hasLower.MatchString(s) {
			return Redacted
		}
		return s
	})
}
