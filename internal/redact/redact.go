// Package redact masks common secrets in text before it is shown or sent
// anywhere. It is best effort and must not be the only line of defence.
package redact

import (
	"regexp"
	"strings"
)

const mask = "[REDACTED]"

// secretKey matches the name of a setting whose value is a secret. "pass" counts
// only as a whole word or a suffix (DB_PASS), never inside "bypass".
const secretKey = `(?:[\w.-]*(?:password|passwd|pwd|secret|token|api[_-]?key|access[_-]?key|private[_-]?key|credential)[\w.-]*|(?:[\w.-]*[_.-])?pass)`

// quoted is a value in quotes, which may contain spaces.
const quoted = `"(?:[^"\\\n]|\\.)+"|'[^'\n]+'`

var rules = []struct {
	re   *regexp.Regexp
	repl string
}{
	// PEM private key headers
	{regexp.MustCompile(`-----BEGIN [A-Z ]*PRIVATE KEY-----`), "-----BEGIN PRIVATE KEY----- " + mask},
	// Authorization headers and bearer tokens
	{regexp.MustCompile(`(?i)\b(authorization["']?\s*[:=]\s*["']?(?:bearer|basic|token|apikey)\s+)[A-Za-z0-9._~+/=-]+`), "${1}" + mask},
	{regexp.MustCompile(`(?i)\b(bearer\s+)[A-Za-z0-9._~+/=-]{12,}`), "${1}" + mask},
	// tokens recognisable by themselves: AWS, GitHub, OpenShift, Slack, "sk-" API keys
	{regexp.MustCompile(`\b(AKIA|ASIA)[A-Z0-9]{16}\b`), mask},
	{regexp.MustCompile(`\bgh[pousr]_[A-Za-z0-9]{30,}\b`), mask},
	{regexp.MustCompile(`\bgithub_pat_[A-Za-z0-9_]{22,}`), mask},
	{regexp.MustCompile(`\bsha256~[A-Za-z0-9_-]{20,}`), mask},
	{regexp.MustCompile(`\bxox[abprs]-[A-Za-z0-9-]{10,}`), mask},
	{regexp.MustCompile(`\bsk-[A-Za-z0-9_-]{20,}`), mask},
	// JWTs
	{regexp.MustCompile(`\beyJ[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}\b`), mask},
	// credentials inside URLs: scheme://user:pass@host, the user may be empty and
	// the password may contain "@"
	{regexp.MustCompile(`(\b[a-z][a-z0-9+.-]*://[^\s/:@"']*:)[^\s/"']+(@)`), "${1}" + mask + "${2}"},
}

// The rules for "name = value". Group 1 is what stays, group 2 the value.
var (
	quotedValue = regexp.MustCompile(`(?i)(\b` + secretKey + `["']?\s*[:=]\s*)(` + quoted + `)`)
	flagValue   = regexp.MustCompile(`(?i)(--(?:[\w-]*(?:password|passwd|secret|token|api-?key)[\w-]*|(?:[\w-]*-)?pass)[ \t]+)(` + quoted + `|[^\s"',;&-][^\s"',;&]*)`)
	// A colon must follow the name directly: Kubernetes writes prose such as
	// `volume "x-token" : secret "y" not found`.
	plainValue = regexp.MustCompile(`(?i)(\b` + secretKey + `["']?(?::|[ \t]*=)[ \t]*["']?)([^\s"',;&]+)`)
)

// proseWords follow "secret: " or "token: " in error messages and are not values.
var proseWords = map[string]bool{}

func init() {
	for _, w := range strings.Fields("a an the is was not no secret secrets unable failed failure error invalid missing expired forbidden cannot could couldn signature context timed post get references refusing only log run check see please it this for and or of to in from on at name type data value") {
		proseWords[w] = true
	}
}

// replaceValue masks the value group of re, keeping the quotes around it.
func replaceValue(re *regexp.Regexp, s string, keep func(before, value string) bool) string {
	return re.ReplaceAllStringFunc(s, func(m string) string {
		g := re.FindStringSubmatch(m)
		before, value := g[1], g[2]
		if keep != nil && keep(before, value) {
			return m
		}
		if q := value[0]; q == '"' || q == '\'' {
			return before + string(q) + mask + string(q)
		}
		return before + mask
	})
}

// Line masks secrets in text.
func Line(s string) string {
	for _, r := range rules {
		s = r.re.ReplaceAllString(s, r.repl)
	}
	s = replaceValue(quotedValue, s, nil)
	s = replaceValue(flagValue, s, func(_, v string) bool { return proseWords[strings.ToLower(v)] })
	return replaceValue(plainValue, s, func(before, v string) bool {
		return strings.HasSuffix(strings.TrimRight(before, " \t\"'"), ":") && proseWords[strings.ToLower(strings.TrimRight(v, ":."))]
	})
}
