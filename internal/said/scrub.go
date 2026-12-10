package said

import (
	"regexp"
	"strings"
)

const Hidden = "•••"

var userinfo = regexp.MustCompile(`([a-zA-Z][a-zA-Z0-9+.-]*://)([^/\s"'@]+)@`)

var accessToken = regexp.MustCompile(`\b(x-access-token|oauth2|gitlab-ci-token|x-token-auth):([^\s"'@/]+)@`)

var tokenLike = regexp.MustCompile(`^(gh[pousr]_|github_pat_|glpat-)|^[A-Za-z0-9+/_=-]{20,}$`)

var authHeader = regexp.MustCompile(`(?i)\b((?:proxy-)?authorization\s*:\s*)(?:(bearer|basic|token|digest|negotiate)(\s+)[^\s"',]+|[A-Za-z0-9._~+/=-]{16,})`)

var secretValue = regexp.MustCompile(`(?i)(^|[?&;\s"'])(` + secretName + `)(=)(?:"([^"\n]+)"|'([^'\n]+)'|([^&\s"'#;=][^&\s"'#;]*))`)

var iniSecret = regexp.MustCompile(`(?im)^([ \t]*)(` + secretName + `)([ \t]+=[ \t]*|=[ \t]+)(?:"([^"\n]+)"|'([^'\n]+)'|([^\s"'#;()=]+))[ \t]*$`)

const secretName = `[\w.-]*?(?:token|api[_-]?key|apikey|(?:secret|private|access)[_-]?key|password|passwd|secret)|[\w.-]+[_-](?:pass|pwd)`

var secretFlag = regexp.MustCompile(`(?i)(^|[\s"'])(--[\w-]*?(?:token|api-?key|password|passwd|secret))([ \t]+)([^\s"'<\[($-][^\s"']*)`)

var usageWords = map[string]bool{"string": true, "value": true, "str": true, "text": true, "file": true, "path": true,
	"is": true, "was": true, "to": true, "flag": true, "option": true, "must": true, "and": true, "or": true, "for": true,
	"has": true, "not": true, "requires": true, "required": true, "needs": true, "argument": true, "expired": true,
	"missing": true, "invalid": true, "can't": true, "cannot": true, "with": true, "from": true, "in": true, "on": true}

var jsonSecret = regexp.MustCompile(`(?i)(\\?"(?:` + secretName + `)\\?"\s*:\s*)(?:(")((?:[^"\\\n]|\\.)+)(")|(\\")([^"\\\n]+)(\\"))`)

var cookie = regexp.MustCompile(`(?i)\b((?:set-)?cookie\s*:[ \t]*)([^\n]*)`)

var cookiePair = regexp.MustCompile(`([^=;\s]+)=([^;\s]*)`)

var awsKeyID = regexp.MustCompile(`\b(?:AKIA|ASIA)[0-9A-Z]{16}\b`)

var jwt = regexp.MustCompile(`\beyJ[A-Za-z0-9_-]{8,}\.eyJ[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]*`)

var slackHook = regexp.MustCompile(`(hooks\.slack\.com/services/)[A-Za-z0-9/_-]+`)

const (
	keyBeginText = `-----BEGIN [A-Z0-9 ]*PRIVATE KEY-----`
	keyEndText   = `-----END [A-Z0-9 ]*PRIVATE KEY-----`
)

var (
	keyBegin = regexp.MustCompile(keyBeginText)
	keyEnd   = regexp.MustCompile(keyEndText)
)

var knownToken = regexp.MustCompile(`\b(?:gh[pousr]_[A-Za-z0-9]{16,}|github_pat_\w{20,}|glpat-[\w-]{20,}|sk-[\w-]{20,})`)

