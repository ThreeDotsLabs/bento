package remenvserver

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/ThreeDotsLabs/bento/internal/adapters/gitcmd"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/remenvapi/remenvv1"
	"github.com/ThreeDotsLabs/bento/internal/said"
	"github.com/ThreeDotsLabs/bento/internal/worktree"
)

var branchName = regexp.MustCompile(`^[A-Za-z0-9._/][A-Za-z0-9._/-]{0,199}$`)

func validBranch(b string) error {
	if !branchName.MatchString(b) || strings.Contains(b, "..") || strings.HasSuffix(b, ".lock") || strings.HasSuffix(b, "/") || strings.Contains(b, "//") {
		return errors.New(b + " is no branch name bento gives git")
	}
	return nil
}

func validOrigin(o string) error {
	switch {
	case o == "" || strings.HasPrefix(o, "-") || strings.ContainsAny(o, " \t\n\x00"):
	case strings.HasPrefix(o, "ext::") || strings.Contains(o, "::"):
	case strings.HasPrefix(o, "https://") && strings.Contains(strings.SplitN(strings.TrimPrefix(o, "https://"), "/", 2)[0], "@"):
		return errors.New("origin's address carries a sign-in: bento doesn't send it to a remote environment")
	case strings.HasPrefix(o, "https://") || strings.HasPrefix(o, "ssh://") || strings.HasPrefix(o, "/"):
		return nil
	case regexp.MustCompile(`^[A-Za-z0-9._-]+@[A-Za-z0-9.-]+:[A-Za-z0-9._/~-]+$`).MatchString(o):
		return nil
	}
	return errors.New(o + " is no repository bento clones")
}

