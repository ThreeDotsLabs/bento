package forge

import (
	"cmp"
	"errors"
	"fmt"
)

type Repo struct {
	Host  string
	Owner string
	Name  string
}

func (r Repo) String() string { return r.Owner + "/" + r.Name }

func (r Repo) URL() string { return "https://" + r.Host + "/" + r.Owner + "/" + r.Name }

type Error struct {
	Host    string
	Status  int
	Message string
	SAML    bool
	SSOURL  string
}

func (e *Error) Error() string {
	if e.SAML {
		return "the organization's single sign-on blocks this token: authorise it on GitHub"
	}
	host := cmp.Or(e.Host, "GitHub")
	if e.Status != 0 {
		return fmt.Sprintf("%s: %s (HTTP %d)", host, e.Message, e.Status)
	}
	return host + ": " + e.Message
}

var ErrUnauthorized = &Error{Status: 401, Message: "not signed in"}

var ErrUnsupported = errors.New("the host has no way to do this")
