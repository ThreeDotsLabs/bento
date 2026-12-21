package remenvserver

import (
	"archive/tar"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/remenvapi/remenvv1"
	"github.com/ThreeDotsLabs/bento/internal/said"
)

var ProbeSteps = []struct{ ID, Text string }{
	{remenv.ProbeStepStart, "starting a container"},
	{"who", "finding who the sandbox's user is here"},
	{"let-in", "letting the sandbox's user into the folder"},
	{"writes", "the sandbox's user writing there"},
	{"you-edit", "you changing what the sandbox made"},
	{"hand-back", "handing the files back to you"},
	{"after", "the sandbox's user writing after the hand-back"},
}

func probeText(id string) string {
	for _, s := range ProbeSteps {
		if s.ID == id {
			return s.Text
		}
	}
	return id
}

func probeImage(rev uint64) string { return "bento-probe:r" + strconv.FormatUint(rev, 10) }

func (x remEnvService) Probe(r *remenvv1.ProbeRequest, out remenvv1.RemEnv_ProbeServer) error {
	return x.s.probe(out.Context(), r, out.Send)
}

func (s *Server) probe(ctx context.Context, r *remenvv1.ProbeRequest, send func(*remenvv1.ProbeStep) error) error {
	t0 := time.Now()
	ms := func() uint32 { return uint32(time.Since(t0).Milliseconds()) }
	which := r.GetDocker()
	if which != "account" && which != "machine" {
		return send(&remenvv1.ProbeStep{Finished: true, Failed: "which Docker to try: account or machine"})
	}
	iu := r.GetImageUser()
	if iu == "" {
		iu = "1000:1000"
	}
	fail := func(step, why string) error {
		return send(&remenvv1.ProbeStep{Step: step, Text: probeText(step), Failed: why, Finished: true, TookMs: ms()})
	}
	if which == "machine" {
		if g := lacksSocketGroup(); g != "" {
			return send(&remenvv1.ProbeStep{Step: remenv.ProbeStepGroups, Text: "bento's server reaching the machine's Docker",
				Failed: "this account is in " + g + " and bento's server isn't: it started before the account joined", Finished: true, TookMs: ms()})
		}
	}
	parent, err := s.expandHome(r.GetDir())
	if err != nil {
		return fail("who", err.Error())
	}
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return fail("who", "making "+r.GetDir()+": "+err.Error())
	}
	d, err := os.MkdirTemp(parent, ".bento-probe.")
	if err != nil {
		return fail("who", "making a folder in "+r.GetDir()+": "+err.Error())
	}
	image := probeImage(s.Revision)
	defer s.removeProbe(context.WithoutCancel(ctx), which, image, parent, d)
	run := func(user string, dir string, args ...string) error {
		a := runArgs("--rm", "--network", "none")
		if user != "" {
			a = append(a, "--user", user)
		}
		if dir != "" {
			a = append(a, "-v", dir+":/w")
		}
		a = append(a, image, "/p", "probe-op")
		c, done := s.oneShotCmd(ctx, which, append(a, args...)...)
		out, err := c.CombinedOutput()
		done(err)
		if err != nil {
			return errors.New(remenv.ProbeFailed(whyOf(out, err), string(out)))
		}
		return nil
	}
	ok := func(step string, uid uint32) error {
		return send(&remenvv1.ProbeStep{Step: step, Text: probeText(step), Ok: true, SandboxUid: uid, TookMs: ms()})
	}

	if err := s.probeImageReady(ctx, which, image); err != nil {
		return fail(remenv.ProbeStepStart, err.Error())
	}
	if err := run("", "", "start"); err != nil {
		return fail(remenv.ProbeStepStart, err.Error())
	}
	if err := ok(remenv.ProbeStepStart, 0); err != nil {
		return err
	}

	who := filepath.Join(d, "who")
	if err := os.Mkdir(who, 0o777); err != nil {
		return fail("who", err.Error())
	}
	_ = os.Chmod(who, 0o777)
	if err := run(iu, who, "touch", "/w/x"); err != nil {
		return fail("who", "it could not write into an open folder: "+err.Error())
	}
	uid, err := s.ownerOf(filepath.Join(who, "x"))
	if err != nil {
		return fail("who", err.Error())
	}
	me := uint32(os.Getuid())
	if uid == me {
		if err := ok("who", uid); err != nil {
			return err
		}
		return send(&remenvv1.ProbeStep{Finished: true, Ok: true, SandboxUid: uid, Text: "the sandbox's user is this account already: nothing to share", TookMs: ms()})
	}
	if why := sandboxUserProblem(uid, which, realAccount, accountSubIDs(readSmall("/etc/subuid"), accountName(), os.Getuid())); why != "" {
		return fail("who", why)
	}
	if err := ok("who", uid); err != nil {
		return err
	}

	wt := filepath.Join(d, "wt")
	if err := os.Mkdir(wt, 0o755); err != nil {
		return fail("let-in", err.Error())
	}
	if err := os.WriteFile(filepath.Join(wt, "mine.txt"), []byte("mine\n"), 0o644); err != nil {
		return fail("let-in", err.Error())
	}
	if out, err := exec.CommandContext(ctx, "setfacl", "-R", "-m", fmt.Sprintf("u:%d:rwX", uid), "-m", fmt.Sprintf("d:u:%d:rwX", uid), "-m", fmt.Sprintf("d:u:%d:rwX", me), wt).CombinedOutput(); err != nil {
		return fail("let-in", aclWhy(out, err))
	}
	if err := ok("let-in", uid); err != nil {
		return err
	}

	if err := run(iu, wt, "writes", "/w"); err != nil {
		return fail("writes", err.Error())
	}
	if err := ok("writes", uid); err != nil {
		return err
	}

	if err := appendLine(filepath.Join(wt, "new.txt"), "more"); err != nil {
		return fail("you-edit", "changing a file the sandbox made: "+err.Error())
	}
	if err := os.WriteFile(filepath.Join(wt, "sub", "y.txt"), []byte("y\n"), 0o644); err != nil {
		return fail("you-edit", "making a file in a folder the sandbox made: "+err.Error())
	}
	if err := ok("you-edit", uid); err != nil {
		return err
	}

	back := "0:0"
	if which == "machine" {
		back = fmt.Sprintf("%d:%d", me, os.Getgid())
	}
	if err := run("", wt, "chown", back, "/w"); err != nil {
		return fail("hand-back", err.Error())
	}
	pinfo, err := os.Stat(filepath.Join(wt, "private.txt"))
	if err != nil || pinfo.Sys().(*syscall.Stat_t).Uid != me {
		return fail("hand-back", "the owner did not change")
	}
	if _, err := os.ReadFile(filepath.Join(wt, "private.txt")); err != nil {
		return fail("hand-back", "reading a private file the sandbox made: "+err.Error())
	}
	ninfo, err := os.Stat(filepath.Join(wt, "new.txt"))
	if err == nil {
		err = os.Chmod(filepath.Join(wt, "new.txt"), ninfo.Mode().Perm()|0o111)
	}
	if err != nil {
		return fail("hand-back", "changing a file's mode: "+err.Error())
	}
	if err := ok("hand-back", uid); err != nil {
		return err
	}

	if err := run(iu, wt, "append", "/w/new.txt"); err != nil {
		return fail("after", err.Error())
	}
	if err := ok("after", uid); err != nil {
		return err
	}
	return send(&remenvv1.ProbeStep{Finished: true, Ok: true, SandboxUid: uid, TookMs: ms(),
		Text: fmt.Sprintf("the sandbox's user is uid %d here; it writes, you edit, and the files come back as yours", uid)})
}

