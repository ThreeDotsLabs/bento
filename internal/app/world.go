package app

import (
	"context"
	"errors"
	"image"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/agents"
	"github.com/ThreeDotsLabs/bento/internal/analytics"
	"github.com/ThreeDotsLabs/bento/internal/compose"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/fswatch"
	"github.com/ThreeDotsLabs/bento/internal/git"
	"github.com/ThreeDotsLabs/bento/internal/github"
	"github.com/ThreeDotsLabs/bento/internal/mcp"
	"github.com/ThreeDotsLabs/bento/internal/notify"
	"github.com/ThreeDotsLabs/bento/internal/outside"
	"github.com/ThreeDotsLabs/bento/internal/usage"
	"github.com/ThreeDotsLabs/bento/internal/usagerec"
)

type World struct {
	Now   func() time.Time
	Root  string
	Files files.FS

	Git    git.Opener
	GitHub GitHubConfig
	Forges ForgeConfig

	StartTerminal      TerminalStarter
	Agents             agents.Runner
	StartCodex         func(context.Context, agent.Launch, func(agent.Event)) (*agent.CodexBackend, error)
	StartController    func(context.Context, agent.Launch, func(agent.Event)) (agent.ControlledSession, error)
	ListOpencodeModels func(context.Context, agent.Launch, time.Duration) ([]agent.OpencodeModel, error)
	NewEmulator        NewEmulator
	MemoryPressure     func() string
	KeepAwake          int
	ExtraEnv           []string
	UserSettings       string
	OldHookFiles       []string
	TypedHelper        string
	Shell              string
	AdoptEnv           func(env []string)
	TypedOpencodeWait  time.Duration
	ContinueGrace      time.Duration
	SessionExists      func(kind core.AgentKind, sessionID string) bool
	StopProgram        func(pid int) error
	PickedProgram      func(word string) string
	FindProgram        func(word string) string
	AgentProgram       func(command string) string
	CheckClaude        func(command string) agent.CheckResult
	ChannelBinary      string
	SelfBinary         string
	ManagedMCPPath     string
	ClaudeConfig       string
	Accounts           AccountsConfig
	MCPServers         MCPConfig
	Sandbox            SandboxConfig
	Usage              usage.Source
	AccountUsage       usage.AccountSource
	OutsideReaders     []outside.Source
	Docker             compose.Docker
	Programs           Programs

	Analytics      *analytics.Recorder
	AnalyticsOffBy string

	Player               notify.Player
	Toaster              notify.Toaster
	NotifyLog            *notify.Log
	UsageRecord          usagerec.Record
	NotificationSettings func() error
	DockBadge            func(n int)
	DockBounce           func()
	OpenFile             func(path string) error
	OpenTarget           func(target string) error
	DefaultApp           func(target string) string
	FileManager          string
	ShowInFinder         func(path string)
	Trash                Trasher
	FetchImage           func(url, token string) ([]byte, error)
	DrawDiagram          func(ctx context.Context, src string, scale float32, dark bool) (image.Image, error)
	NewWatcher           func(roots []string) (fswatch.Source, error)
	DirExists            func(dir string) bool
	SetKeychainSecret    func(item, value string) error

	HistoryDir          string
	ShellIntegrationDir string
	ScratchDir          string
	LSPDir              string
	BuildsFile          string
	GoodFilesDir        string
	OutputDir           string
	ConciergeDir        string
	PluginDir           string
	ReuseDir            string
	PushLog             *PushLog
	RemoveLog           *LineLog
	CommandLog          *LineLog
}

func RootedWorld(fsys files.World, g git.Opener) World {
	root := fsys.Root()
	home, _ := fsys.UserHomeDir()
	base := filepath.Join(home, ".config", "bento")
	in := func(parts ...string) string { return filepath.Join(append([]string{base}, parts...)...) }
	w := World{
		Root:                root,
		Files:               fsys,
		Git:                 g,
		Programs:            &RefusedPrograms{},
		NotifyLog:           notify.NewLog(fsys, in("logs", "notifications.jsonl")),
		PushLog:             NewPushLog(fsys, in("logs", "pushes.jsonl")),
		RemoveLog:           NewLineLog(fsys, in("logs", "removals.jsonl")),
		CommandLog:          NewLineLog(fsys, in("logs", "commands.jsonl")),
		OutputDir:           in("output"),
		HistoryDir:          in("history"),
		ShellIntegrationDir: in("shell-integration"),
		ScratchDir:          in("scratches"),
		LSPDir:              in("lsp"),
		ConciergeDir:        in("concierge"),
		PluginDir:           in("claude-plugin"),
		UserSettings:        in("claude", "settings.json"),
		Trash:               rootTrash{dir: in("trash"), fsys: fsys},
		SessionExists:       func(core.AgentKind, string) bool { return true },
		FindProgram:         func(word string) string { return word },
		PickedProgram:       func(word string) string { return word },
		DirExists: func(dir string) bool {
			info, err := fsys.Stat(dir)
			return err == nil && info.IsDir()
		},
		FetchImage: func(url, _ string) ([]byte, error) { return nil, errors.New("this world has no network: " + url) },
	}
	w.Accounts.Tokens = &memoryTokens{}
	w.Accounts.CodexHomes = in("codex-homes")
	w.Accounts.CodexHome = in("codex")
	w.Accounts.SignInDir = in("sign-in")
	w.Accounts.APILog = NewLineLog(fsys, in("logs", "api.jsonl"))
	w.MCPServers.Store = &mcp.MemoryStore{}
	w.MCPServers.LogDir = in("mcp-calls")
	w.MCPServers.ToolsFile = in("mcp-tools.json")
	w.Sandbox.ClaudeHome = in("claude")
	w.Sandbox.Identity = func() (string, string) { return "you", "you@acme.dev" }
	w.Sandbox.CacheDir = in("cache")
	w.Sandbox.SharedConfig = in("claude-config")
	w.Sandbox.VMHome = in("lima")
	w.Sandbox.SignIn = &memorySignIn{}
	w.Sandbox.Load = func() float64 { return 0 }
	w.Sandbox.OnPower = func() bool { return true }
	w.GitHub.Keychain = github.Keychain{Files: fsys, Dir: in("github")}
	w.GitHub.FindToken = func(string) (string, forge.TokenSource) { return "", "" }
	return w
}

type rootTrash struct {
	dir  string
	fsys files.FS
}

func (r rootTrash) Trash(p string) (string, error) {
	dir := filepath.Join(r.dir, strconv.FormatInt(time.Now().UnixNano(), 36))
	if err := r.fsys.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	to := filepath.Join(dir, filepath.Base(p))
	return to, r.fsys.Rename(p, to)
}

type memoryTokens struct {
	mu sync.Mutex
	m  map[core.ID]string
}

func (s *memoryTokens) Get(id core.ID) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	t, ok := s.m[id]
	if !ok {
		return "", errors.New("no token stored for this account")
	}
	return t, nil
}

func (s *memoryTokens) Set(id core.ID, token string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.m == nil {
		s.m = map[core.ID]string{}
	}
	if token == "" {
		delete(s.m, id)
	} else {
		s.m[id] = token
	}
	return nil
}

type memorySignIn struct {
	mu    sync.Mutex
	token string
}

func (s *memorySignIn) Get() (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.token == "" {
		return "", errors.New("no sign-in")
	}
	return s.token, nil
}

func (s *memorySignIn) Set(token string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.token = token
	return nil
}

func (a *App) expand(p string) string { return expandPath(a.Files, p) }
