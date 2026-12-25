package output

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

// Redact filters untrusted text before it reaches a terminal or a log.
func Redact(s string) string {
	// Check for required characters before running each pattern.
	// ReplaceAllString copies the entire input even when nothing matches.
	replace := func(possible bool, pattern *regexp.Regexp, replacement string) {
		if possible && pattern.MatchString(s) {
			s = pattern.ReplaceAllString(s, replacement)
		}
	}

	// Match the text that will actually be printed. Remove whole ANSI sequences
	// first because a color parameter can contain a credential delimiter.
	if strings.ContainsFunc(s, func(r rune) bool { return r != '\t' && r != '\n' && unicode.IsControl(r) }) {
		replace(strings.ContainsAny(s, "\x1b\u009b\u009d"), ansi, "")
		// A dropped control may be the only word break next to a credential.
		replace(true, beforeValue, "${1} ${2}")
		replace(true, beforeName, "${1} ${2}")
		replace(true, controls, "")
	}
	replace(strings.Contains(s, "-----BEGIN "), privateKey, mask)
	replace(strings.Contains(s, "ssh-") || strings.Contains(s, "ecdsa-") || strings.Contains(s, "sk-"), publicKey, mask)
	replace(strings.Contains(s, "://") && strings.Contains(s, "@"), userinfo, "${1}"+mask+"@")
	assignmentPossible := strings.ContainsAny(s, ":=") || strings.Contains(s, "--")
	if assignmentPossible || strings.ContainsAny(s, "Bb") && strings.ContainsAny(s, " \t") {
		// Include the long s in the regexp's Unicode case fold. ToLower already maps K to k.
		lower := strings.ReplaceAll(strings.ToLower(s), "ſ", "s")
		replace(strings.Contains(lower, "authorization") || strings.Contains(lower, "cookie"), header, "${1}: "+mask)
		replace(strings.Contains(lower, "bearer") || strings.Contains(lower, "basic"), authorization, "${1} "+mask)
		replace(assignmentPossible && hasCredential(lower), assignment, "${1}"+mask)
	}
	replace(strings.Contains(s, "_") || strings.Contains(s, "sk-"), knownToken, mask)
	return s
}

// Each alternative in credentialName must contain at least one of these fragments.
func hasCredential(lower string) bool {
	return strings.Contains(lower, "pass") || strings.Contains(lower, "token") || strings.Contains(lower, "secret") ||
		strings.Contains(lower, "key") || strings.Contains(lower, "credential") ||
		strings.Contains(lower, "authorization") || strings.Contains(lower, "cookie")
}

// QuoteCommand quotes argv, masks values after sensitive options, and filters the line.
func QuoteCommand(argv []string) string {
	argv = slices.Clone(argv)
	for i, arg := range argv {
		// The rest of this argument is one value, even when it contains spaces.
		argv[i] = wholeAssignment.ReplaceAllString(arg, "${1}"+mask)
	}
	line := fmt.Sprintf("%q", argv)
	line = quotedOption.ReplaceAllString(line, `${1}"`+mask+`"`)
	return Redact(line)
}

const control = `[\x00-\x08\x0b-\x1f\x7f-\x9f]+` // Keep tabs and newlines.
const headerName = `(?:proxy-)?authorization|(?:set-)?cookie`
const scheme = `Bearer|Basic`
const mask = "[redacted]"
const credentialName = `(?:password|passwd|passphrase|token|secret|api[_-]?key|private[_-]?key|access[_-]?key(?:[_-]?id)?|credential|authorization|cookie)`
const sensitive = `(?i)(?:[\w.-]*?` + credentialName + `s?)`

var (
	ansi = regexp.MustCompile(`(?:\x1b\[|\x9b)[0-?]*[ -/]*[@-~]|` +
		`(?:\x1b\]|\x9d)[^\x07\x1b\x9c\n]*(?:\x07|\x1b\\|\x9c)`)
	controls    = regexp.MustCompile(control)
	beforeValue = regexp.MustCompile(`(?i)(--` + sensitive + `|\b(?:` + scheme + `))` + control + `(?:[\w.-]+[ \t]*[:=][ \t]*)?([^\s=:])`)
	beforeName  = regexp.MustCompile(`(?i)(\w)` + control +
		`((?:` + headerName + `)[ \t]*:|(?:` + scheme + `)[ \t]|ssh-|ecdsa-|sk-|gh[pousr]_|github_pat_)`)

	wholeAssignment = regexp.MustCompile(`(?s)^(` + sensitive + `=).+$`)

	quotedOption  = regexp.MustCompile(`("--?` + sensitive + `" )"(?:\\.|[^"\\])*"`)
	privateKey    = regexp.MustCompile(`(?s)-----BEGIN [A-Z0-9 -]*PRIVATE KEY-----.*?(?:-----END [A-Z0-9 -]*PRIVATE KEY-----|$)`)
	publicKey     = regexp.MustCompile(`\b(?:ssh-|ecdsa-|sk-)[\w@.-]+[ \t]+[A-Za-z0-9+/=]+[^\r\n]*`)
	userinfo      = regexp.MustCompile(`(?i)(\b[a-z][a-z0-9+.-]*://)[^\s/?#]+@`)
	authorization = regexp.MustCompile(`(?i)\b(` + scheme + `)[ \t]+[^\s,;]+`)
	header        = regexp.MustCompile(`(?i)\b(` + headerName + `)[ \t]*:[^\n]*`)
	assignment    = regexp.MustCompile(`(\b` + sensitive + `\b["']?\s*[:=]\s*|--` + sensitive + `\s+(?:[:=]\s*)?)(?:"(?:\\.|[^"\\])*"|'(?:\\.|[^'\\])*'|[^\s,;&]+)`)
	knownToken    = regexp.MustCompile(`\b(?:gh[pousr]_[\w]{12,}|github_pat_[\w]+|sk-[A-Za-z0-9_-]{16,})`)
)
