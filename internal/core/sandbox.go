package core

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

type SandboxType string

const (
	SandboxNone   SandboxType = ""
	SandboxMac    SandboxType = "mac"
	SandboxDocker SandboxType = "docker"
	SandboxVM     SandboxType = "vm"
)

var SandboxTypes = []SandboxType{SandboxNone, SandboxMac, SandboxDocker, SandboxVM}

func (t SandboxType) Name() string {
	switch t {
	case SandboxMac:
		return "Mac sandbox"
	case SandboxDocker:
		return "Docker"
	case SandboxVM:
		return "Private VM"
	}
	return "No sandbox"
}

func SandboxTypeByKey(key string) (SandboxType, bool) {
	for _, t := range SandboxTypes {
		if t.Key() == key {
			return t, true
		}
	}
	return SandboxNone, false
}

func (t SandboxType) Containers() bool { return t == SandboxDocker || t == SandboxVM }

func (t SandboxType) BringsAgent() bool {
	return t == SandboxDocker || t == SandboxVM
}

func (t SandboxType) Key() string {
	if t == SandboxNone {
		return "none"
	}
	return string(t)
}

type GitLevel string

const (
	GitReadOnly GitLevel = ""
	GitHidden   GitLevel = "hidden"
	GitCommit   GitLevel = "commit"
)

type WorktreesMode string

const (
	WorktreesHidden WorktreesMode = ""
	WorktreesRead   WorktreesMode = "read"
	WorktreesWrite  WorktreesMode = "write"
)

func (m *WorktreesMode) UnmarshalJSON(b []byte) error {
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return err
	}
	if s == "hidden" {
		s = ""
	}
	*m = WorktreesMode(s)
	return nil
}

type SkillsMode string

const (
	SkillsRead  SkillsMode = ""
	SkillsOff   SkillsMode = "off"
	SkillsWrite SkillsMode = "write"
)

func (m *SkillsMode) UnmarshalJSON(b []byte) error {
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return err
	}
	if s == "read" {
		s = ""
	}
	*m = SkillsMode(s)
	return nil
}

type HomeMode string

const (
	HomeLive   HomeMode = ""
	HomeShared HomeMode = "shared"
	HomeNone   HomeMode = "none"
)

type NetworkMode string

const (
	NetUnset   NetworkMode = ""
	NetOpen    NetworkMode = "open"
	NetNoLocal NetworkMode = "nolocal"
	NetHost    NetworkMode = "host"
	NetListed  NetworkMode = "listed"
)

type NetInternet string

const (
	InternetEveryPort NetInternet = "every-port"
	InternetHTTPS     NetInternet = "https"
	InternetListed    NetInternet = "listed-addresses"
)

var NetInternets = []NetInternet{InternetListed, InternetHTTPS, InternetEveryPort}

type NetParts struct {
	Internet NetInternet
	MacPorts bool
	Local    bool
	Host     bool
}

var netPresets = map[NetworkMode]NetParts{
	NetOpen:    {Internet: InternetEveryPort, MacPorts: true, Local: true},
	NetNoLocal: {Internet: InternetEveryPort},
	NetListed:  {Internet: InternetHTTPS},
	NetHost:    {Internet: InternetEveryPort, MacPorts: true, Local: true, Host: true},
}

const (
	netPartMac   = "mac-ports"
	netPartLocal = "local-network"
)

func (m NetworkMode) Parts() (NetParts, bool) {
	if p, ok := netPresets[m]; ok {
		return p, true
	}
	words := strings.Split(string(m), "+")
	p := NetParts{Internet: NetInternet(words[0])}
	if !slices.Contains(NetInternets, p.Internet) {
		return NetParts{}, false
	}
	for _, w := range words[1:] {
		switch w {
		case netPartMac:
			p.MacPorts = true
		case netPartLocal:
			p.Local = true
		default:
			return NetParts{}, false
		}
	}
	if p.Mode() != m {
		return NetParts{}, false
	}
	return p, true
}

func (p NetParts) Mode() NetworkMode {
	if p.Host {
		return NetHost
	}
	if p.Internet == "" {
		p.Internet = InternetEveryPort
	}
	for m, pre := range netPresets {
		if pre == p {
			return m
		}
	}
	s := string(p.Internet)
	if p.MacPorts {
		s += "+" + netPartMac
	}
	if p.Local {
		s += "+" + netPartLocal
	}
	return NetworkMode(s)
}

func (p NetParts) Normal() NetParts {
	if p.Host {
		return netPresets[NetHost]
	}
	if p.Internet == "" {
		p.Internet = InternetEveryPort
	}
	return p
}

func (p NetParts) Open() bool {
	return p.Host || p.Internet == InternetEveryPort && p.MacPorts && p.Local
}

func (p NetParts) Preset() bool {
	_, ok := netPresets[p.Mode()]
	return ok
}

func LevelRank(l NetInternet) int { return slices.Index(NetInternets, l) }

func (p NetParts) Looser(q NetParts) bool {
	p, q = p.Normal(), q.Normal()
	switch {
	case p.Host && !q.Host:
		return true
	case q.Host:
		return false
	}
	return LevelRank(p.Internet) > LevelRank(q.Internet) || p.MacPorts && !q.MacPorts || p.Local && !q.Local
}

func (sb Sandbox) NetParts() (NetParts, bool) {
	return sb.Net().Parts()
}

func (t SandboxType) PresetNetwork() NetworkMode {
	switch t {
	case SandboxMac:
		return NetOpen
	case SandboxDocker, SandboxVM:
		return NetNoLocal
	}
	return NetUnset
}

func (sb Sandbox) Net() NetworkMode {
	if sb.Network != NetUnset || !sb.On() {
		return sb.Network
	}
	return sb.Type.PresetNetwork()
}

type NetException struct {
	Address string `json:"address"`
	Note    string `json:"note,omitempty"`
}

type SandboxPort struct {
	Port int    `json:"port"`
	Name string `json:"name,omitempty"`
	Keep bool   `json:"keep,omitempty"`
}

type DockerAccess string

const (
	DockerNone   DockerAccess = ""
	DockerSocket DockerAccess = "socket"
)

type ToolsScope string

const (
	ToolsSpace ToolsScope = ""
	ToolsAll   ToolsScope = "all"
	ToolsOff   ToolsScope = "off"
)

type SandboxImage struct {
	Dockerfile string       `json:"dockerfile,omitempty"`
	Context    string       `json:"context,omitempty"`
	Tag        string       `json:"tag,omitempty"`
	Args       []KeyValue   `json:"args,omitempty"`
	OwnClaude  bool         `json:"ownClaude,omitempty"`
	Fresh      []ImageFresh `json:"fresh,omitempty"`
	User       string       `json:"user,omitempty"`
}

