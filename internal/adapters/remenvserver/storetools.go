package remenvserver

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"

	mrand "math/rand/v2"

	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/remenvapi/remenvv1"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/tools"
)

const (
	maxToolsLock = 1 << 20
	maxTools     = 64
)

var (
	toolNameRe    = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.:@-]{0,127}$`)
	toolVersionRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._+-]{0,63}$`)
	toolSumRe     = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
	toolBackendRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.:/@+-]{0,199}$`)
)

func toolName(n string) bool {
	if strings.Contains(n, "..") {
		return false
	}
	return toolNameRe.MatchString(n) || tools.IsNpm(n) || tools.IsGo(n)
}

func checkFiles(e tools.Entry) error {
	for plat, f := range e.Files {
		if _, err := downloadRemEnv(f.URL); err != nil {
			return fmt.Errorf("its file for %s: %w", plat, err)
		}
		if !toolSumRe.MatchString(f.Checksum) {
			return fmt.Errorf("its file for %s has no SHA-256: nothing of it is fetched", plat)
		}
	}
	return nil
}

var redirectRemEnvs = map[string][]string{
	"github.com": {"objects.githubusercontent.com", "release-assets.githubusercontent.com"},
}

var checkedRemEnvs = map[string][]string{
	"rust": {"static.rust-lang.org"},
}

func remEnvPlatform() tools.Platform { return tools.LinuxPlatform(runtime.GOARCH) }

func toolsLock(raw string, names []string, p tools.Platform) (lock tools.Lock, sent []string, err error) {
	if len(raw) > maxToolsLock {
		return nil, nil, errors.New("the tools' lock is over 1 MiB")
	}
	if len(names) > maxTools {
		return nil, nil, fmt.Errorf("at most %d tools", maxTools)
	}
	var all tools.Lock
	if err := json.Unmarshal([]byte(raw), &all); err != nil {
		return nil, nil, errors.New("the tools' lock doesn't read")
	}
	lock = tools.Lock{}
	for _, n := range names {
		e, ok := all[n]
		if !ok || !toolName(n) || !toolVersionRe.MatchString(e.Version) {
			return nil, nil, fmt.Errorf("%q isn't a tool of the lock", n)
		}
		if e.Backend != "" && !toolBackendRe.MatchString(e.Backend) {
			return nil, nil, fmt.Errorf("%s's backend %q isn't one mise names", n, e.Backend)
		}
		if err := checkFiles(e); err != nil {
			return nil, nil, fmt.Errorf("%s: %w", n, err)
		}
		if tools.FromNpm(n, e) {
			if err := tools.CheckGraph(e.Graph); err != nil {
				return nil, nil, fmt.Errorf("%s: %w", n, err)
			}
			lock[n] = e
			continue
		}
		if e.Graph != nil {
			return nil, nil, fmt.Errorf("%s isn't from npm, yet its lock has a dependency graph", n)
		}
		if tools.IsGo(n) && e.Own == nil {
			if err := tools.CheckGoMod(n, e); err != nil {
				return nil, nil, fmt.Errorf("%s: %w", n, err)
			}
			if !slices.Contains(names, "go") {
				return nil, nil, fmt.Errorf("%s is built with the space's Go, and the install names none", n)
			}
			lock[n] = e
			continue
		}
		if e.GoMod != nil {
			return nil, nil, fmt.Errorf("%s isn't a Go tool, yet its lock has a module", n)
		}
		t, ok := tools.ToolOf(n, e)
		if !ok {
			return nil, nil, fmt.Errorf("%q isn't a tool bento installs", n)
		}
		f, has := e.Files[p]
		switch {
		case has:
			if f.Checksum == "" {
				return nil, nil, fmt.Errorf("%s has no SHA-256 for %s: nothing of it is fetched", n, p)
			}
		case t.Checked == "":
			return nil, nil, fmt.Errorf("%s has no file for %s and no installer that checks its own", n, p)
		}
		if e.Own != nil && e.Own.SignIn != "" {
			sent = append(sent, n)
		}
		lock[n] = e
	}
	return lock, sent, nil
}

func downloadRemEnv(raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Port() != "" {
		return "", errors.New("a download isn't an https address")
	}
	h := strings.ToLower(u.Hostname())
	if !remenv.ValidHostName(h) || !strings.Contains(h, ".") || numericName(h) {
		return "", errors.New("a download's host isn't a name of the internet")
	}
	return h, nil
}

func toolsRemEnvs(lock tools.Lock, names []string, p tools.Platform) []string {
	var out []string
	add := func(h string) {
		if h != "" && !slices.Contains(out, h) {
			out = append(out, h)
		}
		for _, r := range redirectRemEnvs[h] {
			if !slices.Contains(out, r) {
				out = append(out, r)
			}
		}
	}
	if h, err := downloadRemEnv(tools.Pinned.URL(p)); err == nil {
		add(h)
	}
	for _, n := range names {
		e := lock[n]
		if tools.FromNpm(n, e) {
			add(npmRegistry)
		}
		if tools.IsGo(n) && e.GoMod != nil {
			add(goProxy)
		}
		if f, ok := e.Files[p]; ok {
			h, _ := downloadRemEnv(f.URL)
			add(h)
			continue
		}
		for _, h := range checkedRemEnvs[n] {
			add(h)
		}
	}
	slices.Sort(out)
	return out
}

const toolsLabel = "bento.tools=1"

const toolsUser = "1000:1000"

func toolsKey(lock tools.Lock, names []string, p tools.Platform) string {
	sorted := slices.Sorted(slices.Values(names))
	conf, lk, _ := tools.InstallFiles(lock, sorted, p)
	h := sha256.New()
	h.Write(conf)
	h.Write([]byte{0})
	h.Write(lk)
	return hex.EncodeToString(h.Sum(nil))[:16]
}

func (s *Server) toolsVolume(key string) string {
	return "bento-" + strings.ToLower(s.installID) + "-tools-" + key
}

func toolsContainer(user string, labels []string) []string {
	return append(runArgs("--rm", "-i", "--network", "none", "--user", user,
		"--cap-drop", "ALL", "--security-opt", "no-new-privileges"), labels...)
}

func (s *Server) toolsMount(raw string, names []string) (args []string, vol string, err error) {
	if raw == "" || len(names) == 0 {
		return nil, "", nil
	}
	lock, _, err := toolsLock(raw, names, remEnvPlatform())
	if err != nil {
		return nil, "", err
	}
	bins, env := tools.Paths(tools.StoreDir, lock)
	for _, n := range names {
		if e := lock[n]; tools.FromRegistry(n, e) && !tools.FromNpm(n, e) {
			t, _ := tools.ToolOf(n, e)
			bins = append(bins, t.InstallDir(tools.StoreDir, e.Version)+"/*")
		}
	}
	text := toolsPathEnv + "=" + strings.Join(bins, ":") + "\n"
	for _, kv := range env {
		text += kv + "\n"
	}
	file, err := s.toolsEnv(text)
	if err != nil {
		return nil, "", err
	}
	vol = s.toolsVolume(toolsKey(lock, names, remEnvPlatform()))
	return []string{"--mount", "type=volume,src=" + vol + ",dst=" + tools.StoreDir + ",readonly",
		"--mount", "type=bind,src=" + file + ",dst=" + toolsEnvFile + ",readonly"}, vol, nil
}

func (s *Server) toolsVolumeReady(ctx context.Context, which, vol string) error {
	out, err := s.dockerCmd(ctx, which, "volume", "inspect", "--format", `{{index .Labels "bento.tools"}} {{index .Labels "bento.install"}}`, vol).Output()
	var ee *exec.ExitError
	if errors.As(err, &ee) && !noSuchVolume.Match(ee.Stderr) || err != nil && ee == nil {
		return errors.New("Docker didn't read the space's tools' volume. " + programSaid("docker", out, err))
	}
	if err != nil || strings.TrimSpace(string(out)) != "1 "+s.installID {
		return errors.New("the space's Tools aren't installed in this remote environment for this lock: the start's Tools step installs them first")
	}
	return nil
}

var noSuchVolume = regexp.MustCompile(`(?i)no such volume`)

var toolsEnvFile = "/run/bento/tools.env"

func (s *Server) toolsEnv(text string) (string, error) {
	dir := filepath.Join(StateDir(s.Home), "tools-env")
	if err := privateDir(dir); err != nil {
		return "", err
	}
	sum := sha256.Sum256([]byte(text))
	p := filepath.Join(dir, hex.EncodeToString(sum[:16])+".env")
	if b, err := os.ReadFile(p); err == nil && string(b) == text {
		return p, nil
	}
	tmp, err := os.CreateTemp(dir, ".part-")
	if err != nil {
		return "", err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.WriteString(text); err != nil {
		tmp.Close()
		return "", err
	}
	if err := tmp.Close(); err != nil {
		return "", err
	}
	if err := os.Chmod(tmp.Name(), 0o644); err != nil {
		return "", err
	}
	return p, os.Rename(tmp.Name(), p)
}

const toolsPathEnv = "BENTO_TOOLS_PATH"

func withToolsPath(env []string) []string {
	if b, err := os.ReadFile(toolsEnvFile); err == nil {
		for _, l := range strings.Split(string(b), "\n") {
			if k, _, ok := strings.Cut(l, "="); ok && shellNameRe.MatchString(k) {
				env = append(env, l)
			}
		}
	}
	extra := ""
	out := make([]string, 0, len(env))
	for _, kv := range env {
		if v, ok := strings.CutPrefix(kv, toolsPathEnv+"="); ok {
			extra = v
			continue
		}
		out = append(out, kv)
	}
	if extra == "" {
		return out
	}
	var dirs []string
	for _, d := range strings.Split(extra, ":") {
		if !strings.HasSuffix(d, "/*") {
			dirs = append(dirs, d)
			continue
		}
		matches, _ := filepath.Glob(d)
		for _, m := range matches {
			if st, err := os.Stat(m); err == nil && st.IsDir() {
				dirs = append(dirs, m)
			}
		}
	}
	extra = strings.Join(dirs, ":")
	for i, kv := range out {
		if p, ok := strings.CutPrefix(kv, "PATH="); ok {
			if rest, ok := strings.CutPrefix(p, remenv.ShimDir+":"); ok {
				out[i] = "PATH=" + remenv.ShimDir + ":" + extra + ":" + rest
				return out
			}
			out[i] = "PATH=" + extra + ":" + p
			return out
		}
	}
	return append(out, "PATH="+extra+":/usr/local/bin:/usr/bin:/bin")
}

func (s *Server) installTools(ctx context.Context, r *remenvv1.InstallToolsRequest, send func(*remenvv1.Progress) error) error {
	which := r.GetDocker()
	if which != "account" && which != "machine" {
		return errors.New("which Docker: account or machine")
	}
	if !imageTagRe.MatchString(r.GetImage()) {
		return fmt.Errorf("%q is no image's tag", r.GetImage())
	}
	if s.installID == "" {
		return errors.New("this server has no install's id to keep tools by")
	}
	p := remEnvPlatform()
	lock, sent, err := toolsLock(r.GetLock(), r.GetNames(), p)
	if err != nil {
		return err
	}
	if err := npmScriptsAllowed(lock, r.GetNames(), r.GetScripts()); err != nil {
		return err
	}
	names := r.GetNames()
	vol := s.toolsVolume(toolsKey(lock, names, p))
	labels := []string{"--label", "bento.agent=1", "--label", "bento.boot=" + s.bootID, "--label", s.installLabel()}
	if s.dockerCmd(ctx, which, "volume", "inspect", vol).Run() != nil {
		if out, err := s.dockerCmd(ctx, which, "volume", "create", "--label", "bento.agent=1", "--label", s.installLabel(), "--label", toolsLabel, vol).CombinedOutput(); err != nil {
			return errors.New("Docker didn't make the space's tools' volume. " + programSaid("docker", out, err))
		}
		own := append(runArgs("--rm", "--network", "none", "--user", "0:0", "--cap-drop", "ALL", "--cap-add", "CHOWN", "--security-opt", "no-new-privileges"), labels...)
		own = append(own, "--mount", "type=volume,src="+vol+",dst="+tools.StoreDir, r.GetImage(), "chown", toolsUser, tools.StoreDir)
		c, done := s.oneShotCmd(ctx, which, own...)
		out, err := c.CombinedOutput()
		done(err)
		if err != nil {
			_ = s.dockerCmd(context.WithoutCancel(ctx), which, "volume", "rm", vol).Run()
			return errors.New("Docker didn't make the space's tools' volume the sandbox user's. " + programSaid("docker", out, err))
		}
	}
	probe := toolsContainer(toolsUser, labels)
	probe = append(probe, "--mount", "type=volume,src="+vol+",dst="+tools.StoreDir+",readonly", r.GetImage(), "/bin/sh", "-s")
	pc, pdone := s.oneShotCmd(ctx, which, probe...)
	pc.Stdin = strings.NewReader(toolsProbe(lock, names, p))
	out, err := pc.Output()
	pdone(err)
	if err != nil {
		return errors.New("Docker didn't read what the space's tools' volume holds. " + programSaid("docker", out, err))
	}
	missing, differs := tools.ParseProbe(string(out), lock, p)
	for _, d := range differs {
		if slices.Contains(r.GetFrozen(), d.Tool) {
			return d
		}
	}
	var fetch, toSend []string
	for _, n := range missing {
		if slices.Contains(sent, n) && s.sentFile(lock[n].Files[p].Checksum) == "" {
			toSend = append(toSend, n)
		}
	}
	if len(toSend) > 0 {
		return errToolsToSend(toSend)
	}
	for _, n := range missing {
		if slices.Contains(sent, n) {
			if err := s.placeSentTool(ctx, which, r.GetImage(), labels, vol, lock, n, p); err != nil {
				return err
			}
			continue
		}
		fetch = append(fetch, n)
	}
	if len(fetch) == 0 {
		return send(&remenvv1.Progress{Step: "tools", Text: "every tool is there", Finished: true})
	}
	_ = send(&remenvv1.Progress{Step: "tools", Text: "installing " + strings.Join(fetch, ", ")})
	plain, scripted := splitScripted(lock, fetch, r.GetScripts())
	for _, run := range []struct {
		names   []string
		scripts bool
	}{{plain, false}, {scripted, true}} {
		if len(run.names) == 0 {
			continue
		}
		if err := s.runToolsInstall(ctx, which, r.GetImage(), labels, vol, lock, run.names, p, run.scripts); err != nil {
			return err
		}
	}
	return send(&remenvv1.Progress{Step: "tools", Text: "installed " + strings.Join(fetch, ", "), Finished: true})
}

func (s *Server) runToolsInstall(ctx context.Context, which, image string, labels []string, vol string, lock tools.Lock, names []string, p tools.Platform, scripts bool) error {
	probe := probeImage(s.Revision)
	if err := s.probeImageReady(ctx, which, probe); err != nil {
		return err
	}
	uid, err := s.sandboxUID(ctx, which, probe, toolsUser, StateDir(s.Home))
	if err != nil {
		return err
	}
	if err := letSandboxRun(ctx, which, uid, s.Program); err != nil {
		return err
	}
	allowed := toolsRemEnvs(lock, names, p)
	g, err := remenv.CompileNetRule(remenv.NetRule{Mode: remenv.NetListed}, func(string) ([]netip.Addr, error) { return nil, errors.New("none") })
	if err != nil {
		return err
	}
	proxy := newNetProxy(g, func(refusal) {})
	proxy.byNames, proxy.names = true, allowed
	sock, stop, err := s.serveNetProxy(uid, proxy)
	if err != nil {
		return err
	}
	defer stop()
	args, stdin := s.toolsInstallRun(image, labels, vol, sock, 20000+mrand.IntN(40000), lock, names, p, scripts)
	c, done := s.oneShotCmd(ctx, which, args...)
	c.Stdin = strings.NewReader(stdin)
	out, err := c.CombinedOutput()
	done(err)
	if err != nil {
		return toolsInstallFailed(names, out)
	}
	return nil
}

const (
	toolsInstallLog = 60
	toolsLogLine    = 1024
)

func toolsInstallFailed(names []string, out []byte) error {
	why, log := tools.MiseFailure(string(out), toolsInstallLog)
	var lines []string
	for _, l := range strings.Split(log, "\n") {
		lines = append(lines, remenv.Line(l, toolsLogLine))
	}
	if dockerHelpLine(why) || strings.HasPrefix(why, "docker: ") {
		return fmt.Errorf("Docker didn't run the tools' install. %s\n%s", programSaid("docker", out, errors.New("exit status 125")), strings.Join(lines, "\n"))
	}
	return fmt.Errorf("installing %s: %s\n%s", strings.Join(names, ", "), remenv.Line(why, toolsLogLine), strings.Join(lines, "\n"))
}

func (s *Server) toolsInstallRun(image string, labels []string, vol, sock string, port int, lock tools.Lock, names []string, p tools.Platform, scripts bool) (args []string, stdin string) {
	script, env := tools.Pinned.ContainerInstall(lock, names, p)
	if !scripts {
		env = append(env, "npm_config_ignore_scripts=true")
	}
	args = toolsContainer(toolsUser, labels)
	env = append(env, "HOME=/tmp/bento-home")
	args = append(args,
		"--mount", "type=volume,src="+vol+",dst="+tools.StoreDir,
		"--mount", "type=bind,src="+sock+",dst="+AgentNetSocket,
		"--mount", "type=bind,src="+s.Program+",dst="+AgentInitPath+",readonly")
	args = append(args, image, AgentInitPath, "tools-init", "--net-port", strconv.Itoa(port), "--", "/bin/sh", "-s")
	return args, shellVars(append(env, proxyEnv("http://127.0.0.1:"+strconv.Itoa(port))...)) + script
}

func shellVars(env []string) string {
	var b strings.Builder
	for _, kv := range env {
		k, v, _ := strings.Cut(kv, "=")
		if !shellNameRe.MatchString(k) {
			continue
		}
		if !strings.HasPrefix(k, "BENTO_") {
			b.WriteString("export ")
		}
		b.WriteString(k + "=" + shellQuote(v) + "\n")
	}
	return b.String()
}

var shellNameRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

func ToolsInit(args []string) error {
	if len(args) < 2 || args[0] != "--net-port" {
		return errors.New("tools-init: --net-port first")
	}
	if p, err := strconv.ParseUint(args[1], 10, 16); err != nil || p == 0 {
		return errors.New("tools-init: --net-port is 1 to 65535")
	}
	port := args[1]
	args = args[2:]
	if len(args) > 0 && args[0] == "--" {
		args = args[1:]
	}
	if len(args) == 0 {
		return errors.New("tools-init: no command")
	}
	ln, err := net.Listen("tcp", "127.0.0.1:"+port)
	if err != nil {
		return fmt.Errorf("the network's port in this container: %w", err)
	}
	go forwardNet(context.Background(), ln, AgentNetSocket)
	path := args[0]
	if !filepath.IsAbs(path) {
		return errors.New("tools-init: the command is a full path")
	}
	return runChild(path, args, os.Environ())
}

const maxToolFile = 1 << 30

type errToolsToSend []string

func (e errToolsToSend) Error() string {
	return "the Mac sends these tools' files first: " + strings.Join(e, ", ")
}

func (s *Server) sentDir() string { return filepath.Join(StateDir(s.Home), "tools-sent") }

func (s *Server) sentFile(checksum string) string {
	sum, ok := strings.CutPrefix(checksum, "sha256:")
	if !ok || !sha256Re.MatchString(sum) {
		return ""
	}
	p := filepath.Join(s.sentDir(), sum)
	if st, err := os.Stat(p); err != nil || !st.Mode().IsRegular() {
		return ""
	}
	return p
}

func (s *Server) putToolFile(st remenvv1.Agents_PutToolFileServer) error {
	if err := privateDir(s.sentDir()); err != nil {
		return err
	}
	f, err := os.CreateTemp(s.sentDir(), ".part-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	defer f.Close()
	h := sha256.New()
	want := ""
	var n int64
	for {
		c, err := st.Recv()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		if want == "" {
			want = c.GetSha256()
			if !sha256Re.MatchString(want) || !toolNameRe.MatchString(c.GetTool()) || !toolVersionRe.MatchString(c.GetVersion()) {
				return errors.New("a tool's file names its tool, version and SHA-256 first")
			}
		}
		n += int64(len(c.GetData()))
		if n > maxToolFile {
			return errors.New("a tool's file is over 1 GiB")
		}
		if _, err := f.Write(c.GetData()); err != nil {
			return err
		}
		h.Write(c.GetData())
	}
	if got := hex.EncodeToString(h.Sum(nil)); want == "" || got != want {
		return fmt.Errorf("the tool's file has another SHA-256 than the lock's: nothing kept")
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), filepath.Join(s.sentDir(), want))
}

func (s *Server) placeSentTool(ctx context.Context, which, image string, labels []string, vol string, lock tools.Lock, name string, p tools.Platform) error {
	e := lock[name]
	file := s.sentFile(e.Files[p].Checksum)
	if file == "" {
		return errToolsToSend{name}
	}
	script, err := sentToolScript(lock, name, p)
	if err != nil {
		return err
	}
	defer os.Remove(file)
	if err := os.Chmod(file, 0o644); err != nil {
		return err
	}
	args := toolsContainer(toolsUser, labels)
	args = append(args,
		"--mount", "type=volume,src="+vol+",dst="+tools.StoreDir,
		"--mount", "type=bind,src="+file+",dst=/tmp/bento-sent,readonly",
		image, "/bin/sh", "-s")
	c, done := s.oneShotCmd(ctx, which, args...)
	c.Stdin = strings.NewReader(script)
	out, err := c.CombinedOutput()
	done(err)
	if err != nil {
		return fmt.Errorf("unpacking %s: %s", name, tools.Said(remenv.RemEnvWords(string(out), 4096, 40), 4))
	}
	return nil
}

func toolsProbe(lock tools.Lock, names []string, p tools.Platform) string {
	var data strings.Builder
	for _, n := range names {
		e, locked := lock[n]
		t, ok := tools.ToolIn(lock, n)
		if !ok || !locked {
			continue
		}
		built := "-"
		if tools.IsGo(n) && e.GoMod != nil {
			built = t.InstallDir(tools.StoreDir, e.Version) + "/" + tools.GoCommand(n)
		}
		data.WriteString(n + " " + t.InstallDir(tools.StoreDir, e.Version) + " " + tools.SumFile(tools.StoreDir, n, e.Version) + " " + e.Sum(p) + " " + built + "\n")
	}
	return "BENTO_PROBE=" + shellQuote(data.String()) + "\n" + probeScript
}

const probeScript = `printf '%s' "$BENTO_PROBE" | while read -r n d f s b; do
  [ -n "$n" ] || continue
  if [ ! -d "$d" ]; then echo "$n"
  elif [ ! -f "$f" ]; then echo "unverified $n"
  elif [ "$(cat "$f")" != "$s" ]; then echo "differs $n $(cat "$f")"
  elif [ "$b" != "-" ] && [ "$(cat "$b.sha256" 2>/dev/null)" != "sha256:$(sha256sum "$b" | cut -d' ' -f1)" ]; then echo "changed $n"
  fi