func (s *Server) addWorktree(ctx context.Context, r *remenvv1.AddWorktreeRequest, send func(*remenvv1.Progress) error) error {
	startSeed := ""
	if r.GetStartSeed() != "" {
		p, err := s.seedPath(r.GetStartSeed())
		if err != nil {
			return err
		}
		defer func() { _ = os.Remove(p) }()
		startSeed = p
	}
	if r.GetOrigin() != "" {
		if err := validOrigin(r.GetOrigin()); err != nil {
			return err
		}
	}
	if err := validBranch(r.GetBranch()); err != nil {
		return err
	}
	start := "origin/HEAD"
	if r.GetBase() != "" {
		if err := validBranch(r.GetBase()); err != nil {
			return err
		}
		start = "origin/" + r.GetBase()
	}
	if r.GetStart() != "" {
		if !commitName.MatchString(r.GetStart()) {
			return errors.New(r.GetStart() + " is no commit bento names")
		}
		start = r.GetStart()
	} else if r.GetStartSeed() != "" {
		return errors.New("a bundle for the start comes with the commit it starts at")
	}
	for _, d := range []string{r.GetRepoDir(), r.GetWorktreeDir()} {
		if why := remenv.SandboxDirProblem(d); why != "" {
			return errors.New(d + ": " + why)
		}
	}
	repo, err := s.expandHome(r.GetRepoDir())
	if err != nil {
		return err
	}
	wt, err := s.expandHome(r.GetWorktreeDir())
	if err != nil {
		return err
	}
	home := filepath.Clean(s.Home)
	for _, d := range []string{repo, wt} {
		if !strings.HasPrefix(filepath.Clean(d), home+string(filepath.Separator)) {
			return errors.New(d + " is no folder under the account's home")
		}
	}
	real, why := worktree.Landing(osFiles, home, repo, wt)
	if why != "" {
		return errors.New("the worktree's folder " + wt + " " + why)
	}
	run := func(step, text string, dir string, args ...string) error {
		_ = send(&remenvv1.Progress{Step: step, Text: text})
		var cmd *exec.Cmd
		if args[0] == "clone" || args[0] == "fetch" {
			cmd = gitcmd.Fetch(osFiles, dir, args...)
		} else {
			cmd = gitcmd.CommandContext(osFiles, ctx, dir, append([]string{"-c", "core.attributesFile=/dev/null"}, args...)...)
		}
		cmd.Env = append(cmd.Env, "GIT_ASKPASS=/bin/false", "SSH_ASKPASS=/bin/false", "GCM_INTERACTIVE=never")
		var out bytes.Buffer
		cmd.Stdout, cmd.Stderr = &out, &out
		if err := cmd.Start(); err != nil {
			return errors.New(gitSaid(out.String(), err))
		}
		stop := context.AfterFunc(ctx, func() { _ = cmd.Process.Kill() })
		defer stop()
		if err := cmd.Wait(); err != nil {
			for _, l := range strings.Split(said.Tail(out.String(), gitLogLines), "\n") {
				if strings.TrimSpace(l) != "" {
					_ = send(&remenvv1.Progress{Step: step, Text: remenv.Line(l, remenv.MaxDetail)})
				}
			}
			return errors.New(gitFailed(out.String(), err))
		}
		return nil
	}
	_, cloned := os.Stat(filepath.Join(repo, ".git"))
	switch {
	case cloned != nil && r.GetSeed() != "":
		seed, err := s.seedPath(r.GetSeed())
		if err != nil {
			return err
		}
		defer func() { _ = os.Remove(seed) }()
		if err := os.MkdirAll(filepath.Dir(repo), 0o700); err != nil {
			return err
		}
		if err := run("clone", "cloning the repository this Mac sent", filepath.Dir(repo), "init", "-q", "--", repo); err != nil {
			return err
		}
		if err := run("clone", "taking what this Mac sent", repo, "-c", "transfer.fsckObjects=true", "fetch", "--no-tags", "--", seed, seedRefspecs[0], seedRefspecs[1]); err != nil {
			return err
		}
		if r.GetOrigin() != "" {
			if err := run("clone", "its origin: "+r.GetOrigin(), repo, "remote", "add", "origin", r.GetOrigin()); err != nil {
				return err
			}
		}
	case cloned != nil && r.GetOrigin() == "":
		return errors.New("the space has no origin, and the Mac sent nothing to make its clone from")
	case cloned != nil:
		if err := os.MkdirAll(filepath.Dir(repo), 0o700); err != nil {
			return err
		}
		if err := run("clone", "cloning "+r.GetOrigin(), filepath.Dir(repo), "clone", "--no-checkout", "--", r.GetOrigin(), repo); err != nil {
			return err
		}
	case r.GetSeed() != "":
		seed, err := s.seedPath(r.GetSeed())
		if err != nil {
			return err
		}
		defer func() { _ = os.Remove(seed) }()
		if err := run("fetch", "fetching what this Mac sent", repo, "-c", "transfer.fsckObjects=true", "fetch", "--no-tags", "--", seed, seedRefspecs[0], seedRefspecs[1]); err != nil {
			return err
		}
		if err := s.keepOrigin(ctx, repo, r.GetOrigin(), run); err != nil {
			return err
		}
	case r.GetOrigin() == "":
	default:
		if err := s.keepOrigin(ctx, repo, r.GetOrigin(), run); err != nil {
			return err
		}
		if err := run("fetch", "fetching origin", repo, "fetch", "--", "origin"); err != nil {
			return err
		}
	}
	if startSeed != "" {
		defer func() { _ = dropStartRefs(context.WithoutCancel(ctx), repo) }()
		if err := run("fetch", "taking what this Mac sent", repo, "-c", "transfer.fsckObjects=true", "fetch", "--no-tags", "--no-write-fetch-head", "--", startSeed, startRefspec); err != nil {
			return err
		}
		_ = os.Remove(startSeed)
	}
	if r.GetStart() != "" {
		if err := run("worktree", "finding "+r.GetStart(), repo, "rev-parse", "--verify", "--quiet", "--end-of-options", r.GetStart()+"^{commit}"); err != nil {
			return errors.New(r.GetStart() + " isn't in this remote environment: this Mac didn't send it")
		}
	}
	add := append(repoFiltersOff(ctx, filepath.Join(repo, ".git")), "worktree", "add")
	at, err := worktree.MakeParent(osFiles, real)
	if err != nil {
		return fmt.Errorf("the worktree's folder %s can't be made: %w", wt, err)
	}
	defer at.Close()
	if r.GetExisting() {
		how, err := existingStart(ctx, repo, r.GetBranch(), r.GetStart())
		if err != nil {
			return err
		}
		switch how {
		case startAsItIs:
			add = append(add, "--", at.Path, r.GetBranch())
		case startMoveUp:
			add = append(add, "--no-track", "-B", r.GetBranch(), "--", at.Path, start)
		default:
			if r.GetStart() == "" {
				start = "origin/" + r.GetBranch()
			}
			add = append(add, "-b", r.GetBranch(), "--", at.Path, start)
		}
	} else {
		add = append(add, "--no-track", "-b", r.GetBranch(), "--", at.Path, start)
	}
	if err := run("worktree", "adding the worktree", repo, add...); err != nil {
		return err
	}
	if err := landedWhereMade(repo, wt, r.GetBranch(), at); err != nil {
		return err
	}
	if startSeed != "" {
		if err := dropStartRefs(ctx, repo); err != nil {
			return err
		}
	}
	for _, d := range []string{repo, wt} {
		if err := os.Chmod(d, 0o700); err != nil {
			return err
		}
	}
	if err := s.AddRoot(wt); err != nil {
		return err
	}
	if err := s.recordGit(ctx, wt); err != nil {
		return err
	}
	if err := s.AddRoot(filepath.Join(repo, ".git")); err != nil {
		return err
	}
	return send(&remenvv1.Progress{Step: "worktree", Text: "added " + r.GetWorktreeDir(), Finished: true})
}

