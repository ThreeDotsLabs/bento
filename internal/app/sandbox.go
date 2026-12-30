package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"maps"
	"net/netip"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/said"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/caches"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/catalog"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/claudebin"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/codexbin"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/detect"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/inspect"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/measure"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/opencodebin"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/secrets"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/tools"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/vm"
	"github.com/ThreeDotsLabs/bento/internal/spacesettings"
	"github.com/ThreeDotsLabs/bento/internal/term"
)

type SandboxConfig struct {
	Detect          func(ctx context.Context) detect.Detection
	Sources         secrets.Sources
	Engine          sandbox.Engine
	EngineInfo      detect.Engine
	DiskOf          func(dir string) (free, total int64, ok bool)
	MacEngine       sandbox.Engine
	Terminal        func(SandboxTerminal) term.Options
	ClaudeVersion   string
	Claude          claudebin.Store
	CodexVersion    string
	Codex           codexbin.Store
	OpencodeVersion string
	Opencode        opencodebin.Store
	NoFirewall      bool
	MacAddresses    func() []netip.Addr
	ProbeWait       time.Duration
	HelperDir       string
	CacheDir        string
	ClaudeHome      string
	Pasteboard      Pasteboard
	MeasurePrepare  func(ctx context.Context, cache string) (work, gomod string, err error)
	MeasureStep     func(ctx context.Context, a measure.Args) measure.Result
	SharedConfig    string
	VM              vm.Runner
	VMHome          string
	Identity        func() (name, email string)
	AutoMeasure     bool
	Load            func() float64
	OnPower         func() bool
	CPUs            int
	Tools           tools.Source
	MacInstall      func(ctx context.Context, store string, lock tools.Lock, names []string) error
	ToolsLock       string
	Catalog         func(ctx context.Context) (catalog.Catalog, error)
	Page            func(ctx context.Context, url string) ([]byte, error)
	Freezer         ToolFreezer
	RegistryFind    func(name string) sandbox.RegistryFind
}

type Pasteboard interface {
	Images() [][]byte
	Files() []string
	SetText(text string)
	Converts(ext string) bool
	Picture(path string) (b []byte, ext string, err error)
	PDFPageCount(path string) (int, error)
	PDFPages(path string, max int) ([][]byte, error)
}

func (a *App) sandboxCache() string {
	if a.Sandbox.CacheDir != "" {
		return a.Sandbox.CacheDir
	}
	return cacheDir(a.Files)
}

type sandboxRuntime struct {
	swept chan struct{}

	plantedAt   time.Time
	plantedBusy bool

	detection   detect.Detection
	detected    bool
	detecting   bool
	gpu         map[core.SandboxType]sandbox.GPUReport
	netFilter   map[string]sandbox.NetFilterReport
	netChecking map[string]bool

	resolver     *secrets.Resolver
	resolverOnce sync.Once

	gen        map[core.ID]int
	containers map[core.ID]sandboxContainer
	stopped    struct {
		mu sync.Mutex
		at map[core.ID]time.Time
	}
	fixing     map[core.ID]bool
	wentFor    map[core.ID]string
	fallback   map[core.ID]bool
	answers    map[core.ID]paneScripts
	read       map[core.ID]time.Time
	diskOK     map[core.ID]bool
	vmAnswer   map[core.ID]vmAnswer
	full       map[core.ID]fullDisk
	starting   map[core.ID]bool
	cancels    map[core.ID]context.CancelFunc
	tasks      map[core.ID]*sandboxStart
	once       map[core.ID]bool
	stops      map[string]*sync.WaitGroup
	vm         vmRuntime
	sharedMu   sync.Mutex
	seeding    map[core.ID]chan struct{}
	plans      map[core.ID]sandbox.Plan
	disk       diskRuntime
	exceptions map[string]*exceptionStatus
	verify     map[core.ID]VerifyState
	verifyRuns map[core.ID]macVerifyRun
	verifyGen  int
	measure    measureRuntime
	caches     map[core.ID]sandbox.CacheState

	flight flight
	fresh  map[string]freshAnswer

	mu       sync.Mutex
	clients  map[string]sandbox.Engine
	who      map[string]sandbox.Whoami
	whoKept  []imageUserKept
	whoRead  bool
	whoWrite sync.Mutex
	prepared map[string]bool
	tools    toolsRuntime
	cat      toolsCatalog
	images   imageRuns
	svcMu    sync.Mutex
	svcStart sync.Mutex
	services map[string]*serviceProc
}