type ImageFresh struct {
	Arg   string `json:"arg"`
	Run   string `json:"run"`
	Every string `json:"every,omitempty"`
}

type FreshCheck struct {
	Arg, Run string
	Value    string
	At       time.Time
	Problem  string
}

type KeyValue struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

type EnvVar struct {
	Name    string `json:"name"`
	Value   string `json:"value,omitempty"`
	FromMac bool   `json:"fromMac,omitempty"`
}

type SandboxMount struct {
	Source   string `json:"source"`
	Target   string `json:"target,omitempty"`
	ReadOnly bool   `json:"readOnly,omitempty"`
}

type Service struct {
	Name    string   `json:"name"`
	Command string   `json:"command"`
	Health  string   `json:"health,omitempty"`
	Secrets []string `json:"secrets,omitempty"`
}

type SecretGroup string

const (
	SecretProject SecretGroup = ""
	SecretSignIn  SecretGroup = "signin"
)

type SecretDelivery string

const (
	DeliverAgent    SecretDelivery = ""
	DeliverAll      SecretDelivery = "all"
	DeliverFile     SecretDelivery = "file"
	DeliverServices SecretDelivery = "services"
	DeliverTools    SecretDelivery = "tools"
)

func (s Secret) InSandbox() bool {
	return s.Delivery != DeliverServices && s.Delivery != DeliverTools
}

func (s Secret) LeftOut() bool { return s.InSandbox() && EnvClassOf(s.Name) == EnvBentoSets }

type SecretSourceKind string

const (
	SourceCommand  SecretSourceKind = "command"
	SourceEnv      SecretSourceKind = "env"
	SourceKeychain SecretSourceKind = "keychain"
	SourceFile     SecretSourceKind = "file"
)

func SecretItem(space, name string) string { return space + "." + name }

func SecretItemSpace(item string) (space string, ok bool) {
	i := strings.LastIndexByte(item, '.')
	if i <= 0 || !variableName(item[i+1:]) {
		return "", false
	}
	return item[:i], true
}

type SecretSource struct {
	Kind  SecretSourceKind `json:"kind"`
	Value string           `json:"value"`
}

type Secret struct {
	Name     string         `json:"name"`
	Group    SecretGroup    `json:"group,omitempty"`
	Sources  []SecretSource `json:"sources"`
	Delivery SecretDelivery `json:"delivery,omitempty"`
	Path     string         `json:"path,omitempty"`
	Required bool           `json:"required,omitempty"`
	Setup    string         `json:"setup,omitempty"`
}

type CacheStrategy string

const (
	CacheFresh   CacheStrategy = ""
	CacheGoMac   CacheStrategy = "gomac"
	CacheMacRead CacheStrategy = "mac-read"
	CacheCopy    CacheStrategy = "copy"
	CacheShared  CacheStrategy = "shared"
	CacheMac     CacheStrategy = "mac"
)

type CacheChoice struct {
	Name     string        `json:"name"`
	Path     string        `json:"path,omitempty"`
	Strategy CacheStrategy `json:"strategy,omitempty"`
	Volume   string        `json:"volume,omitempty"`
	Env      []KeyValue    `json:"env,omitempty"`
	Off      bool          `json:"off,omitempty"`
}

type SandboxLimits struct {
	MemoryMB  int     `json:"memoryMB,omitempty"`
	CPUs      float64 `json:"cpus,omitempty"`
	MemoryPct int     `json:"memoryPct,omitempty"`
	CPUsPct   int     `json:"cpusPct,omitempty"`
}

type SandboxVMSettings struct {
	CPUs         int `json:"cpus,omitempty"`
	MemoryGB     int `json:"memoryGB,omitempty"`
	DiskGB       int `json:"diskGB,omitempty"`
	StopAfterMin int `json:"stopAfterMin,omitempty"`
}

const VMCPUsMax = -1

func (v SandboxVMSettings) MarshalJSON() ([]byte, error) {
	type plain SandboxVMSettings
	if v.CPUs != VMCPUsMax {
		return json.Marshal(plain(v))
	}
	return json.Marshal(struct {
		CPUs string `json:"cpus"`
		plain
	}{CPUs: "max", plain: plain(SandboxVMSettings{MemoryGB: v.MemoryGB, DiskGB: v.DiskGB, StopAfterMin: v.StopAfterMin})})
}

func (v *SandboxVMSettings) UnmarshalJSON(b []byte) error {
	type plain SandboxVMSettings
	var raw struct {
		CPUs json.RawMessage `json:"cpus"`
		plain
	}
	if err := json.Unmarshal(b, &raw); err != nil {
		return err
	}
	*v = SandboxVMSettings(raw.plain)
	switch {
	case len(raw.CPUs) == 0 || string(raw.CPUs) == "null":
	case raw.CPUs[0] == '"':
		var s string
		if err := json.Unmarshal(raw.CPUs, &s); err != nil {
			return err
		}
		if s != "max" {
			return fmt.Errorf("a VM's cpus is a number or \"max\", not %q", s)
		}
		v.CPUs = VMCPUsMax
	default:
		if err := json.Unmarshal(raw.CPUs, &v.CPUs); err != nil {
			return err
		}
	}
	return nil
}

func (v SandboxVMSettings) CPUsOn(macCPUs int) int {
	n := v.CPUs
	if n == 0 || (n == VMCPUsMax && macCPUs <= 0) {
		n = DefaultVMCPUs
	}
	if macCPUs > 0 && (n == VMCPUsMax || n > macCPUs) {
		n = macCPUs
	}
	return max(n, 1)
}

const (
	DefaultVMCPUs         = 6
	DefaultVMMemoryGB     = 8
	DefaultVMDiskGB       = 60
	DefaultVMStopAfterMin = 30
)

func (v SandboxVMSettings) WithDefaults() SandboxVMSettings {
	if v.CPUs == 0 {
		v.CPUs = DefaultVMCPUs
	}
	if v.MemoryGB == 0 {
		v.MemoryGB = DefaultVMMemoryGB
	}
	if v.DiskGB == 0 {
		v.DiskGB = DefaultVMDiskGB
	}
	if v.StopAfterMin == 0 {
		v.StopAfterMin = DefaultVMStopAfterMin
	}
	return v
}

