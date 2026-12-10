package remenv

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode"
)

type Target struct {
	Dest string `json:"dest"`
	Port int    `json:"port,omitempty"`
	Key  string `json:"key,omitempty"`
	Jump string `json:"jump,omitempty"`
}

const maxDest = 255

func (t Target) Validate() error {
	if err := validDest(t.Dest, "the host"); err != nil {
		return err
	}
	if t.Port < 0 || t.Port > 65535 {
		return fmt.Errorf("the port %d is no port: 1 to 65535", t.Port)
	}
	if t.Key != "" {
		if strings.HasPrefix(t.Key, "-") {
			return errors.New("the key is a file's path: it can't start with -")
		}
		for _, r := range t.Key {
			if unicode.IsControl(r) {
				return errors.New("the key's path has a control character")
			}
		}
	}
	if t.Jump != "" {
		for _, j := range strings.Split(t.Jump, ",") {
			if err := validDest(j, "a jump host"); err != nil {
				return err
			}
		}
	}
	return nil
}

func ValidName(name string) error { return validDest(name, "the host") }

func validDest(d, what string) error {
	switch {
	case d == "":
		return fmt.Errorf("%s is empty", what)
	case len(d) > maxDest:
		return fmt.Errorf("%s is longer than %d characters", what, maxDest)
	case strings.HasPrefix(d, "-"):
		return fmt.Errorf("%s can't start with -: port, key and jump host go in their own fields", what)
	}
	for _, r := range d {
		if r < 128 && (unicode.IsLetter(r) || unicode.IsDigit(r)) || strings.ContainsRune("._-@:[]%", r) {
			continue
		}
		if r == ' ' {
			return fmt.Errorf("%s has a space: type only the host, as after ssh; port, key and jump host go in their own fields", what)
		}
		return fmt.Errorf("%s has %q, which ssh doesn't take in a host", what, r)
	}
	return nil
}

var Hardened = []string{
	"-a", "-o", "ForwardAgent=no",
	"-x", "-o", "ForwardX11=no",
	"-o", "ClearAllForwardings=yes",
	"-o", "PermitLocalCommand=no",
	"-o", "ServerAliveInterval=15",
	"-o", "ServerAliveCountMax=4",
	"-o", "ConnectTimeout=15",
}

type quietKey struct{}

func Quietly(ctx context.Context) context.Context {
	return context.WithValue(ctx, quietKey{}, true)
}

func AsksNothing(ctx context.Context) bool {
	q, _ := ctx.Value(quietKey{}).(bool)
	return q
}

func Shared(dir string) []string {
	return []string{"-o", "ControlMaster=auto", "-o", "ControlPath=" + dir + "/%C", "-o", "ControlPersist=600"}
}

func Args(t Target, dir string, remote ...string) []string {
	a := append([]string{}, Hardened...)
	if dir != "" {
		a = append(a, Shared(dir)...)
	}
	if t.Port != 0 {
		a = append(a, "-p", strconv.Itoa(t.Port))
	}
	if t.Key != "" {
		a = append(a, "-i", t.Key)
	}
	if t.Jump != "" {
		a = append(a, "-J", t.Jump)
	}
	a = append(a, "--", t.Dest)
	return append(a, remote...)
}

func (t Target) AsRoot() Target {
	if i := strings.LastIndex(t.Dest, "@"); i >= 0 {
		t.Dest = t.Dest[i+1:]
	}
	t.Dest = "root@" + t.Dest
	return t
}

func (t Target) String() string {
	var b strings.Builder
	b.WriteString(t.Dest)
	if t.Port != 0 {
		b.WriteString(" -p " + strconv.Itoa(t.Port))
	}
	if t.Key != "" {
		b.WriteString(" -i " + t.Key)
	}
	if t.Jump != "" {
		b.WriteString(" -J " + t.Jump)
	}
	return b.String()
}