func (s *Server) ownerOf(path string) (uint32, error) {
	if s.fileOwner != nil {
		return s.fileOwner(path)
	}
	info, err := os.Stat(path)
	if err != nil {
		return 0, err
	}
	return info.Sys().(*syscall.Stat_t).Uid, nil
}

func sandboxUserProblem(uid uint32, which string, real func(uint32) (string, bool), own []remenv.IDRange) string {
	if name, ok := real(uid); ok {
		return fmt.Sprintf("the sandbox's user would be %s (uid %d), a real account here: bento lets no other account into your folders", remenv.RemEnvWords(name, 64, 1), uid)
	}
	if which != "account" {
		return ""
	}
	for _, r := range own {
		if int64(uid) >= int64(r.Start) && int64(uid) < int64(r.End()) {
			return ""
		}
	}
	if len(own) == 0 {
		return fmt.Sprintf("the sandbox's user would be uid %d, and this account has no spare ids: it may be someone's", uid)
	}
	return fmt.Sprintf("the sandbox's user would be uid %d, which is none of this account's spare ids (%d to %d): it may be someone's", uid, own[0].Start, own[0].End()-1)
}

func realAccount(uid uint32) (string, bool) {
	id := strconv.FormatUint(uint64(uid), 10)
	if out, err := exec.Command("getent", "passwd", id).Output(); err == nil {
		if name, _, ok := strings.Cut(string(out), ":"); ok && name != "" {
			return name, true
		}
	}
	if u, err := user.LookupId(id); err == nil {
		return u.Username, true
	}
	return "", false
}