func (v SandboxVMSettings) check() error {
	switch {
	case (v.CPUs < 0 && v.CPUs != VMCPUsMax) || v.CPUs > 64:
		return ValidationError{"a VM has 1 to 64 CPUs, or max for this Mac's"}
	case v.MemoryGB < 0 || v.MemoryGB > 512:
		return ValidationError{"a VM has 1 to 512 GB of memory"}
	case v.DiskGB != 0 && (v.DiskGB < 20 || v.DiskGB > 4096):
		return ValidationError{"a VM's disk is 20 GB to 4 TB"}
	case v.StopAfterMin < 0 || v.StopAfterMin > 7*24*60:
		return ValidationError{"a VM stops within a week of its last tab"}
	}
	return nil
}

const EditsAndCommandsKey = "sandbox.edits-and-commands"

type EditsMode string

const (
	EditsAsk   EditsMode = ""
	EditsAllow EditsMode = "allow"
)

type Sandbox struct {
	Type           SandboxType           `json:"type,omitempty"`
	Preset         string                `json:"preset,omitempty"`
	Git            GitLevel              `json:"git,omitempty"`
	Worktrees      WorktreesMode         `json:"worktrees,omitempty"`
	Home           HomeMode              `json:"home,omitempty"`
	Skills         SkillsMode            `json:"skills,omitempty"`
	Caches         []CacheChoice         `json:"caches,omitempty"`
	Folders        []string              `json:"folders,omitempty"`
	Network        NetworkMode           `json:"network,omitempty"`
	Except         []NetException        `json:"except,omitempty"`
	Ports          []SandboxPort         `json:"ports,omitempty"`
	Secrets        []Secret              `json:"secrets,omitempty"`
	Docker         DockerAccess          `json:"docker,omitempty"`
	AllowSudo      bool                  `json:"allowSudo,omitempty"`
	Edits          EditsMode             `json:"edits,omitempty"`
	Tools          ToolsScope            `json:"tools,omitempty"`
	OtherSpaces    OtherSpaces           `json:"otherSpaces,omitzero"`
	Image          SandboxImage          `json:"image,omitzero"`
	Agent          string                `json:"agent,omitempty"`
	Env            []EnvVar              `json:"env,omitempty"`
	Mounts         []SandboxMount        `json:"mounts,omitempty"`
	Setup          []string              `json:"setup,omitempty"`
	Services       []Service             `json:"services,omitempty"`
	Limits         SandboxLimits         `json:"limits,omitzero"`
	VM             SandboxVMSettings     `json:"vm,omitzero"`
	Extras         []string              `json:"extras,omitempty"`
	Toolchains     map[string]string     `json:"toolchains,omitempty"`
	ToolUpdates    map[string]string     `json:"toolUpdates,omitempty"`
	Packages       []string              `json:"packages,omitempty"`
	Frozen         map[string]FrozenTool `json:"frozen,omitempty"`
	FrozenPackages *FrozenPackages       `json:"frozenPackages,omitempty"`
}

type FrozenPackages struct {
	Snapshot string                   `json:"snapshot"`
	Packages map[string]FrozenPackage `json:"packages"`
}

type FrozenPackage struct {
	Version string            `json:"version"`
	SHA256  map[string]string `json:"sha256"`
}

type FrozenTool struct {
	For     string                `json:"for"`
	Version string                `json:"version"`
	Backend string                `json:"backend,omitempty"`
	Files   map[string]FrozenFile `json:"files,omitempty"`
	Own     *OwnTool              `json:"own,omitempty"`
	Graph   *FrozenGraph          `json:"graph,omitempty"`
	GoMod   *FrozenGoMod          `json:"goMod,omitempty"`
}

type FrozenGoMod struct {
	Module string `json:"module"`
	Sum    string `json:"sum"`
	ModSum string `json:"modSum"`
	GoSum  string `json:"goSum,omitempty"`
	Go     string `json:"go,omitempty"`
}

type FrozenGraph struct {
	Digest   string       `json:"digest"`
	Manifest string       `json:"manifest"`
	Lock     string       `json:"lock"`
	Needs    []FrozenNeed `json:"needs,omitempty"`
	Script   string       `json:"script,omitempty"`
}

type FrozenNeed struct {
	Command string `json:"command"`
	Range   string `json:"range,omitempty"`
	For     string `json:"for,omitempty"`
}

type OwnTool struct {
	Source          string `json:"source"`
	Bin             string `json:"bin,omitempty"`
	BinPath         string `json:"binPath,omitempty"`
	Strip           int    `json:"strip,omitempty"`
	AlsoAt          string `json:"alsoAt,omitempty"`
	SignIn          string `json:"signIn,omitempty"`
	Header          string `json:"header,omitempty"`
	VersionList     string `json:"versionList,omitempty"`
	VersionRegex    string `json:"versionRegex,omitempty"`
	VersionJSONPath string `json:"versionJSONPath,omitempty"`
}

const SignInGitHub = "github"

type FrozenFile struct {
	URL      string `json:"url"`
	Checksum string `json:"checksum"`
}

const (
	ExtraGPU       = "gpu"
	ExtraWebKit    = "webkit"
	ExtraTerminals = "terminals"
)

func (sb Sandbox) On() bool { return sb.Type != SandboxNone }

func (sb Sandbox) AgentsWriteGitConfig() bool {
	return sb.Type.Containers() && sb.Git == GitCommit
}

type ConversationPlace uint8

const (
	ConversationsShared ConversationPlace = iota
	ConversationsCarried
	ConversationsApart
)

func (sb Sandbox) Conversations(kind AgentKind) ConversationPlace {
	f, _ := FactsOf(kind)
	switch {
	case !sb.On():
		return ConversationsShared
	case f.ConversationsOwnFolder:
		return ConversationsCarried
	case sb.Type == SandboxMac && sb.Home == HomeNone:
		return ConversationsCarried
	case sb.Type == SandboxMac || sb.Home == HomeLive || sb.Home == HomeShared:
		return ConversationsShared
	}
	return ConversationsApart
}

func (sb Sandbox) ConversationsKeptIn(kind AgentKind) string {
	f, _ := FactsOf(kind)
	return f.ConversationsKeptIn
}

func (sb Sandbox) ConversationsApartWhy() string {
	if sb.Type == SandboxVM {
		return "has a home of its own (home None), inside the Private VM, where your Mac can't read it"
	}
	return "has a home of its own (home None), a Docker volume your Mac can't read"
}

func (sb Sandbox) GPU() bool { return slices.Contains(sb.Extras, ExtraGPU) }

func (sb Sandbox) Secret(name string) (Secret, bool) {
	for _, s := range sb.Secrets {
		if s.Name == name {
			return s, true
		}
	}
	return Secret{}, false
}

type SandboxSource string

const (
	SandboxFromMac        SandboxSource = ""
	SandboxFromRepository SandboxSource = "repository"
)

