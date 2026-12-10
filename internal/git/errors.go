package git

import (
	"errors"
	"regexp"
	"strconv"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/adapters/gitcmd"
	"github.com/ThreeDotsLabs/bento/internal/said"
)

type gitError struct {
	kind error
	err  error
}

func (e *gitError) Error() string        { return e.err.Error() }
func (e *gitError) Unwrap() []error      { return []error{e.kind, e.err} }
func (e *gitError) Is(target error) bool { return target == e.kind }

func classified(out string, err error) error {
	if kind := kindOf(out); kind != nil {
		return &gitError{kind: kind, err: err}
	}
	return err
}

func kindOf(out string) error {
	low := strings.ToLower(out)
	switch {
	case strings.Contains(low, "not a git repository"), strings.Contains(low, "does not point to a valid repository"):
		return ErrNotARepository
	case strings.Contains(low, "no space left on device"):
		return ErrDiskFull
	case strings.Contains(low, "index.lock") && strings.Contains(low, "file exists"):
		return ErrLocked
	case strings.Contains(low, "couldn't find remote ref"):
		return ErrNoRemoteRef
	case authFailed(low):
		return ErrAuth
	case unreachable(low):
		return ErrNetwork
	case strings.Contains(low, "does not have any commits yet"), strings.Contains(low, "bad default revision 'head'"),
		strings.Contains(low, "bad revision 'head'"), strings.Contains(low, "ambiguous argument 'head'"):
		return ErrNoCommits
	case strings.Contains(low, "unknown revision"), strings.Contains(low, "bad revision"), strings.Contains(low, "bad object"),
		strings.Contains(low, "not a valid object name"), strings.Contains(low, "invalid object name"),
		strings.Contains(low, "ambiguous argument"), strings.Contains(low, "not a valid commit name"),
		strings.Contains(low, "not a tree object"), strings.Contains(low, "needed a single revision"),
		strings.Contains(low, "invalid symmetric difference"):
		return ErrNotFound
	}
	return nil
}

func authFailed(low string) bool {
	for _, s := range []string{
		"permission denied (publickey", "could not read username", "could not read password",
		"authentication failed", "terminal prompts disabled", "invalid username or password",
		"http basic: access denied", "the requested url returned error: 401", "the requested url returned error: 403",
	} {
		if strings.Contains(low, s) {
			return true
		}
	}
	return strings.Contains(low, "permission to") && strings.Contains(low, "denied")
}

func unreachable(low string) bool {
	for _, s := range []string{
		"could not resolve host", "connection refused", "connection timed out", "operation timed out",
		"network is unreachable", "no route to host", "connection reset", "early eof", "hung up unexpectedly",
		"rpc failed", "ssl_read", "unexpected disconnect", "failed to connect", "couldn't connect to server",
	} {
		if strings.Contains(low, s) {
			return true
		}
	}
	return false
}

func ReadRejection(out string) (*RejectedError, bool) {
	e := &RejectedError{Output: out}
	switch {
	case strings.Contains(out, "GH013") && strings.Contains(out, "PUSH PROTECTION"):
		e.Why = SecretFound
		if p, ok := parseGH013(out); ok {
			e.Secrets = []PushProtection{p}
		}
	case strings.Contains(out, "(stale info)"):
		e.Why = StaleLease
	case strings.Contains(out, "[rejected]"):
		e.Why = NotFastForward
	case strings.Contains(strings.ToLower(out), "protected branch"):
		e.Why = ProtectedBranch
	case strings.Contains(out, "[remote rejected]"):
		e.Why = RemoteHook
	default:
		return nil, false
	}
	return e, true
}

var (
	gh013Name   = regexp.MustCompile(`—— (.+?) —`)
	gh013Commit = regexp.MustCompile(`commit: ([0-9a-f]{7,64})`)
	gh013Path   = regexp.MustCompile(`path: (\S+?)(?::(\d+))?\s*$`)
)

func parseGH013(out string) (PushProtection, bool) {
	var p PushProtection
	for _, l := range strings.Split(out, "\n") {
		l = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(l), "remote:"))
		if m := gh013Name.FindStringSubmatch(l); m != nil && p.Secret == "" {
			p.Secret = strings.TrimSpace(m[1])
		}
		if m := gh013Commit.FindStringSubmatch(l); m != nil && p.Commit == "" {
			p.Commit = m[1]
		}
		if m := gh013Path.FindStringSubmatch(l); m != nil && p.Path == "" {
			p.Path = m[1]
			p.Line, _ = strconv.Atoi(m[2])
		}
	}
	return p, p != PushProtection{}
}

func signingFailed(out string) bool {
	low := strings.ToLower(out)
	return strings.Contains(low, "failed to sign") || strings.Contains(low, "gpg failed") || strings.Contains(low, "signing failed")
}

func nothingToCommit(out string) bool {
	return strings.Contains(out, "nothing to commit") || strings.Contains(out, "no changes added to commit") ||
		strings.Contains(out, "nothing added to commit")
}

type Failure struct {
	Output string
	Err    error
}

func (e *Failure) Error() string {
	line := said.Why(e.Output)
	if host, words, ok := said.HostsLine(line); ok {
		return host + " said: " + words
	}
	if host, words, ok := said.HostsReason(e.Output, line); ok {
		return host + " said: " + words
	}
	return said.GitSaid(e.Output, e.Err)
}
func (e *Failure) Unwrap() error { return e.Err }

func failure(err error, out string) error {
	return classified(out, &Failure{Output: out, Err: err})
}

func OutputOf(err error) string {
	var (
		f        *Failure
		c        *gitcmd.Error
		rejected *RejectedError
		hook     *HookError
		signing  *SigningError
		apply    *ApplyError
		conflict *ConflictError
	)
	switch {
	case err == nil:
		return ""
	case errors.As(err, &f):
		return f.Output
	case errors.As(err, &c):
		return c.Stderr
	case errors.As(err, &rejected):
		return rejected.Output
	case errors.As(err, &hook):
		return hook.Output
	case errors.As(err, &signing):
		return signing.Output
	case errors.As(err, &apply):
		return apply.Output
	case errors.As(err, &conflict):
		return conflict.Output
	}
	return ""
}
