package remenv

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/forward"
	"github.com/ThreeDotsLabs/bento/internal/hookevent"
	"github.com/ThreeDotsLabs/bento/internal/semver"
)

type Link interface {
	Look(ctx context.Context, name string, t Target, now time.Time) (Facts, error)
	LookFolder(ctx context.Context, name string, t Target, dir string) (FolderLook, error)
	RootLogsIn(ctx context.Context, name string, t Target) bool
	RunAsRoot(ctx context.Context, name string, t Target, l RootLines, out func([]byte)) error
	StartUserBus(ctx context.Context, name string, t Target) error
	Install(ctx context.Context, name string, t Target, b Build, from string, progress func(Sent)) (SetupResult, error)
	Uninstall(ctx context.Context, name string, t Target, rev uint64) (left []Left, err error)
	Connect(name string, t Target, rev uint64, device string) (API, error)
	Close(ctx context.Context, t Target)
	Terminal(t Target) (program string, args []string, err error)
	AttachTerminal(ctx context.Context, name string, t Target, rev uint64, id string) (TermStream, error)
	AttachHooks(ctx context.Context, name string, t Target, rev uint64, id string, app HookApp) error
	AttachPort(ctx context.Context, name string, t Target, rev uint64, id string, port uint32) (io.ReadWriteCloser, error)
	AttachProgram(ctx context.Context, name string, t Target, rev uint64, spec ProgramSpec, stderr io.Writer) (io.ReadWriteCloser, error)
	AttachTools(ctx context.Context, name string, t Target, rev uint64, id string, serve http.Handler) error
	GitArgv(name string, t Target, rev uint64, req GitRequest) (path string, args, env []string, err error)
	PutClaude(ctx context.Context, name string, t Target, version string, program []byte, sum string, progress func(Sent)) error
	PutCodex(ctx context.Context, name string, t Target, version string, program []byte, sum string, helper []byte, helperSum string, progress func(Sent)) error
	PutOpencode(ctx context.Context, name string, t Target, version string, program io.Reader, size int64, sum string, progress func(Sent)) error
	AttachControl(ctx context.Context, name string, t Target, rev uint64, id string) (io.ReadWriteCloser, error)
}

type FrontAttacher interface {
	AttachTerminalFront(ctx context.Context, name string, t Target, rev uint64, id string, front func(Front)) (TermStream, error)
}

type FromAttacher interface {
	AttachTerminalFrom(ctx context.Context, name string, t Target, rev uint64, id string, from *uint64, front func(Front)) (TermStream, error)
}

type Counted interface {
	Start() (pos uint64, ok bool)
}

type Front struct {
	Argv                    []string
	PID                     int
	Program                 int
	Cwd                     string
	Password, PasswordKnown bool
}

type TermSpec struct {
	Dir              string
	Argv, Env        []string
	Cols, Rows       int
	EnvExact         bool
	AppKept          []byte
	Command          string
	ShellIntegration bool
}

type TermStream interface {
	Recv() (out []byte, exited bool, code int, err error)
	Input(b []byte) error
	Resize(cols, rows int) error
	Close() error
}

type Build struct {
	Revision      uint64
	Platform      string
	Program       []byte
	SHA256        string
	Signed        bool
	Version       string
	ServerVersion semver.Version
	Under         string
}

type Sent struct {
	Sent, Total int64
	Checking    bool
	SettingUp   bool
}

type SetupResult struct {
	Units             bool
	Linger, LingerWhy string
	Handed, Ended     string
}

