package remenv

import (
	"errors"
	"regexp"
	"strings"
)

var sshConnect = regexp.MustCompile(`ssh: connect to host \S+ port (\d+): ([^"\r\n]+)`)

var sshSaid = regexp.MustCompile(`ssh: ([^"\r\n]+)`)

var refusals = []string{
	"Permission denied (",
	"Host key verification failed",
	"REMOTE HOST IDENTIFICATION HAS CHANGED",
	"Too many authentication failures",
	"Authentication failed",
	"account has expired",
	"Account locked",
}

func ReachWhy(err error) (why string, refused bool) {
	if err == nil {
		return "", false
	}
	var changed *ChangedKeyError
	if errors.As(err, &changed) {
		return "its host key changed · ssh", true
	}
	text := err.Error()
	var ce *ConnectError
	if errors.As(err, &ce) && ce.Output != "" {
		text = ce.Output + "\n" + text
	}
	for _, r := range refusals {
		if i := strings.Index(text, r); i >= 0 {
			line := text[i:]
			if j := strings.IndexAny(line, "\r\n\""); j >= 0 {
				line = line[:j]
			}
			return strings.TrimSuffix(strings.TrimSpace(line), ".") + " · ssh", true
		}
	}
	if m := sshConnect.FindStringSubmatch(text); m != nil {
		return strings.TrimSuffix(strings.TrimSpace(m[2]), ".") + " · ssh, port " + m[1], false
	}
	if m := sshSaid.FindStringSubmatch(text); m != nil {
		return strings.TrimSuffix(strings.TrimSpace(lastPart(m[1])), ".") + " · ssh", false
	}
	return strings.TrimSuffix(strings.TrimSpace(lastPart(text)), "."), false
}

func lastPart(s string) string {
	s = strings.TrimSpace(strings.Trim(strings.TrimSpace(s), `"`))
	if i := strings.LastIndex(s, ": "); i >= 0 && i+2 < len(s) {
		s = s[i+2:]
	}
	if i := strings.LastIndex(s, "desc = "); i >= 0 {
		s = s[i+len("desc = "):]
	}
	s = strings.Trim(s, `" `)
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

var sshCouldntConnect = regexp.MustCompile(`ssh: connect to host \S+ port \d+: |Connection to \S+ port \d+ timed out|Connection timed out during banner exchange|kex_exchange_identification: |Connection closed by \S+ port \d+|Connection reset by \S+ port \d+|ssh: Could not resolve hostname |ssh_exchange_identification: `)

func LinkFailed(err error) bool {
	if err == nil {
		return false
	}
	var ce *ConnectError
	if errors.Is(err, ErrLinkLost) || errors.Is(err, ErrNotConnected) || errors.As(err, &ce) {
		return true
	}
	var code interface{ ExitCode() int }
	if errors.As(err, &code) && code.ExitCode() == 255 {
		return sshCouldntConnect.MatchString(err.Error())
	}
	return false
}

func SSHLine(words string) string {
	proxied, proxyClosed := sshProxied.MatchString(words), sshProxyClosed.MatchString(words)
	for _, l := range strings.Split(words, "\n") {
		l = strings.TrimSpace(l)
		if proxied && sshNoBanner.MatchString(l) && !sshProxied.MatchString(l) {
			continue
		}
		if proxyClosed && sshKexClosed.MatchString(l) {
			continue
		}
		if sshCouldntConnect.MatchString(l) || sshConnect.MatchString(l) || jumpFailed.MatchString(l) {
			return l
		}
		for _, r := range refusals {
			if strings.Contains(l, r) {
				return l
			}
		}
	}
	return ""
}

var sshProxied = regexp.MustCompile(`Connection to UNKNOWN port 65535 timed out`)

var sshProxyClosed = regexp.MustCompile(`Connection closed by UNKNOWN port 65535`)

var sshKexClosed = regexp.MustCompile(`(?:kex|ssh)_exchange_identification: Connection closed by remote host`)

var sshNoBanner = regexp.MustCompile(`Connection timed out during banner exchange`)

var jumpFailed = regexp.MustCompile(`channel \d+: open failed: `)

type sshReading struct {
	line            *regexp.Regexp
	reading, clause string
}

var sshReadings = []sshReading{
	{regexp.MustCompile(`channel \d+: open failed: connect failed: .*(?i:connection refused)`),
		"Its jump host answered, but the machine behind it refused the connection.",
		"%s's jump host answered, but the machine behind it refused the connection"},
	{line: jumpFailed},
	{sshProxied,
		"It goes through a ProxyCommand or ProxyJump in your ssh config, and didn't answer within 15 s.",
		"%s didn't answer ssh within 15 s"},
	{sshNoBanner,
		"Something answered at its address, but not ssh, within 15 s.",
		"Something answered at %s's address, but not ssh, within 15 s"},
	{regexp.MustCompile(`timed out`),
		"It didn't answer within 15 s.",
		"%s didn't answer ssh within 15 s"},
	{regexp.MustCompile(`Connection refused`),
		"Nothing listens for ssh there.",
		"Nothing listens for ssh on %s"},
	{regexp.MustCompile(`No route to host`),
		"This Mac has no route to it.",
		"This Mac has no route to %s"},
	{regexp.MustCompile(`Could not resolve hostname`),
		"This Mac can't find its address.",
		"This Mac can't find %s's address"},
	{sshProxyClosed,
		"It goes through a ProxyCommand or ProxyJump in your ssh config, which closed the connection before ssh could sign in.",
		"The ProxyCommand or ProxyJump to %s closed the connection before ssh could sign in"},
	{regexp.MustCompile(`Connection closed by \S+ port \d+|(?:kex|ssh)_exchange_identification: Connection closed by remote host`),
		"It closed the connection before ssh could sign in.",
		"%s closed the connection before ssh could sign in"},
}

func readingOf(line string) sshReading {
	for _, r := range sshReadings {
		if r.line.MatchString(line) {
			return r
		}
	}
	return sshReading{}
}

func SSHReading(line string) string { return readingOf(line).reading }

func SSHClause(line, name string) string {
	return strings.ReplaceAll(readingOf(line).clause, "%s", name)
}

var sshBroke = regexp.MustCompile(`client_loop: |Read from remote host |Timeout, server \S+ not responding|Connection to \S+ closed`)

func NeverConnected(err error) (line string, never bool) {
	var changed *ChangedKeyError
	if errors.As(err, &changed) {
		return changed.Error(), true
	}
	var ce *ConnectError
	if !errors.As(err, &ce) || sshBroke.MatchString(ce.Output+"\n"+ce.Sentence) {
		return "", false
	}
	line = SSHLine(ce.Output)
	if line == "" {
		line = ce.Sentence
	}
	return strings.TrimSuffix(Line(line, MaxDetail), "."), true
}
