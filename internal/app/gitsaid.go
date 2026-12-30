package app

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"regexp"
	"strconv"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/adapters/gitcmd"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/git"
	"github.com/ThreeDotsLabs/bento/internal/oswords"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/said"
)

func gitOutput(err error) string { return git.OutputOf(err) }

func keptOutput(err error) string {
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return ""
	}
	if o := gitOutput(err); o != "" {
		return o
	}
	if err != nil && !isGits(err) {
		return err.Error()
	}
	return ""
}

func gitLine(out string, err error) (line, by string) {
	out = gitText(out, err)
	by, line = said.GitBy(said.Why(out))
	if line == "" {
		return "", ""
	}
	if host, words, ok := hostsLine(line); ok {
		return words, host
	}
	if host, words, ok := hostsReason(out, line); ok {
		return words, host
	}
	if m := porcelainLine.FindStringSubmatch(line); m != nil {
		line = m[1]
	}
	if files := overwrittenFiles(out); len(files) > 0 && strings.HasSuffix(line, ":") {
		return strings.TrimSuffix(line, ":"), by
	}
	return line, by
}

var porcelainLine = regexp.MustCompile(`^[ +\-*=!]\t[^\t]+\t(.+)$`)

func fileList(files []string, n int) string {
	if len(files) > n+1 {
		return strings.Join(files[:n], ", ") + " and " + strconv.Itoa(len(files)-n) + " more"
	}
	if len(files) == 1 {
		return files[0]
	}
	return strings.Join(files[:len(files)-1], ", ") + " and " + files[len(files)-1]
}

func hostsLine(l string) (host, words string, ok bool) { return said.HostsLine(l) }

func hostsReason(out, l string) (host, words string, ok bool) { return said.HostsReason(out, l) }

func gitSaid(out string, err error) string {
	if line, by := gitLine(out, err); line != "" {
		return by + " said: " + line
	}
	switch of := said.Of(gitRun(err)); {
	case err == nil:
		return "git said nothing."
	case strings.HasPrefix(of, "it "), strings.HasPrefix(of, "git "):
		return said.Nothing("git", gitRun(err))
	default:
		return sentenceCase(of)
	}
}

func gitRun(err error) error {
	var c *gitcmd.Error
	var f *git.Failure
	switch {
	case errors.As(err, &c):
		return c.Err
	case errors.As(err, &f):
		return f.Err
	}
	return err
}

func gitText(out string, err error) string {
	if strings.TrimSpace(out) != "" {
		return out
	}
	if o := gitOutput(err); o != "" {
		return o
	}
	if err != nil && gitsOwnLine.MatchString(err.Error()) {
		return err.Error()
	}
	return ""
}

var gitsOwnLine = regexp.MustCompile(`^(fatal|error|warning): `)

func gitSentence(sentence, out string, err error) string {
	return strings.TrimRight(withRemoteReason(sentence, out, err), ".") + ". " + gitSaid(out, err)
}

func gitRowFailed(sentence string, err error) error {
	if !isGits(err) {
		return err
	}
	return stepError{err: errors.New(gitSentence(sentence, "", err)), output: keptOutput(err)}
}

func gitReadFailed(sentence string, err error) error {
	if !isGits(err) {
		return fmt.Errorf("%s: %w", lowerFirst(sentence), err)
	}
	return errors.New(gitSentence(sentence, "", err))
}

func errWords(err error) string {
	if isGits(err) {
		return gitSaid("", err)
	}
	var failed *remenv.Failed
	if errors.As(err, &failed) {
		return failed.Error()
	}
	return sentenceCase(said.Of(err))
}

func failWords(err error) string {
	if !isGits(err) {
		return said.Of(err)
	}
	if words := bentosWords(err); words != "" {
		return words + ". " + gitSaid("", err)
	}
	return gitSaid("", err)
}

func pathless(err error) error {
	var pe *fs.PathError
	if errors.As(err, &pe) {
		return pe.Err
	}
	return err
}

func settingsUnread(err error) string {
	return upperFirst(settingsUnreadWhy) + ". " + errWords(err)
}

const settingsUnreadWhy = "its .bento/space.yml could not be read"

func isGits(err error) bool {
	var c *gitcmd.Error
	var f *git.Failure
	return errors.As(err, &c) || errors.As(err, &f)
}

func gitFailed(n *core.Notice, title, out string, err error) {
	n.Title = withRemoteReason(title, out, err)
	n.Reason, n.ReasonBy = gitLine(out, err)
	if n.Reason == "" {
		n.Body = gitSaid(out, err)
	}
}