func (a *App) sandboxDetect() func(ctx context.Context) detect.Detection {
	if a.Sandbox.Detect != nil {
		return a.Sandbox.Detect
	}
	return func(ctx context.Context) detect.Detection { return detect.Detect(ctx, detect.Options{Files: a.Files}) }
}

func (a *App) sandboxEngines() func(ctx context.Context) []detect.Engine {
	if a.Sandbox.Detect != nil {
		return func(ctx context.Context) []detect.Engine { return a.Sandbox.Detect(ctx).Engines }
	}
	return func(ctx context.Context) []detect.Engine { return detect.Engines(ctx, detect.Options{Files: a.Files}) }
}

func (a *App) sandboxEnginesPatiently() func(ctx context.Context) []detect.Engine {
	if a.Sandbox.Detect != nil {
		return a.sandboxEngines()
	}
	return func(ctx context.Context) []detect.Engine {
		return detect.Engines(ctx, detect.Options{Files: a.Files, Timeout: detect.Patient})
	}
}

func (a *App) SandboxDetection() (detect.Detection, bool) {
	if !a.sbx.detected && !a.sbx.detecting {
		a.RefreshSandboxDetection()
	}
	return a.sbx.detection, a.sbx.detected
}

func (a *App) RefreshSandboxDetection() {
	if a.sbx.detecting {
		return
	}
	a.sbx.detecting = true
	find, patiently := a.sandboxDetect(), a.sandboxEnginesPatiently()
	before := a.sbx.detection.Engines
	a.background(func() {
		d := find(context.Background())
		d.Engines = detect.KeepHeard(d.Engines, before)
		if d.Unheard() {
			first := d
			a.post(func() { a.sbx.detection, a.sbx.detected = first, true })
			d.Engines = patiently(context.Background())
		}
		a.post(func() {
			a.sbx.detection, a.sbx.detected, a.sbx.detecting = d, true, false
		})
	})
}

func (a *App) tickSandboxRuns(now time.Time) {
	if !a.sbx.detected && !a.State.SuggestionWaits(core.SuggestSandbox) && !(a.ConciergeShown && a.State.SuggestionListed(core.SuggestSandbox)) {
		return
	}
	d, ok := a.SandboxDetection()
	if !ok {
		return
	}
	to := core.SandboxRunsNowhere
	if d.Mac.Available || len(d.Engines) > 0 || d.Lima.Installed {
		to = core.SandboxRunsHere
	}
	if to != a.State.SandboxRuns {
		a.apply(now, core.SetSandboxRuns{To: to})
	}
}

func (a *App) SandboxPlanText(spaceID, worktreeID core.ID) string {
	sp, ok := a.State.Space(spaceID)
	if !ok || !sp.Sandbox.On() {
		return ""
	}
	var wt core.Worktree
	for _, w := range sp.Worktrees {
		if w.ID == worktreeID {
			wt = w
		}
	}
	if wt.ID == "" && len(sp.Worktrees) > 0 {
		wt = sp.Worktrees[0]
	}
	return a.planText(sp, wt)
}

func (a *App) resolver() *secrets.Resolver {
	a.sbx.resolverOnce.Do(func() {
		home, _ := a.Files.UserHomeDir()
		a.sbx.resolver = &secrets.Resolver{Sources: a.macCommands(), Home: home, Writes: a.agentWrites, Real: a.Files.EvalSymlinks}
	})
	return a.sbx.resolver
}

func (a *App) macCommands() secrets.Sources {
	if a.Sandbox.Sources != nil {
		return a.Sandbox.Sources
	}
	return macSources{shell: a.Shell, progs: a.programs(), fsys: a.Files, store: a.secrets()}
}

func (a *App) SecretStatus(spaceID core.ID, name string) sandbox.SecretStatus {
	return a.resolver().Status(spaceID, name)
}

func (a *App) TestSecret(spaceID core.ID, s core.Secret, approved map[string]bool) {
	sp, ok := a.State.Space(spaceID)
	if !ok {
		return
	}
	r := a.resolver()
	r.Testing(spaceID, s.Name)
	dir := expandPath(a.Files, sp.Path)
	read := a.sheetSecretRead(sp)
	a.background(func() {
		r.Resolve(context.Background(), spaceID, dir, s, secrets.May{Run: func(c string) bool { return approved[c] }, Read: read}, true)
		a.post(func() {})
	})
}

func (a *App) SandboxCaches(spaceID core.ID) ([]caches.Found, []caches.Folder) {
	sp, ok := a.State.Space(spaceID)
	if !ok {
		return nil, nil
	}
	return caches.Detect(a.Files, expandPath(a.Files, sp.Path))
}