type Recipe struct {
	Name    string  `json:"name"`
	Sandbox Sandbox `json:"sandbox"`
}

type GrantKind string

const (
	GrantSocket      GrantKind = "socket"
	GrantHostNetwork GrantKind = "host-network"
	GrantMount       GrantKind = "mount"
	GrantCommand     GrantKind = "command"
	GrantImage       GrantKind = "image"
	GrantCacheMac    GrantKind = "cache-mac"
	GrantToolsAll    GrantKind = "tools-all"
	GrantWorktrees   GrantKind = "worktrees"
	GrantSkills      GrantKind = "skills"
	GrantExtra       GrantKind = "extra"
)

type Grant struct {
	Kind    GrantKind `json:"kind"`
	SpaceID ID        `json:"spaceId"`
	Hash    string    `json:"hash"`
	At      time.Time `json:"at"`
}

func GrantHash(kind GrantKind, value string) string {
	sum := sha256.Sum256([]byte(string(kind) + "\x00" + value))
	return hex.EncodeToString(sum[:])
}

type SandboxSettings struct {
	DefaultType  SandboxType         `json:"defaultType,omitempty"`
	UsualNetwork NetworkMode         `json:"usualNetwork,omitempty"`
	Grants       []Grant             `json:"grants,omitempty"`
	SkillLinks   []SkillLinksSeen    `json:"skillLinks,omitempty"`
	Scripts      []ScriptConsent     `json:"scripts,omitempty"`
	Refused      []ScriptRefusal     `json:"refusedScripts,omitempty"`
	TrustedRepos []RepoTrust         `json:"trustedRepos,omitempty"`
	Records      []RepoRecord        `json:"records,omitempty"`
	RecordsSince time.Time           `json:"recordsSince,omitzero"`
	Once         []string            `json:"-"`
	Skip         []string            `json:"-"`
	Trusted      []ID                `json:"trusted,omitempty"`
	TrustedAt    []SpaceTrust        `json:"trustedAt,omitempty"`
	Untrusted    []ID                `json:"untrusted,omitempty"`
	InstallID    string              `json:"installId,omitempty"`
	Engine       string              `json:"engine,omitempty"`
	Measured     *SandboxMeasurement `json:"measured,omitempty"`
	Dismissed    map[string][]string `json:"dismissed,omitempty"`
	KeptServices []KeptService       `json:"keptServices,omitempty"`
}

type KeptService struct {
	SpaceID ID        `json:"spaceId"`
	Name    string    `json:"name"`
	Command string    `json:"command"`
	PID     int       `json:"pid"`
	Stamp   int64     `json:"stamp"`
	Began   time.Time `json:"began"`
	Log     string    `json:"log,omitempty"`
}

func (s SandboxSettings) DismissedIn(repo string) []string { return s.Dismissed[RepoKey(repo)] }

func (s SandboxSettings) Granted(kind GrantKind, spaceID ID, repo, value string) bool {
	if kind == GrantCommand {
		if _, ok := s.Allows(repo, ScriptSandbox, value); ok || slices.Contains(s.Once, strings.TrimSpace(value)) {
			return true
		}
	}
	h := GrantHash(kind, value)
	for _, g := range s.Grants {
		if g.Kind == kind && g.SpaceID == spaceID && g.Hash == h {
			return true
		}
	}
	return false
}

func (s SandboxSettings) GrantAt(kind GrantKind, spaceID ID, value string) (time.Time, bool) {
	hashes := []string{GrantHash(kind, value), GrantHash(kind, strings.TrimSpace(value))}
	for _, g := range s.Grants {
		if g.Kind == kind && g.SpaceID == spaceID && slices.Contains(hashes, g.Hash) {
			return g.At, true
		}
	}
	return time.Time{}, false
}

func (a *applier) revokeSandboxValue(c RevokeSandboxGrant) error {
	sp := a.s.space(c.SpaceID)
	if sp == nil {
		return NotFoundError{"space", c.SpaceID}
	}
	st := &a.s.Sandboxing
	_, granted := st.GrantAt(c.Kind, c.SpaceID, c.Value)
	hashes := []string{GrantHash(c.Kind, c.Value), GrantHash(c.Kind, strings.TrimSpace(c.Value))}
	st.Grants = slices.DeleteFunc(st.Grants, func(g Grant) bool {
		return g.Kind == c.Kind && g.SpaceID == c.SpaceID && slices.Contains(hashes, g.Hash)
	})
	allowed := false
	if c.Kind == GrantCommand {
		_, allowed = st.Allows(sp.Repo(), ScriptSandbox, c.Value)
		h := ScriptHash(ScriptSandbox, c.Value)
		st.Scripts = slices.DeleteFunc(st.Scripts, func(x ScriptConsent) bool { return x.Repo == sp.Repo() && x.Hash == h })
	}
	if granted || allowed {
		a.made(macChange(*sp, SandboxGrantKey(c.Kind), "Sandbox › allowed: "+string(c.Kind)+" "+strings.TrimSpace(c.Value), "allowed", ""))
	}
	a.emit(SandboxSettingsChanged{})
	return nil
}

func RepoKey(path string) string {
	if strings.TrimSpace(path) == "" {
		return ""
	}
	return filepath.Clean(path)
}

func (sp Space) Repo() string {
	if sp.RepoPath != "" {
		return RepoKey(sp.RepoPath)
	}
	return RepoKey(sp.Path)
}

type RepoTrust struct {
	Repo string    `json:"repo"`
	At   time.Time `json:"at"`
}

type SpaceTrust struct {
	SpaceID ID        `json:"spaceId"`
	At      time.Time `json:"at"`
}

func (s *State) SpaceRepo(id ID) string {
	if sp := s.space(id); sp != nil {
		return sp.Repo()
	}
	return ""
}

func (s *State) MoveTrustToRepos() {
	st := &s.Sandboxing
	for _, id := range st.Trusted {
		sp := s.space(id)
		if sp == nil || sp.Repo() == "" || slices.ContainsFunc(st.TrustedRepos, func(t RepoTrust) bool { return t.Repo == sp.Repo() }) {
			continue
		}
		t := RepoTrust{Repo: sp.Repo()}
		for _, at := range st.TrustedAt {
			if at.SpaceID == id {
				t.At = at.At
			}
		}
		st.TrustedRepos = append(st.TrustedRepos, t)
	}
	st.Trusted, st.TrustedAt, st.Untrusted = nil, nil, nil
}

type SandboxPhase string

