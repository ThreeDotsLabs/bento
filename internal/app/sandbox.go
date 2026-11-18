package app

import (
	"bytes"
	"context"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/adapters/spawn"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/caches"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/catalog"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/claudebin"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/codexbin"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/detect"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/measure"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/secrets"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/tools"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/vm"
	"github.com/ThreeDotsLabs/bento/internal/term"
)

type SandboxConfig struct {
	Detect         func(ctx context.Context) detect.Detection
	Sources        secrets.Sources
	SignIn         SignInStore
	Engine         sandbox.Engine
	EngineInfo     detect.Engine
	MacEngine      sandbox.Engine
	Terminal       func(SandboxTerminal) term.Options
	ClaudeVersion  string
	Claude         claudebin.Store
	CodexVersion   string
	Codex          codexbin.Store
	NoFirewall     bool
	HelperDir      string
	CacheDir       string
	ClaudeHome     string
	Pasteboard     Pasteboard
	MeasurePrepare func(ctx context.Context, cache string) (work, gomod string, err error)
	MeasureStep    func(ctx context.Context, a measure.Args) measure.Result
	SharedConfig   string
	VM             vm.Runner
	VMHome         string
	Identity       func() (name, email string)
	AutoMeasure    bool
	Load           func() float64
	OnPower        func() bool
	CPUs           int
	Tools          tools.Source
	MacInstall     func(ctx context.Context, store string, lock tools.Lock, names []string) error
	ToolsLock      string
	Catalog        func(ctx context.Context) (catalog.Catalog, error)
	Page           func(ctx context.Context, url string) ([]byte, error)
	Freezer        ToolFreezer
}

type Pasteboard interface {
	Image() []byte
	Files() []string
	SetText(text string)
}

func (a *App) sandboxCache() string {
	if a.Sandbox.CacheDir != "" {
		return a.Sandbox.CacheDir
	}
	return cacheDir(a.Files)
}

type SignInStore interface {
	Get() (string, error)
	Set(token string) error
}

type sandboxRuntime struct {
	swept chan struct{}

	detection detect.Detection
	detected  bool
	detecting bool
	gpu       map[core.SandboxType]sandbox.GPUReport

	resolver     *secrets.Resolver
	resolverOnce sync.Once

	gen        map[core.ID]int
	containers map[core.ID]sandboxContainer
	fallback   map[core.ID]bool
	answers    map[core.ID]paneScripts
	diskOK     map[core.ID]bool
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
	measure    measureRuntime
	caches     map[core.ID]sandbox.CacheState

	flight flight
	fresh  map[string]freshAnswer

	mu       sync.Mutex
	clients  map[string]sandbox.Engine
	who      map[string]sandbox.Whoami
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
	find := a.sandboxDetect()
	a.background(func() {
		d := find(context.Background())
		a.post(func() {
			a.sbx.detection, a.sbx.detected, a.sbx.detecting = d, true, false
		})
	})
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
		a.sbx.resolver = &secrets.Resolver{Sources: a.macCommands()}
	})
	return a.sbx.resolver
}

func (a *App) macCommands() secrets.Sources {
	if a.Sandbox.Sources != nil {
		return a.Sandbox.Sources
	}
	return macSources{shell: a.Shell, progs: a.programs(), fsys: a.Files}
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
	a.background(func() {
		r.Resolve(context.Background(), spaceID, dir, s, func(c string) bool { return approved[c] }, true)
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

func (a *App) signInStore() SignInStore {
	if a.Sandbox.SignIn != nil {
		return a.Sandbox.SignIn
	}
	return keychainSignIn{progs: a.programs()}
}

type keychainSignIn struct{ progs Programs }

const signInService = "bento sandbox sign-in"

func (k keychainSignIn) Get() (string, error) {
	out, _, err := k.progs.Spawn(spawn.Cmd{Path: "security", Args: []string{"find-generic-password", "-s", signInService, "-a", "claude", "-w"}})
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

func (k keychainSignIn) Set(token string) error {
	if token == "" {
		err := k.progs.Command(context.Background(), "security", "delete-generic-password", "-s", signInService, "-a", "claude").Run()
		if exited(err) {
			return nil
		}
		return err
	}
	cmd := k.progs.Command(context.Background(), "security", "add-generic-password", "-U", "-s", signInService, "-a", "claude", "-w", token)
	if out, err := cmd.CombinedOutput(); err != nil {
		return errors.New("the Keychain refused it: " + strings.TrimSpace(string(out)))
	}
	return nil
}

type macSources struct {
	shell string
	progs Programs
	fsys  files.FS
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
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return "", errors.New(msg)
	}
	return stdout.String(), nil
}

func (m macSources) Env(ctx context.Context, name string) (string, error) {
	if v := m.fsys.Getenv(name); v != "" {
		return v, nil
	}
	cmd := m.progs.Command(ctx, m.login(), "-lc", `printf %s "$`+name+`"`)
	cmd.Dir = m.fsys.TempDir()
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	return string(out), nil
}

func (m macSources) Keychain(item string) (string, error) {
	out, _, err := m.progs.Spawn(spawn.Cmd{Path: "security", Args: []string{"find-generic-password", "-s", secretsService, "-a", item, "-w"}})
	if err != nil {
		return "", errors.New("no Keychain item " + item + " of " + secretsService)
	}
	return strings.TrimRight(string(out), "\n"), nil
}

func (m macSources) File(path string) (string, error) {
	fsys := m.fsys
	b, err := fsys.ReadFile(expandPath(fsys, path))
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
	st := a.State.Sandboxing
	if ans, ok := a.sbx.answers[paneID]; ok {
		delete(a.sbx.answers, paneID)
		st.Once, st.Skip = slices.Clone(ans.once), slices.Clone(ans.skip)
	}
	return st
}

func (a *App) paneScriptsAnswered(now time.Time, ev core.PaneScriptsAnswered) {
	if a.sbx.answers == nil {
		a.sbx.answers = map[core.ID]paneScripts{}
	}
	switch ev.Answer {
	case core.RunOnce:
		a.sbx.answers[ev.PaneID] = paneScripts{once: ev.Texts}
	case core.DontRun, core.DontAskAgain:
		a.sbx.answers[ev.PaneID] = paneScripts{skip: ev.Texts}
	}
	a.apply(now, core.RestartPane{PaneID: ev.PaneID})
}