type macSources struct {
	shell string
	progs Programs
	fsys  files.FS
	store secretStore
}

const secretsService = "bento secrets"

func (m macSources) login() string {
	if m.shell != "" {
		return m.shell
	}
	if s := m.fsys.Getenv("SHELL"); s != "" {
		return s
	}
	return "/bin/sh"
}

func (m macSources) Command(ctx context.Context, dir, command string) (string, error) {
	cmd := m.progs.Command(ctx, m.login(), "-lc", command)
	cmd.Dir = dir
	cmd.WaitDelay = 2 * time.Second
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return "", &commandFailed{err: err, stderr: stderr.String()}
	}
	return stdout.String(), nil
}

type commandFailed struct {
	err     error
	stderr  string
	program string
}

func (e *commandFailed) Error() string { return said.WhyOr(e.stderr, e.err) }

func (e *commandFailed) Unwrap() error { return e.err }

func (e *commandFailed) KeptOutput() string { return e.stderr }

func (e *commandFailed) Program() string { return e.program }

func (m macSources) Env(ctx context.Context, name string) (string, error) {
	if !varName(name) {
		return "", fmt.Errorf("%q isn't a variable's name: letters, digits and _, not starting with a digit", name)
	}
	if v := m.fsys.Getenv(name); v != "" {
		return v, nil
	}
	cmd := m.progs.Command(ctx, m.login(), "-lc", "exec /usr/bin/env -0")
	cmd.Dir = m.fsys.TempDir()
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return "", &commandFailed{err: err, stderr: stderr.String(), program: filepath.Base(m.login())}
	}
	for kv := range bytes.SplitSeq(out, []byte{0}) {
		if v, ok := bytes.CutPrefix(kv, []byte(name+"=")); ok {
			return string(v), nil
		}
	}
	return "", nil
}

func varName(s string) bool {
	for i, r := range s {
		if r != '_' && !(r >= 'A' && r <= 'Z') && !(r >= 'a' && r <= 'z') && !(i > 0 && r >= '0' && r <= '9') {
			return false
		}
	}
	return s != ""
}

func (m macSources) Keychain(item string) (string, error) {
	v, err := m.store.find(secretsService, item)
	if errors.Is(err, errNoSecret) {
		return "", errors.New("no " + m.store.where() + " item " + item + " of " + secretsService)
	}
	return v, err
}