done
`

func sentToolScript(lock tools.Lock, name string, p tools.Platform) (string, error) {
	e := lock[name]
	t, ok := tools.ToolOf(name, e)
	if !ok || e.Own == nil {
		return "", fmt.Errorf("%s isn't a tool of one's own", name)
	}
	dir := t.InstallDir(tools.StoreDir, e.Version)
	u, err := url.Parse(e.Files[p].URL)
	if err != nil {
		return "", err
	}
	file := strings.ToLower(path.Base(u.Path))
	strip := strconv.Itoa(max(e.Own.Strip, 0))
	var unpack string
	switch {
	case strings.HasSuffix(file, ".tar.gz") || strings.HasSuffix(file, ".tgz"):
		unpack = "tar -xzf /tmp/bento-sent -C \"$D\" --strip-components=" + strip
	case strings.HasSuffix(file, ".tar.xz"):
		unpack = "tar -xJf /tmp/bento-sent -C \"$D\" --strip-components=" + strip
	case strings.HasSuffix(file, ".zip") && e.Own.Strip == 0:
		unpack = "unzip -q /tmp/bento-sent -d \"$D\""
	case strings.HasSuffix(file, ".zip"), strings.HasSuffix(file, ".gz"), strings.HasSuffix(file, ".bz2"):
		return "", fmt.Errorf("%s comes as %s, which bento unpacks in a remote environment only as a tar or an unstripped zip", name, file)
	default:
		bin := cmp.Or(e.Own.Bin, name)
		if strings.ContainsAny(bin, "/\\'\"$`") {
			return "", fmt.Errorf("%s's bin %q isn't a file name", name, bin)
		}
		unpack = "cp /tmp/bento-sent \"$D/" + bin + "\" && chmod 755 \"$D/" + bin + "\""
	}
	sums := path.Dir(tools.SumFile(tools.StoreDir, t.Name, e.Version))
	return strings.Join([]string{
		"set -e",
		"D=" + shellQuote(dir),
		`rm -rf "$D" && mkdir -p "$D"`,
		unpack,
		"mkdir -p " + shellQuote(sums),
		"printf '%s' " + shellQuote(e.Sum(p)) + " > " + shellQuote(tools.SumFile(tools.StoreDir, t.Name, e.Version)),
	}, "\n"), nil
}

func shellQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

func splitScripted(lock tools.Lock, names, allowed []string) (plain, scripted []string) {
	for _, n := range names {
		if slices.Contains(allowed, n) && tools.FromNpm(n, lock[n]) {
			scripted = append(scripted, n)
		} else {
			plain = append(plain, n)
		}
	}
	return plain, scripted
}
