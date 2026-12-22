package remenvserver

import (
	"archive/tar"
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	mrand "math/rand/v2"
	"net"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/remenvapi/remenvv1"
	"github.com/ThreeDotsLabs/bento/internal/said"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/launchnote"
)

const AgentInitPath = remenv.AgentServerPath

const agentClaudePath = "/opt/bento/claude"

const (
	agentCodexPath = "/opt/bento/codex"
	AgentCodexHome = remenv.AgentCodexHome
)

func codexStart(r *remenvv1.StartAgentRequest) bool {
	return r.GetAgent() == agentCodex
}

func ownTypeStart(r *remenvv1.StartAgentRequest) bool {
	return r.GetAgent() == remenv.AgentOwnType
}

var ownProgramRe = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._+-]*$`)

func codexAccount(acc *remenvv1.AgentAccount) bool {
	return acc.GetAgent() == agentCodex
}

const agentCodex = "codex"

var errNoCodex = errors.New("Codex in this remote environment isn't the one this Mac checked: it is sent again")

const AgentTokenSocket = "/run/bento/token.sock"

const AgentConfigDir = "/home/agent/.claude"

var (
	imageTagRe  = regexp.MustCompile(`^[a-z0-9][a-z0-9._/-]{0,127}:[A-Za-z0-9._-]{1,128}$`)
	versionRe   = regexp.MustCompile(`^[0-9]{1,4}\.[0-9]{1,4}\.[0-9]{1,6}$`)
	sha256Re    = regexp.MustCompile(`^[0-9a-f]{64}$`)
	volumeRe    = regexp.MustCompile(`^bento-claude-[A-Za-z0-9_-]{1,64}$`)
	imageUserRe = regexp.MustCompile(`^[0-9]{1,9}:[0-9]{1,9}$`)
)

var errNoClaude = errors.New("Claude Code in this remote environment isn't the one this Mac checked: it is sent again")

type agentGrant struct {
	ClaudeJSON   string          `json:"claudeJson,omitempty"`
	Opencode     *opencodeGrant  `json:"opencode,omitempty"`
	Codex        *codexGrant     `json:"codex,omitempty"`
	Env          []string        `json:"env,omitempty"`
	Setup        []string        `json:"setup,omitempty"`
	OAuthAccount json.RawMessage `json:"oauthAccount,omitempty"`
}

func (s *Server) startGrant(r *remenvv1.StartAgentRequest) agentGrant {
	env, dropped := remenv.AgentEnv(r.GetEnv())
	if len(dropped) > 0 && s.Log != nil {
		var names []string
		for _, kv := range dropped {
			name, _, _ := strings.Cut(kv, "=")
			if len(name) > 64 {
				name = name[:64] + "…"
			}
			names = append(names, strconv.Quote(name))
		}
		s.Log.Printf("an agent's start: left out the Mac's variables %s (the server's own, or not plain)", strings.Join(names, ", "))
	}
	g := agentGrant{ClaudeJSON: r.GetClaudeJson(), Env: env, Setup: r.GetSetup()}
	if signInAccount(r.GetAccount()) && json.Valid([]byte(r.GetOauthAccount())) && strings.HasPrefix(strings.TrimSpace(r.GetOauthAccount()), "{") {
		g.OAuthAccount = json.RawMessage(r.GetOauthAccount())
	}
	return g
}

func (s *Server) grantOf(r *remenvv1.StartAgentRequest, opencode bool) (g agentGrant, profile string) {
	g = s.startGrant(r)
	switch {
	case r.GetShell() && r.GetCodexVersion() != "":
		profile = "bento-" + randomHex(8)
		g.Codex = &codexGrant{Profile: profile, Settings: r.GetCodexSettings()}
	case r.GetShell():
	case codexStart(r):
		profile = "bento-" + randomHex(8)
		g.Codex = &codexGrant{Profile: profile, Settings: r.GetCodexSettings()}
	case opencode:
		g.ClaudeJSON, g.OAuthAccount = "", nil
		g.Opencode = &opencodeGrant{Config: r.GetOpencodeConfig(), Password: r.GetOpencodePassword(), Providers: opencodeProviders(r), SignIn: r.GetOpencodeSignIn(), Models: opencodeModels(r),
			Account: r.GetOpencodeAccount() != ""}
	}
	return g, profile
}

func withMacEnv(base, mac []string) []string {
	mac, _ = remenv.AgentEnv(mac)
	if len(mac) == 0 {
		return base
	}
	set := map[string]bool{}
	for _, kv := range mac {
		name, _, _ := strings.Cut(kv, "=")
		set[name] = true
	}
	out := make([]string, 0, len(base)+len(mac))
	for _, kv := range base {
		if name, _, _ := strings.Cut(kv, "="); !set[name] {
			out = append(out, kv)
		}
	}
	return append(out, mac...)
}

type codexGrant struct {
	Profile  string `json:"profile"`
	Settings string `json:"settings,omitempty"`
}

func checkStartAgent(r *remenvv1.StartAgentRequest) error {
	switch {
	case r.GetDocker() != "account" && r.GetDocker() != "machine":
		return errors.New("which Docker: account or machine")
	case !imageTagRe.MatchString(r.GetImage()):
		return fmt.Errorf("%q is no image's tag", r.GetImage())
	case r.GetAgent() != "" && r.GetAgent() != "claude" && r.GetAgent() != agentOpencode && r.GetAgent() != agentCodex && !ownTypeStart(r):
		return fmt.Errorf("%q is no agent bento runs in a remote environment", r.GetAgent())
	case ownTypeStart(r) && (len(r.GetArgs()) == 0 || !ownProgramRe.MatchString(r.GetArgs()[0])):
		return errors.New("a type of your own starts its program by its name, then its arguments")
	case ownTypeStart(r) && (r.GetClaudeVersion() != "" || r.GetClaudeSha256() != "" || r.GetShell()):
		return errors.New("a type of your own runs its own program, no other")
	case codexStart(r) && (!versionRe.MatchString(r.GetCodexVersion()) || !sha256Re.MatchString(r.GetCodexSha256()) || r.GetCodexHelperSha256() != "" && !sha256Re.MatchString(r.GetCodexHelperSha256())):
		return errors.New("Codex's version is digits and dots, its SHA-256 64 hex digits")
	case codexStart(r) && (r.GetClaudeVersion() != "" || r.GetClaudeSha256() != ""):
		return errors.New("a start runs Codex or Claude Code, not both")
	case codexStart(r) && !codexAccount(r.GetAccount()):
		return errors.New("Codex runs on an account of Codex's")
	case r.GetAgent() != agentOpencode && !codexStart(r) && !ownTypeStart(r) && !versionRe.MatchString(r.GetClaudeVersion()):
		return fmt.Errorf("%q is no Claude Code version", r.GetClaudeVersion())
	case r.GetAgent() != agentOpencode && !codexStart(r) && !ownTypeStart(r) && !sha256Re.MatchString(r.GetClaudeSha256()):
		return errors.New("Claude Code's SHA-256 is 64 hex digits")
	case !volumeRe.MatchString(r.GetVolume()):
		return fmt.Errorf("%q is no volume of bento's agents", r.GetVolume())
	case !imageUserRe.MatchString(r.GetImageUser()):
		return errors.New("the image's user is uid:gid")
	case !filepath.IsAbs(r.GetWorktreeDir()):
		return errors.New("the worktree's folder is absolute")
	case !remenv.GitLevel(r.GetGit()):
		return fmt.Errorf("%q is no git level", r.GetGit())
	case r.GetCpus() < 0 || r.GetCpus() > 1024:
		return errors.New("the CPUs are a share of the remote environment's")
	case r.GetToolsPort() != 0 && (r.GetToolsPort() < 1024 || r.GetToolsPort() > 65535):
		return errors.New("the tools' port is 1024 to 65535")
	}
	for _, a := range r.GetArgs() {
		if strings.ContainsRune(a, 0) {
			return errors.New("an argument holds a NUL")
		}
	}
	if err := checkSetup(r.GetSetup()); err != nil {
		return err
	}
	if r.GetShell() {
		if r.GetAgent() != "" && r.GetAgent() != "claude" {
			return errors.New("a shell runs in Claude Code's container, never another agent's")
		}
		if a := r.GetArgs(); len(a) > 0 && (len(a) != 2 || a[0] != "--cwd" || !insideDir(filepath.Clean(r.GetWorktreeDir()), a[1])) {
			return errors.New("a shell's start takes only its folder, inside its worktree")
		}
		if err := checkShellOthers(r); err != nil {
			return err
		}
	} else if slices.ContainsFunc(r.GetProviders(), func(p *remenvv1.ProviderAccount) bool { return p.GetProvider() == ProviderCodex }) {
		return errors.New("the provider codex is a shell's alone: an agent's Codex runs on its account")
	}
	if r.GetOpencodeAccount() != "" && r.GetAgent() != agentOpencode {
		return errors.New("an OpenCode sign-in goes with an OpenCode agent's start alone")
	}
	if r.GetAgent() == agentOpencode {
		if len(r.GetArgs()) > 0 {
			return errors.New("OpenCode's start takes no arguments: its conversation is the app's to open")
		}
		return checkOpencodeStart(r)
	}
	return nil
}

func checkShellOthers(r *remenvv1.StartAgentRequest) error {
	if err := checkProviders(r.GetProviders()); err != nil {
		return err
	}
	codexAccount := slices.ContainsFunc(r.GetProviders(), func(p *remenvv1.ProviderAccount) bool { return p.GetProvider() == ProviderCodex })
	switch {
	case r.GetCodexVersion() == "" && (r.GetCodexSha256() != "" || r.GetCodexHelperSha256() != "" || codexAccount || r.GetCodexSettings() != ""):
		return errors.New("a shell's Codex is named by its version")
	case r.GetCodexVersion() != "" && (!versionRe.MatchString(r.GetCodexVersion()) || !sha256Re.MatchString(r.GetCodexSha256()) || r.GetCodexHelperSha256() != "" && !sha256Re.MatchString(r.GetCodexHelperSha256())):
		return errors.New("Codex's version is digits and dots, its SHA-256 64 hex digits")
	case r.GetCodexVersion() != "" && !codexAccount:
		return errors.New("a shell's Codex runs on an account of Codex's")
	case r.GetOpencodePassword() != "":
		return errors.New("an opencode typed in a shell gets its server's password from the app when it starts")
	}
	opencode := r.GetOpencodeVersion() != "" || r.GetOpencodeSha256() != ""
	var theirs []*remenvv1.ProviderAccount
	for _, p := range r.GetProviders() {
		if p.GetProvider() != ProviderCodex {
			theirs = append(theirs, p)
		}
	}
	if !opencode {
		if len(theirs) > 0 || r.GetOpencodeConfig() != "" || r.GetOpencodeSignIn() {
			return errors.New("a shell's OpenCode is named by its version")
		}
		return nil
	}
	switch {
	case !versionRe.MatchString(r.GetOpencodeVersion()):
		return fmt.Errorf("%q is no OpenCode version", r.GetOpencodeVersion())
	case !sha256Re.MatchString(r.GetOpencodeSha256()):
		return errors.New("OpenCode's SHA-256 is 64 hex digits")
	case len(theirs) == 0 && !r.GetOpencodeSignIn():
		return errors.New("OpenCode in a remote environment runs on an account's key alone: hand one over on its page")
	}
	for _, p := range theirs {
		if !opencodeKey(p.GetAccount()) {
			return errors.New("OpenCode in a remote environment runs on an account's key alone: hand one over on its page")
		}
	}
	return checkOpencodeConfig(r)
}

func (s *Server) prepareImage(ctx context.Context, r *remenvv1.PrepareImageRequest, send func(*remenvv1.Progress) error) error {
	which := r.GetDocker()
	if which != "account" && which != "machine" {
		return status.Error(codes.InvalidArgument, "which Docker: account or machine")
	}
	if !imageTagRe.MatchString(r.GetTag()) {
		return status.Errorf(codes.InvalidArgument, "%q is no image's tag", r.GetTag())
	}
	if out, err := s.dockerCmd(ctx, which, "info", "--format", "{{.ServerVersion}}").CombinedOutput(); err != nil {
		return status.Error(codes.Aborted, dockerGoneWords(which, string(out), err))
	}
	if s.dockerCmd(ctx, which, "image", "inspect", r.GetTag()).Run() == nil {
		return send(&remenvv1.Progress{Step: "image", Text: r.GetTag() + " is there", Finished: true})
	}
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	df := []byte(r.GetDockerfile())
	if err := tw.WriteHeader(&tar.Header{Name: "Dockerfile", Mode: 0o644, Size: int64(len(df)), Typeflag: tar.TypeReg}); err != nil {
		return err
	}
	if _, err := tw.Write(df); err != nil {
		return err
	}
	if err := tw.Close(); err != nil {
		return err
	}
	c := s.dockerCmd(ctx, which, "build", "--label", "bento.remote-environment=1", "--label", s.installLabel(), "-t", r.GetTag(), "-")
	c.Env = append(c.Env, "BUILDKIT_PROGRESS=plain")
	c.Stdin = &buf
	out, err := c.StdoutPipe()
	if err != nil {
		return err
	}
	c.Stderr = c.Stdout
	if err := c.Start(); err != nil {
		return err
	}
	sc := bufio.NewScanner(out)
	var registry string
	var printed string
	for sc.Scan() {
		line := sc.Text()
		if registry == "" && registryUnreached(line) {
			registry = line
		}
		if printed += line + "\n"; len(printed) > 2*remenv.MaxOutput {
			printed = remenv.KeptOutput(printed)
		}
		_ = send(&remenvv1.Progress{Step: "image", Text: remenv.Line(line, remenv.MaxDetail)})
	}
	if err := c.Wait(); err != nil {
		if registry != "" {
			return status.Error(codes.FailedPrecondition, registryWords(which, registry))
		}
		f := remenv.FailedBy(remenv.ImageName(r.GetTag())+" didn't build.", "docker", printed, err)
		return status.Error(codes.FailedPrecondition, f.Error())
	}
	return send(&remenvv1.Progress{Step: "image", Text: "built " + r.GetTag(), Finished: true})
}

func cmpOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func (s *Server) startAgent(ctx context.Context, r *remenvv1.StartAgentRequest) (string, error) {
	if err := checkStartAgent(r); err != nil {
		return "", err
	}
	wt := filepath.Clean(r.GetWorktreeDir())
	if !slices.Contains(s.Roots(), wt) {
		return "", fmt.Errorf("%s is no worktree bento made here", wt)
	}
	device, _, err := deviceOf(r.GetDevice())
	if err != nil {
		return "", err
	}
	if err := checkAgentAccount(r.GetAccount()); err != nil {
		return "", err
	}
	if err := checkProviders(r.GetProviders()); err != nil {
		return "", err
	}
	accounts := []*remenvv1.AgentAccount{r.GetAccount()}
	if r.GetAgent() == agentOpencode && opencodeOnSignInAlone(r) {
		accounts = nil
	}
	if len(r.GetProviders()) > 0 {
		accounts = nil
		for _, p := range r.GetProviders() {
			accounts = append(accounts, p.GetAccount())
		}
	}
	for _, acc := range accounts {
		if r.GetShell() || ownTypeStart(r) {
			break
		}
		if signInAccount(acc) {
			continue
		}
		if !keyAccount(acc) {
			return "", errors.New("this remote environment's server runs Claude Code on a Claude plan signed in here or an account's key only: pick one in the tab's Account menu")
		}
		if _, ok := s.keys.get(device, acc.GetId()); !ok {
			return "", errors.New("this remote environment holds no key for this agent's account: hand it over on its page")
		}
	}
	var ocOpened *opencodeOpened
	if id := r.GetOpencodeAccount(); id != "" {
		if ocOpened, err = s.opencodeOpenedFor(device, id); err != nil {
			return "", err
		}
	}
	s.noteDevice(r.GetDevice())
	opencode := r.GetAgent() == agentOpencode
	program, programPath := filepath.Join(s.Home, remenv.ClaudePath(r.GetClaudeVersion())), agentClaudePath
	helper := ""
	if opencode {
		programPath = agentOpencodePath
		if program, err = s.opencodeProgram(r); err != nil {
			return "", err
		}
	} else if codexStart(r) {
		program, programPath = filepath.Join(s.Home, remenv.CodexPath(r.GetCodexVersion())), agentCodexPath
		if fileSum(program) != r.GetCodexSha256() {
			return "", errNoCodex
		}
		if r.GetCodexHelperSha256() != "" {
			helper = filepath.Join(s.Home, remenv.CodexHelperPath(r.GetCodexVersion()))
			if fileSum(helper) != r.GetCodexHelperSha256() {
				return "", errNoCodex
			}
		}
	} else if ownTypeStart(r) {
		program = ""
	} else if fileSum(program) != r.GetClaudeSha256() {
		return "", errNoClaude
	}
	var others [][2]string
	if r.GetShell() && r.GetCodexVersion() != "" {
		codex := filepath.Join(s.Home, remenv.CodexPath(r.GetCodexVersion()))
		if fileSum(codex) != r.GetCodexSha256() {
			return "", errNoCodex
		}
		others = append(others, [2]string{codex, agentCodexPath})
		if r.GetCodexHelperSha256() != "" {
			helper := filepath.Join(s.Home, remenv.CodexHelperPath(r.GetCodexVersion()))
			if fileSum(helper) != r.GetCodexHelperSha256() {
				return "", errNoCodex
			}
			others = append(others, [2]string{helper, path.Join(path.Dir(agentCodexPath), remenv.CodexHelperName)})
		}
	}
	shellOpencode := r.GetShell() && r.GetOpencodeVersion() != ""
	if shellOpencode {
		oc, err := s.opencodeProgram(r)
		if err != nil {
			return "", err
		}
		others = append(others, [2]string{oc, agentOpencodePath})
	}
	g, err := s.gitOf(ctx, wt, r.GetRepoDir())
	if err != nil {
		return "", err
	}
	common := g.Common
	home := filepath.Clean(s.Home)
	if !strings.HasPrefix(common, home+string(filepath.Separator)) {
		return "", fmt.Errorf("%s's git folder %s is outside the account's home", wt, common)
	}
	if err := makeLogs(common); err != nil {
		return "", err
	}
	which, iu := r.GetDocker(), r.GetImageUser()
	image := probeImage(s.Revision)
	programs := []string{s.Program}
	if program != "" {
		programs = append(programs, program)
	}
	if helper != "" {
		programs = append(programs, helper)
	}
	for _, o := range others {
		programs = append(programs, o[0])
	}
	uid, err := s.letSandboxIn(ctx, which, iu, wt, common, programs...)
	if err != nil {
		return "", err
	}
	me := uint32(os.Getuid())
	cfg, err := s.configFolder(r.GetVolume())
	if err != nil {
		return "", err
	}
	if err := s.handBack(ctx, which, image, cfg); err != nil {
		return "", fmt.Errorf("taking back the agent's Claude config: %w", err)
	}
	if uid != me {
		if out, err := exec.CommandContext(ctx, "setfacl", "-R", "-m", fmt.Sprintf("u:%d:rwX", uid), "-m", fmt.Sprintf("d:u:%d:rwX", uid), "-m", fmt.Sprintf("d:u:%d:rwX", me), cfg).CombinedOutput(); err != nil {
			return "", fmt.Errorf("letting the sandbox's user at its Claude config: %s", aclWhy(out, err))
		}
		if opencode || shellOpencode {
			if err := s.handOpencodeData(ctx, which, image, cfg, iu); err != nil {
				return "", fmt.Errorf("handing OpenCode its folder in the agent's config: %w", err)
			}
		}
	}
	grant, profile := s.grantOf(r, opencode)
	sock, done, err := s.grantSocket(uid, grant)
	if err != nil {
		return "", err
	}
	route := routeOfStart(r)
	modelSock, modelDone, err := s.modelSocket(uid, device, route)
	if err != nil {
		done()
		return "", err
	}
	grantDone := done
	done = func() { grantDone(); modelDone() }
	hub := s.newHub(device)
	hub.relayed = opencode
	hooksSock, hooksDone, err := s.hooksSocket(uid, hub)
	if err != nil {
		done()
		return "", err
	}
	var tools *agentTools
	var toolsSock string
	if r.GetToolsPort() != 0 {
		var toolsDone func()
		toolsSock, tools, toolsDone, err = s.toolsSocket(uid)
		if err != nil {
			done()
			hooksDone()
			return "", err
		}
		before := done
		done = func() { before(); toolsDone() }
	}
	var control *agentTools
	var controlSock string
	if opencode || shellOpencode {
		var controlDone func()
		controlSock, control, controlDone, err = s.controlSocket(uid)
		if err != nil {
			done()
			hooksDone()
			return "", err
		}
		before := done
		done = func() { before(); controlDone() }
	}
	var opened *anthropicOpened
	var caFile string
	if opensAnthropic(r) || ocOpened != nil {
		if _, caFile, err = s.agentCA(); err != nil {
			done()
			hooksDone()
			return "", err
		}
	}
	if opensAnthropic(r) {
		opened = s.openedFor(device, route)
	}
	netRun, netInit, netPort, netDone, err := s.agentNetWith(uid, r.GetNetwork(), hub, opened, ocOpened, r.GetToolsPort())
	if err != nil {
		done()
		hooksDone()
		return "", err
	}
	hooksOnly := hooksDone
	hooksDone = func() { hooksOnly(); netDone() }
	cname := "bento-agent-" + randomHex(8)
	args := runArgs("--rm", "-it", "--init", "--name", cname,
		"--cap-drop", "ALL", "--security-opt", "no-new-privileges",
		"--user", iu, "--workdir", wt,
		"--env", "CLAUDE_CONFIG_DIR="+AgentConfigDir,
		"--label", "bento.agent=1", "--label", "bento.boot="+s.bootID, "--label", s.installLabel(),
		"--mount", "type=bind,src="+s.Program+",dst="+AgentInitPath+",readonly",
		"--mount", "type=bind,src="+sock+",dst="+AgentTokenSocket,
		"--mount", "type=bind,src="+hooksSock+",dst="+AgentHooksSocket,
		"--mount", "type=bind,src="+modelSock+",dst="+AgentModelSocket,
		"--mount", "type=bind,src="+cfg+",dst="+AgentConfigDir,
	)
	if program != "" {
		args = append(args, "--mount", "type=bind,src="+program+",dst="+programPath+",readonly")
	}
	if toolsSock != "" {
		args = append(args, "--mount", "type=bind,src="+toolsSock+",dst="+AgentToolsSocket)
	}
	if helper != "" {
		args = append(args, "--mount", "type=bind,src="+helper+",dst="+path.Join(path.Dir(agentCodexPath), remenv.CodexHelperName)+",readonly")
	}
	for _, o := range others {
		args = append(args, "--mount", "type=bind,src="+o[0]+",dst="+o[1]+",readonly")
	}
	if codexStart(r) || r.GetShell() && r.GetCodexVersion() != "" {
		args = append(args, "--env", "CODEX_HOME="+AgentCodexHome)
	}
	if controlSock != "" {
		args = append(args, "--mount", "type=bind,src="+controlSock+",dst="+AgentControlSocket)
	}
	toolsArgs, toolsVol, err := s.toolsMount(r.GetToolsLock(), r.GetTools())
	if err == nil && toolsVol != "" {
		err = s.toolsVolumeReady(ctx, r.GetDocker(), toolsVol)
	}
	if err != nil {
		done()
		hooksDone()
		return "", err
	}
	args = append(args, toolsArgs...)
	modelPort := uint32(20000 + mrand.IntN(40000))
	for modelPort == r.GetToolsPort() || modelPort == netPort {
		modelPort = uint32(20000 + mrand.IntN(40000))
	}
	fileArgs, ownFiles, err := s.startFiles(r, modelPort)
	if err != nil {
		done()
		hooksDone()
		return "", err
	}
	if ownFiles != "" {
		before := done
		done = func() { before(); _ = os.RemoveAll(ownFiles) }
	}
	args = append(args, fileArgs...)
	for _, shim := range append(slices.Clone(remenv.ClipboardShims), remenv.BrowserShim) {
		args = append(args, "--mount", "type=bind,src="+s.Program+",dst="+remenv.ShimDir+"/"+shim+",readonly")
	}
	plan := ""
	switch {
	case ownTypeStart(r):
	case keyAccount(r.GetAccount()):
		args = append(args, accountRunArgs(r.GetAccount())...)
	case signInAccount(r.GetAccount()) && !codexStart(r) && !opencode:
		var mount []string
		if mount, plan, err = s.planMount(ctx, r.GetAccount().GetId(), uid); err != nil {
			done()
			hooksDone()
			return "", err
		}
		args = append(append(args, mount...), "--env", "BENTO_KEY_KIND="+remenv.KeySignIn)
	}
	empty, err := s.emptyFile()
	if err != nil {
		done()
		hooksDone()
		return "", err
	}
	for _, m := range agentGitMounts(wt, g, hooksPathOf(ctx, wt, g), r.GetGit(), empty) {
		args = append(args, "--mount", m)
	}
	args = append(args, sandboxArgs(r)...)
	args = append(args, netRun...)
	if opened != nil || ocOpened != nil {
		args = append(args, "--mount", "type=bind,src="+caFile+",dst="+AgentCAPath+",readonly",
			"--env", "NODE_EXTRA_CA_CERTS="+AgentCAPath)
	}
	if opened != nil {
		args = append(args, "--env", anthropicOpenedVar+"=1")
	}
	args = append(args, r.GetImage(), AgentInitPath, "agent-init", "--port", strconv.FormatUint(uint64(modelPort), 10))
	if codexStart(r) {
		args = append(args, "--codex")
	}
	if r.GetShell() {
		args = append(args, "--shell")
	}
	if ownTypeStart(r) {
		args = append(args, "--command")
	}
	args = append(args, netInit...)
	if toolsSock != "" {
		args = append(args, "--tools-port", strconv.FormatUint(uint64(r.GetToolsPort()), 10))
	}
	args = append(args, "--")
	args = append(args, r.GetArgs()...)
	c := s.dockerCmd(ctx, which, args...)
	t, err := s.startTerminal(wt, c.Args, dockerEnv(c.Env), uint16(r.GetCols()), uint16(r.GetRows()))
	if err != nil {
		done()
		hooksDone()
		return "", err
	}
	s.endsWithContainer(t, which, cname)
	s.mu.Lock()
	if s.hooks == nil {
		s.hooks = map[string]*agentHooks{}
	}
	s.hooks[t.id] = hub
	if tools != nil {
		if s.tools == nil {
			s.tools = map[string]*agentTools{}
		}
		s.tools[t.id] = tools
	}
	if control != nil {
		if s.control == nil {
			s.control = map[string]*agentTools{}
		}
		s.control[t.id] = control
	}
	if s.containers == nil {
		s.containers = map[string]agentContainer{}
	}
	route.owner.set(t.id)
	s.containers[t.id] = agentContainer{name: cname, docker: which, cfg: cfg, modelPort: modelPort, device: device, netPort: netPort, toolsPort: r.GetToolsPort(), agent: r.GetAgent(),
		uid: uid, wt: wt, common: common, image: image, signIn: r.GetAccount().GetKind(), files: ownFiles, shell: r.GetShell()}
	s.socks.belong(t.id, hooksSock, modelSock, toolsSock, controlSock, mountSrc(netRun, AgentNetSocket))
	s.mu.Unlock()
	s.unlistAtFinish(t)
	go func() {
		defer s.recovered("agent "+t.id+"'s end", nil)
		<-t.done
		done()
		hooksDone()
		s.dropHub(t.id)
		s.usage.dropTerminal(t.id)
		s.mu.Lock()
		delete(s.tools, t.id)
		delete(s.control, t.id)
		delete(s.containers, t.id)
		s.mu.Unlock()
		s.starts.ended(t.id)
		for _, d := range []string{wt, common, cfg, plan} {
			if d == "" {
				continue
			}
			if err := s.handBack(context.Background(), which, image, d); err != nil {
				s.Log.Printf("handing %s back after an agent: %v", d, err)
			}
		}
		if profile != "" {
			if err := removeCodexProfile(cfg, profile); err != nil && !errors.Is(err, fs.ErrNotExist) {
				s.Log.Printf("removing agent %s's Codex profile: %v", t.id, err)
			}
		}
	}()
	return t.id, nil
}

func makeLogs(common string) error {
	r, err := files.OpenFenced(osFiles, common)
	if err != nil {
		return err
	}
	defer r.Close()
	return r.MkdirAll("logs", 0o755)
}

func removeCodexProfile(cfg, profile string) error {
	if !codexProfileRe.MatchString(profile) {
		return fmt.Errorf("%q is no profile of bento's", profile)
	}
	r, err := files.OpenFenced(osFiles, cfg)
	if err != nil {
		return err
	}
	defer r.Close()
	return r.Remove(filepath.Join("codex", profile+".config.toml"))
}

func (s *Server) unlistAtFinish(t *terminal) {
	unlist := func(int) {
		s.mu.Lock()
		delete(s.tools, t.id)
		delete(s.control, t.id)
		delete(s.containers, t.id)
		s.mu.Unlock()
	}
	if !t.onFinish(unlist) {
		unlist(0)
	}
}

func dockerEnv(env []string) []string {
	var out []string
	for _, kv := range env {
		for _, k := range []string{"DOCKER_HOST=", "DOCKER_CONFIG=", "PATH="} {
			if strings.HasPrefix(kv, k) {
				out = append(out, kv)
			}
		}
	}
	return out
}

func (s *Server) sandboxUID(ctx context.Context, which, image, iu, parent string) (uint32, error) {
	d, err := os.MkdirTemp(parent, ".bento-who.")
	if err != nil {
		return 0, err
	}
	defer s.removeProbe(context.WithoutCancel(ctx), which, image, parent, d)
	_ = os.Chmod(d, 0o777)
	c, done := s.oneShotCmd(ctx, which, runArgs("--rm", "--network", "none", "--user", iu, "--mount", "type=bind,src="+d+",dst=/w", image, "/p", "probe-op", "touch", "/w/x")...)
	out, err := c.CombinedOutput()
	done(err)
	if err != nil {
		return 0, fmt.Errorf("finding who the sandbox's user is: %s", whyOf(out, err))
	}
	return s.ownerOf(filepath.Join(d, "x"))
}

func (s *Server) grantSocket(uid uint32, g agentGrant) (string, func(), error) {
	ln, p, remove, err := s.agentSocket("start", "t.sock", uid)
	if err != nil {
		return "", nil, err
	}
	body, _ := json.Marshal(g)
	stop := time.AfterFunc(2*time.Minute, func() { _ = ln.Close() })
	go func() {
		defer s.recovered("an agent's start socket", func() { _ = ln.Close() })
		defer stop.Stop()
		defer remove()
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			uc, ok := c.(*net.UnixConn)
			if !ok {
				_ = c.Close()
				continue
			}
			if peer, err := PeerUID(uc); err != nil || uint32(peer) != uid {
				_ = c.Close()
				continue
			}
			_, _ = c.Write(body)
			_ = c.Close()
			return
		}
	}()
	return p, remove, nil
}

const (
	sweepTries    = 8
	sweepRetryIn  = 15 * time.Second
	sweepRetryMax = 2 * time.Minute
)

func (s *Server) sweepAgentContainers(ctx context.Context) {
	defer s.recovered("the sweep of ended servers' containers", nil)
	if s.Helper || s.installID == "" {
		return
	}
	left := []string{"account", "machine"}
	wait := sweepRetryIn
	if s.sweepRetryEvery > 0 {
		wait = s.sweepRetryEvery
	}
	for try := 1; ; try++ {
		var failed []string
		for _, which := range left {
			if !s.sweepDocker(ctx, which) {
				failed = append(failed, which)
			}
		}
		if len(failed) == 0 || try >= sweepTries {
			return
		}
		left = failed
		select {
		case <-time.After(wait):
		case <-ctx.Done():
			return
		}
		wait = min(2*wait, sweepRetryMax)
	}
}

func (s *Server) sweepDocker(ctx context.Context, which string) bool {
	for _, kind := range []string{"label=bento.agent=1", "label=" + lspLabel, "label=" + oneShotLabel} {
		if !s.sweepLabelled(ctx, which, kind) {
			return false
		}
	}
	if which == "account" {
		s.sweepNeverStarted(ctx)
	}
	return true
}

func (s *Server) sweepLabelled(ctx context.Context, which, kind string) bool {
	out, err := s.dockerCmd(ctx, which, "ps", "-a", "--filter", kind, "--filter", "label="+s.installLabel(), "--format", `{{.ID}} {{.Label "bento.boot"}}`).Output()
	if err != nil {
		return false
	}
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		id, boot, _ := strings.Cut(line, " ")
		if id != "" && boot != s.bootID {
			_ = s.dockerCmd(ctx, which, "rm", "-f", id).Run()
		}
	}
	return true
}

func (s *Server) configFolder(name string) (string, error) {
	if !volumeRe.MatchString(name) {
		return "", fmt.Errorf("%q is no agent's config folder", name)
	}
	dir := remenv.AgentConfigDir(s.Home, name)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	if err := s.AddRoot(dir); err != nil {
		return "", err
	}
	return dir, nil
}

func (s *Server) configFolders() ([]string, error) {
	list, err := os.ReadDir(filepath.Join(s.Home, remenv.AgentsRoot))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var names []string
	for _, e := range list {
		if e.Type() != fs.ModeDir || !volumeRe.MatchString(e.Name()) {
			continue
		}
		if err := s.AddRoot(filepath.Join(s.Home, remenv.AgentsRoot, e.Name())); err != nil {
			return nil, err
		}
		names = append(names, e.Name())
	}
	return names, nil
}

func letUserAt(uid uint32, p, perm string) error {
	if uid == uint32(os.Getuid()) {
		return nil
	}
	if out, err := exec.Command("setfacl", "-m", fmt.Sprintf("u:%d:%s", uid, perm), p).CombinedOutput(); err != nil {
		return fmt.Errorf("letting the sandbox's user at %s: %s", filepath.Base(p), aclWhy(out, err))
	}
	return nil
}

func AgentInit(args []string) error {
	initAsks()
	port, toolsPort := "0", ""
	if len(args) > 1 && args[0] == "--port" {
		if p, err := strconv.ParseUint(args[1], 10, 16); err != nil || p == 0 {
			return errors.New("agent-init: --port is 1 to 65535")
		}
		port, args = args[1], args[2:]
	}
	netPort := ""
	codex := false
	if len(args) > 0 && args[0] == "--codex" {
		codex, args = true, args[1:]
	}
	shell := false
	if len(args) > 0 && args[0] == "--shell" {
		shell, args = true, args[1:]
	}
	own := false
	if len(args) > 0 && args[0] == "--command" {
		own, args = true, args[1:]
	}
	if len(args) > 1 && args[0] == "--net-port" {
		if p, err := strconv.ParseUint(args[1], 10, 16); err != nil || p == 0 {
			return errors.New("agent-init: --net-port is 1 to 65535")
		}
		netPort, args = args[1], args[2:]
	}
	if len(args) > 1 && args[0] == "--tools-port" {
		if p, err := strconv.ParseUint(args[1], 10, 16); err != nil || p == 0 {
			return errors.New("agent-init: --tools-port is 1 to 65535")
		}
		toolsPort, args = args[1], args[2:]
	}
	if len(args) > 0 && args[0] == "--" {
		args = args[1:]
	}
	c, err := net.DialTimeout("unix", AgentTokenSocket, 10*time.Second)
	if err != nil {
		return &InitFailed{Note: launchnote.Note{Kind: launchnote.KindFailed, Cause: launchnote.CauseSignIn,
			Line: fmt.Sprintf("the remote environment's sign-in for this agent: %v", err)}}
	}
	b, err := io.ReadAll(io.LimitReader(c, 1<<20))
	_ = c.Close()
	if err != nil {
		return err
	}
	var g agentGrant
	if err := json.Unmarshal(b, &g); err != nil {
		return errors.New("the remote environment handed this agent nothing to start with")
	}
	cfg := filepath.Join(AgentConfigDir, ".claude.json")
	if _, err := os.Stat(cfg); err != nil && g.ClaudeJSON != "" {
		_ = os.WriteFile(cfg, []byte(g.ClaudeJSON), 0o600)
	}
	if len(g.OAuthAccount) > 0 {
		if b, err := withOAuthAccount(cfg, g.OAuthAccount); err == nil {
			_ = os.WriteFile(cfg, b, 0o600)
		}
	}
	ln, err := net.Listen("tcp", "127.0.0.1:"+port)
	if err != nil {
		return fmt.Errorf("the model's port in this container: %w", err)
	}
	go forwardModel(context.Background(), ln, AgentModelSocket)
	if netPort != "" {
		nl, err := net.Listen("tcp", "127.0.0.1:"+netPort)
		if err != nil {
			return fmt.Errorf("the network's port in this container: %w", err)
		}
		go forwardNet(context.Background(), nl, AgentNetSocket)
	}
	if toolsPort != "" {
		tl, err := net.Listen("tcp", "127.0.0.1:"+toolsPort)
		if err != nil {
			return fmt.Errorf("bento's tools' port in this container: %w", err)
		}
		go forwardTools(context.Background(), tl, AgentToolsSocket)
	}
	if codex {
		if g.Codex == nil {
			return errors.New("the remote environment handed this Codex agent no profile of its own")
		}
		settings := g.Codex.Settings
		if settings == "" {
			b, _ := os.ReadFile(filepath.Join(AgentCodexHome, "bento-config.toml"))
			settings = string(b)
		}
		if err := writeCodexProfile(AgentCodexHome, g.Codex.Profile, ln.Addr().String(), settings); err != nil {
			return fmt.Errorf("Codex's config in this container: %w", err)
		}
		if err := g.setup(false); err != nil {
			return err
		}
		initHandsOver()
		return runChild(agentCodexPath, append([]string{"codex", "--profile", g.Codex.Profile}, args...), codexEnv(withMacEnv(os.Environ(), g.Env)))
	}
	if g.Opencode != nil {
		if err := g.setup(false); err != nil {
			return err
		}
		return opencodeInit(g.Opencode, ln.Addr().String(), g.Env)
	}
	if err := g.setup(shell); err != nil {
		return err
	}
	if own {
		return runOwnType(args, withToolsPath(withMacEnv(os.Environ(), g.Env)))
	}
	if shell {
		if len(args) == 2 && args[0] == "--cwd" {
			_ = os.Chdir(args[1])
		}
		env := withToolsPath(agentEnv(withMacEnv(os.Environ(), g.Env), ln.Addr().String(), os.Getenv("BENTO_KEY_KIND")))
		if g.Codex != nil {
			if err := writeCodexProfile(AgentCodexHome, g.Codex.Profile, shellCodexAddr(ln.Addr().String()), g.Codex.Settings); err != nil {
				fmt.Fprint(os.Stdout, "bento: a codex typed here runs as typed: its config wasn't written: "+err.Error()+"\r\n")
			} else {
				env = append(env, codexProfileVar+"="+g.Codex.Profile, codexStandInVar+"="+AgentStandIn)
			}
		}
		initHandsOver()
		return shellInit(env)
	}
	initHandsOver()
	return runChild(agentClaudePath, append([]string{"claude"}, args...), withToolsPath(agentEnv(withMacEnv(os.Environ(), g.Env), ln.Addr().String(), os.Getenv("BENTO_KEY_KIND"))))
}

func (g agentGrant) setup(shell bool) error {
	if len(g.Setup) == 0 {
		return nil
	}
	env := withToolsPath(withMacEnv(os.Environ(), g.Env))
	if err := runSetup(g.Setup, env, os.Stdout); err != nil {
		if !shell {
			return err
		}
		fmt.Fprint(os.Stdout, "bento: "+InitWords(err)+"\r\n")
	}
	return nil
}

func runOwnType(argv, env []string) error {
	if len(argv) == 0 {
		return initWords("this agent type has no command")
	}
	program, err := lookPathIn(argv[0], env)
	if err != nil {
		return initWords(fmt.Sprintf("%s isn't installed in this sandbox: add it in the space's settings, under Tools or Packages, or use an image that has it", argv[0]))
	}
	initHandsOver()
	return runChild(program, argv, env)
}

func lookPathIn(name string, env []string) (string, error) {
	dirs := ""
	for _, kv := range env {
		if v, ok := strings.CutPrefix(kv, "PATH="); ok {
			dirs = v
		}
	}
	for _, dir := range filepath.SplitList(dirs) {
		if dir == "" {
			continue
		}
		p := filepath.Join(dir, name)
		if st, err := os.Stat(p); err == nil && !st.IsDir() && st.Mode()&0o111 != 0 {
			return p, nil
		}
	}
	return "", fmt.Errorf("%s: not on PATH", name)
}

var codexProfileRe = regexp.MustCompile(`^bento-[0-9a-f]{16}$`)

func writeCodexProfile(home, name, addr, settings string) error {
	if !codexProfileRe.MatchString(name) {
		return fmt.Errorf("%q is no profile of bento's", name)
	}
	if err := os.MkdirAll(home, 0o700); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(home, name+".config.toml"), []byte(codexConfig(addr, []byte(settings))), 0o600)
}

const codexStandInVar = "BENTO_CODEX_KEY"

const codexProfileVar = "BENTO_CODEX_PROFILE"

func codexConfig(addr string, mac []byte) string {
	lines := []string{
		`model_provider = "bento"`,
		`cli_auth_credentials_store = "file"`,
		`check_for_update_on_startup = false`,
		`model_providers.bento = {name="bento account",base_url="http://` + addr + `/v1",wire_api="responses",env_key="` + codexStandInVar + `",supports_websockets=false,stream_idle_timeout_ms=43200000}`,
	}
	for _, l := range strings.Split(string(mac), "\n") {
		k, _, ok := strings.Cut(l, "=")
		k = strings.TrimSpace(k)
		if !ok || k == "" || strings.HasPrefix(k, "[") || strings.HasPrefix(k, "#") {
			continue
		}
		if k == "model_provider" || strings.HasPrefix(k, "model_providers") || k == "cli_auth_credentials_store" || strings.HasSuffix(k, "base_url") {
			continue
		}
		lines = append(lines, strings.TrimSpace(l))
	}
	return strings.Join(lines, "\n") + "\n"
}

func codexEnv(base []string) []string {
	env := make([]string, 0, len(base)+1)
	for _, kv := range base {
		k, _, _ := strings.Cut(kv, "=")
		switch {
		case k == "OPENAI_API_KEY", k == "CODEX_API_KEY", k == codexStandInVar, k == "BENTO_KEY_KIND",
			strings.HasPrefix(k, "BENTO_MODEL_"), anthropicKeyVar(k), k == "CLAUDE_CODE_OAUTH_TOKEN":
			continue
		case k == "PATH":
			_, p, _ := strings.Cut(kv, "=")
			kv = "PATH=" + remenv.ShimDir + ":" + p
		}
		env = append(env, kv)
	}
	return append(env, codexStandInVar+"="+AgentStandIn)
}

func agentEnv(base []string, addr, keyKind string) []string {
	env := make([]string, 0, len(base)+2)
	models := map[string]string{}
	for _, kv := range base {
		k, v, _ := strings.Cut(kv, "=")
		switch k {
		case "BENTO_MODEL_OPUS", "BENTO_MODEL_SONNET", "BENTO_MODEL_HAIKU":
			models[k] = v
			continue
		case "BENTO_KEY_KIND":
			continue
		case anthropicOpenedVar:
			continue
		}
		if k != "CLAUDE_CODE_OAUTH_TOKEN" && !anthropicKeyVar(k) {
			env = append(env, kv)
		}
	}
	for i, kv := range env {
		if p, ok := strings.CutPrefix(kv, "PATH="); ok {
			env[i] = "PATH=" + remenv.ShimDir + ":" + p
		}
	}
	if keyKind != remenv.KeyAPIKey && keyKind != remenv.KeyGateway {
		return env
	}
	env = append(env, "ANTHROPIC_AUTH_TOKEN="+AgentStandIn, "ANTHROPIC_BASE_URL=http://"+addr)
	for _, m := range [][2]string{{"ANTHROPIC_DEFAULT_OPUS_MODEL", models["BENTO_MODEL_OPUS"]}, {"ANTHROPIC_DEFAULT_SONNET_MODEL", models["BENTO_MODEL_SONNET"]}, {"ANTHROPIC_DEFAULT_HAIKU_MODEL", models["BENTO_MODEL_HAIKU"]}} {
		if m[1] != "" {
			env = slices.DeleteFunc(env, func(kv string) bool { return strings.HasPrefix(kv, m[0]+"=") })
			env = append(env, m[0]+"="+m[1])
		}
	}
	return env
}

func anthropicKeyVar(name string) bool {
	return name == "ANTHROPIC_API_KEY" || name == "ANTHROPIC_AUTH_TOKEN" || name == "ANTHROPIC_BASE_URL"
}

const anthropicOpenedVar = "BENTO_ANTHROPIC_OPENED"

type agentsService struct {
	remenvv1.UnimplementedAgentsServer
	s *Server
}

func (x agentsService) PrepareImage(r *remenvv1.PrepareImageRequest, out remenvv1.Agents_PrepareImageServer) error {
	return x.s.prepareImage(out.Context(), r, out.Send)
}

func (x agentsService) InstallTools(r *remenvv1.InstallToolsRequest, out remenvv1.Agents_InstallToolsServer) error {
	err := x.s.installTools(out.Context(), r, out.Send)
	var send errToolsToSend
	if errors.As(err, &send) {
		return status.Error(codes.NotFound, strings.Join(send, ","))
	}
	if err != nil {
		return status.Error(codes.FailedPrecondition, err.Error())
	}
	return nil
}

func (x agentsService) PutToolFile(st remenvv1.Agents_PutToolFileServer) error {
	if err := x.s.putToolFile(st); err != nil {
		return status.Error(codes.InvalidArgument, err.Error())
	}
	return st.SendAndClose(&remenvv1.ToolFileReply{})
}

func (x agentsService) ConfigFolder(_ context.Context, r *remenvv1.ConfigFolderRequest) (*remenvv1.ConfigFolderReply, error) {
	dir, err := x.s.configFolder(r.GetName())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	return &remenvv1.ConfigFolderReply{Path: dir}, nil
}

func (x agentsService) ConfigFolders(_ context.Context, _ *remenvv1.ConfigFoldersRequest) (*remenvv1.ConfigFoldersReply, error) {
	names, err := x.s.configFolders()
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	return &remenvv1.ConfigFoldersReply{Names: names}, nil
}

func (x agentsService) Start(ctx context.Context, r *remenvv1.StartAgentRequest) (*remenvv1.StartAgentReply, error) {
	id, err := x.s.starts.run(r.GetStartId(), func() (string, error) {
		if r.GetStartId() != "" {
			ctx = context.WithoutCancel(ctx)
		}
		return x.s.startAgent(ctx, r)
	})
	if errors.Is(err, errNoClaude) || errors.Is(err, errNoOpencode) || errors.Is(err, errNoCodex) {
		return nil, status.Error(codes.NotFound, err.Error())
	}
	if err != nil {
		return nil, status.Error(codes.FailedPrecondition, err.Error())
	}
	return &remenvv1.StartAgentReply{TerminalId: id}, nil
}

func ownerUID(info os.FileInfo) int {
	if st, ok := info.Sys().(*syscall.Stat_t); ok {
		return int(st.Uid)
	}
	return -1
}

func SweepAgents(s *Server) {
	if s.Helper {
		return
	}
	sweepAgentSockets(s.Home)
	sweepOldAgentFolders()
	sweepStartFiles(s.Home)
	go s.sweepAgentContainers(context.Background())
}

func (s *Server) handBack(ctx context.Context, which, image, dir string) error {
	back := "0:0"
	if which == "machine" {
		back = fmt.Sprintf("%d:%d", os.Getuid(), os.Getgid())
	}
	return s.chownIn(ctx, which, image, dir, back)
}

func (s *Server) handOpencodeData(ctx context.Context, which, image, cfg, iu string) error {
	dir := filepath.Join(cfg, "opencode")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	return s.chownIn(ctx, which, image, dir, iu)
}

func (s *Server) chownIn(ctx context.Context, which, image, dir, to string) error {
	limit := handBackLimit
	if s.handBackFor > 0 {
		limit = s.handBackFor
	}
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	c, done := s.oneShotCmd(ctx, which, runArgs("--rm", "--network", "none", "--mount", "type=bind,src="+dir+",dst=/w", image, "/p", "probe-op", "chown", to, "/w")...)
	c.WaitDelay = containerRemoveDelay
	out, err := c.CombinedOutput()
	done(err)
	if err != nil {
		return errors.New(whyOf(out, err))
	}
	return nil
}

const handBackLimit = 2 * time.Minute

func (s *Server) installLabel() string { return "bento.install=" + s.installID }

func sandboxArgs(r *remenvv1.StartAgentRequest) []string {
	out := []string{"--pids-limit", "4096"}
	if r.GetNoNetwork() || r.GetNetwork() != nil {
		out = append(out, "--network", "none")
	}
	if m := r.GetMemoryMb(); m > 0 {
		out = append(out, "--memory", strconv.FormatUint(uint64(m), 10)+"m")
	}
	if c := r.GetCpus(); c > 0 {
		out = append(out, "--cpus", strconv.FormatFloat(c, 'f', 2, 64))
	}
	return out
}

func (s *Server) emptyFile() (string, error) {
	p := filepath.Join(StateDir(s.Home), "empty")
	if fileExists(p) {
		return p, nil
	}
	if err := os.WriteFile(p, nil, 0o644); err != nil {
		return "", err
	}
	return p, nil
}

func (s *Server) letSandboxIn(ctx context.Context, which, iu, wt, common string, programs ...string) (uint32, error) {
	image := probeImage(s.Revision)
	if err := s.probeImageReady(ctx, which, image); err != nil {
		return 0, err
	}
	uid, err := s.sandboxUID(ctx, which, image, iu, filepath.Dir(wt))
	if err != nil {
		return 0, err
	}
	if err := letSandboxRun(ctx, which, uid, programs...); err != nil {
		return 0, err
	}
	me := uint32(os.Getuid())
	if uid == me {
		return uid, nil
	}
	for _, d := range []string{wt, common} {
		if out, err := exec.CommandContext(ctx, "setfacl", "-R", "-m", fmt.Sprintf("u:%d:rwX", uid), "-m", fmt.Sprintf("d:u:%d:rwX", uid), "-m", fmt.Sprintf("d:u:%d:rwX", me), d).CombinedOutput(); err != nil {
			return 0, fmt.Errorf("letting the sandbox's user into %s: %s", d, aclWhy(out, err))
		}
	}
	return uid, nil
}

func letSandboxRun(ctx context.Context, which string, uid uint32, programs ...string) error {
	if uid == uint32(os.Getuid()) {
		return nil
	}
	if why := sandboxUserProblem(uid, which, realAccount, accountSubIDs(readSmall("/etc/subuid"), accountName(), os.Getuid())); why != "" {
		return errors.New(why)
	}
	for _, f := range programs {
		if out, err := exec.CommandContext(ctx, "setfacl", "-m", fmt.Sprintf("u:%d:rx", uid), f).CombinedOutput(); err != nil {
			return fmt.Errorf("letting the sandbox's user run %s: %s", filepath.Base(f), aclWhy(out, err))
		}
	}
	return nil
}

func dockerGoneWords(which, out string, err error) string {
	where := "Docker in this account"
	if which == "machine" {
		where = "The machine's Docker"
	}
	if w, ok := dockerDeniedWords(which, out); ok {
		return w
	}
	if why := said.Why(out); why != "" {
		return where + " doesn't answer. docker said: " + remenv.Line(why, remenv.MaxDetail)
	}
	if errors.Is(err, exec.ErrNotFound) {
		return where + " isn't there: there is no docker program on this account's PATH."
	}
	if err == nil {
		return where + " doesn't answer."
	}
	if w, ok := dockerDeniedWords(which, err.Error()); ok {
		return w
	}
	return where + " doesn't answer: " + said.Of(err)
}

func registryUnreached(line string) bool {
	l := strings.ToLower(line)
	pulling := strings.Contains(l, "failed to resolve source metadata") || strings.Contains(l, "failed to do request") ||
		strings.Contains(l, "error pulling") || strings.Contains(l, "failed to fetch") || strings.Contains(l, "registry")
	reach := strings.Contains(l, "dial tcp") || strings.Contains(l, "no such host") || strings.Contains(l, "i/o timeout") ||
		strings.Contains(l, "tls handshake timeout") || strings.Contains(l, "connection refused") || strings.Contains(l, "network is unreachable") ||
		strings.Contains(l, "context deadline exceeded")
	return pulling && reach
}

func registryWords(which, line string) string {
	where := "in the environment of Docker's service in this account (~/.config/systemd/user/docker.service.d/), then restart it"
	if which == "machine" {
		where = "in the environment of the machine's docker.service (/etc/systemd/system/docker.service.d/), then restart it"
	}
	return "this remote environment can't reach the image registry: " + remenv.Line(strings.TrimSpace(line), remenv.MaxDetail) +
		". If it reaches the internet through a proxy, set HTTPS_PROXY (and NO_PROXY) " + where + "."
}

func (x agentsService) HasOpencode(_ context.Context, r *remenvv1.HasOpencodeRequest) (*remenvv1.ProgramThere, error) {
	if !versionRe.MatchString(r.GetVersion()) {
		return nil, status.Error(codes.InvalidArgument, "no OpenCode version")
	}
	there := fileSum(filepath.Join(x.s.Home, remenv.OpencodePath(r.GetVersion()))) == r.GetSha256()
	return &remenvv1.ProgramThere{There: there}, nil
}

func (x agentsService) HasClaude(_ context.Context, r *remenvv1.HasClaudeRequest) (*remenvv1.HasClaudeReply, error) {
	if !versionRe.MatchString(r.GetVersion()) {
		return nil, status.Error(codes.InvalidArgument, "no Claude Code version")
	}
	there := fileSum(filepath.Join(x.s.Home, remenv.ClaudePath(r.GetVersion()))) == r.GetSha256()
	return &remenvv1.HasClaudeReply{There: there}, nil
}