func accountName() string {
	if u, err := user.Current(); err == nil {
		return u.Username
	}
	return os.Getenv("USER")
}

func readSmall(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	b, _ := io.ReadAll(io.LimitReader(f, 1<<20))
	return string(b)
}

func accountSubIDs(text, name string, uid int) []remenv.IDRange {
	var own []remenv.IDRange
	for _, line := range strings.Split(text, "\n") {
		f := strings.Split(strings.TrimSpace(line), ":")
		if len(f) != 3 || (f[0] != name && f[0] != strconv.Itoa(uid)) {
			continue
		}
		start, err1 := strconv.Atoi(f[1])
		count, err2 := strconv.Atoi(f[2])
		if err1 == nil && err2 == nil && start >= 0 && count > 0 {
			own = append(own, remenv.IDRange{Start: start, Count: count})
		}
	}
	return own
}

func (s *Server) removeProbe(ctx context.Context, which, image, parent, d string) {
	if os.RemoveAll(d) == nil {
		return
	}
	c, done := s.oneShotCmd(ctx, which, runArgs("--rm", "--network", "none", "-v", parent+":/w", image, "/p", "probe-op", "rm", "/w/"+filepath.Base(d))...)
	done(c.Run())
	_ = os.RemoveAll(d)
}

func (s *Server) probeImageReady(ctx context.Context, which, image string) error {
	has := func() bool { return s.dockerCmd(ctx, which, "image", "inspect", image).Run() == nil }
	if has() {
		return nil
	}
	s.probeImages.Lock()
	defer s.probeImages.Unlock()
	if has() {
		return nil
	}
	prog, err := os.ReadFile(s.Program)
	if err != nil {
		return fmt.Errorf("reading bento's server to make the probe's image: %w", err)
	}
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	if err := tw.WriteHeader(&tar.Header{Name: "p", Mode: 0o755, Size: int64(len(prog)), Typeflag: tar.TypeReg}); err != nil {
		return err
	}
	if _, err := tw.Write(prog); err != nil {
		return err
	}
	if err := tw.Close(); err != nil {
		return err
	}
	c := s.dockerCmd(ctx, which, "import", "-c", "LABEL bento.remote-environment=1", "-c", "LABEL "+s.installLabel(), "-", image)
	c.Stdin = &buf
	if out, err := c.CombinedOutput(); err != nil {
		if has() {
			return nil
		}
		if w, ok := dockerDeniedWords(which, string(out)); ok {
			return errors.New(w)
		}
		return errors.New(remenv.ProbeFailed("making the probe's image: "+whyOf(out, err), string(out)))
	}
	return nil
}

func (s *Server) expandHome(p string) (string, error) {
	if why := remenv.SandboxDirProblem(p); why != "" && p != "~" {
		return "", fmt.Errorf("%q: %s", p, why)
	}
	switch {
	case p == "~":
		return s.Home, nil
	case strings.HasPrefix(p, "~/"):
		return filepath.Join(s.Home, p[2:]), nil
	case filepath.IsAbs(p):
		return filepath.Clean(p), nil
	}
	return "", fmt.Errorf("%q is no folder of this remote environment", p)
}