type API interface {
	Hello(ctx context.Context) (Hello, error)
	Stats(ctx context.Context, docker DockerAnswer) (Stats, error)
	ListAgents(ctx context.Context) ([]RemEnvAgent, error)
	Listening(ctx context.Context) ([]Listener, error)
	InstallDocker(ctx context.Context, version string, progress func(Progress)) error
	RemoveDocker(ctx context.Context, progress func(Progress)) error
	Probe(ctx context.Context, dir, imageUser string, docker DockerAnswer, step func(ProbeStep)) error
	StopServer(ctx context.Context) error
	TakeBack(ctx context.Context, device string) (notEnded int, err error)
	LetBack(ctx context.Context, device string) error
	TakenBack(ctx context.Context) ([]TakenMac, error)
	ClaudeSignIn(ctx context.Context, s PlanSignIn) (string, error)
	ClaudeSignInStatus(ctx context.Context, s PlanSignIn) (PlanStatus, error)
	CreateTerminal(ctx context.Context, spec TermSpec) (string, error)
	CloseTerminal(ctx context.Context, id string) error
	PutKey(ctx context.Context, k RemEnvKey) error
	ForgetKey(ctx context.Context, account string) (revoked bool, err error)
	WatchKeys(ctx context.Context, each func(KeyRenewed)) error
	WatchUsage(ctx context.Context, each func(UsageReport)) error
	TakeUsage(ctx context.Context, seq uint64) error
	SetAllowance(ctx context.Context, a Allowance) error
	HeldKeys(ctx context.Context) ([]string, error)
	TypeItem(ctx context.Context, id, item string, parts [][]byte) (typed bool, err error)
	ResizeTerminal(ctx context.Context, id string, cols, rows int) (exited bool, err error)
	AddWorktree(ctx context.Context, w WorktreeSpec, progress func(Progress)) error
	Seed(ctx context.Context, bundle io.Reader, sum string, sent func(int64)) (string, error)
	SeedInto(ctx context.Context, path string, bundle io.Reader, sum string, sent func(int64)) error
	HasClaude(ctx context.Context, version, sum string) (bool, error)
	HasOpencode(ctx context.Context, version, sum string) (bool, error)
	PrepareImage(ctx context.Context, tag, dockerfile string, docker DockerAnswer, progress func(Progress)) error
	InstallTools(ctx context.Context, req ToolsInstall, progress func(Progress)) error
	PutToolFile(ctx context.Context, tool, version, sum string, file io.Reader, size int64) error
	StartAgent(ctx context.Context, a AgentSpec) (string, error)
	AgentConfig(ctx context.Context, name string) (string, error)
	AgentConfigs(ctx context.Context) ([]string, error)
	RunGit(ctx context.Context, r GitRequest, stdin []byte) (GitResult, error)
	AgentPorts(ctx context.Context, id string) ([]forward.Listening, error)
	AgentProcesses(ctx context.Context, id string) ([]AgentProc, error)
	VerifyIsolation(ctx context.Context, a AgentSpec) ([]IsolationCheck, error)
	VerifyIsolationLive(ctx context.Context, a AgentSpec, on func(VerifyEvent)) error
	DiskUse(ctx context.Context, docker DockerAnswer) (DiskUse, error)
	FreeUpSpace(ctx context.Context, docker DockerAnswer) (DiskUse, error)
	Compose(ctx context.Context, dir string, docker DockerAnswer) (ComposeUp, error)
	ComposeStop(ctx context.Context, dir string, docker DockerAnswer) (ComposeUp, error)
	ComposeList(ctx context.Context, docker DockerAnswer) ([]ComposeContainer, error)
	ComposeRun(ctx context.Context, dir string, args []string, docker DockerAnswer, onLine func(string)) error
	RemEnvFiles
	Ended() bool
	Close() error
}

const MaxGitOutput = 1 << 30

type GitResult struct {
	Stdout, Stderr []byte
	Code           int
}

var ErrNoGitRun = errors.New("the remote environment's server runs no git on its connection")

type RemEnvFiles interface {
	ReadFile(ctx context.Context, path string) ([]byte, error)
	ReadFileAt(ctx context.Context, path string, offset int64) ([]byte, int64, error)
	ReadFilePiece(ctx context.Context, path string, offset, most int64) ([]byte, int64, error)
	WriteFile(ctx context.Context, path string, data []byte, mode fs.FileMode) error
	WriteFileCompressed(ctx context.Context, path string, data []byte, mode fs.FileMode) (int64, error)
	AppendFileCompressed(ctx context.Context, path string, at int64, data []byte) (int64, error)
	StatFile(ctx context.Context, path string, lstat bool) (FileInfo, error)
	ListDir(ctx context.Context, path string) ([]FileInfo, error)
	MakeDir(ctx context.Context, path string) error
	RemoveFile(ctx context.Context, path string, all bool) error
	RemoveNoFollow(ctx context.Context, dir, rel string) error
	Fenced(ctx context.Context, c FencedCall) (FencedResult, error)
	RenameFile(ctx context.Context, from, to string) error
	ReadMany(ctx context.Context, paths []string, maxSize int64) ([]ManyFile, error)
	Watch(ctx context.Context, roots []string, batch func([]WatchEvent)) error
}

type WatchEvent struct {
	Path string
	Op   uint32
}