func (s *Server) keepOrigin(ctx context.Context, repo, origin string, run func(step, text, dir string, args ...string) error) error {
	if origin == "" {
		return nil
	}
	if _, err := gitcmd.Run(osFiles, repo, "remote", "get-url", "origin"); err == nil {
		return nil
	}
	return run("clone", "its origin: "+origin, repo, "remote", "add", "origin", origin)
}

const gitLogLines = 20

var noCredentials = regexp.MustCompile(`could not read (?:Username|Password) for '(?:[a-z]+://)?([^/']+)`)

func gitFailed(out string, err error) string {
	if m := noCredentials.FindStringSubmatch(out); m != nil {
		return "This account has no credentials for " + m[1] + ". " + gitSaid(out, err)
	}
	return gitSaid(out, err)
}

func gitSaid(out string, err error) string {
	var kept []string
	for _, l := range strings.Split(out, "\n") {
		t := strings.TrimSpace(l)
		if strings.HasPrefix(t, "hint:") || strings.HasPrefix(t, "Cloning into ") || strings.HasPrefix(t, "Preparing worktree ") ||
			t == "Please make sure you have the correct access rights" || t == "and the repository exists." ||
			strings.Contains(t, "askpass response from '/bin/false'") {
			continue
		}
		kept = append(kept, l)
	}
	return remenv.FailedBy("", "git", strings.Join(kept, "\n"), err).Said()
}

type gitService struct {
	remenvv1.UnimplementedGitServer
	s *Server
}

func (x gitService) AddWorktree(r *remenvv1.AddWorktreeRequest, out remenvv1.Git_AddWorktreeServer) error {
	if r.GetStart() != "" || r.GetStartSeed() != "" || r.GetExisting() {
		return status.Error(codes.InvalidArgument, "a start or an existing branch goes through AddWorktreeFrom")
	}
	return x.s.addWorktree(out.Context(), r, out.Send)
}

func (x gitService) AddWorktreeFrom(r *remenvv1.AddWorktreeRequest, out remenvv1.Git_AddWorktreeFromServer) error {
	return x.s.addWorktree(out.Context(), r, out.Send)
}

const maxGitStdin = 64 << 20

const gitChunk = 256 << 10

func (x gitService) Run(r *remenvv1.GitRunRequest, out remenvv1.Git_RunServer) error {
	if len(r.GetStdin()) > maxGitStdin {
		return status.Error(codes.InvalidArgument, "a git's standard input is at most 64 MiB")
	}
	req := remenv.GitRequest{Dir: r.GetDir(), Args: r.GetArgs(), Env: r.GetEnv(), Prefix: r.GetPrefix()}
	if err := req.Check(); err != nil {
		return status.Error(codes.InvalidArgument, err.Error())
	}
	var mu sync.Mutex
	var sendErr error
	send := func(m *remenvv1.GitRunOutput) {
		mu.Lock()
		defer mu.Unlock()
		if sendErr == nil {
			sendErr = out.Send(m)
		}
	}
	stdout := &chunker{send: func(b []byte) { send(&remenvv1.GitRunOutput{Stdout: b}) }}
	stderr := &chunker{send: func(b []byte) { send(&remenvv1.GitRunOutput{Stderr: b}) }}
	code := runGit(out.Context(), x.s.Home, req, bytes.NewReader(r.GetStdin()), stdout, stderr)
	stdout.flush()
	stderr.flush()
	send(&remenvv1.GitRunOutput{Exited: true, Code: int32(code)})
	mu.Lock()
	defer mu.Unlock()
	return sendErr
}

