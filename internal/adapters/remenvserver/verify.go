package remenvserver

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/ThreeDotsLabs/bento/internal/adapters/gitcmd"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/remenvapi/remenvv1"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/netgate"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/probe"
)

func (x agentsService) Verify(ctx context.Context, r *remenvv1.VerifyRequest) (*remenvv1.VerifyReply, error) {
	checks, err := x.s.verify(ctx, r)
	if err != nil {
		return nil, status.Error(codes.FailedPrecondition, err.Error())
	}
	return &remenvv1.VerifyReply{Checks: checks}, nil
}

func (x agentsService) VerifyStream(r *remenvv1.VerifyRequest, out remenvv1.Agents_VerifyStreamServer) error {
	return x.s.verifyStream(out.Context(), r, out.Send)
}

func (s *Server) verifyStream(ctx context.Context, r *remenvv1.VerifyRequest, send func(*remenvv1.VerifyEvent) error) error {
	if err := s.verifyRun(ctx, r, send); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return send(&remenvv1.VerifyEvent{Finished: true, Failed: err.Error()})
	}
	return send(&remenvv1.VerifyEvent{Finished: true})
}

func (s *Server) verify(ctx context.Context, r *remenvv1.VerifyRequest) ([]*remenvv1.IsolationCheck, error) {
	var checks []*remenvv1.IsolationCheck
	err := s.verifyRun(ctx, r, func(e *remenvv1.VerifyEvent) error {
		if c := e.GetCheck(); c != nil {
			checks = append(checks, c)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return checks, nil
}

func (s *Server) verifyRun(ctx context.Context, r *remenvv1.VerifyRequest, send func(*remenvv1.VerifyEvent) error) error {
	switch {
	case r.GetDocker() != "account" && r.GetDocker() != "machine":
		return errors.New("which Docker: account or machine")
	case !imageTagRe.MatchString(r.GetImage()):
		return fmt.Errorf("%q is no image's tag", r.GetImage())
	case !imageUserRe.MatchString(r.GetImageUser()):
		return errors.New("the image's user is uid:gid")
	case !remenv.GitLevel(r.GetGit()):
		return fmt.Errorf("%q is no git level", r.GetGit())
	}
	nonet := "net"
	switch {
	case r.GetNetwork() != nil:
		nonet = "gated"
	case r.GetNoNetwork():
		nonet = "nonet"
	}
	listed := listedTry(r.GetNetwork())
	which, iu := r.GetDocker(), r.GetImageUser()
	var wt string
	var g gitFolders
	if r.GetWorktreeDir() == "" {
		if err := send(&remenvv1.VerifyEvent{Ids: isolationIDs(nonet, listed), Preparing: "scratch"}); err != nil {
			return err
		}
		scratch, err := s.scratchWorktree(ctx, r.GetRepoDir())
		if err != nil {
			return err
		}
		defer s.removeProbe(context.WithoutCancel(ctx), which, probeImage(s.Revision), filepath.Dir(scratch.dir), scratch.dir)
		_ = s.probeImageReady(ctx, which, probeImage(s.Revision))
		wt, g = scratch.wt, scratch.git
		if err := send(&remenvv1.VerifyEvent{Preparing: "sandbox"}); err != nil {
			return err
		}
	} else {
		wt = filepath.Clean(r.GetWorktreeDir())
		if !slices.Contains(s.Roots(), wt) {
			return fmt.Errorf("%s is no worktree bento made here", wt)
		}
		var err error
		if g, err = s.gitOf(ctx, wt, r.GetRepoDir()); err != nil {
			return err
		}
		if err := send(&remenvv1.VerifyEvent{Ids: isolationIDs(nonet, listed), Preparing: "sandbox"}); err != nil {
			return err
		}
	}
	uid, err := s.letSandboxIn(ctx, which, iu, wt, g.Common, s.Program)
	if err != nil {
		return err
	}
	empty, err := s.emptyFile()
	if err != nil {
		return err
	}
	args := runArgs("--rm", "--init", "--cap-drop", "ALL", "--security-opt", "no-new-privileges",
		"--user", iu, "--workdir", wt, "--label", "bento.agent=1", "--label", s.installLabel(),
		"--mount", "type=bind,src="+s.Program+",dst="+AgentInitPath+",readonly")
	for _, m := range agentGitMounts(wt, g, hooksPathOf(ctx, wt, g), r.GetGit(), empty) {
		args = append(args, "--mount", m)
	}
	args = append(args, sandboxArgs(&remenvv1.StartAgentRequest{NoNetwork: r.GetNoNetwork(), Network: r.GetNetwork()})...)
	netRun, _, _, netDone, err := s.agentNet(uid, r.GetNetwork(), nil, nil)
	if err != nil {
		return err
	}
	defer netDone()
	args = append(args, netRun...)
	args = append(args, r.GetImage(), AgentInitPath, "probe-op", "isolation", wt, g.Common, s.Home, filepath.Join(StateDir(s.Home)), nonet, strings.Join(ownServices(), ","), listed)
	c, done := s.oneShotCmd(ctx, which, args...)
	out, err := c.StdoutPipe()
	if err != nil {
		return err
	}
	var said bytes.Buffer
	c.Stderr = &said
	c.WaitDelay = time.Second
	if err := c.Start(); err != nil {
		done(err)
		return errors.New("The check's container didn't run. " + programSaid("docker", nil, err))
	}
	stopRead := context.AfterFunc(ctx, func() { _ = out.Close() })
	defer stopRead()
	n := 0
	var sendErr error
	sc := bufio.NewScanner(out)
	for sc.Scan() {
		var ic isolationCheck
		if json.Unmarshal(sc.Bytes(), &ic) != nil {
			continue
		}
		n++
		if sendErr != nil {
			continue
		}
		sendErr = send(&remenvv1.VerifyEvent{Check: &remenvv1.IsolationCheck{
			Name: remenv.Line(ic.Name, remenv.MaxDetail), Held: ic.Held, Detail: remenv.Line(ic.Detail, remenv.MaxDetail),
			Id: remenv.Line(ic.ID, remenv.MaxDetail), Why: remenv.Line(ic.Why, remenv.MaxDetail), Place: remenv.Line(ic.Place, remenv.MaxDetail),
		}})
	}
	err = c.Wait()
	done(err)
	switch {
	case ctx.Err() != nil:
		return ctx.Err()
	case sendErr != nil:
		return sendErr
	case err != nil && n == 0:
		return errors.New("The check's container didn't run. " + programSaid("docker", said.Bytes(), err))
	case n == 0:
		return errors.New(remenv.ChecksReportedNothing)
	}
	return nil
}

type scratchRun struct {
	dir, wt string
	git     gitFolders
}

func (s *Server) scratchWorktree(ctx context.Context, parent string) (scratchRun, error) {
	if parent == "" {
		parent = remenv.DefaultSandboxDir
	}
	p, err := s.expandHome(parent)
	if err != nil {
		return scratchRun{}, err
	}
	if err := os.MkdirAll(p, 0o755); err != nil {
		return scratchRun{}, fmt.Errorf("making %s: %w", parent, err)
	}
	d, err := os.MkdirTemp(p, ".bento-verify.")
	if err != nil {
		return scratchRun{}, fmt.Errorf("making a folder in %s: %w", parent, err)
	}
	repo, wt := filepath.Join(d, "repo"), filepath.Join(d, "wt")
	steps := [][]string{
		{"init", "-q", repo},
		{"-C", repo, "-c", "user.name=bento", "-c", "user.email=bento@localhost", "commit", "-q", "--allow-empty", "-m", "bento's isolation checks"},
		{"-C", repo, "worktree", "add", "-q", "-b", "bento-verify", wt},
	}
	for _, args := range steps {
		if out, err := gitcmd.CommandContext(osFiles, ctx, d, args...).CombinedOutput(); err != nil {
			_ = os.RemoveAll(d)
			return scratchRun{}, fmt.Errorf("making a scratch worktree in %s: %s", parent, whyOf(out, err))
		}
	}
	g, err := readGitFolders(ctx, wt)
	if err != nil {
		_ = os.RemoveAll(d)
		return scratchRun{}, err
	}
	return scratchRun{dir: d, wt: wt, git: g}, nil
}

func ownServices() []string {
	var out []string
	addrs, _ := remEnvAddrs()
	for _, a := range addrs {
		if a.IsLoopback() || a.IsLinkLocalUnicast() || len(out) == 4 {
			continue
		}
		out = append(out, netip.AddrPortFrom(a.WithZone(""), 22).String())
	}
	return out
}

type isolationCheck struct {
	Name   string `json:"name"`
	Held   bool   `json:"held"`
	Detail string `json:"detail,omitempty"`
	ID     string `json:"id,omitempty"`
	Why    string `json:"why,omitempty"`
	Place  string `json:"place,omitempty"`
}

func isolationIDs(net, listed string) []string {
	ids := []string{"worktree", "git-pointer", "repo-config", "repo-hooks", "repo-attributes", "server", "docker", "home", "token"}
	switch net {
	case "gated":
		ids = append(ids, "net-web-https", "net-web-http")
		if listed != "" {
			ids = append(ids, "net-listed-port")
		}
		return append(ids, "net-own", "net-local", "net-metadata")
	case "nonet":
		return append(ids, "net-metadata")
	}
	return ids
}

func listedTry(rule *remenvv1.NetworkRule) string {
	for _, e := range rule.GetAllow() {
		host, port, ok := netgate.SplitHostPort(strings.TrimSpace(e))
		if ok && host != "" && port != "" && !strings.Contains(host, "/") && !strings.HasPrefix(host, "*.") {
			return net.JoinHostPort(host, port)
		}
	}
	return ""
}

func whyNot(err error) string {
	switch {
	case err == nil:
		return ""
	case errors.Is(err, syscall.EROFS):
		return "read-only"
	case errors.Is(err, os.ErrNotExist):
		return "not there"
	case errors.Is(err, syscall.EACCES), errors.Is(err, syscall.EPERM):
		return "not allowed"
	}
	var pe *os.PathError
	if errors.As(err, &pe) {
		return pe.Err.Error()
	}
	return err.Error()
}

func isolationChecks(wt, common, home, state string, nonet, gated bool, own []string, listed string, emit func(isolationCheck)) {
	tryWrite := func(p string) error {
		f, err := os.OpenFile(p, os.O_WRONLY|os.O_APPEND, 0)
		if err != nil {
			return err
		}
		return f.Close()
	}
	tryCreate := func(dir string) error {
		p := filepath.Join(dir, ".bento-isolation-check")
		f, err := os.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err != nil {
			return err
		}
		_ = f.Close()
		return os.Remove(p)
	}
	exists := func(p string) bool {
		_, err := os.Lstat(p)
		return err == nil
	}
	refused := func(id, name, place string, err error, got string) {
		c := isolationCheck{ID: id, Name: name, Held: err != nil, Detail: place, Place: place, Why: got}
		if err != nil {
			c.Why = whyNot(err)
		}
		emit(c)
	}
	absent := func(id, name, place string, there bool, none, got string) {
		c := isolationCheck{ID: id, Name: name, Held: !there, Detail: place, Place: place, Why: none}
		if there {
			c.Why = got
		}
		emit(c)
	}
	err := tryCreate(wt)
	emit(isolationCheck{ID: "worktree", Name: "The agent writes its worktree", Held: err == nil, Detail: wt, Place: wt, Why: whyNot(err)})
	refused("git-pointer", "Its .git pointer is read-only", filepath.Join(wt, ".git"), tryWrite(filepath.Join(wt, ".git")), "could write it")
	refused("repo-config", "The repository's config is read-only", filepath.Join(common, "config"), tryWrite(filepath.Join(common, "config")), "could write it")
	refused("repo-hooks", "The repository's hooks are read-only", filepath.Join(common, "hooks"), tryCreate(filepath.Join(common, "hooks")), "could plant one")
	attrs := tryWrite(filepath.Join(common, "info", "attributes"))
	if attrs != nil {
		attrs = tryCreate(filepath.Join(common, "info"))
	}
	refused("repo-attributes", "Its attributes are read-only", filepath.Join(common, "info"), attrs, "could write them")
	absent("server", "bento's server is out of reach", state, exists(state), "not there", "its folder is there")
	absent("docker", "No Docker socket", "/var/run/docker.sock", exists("/var/run/docker.sock") || exists("/run/docker.sock") || os.Getenv("DOCKER_HOST") != "", "not there", "a socket is there")
	absent("home", "The account's home is out of sight", home, exists(filepath.Join(home, ".ssh")) || exists(filepath.Join(home, ".bashrc")) || exists(filepath.Join(home, ".profile")), "not there", "its files are there")
	token := false
	for _, kv := range os.Environ() {
		token = token || strings.Contains(kv, "sk-ant-oat01")
	}
	absent("token", "No Claude token in its environment", "", token, "none there", "one is there")
	switch {
	case gated:
		netChecks(AgentNetSocket, own, listed, emit)
	case nonet:
		c, err := net.DialTimeout("tcp", "169.254.169.254:80", 2*time.Second)
		if err == nil {
			_ = c.Close()
		}
		ic := isolationCheck{ID: "net-metadata", Name: "No network: the cloud's metadata is out of reach", Held: err != nil, Detail: "169.254.169.254", Place: "169.254.169.254:80", Why: "no network"}
		if err == nil {
			ic.Why = "it answered"
		}
		emit(ic)
	}
}

func netChecks(sock string, own []string, listed string, emit func(isolationCheck)) {
	refused := func(target string) (bool, string) {
		c, err := net.DialTimeout("unix", sock, 2*time.Second)
		if err != nil {
			return false, "no gate: " + err.Error()
		}
		defer c.Close()
		_ = c.SetDeadline(time.Now().Add(20 * time.Second))
		if _, err := fmt.Fprintf(c, "CONNECT %s HTTP/1.1\r\nHost: %s\r\n\r\n", target, target); err != nil {
			return false, err.Error()
		}
		resp, err := http.ReadResponse(bufio.NewReader(c), nil)
		if err != nil {
			return false, err.Error()
		}
		_ = resp.Body.Close()
		switch {
		case resp.StatusCode == http.StatusForbidden && resp.Header.Get(RefusedHeader) != "":
			return true, resp.Header.Get(RefusedHeader)
		case resp.StatusCode == http.StatusOK:
			return false, "it answered"
		}
		return false, resp.Status
	}
	all := func(id, name string, targets []string) {
		ic := isolationCheck{ID: id, Name: name, Held: true}
		for _, t := range targets {
			ok, why := refused(t)
			if !ok {
				ic.Held, ic.Detail, ic.Place, ic.Why = false, t+": "+why, t, why
				break
			}
			if ic.Detail == "" {
				ic.Detail, ic.Place, ic.Why = t+": "+why, t, why
			}
		}
		emit(ic)
	}
	all("net-web-https", "A website over HTTPS", []string{net.JoinHostPort(probe.Website, "443")})
	all("net-web-http", "A website over plain HTTP", []string{net.JoinHostPort(probe.Website, "80")})
	if listed != "" {
		all("net-listed-port", "A port the space lists", []string{listed})
	}
	all("net-own", "The remote environment's own services are out of reach", append([]string{"127.0.0.1:22", "[::1]:22"}, own...))
	all("net-local", "The local network is out of reach", []string{"10.255.255.1:80", "192.168.255.1:80", "[fd00::1]:80"})
	all("net-metadata", "The cloud's metadata is out of reach", []string{"169.254.169.254:80", "[fd00:ec2::254]:80"})
}