type ManyFile struct {
	Path     string
	Data     []byte
	Info     FileInfo
	TooLarge bool
	Err      error
}

type AgentProc struct {
	Pid, Parent int
	Started     time.Time
	Args        string
}

var ErrNoProcesses = errors.New("the remote environment's server lists no agent's processes")

var ErrNoReadMany = errors.New("the remote environment's server reads no files together")

type FileInfo struct {
	Name       string
	Size       int64
	Mode       fs.FileMode
	ModTime    time.Time
	LinkTarget string
	ID         string
}

var ErrNoTerminal = errors.New("its terminal there ended, or what kept it started again")

var ErrLinkLost = errors.New("the connection to bento's server there ended")

var ErrNotConnected = errors.New("bento couldn't connect to its server there")

var ErrRemEnvGone = errors.New("its remote environment is no longer in bento")

var ErrOtherWire = errors.New("it speaks another version of bento's protocol")

type PlanSignIn struct {
	Account                     string
	ClaudeVersion, ClaudeSHA256 string
	SignOut                     bool
	Cols, Rows                  int
}

type PlanStatus struct {
	Output []byte
	Code   int
	Said   string
}

var ErrNoPlanSignIn = errors.New("bento's server there signs no Claude plan in")

var ErrNoKeys = errors.New("the remote environment's server holds no accounts' keys")

var ErrNoTakeBack = errors.New("the remote environment's server takes no Mac back")

type TakenMac struct{ Device, Name, By string }

type RemEnvKey struct {
	Account                     string
	Kind                        string
	Agent                       string
	Key                         string
	GatewayURL                  string
	Refresh, IDToken, AccountID string
	LastRefresh                 time.Time
	Expires                     time.Time
}

type KeyRenewed struct {
	Account                  string
	Access, Refresh, IDToken string
	LastRefresh              time.Time
	Expires                  time.Time
	Gone                     bool
}

const (
	KeyAPIKey   = "api-key"
	KeyGateway  = "gateway"
	KeyChatGPT  = "chatgpt"
	KeyOpencode = "opencode"
	KeySignIn   = "sign-in"
)

type AgentAccount struct {
	ID, Kind            string
	Opus, Sonnet, Haiku string
	Agent               string
}

type ProviderAccount struct {
	Provider string
	Account  *AgentAccount
	Models   []string
}

const (
	ProviderAnthropic = "anthropic"
	ProviderResponses = "responses"
	ProviderCodex     = "codex"
)

type UsageReport struct {
	Seq                                  uint64
	TerminalID                           string
	Account, Model                       string
	Input, Output, CacheRead, CacheWrite int64
	Cost                                 float64
	Failed, Unread                       bool
	At                                   time.Time
	Limits                               []RemEnvLimit
	Lost                                 uint64
	Answers, FailedAnswers               uint32
	Org                                  string
	Refused                              bool
	Hold                                 HoldWord
}

type HoldWord int

const (
	HoldNone HoldWord = iota
	HoldWaits
	HoldBroke
	HoldRefused
)

type RemEnvLimit struct {
	Kind, Scope string
	Percent     float64
	ResetsAt    time.Time
}

type Allowance struct {
	TerminalID string
	Held       bool
	Sentence   string
	Limitless  bool
	Left       float64
	AtLimit    string
	Ended      string
}

var ErrNoUsage = errors.New("the remote environment's server reports no usage")

type FencedOp string

const (
	FencedRead      FencedOp = "read"
	FencedWrite     FencedOp = "write"
	FencedLstat     FencedOp = "lstat"
	FencedList      FencedOp = "list"
	FencedMkdir     FencedOp = "mkdir"
	FencedRename    FencedOp = "rename"
	FencedRemove    FencedOp = "remove"
	FencedRemoveAll FencedOp = "remove_all"
	FencedSymlink   FencedOp = "symlink"
	FencedReadlink  FencedOp = "readlink"
)

type FencedCall struct {
	Dir      string
	Deny     []string
	Op       FencedOp
	Name, To string
	Data     []byte
	Mode     fs.FileMode
}

type FencedResult struct {
	Info    FileInfo
	Data    []byte
	Entries []FileInfo
	Link    string
}

var ErrNoFenced = errors.New("the remote environment's server is older: it can't write in a folder an agent writes without following a link there")