func withRemoteReason(sentence, out string, err error) string {
	why := bentosWords(err)
	if why == "" {
		why = knownWhy(out, err)
	}
	if why != "" {
		return strings.TrimRight(sentence, ".") + ": " + why
	}
	return sentence
}

func bentosWords(err error) string {
	var inner error
	var c *gitcmd.Error
	var f *git.Failure
	switch {
	case errors.As(err, &f):
		inner = f
	case errors.As(err, &c):
		inner = c
	default:
		return ""
	}
	whole, own := err.Error(), inner.Error()
	at := strings.Index(whole, own)
	if at <= 0 {
		return ""
	}
	words := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(whole[:at]), ":"))
	if strings.HasPrefix(words, "git ") {
		return ""
	}
	return words
}

func gitWhy(out string, err error) string {
	if why := knownWhy(out, err); why == remEnvNoConnect || why == remEnvNoAnswer {
		if line := remenv.SSHLine(startOf(err, remenv.ErrNotConnected)); line != "" {
			return why + ". ssh said: " + line
		}
		return why + "."
	}
	if why := knownWhy(out, err); why != "" {
		return why + ". " + gitSaid(out, err)
	}
	return gitSaid(out, err)
}

func startOf(err, target error) string {
	if err == nil || !errors.Is(err, target) {
		return ""
	}
	var kids []error
	switch u := err.(type) {
	case interface{ Unwrap() []error }:
		kids = u.Unwrap()
	case interface{ Unwrap() error }:
		kids = []error{u.Unwrap()}
	}
	for _, k := range kids {
		if o := startOf(k, target); o != "" {
			return o
		}
	}
	return err.Error()
}

const remEnvNoAnswer = "the remote environment didn't respond in time"

const remEnvNoConnect = "the remote environment didn't respond: bento couldn't connect to it"

func knownWhy(out string, err error) string {
	if errors.Is(err, remenv.ErrRemEnvGone) {
		return remenv.ErrRemEnvGone.Error()
	}
	if errors.Is(err, git.ErrNotARepository) && errors.Is(err, remenv.ErrLinkLost) {
		return remenv.ErrLinkLost.Error()
	}
	if errors.Is(err, git.ErrNotARepository) && errors.Is(err, remenv.ErrNotConnected) {
		return remEnvNoConnect
	}
	if errors.Is(err, git.ErrNotARepository) && errors.Is(err, context.DeadlineExceeded) {
		return remEnvNoAnswer
	}
	if errors.Is(err, git.ErrNotARepository) {
		return "the folder is no longer a git checkout"
	}
	if errors.Is(err, fs.ErrNotExist) && gitOutput(err) == "" {
		return "the folder is gone"
	}
	out = gitText(out, err)
	if indexLocked.MatchString(out) {
		return "another git is using this checkout (its index.lock is there)"
	}
	if files := overwrittenFiles(out); len(files) > 0 {
		return "it would overwrite uncommitted changes in " + fileList(files, 2)
	}
	why, _ := remoteReason(out)
	return why
}

var indexLocked = regexp.MustCompile(`Unable to create '[^']*index\.lock': File exists`)

type remoteKind uint8

const (
	remoteOther remoteKind = iota
	remoteHostNotFound
	remoteNetworkGone
	remoteRepositoryNotFound
	remoteSignInRefused
	remoteDiskFull
)

func (k remoteKind) network() bool {
	return k == remoteHostNotFound || k == remoteNetworkGone || k == remoteRepositoryNotFound || k == remoteSignInRefused
}

var (
	resolveHost     = regexp.MustCompile(`(?i)could not resolve host(?:name)?:? '?([^\s':,]+)`)
	connectHost     = regexp.MustCompile(`(?i)(?:connect to host|failed to connect to) ([^\s':,]+) port`)
	repoNotThere    = regexp.MustCompile(`(?i)repository not found|does not appear to be a git repository|repository '[^']*' not found`)
	signInRefused   = regexp.MustCompile(`(?i)permission denied \(publickey|authentication failed|could not read (username|password)|http basic: access denied|the requested url returned error: 40[13]|permission to \S+ denied to `)
	networkWentAway = regexp.MustCompile(`(?i)early eof|hung up unexpectedly|rpc failed|connection reset|connection refused|timed out|ssl_read|unexpected disconnect|network is unreachable|no route to host`)
)

