package gitcmd

import (
	"errors"
	"net/url"
	"os/exec"
	"regexp"
	"slices"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/adapters/spawn"
	"github.com/ThreeDotsLabs/bento/internal/files"
)

type userNet struct {
	ssh     string
	helpers []Setting
}

var readUser = readUserNet

const userKeys = `^(credential\..*helper|core\.sshcommand)$`

func readUserNet(fsys files.FS, dir string) userNet {
	if dir == "" {
		dir = fsys.TempDir()
	}
	out, err := userConfigIn(fsys, dir, "--show-scope", "--includes", "--get-regexp", userKeys)
	if err != nil && !nothingSet(err) {
		out, err = userConfigIn(fsys, fsys.TempDir(), "--show-scope", "--includes", "--get-regexp", userKeys)
	}
	if err == nil || nothingSet(err) {
		return parseScoped(out)
	}
	var lines []string
	for _, scope := range []string{"--system", "--global"} {
		if out, err := userGit(fsys, scope, "--includes", "--get-regexp", userKeys); err == nil {
			lines = append(lines, strings.Split(strings.TrimRight(out, "\n"), "\n")...)
		}
	}
	return parseLines(lines)
}

func nothingSet(err error) bool {
	var exit *exec.ExitError
	return errors.As(err, &exit) && exit.ExitCode() == 1
}

func userConfigIn(fsys files.FS, dir string, args ...string) (string, error) {
	out, _, err := spawn.Cmd{Path: "git", Args: append([]string{"config"}, args...), Dir: dir, Env: environ(fsys.Environ(), false)}.Output()
	return string(out), err
}

var repositoryScopes = []string{"local", "worktree"}

func parseScoped(out string) userNet {
	var lines []string
	for line := range strings.SplitSeq(strings.TrimRight(out, "\n"), "\n") {
		scope, rest, ok := strings.Cut(line, "\t")
		if !ok || slices.Contains(repositoryScopes, scope) {
			continue
		}
		lines = append(lines, rest)
	}
	return parseLines(lines)
}

func parseLines(lines []string) userNet {
	u := userNet{ssh: "ssh"}
	for _, line := range lines {
		key, value, ok := strings.Cut(line, " ")
		if !ok || key == "" {
			continue
		}
		if key == "core.sshcommand" {
			if v := strings.TrimSpace(value); v != "" {
				u.ssh = v
			}
			continue
		}
		u.helpers = append(u.helpers, Setting{key, value})
	}
	return u
}

func (u userNet) covers(host string) bool {
	n := 0
	for _, h := range u.helpers {
		if !helperFor(h.Key, host) {
			continue
		}
		if h.Value == "" {
			n = 0
			continue
		}
		n++
	}
	return n > 0
}

func helperFor(key, host string) bool {
	if key == "credential.helper" {
		return true
	}
	pattern, ok := strings.CutPrefix(key, "credential.")
	if !ok {
		return false
	}
	pattern, ok = strings.CutSuffix(pattern, ".helper")
	if !ok {
		return false
	}
	if !strings.Contains(pattern, "://") {
		pattern = "https://" + pattern
	}
	u, err := url.Parse(pattern)
	if err != nil || u.Scheme != "https" {
		return false
	}
	return hostMatches(u.Hostname(), host)
}

func hostMatches(pattern, host string) bool {
	p, h := strings.Split(strings.ToLower(pattern), "."), strings.Split(strings.ToLower(host), ".")
	if len(p) != len(h) {
		return false
	}
	for i := range p {
		if p[i] != "*" && p[i] != h[i] {
			return false
		}
	}
	return true
}

type TokenLender interface {
	LentToken(host string) string
	NoPasswordFor(host string) bool
	NoteNoPassword(host string)
}

const LentHost = "github.com"

func credentialArgs(fsys files.FS, u userNet, goesTo func() []string) (args, env []string) {
	args = append(args, "-c", "credential.helper=")
	for _, h := range u.helpers {
		args = append(args, "-c", h.Key+"="+h.Value)
	}
	l, ok := fsys.(TokenLender)
	if !ok {
		return args, nil
	}
	token := l.LentToken(LentHost)
	if token == "" {
		return args, nil
	}
	key := "credential.https://" + LentHost + ".helper"
	alone := false
	switch {
	case !u.covers(LentHost):
	case l.NoPasswordFor(LentHost):
		alone = true
	default:
		return args, nil
	}
	if goesTo == nil || !lendsTo(goesTo()) {
		return args, nil
	}
	helper, env, ok := lendHelper(fsys, token)
	if !ok {
		return args, nil
	}
	if alone {
		args = append(args, "-c", key+"=")
	}
	return append(args, "-c", key+"="+helper), env
}