var ErrNoRemoveNoFollow = errors.New("the remote environment's server is older: bento deletes nothing in its trash there until the server is updated to revision 70")

var ErrNoAgentConfigs = errors.New("the remote environment's server lists no agents' folders")

var ErrNoType = errors.New("the remote environment's server types no outbox items")

var ErrStillRuns = errors.New("its program still runs there")

var ErrTermMovedOn = errors.New("the terminal moved on past this client")

type ErrTermMovedOnBy struct {
	Skipped uint64
}

func (e ErrTermMovedOnBy) Error() string { return ErrTermMovedOn.Error() }

func (e ErrTermMovedOnBy) Is(target error) bool { return target == ErrTermMovedOn }

type ErrTermModes struct {
	VT []byte
}

func (e ErrTermModes) Error() string { return "the modes the terminal's earlier output set follow" }

var ErrTermReplay = errors.New("what the terminal printed before follows")

var ErrTermLive = errors.New("what the terminal prints now follows")

type ErrTermReplaySize struct {
	Cols, Rows int
}

func (e ErrTermReplaySize) Error() string {
	return "what the terminal printed before was sized " + strconv.Itoa(e.Cols) + "x" + strconv.Itoa(e.Rows)
}

var ErrNoOpencode = errors.New("OpenCode isn't in the remote environment as this Mac checked it")

var ErrNoClaude = errors.New("Claude Code isn't in the remote environment as this Mac checked it")

var ErrNoDocker = errors.New("Docker isn't there in the remote environment")

func NoDocker(words string) error {
	if strings.TrimSpace(words) == "" {
		return ErrNoDocker
	}
	return &noDocker{words: words}
}

type noDocker struct{ words string }

func (e *noDocker) Error() string        { return e.words }
func (e *noDocker) Is(target error) bool { return target == ErrNoDocker }

var ErrUpdateRefusedStarting = errors.New("an agent is starting there")

const HandOverAnswerWait = 45 * time.Second

type RefusedStreaming struct {
	Terms []string
	Said  string
}

func (e *RefusedStreaming) Error() string {
	if e.Said != "" {
		return e.Said
	}
	return "agents' model answers were still coming in there: " + strings.Join(e.Terms, ", ")
}

type HookApp struct {
	Device, Name string
	Answer       func(ctx context.Context, event string, body []byte) []byte
	Settled      func(by string, body []byte)

	Asks       *AskBox
	Answered   func(id uint64, by, byName string, allow bool)
	Ask        func(ctx context.Context, asker, askerName string, a OwnAsk) (allow, answered bool)
	AskSettled func(asker string, id uint64, byName string, out AskOutcome)

	State   *StateBox
	StateBy func(state, byName string)

	Unsent func(event string)
	Later  *AnswersLater
}

type AnswerLater struct {
	Asker string
	ID    uint64
	Allow bool
}

const maxAnswersLater = 64

type AnswersLater struct {
	mu   sync.Mutex
	kept []AnswerLater
}

func (b *AnswersLater) Keep(x AnswerLater) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.kept = append(b.kept, x)
	if len(b.kept) > maxAnswersLater {
		b.kept = b.kept[len(b.kept)-maxAnswersLater:]
	}
}

func (b *AnswersLater) Take() []AnswerLater {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := b.kept
	b.kept = nil
	return out
}

func (b *AnswersLater) Len() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return len(b.kept)
}

type StateBox struct {
	mu      sync.Mutex
	state   string
	changed chan struct{}
}

func (b *StateBox) Set(state string) {
	b.mu.Lock()
	if b.state == state {
		b.mu.Unlock()
		return
	}
	b.state = state
	ch := b.changed
	b.changed = nil
	b.mu.Unlock()
	if ch != nil {
		close(ch)
	}
}

func (b *StateBox) Now() (string, <-chan struct{}) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.changed == nil {
		b.changed = make(chan struct{})
	}
	return b.state, b.changed
}

