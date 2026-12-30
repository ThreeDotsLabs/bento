package app

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/mcp"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/remenvapi"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/inspect"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/tools"
)

type agentStartEnvIn struct {
	kind    string
	agent   core.AgentKind
	pane    core.ID
	session string
	sb      core.Sandbox
	facts   sandbox.Facts
	gets    []core.KeyValue
	held    bool
	noTrack bool
}

type agentStartEnv struct {
	Container []string
	Bento     []string
	Own       []string
}

func (e agentStartEnv) All() []string {
	return append(append(append([]string(nil), e.Container...), e.Bento...), e.Own...)
}

func agentStartEnvOf(in agentStartEnvIn) agentStartEnv {
	var e agentStartEnv
	e.Container = sandbox.ContainerEnv(in.sb, in.facts)
	e.Bento = []string{
		"BENTO_PANE_ID=" + string(in.pane),
		sandbox.InsideEnv + "=1",
		"BENTO_SESSION_ID=" + in.session,
		"BENTO_AGENT=" + in.agent.Name(),
		"BROWSER=" + sandbox.HelperDir + "/" + mcp.BrowserShim,
	}
	var gets []core.KeyValue
	var own []string
	if in.kind == sandbox.KindAgent {
		if in.agent.Name() == string(core.AgentClaude) && in.held {
			own = append(own, "CLAUDE_ENABLE_STREAM_WATCHDOG=0")
		}
		gets = in.gets
	}
	own = append(own, core.NoTrackEnv(in.noTrack)...)
	e.Own = core.StartEnv(nil, gets, own)
	return e
}

var macOnlyEnv = map[string]string{
	"HOME":                              "the image's home in both; the Mac's plan names the sandbox's own, the server's container keeps the image's",
	"BENTO_HOOK_URL":                    "bento's address on this Mac; a remote agent's hooks go by its server's socket (hosts.AgentServerPath hook)",
	"BENTO_HOOKS":                       "says the hooks go by HTTP to BENTO_HOOK_URL; on a remote environment they go by the socket",
	"BENTO_BOOT_URL":                    "bento-agent in a Mac's container fetches its boot from Bento; a remote agent's init takes its grant from its server",
	"BENTO_RECEIVER_SOCKET":             "bento's socket on a Linux engine's host; a remote agent reaches bento through its server",
	"BENTO_TOOLS_PATH":                  "the server puts the space's Tools on PATH from their lock itself (tools_lock, withToolsPath)",
	"BENTO_CNF_INDEX":                   "the command-not-found hook's index is in bento-agent's folder of a Mac's container (sandbox.HelperDir), which a remote container hasn't",
	"BASH_ENV":                          "the command-not-found hook's shell file, in bento-agent's folder of a Mac's container",
	"ZDOTDIR":                           "the command-not-found hook's zsh folder, in bento-agent's folder of a Mac's container",
	"BENTO_BASH_ENV":                    "the image's BASH_ENV kept for the command-not-found hook, in bento-agent's folder of a Mac's container",
	"BENTO_CNF_ZDOTDIR":                 "the image's ZDOTDIR kept for the command-not-found hook, in bento-agent's folder of a Mac's container",
	"CLAUDE_CODE_API_KEY_HELPER_TTL_MS": "an API key's helper asks bento on the Mac; on a remote environment the server adds the key to a stand-in",
	"CLAUDE_CODE_SUBSCRIPTION_TYPE":     "the plan's type of the Mac's sign-in; a remote agent's comes from the host's own sign-in (hostserver/plan.go)",
	"CLAUDE_CODE_RATE_LIMIT_TIER":       "the plan's tier of the Mac's sign-in; a remote agent's comes from the host's own sign-in (hostserver/plan.go)",
	"CLAUDE_SECURESTORAGE_CONFIG_DIR":   "a Claude plan's sign-in folder for sandboxes on this Mac; a remote environment's server sets its own (remenvserver/plansignin.go)",
}

var macOnlyFlags = map[string]string{}