func Scrub(s string) string {
	if strings.Contains(s, "@") {
		s = accessToken.ReplaceAllString(s, "${1}:"+Hidden+"@")
		s = userinfo.ReplaceAllStringFunc(s, func(m string) string {
			sub := userinfo.FindStringSubmatch(m)
			scheme, user := sub[1], sub[2]
			if name, _, ok := strings.Cut(user, ":"); ok {
				return scheme + name + ":" + Hidden + "@"
			}
			if tokenLike.MatchString(user) {
				return scheme + Hidden + "@"
			}
			return m
		})
	}
	if strings.Contains(s, "-----BEGIN ") {
		s = scrubKeys(s)
	}
	if strings.Contains(s, ":") {
		s = authHeader.ReplaceAllStringFunc(s, func(m string) string {
			sub := authHeader.FindStringSubmatch(m)
			if sub[2] == "" {
				return sub[1] + Hidden
			}
			return sub[1] + sub[2] + sub[3] + Hidden
		})
		s = cookie.ReplaceAllStringFunc(s, scrubCookie)
		if strings.Contains(s, `"`) {
			s = jsonSecret.ReplaceAllString(s, "${1}${2}${5}"+Hidden+"${4}${7}")
		}
	}
	if strings.Contains(s, "=") {
		s = secretValue.ReplaceAllStringFunc(s, func(m string) string { return hideValue(secretValue.FindStringSubmatch(m)) })
		s = iniSecret.ReplaceAllStringFunc(s, func(m string) string { return hideValue(iniSecret.FindStringSubmatch(m)) })
	}
	if strings.Contains(s, "--") {
		s = secretFlag.ReplaceAllStringFunc(s, func(m string) string {
			sub := secretFlag.FindStringSubmatch(m)
			if usageWords[strings.ToLower(strings.TrimRight(sub[4], ".,:;"))] {
				return m
			}
			return sub[1] + sub[2] + sub[3] + Hidden
		})
	}
	if strings.Contains(s, "_") || strings.Contains(s, "-") {
		s = knownToken.ReplaceAllStringFunc(s, func(m string) string {
			if strings.HasPrefix(m, "sk-") && !strings.ContainsAny(m, "0123456789") {
				return m
			}
			return Hidden
		})
	}
	if strings.Contains(s, "eyJ") {
		s = jwt.ReplaceAllString(s, Hidden)
	}
	if strings.Contains(s, "IA") {
		s = awsKeyID.ReplaceAllString(s, Hidden)
	}
	if strings.Contains(s, "hooks.slack.com/") {
		s = slackHook.ReplaceAllString(s, "${1}"+Hidden)
	}
	return s
}

func scrubCookie(m string) string {
	sub := cookie.FindStringSubmatch(m)
	head, rest := sub[1], sub[2]
	first := strings.HasPrefix(strings.ToLower(head), "set-")
	done := false
	return head + cookiePair.ReplaceAllStringFunc(rest, func(pair string) string {
		if first && done {
			return pair
		}
		done = true
		name, _, _ := strings.Cut(pair, "=")
		return name + "=" + Hidden
	})
}

func hideValue(sub []string) string {
	head := sub[1] + sub[2] + sub[3]
	switch {
	case sub[4] != "":
		return head + `"` + Hidden + `"`
	case sub[5] != "":
		return head + "'" + Hidden + "'"
	}
	return head + Hidden
}

func scrubKeys(s string) string {
	var b strings.Builder
	for {
		at := keyBegin.FindStringIndex(s)
		if at == nil {
			break
		}
		b.WriteString(s[:at[1]])
		s = s[at[1]:]
		line, _, _ := strings.Cut(s, "\n")
		if end := keyEnd.FindStringIndex(line); end != nil {
			if end[0] > 0 {
				b.WriteString(Hidden)
			}
			b.WriteString(line[end[0]:end[1]])
			s = s[end[1]:]
			continue
		}
		if strings.TrimSpace(line) != "" {
			continue
		}
		body := 0
		for n := len(line); n < len(s); {
			l, _, _ := strings.Cut(s[n+1:], "\n")
			if strings.TrimSpace(l) != "" && !keyBodyLine(l) {
				break
			}
			n += 1 + len(l)
			if strings.TrimSpace(l) != "" {
				body = n
			}
		}
		if body > 0 {
			b.WriteString(line + "\n" + Hidden)
			s = s[body:]
		}
	}
	b.WriteString(s)
	return b.String()
}