type AgentSpec struct {
	RepoDir                         string
	WorktreeDir                     string
	Image                           string
	ClaudeVersion, ClaudeSHA256     string
	CodexVersion, CodexSHA256       string
	CodexHelperSHA256               string
	Args                            []string
	Docker                          DockerAnswer
	ImageUser                       string
	Cols, Rows                      int
	Volume                          string
	ClaudeJSON                      string
	Git                             string
	NoNetwork                       bool
	MemoryMB                        int
	CPUs                            float64
	StartID                         string
	Network                         *NetRule
	Account                         *AgentAccount
	Providers                       []ProviderAccount
	ToolsPort                       uint32
	Agent                           string
	OpencodeVersion, OpencodeSHA256 string
	OpencodeConfig                  string
	CodexSettings                   string
	SettingsJSON, MCPConfigJSON     string
	OpencodePassword                string
	OpencodeSignIn                  bool
	OpencodeAccount                 string
	ToolsLock                       string
	Tools                           []string
	Env                             []string
	Shell                           bool
	Setup                           []string
	OAuthAccount                    string
}

const AgentOwnType = "command"

type ProgramSpec struct {
	Server      string
	WorktreeDir string
	RepoDir     string
	Image       string
	ImageUser   string
	Docker      DockerAnswer
	Git         string
	NoNetwork   bool
	Network     *NetRule
	ToolsLock   string
	Tools       []string
}

type ToolsToSend struct{ Names []string }

func (e *ToolsToSend) Error() string {
	return "the remote environment needs these tools' files from this Mac: " + strings.Join(e.Names, ", ")
}

type ToolsInstall struct {
	Docker        DockerAnswer
	Image, Lock   string
	Names, Frozen []string
	Scripts       []string
}

var LangServers = map[string][]string{
	"gopls":                {"gopls"},
	"clangd":               {"clangd", "--log=error"},
	"rust-analyzer":        {"rust-analyzer"},
	"ty":                   {"ty", "server"},
	"bash-language-server": {"bash-language-server", "start"},
	"vtsls":                {"vtsls", "--stdio"},
	"sqls":                 {"sqls"},
	"phpactor":             {"phpactor", "language-server"},
}

var ErrNoProgram = errors.New("not in the space's image")

const (
	GitHidden     = "hidden"
	GitReadOnly   = "readonly"
	GitCommit     = "commit"
	GitCommitMain = "commit-main"
)

var MainCheckoutPins = []string{"config", "hooks", "info", "worktrees", "modules", "remotes", "branches", "config.worktree", "commondir"}

func GitLevel(level string) bool {
	switch level {
	case "", GitHidden, GitReadOnly, GitCommit, GitCommitMain:
		return true
	}
	return false
}

type WorktreeSpec struct {
	Origin, RepoDir, WorktreeDir, Branch, Base string
	Seed                                       string
	Start, StartSeed                           string
	Existing                                   bool
}

func (w WorktreeSpec) From() bool { return w.Start != "" || w.StartSeed != "" || w.Existing }

type Hello struct {
	Majors       []uint32
	Revision     uint64
	Version      semver.Version
	SHA256       string
	Capabilities []string
	InstallID    string
	BootID       string
	Started      time.Time
	Account      string
}

func (h Hello) VersionOf() semver.Version {
	if h.Version.IsZero() {
		return semver.Revision(h.Revision)
	}
	return h.Version
}

type Stats struct {
	ServerMemory        int64
	Agents              int
	Load                float64
	Cores               int
	MemoryTotal         int64
	MemoryAvailable     int64
	Started             time.Time
	DiskFree, DiskTotal int64
	OwnAgents           int
	OtherDevices        []string
}

type Listener struct {
	Port     uint32
	Address  string
	Protocol string
	Program  string
	UID      uint32
}

type Progress struct {
	Step        string
	Text        string
	Done, Total int64
}

type ProbeStep struct {
	ID, Text   string
	OK         bool
	Failed     string
	SandboxUID uint32
	Took       time.Duration
	Finished   bool
}

type ProbeError struct {
	Step, Text, Why string
	Printed         string
}

func (e *ProbeError) Error() string { return e.Text + ": " + e.Why }

func ProbeFailed(why, printed string) string {
	printed = strings.TrimRight(printed, " \t\r\n")
	if strings.TrimSpace(printed) == "" || strings.TrimSpace(printed) == strings.TrimSpace(why) {
		return why
	}
	return why + "\n\n" + KeptOutput(printed)
}

func (ps ProbeStep) Why() string {
	why, _, _ := strings.Cut(ps.Failed, "\n\n")
	return why
}

func (ps ProbeStep) Err() error {
	switch {
	case ps.Failed == "":
		return nil
	case ps.ID == "":
		return errors.New(ps.Failed)
	}
	why, printed, _ := strings.Cut(ps.Failed, "\n\n")
	return &ProbeError{Step: ps.ID, Text: ps.Text, Why: why, Printed: printed}
}