func (m macSources) File(path string, keepOut []string) (string, error) {
	fsys := m.fsys
	b, err := files.ReadOutside(fsys, expandPath(fsys, path), keepOut)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

func cacheDir(fsys files.FS) string {
	if d, err := fsys.UserCacheDir(); err == nil {
		return filepath.Join(d, "bento")
	}
	return filepath.Join(fsys.TempDir(), "bento")
}

type paneScripts struct{ once, skip []string }

func (a *App) startSettings(paneID core.ID) core.SandboxSettings {
	st := settingsSnapshot(a.State.Sandboxing)
	if ans, ok := a.sbx.answers[paneID]; ok {
		delete(a.sbx.answers, paneID)
		st.Once, st.Skip = slices.Clone(ans.once), slices.Clone(ans.skip)
	}
	if a.sbx.read == nil {
		a.sbx.read = map[core.ID]time.Time{}
	}
	a.sbx.read[paneID] = a.now()
	return st
}

func settingsSnapshot(st core.SandboxSettings) core.SandboxSettings {
	st.Records = slices.Clone(st.Records)
	for i := range st.Records {
		st.Records[i].Values = slices.Clone(st.Records[i].Values)
	}
	return st
}

func secretsMay(sp core.Space, st core.SandboxSettings) secrets.May {
	return secrets.May{
		Run:    func(cmd string) bool { return st.Granted(core.GrantCommand, sp.ID, sp.Repo(), cmd) },
		Read:   func(s core.Secret) error { return spacesettings.AllowedSecret(sp, st, s) },
		Agents: spaceAgents(sp),
	}
}

func spaceAgents(sp core.Space) secrets.Agents {
	return secrets.Agents{Space: sp.Name, Sandbox: core.Sandbox{
		Mounts: slices.Clone(sp.Sandbox.Mounts), Caches: slices.Clone(sp.Sandbox.Caches),
		Skills: sp.Sandbox.Skills, Home: sp.Sandbox.Home,
	}}
}

func (a *App) agentWrites(spaceID core.ID, main string, sb core.Sandbox) []string {
	home, _ := a.Files.UserHomeDir()
	cache := a.sandboxCache()
	out := append(a.linkedCheckouts(main), cache, filepath.Join("/tmp", a.codexControlName(spaceID)))
	_, writes := macFolders(sb.Mounts, home)
	for _, w := range writes {
		out = append(out, expandPath(a.Files, w))
	}
	out = append(out, macCaches(a.Files, main, sb.Caches, macCachePlaces{own: cache, shared: cache, home: home}).writes...)
	claudeHome := a.Sandbox.ClaudeHome
	if claudeHome == "" {
		claudeHome, _ = inspect.ClaudeDir(a.Files)
	}
	if claudeHome != "" {
		out = append(out, filepath.Join(claudeHome, "projects"))
	}
	if sb.Home == core.HomeShared {
		out = append(out, a.sharedDir())
	}
	if sb.Skills == core.SkillsWrite && home != "" {
		codexHome := a.terminalCodexHome()
		folders := skillsFolders(a.Files, core.AgentCodex, "", codexHome, home)
		if claudeHome != "" {
			folders = append(skillsFolders(a.Files, core.AgentClaude, claudeHome, codexHome, home), folders...)
		}
		_, w := skillsPaths(folders, core.SkillsWrite)
		out = append(out, w...)
	}
	return slices.DeleteFunc(out, func(d string) bool { return d == "" })
}

type secretGate struct {
	sp core.Space
	st core.SandboxSettings
}

func newSecretGate(sp core.Space, st core.SandboxSettings) *secretGate {
	g := &secretGate{sp: core.Space{ID: sp.ID, Name: sp.Name, Path: sp.Path, RepoPath: sp.RepoPath, Sandbox: spaceAgents(sp).Sandbox}, st: settingsSnapshot(st)}
	if len(sp.Own) > 0 {
		g.sp.Own = maps.Clone(sp.Own)
	}
	if len(sp.Team.Applied) > 0 {
		g.sp.Team.Applied = maps.Clone(sp.Team.Applied)
	}
	g.sp.Team.Waiting = slices.Clone(sp.Team.Waiting)
	return g
}

func (g *secretGate) may() secrets.May {
	if g == nil {
		return secrets.May{}
	}
	return secretsMay(g.sp, g.st)
}

func (a *App) sheetSecretRead(sp core.Space) func(core.Secret) error {
	st := settingsSnapshot(a.State.Sandboxing)
	return func(sec core.Secret) error {
		if cur, ok := sp.Sandbox.Secret(sec.Name); ok && sandbox.Key(core.Sandbox{Secrets: []core.Secret{cur}}) == sandbox.Key(core.Sandbox{Secrets: []core.Secret{sec}}) {
			return spacesettings.AllowedSecret(sp, st, sec)
		}
		return nil
	}
}

func (a *App) readAt(paneID core.ID, now time.Time) time.Time {
	if at, ok := a.sbx.read[paneID]; ok {
		return at
	}
	return now
}

func (a *App) paneScriptsAnswered(now time.Time, ev core.PaneScriptsAnswered) {
	if a.sbx.answers == nil {
		a.sbx.answers = map[core.ID]paneScripts{}
	}
	panes := ev.PaneIDs
	if len(panes) == 0 {
		panes = []core.ID{ev.PaneID}
	}
	for _, id := range panes {
		switch ev.Answer {
		case core.RunOnce:
			a.sbx.answers[id] = paneScripts{once: ev.Texts}
		case core.DontRun, core.DontAskAgain:
			a.sbx.answers[id] = paneScripts{skip: ev.Texts}
		}
		a.restartWaiting(now, id)
	}
}

func (a *App) paneScriptsSettled(now time.Time, ev core.PaneScriptsSettled) {
	for _, id := range ev.PaneIDs {
		a.restartWaiting(now, id)
	}
}

func (a *App) restartWaiting(now time.Time, id core.ID) {
	if _, _, p, ok := a.State.Pane(id); !ok || p.Sandbox.Phase != core.PhaseNeedsGrant {
		return
	}
	a.apply(now, core.RestartPane{PaneID: id, Cause: core.RestartAfterAnswer})
}

func (a *App) linkedCheckouts(main string) []string {
	dir := filepath.Join(main, ".git", "worktrees")
	ents, err := a.Files.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range ents {
		b, err := files.ReadPlainFile(a.Files, filepath.Join(dir, e.Name(), "gitdir"), 1<<20)
		if err != nil {
			continue
		}
		g := strings.TrimSpace(string(b))
		if g == "" {
			continue
		}
		if !filepath.IsAbs(g) {
			g = filepath.Join(dir, e.Name(), g)
		}
		out = append(out, filepath.Dir(g))
	}
	return out
}