func macOnly(name string) (why string, ok bool) {
	if why, ok := macOnlyEnv[name]; ok {
		return why, true
	}
	if remenv.AgentEnvRefused(name) {
		return "the server there sets its own (hosts.AgentEnvRefused)", true
	}
	return "", false
}

func remEnvStartEnv(in agentStartEnvIn) []string {
	var out []string
	for _, kv := range agentStartEnvOf(in).All() {
		name, _, _ := strings.Cut(kv, "=")
		if _, mac := macOnly(name); !mac {
			out = append(out, kv)
		}
	}
	return out
}

func remEnvStartSetup(caps []string, sb core.Sandbox) []string {
	if !slices.Contains(caps, remenvapi.AgentsSetup) {
		return nil
	}
	return slices.Clone(sb.Setup)
}

func (a *App) withSpaceEnv(caps []string, in agentStartEnvIn, start *remenv.AgentSpec) {
	if slices.Contains(caps, remenvapi.AgentsEnv) {
		start.Env = remEnvStartEnv(a.remEnvEnvFacts(in, *start))
	}
	start.Setup = remEnvStartSetup(caps, in.sb)
}

func remEnvStartHello(ctx context.Context, api remenv.API, h core.RemEnv) (remenv.Hello, error) {
	hello, err := api.Hello(ctx)
	if err != nil {
		if linkDropped(api, err) {
			return remenv.Hello{}, err
		}
		return remenv.Hello{}, remEnvStepFailed("bento's server on "+h.Name+" didn't say what it takes, so the agent didn't start without the space's environment", err)
	}
	return hello, nil
}

func startEnvIn(s *sandboxStart, f sandbox.Facts) agentStartEnvIn {
	return agentStartEnvIn{kind: s.kind, agent: s.agentKind(), pane: s.paneID, session: s.sessionID, sb: s.sb, facts: f,
		gets: s.account.AgentGets(), held: s.key.Proxy, noTrack: s.noTrack}
}

func (a *App) remEnvEnvFacts(in agentStartEnvIn, start remenv.AgentSpec) agentStartEnvIn {
	if a.Sandbox.Identity != nil {
		in.facts.UserName, in.facts.UserEmail = a.Sandbox.Identity()
	} else {
		in.facts.UserName, in.facts.UserEmail = inspect.Identity(a.Files)
	}
	in.facts.Git.Linked = true
	in.facts.MacEnv = a.Files.Getenv
	if start.ToolsLock != "" {
		var lock tools.Lock
		if json.Unmarshal([]byte(start.ToolsLock), &lock) == nil {
			in.facts.ToolsAt = map[string]string{}
			for _, n := range start.Tools {
				if p, ok := tools.At(tools.StoreDir, n, lock); ok {
					in.facts.ToolsAt[n] = p
				}
			}
		}
	}
	return in
}

func (a *App) remEnvTask(now time.Time, paneID core.ID, wt core.Worktree, resume bool, ended func(id string, err error)) (mode string, _ func(id string, err error)) {
	sp, _, ok := a.worktreeOf(wt.ID)
	if !ok {
		return "", ended
	}
	a.giveBackTask(paneID, "start it again")
	if resume && !a.keptFor(sp, wt, paneID) {
		return "", ended
	}
	pw, ok := a.pendingWorktreeFor(sp, wt, paneID)
	if !ok {
		return "", ended
	}
	held := &sandboxStart{paneID: paneID, sp: sp, wt: wt, pending: pw, concierge: true}
	a.holdTask(held)
	var once sync.Once
	return pw.mode, func(id string, err error) {
		ended(id, err)
		once.Do(func() {
			a.post(func() {
				if a.sbx.tasks[paneID] != held {
					return
				}
				if err == nil {
					a.taskRan(held)
					a.handOver(a.now(), paneID, pw)
					return
				}
				a.giveBackTask(paneID, "start it again")
			})
		})
	}
}

func (a *App) remEnvEffort(p core.Pane, resume bool) string {
	sp, _, _, ok := a.State.Pane(p.ID)
	if !ok {
		return p.Effort
	}
	cfg, err := a.paneAgentConfig(sp, p, resume)
	if err != nil {
		return p.Effort
	}
	level, _ := paneEffort(p, cfg)
	return level
}