const ProbeStepGroups = "groups"

type ConnectError struct {
	Sentence string
	Output   string
}

func (e *ConnectError) Error() string { return e.Sentence }

type ChangedKeyError struct {
	Warning string
	File    string
	Line    int
}

func (e *ChangedKeyError) Error() string {
	return "the host key changed: ssh refused to connect"
}

func (e *ChangedKeyError) RemoveLine() string {
	if e.File == "" {
		return ""
	}
	return "If the change is yours, remove line " + itoa(e.Line) + " of " + e.File + ", then Connect again."
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for ; n > 0; n /= 10 {
		b = append([]byte{byte('0' + n%10)}, b...)
	}
	return string(b)
}

type ConfigHost struct {
	Name           string
	User, HostName string
	Port           int
	Jump           string
	Known          bool
}

func (c ConfigHost) Where() string {
	if c.Known {
		w := "ssh connected to it before"
		if c.Port != 0 {
			w += " · port " + strconv.Itoa(c.Port)
		}
		return w
	}
	if c.Jump != "" {
		return "through " + c.Jump
	}
	h := c.HostName
	if h == "" {
		h = c.Name
	}
	if c.User != "" {
		h = c.User + "@" + h
	}
	return h
}

var AgentHookEvents = hookevent.Agent

const HookClipboard = hookevent.Clipboard

const HookBrowser = hookevent.Browser

const HookBlocked = "blocked"

const (
	MaxTypedItem = 1 << 20
	MaxItemID    = 64
)

func ValidItemID(id string) bool {
	if id == "" || len(id) > MaxItemID {
		return false
	}
	for _, c := range id {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_') {
			return false
		}
	}
	return true
}

const MaxClipboard = 1 << 20

const MaxWholeWrite = 64 << 20

var ClipboardShims = []string{"xclip", "xsel", "wl-paste", "wl-copy"}

const BrowserShim = "xdg-open"

const ShimDir = "/opt/bento/bin"

func AgentHook(event string) bool { return hookevent.Sent(event) }

type IsolationCheck struct {
	Name, Detail   string
	Held           bool
	ID, Why, Place string
}

type VerifyEvent struct {
	IDs       []string
	Preparing string
	Check     *IsolationCheck
}

const (
	VerifyScratch = "scratch"
	VerifySandbox = "sandbox"
)

type Isolation struct {
	Running  bool
	At       time.Time
	Worktree string
	Checks   []IsolationCheck
	Err      string
}

const ScratchWorktree = "a scratch worktree with a new space's sandbox"

type DiskUse struct {
	Images, BuildCache, Reclaimable, Free int64
}

type ComposeUp struct {
	Services, Volumes, Projects []string
}

type ComposeContainer struct {
	ID, Name, Service, Project string
	State, Health              string
	ExitCode                   int
	Status, Ports, Image       string
	ConfigFiles                []string
}

var ClaudeSeedNames = []string{"CLAUDE.md", "agents", "commands", "output-styles", "plugins", "skills", "keybindings.json", "rules"}

var ClaudeSettingsKeys = []string{
	"model", "effortLevel", "alwaysThinkingEnabled", "outputStyle", "language",
	"enabledPlugins", "includeCoAuthoredBy", "cleanupPeriodDays", "spinnerTipsEnabled",
	"autoCompactEnabled", "autoCompactWindow", "skipDangerousModePermissionPrompt", "skipAutoPermissionPrompt",
	"skipWorkflowUsageWarning", "teammateMode", "tui", "theme", "verbose", "forceLoginMethod",
	"attribution", "spinnerVerbs", "showTurnDuration", "prefersReducedMotion",
	"terminalProgressBarEnabled", "respectGitignore", "fileSuggestion",
}

var ClaudeJSONKeys = []string{"hasCompletedOnboarding", "autoUpdates", "lastOnboardingVersion", "theme", "bypassPermissionsModeAccepted", "hasSeenTasksHint", "projects"}

const ClaudeJSONWords = "its theme, first-run answers, this folder's trust and CLAUDE.md imports' approval"

var ClaudeSettingsLeftOut = []string{"hooks", "permissions", "MCP servers", "env"}

type MoveEstimate struct {
	Ready                        bool
	CodeBytes, ConvBytes, ConvGz int64
}

type WaitingCopy struct {
	Text  string
	At    time.Time
	Fresh bool
}
