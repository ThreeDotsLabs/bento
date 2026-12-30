package said

import (
	"context"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"unicode"
	"unicode/utf8"
)

func Of(err error) string {
	if err == nil {
		return ""
	}
	return Scrub(words(err))
}

func words(err error) string {
	if w, ok := typed(err); ok {
		return w
	}
	return textWords(err.Error())
}

func Typed(err error) bool {
	if err == nil {
		return false
	}
	_, ok := typed(err)
	return ok
}

func typed(err error) (string, bool) {
	var unknown x509.UnknownAuthorityError
	var invalid x509.CertificateInvalidError
	var hostname x509.HostnameError
	var exit exited
	var path *fs.PathError
	switch name, missing := notInstalled(err); {
	case errors.Is(err, context.Canceled):
		return "it was cancelled", true
	case errors.Is(err, context.DeadlineExceeded) || timedOut(err):
		return "it didn't answer in time", true
	case missing:
		return name + " isn't installed here", true
	case has(err, "*net.DNSError"):
		return "its name didn't resolve (no such host, or no network)", true
	case errors.Is(err, syscall.ECONNREFUSED):
		return "nothing listens there", true
	case errors.Is(err, syscall.ECONNRESET):
		return "the other side broke off the connection", true
	case errors.Is(err, syscall.ENETUNREACH):
		return "the network is down", true
	case errors.Is(err, syscall.EHOSTUNREACH):
		return "it can't be reached from this network", true
	case errors.As(err, &unknown), errors.As(err, &invalid), errors.As(err, &hostname):
		return "its certificate isn't trusted", true
	case errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF):
		return "the connection ended", true
	case errors.As(err, &exit):
		return exitWords(exit), true
	case errors.As(err, &path):
		return pathWords(path), true
	}
	if own, ok := unreadable(err); ok {
		return own + "its answer wasn't in the form bento reads", true
	}
	return "", false
}

type exited interface {
	error
	ExitCode() int
	Sys() any
}

type signaled interface {
	Signaled() bool
	Signal() syscall.Signal
}

func exitWords(e exited) string {
	if ws, ok := e.Sys().(signaled); ok && ws.Signaled() {
		return "it was stopped (" + ws.Signal().String() + ")"
	}
	return fmt.Sprintf("it ended with exit code %d", e.ExitCode())
}

func timedOut(err error) bool {
	var t interface{ Timeout() bool }
	return errors.As(err, &t) && t.Timeout()
}

func notInstalled(err error) (string, bool) {
	var name string
	walk(err, func(e error) bool {
		if typeName(e) == "*exec.Error" {
			rest := strings.TrimPrefix(e.Error(), "exec: ")
			if q, err := strconv.QuotedPrefix(rest); err == nil && (errors.Is(e, fs.ErrNotExist) || strings.HasSuffix(rest, "executable file not found in $PATH")) {
				name, _ = strconv.Unquote(q)
				return true
			}
		}
		var pe *fs.PathError
		if errors.As(e, &pe) && pe.Op == "fork/exec" && errors.Is(pe.Err, fs.ErrNotExist) {
			name = pe.Path
			return true
		}
		return false
	})
	if name == "" {
		return "", false
	}
	return filepath.Base(name), true
}

func pathWords(pe *fs.PathError) string {
	reason := lowerFirst(Of(pe.Err))
	if strings.Contains(reason, pe.Path) {
		return reason
	}
	return pe.Path + ": " + reason
}

var rpcFrame = regexp.MustCompile(`rpc error: code = \w+ desc = |connection error: desc = "?|transport: (Error while dialing|authentication handshake failed):? ?`)

var exitText = regexp.MustCompile(`^exit status (\d+)$`)

var exitAnywhere = regexp.MustCompile(`\bexit status (\d+)\b`)

var goOp = regexp.MustCompile(`^(open|read|write|close|stat|lstat|mkdir|remove|rename|readlink|symlink|chdir|chmod|chown|fork/exec|seek|sync|dial|connect|listen|accept|socket|bind|lookup)( |$)|^(Get|Post|Put|Patch|Delete|Head) "`)

