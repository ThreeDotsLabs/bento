package sandbox

import (
	"errors"
	"fmt"
	"path"
	"sort"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

const (
	ToolsDir   = "/opt/bento/tools"
	HelperDir  = "/opt/bento/bin"
	Helper     = HelperDir + "/bento-agent"
	ClaudeDir  = "/opt/bento/claude"
	CodexDir   = "/opt/bento/codex"
	PasteDir   = "/opt/bento/paste"
	CacheRoot  = "/opt/bento/cache"
	GoMacDir   = "/opt/bento/gomac"
	ShellDir   = "/opt/bento/shell"
	SocketPath = "/var/run/docker.sock"
)

const (
	LabelOwner   = "dev.bento.owner"
	LabelSpace   = "dev.bento.space"
	LabelPane    = "dev.bento.pane"
	LabelKind    = "dev.bento.kind"
	LabelManaged = "dev.bento.managed"
	LabelTest    = "dev.bento.test"
)

const (
	KindAgent    = "agent"
	KindShell    = "shell"
	KindFirewall = "firewall"
	KindVerify   = "verify"
	KindMeasure  = "measure"
)

type MountKind string

const (
	Bind   MountKind = "bind"
	Volume MountKind = "volume"
	Tmpfs  MountKind = "tmpfs"
)

type Mount struct {
	Kind     MountKind
	Source   string
	Target   string
	ReadOnly bool
	Why      string
}

type VolumeSpec struct {
	Name     string
	Owned    bool
	CopyFrom string
	Shared   bool
}

type PortMap struct {
	Port     int
	Name     string
	HostPort int
}

type ImageBuild struct {
	Dockerfile string
	Context    string
	Tag        string
	Args       map[string]string
}

type Prepared struct {
	Path string
	File bool
}

type SecretSlot struct {
	Name     string
	Delivery core.SecretDelivery
	Path     string
	Setup    string
}

type Firewall struct {
	BentoPort  int
	Exceptions []string
}

var RootCaps = []string{"CHOWN", "DAC_OVERRIDE", "FOWNER", "FSETID", "SETUID", "SETGID", "KILL", "AUDIT_WRITE"}

func RootAllowed(sb core.Sandbox) bool {
	return sb.Type == core.SandboxVM || sb.Type == core.SandboxDocker && sb.AllowSudo
}

type Plan struct {
	Type       core.SandboxType
	Kind       string
	Image      string
	Build      *ImageBuild
	User       string
	Home       string
	WorkDir    string
	Entrypoint []string
	Cmd        []string
	Env        []string
	Mounts     []Mount
	Volumes    []VolumeSpec
	Prepare    []Prepared
	Secrets    []SecretSlot
	Network    core.NetworkMode
	Ports      []PortMap
	ExtraHosts []string
	Firewall   *Firewall
	Labels     map[string]string
	GroupAdd   []string
	Root       bool
	GPU        GPU
	Memory     int64
	NanoCPUs   int64
	PidsLimit  int64
	Notes      []string
}

type GitFacts struct {
	DotGit         string
	Linked         bool
	Common         string
	Admin          string
	WorktreeConfig bool
	HooksPath      string
	Nested         []string
	Others         []OtherWorktree
}

func (g GitFacts) None() bool { return g.DotGit == "" }

type OtherWorktree struct {
	Path  string
	Main  bool
	Hooks string
}

func (o OtherWorktree) DotGit() string { return o.Path + "/.git" }

type HomeEntry struct {
	Name   string
	Source string
	Dir    bool
}

type Facts struct {
	GPU                     GPU
	Agent                   core.AgentKind
	Kind                    string
	SpaceID                 core.ID
	PaneID                  core.ID
	InstallID               string
	Main                    string
	Worktree                string
	StartDir                string
	Git                     GitFacts
	MacHome                 string
	ClaudeHome              string
	CodexState              string
	Home                    []HomeEntry
	ProjectDir              string
	ForkProjectDir, ForkDir string
	SharedConfig            string
	ClaudeJSON              string
	AgentsSkills            string
	DefaultImage            string
	ImageUser               string
	ImageHome               string
	HelperDir               string
	ClaudeBinDir            string
	CodexBinDir             string
	PasteDir                string
	EmptyFile               string
	ShellIntegration        string
	Caches                  []CacheMount
	SocketGID               string
	UserName, UserEmail     string
	GoPrivate               string
	EngineMemory            int64
	EngineCPUs              int
	ReceiverPort            int
	BentoEnv                []string
	MacEnv                  func(string) string
	ToolsVolume             string
	ToolsPaths              []string
	ToolsEnv                []string
	ToolsAt                 map[string]string
}

type CacheMount struct {
	Name        string
	Target      string
	Env         []core.KeyValue
	Volume      string
	MacPath     string
	Strategy    core.CacheStrategy
	Owned       bool
	GoDownloads string
}

var (
	ErrNoNetwork = errors.New("choose a network for this space first (Space Settings › Sandbox)")
	ErrRootImage = errors.New("the image runs as root, and Claude Code won't skip permissions as root: set a user under Image, or add USER to the Dockerfile")
)

func Build(sb core.Sandbox, f Facts) (Plan, error) {
	if !sb.Type.Containers() {
		return Plan{}, fmt.Errorf("%s has no Docker plan", sb.Type.Name())
	}
	if sb.Network == core.NetUnset {
		return Plan{}, ErrNoNetwork
	}
	kind := f.Kind
	if kind == "" {
		kind = KindAgent
	}
	p := Plan{Type: sb.Type, Kind: kind, Network: sb.Network}

	if sb.Image.Dockerfile != "" {
		b := &ImageBuild{Dockerfile: path.Join(f.Main, sb.Image.Dockerfile), Tag: sb.Image.Tag, Args: map[string]string{}}
		b.Context = path.Dir(b.Dockerfile)
		if sb.Image.Context != "" {
			b.Context = path.Join(f.Main, sb.Image.Context)
		}
		if b.Tag == "" {
			b.Tag = "bento/space-" + strings.ToLower(string(f.SpaceID)) + ":latest"
		}
		for _, kv := range sb.Image.Args {
			b.Args[kv.Key] = kv.Value
		}
		p.Build, p.Image = b, b.Tag
	} else {
		p.Image = f.DefaultImage
	}
	p.User = sb.Image.User
	if p.User == "" {
		p.User = f.ImageUser
	}
	if p.User == "" || p.User == "root" || p.User == "0" || strings.HasPrefix(p.User, "0:") {
		return Plan{}, ErrRootImage
	}
	p.Home = f.ImageHome
	p.Root = RootAllowed(sb)
	if sb.GPU() {
		p.GPU = f.GPU
	}
	if sb.Home == core.HomeLive {
		p.Home = f.MacHome
	}
	p.WorkDir = f.StartDir
	if p.WorkDir == "" {
		p.WorkDir = f.Worktree
	}
	p.Entrypoint = []string{Helper}
	p.Cmd = []string{kind}

	p.worktree(sb, f)
	p.home(sb, f)
	p.caches(sb, f)
	for _, dir := range sb.Folders {
		dir = strings.Trim(path.Clean("/"+dir), "/")
		if dir == "" || dir == "." {
			continue
		}
		name := volumeName(f.InstallID, f.SpaceID, "folder", shortHash(f.Worktree+"/"+dir))
		p.volume(VolumeSpec{Name: name, Owned: true})
		p.Mounts = append(p.Mounts, Mount{Kind: Volume, Source: name, Target: path.Join(f.Worktree, dir), Why: "built in the sandbox, not on the Mac"})
	}
	p.Mounts = append(p.Mounts,
		Mount{Kind: Bind, Source: f.HelperDir, Target: HelperDir, ReadOnly: true, Why: "bento's helper"},
		Mount{Kind: Bind, Source: f.PasteDir, Target: PasteDir, ReadOnly: true, Why: "the image you pasted last"},
	)
	if f.Agent == core.AgentCodex {
		p.Mounts = append(p.Mounts, Mount{Kind: Bind, Source: f.CodexBinDir, Target: CodexDir, ReadOnly: true, Why: "Codex, the version on your Mac"})
	} else if f.Agent != core.AgentCodex && !sb.Image.OwnClaude {
		p.Mounts = append(p.Mounts, Mount{Kind: Bind, Source: f.ClaudeBinDir, Target: ClaudeDir, ReadOnly: true, Why: "Claude Code, the version on your Mac"})
	}
	if f.ToolsVolume != "" {
		p.Mounts = append(p.Mounts, Mount{Kind: Volume, Source: f.ToolsVolume, Target: ToolsDir, ReadOnly: true, Why: "the space's tools, from the store every space shares"})
	}
	if kind == KindShell && f.ShellIntegration != "" {
		p.Mounts = append(p.Mounts, Mount{Kind: Bind, Source: f.ShellIntegration, Target: ShellDir, ReadOnly: true, Why: "bento's shell integration: how each command ended"})
	}
	for _, m := range sb.Mounts {
		target := m.Target
		if target == "" {
			target = m.Source
		}
		p.Mounts = append(p.Mounts, Mount{Kind: Bind, Source: m.Source, Target: target, ReadOnly: m.ReadOnly, Why: "an extra folder you allowed"})
	}
	if sb.Docker == core.DockerSocket {
		p.Mounts = append(p.Mounts, Mount{Kind: Bind, Source: SocketPath, Target: SocketPath, Why: "your Docker's socket"})
		if f.SocketGID != "" {
			p.GroupAdd = append(p.GroupAdd, f.SocketGID)
		}
	}

	p.env(sb, f)
	for _, s := range sb.Secrets {
		if !s.InSandbox() {
			continue
		}
		p.Secrets = append(p.Secrets, SecretSlot{Name: s.Name, Delivery: s.Delivery, Path: s.Path, Setup: s.Setup})
	}

	if sb.Network != core.NetHost {
		p.ExtraHosts = []string{"host.docker.internal:host-gateway"}
		for _, port := range sb.Ports {
			pm := PortMap{Port: port.Port, Name: port.Name}
			if port.Keep {
				pm.HostPort = port.Port
			}
			p.Ports = append(p.Ports, pm)
		}
	}
	if sb.Network == core.NetNoLocal {
		fw := &Firewall{BentoPort: f.ReceiverPort}
		for _, e := range sb.Except {
			fw.Exceptions = append(fw.Exceptions, e.Address)
		}
		p.Firewall = fw
	}

	p.Labels = map[string]string{
		LabelOwner: f.InstallID,
		LabelSpace: string(f.SpaceID),
		LabelPane:  string(f.PaneID),
		LabelKind:  kind,
	}
	p.Memory, p.NanoCPUs = Limits(sb.Limits, f.EngineMemory, f.EngineCPUs)
	p.PidsLimit = 4096
	p.pin()
	sort.SliceStable(p.Mounts, func(i, j int) bool { return depth(p.Mounts[i].Target) < depth(p.Mounts[j].Target) })
	for _, m := range p.Mounts {
		if m.Kind != Tmpfs && m.Source == "" {
			return Plan{}, fmt.Errorf("nothing to mount at %s (%s)", m.Target, m.Why)
		}
	}
	return p, nil
}

func Limits(l core.SandboxLimits, engineMemory int64, engineCPUs int) (memory, nanoCPUs int64) {
	memory = int64(l.MemoryMB) << 20
	if l.MemoryPct > 0 && engineMemory > 0 {
		memory = engineMemory * int64(l.MemoryPct) / 100
	}
	if memory == 0 {
		memory = DefaultMemory(engineMemory)
	}
	nanoCPUs = int64(l.CPUs * 1e9)
	if l.CPUsPct > 0 {
		nanoCPUs = 0
		if engineCPUs > 0 {
			nanoCPUs = int64(engineCPUs) * int64(l.CPUsPct) * 1e7
		}
	}
	return memory, nanoCPUs
}

func DefaultMemory(engine int64) int64 {
	const cap8 = int64(8) << 30
	if engine <= 0 || engine/2 > cap8 {
		return cap8
	}
	return engine / 2
}

const SettingsDir = ".bento"

func (p *Plan) worktree(sb core.Sandbox, f Facts) {
	w, g := f.Worktree, f.Git
	p.Mounts = append(p.Mounts, Mount{Kind: Bind, Source: w, Target: w, Why: "the worktree"})
	if sb.Worktrees == core.WorktreesHidden {
		for _, n := range g.Nested {
			p.Mounts = append(p.Mounts, Mount{Kind: Tmpfs, Target: n, ReadOnly: true, Why: "another worktree, hidden"})
		}
	} else {
		p.others(sb, f)
	}
	if !g.Linked {
		tbd := w + "/" + SettingsDir
		p.Mounts = append(p.Mounts, Mount{Kind: Bind, Source: tbd, Target: tbd, ReadOnly: true, Why: "bento's settings for this space, read-only"})
	}
	if g.None() {
		return
	}
	level := sb.Git
	if level == core.GitCommit && !g.Linked {
		level = core.GitReadOnly
		p.Notes = append(p.Notes, "Commit works in worktrees only: this is the main checkout, so git is read-only here.")
	}
	switch level {
	case core.GitHidden:
		if g.Linked {
			p.Mounts = append(p.Mounts, Mount{Kind: Bind, Source: f.EmptyFile, Target: g.DotGit, ReadOnly: true, Why: "git hidden"})
		} else {
			p.Mounts = append(p.Mounts, Mount{Kind: Tmpfs, Target: g.DotGit, ReadOnly: true, Why: "git hidden"})
		}
		return
	case core.GitReadOnly:
		if g.Linked {
			p.Mounts = append(p.Mounts,
				Mount{Kind: Bind, Source: g.DotGit, Target: g.DotGit, ReadOnly: true, Why: "the worktree's pointer to its git folder"},
				Mount{Kind: Bind, Source: g.Common, Target: g.Common, ReadOnly: true, Why: "git, read-only"})
		} else {
			p.Mounts = append(p.Mounts, Mount{Kind: Bind, Source: g.DotGit, Target: g.DotGit, ReadOnly: true, Why: "git, read-only"})
		}
	case core.GitCommit:
		p.Mounts = append(p.Mounts,
			Mount{Kind: Bind, Source: g.DotGit, Target: g.DotGit, ReadOnly: true, Why: "the worktree's pointer to its git folder"},
			Mount{Kind: Bind, Source: g.Common, Target: g.Common, ReadOnly: true, Why: "git, read-only but for what a commit writes"},
			Mount{Kind: Bind, Source: g.Common + "/objects", Target: g.Common + "/objects", Why: "commits write objects"},
			Mount{Kind: Bind, Source: g.Common + "/refs", Target: g.Common + "/refs", Why: "commits move branches"},
			Mount{Kind: Bind, Source: g.Common + "/logs", Target: g.Common + "/logs", Why: "reflogs"},
			Mount{Kind: Bind, Source: g.Admin, Target: g.Admin, Why: "this worktree's index and HEAD"},
			Mount{Kind: Bind, Source: g.Admin + "/commondir", Target: g.Admin + "/commondir", ReadOnly: true, Why: "pinned: where git finds the repository"},
			Mount{Kind: Bind, Source: g.Admin + "/gitdir", Target: g.Admin + "/gitdir", ReadOnly: true, Why: "pinned: where the worktree is"},
		)
		if g.WorktreeConfig {
			p.Mounts = append(p.Mounts, Mount{Kind: Bind, Source: g.Admin + "/config.worktree", Target: g.Admin + "/config.worktree", ReadOnly: true, Why: "pinned: this worktree's config"})
		}
	}
	if hp := g.HooksPath; hp != "" && strings.HasPrefix(hp, w+"/") {
		rel := strings.TrimPrefix(hp, w+"/")
		parts := strings.Split(rel, "/")
		for i := 1; i < len(parts); i++ {
			dir := w + "/" + strings.Join(parts[:i], "/")
			p.Mounts = append(p.Mounts, Mount{Kind: Bind, Source: dir, Target: dir, Why: "pinned: a parent of the hooks"})
		}
		p.Mounts = append(p.Mounts, Mount{Kind: Bind, Source: hp, Target: hp, ReadOnly: true, Why: "the repository's hooks, read-only"})
	}
}

func (p *Plan) others(sb core.Sandbox, f Facts) {
	ro := sb.Worktrees == core.WorktreesRead
	why := "another worktree"
	if ro {
		why = "another worktree, read-only"
	}
	for _, o := range f.Git.Others {
		p.Mounts = append(p.Mounts, Mount{Kind: Bind, Source: o.Path, Target: o.Path, ReadOnly: ro, Why: why})
		switch {
		case sb.Git == core.GitHidden && o.Main:
			p.Mounts = append(p.Mounts, Mount{Kind: Tmpfs, Target: o.DotGit(), ReadOnly: true, Why: "git hidden"})
		case sb.Git == core.GitHidden:
			p.Mounts = append(p.Mounts, Mount{Kind: Bind, Source: f.EmptyFile, Target: o.DotGit(), ReadOnly: true, Why: "git hidden"})
		case !ro && !o.Main:
			p.Mounts = append(p.Mounts, Mount{Kind: Bind, Source: o.DotGit(), Target: o.DotGit(), ReadOnly: true, Why: "pinned: another worktree's pointer to its git folder"})
		}
		if ro {
			continue
		}
		if o.Main {
			tbd := o.Path + "/" + SettingsDir
			p.Mounts = append(p.Mounts, Mount{Kind: Bind, Source: tbd, Target: tbd, ReadOnly: true, Why: "bento's settings for this space, read-only"})
		}
		if o.Hooks != "" {
			p.Mounts = append(p.Mounts, Mount{Kind: Bind, Source: o.Hooks, Target: o.Hooks, ReadOnly: true, Why: "another worktree's hooks, read-only"})
		}
	}
}

func (p *Plan) pin() {
	at := map[string]Mount{}
	for _, m := range p.Mounts {
		at[m.Target] = m
	}
	writable := func(dir string) bool {
		for d := path.Dir(dir); d != "/" && d != "."; d = path.Dir(d) {
			if m, ok := at[d]; ok {
				return m.Kind == Bind && !m.ReadOnly && m.Source == m.Target
			}
		}
		return false
	}
	seen := map[string]bool{}
	var pins []string
	for _, m := range p.Mounts {
		if !m.ReadOnly && m.Kind != Tmpfs {
			continue
		}
		for d := path.Dir(m.Target); d != "/" && d != "."; d = path.Dir(d) {
			if _, mounted := at[d]; mounted || seen[d] || !writable(d) {
				continue
			}
			seen[d] = true
			pins = append(pins, d)
		}
	}
	sort.Strings(pins)
	for _, d := range pins {
		p.Mounts = append(p.Mounts, Mount{Kind: Bind, Source: d, Target: d, Why: "pinned: a parent of something read-only"})
	}
}

func (p *Plan) home(sb core.Sandbox, f Facts) {
	if f.Agent == core.AgentCodex {
		home := volumeName(f.InstallID, f.SpaceID, "home", "")
		p.volume(VolumeSpec{Name: home, Owned: true})
		p.Mounts = append(p.Mounts, Mount{Kind: Volume, Source: home, Target: p.Home, Why: "the agent's home, per space"})
		codex := p.Home + "/.codex"
		p.Mounts = append(p.Mounts, Mount{Kind: Bind, Source: f.CodexState, Target: codex, Why: "Codex state without your terminal's credentials"})
		for _, e := range f.Home {
			p.Mounts = append(p.Mounts, Mount{Kind: Bind, Source: e.Source, Target: codex + "/" + e.Name, ReadOnly: true, Why: "your " + e.Name + ", live"})
		}
		return
	}
	switch sb.Home {
	case core.HomeLive:
		home := volumeName(f.InstallID, f.SpaceID, "home", "")
		p.volume(VolumeSpec{Name: home, Owned: true})
		p.Mounts = append(p.Mounts, Mount{Kind: Volume, Source: home, Target: p.Home, Why: "the agent's home, per space"})
		claude := p.Home + "/.claude"
		p.Prepare = append(p.Prepare, Prepared{Path: claude}, Prepared{Path: claude + "/projects"})
		for _, e := range f.Home {
			p.Mounts = append(p.Mounts, Mount{Kind: Bind, Source: e.Source, Target: claude + "/" + e.Name, ReadOnly: true, Why: "your " + e.Name + ", live"})
		}
		if f.ProjectDir != "" {
			dir := claude + "/projects/" + ProjectDirName(f.StartDir)
			p.Mounts = append(p.Mounts, Mount{Kind: Bind, Source: f.ProjectDir, Target: dir, Why: "this worktree's transcripts, shared with the Mac"})
		}
		if f.ForkProjectDir != "" && f.ForkDir != "" && ProjectDirName(f.ForkDir) != ProjectDirName(f.StartDir) {
			dir := claude + "/projects/" + ProjectDirName(f.ForkDir)
			p.Mounts = append(p.Mounts, Mount{Kind: Bind, Source: f.ForkProjectDir, Target: dir, Why: "the transcripts of the worktree its conversation comes from, shared with the Mac"})
		}
	case core.HomeShared:
		claude := p.Home + "/.claude"
		if f.SharedConfig != "" {
			p.Mounts = append(p.Mounts, Mount{Kind: Bind, Source: f.SharedConfig, Target: claude, Why: "the shared Claude Code config, on your Mac"})
		} else {
			p.volume(VolumeSpec{Name: "claude_config"})
			p.Mounts = append(p.Mounts, Mount{Kind: Volume, Source: "claude_config", Target: claude, Why: "the shared Claude Code volume"})
		}
		p.Mounts = append(p.Mounts, Mount{Kind: Bind, Source: f.ClaudeHome, Target: p.Home + "/.claude-host", ReadOnly: true, Why: "your ~/.claude, to seed the volume"})
		if f.ClaudeJSON != "" {
			p.Mounts = append(p.Mounts, Mount{Kind: Bind, Source: f.ClaudeJSON, Target: p.Home + "/.claude.json.host", ReadOnly: true, Why: "a snapshot of your ~/.claude.json"})
		}
		if f.AgentsSkills != "" {
			p.Mounts = append(p.Mounts, Mount{Kind: Bind, Source: f.AgentsSkills, Target: claude + "/skills", ReadOnly: true, Why: "your ~/.agents/skills"})
		}
	case core.HomeNone:
		home := volumeName(f.InstallID, f.SpaceID, "home", "")
		p.volume(VolumeSpec{Name: home, Owned: true})
		p.Mounts = append(p.Mounts, Mount{Kind: Volume, Source: home, Target: p.Home, Why: "the agent's home, per space"})
	}
}

func (p *Plan) caches(sb core.Sandbox, f Facts) {
	for _, c := range f.Caches {
		switch c.Strategy {
		case core.CacheMac:
			p.Mounts = append(p.Mounts, Mount{Kind: Bind, Source: c.MacPath, Target: c.Target, Why: "your Mac's own " + c.Name + " cache, writable"})
		default:
			p.volume(VolumeSpec{Name: c.Volume, Owned: c.Owned, CopyFrom: copyFrom(c), Shared: c.Strategy == core.CacheShared})
			p.Mounts = append(p.Mounts, Mount{Kind: Volume, Source: c.Volume, Target: c.Target, Why: "the " + c.Name + " cache"})
			if c.Strategy == core.CacheGoMac && c.GoDownloads != "" {
				p.Mounts = append(p.Mounts, Mount{Kind: Bind, Source: c.GoDownloads, Target: GoMacDir, ReadOnly: true, Why: "your Mac's Go downloads, read-only"})
			}
		}
		for _, kv := range c.Env {
			p.Env = append(p.Env, kv.Key+"="+kv.Value)
		}
		if c.Strategy == core.CacheGoMac && c.GoDownloads != "" {
			p.Env = append(p.Env, "GOPROXY=file://"+GoMacDir+",https://proxy.golang.org,direct", "GONOPROXY=none")
			if f.GoPrivate != "" {
				p.Env = append(p.Env, "GONOSUMDB="+f.GoPrivate)
			}
		}
	}
}

func copyFrom(c CacheMount) string {
	if c.Strategy == core.CacheCopy {
		return c.MacPath
	}
	return ""
}

func (p *Plan) env(sb core.Sandbox, f Facts) {
	env := []string{
		"HOME=" + p.Home,
		"TERM=xterm-256color",
		"COLORTERM=truecolor",
		"LANG=C.UTF-8",
		"DISPLAY=:0",
		"DISABLE_AUTOUPDATER=1",
	}
	env = append(env, core.AgentTerminalEnv()...)
	git := []core.KeyValue{
		{Key: "core.checkStat", Value: "minimal"},
		{Key: "core.trustctime", Value: "false"},
		{Key: "safe.directory", Value: "*"},
		{Key: "commit.gpgsign", Value: "false"},
		{Key: "gc.auto", Value: "0"},
	}
	if f.UserName != "" {
		git = append(git, core.KeyValue{Key: "user.name", Value: f.UserName})
	}
	if f.UserEmail != "" {
		git = append(git, core.KeyValue{Key: "user.email", Value: f.UserEmail})
	}
	env = append(env, fmt.Sprintf("GIT_CONFIG_COUNT=%d", len(git)))
	for i, kv := range git {
		env = append(env, fmt.Sprintf("GIT_CONFIG_KEY_%d=%s", i, kv.Key), fmt.Sprintf("GIT_CONFIG_VALUE_%d=%s", i, kv.Value))
	}
	level := sb.Git
	switch {
	case level == core.GitHidden:
		env = append(env, "GOFLAGS=-buildvcs=false")
	case level == core.GitReadOnly || !f.Git.Linked:
		env = append(env, "GIT_OPTIONAL_LOCKS=0")
	}
	for _, e := range sb.Env {
		v := e.Value
		if e.FromMac {
			if f.MacEnv == nil {
				continue
			}
			v = f.MacEnv(e.Name)
			if v == "" {
				continue
			}
		}
		env = append(env, e.Name+"="+ExpandTools(v, f.ToolsAt))
	}
	if len(f.ToolsPaths) > 0 {
		env = append(env, "BENTO_TOOLS_PATH="+strings.Join(f.ToolsPaths, ":"))
		env = append(env, f.ToolsEnv...)
	}
	env = append(env, f.BentoEnv...)
	p.Env = append(env, p.Env...)
}

func (p *Plan) volume(v VolumeSpec) {
	for _, x := range p.Volumes {
		if x.Name == v.Name {
			return
		}
	}
	p.Volumes = append(p.Volumes, v)
}

func volumeName(install string, space core.ID, what, extra string) string {
	name := "bento"
	if install != "" {
		name += "-" + strings.ToLower(install)
	}
	if space != "" {
		name += "-" + strings.ToLower(string(space))
	}
	name += "-" + what
	if extra != "" {
		name += "-" + extra
	}
	return name
}

func VolumeName(install string, space core.ID, what, extra string) string {
	return volumeName(install, space, what, extra)
}

func depth(p string) int { return strings.Count(strings.TrimRight(p, "/"), "/") }

func ProjectDirName(dir string) string {
	b := []byte(dir)
	for i, c := range b {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9') {
			b[i] = '-'
		}
	}
	return string(b)
}

func shortHash(s string) string {
	return core.GrantHash("x", s)[:10]
}

func equalSandbox(a, b core.Sandbox) bool { return Key(a) == Key(b) }