func appendLine(p, line string) error {
	f, err := os.OpenFile(p, os.O_WRONLY|os.O_APPEND, 0)
	if err != nil {
		return err
	}
	_, err = io.WriteString(f, line+"\n")
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return err
}

func whyOf(out []byte, err error) string {
	all := string(out)
	var ee *exec.ExitError
	if errors.As(err, &ee) && len(ee.Stderr) > 0 {
		all += "\n" + string(ee.Stderr)
	}
	return remenv.Line(said.WhyOr(all, err), remenv.MaxDetail)
}

func programSaid(program string, out []byte, err error) string {
	all := string(out)
	var ee *exec.ExitError
	if errors.As(err, &ee) && len(ee.Stderr) > 0 {
		all += "\n" + string(ee.Stderr)
	}
	return remenv.FailedBy("", program, all, err).Said()
}

func aclWhy(out []byte, err error) string {
	if errors.Is(err, exec.ErrNotFound) {
		return "setfacl isn't installed here: the acl package has it (sudo apt install acl, sudo dnf install acl)"
	}
	return whyOf(out, err)
}

func dockerHelpLine(l string) bool {
	return (strings.HasPrefix(l, "Run 'docker ") || strings.HasPrefix(l, "See 'docker ")) && strings.Contains(l, "--help'") ||
		strings.HasPrefix(l, "Usage:") && strings.Contains(l, "docker ")
}

func ProbeOp(args []string) error {
	if len(args) == 0 {
		return errors.New("probe-op: what to do")
	}
	switch args[0] {
	case "isolation":
		if len(args) < 6 || len(args) > 8 {
			return errors.New("probe-op isolation: worktree common home state net|nonet|gated [remote environment's addresses [listed port]]")
		}
		var own []string
		if len(args) >= 7 && args[6] != "" {
			own = strings.Split(args[6], ",")
		}
		listed := ""
		if len(args) == 8 {
			listed = args[7]
		}
		enc := json.NewEncoder(os.Stdout)
		isolationChecks(args[1], args[2], args[3], args[4], args[5] != "net", args[5] == "gated", own, listed, func(c isolationCheck) {
			_ = enc.Encode(c)
		})
		return nil
	case "start":
		return nil
	case "touch":
		return os.WriteFile(args[1], nil, 0o666)
	case "writes":
		w := args[1]
		if err := appendLine(filepath.Join(w, "mine.txt"), "edit"); err != nil {
			return fmt.Errorf("changing your file: %w", err)
		}
		if err := os.WriteFile(filepath.Join(w, "new.txt"), []byte("new\n"), 0o666); err != nil {
			return fmt.Errorf("making a file: %w", err)
		}
		if err := os.WriteFile(filepath.Join(w, "private.txt"), []byte("secret\n"), 0o600); err != nil {
			return fmt.Errorf("making a private file: %w", err)
		}
		if err := os.Mkdir(filepath.Join(w, "sub"), 0o777); err != nil {
			return fmt.Errorf("making a folder: %w", err)
		}
		return os.WriteFile(filepath.Join(w, "sub", "x.txt"), []byte("x\n"), 0o666)
	case "chown":
		u, g, _ := strings.Cut(args[1], ":")
		uid, err1 := strconv.Atoi(u)
		gid, err2 := strconv.Atoi(g)
		if err1 != nil || err2 != nil {
			return errors.New("probe-op chown: uid:gid")
		}
		return filepath.Walk(args[2], func(p string, _ os.FileInfo, err error) error {
			if err != nil {
				return err
			}
			return os.Lchown(p, uid, gid)
		})
	case "readable":
		if len(args) != 2 {
			return errors.New("probe-op readable: dir")
		}
		return groupReadable(args[1])
	case "append":
		return appendLine(args[1], "again")
	case "rm":
		return os.RemoveAll(args[1])
	}
	return fmt.Errorf("probe-op: no %q", args[0])
}
