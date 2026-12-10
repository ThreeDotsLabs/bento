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
	for _, l := range strings.Split(words, "\n") {
		l = strings.TrimSpace(l)
		if sshCouldntConnect.MatchString(l) || sshConnect.MatchString(l) {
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

func SSHReading(line string) string {
	switch {
	case sshProxied.MatchString(line):
		return "It goes through a ProxyCommand or ProxyJump in your ssh config, and didn't answer within 15 s."
	case strings.Contains(line, "timed out"):
		return "It didn't answer within 15 s."
	case strings.Contains(line, "Connection refused"):
		return "Nothing listens for ssh there."
	case strings.Contains(line, "No route to host"):
		return "This Mac has no route to it."
	case strings.Contains(line, "Could not resolve hostname"):
		return "This Mac can't find its address."
	}
	return ""
}