const (
	PhaseNone       SandboxPhase = ""
	PhasePreparing  SandboxPhase = "preparing"
	PhaseBuilding   SandboxPhase = "building"
	PhaseNeedsGrant SandboxPhase = "needs-grant"
	PhaseBlocked    SandboxPhase = "blocked"
	PhaseRunning    SandboxPhase = "running"
)

type BlockedAttempt struct {
	Addr  string `json:"addr"`
	Asked string `json:"asked,omitempty"`
	Count int    `json:"count"`
}

type SandboxMeasurement struct {
	At         time.Time              `json:"at"`
	SpaceName  string                 `json:"spaceName"`
	Types      []SandboxType          `json:"types"`
	Summaries  []MeasureSummary       `json:"summaries"`
	Engine     string                 `json:"engine,omitempty"`
	Image      string                 `json:"image,omitempty"`
	LoadBefore float64                `json:"loadBefore"`
	LoadAfter  float64                `json:"loadAfter"`
	CPUs       int                    `json:"cpus"`
	Versions   map[SandboxType]string `json:"versions,omitempty"`
	Notes      []string               `json:"notes,omitempty"`
	SpaceID    ID                     `json:"spaceId,omitempty"`
	Key        string                 `json:"key,omitempty"`
	Auto       bool                   `json:"auto,omitempty"`
}

type MeasureSummary struct {
	Step     string      `json:"step"`
	Type     SandboxType `json:"type"`
	First    float64     `json:"first"`
	Median   float64     `json:"median"`
	Skipped  string      `json:"skipped,omitempty"`
	Failed   string      `json:"failed,omitempty"`
	Output   string      `json:"output,omitempty"`
	Check    float64     `json:"check,omitempty"`
	Programs int         `json:"programs,omitempty"`
	Spread   float64     `json:"spread,omitempty"`
}

func (s MeasureSummary) Ran() bool { return s.Skipped == "" && s.Failed == "" }

func (m SandboxMeasurement) Busy() bool {
	return m.CPUs > 0 && (m.LoadBefore > float64(m.CPUs) || m.LoadAfter > float64(m.CPUs))
}

func (m SandboxMeasurement) Of(step string, t SandboxType) (MeasureSummary, bool) {
	for _, x := range m.Summaries {
		if x.Step == step && x.Type == t {
			return x, true
		}
	}
	return MeasureSummary{}, false
}

type PaneSandbox struct {
	Type                    SandboxType
	Phase                   SandboxPhase
	EngineDown              string     `json:"-"`
	VMDiskFull, VMDiskEarly bool       `json:"-"`
	VMRestart               *VMRestart `json:"-"`
	DiskFull                bool       `json:"-"`
	VMWithout               []string   `json:"-"`
	Progress                string
	Log                     string
	Problem                 string
	ServerOlder             string     `json:"-"`
	Unattached              bool       `json:"-"`
	Env                     AgentEnv   `json:"-"`
	Stop                    *StartStop `json:"-"`
	Row                     string     `json:"-"`
	Pending                 []GrantItem
	Steps                   []StartStep
	Began                   time.Time
	Facts                   []string
	Amber                   []string
	Image                   string
	MemoryMB                int
	ClaudeVersion           string
	Started                 time.Time
	Missing                 []string
	Unsandboxed             bool
	SkipsPermissions        bool
	NotFound                []string
	Blocked                 []BlockedAttempt
	Key                     string
}

type GrantItem struct {
	Kind          GrantKind
	Value         string
	Line          string
	Where, Bounds string
}

type StepState string

const (
	StepTodo        StepState = ""
	StepNow         StepState = "now"
	StepDone        StepState = "done"
	StepFailed      StepState = "failed"
	StepNotHere     StepState = "not here"
	StepWaitsForYou StepState = "waits for you"
)

type StartStep struct {
	Name              string
	State             StepState
	Began             time.Time
	Took              time.Duration
	Typical, Forecast time.Duration
	Detail            string
	Done, Total       int
	Output            string
	Sent, Size        int64
	Waits             []StepWait
	SignIn            bool
}

type StepWait struct {
	What          string
	Since         time.Time
	Ended         time.Time
	Typical       time.Duration
	Slow          string
	Done, Total   int64
	Unit          WaitUnit
	Down, NextTry time.Time
	Machine       string
	Who           string
	Forecast      time.Duration
	Rare          bool
	LastTook      time.Duration
	Rate          float64
	Moved         time.Time
}

type WaitUnit string

const (
	WaitBytes   WaitUnit = "bytes"
	WaitFiles   WaitUnit = "files"
	WaitItems   WaitUnit = "items"
	WaitFolders WaitUnit = "folders"
)

const WaitShownAfter = 3 * time.Second

const waitKeptFor = time.Second

func ShownWaits(waits []StepWait, now time.Time) []StepWait {
	var out []StepWait
	for _, w := range waits {
		if w.Ended.IsZero() {
			if now.Sub(w.Since) >= WaitShownAfter {
				out = append(out, w)
			}
			continue
		}
		if w.Ended.Sub(w.Since) >= WaitShownAfter && now.Before(w.Ended.Add(waitKeptFor)) {
			out = append(out, w)
		}
	}
	slices.SortStableFunc(out, func(x, y StepWait) int { return x.Since.Compare(y.Since) })
	return out
}

func WaitSaid(w StepWait, now time.Time) string {
	if w.Since.IsZero() || w.What == "" {
		return ""
	}
	shown := ShownWaits([]StepWait{w}, now)
	if len(shown) == 0 {
		return ""
	}
	what, clock := WaitWords(shown[0], now)
	return what + " · " + clock
}

func waitClock(d time.Duration) string {
	d = max(d, 0).Truncate(time.Second)
	return fmt.Sprintf("%d:%02d", int(d.Minutes()), int(d.Seconds())%60)
}

func waitCount(w StepWait) string {
	switch w.Unit {
	case WaitBytes:
		if w.Total > 0 {
			m, t := float64(w.Done)/(1<<20), float64(w.Total)/(1<<20)
			if t < 10 {
				return fmt.Sprintf("%.1f of %.1f MB", m, t)
			}
			return fmt.Sprintf("%d of %d MB", int64(m+0.5), int64(t+0.5))
		}
		m := float64(w.Done) / (1 << 20)
		if m < 10 {
			return fmt.Sprintf("%.1f MB", m)
		}
		return fmt.Sprintf("%d MB", int64(m+0.5))
	case WaitFiles:
		if w.Total > 0 {
			return thousands(int(w.Done)) + " of " + thousands(int(w.Total)) + " files"
		}
		return thousands(int(w.Done)) + " files"
	case WaitFolders:
		if w.Total > 0 {
			return thousands(int(w.Done)) + " of " + thousands(int(w.Total)) + " folders"
		}
		return thousands(int(w.Done)) + " folders"
	case WaitItems:
		if w.Total > 0 {
			return thousands(int(w.Done)) + " of " + thousands(int(w.Total))
		}
		return thousands(int(w.Done))
	}
	return ""
}

