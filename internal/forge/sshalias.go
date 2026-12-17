package forge

import (
	"bufio"
	"bytes"
	"net/netip"
	"net/url"
	"strings"
)

type SSHRemote struct {
	User, Host, Port string
	SCP              bool
}

func SSHRemoteOf(raw string) (SSHRemote, bool) {
	raw = strings.TrimSpace(raw)
	var r SSHRemote
	if i := strings.Index(raw, "://"); i >= 0 {
		switch strings.ToLower(raw[:i]) {
		case "ssh", "git+ssh", "ssh+git":
		default:
			return SSHRemote{}, false
		}
		u, err := url.Parse(raw)
		if err != nil {
			return SSHRemote{}, false
		}
		r = SSHRemote{User: u.User.Username(), Host: u.Hostname(), Port: u.Port()}
	} else {
		m := rawSCPLike.FindStringSubmatch(raw)
		if m == nil {
			return SSHRemote{}, false
		}
		r = SSHRemote{Host: m[1], SCP: true}
		if at := strings.Index(raw, "@"); at >= 0 && at < strings.Index(raw, ":") {
			r.User = raw[:at]
		}
	}
	if !sshWord(r.Host) || r.User != "" && !sshWord(r.User) || strings.Trim(r.Port, "0123456789") != "" {
		return SSHRemote{}, false
	}
	return r, true
}

func sshWord(s string) bool {
	if s == "" || s[0] == '-' {
		return false
	}
	for _, c := range s {
		if c <= ' ' || c == 0x7f {
			return false
		}
	}
	return true
}

func (r SSHRemote) URL(repo Repo) string {
	user := ""
	if r.User != "" {
		user = r.User + "@"
	}
	if r.SCP {
		return user + r.Host + ":" + repo.String() + ".git"
	}
	host := r.Host
	if strings.Contains(host, ":") {
		host = "[" + host + "]"
	}
	if r.Port != "" {
		host += ":" + r.Port
	}
	return "ssh://" + user + host + "/" + repo.String() + ".git"
}

func SSHConfigHostname(out []byte) string {
	sc := bufio.NewScanner(bytes.NewReader(out))
	for sc.Scan() {
		k, v, ok := strings.Cut(strings.TrimSpace(sc.Text()), " ")
		if ok && strings.EqualFold(k, "hostname") {
			return strings.ToLower(strings.TrimSpace(v))
		}
	}
	return ""
}

func CodeHostOfSSH(host string) string {
	h := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(host), "."))
	if _, err := netip.ParseAddr(strings.Trim(h, "[]")); err == nil {
		return ""
	}
	switch h {
	case "ssh.github.com":
		return "github.com"
	case "altssh.gitlab.com":
		return "gitlab.com"
	}
	return h
}