func lendsTo(urls []string) bool {
	if len(urls) == 0 {
		return false
	}
	for _, raw := range urls {
		u, err := url.Parse(raw)
		if err != nil || u.Scheme != "https" || !strings.EqualFold(u.Hostname(), LentHost) {
			return false
		}
	}
	return true
}

var talksTo = gitTalksTo

func gitTalksTo(fsys files.FS, dir string, args []string) []string {
	i := command(args)
	if i < 0 {
		return nil
	}
	if dir == "" {
		dir = fsys.TempDir()
	}
	read := func(words ...string) ([]string, bool) {
		var full []string
		for _, s := range Hardened {
			full = append(full, "-c", s.Key+"="+s.Value)
		}
		full = append(append(full, args[:i]...), words...)
		out, _, err := spawn.Cmd{Path: "git", Args: full, Dir: dir, Env: environ(fsys.Environ(), false)}.Output()
		if err != nil {
			return nil, false
		}
		var urls []string
		for line := range strings.SplitSeq(string(out), "\n") {
			if line = strings.TrimSpace(line); line != "" {
				urls = append(urls, line)
			}
		}
		return urls, true
	}
	cmd, word := args[i], remoteWord(args[i:])
	if cmd == "push" && word != "" {
		if urls, ok := read("remote", "get-url", "--push", "--end-of-options", word); ok {
			return urls
		}
	}
	if word == "" {
		urls, _ := read("ls-remote", "--get-url")
		return urls
	}
	urls, _ := read("ls-remote", "--get-url", "--end-of-options", word)
	return urls
}

func remoteWord(words []string) string {
	if len(words) == 0 || !slices.Contains(networkCommands, words[0]) {
		return ""
	}
	rest := words[1:]
	if i := slices.Index(rest, "--end-of-options"); i >= 0 {
		if i+1 < len(rest) {
			return rest[i+1]
		}
		return ""
	}
	for _, w := range rest {
		if !strings.HasPrefix(w, "-") {
			return w
		}
	}
	return ""
}

var noPassword = regexp.MustCompile(`(?i)could not read (?:username|password) for '([^']+)'`)

func NoPasswordHost(out string) string {
	m := noPassword.FindStringSubmatch(out)
	if m == nil {
		return ""
	}
	u, err := url.Parse(m[1])
	if err != nil {
		return ""
	}
	return strings.ToLower(u.Hostname())
}

var refusedPassword = regexp.MustCompile(`(?i)authentication failed for '([^']+)'`)

func RefusedHost(out string) string {
	m := refusedPassword.FindStringSubmatch(out)
	if m == nil {
		return ""
	}
	u, err := url.Parse(m[1])
	if err != nil {
		return ""
	}
	return strings.ToLower(u.Hostname())
}

func SawFailure(fsys files.FS, out string) (again bool) {
	l, ok := fsys.(TokenLender)
	if !ok || NoPasswordHost(out) != LentHost || LentSpent(out) {
		return false
	}
	again = !l.NoPasswordFor(LentHost) && l.LentToken(LentHost) != ""
	l.NoteNoPassword(LentHost)
	return again
}

func elsewhereDir(fsys files.FS, dir string) bool {
	p, ok := fsys.(Placed)
	if !ok {
		return false
	}
	_, ok = p.GitPlace(dir)
	return ok
}

var networkCommands = []string{"fetch", "push", "pull", "clone", "ls-remote"}

func WithUserCredentials(fsys files.FS, dir string, args []string) []string {
	i := command(args)
	if i < 0 || !slices.Contains(networkCommands, args[i]) {
		return args
	}
	cred, _ := credentialArgs(nil, readUser(fsys, dir), nil)
	out := make([]string, 0, len(args)+len(cred))
	out = append(out, args[:i]...)
	out = append(out, cred...)
	return append(out, args[i:]...)
}