func remoteReason(out string) (string, remoteKind) {
	switch {
	case resolveHost.MatchString(out):
		return oswords.Say("this Mac can't reach ") + resolveHost.FindStringSubmatch(out)[1], remoteHostNotFound
	case connectHost.MatchString(out):
		return oswords.Say("this Mac can't reach ") + connectHost.FindStringSubmatch(out)[1], remoteHostNotFound
	case networkWentAway.MatchString(out):
		return "the network went away", remoteNetworkGone
	case repoNotThere.MatchString(out):
		return oswords.Say("the repository isn't there, or this Mac's sign-in can't see it"), remoteRepositoryNotFound
	case gitcmd.NoPasswordHost(out) != "":
		return noPasswordWords(gitcmd.NoPasswordHost(out)), remoteSignInRefused
	case signInRefused.MatchString(out):
		return oswords.Say("the remote refused this Mac's sign-in"), remoteSignInRefused
	case strings.Contains(strings.ToLower(out), "no space left on device"):
		return "the disk is full", remoteDiskFull
	}
	return "", remoteOther
}

func noPasswordWords(host string) string {
	return oswords.Say("git on this Mac has no password for ") + host
}

type signInTrouble uint8

const (
	signInFine signInTrouble = iota
	signInNone
	signInRefusedPassword
	signInSSHKey
	signInSSO
	signInNoAccess
)

var (
	sshKeyTurnedDown = regexp.MustCompile(`(?i)permission denied \((?:publickey|password|keyboard-interactive)`)
	ssoLine          = regexp.MustCompile(`(?i)enabled or enforced SAML SSO`)
	noAccessLine     = regexp.MustCompile(`(?i)permission to \S+ denied to |the requested url returned error: 403`)
)

func signInTroubleOf(out string) (signInTrouble, string) {
	if host := gitcmd.NoPasswordHost(out); host != "" {
		return signInNone, host
	}
	if host := gitcmd.RefusedHost(out); host != "" {
		return signInRefusedPassword, host
	}
	switch {
	case ssoLine.MatchString(out):
		return signInSSO, ""
	case noAccessLine.MatchString(out):
		return signInNoAccess, ""
	case sshKeyTurnedDown.MatchString(out):
		return signInSSHKey, ""
	}
	return signInFine, ""
}

func pushSignInWay(out string) core.StopWay {
	switch trouble, host := signInTroubleOf(out); {
	case trouble == signInFine, trouble == signInNoAccess:
		return ""
	case gitcmd.LentSpent(out):
		return ""
	case trouble == signInSSO:
		return core.StopWaySSO
	case trouble == signInSSHKey, trouble == signInRefusedPassword, host != gitcmd.LentHost:
		return core.StopWayTerminal
	}
	return core.StopWaySignIn
}

func pushSignInNext(out string, signedIn bool) string {
	switch trouble, host := signInTroubleOf(out); {
	case trouble == signInFine:
		return ""
	case trouble == signInSSO:
		return "The organization's single sign-on blocks git's sign-in: authorise it on GitHub, then Retry."
	case trouble == signInNoAccess:
		return "The account git uses has no write access there. Retry once it has."
	case trouble == signInSSHKey:
		return "In a terminal, ssh can ask for the key's passphrase."
	case gitcmd.LentSpent(out):
		return "Git LFS asked for a GitHub password after the push had used bento's sign-in, which works once per push. Run gh auth setup-git in a terminal to give git its own sign-in for github.com, then Retry."
	case trouble == signInNone && host == gitcmd.LentHost && signedIn:
		return "Retry pushes with bento's GitHub sign-in."
	case trouble == signInNone && host == gitcmd.LentHost:
		return "Sign in to GitHub in bento, and Retry pushes with that sign-in."
	default:
		return "git needs a password or a token for " + host + ": a credential helper, or one push in a terminal, where git asks for it."
	}
}

func hookSentence(hook, what string, code int, out string) string {
	s := "The " + hook + " hook refused " + what
	if code != 0 {
		s += " (exit " + strconv.Itoa(code) + ")"
	}
	if line := said.Why(out); line != "" {
		return s + ". It said: " + line
	}
	return s + " and said nothing."
}

func hookOf(err error) (string, int, bool) {
	var hook *git.HookError
	if errors.As(err, &hook) {
		return hook.Hook, hook.Code, true
	}
	return "", 0, false
}

func scriptFailed(what string, err error, out string) string {
	s := what + " failed"
	if code, ok := strings.CutPrefix(said.Of(err), "it ended with exit code "); ok {
		s += " (exit " + code + ")"
	}
	if line := said.Why(out); line != "" {
		return s + ". It said: " + line
	}
	return s + " and said nothing."
}