func typicalWords(d time.Duration) string {
	if d < time.Minute {
		return fmt.Sprintf("%.1f s", d.Seconds())
	}
	d = d.Round(time.Second)
	return fmt.Sprintf("%d:%02d", int(d.Minutes()), int(d.Seconds())%60)
}

type SetSpaceSandbox struct {
	SpaceID  ID
	Sandbox  Sandbox
	FromFile bool
	Project  bool
	back     bool
}

type LoosenSpaceNetwork struct {
	SpaceID ID
	Allow   string
	Note    string
}

type UndoLoosenNetwork struct {
	SpaceID ID
	Allow   string
	Was     NetworkMode
	Note    string
}

const (
	NetworkNoticeKind = "sandbox-network"
	NetworkUndoFor    = 10 * time.Second
)

const TabExceptionNote = "allowed from the tab"

const MCPOnItsOwnNote = "for MCP servers on their own"

type SetSandboxDefaults struct {
	DefaultType  SandboxType
	UsualNetwork NetworkMode
	Engine       string
}

type ForgetSandboxSource struct{ SpaceID ID }

type GrantSandbox struct {
	Kind    GrantKind
	SpaceID ID
	Value   string
	At      time.Time
}

type SkillLink struct {
	Path string `json:"path"`
	To   string `json:"to"`
	ID   string `json:"id,omitempty"`
}

func (l SkillLink) Same(o SkillLink) bool { return l.Path == o.Path && l.To == o.To }

func listed(list []SkillLink, l SkillLink) (SkillLink, bool) {
	for _, e := range list {
		if e.Same(l) {
			return e, true
		}
	}
	return SkillLink{}, false
}

type SkillLinksSeen struct {
	SpaceID ID          `json:"spaceId"`
	At      time.Time   `json:"at"`
	Links   []SkillLink `json:"links,omitempty"`
}

type TakeSkillLinks struct {
	SpaceID ID
	At      time.Time
	Links   []SkillLink
}

func (s SandboxSettings) SkillLinksOf(spaceID ID) ([]SkillLink, bool) {
	for _, r := range s.SkillLinks {
		if r.SpaceID == spaceID {
			if r.fromAStart() {
				return nil, false
			}
			return r.Links, true
		}
	}
	return nil, false
}

func (s SandboxSettings) SkillLinksFromAStart(spaceID ID) bool {
	for _, r := range s.SkillLinks {
		if r.SpaceID == spaceID {
			return r.fromAStart()
		}
	}
	return false
}

func (r SkillLinksSeen) fromAStart() bool {
	return slices.ContainsFunc(r.Links, func(l SkillLink) bool { return l.ID == "" })
}

func (s SandboxSettings) SkillLinksKept(spaceID ID, links []SkillLink) (kept []SkillLink, chosen bool) {
	own, ok := s.SkillLinksOf(spaceID)
	if !ok {
		return nil, false
	}
	for _, l := range links {
		if e, ok := listed(own, l); ok {
			kept = append(kept, e)
		}
	}
	return kept, true
}

func (st *SandboxSettings) forgetSkillLinks(spaceID ID) {
	st.SkillLinks = slices.DeleteFunc(slices.Clone(st.SkillLinks), func(r SkillLinksSeen) bool { return r.SpaceID == spaceID })
}

type RevokeSandboxGrant struct {
	Kind    GrantKind
	SpaceID ID
	Value   string
}

type SetPaneSandbox struct {
	PaneID  ID
	Sandbox PaneSandbox
}

type StartUnsandboxedOnce struct{ PaneID ID }

type CancelSandboxStart struct{ PaneID ID }

type SaveSandboxMeasurement struct{ Measurement SandboxMeasurement }

type SetKeptServices struct{ Services []KeptService }

type RestartSandboxService struct {
	SpaceID ID
	Name    string
}

type SpaceSandboxChanged struct {
	SpaceID           ID
	FromFile, Project bool
	Was               Sandbox
	Back              bool
	AllowInFile       bool
}

type SandboxSettingsChanged struct{}

type PaneSandboxChanged struct{ PaneID ID }

type DismissRepoFinding struct {
	Repo string
	Key  string
	Back bool
}

type UnsandboxedStartRequested struct{ PaneID ID }

type SandboxStartCancelled struct{ PaneID ID }

type SandboxServiceRestartRequested struct {
	SpaceID ID
	Name    string
}

func (SetSpaceSandbox) isCommand()        {}
func (LoosenSpaceNetwork) isCommand()     {}
func (UndoLoosenNetwork) isCommand()      {}
func (SetSandboxDefaults) isCommand()     {}
func (ForgetSandboxSource) isCommand()    {}
func (GrantSandbox) isCommand()           {}
func (RevokeSandboxGrant) isCommand()     {}
func (TakeSkillLinks) isCommand()         {}
func (SetPaneSandbox) isCommand()         {}
func (StartUnsandboxedOnce) isCommand()   {}
func (CancelSandboxStart) isCommand()     {}
func (RestartSandboxService) isCommand()  {}
func (SaveSandboxMeasurement) isCommand() {}
func (SetKeptServices) isCommand()        {}
func (DismissRepoFinding) isCommand()     {}

func (SpaceSandboxChanged) isEvent()            {}
func (SandboxSettingsChanged) isEvent()         {}
func (PaneSandboxChanged) isEvent()             {}
func (UnsandboxedStartRequested) isEvent()      {}
func (SandboxStartCancelled) isEvent()          {}
func (SandboxServiceRestartRequested) isEvent() {}

func validSandboxType(t SandboxType) bool { return slices.Contains(SandboxTypes, t) }

func (sb Sandbox) AllowEndsIn(next SandboxType) bool {
	return sb.Edits == EditsAllow && sb.Type != next
}

