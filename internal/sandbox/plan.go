package sandbox

import (
	"errors"
	"fmt"
	"net/netip"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode/utf16"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

const (
	ToolsDir          = "/opt/bento/tools"
	HelperDir         = "/opt/bento/bin"
	InsideEnv         = "BENTO_SANDBOX"
	Helper            = HelperDir + "/bento-agent"
	ClaudeDir         = "/opt/bento/claude"
	CodexDir          = "/opt/bento/codex"
	OpencodeDir       = "/opt/bento/opencode"
	OpencodeData      = "/opt/bento/opencode-data"
	OpencodeSettings  = "/opt/bento/opencode-settings"
	OpencodeCarried   = "/opt/bento/opencode-config"
	PasteDir          = "/opt/bento/paste"
	CacheRoot         = "/opt/bento/cache"
	GoMacDir          = "/opt/bento/gomac"
	MacReadRoot       = "/opt/bento/mac"
	ShellDir          = "/opt/bento/shell"
	FormerConfig      = "/opt/bento/former-config"
	ReceiverDir       = "/opt/bento/receiver"
	ClaudeSessionsDir = "/opt/bento/claude-sessions"
	SocketPath        = "/var/run/docker.sock"
)

const (
	LabelOwner     = "dev.bento.owner"
	LabelSpace     = "dev.bento.space"
	LabelPane      = "dev.bento.pane"
	LabelKind      = "dev.bento.kind"
	LabelManaged   = "dev.bento.managed"
	LabelTest      = "dev.bento.test"
	LabelHeldBinds = "dev.bento.held-binds"
)

const (
	KindAgent    = "agent"
	KindShell    = "shell"
	KindFirewall = "firewall"
	KindVerify   = "verify"
	KindMeasure  = "measure"
	KindSignIn   = "sign-in"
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
	Spare    bool
}

type VolumeSpec struct {
	Name     string
	Owned    bool
	CopyFrom string
	Shared   bool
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
	Mode       core.NetworkMode
	BentoPort  int
	Exceptions []string
	MacAddrs   []netip.Addr
}

func (fw Firewall) Args() []string {
	args := []string{"firewall", "--mode", string(GateMode(fw.Mode)), "--bento-port", strconv.Itoa(fw.BentoPort)}
	for _, a := range fw.MacAddrs {
		args = append(args, "--mac-addr", a.String())
	}
	for _, e := range fw.Exceptions {
		args = append(args, "--except", e)
	}
	return args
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
	DotGit          string
	Linked          bool
	Common          string
	Admin           string
	WorktreeConfig  bool
	HooksPath       string
	Nested          []string
	Others          []OtherWorktree
	Present         []string
	AgentReads      []string
	AgentReadsThere []string
}

var MainCheckoutPins = []string{"config", "hooks", "info", "worktrees", "modules", "remotes", "branches", "config.worktree", "commondir"}

func (g GitFacts) MainCheckoutWhyNot() string {
	has := func(name string) bool { return slices.Contains(g.Present, name) }
	switch {
	case !has("config"):
		return "its .git has no config file to keep read-only"
	case (g.HooksPath == "" || g.HooksPath == g.Common+"/hooks") && !has("hooks"):
		return "its .git has no hooks folder to keep read-only (mkdir .git/hooks makes one)"
	}
	return ""
}

func (g GitFacts) separate() bool { return !g.Linked && g.DotGit != g.Common }

func (g GitFacts) None() bool { return g.DotGit == "" }

type OtherWorktree struct {
	Path  string
	Main  bool
	Hooks string
}

func (o OtherWorktree) DotGit() string { return o.Path + "/.git" }

type OtherSpaceFiles struct {
	Space core.ID
	Name  string
	Paths []string
}

type HomeEntry struct {
	Name   string
	Source string
	Dir    bool
	Links  []HomeLink
	Store  bool
}

type SkillsFolder struct {
	At     string
	Source string
	Links  []HomeLink
}

type HomeLink struct {
	Name, To string
	Source   string
	ReadOnly bool
	ID       string
}

type Facts struct {
	GPU                 GPU
	ListedHosts         []string
	Agent               core.AgentKind
	Kind                string
	SpaceID             core.ID
	SpaceName           string
	PaneID              core.ID
	InstallID           string
	Main                string
	Worktree            string
	StartDir            string
	Git                 GitFacts
	MacHome             string
	ClaudeHome          string
	CodexState          string
	OpencodeState       string
	OpencodeSettings    []HomeEntry
	OpencodeCarried     string
	Home                []HomeEntry
	Seed                []HomeEntry
	Conversations       []ConversationFolder
	SharedConfig        string
	ClaudeJSON          string
	Skills              []SkillsFolder
	DefaultImage        string
	ImageUser           string
	ImageHome           string
	HelperVolume        string
	CnfDir              string
	ClaudeBinDir        string
	CodexBinDir         string
	OpencodeBinDir      string
	PasteDir            string
	EmptyFile           string
	ClaudeSessions      string
	ShellIntegration    string
	Caches              []CacheMount
	SocketGID           string
	UserName, UserEmail string
	GoPrivate           string
	EngineMemory        int64
	EngineCPUs          int
	ReceiverPort        int
	MacAddrs            []netip.Addr
	ReceiverSocket      string
	BentoEnv            []string
	MacEnv              func(string) string
	ToolsVolume         string
	ToolsPaths          []string
	ToolsEnv            []string
	ToolsAt             map[string]string
	OtherSpaces         []OtherSpaceFiles
	OtherSpacesMissing  []string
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
	MacRead     string
	MacReadEnv  []core.KeyValue
}

var (
	ErrRootImage = errors.New("The image runs as root, and Claude Code won't skip permissions as root. Set a user under Image, or add USER to the Dockerfile.")
)

func Build(sb core.Sandbox, f Facts) (Plan, error) {
	if !sb.Type.Containers() {
		return Plan{}, fmt.Errorf("%s has no Docker plan.", sb.Type.Name())
	}
	sb.Network = NetworkRuns(sb)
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
	if kind == KindAgent {
		p.otherSpaces(f)
	}
	live := p.home(sb, f)
	p.skills(sb, f)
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
	p.Mounts = append(p.Mounts, HelperMount(f.HelperVolume))
	if f.CnfDir != "" {
		p.Mounts = append(p.Mounts, CnfMount(f.CnfDir))
	}
	p.Mounts = append(p.Mounts, Mount{Kind: Bind, Source: f.PasteDir, Target: PasteDir, ReadOnly: true, Why: "the image you pasted last"})
	switch {
	case f.Agent == core.AgentCodex:
		p.Mounts = append(p.Mounts, Mount{Kind: Bind, Source: f.CodexBinDir, Target: CodexDir, ReadOnly: true, Why: "Codex, the version on your Mac"})
	case f.Agent == core.AgentOpencode:
		p.Mounts = append(p.Mounts, Mount{Kind: Bind, Source: f.OpencodeBinDir, Target: OpencodeDir, ReadOnly: true, Why: "OpenCode, the version on your Mac"})
	case !ClaudeAgent(f.Agent):
	case !sb.Image.OwnClaude:
		p.Mounts = append(p.Mounts, Mount{Kind: Bind, Source: f.ClaudeBinDir, Target: ClaudeDir, ReadOnly: true, Why: "Claude Code, the version on your Mac"})
	}
	if kind == KindShell && f.CodexBinDir != "" {
		p.Mounts = append(p.Mounts, Mount{Kind: Bind, Source: f.CodexBinDir, Target: CodexDir, ReadOnly: true, Why: "Codex, the version on your Mac", Spare: true})
	}
	if kind == KindShell && f.OpencodeBinDir != "" {
		p.Mounts = append(p.Mounts, Mount{Kind: Bind, Source: f.OpencodeBinDir, Target: OpencodeDir, ReadOnly: true, Why: "OpenCode, the version on your Mac", Spare: true})
		p.Mounts = append(p.Mounts, Mount{Kind: Bind, Source: f.OpencodeState, Target: OpencodeData, Why: "OpenCode's conversations, the space's, on your Mac"})
		p.opencodeCarried(f)
		for _, e := range f.OpencodeSettings {
			p.Mounts = append(p.Mounts, Mount{Kind: Bind, Source: e.Source, Target: OpencodeSettings + "/" + e.Name, ReadOnly: true, Why: "your OpenCode " + e.Name + ", live"})
		}
	}
	if f.ClaudeSessions != "" {
		p.Mounts = append(p.Mounts, Mount{Kind: Bind, Source: f.ClaudeSessions, Target: ClaudeSessionsDir, Why: "your Claude plan's sign-in for sandboxes on this Mac"})
	}
	if f.ToolsVolume != "" {
		p.Mounts = append(p.Mounts, Mount{Kind: Volume, Source: f.ToolsVolume, Target: ToolsDir, ReadOnly: true, Why: "the space's tools, from the store every space shares"})
	}
	if kind == KindShell && f.ShellIntegration != "" {
		p.Mounts = append(p.Mounts, Mount{Kind: Bind, Source: f.ShellIntegration, Target: ShellDir, ReadOnly: true, Why: "bento's shell integration: how each command ended", Spare: true})
	}
	for _, m := range sb.Mounts {
		source, target := m.Paths(f.MacHome, p.Home)
		store := ClaudeConfigIn(p.Home) + "/" + PluginStore
		p.Mounts = slices.DeleteFunc(p.Mounts, func(x Mount) bool {
			if x.Kind == Tmpfs && x.Target == store && (target == store || target == path.Dir(store)) {
				return true
			}
			return x.Target == target && x.Kind == Bind && x.ReadOnly && strings.HasPrefix(x.Target, p.Home+"/")
		})
		p.Mounts = append(p.Mounts, Mount{Kind: Bind, Source: source, Target: target, ReadOnly: m.ReadOnly, Why: "an extra folder you allowed"})
	}
	if sb.Docker == core.DockerSocket {
		p.Mounts = append(p.Mounts, Mount{Kind: Bind, Source: SocketPath, Target: SocketPath, Why: "your Docker's socket"})
		if f.SocketGID != "" {
			p.GroupAdd = append(p.GroupAdd, f.SocketGID)
		}
	}
	p.linkTargets(live, f.Home)
	p.skillLinks(sb, f)

	p.env(sb, f)
	for _, s := range sb.Secrets {
		if !s.InSandbox() {
			continue
		}
		p.Secrets = append(p.Secrets, SecretSlot{Name: s.Name, Delivery: s.Delivery, Path: s.Path, Setup: s.Setup})
	}

	if sb.Network != core.NetHost {
		p.ExtraHosts = []string{"host.docker.internal:host-gateway"}
		if parts, ok := sb.NetParts(); ok && parts.Internet == core.InternetListed && !parts.Host {
			p.ExtraHosts = append(p.ExtraHosts, f.ListedHosts...)
		}
		if f.ReceiverSocket != "" {
			p.Mounts = append(p.Mounts, Mount{Kind: Bind, Source: filepath.Dir(f.ReceiverSocket), Target: ReceiverDir, ReadOnly: true, Why: "how the sandbox reaches bento"})
			p.Env = append(p.Env,
				"BENTO_RECEIVER_SOCKET="+path.Join(ReceiverDir, filepath.Base(f.ReceiverSocket)),
				"BENTO_RECEIVER_PORT="+strconv.Itoa(f.ReceiverPort))
		}
	}
	if parts, ok := sb.Network.Parts(); ok && !parts.Open() {
		fw := &Firewall{Mode: sb.Network, BentoPort: f.ReceiverPort, MacAddrs: f.MacAddrs}
		for _, e := range sb.Except {
			if FirewallHolds(parts.Internet, e.Address) {
				fw.Exceptions = append(fw.Exceptions, e.Address)
			}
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
			return Plan{}, fmt.Errorf("bento has nothing to mount at %s (%s).", m.Target, m.Why)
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
	if engineMemory > 0 && memory > engineMemory {
		memory = engineMemory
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
	fromWorktree := false
	if ReachesMainCheckout(sb, g) {
		if why := g.MainCheckoutWhyNot(); why != "" {
			p.Notes = append(p.Notes, "git is read-only in the main checkout: "+why+".")
			if !g.Linked {
				level = core.GitReadOnly
			}
		} else {
			fromWorktree = g.Linked
		}
	}
	switch level {
	case core.GitHidden:
		if g.Linked || g.separate() {
			p.Mounts = append(p.Mounts, Mount{Kind: Bind, Source: f.EmptyFile, Target: g.DotGit, ReadOnly: true, Why: "git hidden"})
		} else {
			p.Mounts = append(p.Mounts, Mount{Kind: Tmpfs, Target: g.DotGit, ReadOnly: true, Why: "git hidden"})
		}
		return
	case core.GitReadOnly:
		if g.Linked || g.separate() {
			p.Mounts = append(p.Mounts,
				Mount{Kind: Bind, Source: g.DotGit, Target: g.DotGit, ReadOnly: true, Why: "the worktree's pointer to its git folder"},
				Mount{Kind: Bind, Source: g.Common, Target: g.Common, ReadOnly: true, Why: "git, read-only"})
		} else {
			p.Mounts = append(p.Mounts, Mount{Kind: Bind, Source: g.DotGit, Target: g.DotGit, ReadOnly: true, Why: "git, read-only"})
		}
	case core.GitCommit:
		if !g.Linked {
			p.mainCheckoutGit(g)
			break
		}
		if fromWorktree {
			p.mainCheckoutGit(g)
			p.Mounts = append(p.Mounts,
				Mount{Kind: Bind, Source: g.DotGit, Target: g.DotGit, ReadOnly: true, Why: "the worktree's pointer to its git folder"},
				Mount{Kind: Bind, Source: g.Admin, Target: g.Admin, Why: "this worktree's index and HEAD"})
			p.adminPins(g)
			break
		}
		p.Mounts = append(p.Mounts,
			Mount{Kind: Bind, Source: g.DotGit, Target: g.DotGit, ReadOnly: true, Why: "the worktree's pointer to its git folder"},
			Mount{Kind: Bind, Source: g.Common, Target: g.Common, ReadOnly: true, Why: "git, read-only but for what a commit writes"},
			Mount{Kind: Bind, Source: g.Common + "/objects", Target: g.Common + "/objects", Why: "commits write objects"},
			Mount{Kind: Bind, Source: g.Common + "/refs", Target: g.Common + "/refs", Why: "commits move branches"},
			Mount{Kind: Bind, Source: g.Common + "/logs", Target: g.Common + "/logs", Why: "reflogs"},
			Mount{Kind: Bind, Source: g.Admin, Target: g.Admin, Why: "this worktree's index and HEAD"},
		)
		p.adminPins(g)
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
	p.agentReads(sb, g)
}

func (p *Plan) agentReads(sb core.Sandbox, g GitFacts) {
	main := ""
	for _, o := range g.Others {
		if o.Main {
			main = o.Path
		}
	}
	for _, f := range g.AgentReadsThere {
		if sb.Worktrees == core.WorktreesWrite && main != "" && strings.HasPrefix(f, main+"/") {
			parts := strings.Split(strings.TrimPrefix(f, main+"/"), "/")
			for i := 1; i < len(parts); i++ {
				dir := main + "/" + strings.Join(parts[:i], "/")
				if !slices.ContainsFunc(p.Mounts, func(m Mount) bool { return m.Target == dir }) {
					p.Mounts = append(p.Mounts, Mount{Kind: Bind, Source: dir, Target: dir, Why: "pinned: a parent of what the agent reads in the main checkout"})
				}
			}
		}
		p.Mounts = append(p.Mounts, Mount{Kind: Bind, Source: f, Target: f, ReadOnly: true, Why: "the agent's settings in the main checkout, read-only"})
	}
}

func (p *Plan) adminPins(g GitFacts) {
	p.Mounts = append(p.Mounts,
		Mount{Kind: Bind, Source: g.Admin + "/commondir", Target: g.Admin + "/commondir", ReadOnly: true, Why: "pinned: where git finds the repository"},
		Mount{Kind: Bind, Source: g.Admin + "/gitdir", Target: g.Admin + "/gitdir", ReadOnly: true, Why: "pinned: where the worktree is"},
	)
	if g.WorktreeConfig {
		p.Mounts = append(p.Mounts, Mount{Kind: Bind, Source: g.Admin + "/config.worktree", Target: g.Admin + "/config.worktree", ReadOnly: true, Why: "pinned: this worktree's config"})
	}
}

func ReachesMainCheckout(sb core.Sandbox, g GitFacts) bool {
	return sb.Git == core.GitCommit && !g.None() && (!g.Linked || sb.Worktrees == core.WorktreesWrite)
}

func MainCheckoutGitWritable(sb core.Sandbox, f Facts) bool {
	return ReachesMainCheckout(sb, f.Git) && f.Git.MainCheckoutWhyNot() == ""
}

func (p *Plan) mainCheckoutGit(g GitFacts) {
	if g.separate() {
		p.Mounts = append(p.Mounts, Mount{Kind: Bind, Source: g.DotGit, Target: g.DotGit, ReadOnly: true, Why: "the main checkout's pointer to its git folder"})
	}
	p.Mounts = append(p.Mounts, Mount{Kind: Bind, Source: g.Common, Target: g.Common, Why: "git, writable but for what git runs from"})
	for _, name := range MainCheckoutPins {
		if slices.Contains(g.Present, name) {
			at := g.Common + "/" + name
			p.Mounts = append(p.Mounts, Mount{Kind: Bind, Source: at, Target: at, ReadOnly: true, Why: "pinned: git reads it to decide what to run"})
		}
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

func (p *Plan) otherSpaces(f Facts) {
	for _, o := range f.OtherSpaces {
		for _, dir := range o.Paths {
			if dir == f.Worktree {
				continue
			}
			p.Mounts = append(p.Mounts, Mount{Kind: Bind, Source: dir, Target: dir, ReadOnly: true, Why: o.Name + "'s files, read-only (Your other spaces)"})
		}
	}
	for _, m := range f.OtherSpacesMissing {
		p.Notes = append(p.Notes, m)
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

func (p *Plan) opencodeCarried(f Facts) {
	if f.OpencodeCarried != "" {
		p.Mounts = append(p.Mounts, Mount{Kind: Bind, Source: f.OpencodeCarried, Target: OpencodeCarried, Why: "OpenCode's settings as it set them, the space's, on your Mac"})
	}
}

func (p *Plan) home(sb core.Sandbox, f Facts) string {
	if f.Agent == core.AgentOpencode {
		p.homeVolume(f)
		p.Mounts = append(p.Mounts, Mount{Kind: Bind, Source: f.OpencodeState, Target: OpencodeData, Why: "OpenCode's conversations, the space's, on your Mac"})
		p.opencodeCarried(f)
		for _, e := range f.Home {
			if e.Name == "skills" && sb.Skills == core.SkillsWrite {
				p.Mounts = append(p.Mounts, Mount{Kind: Bind, Source: e.Source, Target: OpencodeSettings + "/" + e.Name, Why: "your OpenCode skills, writable"})
				continue
			}
			p.Mounts = append(p.Mounts, Mount{Kind: Bind, Source: e.Source, Target: OpencodeSettings + "/" + e.Name, ReadOnly: true, Why: "your OpenCode " + e.Name + ", live"})
		}
		return ""
	}
	if !ClaudeAgent(f.Agent) && f.Agent != core.AgentCodex {
		p.homeVolume(f)
		return ""
	}
	if f.Agent == core.AgentCodex {
		home := volumeName(f.InstallID, f.SpaceID, "home", "")
		p.volume(VolumeSpec{Name: home, Owned: true})
		p.Mounts = append(p.Mounts, Mount{Kind: Volume, Source: home, Target: p.Home, Why: "the agent's home, per space"})
		codex := p.Home + "/.codex"
		p.Mounts = append(p.Mounts, Mount{Kind: Bind, Source: f.CodexState, Target: codex, Why: "Codex state without your terminal's credentials"})
		for _, e := range f.Home {
			p.Mounts = append(p.Mounts, Mount{Kind: Bind, Source: e.Source, Target: codex + "/" + e.Name, ReadOnly: true, Why: "your " + e.Name + ", live"})
		}
		return codex
	}
	switch sb.Home {
	case core.HomeLive:
		home := volumeName(f.InstallID, f.SpaceID, "home", "")
		p.volume(VolumeSpec{Name: home, Owned: true})
		p.Mounts = append(p.Mounts, Mount{Kind: Volume, Source: home, Target: p.Home, Why: "the agent's home, per space"})
		claude := ClaudeConfigIn(p.Home)
		p.Prepare = append(p.Prepare, Prepared{Path: claude}, Prepared{Path: claude + "/projects"})
		for _, e := range f.Home {
			p.Mounts = append(p.Mounts, Mount{Kind: Bind, Source: e.Source, Target: claude + "/" + e.Name, ReadOnly: true, Why: "your " + e.Name + ", live"})
			if e.Store {
				p.Mounts = append(p.Mounts, Mount{Kind: Tmpfs, Target: claude + "/" + PluginStore, Why: "the container's own folder for what plugins keep, over the Mac's"})
			}
		}
		p.conversations(claude, f, Mount{Kind: Volume, Source: home})
		return claude
	case core.HomeShared:
		claude := ClaudeConfigIn(p.Home)
		config := Mount{Kind: Volume, Source: "claude_config"}
		if f.SharedConfig != "" {
			config = Mount{Kind: Bind, Source: f.SharedConfig}
			p.Mounts = append(p.Mounts, Mount{Kind: Bind, Source: f.SharedConfig, Target: claude, Why: "the shared Claude Code config, on your Mac"})
		} else {
			p.volume(VolumeSpec{Name: "claude_config"})
			p.Mounts = append(p.Mounts, Mount{Kind: Volume, Source: "claude_config", Target: claude, Why: "the shared Claude Code volume"})
			for _, e := range f.Seed {
				p.Mounts = append(p.Mounts, Mount{Kind: Bind, Source: e.Source, Target: p.Home + "/.claude-host/" + e.Name, ReadOnly: true, Why: "your " + e.Name + ", to seed the volume"})
			}
			if len(f.Conversations) > 0 {
				p.Prepare = append(p.Prepare, Prepared{Path: claude + "/projects"})
			}
		}
		if f.ClaudeJSON != "" {
			p.Mounts = append(p.Mounts, Mount{Kind: Bind, Source: f.ClaudeJSON, Target: p.Home + "/.claude.json.host", ReadOnly: true, Why: "a snapshot of your ~/.claude.json"})
		}
		p.conversations(claude, f, config)
	case core.HomeNone:
		home := volumeName(f.InstallID, f.SpaceID, "home", "")
		p.volume(VolumeSpec{Name: home, Owned: true})
		p.Mounts = append(p.Mounts, Mount{Kind: Volume, Source: home, Target: p.Home, Why: "the agent's home, per space"})
	}
	return ""
}

func ClaudeConfigIn(home string) string { return home + "/.claude" }

const PluginStore = "plugins/store"

func (p *Plan) homeVolume(f Facts) {
	home := volumeName(f.InstallID, f.SpaceID, "home", "")
	p.volume(VolumeSpec{Name: home, Owned: true})
	p.Mounts = append(p.Mounts, Mount{Kind: Volume, Source: home, Target: p.Home, Why: "the agent's home, per space"})
}

func ClaudeAgent(k core.AgentKind) bool { return k == "" || k == core.AgentClaude }

func ProgramDir(k core.AgentKind) string {
	switch {
	case k == core.AgentCodex:
		return CodexDir
	case k == core.AgentOpencode:
		return OpencodeDir
	case ClaudeAgent(k):
		return ClaudeDir
	}
	return ""
}

func (p *Plan) conversations(claude string, f Facts, former Mount) {
	if len(f.Conversations) == 0 {
		return
	}
	p.Mounts = append(p.Mounts, Mount{Kind: Tmpfs, Target: claude + "/projects", Why: "the container's own folder of conversations, under the Mac's"})
	former.Target, former.Why = FormerConfig, "the space's shared folder of conversations from before, to join into the Mac's"
	p.Mounts = append(p.Mounts, former)
	for _, c := range f.Conversations {
		p.Mounts = append(p.Mounts, Mount{Kind: Bind, Source: c.Path, Target: claude + "/projects/" + c.Name,
			Why: ConversationsWhy(c.Of, f.SpaceName), Spare: c.Of == OfAWorktree || c.Of == OfARemovedWorktree})
	}
}

func FormerProjects(home core.HomeMode) string {
	switch home {
	case core.HomeLive:
		return FormerConfig + "/.claude/projects"
	case core.HomeShared:
		return FormerConfig + "/projects"
	}
	return ""
}

func (p *Plan) skills(sb core.Sandbox, f Facts) {
	claude := ClaudeAgent(f.Agent)
	if sb.Skills == core.SkillsOff {
		if claude && sb.Home == core.HomeShared {
			p.Mounts = append(p.Mounts, Mount{Kind: Tmpfs, Target: p.Home + "/.claude/skills", ReadOnly: true, Why: "skills from your home folder off: the copy's hidden"})
		}
		return
	}
	ro, mode := sb.Skills != core.SkillsWrite, "read-only"
	if !ro {
		mode = "writable"
	}
	ownHome := !claude || sb.Home != core.HomeShared
	for _, s := range f.Skills {
		at := p.Home + "/" + s.At
		if ownHome {
			if dir := path.Dir(at); dir != p.Home && !slices.Contains(p.Prepare, Prepared{Path: dir}) && !p.mounted(dir) {
				p.Prepare = append(p.Prepare, Prepared{Path: dir})
			}
		}
		p.Mounts = append(p.Mounts, Mount{Kind: Bind, Source: s.Source, Target: at, ReadOnly: ro, Why: "your skills (~/" + s.At + "), " + mode})
	}
}

func (p *Plan) skillLinks(sb core.Sandbox, f Facts) {
	if sb.Skills == core.SkillsOff {
		return
	}
	for _, s := range f.Skills {
		p.linkMounts(p.Home+"/"+s.At, "skills", s.Links, sb.Skills != core.SkillsWrite)
	}
}

func (p *Plan) linkTargets(live string, home []HomeEntry) {
	if live == "" {
		return
	}
	for _, e := range home {
		p.linkMounts(live+"/"+e.Name, e.Name, e.Links, true)
	}
}

func (p *Plan) linkMounts(dir, name string, links []HomeLink, ro bool) {
	for _, l := range links {
		ro := ro || l.ReadOnly
		at := l.To
		if !path.IsAbs(at) {
			at = path.Join(dir, at)
		}
		if p.mounted(at) {
			continue
		}
		p.Mounts = append(p.Mounts, Mount{Kind: Bind, Source: l.Source, Target: at, ReadOnly: ro, Why: "your " + name + "/" + l.Name + ", where its link leads", Spare: true})
	}
}

func (p *Plan) mounted(at string) bool {
	for _, m := range p.Mounts {
		if m.Target != p.Home && (at == m.Target || strings.HasPrefix(at, m.Target+"/")) {
			return true
		}
	}
	return false
}

func (p *Plan) caches(sb core.Sandbox, f Facts) {
	for _, c := range f.Caches {
		if rest, ok := strings.CutPrefix(c.Target, "~/"); ok {
			c.Target = path.Join(p.Home, rest)
		}
		switch c.Strategy {
		case core.CacheMac:
			p.Mounts = append(p.Mounts, Mount{Kind: Bind, Source: c.MacPath, Target: c.Target, Why: "your Mac's own " + c.Name + " cache, writable"})
		default:
			p.volume(VolumeSpec{Name: c.Volume, Owned: c.Owned, CopyFrom: copyFrom(c), Shared: c.Strategy == core.CacheShared})
			p.Mounts = append(p.Mounts, Mount{Kind: Volume, Source: c.Volume, Target: c.Target, Why: "the " + c.Name + " cache"})
			if c.Strategy == core.CacheGoMac && c.GoDownloads != "" {
				p.Mounts = append(p.Mounts, Mount{Kind: Bind, Source: c.GoDownloads, Target: GoMacDir, ReadOnly: true, Why: "your Mac's Go downloads, read-only"})
			}
			if c.Strategy == core.CacheMacRead && c.MacRead != "" {
				p.Mounts = append(p.Mounts, Mount{Kind: Bind, Source: c.MacRead, Target: MacReadRoot + "/" + c.Name, ReadOnly: true, Why: "your Mac's " + c.Name + " downloads, read-only"})
			}
		}
		for _, kv := range c.Env {
			p.Env = append(p.Env, kv.Key+"="+kv.Value)
		}
		if c.Strategy == core.CacheMacRead && c.MacRead != "" {
			for _, kv := range c.MacReadEnv {
				p.Env = append(p.Env, kv.Key+"="+kv.Value)
			}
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

func ContainerEnv(sb core.Sandbox, f Facts) []string {
	defaults := []string{
		"TERM=xterm-256color",
		"COLORTERM=truecolor",
		"LANG=C.UTF-8",
		"DISPLAY=:0",
	}
	level := sb.Git
	switch {
	case level == core.GitHidden:
		defaults = append(defaults, "GOFLAGS=-buildvcs=false")
	case level == core.GitReadOnly || !f.Git.Linked:
		defaults = append(defaults, "GIT_OPTIONAL_LOCKS=0")
	}
	own := []string{"DISABLE_AUTOUPDATER=1"}
	own = append(own, core.AgentTerminalEnv()...)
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
	own = append(own, fmt.Sprintf("GIT_CONFIG_COUNT=%d", len(git)))
	for i, kv := range git {
		own = append(own, fmt.Sprintf("GIT_CONFIG_KEY_%d=%s", i, kv.Key), fmt.Sprintf("GIT_CONFIG_VALUE_%d=%s", i, kv.Value))
	}
	return core.StartEnv(defaults, SpaceEnv(sb, f.MacEnv, f.ToolsAt), own)
}

func SpaceEnv(sb core.Sandbox, macEnv func(string) string, toolsAt map[string]string) []core.KeyValue {
	var out []core.KeyValue
	for _, e := range sb.Env {
		v := e.Value
		if e.FromMac {
			if macEnv == nil {
				continue
			}
			if v = macEnv(e.Name); v == "" {
				continue
			}
		}
		out = append(out, core.KeyValue{Key: e.Name, Value: ExpandTools(v, toolsAt)})
	}
	return out
}

func (p *Plan) env(sb core.Sandbox, f Facts) {
	env := append([]string{"HOME=" + p.Home}, ContainerEnv(sb, f)...)
	if len(f.ToolsPaths) > 0 {
		env = append(env, "BENTO_TOOLS_PATH="+strings.Join(f.ToolsPaths, ":"))
		env = append(env, f.ToolsEnv...)
	}
	env = append(env, f.BentoEnv...)
	p.Env = JoinEnv(env, p.Env)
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

const maxProjectDirName = 200

func ProjectDirName(dir string) string {
	name := dashed(dir)
	if len(name) <= maxProjectDirName {
		return name
	}
	return name[:maxProjectDirName] + "-" + projectDirHash(dir)
}

func dashed(dir string) string {
	var b strings.Builder
	for _, r := range dir {
		switch {
		case r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9':
			b.WriteRune(r)
		case r > 0xFFFF:
			b.WriteString("--")
		default:
			b.WriteByte('-')
		}
	}
	return b.String()
}

func projectDirHash(dir string) string {
	var h int32
	for _, u := range utf16.Encode([]rune(dir)) {
		h = h<<5 - h + int32(u)
	}
	v := int64(h)
	if v < 0 {
		v = -v
	}
	return strconv.FormatInt(v, 36)
}

func shortHash(s string) string {
	return core.GrantHash("x", s)[:10]
}

func equalSandbox(a, b core.Sandbox) bool { return Key(a) == Key(b) }

func JoinEnv(env, cache []string) []string {
	out := append([]string(nil), env...)
	for _, kv := range cache {
		name, value, _ := strings.Cut(kv, "=")
		if at := lastNamed(out, name); at >= 0 && strings.HasPrefix(value, "-") {
			out[at] += " " + value
			continue
		}
		out = append(out, kv)
	}
	return out
}

func lastNamed(env []string, name string) int {
	for i := len(env) - 1; i >= 0; i-- {
		if strings.HasPrefix(env[i], name+"=") {
			return i
		}
	}
	return -1
}

var PlantedNames = []string{"commondir"}