var bentosPath = regexp.MustCompile(`\.sock\b|(^|\s)(/private)?/tmp/|(^|\s)/var/folders/`)

func textWords(s string) string {
	s = rpcFrame.ReplaceAllString(s, "")
	if strings.Count(s, `"`)%2 == 1 {
		s = strings.TrimSuffix(s, `"`)
	}
	segs := strings.Split(s, ": ")
	words, n := goWords(segs)
	if n == 0 {
		var kept []string
		for _, seg := range segs {
			if goOp.MatchString(seg) && (bentosPath.MatchString(seg) || !strings.Contains(seg, " ")) {
				continue
			}
			kept = append(kept, seg)
		}
		return exitAnywhere.ReplaceAllString(strings.Join(kept, ": "), "exit code $1")
	}
	for _, seg := range segs[:len(segs)-n] {
		if sentence(seg) {
			return seg + ": " + words
		}
	}
	return words
}

func sentence(seg string) bool {
	return strings.Contains(seg, " ") && !goOp.MatchString(seg) && !bentosPath.MatchString(seg)
}

func goWords(segs []string) (string, int) {
	n := len(segs)
	last := segs[n-1]
	before := func(k int) string {
		if n > k {
			return segs[n-1-k]
		}
		return ""
	}
	switch {
	case last == "EOF", last == "unexpected EOF":
		return "the connection ended", 1
	case last == "context deadline exceeded", last == "i/o timeout", last == "deadline exceeded":
		return "it didn't answer in time", 1
	case last == "client connection lost" && before(1) == "http2":
		return "it didn't answer in time", 2
	case last == "context canceled":
		return "it was cancelled", 1
	case exitText.MatchString(last):
		return "it ended with exit code " + exitText.FindStringSubmatch(last)[1], 1
	case before(1) == "signal":
		return "it was stopped (" + last + ")", 2
	case last == "executable file not found in $PATH" && before(2) == "exec":
		if name, err := strconv.Unquote(before(1)); err == nil {
			return name + " isn't installed here", 3
		}
	case last == "connection refused":
		return "nothing listens there", 1
	case last == "connection reset by peer":
		return "the other side broke off the connection", 1
	case last == "no such file or directory" && slices.ContainsFunc(segs, func(s string) bool { return strings.HasPrefix(s, "dial unix ") }):
		return "nothing listens there", 1
	case last == "no such host":
		return "its name didn't resolve (no such host, or no network)", 1
	case last == "network is unreachable":
		return "the network is down", 1
	case last == "no route to host":
		return "it can't be reached from this network", 1
	case strings.Contains(last, "certificate signed by unknown authority"):
		return "its certificate isn't trusted", 1
	}
	return "", 0
}

func walk(err error, see func(error) bool) bool {
	if err == nil {
		return false
	}
	if see(err) {
		return true
	}
	switch u := err.(type) {
	case interface{ Unwrap() error }:
		return walk(u.Unwrap(), see)
	case interface{ Unwrap() []error }:
		for _, e := range u.Unwrap() {
			if walk(e, see) {
				return true
			}
		}
	}
	return false
}

func has(err error, name string) bool {
	return walk(err, func(e error) bool { return typeName(e) == name })
}

func typeName(e error) string { return fmt.Sprintf("%T", e) }

func lowerFirst(s string) string {
	r, n := utf8.DecodeRuneInString(s)
	if n == 0 || !unicode.IsUpper(r) {
		return s
	}
	return string(unicode.ToLower(r)) + s[n:]
}

func unreadable(err error) (own string, ok bool) {
	var syntax *json.SyntaxError
	var kind *json.UnmarshalTypeError
	var inner error
	switch {
	case errors.As(err, &syntax):
		inner = syntax
	case errors.As(err, &kind):
		inner = kind
	default:
		return "", false
	}
	return strings.CutSuffix(err.Error(), inner.Error())
}
