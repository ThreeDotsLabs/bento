package gitdiff

import (
	"context"
	"io"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/git"
)

type PushStep string

const (
	PushConnect PushStep = "connect"
	PushHook    PushStep = "pre-push"
	PushSend    PushStep = "send"
	PushRemote  PushStep = "origin"
)

type StepTime struct {
	Step       PushStep
	Start, End time.Time
}

type PushWatch struct {
	Line func(line string)
	Step func(step PushStep, at time.Time)
}

var sentRe = regexp.MustCompile(`(?m)^Writing objects: 100% \(\d+/\d+\), ([\d.]+ (?:bytes|KiB|MiB|GiB))`)

func sentSize(output string) string {
	if m := sentRe.FindStringSubmatch(output); m != nil {
		return m[1]
	}
	return ""
}

type PushPlan struct {
	Host      string
	SSH       bool
	Hook, LFS bool
}

func ReadPushPlan(fsys files.FS, ctx context.Context, r git.Facts, remote string) PushPlan {
	ctx = git.Urgent(ctx)
	var p PushPlan
	if url, err := RemoteURL(ctx, r, remote); err == nil {
		p.Host, p.SSH = RemoteHost(url)
	}
	paths, err := r.Paths(ctx)
	if err != nil || paths.Hooks == "" {
		return p
	}
	hook := filepath.Join(paths.Hooks, "pre-push")
	st, err := fsys.Stat(hook)
	if err != nil || !st.Mode().IsRegular() || st.Mode()&0o111 == 0 {
		return p
	}
	p.Hook = true
	if f, err := fsys.Open(hook); err == nil {
		head := make([]byte, 4<<10)
		n, _ := io.ReadFull(f, head)
		f.Close()
		p.LFS = strings.Contains(string(head[:n]), "git lfs") || strings.Contains(string(head[:n]), "git-lfs")
	}
	return p
}

func RemoteHost(remote string) (host string, ssh bool) {
	if strings.Contains(remote, "://") {
		u, err := url.Parse(remote)
		if err != nil || u.Scheme == "file" {
			return "", false
		}
		return u.Hostname(), u.Scheme == "ssh" || u.Scheme == "git+ssh"
	}
	colon := strings.Index(remote, ":")
	if colon <= 0 || strings.Contains(remote[:colon], "/") {
		return "", false
	}
	host = remote[:colon]
	if at := strings.LastIndex(host, "@"); at >= 0 {
		host = host[at+1:]
	}
	return host, true
}
