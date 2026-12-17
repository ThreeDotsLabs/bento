package app

import (
	"strings"
	"sync"

	"github.com/ThreeDotsLabs/bento/internal/adapters/spawn"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
)

type sshHosts struct {
	mu sync.Mutex
	by map[forge.SSHRemote]*sshHost
}

type sshHost struct {
	done chan struct{}
	host string
}

func (a *App) sshHostOf(rawURL string) (string, bool) {
	r, ok := forge.SSHRemoteOf(rawURL)
	if !ok {
		return "", false
	}
	r.SCP = false
	a.ssh.mu.Lock()
	if a.ssh.by == nil {
		a.ssh.by = map[forge.SSHRemote]*sshHost{}
	}
	e, ok := a.ssh.by[r]
	if !ok {
		e = &sshHost{done: make(chan struct{})}
		a.ssh.by[r] = e
	}
	a.ssh.mu.Unlock()
	if ok {
		<-e.done
		return e.host, true
	}
	e.host = a.readSSHHost(r)
	close(e.done)
	return e.host, true
}

func (a *App) readSSHHost(r forge.SSHRemote) string {
	written := strings.ToLower(r.Host)
	if _, builtin := forge.BuiltinKind(written); builtin {
		return written
	}
	args := []string{"-G"}
	if r.User != "" {
		args = append(args, "-l", r.User)
	}
	if r.Port != "" {
		args = append(args, "-p", r.Port)
	}
	if a.Forges.SSHConfig != "" {
		args = append(args, "-F", a.Forges.SSHConfig)
	}
	out, _, err := a.programs().Spawn(spawn.Cmd{Path: "ssh", Args: append(args, r.Host)})
	if err != nil {
		return written
	}
	if h := forge.CodeHostOfSSH(forge.SSHConfigHostname(out)); h != "" {
		return h
	}
	return written
}

func (a *App) sshHostKnown(r forge.SSHRemote) string {
	r.SCP = false
	a.ssh.mu.Lock()
	e := a.ssh.by[r]
	a.ssh.mu.Unlock()
	if e != nil {
		select {
		case <-e.done:
			return e.host
		default:
		}
	}
	return strings.ToLower(r.Host)
}

func (a *App) sshAlias(host string) bool {
	h := strings.ToLower(strings.TrimSpace(host))
	if h == "" {
		return false
	}
	a.ssh.mu.Lock()
	defer a.ssh.mu.Unlock()
	for r, e := range a.ssh.by {
		if !strings.EqualFold(r.Host, h) {
			continue
		}
		select {
		case <-e.done:
			if e.host != h {
				return true
			}
		default:
		}
	}
	return false
}

func (a *App) parseRemoteIn(dir, url string) (forge.Repo, error) {
	if remenv.IsHostsPath(dir) {
		return a.parseRemoteAs(url, "")
	}
	return a.parseRemote(url)
}
