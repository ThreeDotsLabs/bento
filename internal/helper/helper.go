package helper

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/adapters/httpsroute"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
)

var ErrNotRunning = errors.New("bento's helper isn't running")

var ErrWaitsForIdle = errors.New("bento's helper is updated once none of its agents works: the one that runs would cut their answers")

var ErrNoAnswer = errors.New("bento's helper runs and doesn't answer")

type DidntEnd struct{ PID int }

func (e DidntEnd) Error() string {
	if e.PID > 0 {
		return "bento's helper (process " + strconv.Itoa(e.PID) + ") didn't end"
	}
	return "bento's helper didn't end: its process couldn't be found"
}

var ErrNotOwn = errors.New("bento sends nothing to its helper's socket")

type Link interface {
	Connect(ctx context.Context) (remenv.API, error)
	Dial(ctx context.Context) (remenv.API, error)
	AskRelay(ctx context.Context, relay string, r RelayAsk) (RelayAnswer, error)
	AttachTerminal(ctx context.Context, id string, foreground func(remenv.Front)) (remenv.TermStream, error)
	AttachRelay(ctx context.Context, appAddr string, adopt func(Opened) error) (Relay, error)
	Update(ctx context.Context, busy bool) (Updated, error)
	Answers(ctx context.Context) error
	End(ctx context.Context) error
	Replace(ctx context.Context) error
}

type Updated struct {
	From   string
	Handed bool
	To     string
}

type CantHandOver struct {
	From, To, Why string
}

func BuildName(build string) string {
	if i := strings.Index(build, " ("); i > 0 {
		return build[:i]
	}
	return build
}

func (e CantHandOver) Error() string {
	return "bento's helper of " + e.From + " can't hand over: " + e.Why
}

type Opened struct {
	Kept    map[string][]byte
	Usage   []remenv.UsageReport
	Waited  map[string]time.Duration
	Cut     []string
	Renewed RenewedWhileClosed
}

type RenewedWhileClosed struct {
	ChatGPT, NotKept uint32
}

const WaitedAtLeast = time.Minute

type RelayAsk struct {
	Method, Path, Body string
}

type RelayAnswer struct {
	Status  int
	Refused string
	Line    string
}

type Relay struct {
	Addr      string
	PID       int
	Build     string
	OpenAgent string
	Ended     []string
	Tell      func(states []KeptState) error
	Keys      func(keys KeptKeys) error
	Allow     func(allowances []remenv.Allowance) error
	Services  func(services []KeptService) error
	Usage     <-chan []remenv.UsageReport
	TookUsage func(seq uint64) error
	Refused   <-chan KeyRefused
	Detach    func()
	Gone      <-chan struct{}
}

type KeptService struct {
	Space, Name string
	PID         int
	Stamp       int64
	Terms       []string
}

type KeyRefused struct{ Term, Kind string }

type KeptState struct {
	Term, AgentID string
	Name, Place   string
	Status        string
	Row           string
	Notifies      bool
	QuietUntil    time.Time
}

type KeptKeys struct {
	Keys          []KeptKey
	CACert, CAKey []byte
	SignIns       []SignIn
	MCP           []KeptMCP
}

type KeptMCP struct {
	Term, Name, URL string
	Headers         map[string]string
	GitHub          bool
	Tools           []KeptTool
}

type KeptTool struct {
	Name, Refusal, Why string
	Off, Runs          bool
	Tier               int
}

const (
	SignInChatGPT = "chatgpt"
)

type SignIn struct {
	Account, Kind   string
	Access, Refresh string
	TokenURL        string
	IDToken         string
	LastRefresh     time.Time
}

const (
	KeyGateway   = "gateway"
	KeyAPI       = "api_key"
	KeyResponses = "responses"
	KeyPassive   = "passive"
)

type KeptKey struct {
	Term, Kind, Key, Base, Opus, Sonnet, Haiku string
	Name                                       string
	Net                                        httpsroute.TunnelRule
	Model, AccountID, Service                  string
	Account                                    string
	Budgeted                                   bool
	UsageAccount                               string
	ExpiresAt                                  time.Time
	Source                                     []byte
}

const (
	StatusWorking = "working"
	StatusWaiting = "waiting"
	StatusDone    = "done"
	StatusIdle    = "idle"
)

const IdleEnd = 10 * time.Second

const DirName = "helper"

const SocketName = "helper.sock"

type Desk interface {
	ShowMark(m Mark)
	HideMark()
	Notify(n Note)
	Confirm(a Alert) bool
	OpenBento()
}

type Mark struct {
	Rows   []MarkRow
	Open   func()
	EndAll func()
}

type MarkRow struct {
	Text string
	Open func()
}

func (m Mark) Lines() []string {
	out := make([]string, len(m.Rows))
	for i, r := range m.Rows {
		out[i] = r.Text
	}
	return out
}

type Note struct {
	Title, Subtitle, Body string
	Click                 func()
	Replace               bool
}

type Alert struct {
	Title, Message, Confirm string
}