func (a *applier) applySandbox(cmd Command) error {
	switch c := cmd.(type) {
	case SetSpaceSandbox:
		sp := a.s.space(c.SpaceID)
		if sp == nil {
			return NotFoundError{"space", c.SpaceID}
		}
		if err := checkSandbox(c.Sandbox); err != nil {
			return err
		}
		was := sp.Sandbox
		sp.Sandbox = c.Sandbox
		inFile := sp.AllowGiven != nil && sp.AllowGiven.Ended && c.Sandbox.Edits == EditsAllow
		if !c.FromFile {
			sp.allowSet(was)
		}
		if !sp.Sandbox.AgentsWriteGitConfig() {
			sp.StartHooks = nil
		}
		a.emit(SpaceSandboxChanged{SpaceID: sp.ID, FromFile: c.FromFile, Project: c.Project, Was: was, Back: c.back, AllowInFile: inFile})
		return nil
	case LoosenSpaceNetwork:
		sp := a.s.space(c.SpaceID)
		if sp == nil {
			return NotFoundError{"space", c.SpaceID}
		}
		was := sp.Sandbox
		next, title := was, ""
		note := cmp.Or(c.Note, TabExceptionNote)
		undo := UndoLoosenNetwork{SpaceID: sp.ID, Allow: c.Allow, Note: c.Note}
		switch {
		case c.Allow == "" && was.Network == NetOpen,
			c.Allow != "" && slices.ContainsFunc(was.Except, func(e NetException) bool { return e.Address == c.Allow }):
			return nil
		case c.Allow == "":
			next.Network, undo.Was = NetOpen, was.Network
			title = sp.Name + "'s network is now Internet and your Mac's ports"
		default:
			next.Except = append(slices.Clone(was.Except), NetException{Address: c.Allow, Note: note})
			title = sp.Name + "'s network now lets " + c.Allow + " through"
		}
		if err := checkSandbox(next); err != nil {
			return err
		}
		sp.Sandbox = next
		a.emit(SpaceSandboxChanged{SpaceID: sp.ID, Was: was})
		a.s.Notices = append(a.s.Notices, Notice{
			ID: a.s.newID("notice"), Kind: NetworkNoticeKind, SpaceID: sp.ID, Info: true,
			Title: title, Body: "Every agent tab of the space, from its next start.",
			Until:   a.now.Add(NetworkUndoFor),
			Actions: []NoticeAction{{Label: "Undo", Cmd: undo}},
		})
		a.emit(NoticesChanged{})
		return nil
	case UndoLoosenNetwork:
		sp := a.s.space(c.SpaceID)
		if sp == nil {
			return NotFoundError{"space", c.SpaceID}
		}
		was := sp.Sandbox
		next := was
		switch {
		case c.Allow != "":
			next.Except = slices.DeleteFunc(slices.Clone(was.Except), func(e NetException) bool {
				return e.Address == c.Allow && e.Note == cmp.Or(c.Note, TabExceptionNote)
			})
			if len(next.Except) == len(was.Except) {
				return nil
			}
			if len(next.Except) == 0 {
				next.Except = nil
			}
		case was.Network == NetOpen && c.Was != NetOpen:
			next.Network = c.Was
		default:
			return nil
		}
		sp.Sandbox = next
		a.emit(SpaceSandboxChanged{SpaceID: sp.ID, Was: was})
		return nil
	case DismissRepoFinding:
		repo := RepoKey(c.Repo)
		if repo == "" || c.Key == "" {
			return ValidationError{"which finding of which repository"}
		}
		st := &a.s.Sandboxing
		was := st.Dismissed[repo]
		next := slices.DeleteFunc(slices.Clone(was), func(k string) bool { return k == c.Key })
		if !c.Back {
			id, _, _ := strings.Cut(c.Key, "@")
			next = slices.DeleteFunc(next, func(k string) bool { return strings.HasPrefix(k, id+"@") })
			next = append(next, c.Key)
		}
		if slices.Equal(was, next) {
			return nil
		}
		if st.Dismissed == nil {
			st.Dismissed = map[string][]string{}
		}
		st.Dismissed[repo] = next
		if len(next) == 0 {
			delete(st.Dismissed, repo)
		}
		a.emit(SandboxSettingsChanged{})
		return nil
	case SetSandboxDefaults:
		if !validSandboxType(c.DefaultType) {
			return ValidationError{"unknown sandbox type " + string(c.DefaultType)}
		}
		st := &a.s.Sandboxing
		st.DefaultType, st.UsualNetwork, st.Engine = c.DefaultType, c.UsualNetwork, c.Engine
		a.emit(SandboxSettingsChanged{})
		return nil
	case ForgetSandboxSource:
		sp := a.s.space(c.SpaceID)
		if sp == nil {
			return NotFoundError{"space", c.SpaceID}
		}
		sp.SandboxFrom, sp.SandboxRepo, sp.SandboxRepoHash, sp.SandboxKept = SandboxFromMac, nil, "", ""
		sp.SandboxFiled = true
		return nil
	case GrantSandbox:
		sp := a.s.space(c.SpaceID)
		if sp == nil {
			return NotFoundError{"space", c.SpaceID}
		}
		st := &a.s.Sandboxing
		if st.Granted(c.Kind, c.SpaceID, sp.Repo(), c.Value) {
			return nil
		}
		st.Grants = append(st.Grants, Grant{Kind: c.Kind, SpaceID: c.SpaceID, Hash: GrantHash(c.Kind, c.Value), At: c.At})
		a.made(macChange(*sp, SandboxGrantKey(c.Kind), "Sandbox › allowed: "+string(c.Kind)+" "+c.Value, "", "allowed"))
		a.emit(SandboxSettingsChanged{})
		return nil
	case TakeSkillLinks:
		st := &a.s.Sandboxing
		if a.s.space(c.SpaceID) == nil {
			return NotFoundError{"space", c.SpaceID}
		}
		st.SkillLinks = append(slices.DeleteFunc(slices.Clone(st.SkillLinks), func(r SkillLinksSeen) bool { return r.SpaceID == c.SpaceID }), SkillLinksSeen{SpaceID: c.SpaceID, At: c.At, Links: slices.Clone(c.Links)})
		a.emit(SandboxSettingsChanged{})
		return nil
	case RevokeSandboxGrant:
		st := &a.s.Sandboxing
		if c.Kind == GrantSkills {
			st.forgetSkillLinks(c.SpaceID)
		}
		if c.Value != "" {
			return a.revokeSandboxValue(c)
		}
		if sp := a.s.space(c.SpaceID); sp != nil && slices.ContainsFunc(st.Grants, func(g Grant) bool { return g.Kind == c.Kind && g.SpaceID == c.SpaceID }) {
			a.made(macChange(*sp, SandboxGrantKey(c.Kind), "Sandbox › allowed: "+string(c.Kind), "allowed", ""))
		}
		st.Grants = slices.DeleteFunc(st.Grants, func(g Grant) bool { return g.Kind == c.Kind && g.SpaceID == c.SpaceID })
		a.emit(SandboxSettingsChanged{})
		return nil
	case SetPaneSandbox:
		p := a.s.pane(c.PaneID)
		if p == nil {
			return NotFoundError{"pane", c.PaneID}
		}
		prev := p.Sandbox
		p.Sandbox = c.Sandbox
		var goesOn Event
		if c.Sandbox.Phase == PhaseNeedsGrant && (prev.Phase != PhaseNeedsGrant || !prev.Began.Equal(c.Sandbox.Began)) {
			goesOn = a.arriveAtApprovals(p)
		}
		a.emit(PaneSandboxChanged{c.PaneID})
		a.keepWhileWaiting(c.PaneID)
		if goesOn != nil {
			a.emit(goesOn)
		}
		return nil
	case StartUnsandboxedOnce:
		p := a.s.pane(c.PaneID)
		if p == nil {
			return NotFoundError{"pane", c.PaneID}
		}
		if p.Kind != PaneAgent {
			return ValidationError{"only an agent tab starts without its sandbox"}
		}
		if why, kind := a.s.entryRefused(c.PaneID, a.now, ""); why != "" && kind != refusesWaits {
			return a.s.refusedWith(c.PaneID, a.now, "", why)
		}
		a.emit(UnsandboxedStartRequested{c.PaneID})
		return nil
	case CancelSandboxStart:
		p := a.s.pane(c.PaneID)
		if p == nil {
			return NotFoundError{"pane", c.PaneID}
		}
		switch p.Sandbox.Phase {
		case PhasePreparing, PhaseBuilding, PhaseNeedsGrant:
		default:
			return ValidationError{"no sandbox is starting in this pane"}
		}
		p.Sandbox.Phase, p.Sandbox.Problem, p.Sandbox.Pending = PhaseBlocked, StartCancelledWords, nil
		if ag := a.s.agentByPane(c.PaneID); ag != nil && ag.WakeDraft.Send {
			ag.WakeDraft.Send = false
		}
		a.emit(PaneSandboxChanged{c.PaneID})
		a.emit(SandboxStartCancelled{c.PaneID})
		return nil
	case SaveSandboxMeasurement:
		m := c.Measurement
		a.s.Sandboxing.Measured = &m
		a.emit(SandboxSettingsChanged{})
		return nil
	case SetKeptServices:
		a.s.Sandboxing.KeptServices = slices.Clone(c.Services)
		a.emit(SandboxSettingsChanged{})
		return nil
	case RestartSandboxedPanes:
		if a.s.space(c.SpaceID) == nil {
			return NotFoundError{"space", c.SpaceID}
		}
		a.emit(SandboxedPanesRestartRequested{c.SpaceID})
		return nil
	case RestartSandboxService:
		sp := a.s.space(c.SpaceID)
		if sp == nil {
			return NotFoundError{"space", c.SpaceID}
		}
		for _, svc := range sp.Sandbox.Services {
			if svc.Name == c.Name {
				a.emit(SandboxServiceRestartRequested{SpaceID: c.SpaceID, Name: c.Name})
				return nil
			}
		}
		return NotFoundError{"service", ID(c.Name)}
	}
	return ErrUnknownCommand
}