type chunker struct {
	send func([]byte)
	buf  []byte
}

func (c *chunker) Write(p []byte) (int, error) {
	c.buf = append(c.buf, p...)
	for len(c.buf) >= gitChunk {
		c.send(slices.Clone(c.buf[:gitChunk]))
		c.buf = c.buf[gitChunk:]
	}
	return len(p), nil
}

func (c *chunker) flush() {
	if len(c.buf) > 0 {
		c.send(slices.Clone(c.buf))
		c.buf = nil
	}
}

func repoFiltersOff(ctx context.Context, gitDir string) []string {
	out, err := gitcmd.CommandContext(osFiles, ctx, gitDir, "config", "--file", filepath.Join(gitDir, "config"), "--name-only", "--get-regexp", `^filter\.`).Output()
	if err != nil {
		return nil
	}
	seen := map[string]bool{}
	var args []string
	for _, key := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		name, ok := strings.CutPrefix(key, "filter.")
		if !ok {
			continue
		}
		i := strings.LastIndex(name, ".")
		if i <= 0 || seen[name[:i]] {
			continue
		}
		n := name[:i]
		seen[n] = true
		args = append(args, "-c", "filter."+n+".smudge=cat", "-c", "filter."+n+".clean=cat", "-c", "filter."+n+".process=", "-c", "filter."+n+".required=false")
	}
	return args
}

var commitName = regexp.MustCompile(`^[0-9a-f]{40}([0-9a-f]{24})?$`)

const startRefspec = "+refs/*:refs/bento/start/*"

func dropStartRefs(ctx context.Context, repo string) error {
	cmd := gitcmd.CommandContext(osFiles, ctx, repo, "for-each-ref", "--format=delete %(refname)", "refs/bento/start/")
	out, err := cmd.Output()
	if err != nil {
		return errors.New("the start's refs weren't listed. " + programSaid("git", out, err))
	}
	if len(out) == 0 {
		return nil
	}
	upd := gitcmd.CommandContext(osFiles, ctx, repo, "update-ref", "--stdin")
	upd.Stdin = bytes.NewReader(out)
	if said, err := upd.CombinedOutput(); err != nil {
		return errors.New("the start's refs weren't dropped. " + programSaid("git", said, err))
	}
	return nil
}

const (
	startNew = iota
	startAsItIs
	startMoveUp
)

func existingStart(ctx context.Context, repo, branch, start string) (int, error) {
	ref := "refs/heads/" + branch
	if gitcmd.CommandContext(osFiles, ctx, repo, "rev-parse", "--verify", "--quiet", "--end-of-options", ref).Run() != nil {
		return startNew, nil
	}
	if start == "" {
		return startAsItIs, nil
	}
	if gitcmd.CommandContext(osFiles, ctx, repo, "merge-base", "--is-ancestor", "--end-of-options", start, ref).Run() == nil {
		return startAsItIs, nil
	}
	if gitcmd.CommandContext(osFiles, ctx, repo, "merge-base", "--is-ancestor", "--end-of-options", ref, start).Run() == nil {
		return startMoveUp, nil
	}
	return 0, errors.New(branch + " in this remote environment has commits this Mac's lacks, and this Mac's has commits it lacks: bento moves neither")
}

var seedRefspecs = [2]string{"+refs/remotes/origin/*:refs/remotes/origin/*", "+refs/heads/*:refs/remotes/origin/*"}

func landedWhereMade(repo, wt, branch string, at *worktree.Parent) error {
	gitAt := at.Path
	if out, err := gitcmd.Run(osFiles, repo, "worktree", "list", "--porcelain"); err == nil {
		cur := ""
		for _, l := range strings.Split(out, "\n") {
			if p, ok := strings.CutPrefix(l, "worktree "); ok {
				cur = p
			} else if l == "branch refs/heads/"+branch && cur != "" {
				gitAt = cur
				break
			}
		}
	}
	err := at.Landed(osFiles, gitAt)
	if err == nil {
		return nil
	}
	words := fmt.Sprintf("the worktree's folder %s moved while git made it, through a link put on its way: %v", wt, err)
	if _, rerr := gitcmd.Run(osFiles, repo, "worktree", "remove", "--force", "--", gitAt); rerr != nil {
		return fmt.Errorf("%s, and Bento couldn't remove it there (%v): remove %s by hand", words, rerr, gitAt)
	}
	return errors.New(words + "; Bento removed it there")
}
