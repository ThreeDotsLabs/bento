package forge

import (
	"cmp"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

type Repo struct {
	Kind  Kind
	Host  string
	Owner string
	Name  string
}

func (r Repo) String() string { return r.Owner + "/" + r.Name }

func (r Repo) URL() string { return "https://" + r.Host + "/" + r.Owner + "/" + r.Name }

func (r Repo) IssueURL(n int) string { return r.page("issues", n) }

func (r Repo) PullURL(n int) string {
	if r.Kind == KindGitLab {
		return r.page("merge_requests", n)
	}
	return r.page("pull", n)
}

func (r Repo) page(of string, n int) string {
	if r.Kind == KindGitLab {
		of = "-/" + of
	}
	return r.URL() + "/" + of + "/" + strconv.Itoa(n)
}

type Error struct {
	Host        string
	Status      int
	Message     string
	SAML        bool
	SSOURL      string
	Asked       string
	Said        bool
	RateLimited bool
	Until       time.Time
	Why         string
}

func (e *Error) Error() string {
	if e.SAML {
		return "the organization's single sign-on blocks this token: authorise it on GitHub"
	}
	host := e.HostName()
	if (e.Status == 0 && !e.Said) || e.Status == 401 {
		return host + ": " + e.Message
	}
	if e.Status == 0 {
		return host + " said: " + e.Message
	}
	s := e.Sentence("it") + "."
	if w := e.HostWords(); w != "" {
		s += " " + host + " said: " + w
	}
	return s
}

func (e *Error) HostName() string { return cmp.Or(e.Host, "GitHub") }

func (e *Error) Sentence(what string) string {
	if why := e.Reason(); why != "" {
		if rest, ok := strings.CutPrefix(why, "its "); ok {
			return e.HostName() + "'s " + rest
		}
		return e.HostName() + " " + strings.TrimPrefix(why, "it ")
	}
	s := e.HostName() + " refused " + what
	if e.Status != 0 {
		s += fmt.Sprintf(" (%d)", e.Status)
	}
	if e.Why != "" {
		s += ": " + e.Why
	}
	return s
}

func (e *Error) Reason() string {
	switch {
	case e.RateLimited:
		s := "its limit for this account is used up"
		if !e.Until.IsZero() {
			s += " until " + e.Until.Local().Format("15:04")
		}
		return s
	case e.Status >= 500:
		return fmt.Sprintf("it has a problem on its side (%d)", e.Status)
	}
	return ""
}

func (e *Error) HostWords() string {
	w := strings.TrimSpace(e.Message)
	if e.Status != 0 {
		w = strings.TrimSpace(strings.TrimPrefix(w, strconv.Itoa(e.Status)))
	}
	return w
}

func (e *Error) Is(target error) bool { return target == ErrUnauthorized && e.Status == 401 }

var ErrUnauthorized = &Error{Status: 401, Message: "not signed in"}

var ErrUnsupported = errors.New("the host has no way to do this")