func CheckSandbox(sb Sandbox) error { return checkSandbox(sb) }

func checkSandbox(sb Sandbox) error {
	if !validSandboxType(sb.Type) {
		return ValidationError{"unknown sandbox type " + string(sb.Type)}
	}
	switch sb.Git {
	case GitReadOnly, GitHidden, GitCommit:
	default:
		return ValidationError{"unknown git level " + string(sb.Git)}
	}
	switch sb.Worktrees {
	case WorktreesHidden, WorktreesRead, WorktreesWrite:
	default:
		return ValidationError{"unknown setting for other worktrees " + string(sb.Worktrees)}
	}
	switch sb.Home {
	case HomeLive, HomeShared, HomeNone:
	default:
		return ValidationError{"unknown home config " + string(sb.Home)}
	}
	switch sb.Skills {
	case SkillsRead, SkillsOff, SkillsWrite:
	default:
		return ValidationError{"unknown setting for skills from your home folder " + string(sb.Skills)}
	}
	if _, ok := sb.Network.Parts(); !ok && sb.Network != NetUnset {
		return ValidationError{"unknown network " + string(sb.Network)}
	}
	seen := map[string]bool{}
	for _, s := range sb.Secrets {
		if !validEnvName(s.Name) {
			return ValidationError{fmt.Sprintf("secret %q is not a variable name", s.Name)}
		}
		if seen[s.Name] {
			return ValidationError{"secret " + s.Name + " is listed twice"}
		}
		seen[s.Name] = true
		if s.Delivery == DeliverFile && !strings.HasPrefix(s.Path, "/") {
			return ValidationError{"secret " + s.Name + " needs an absolute path for its file"}
		}
	}
	for _, p := range sb.Ports {
		if p.Port <= 0 || p.Port > 65535 {
			return ValidationError{fmt.Sprintf("port %d is out of range", p.Port)}
		}
	}
	return sb.VM.check()
}

func validEnvName(s string) bool {
	if s == "" {
		return false
	}
	for i, r := range s {
		switch {
		case r == '_', r >= 'A' && r <= 'Z', r >= 'a' && r <= 'z':
		case r >= '0' && r <= '9' && i > 0:
		default:
			return false
		}
	}
	return true
}

func (m SandboxMount) Paths(macHome, home string) (source, target string) {
	source = underHome(m.Source, macHome)
	switch {
	case m.Target != "":
		target = underHome(m.Target, home)
	case fromHome(m.Source):
		target = underHome(m.Source, home)
	default:
		target = source
	}
	return source, target
}

func (m SandboxMount) Problem() string {
	if !strings.HasPrefix(m.Source, "/") && !fromHome(m.Source) {
		return m.Source + ": write a folder of the Mac from / or ~ (~/data, /Volumes/nas)"
	}
	if m.Target != "" && !strings.HasPrefix(m.Target, "/") && !fromHome(m.Target) {
		return m.Target + ": write where it shows inside from / or ~ (/data, ~/data)"
	}
	return ""
}

func fromHome(p string) bool { return p == "~" || strings.HasPrefix(p, "~/") }

func underHome(p, home string) string {
	if !fromHome(p) {
		return p
	}
	return home + strings.TrimPrefix(p, "~")
}

func (sb Sandbox) NoNetworkOnRemEnv() bool {
	p, ok := sb.NetParts()
	return ok && !p.Open()
}

func (sb Sandbox) NetNeedsParts() bool {
	p, ok := sb.NetParts()
	if !ok || p.Open() {
		return false
	}
	m := p.Mode()
	return m != NetNoLocal && m != NetListed
}
