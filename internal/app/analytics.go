package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"google.golang.org/protobuf/reflect/protoreflect"

	"github.com/ThreeDotsLabs/bento/internal/analytics"
	"github.com/ThreeDotsLabs/bento/internal/analytics/reportnames"
	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/appsettings"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/perf"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/detect"
)

func (a *App) acting(who analytics.Actor) (restore func()) {
	if who == 0 {
		return func() {}
	}
	prev := a.actor
	a.actor = who
	return func() { a.actor = prev }
}

func (a *App) count(f func(*reportpb.Usage)) {
	a.Analytics.CountBy(cmp.Or(a.actor, analytics.Bento), f)
}

func (a *App) actorCtx() context.Context {
	return analytics.WithActor(context.Background(), cmp.Or(a.actor, analytics.Bento))
}

func (a *App) countOf(now time.Time, cmd core.Command) func() {
	switch c := cmd.(type) {
	case core.AgentReady:
		if ag, ok := a.State.Agent(c.AgentID); ok && !ag.Ready {
			return func() { a.reportedIn(now, ag) }
		}
	case core.AgentStartAsks:
		if ag, ok := a.State.Agent(c.AgentID); ok && !ag.Ready && c.What != ag.StartAsks {
			return func() { a.countStartAsk(c.What) }
		}
	case core.MuteNotifications:
		if c != (core.MuteNotifications{}) {
			return a.counting(func(u *reportpb.Usage) { u.Notifications.Muted++ })
		}
	case core.DismissPings:
		return a.counting(func(u *reportpb.Usage) { u.Notifications.AllDismissed++ })
	case core.AddAccount:
		return a.counting(func(u *reportpb.Usage) { u.AgentAccounts.AccountsAdded++ })
	case core.UpdateAccount:
		return a.counting(func(u *reportpb.Usage) { u.AgentAccounts.AccountsEdited++ })
	case core.RemoveAccount:
		return a.counting(func(u *reportpb.Usage) { u.AgentAccounts.AccountsRemoved++ })
	case core.SetBudget, core.StartBudgetWhile:
		return a.counting(func(u *reportpb.Usage) { u.AgentAccounts.Budget.Set++ })
	case core.RemoveBudget, core.EndBudgetWhile:
		return a.counting(func(u *reportpb.Usage) { u.AgentAccounts.Budget.Ended++ })
	case core.RestartOnAccount:
		if !c.Quiet {
			return func() { a.askMoves(c.PaneIDs) }
		}
		return a.counting(func(u *reportpb.Usage) { u.AgentAccounts.AgentMovedToOtherAccount.MovedBack += uint32(len(c.PaneIDs)) })
	case core.SetDefaultAccount:
		if was, _ := a.State.DefaultAccount(c.Agent); was.ID != c.ID {
			return a.counting(func(u *reportpb.Usage) { chosenFrom(u.AgentAccounts.DefaultAccountChanged, c.From) })
		}
	case core.SwitchNewAgents:
		if was, _ := a.State.DefaultAccount(c.Agent); was.ID != c.To {
			return a.counting(func(u *reportpb.Usage) { u.AgentAccounts.DefaultAccountChanged.Balloon++ })
		}
	case core.SetConciergeSettings:
		if c.Settings.Account != a.State.Settings.Concierge.Account {
			return a.counting(func(u *reportpb.Usage) { conciergeChosenFrom(u.AgentAccounts.ConciergeAccountChanged, c.From) })
		}
	case core.AccountRefused:
		return a.counting(func(u *reportpb.Usage) { u.AgentAccounts.AgentMovedToOtherAccount.Failed++ })
	case core.WakeAgents:
		var slept []time.Duration
		for _, id := range c.PaneIDs {
			if ag, ok := a.State.AgentForPane(id); ok && ag.Asleep && !ag.AsleepAt.IsZero() {
				slept = append(slept, now.Sub(ag.AsleepAt))
			}
		}
		return func() {
			for _, d := range slept {
				a.Analytics.Took(d, func(t *reportpb.Timings) *reportpb.Spread { return t.AgentSleptBeforeWoken })
			}
		}
	case core.SelectSpace:
		return a.counting(func(u *reportpb.Usage) { u.Spaces.Selected++ })
	case core.RenameSpace:
		return a.counting(func(u *reportpb.Usage) { u.Spaces.Renamed++ })
	case core.CloseSpace:
		return a.counting(func(u *reportpb.Usage) { u.Spaces.Closed++ })
	case core.MoveAgent:
		var begun func(*reportpb.Usage)
		switch {
		case !a.moveTakesATurn(c.PaneID):
		case c.Now:
			begun = func(u *reportpb.Usage) { u.RemoteEnvironments.MovesBegun.MoveNow++ }
		default:
			begun = func(u *reportpb.Usage) { u.RemoteEnvironments.MovesBegun.WhenTurnEnds++ }
		}
		return a.countingAll(begun, movesByIgnored(c.IgnoredPicked))
	case core.MoveEmptyWorktree:
		return a.countingAll(movesByIgnored(c.IgnoredPicked))
	case core.MoveNow:
		if a.moveWaitsForATurn(c.PaneID) {
			return a.counting(func(u *reportpb.Usage) { u.RemoteEnvironments.MovesToldToGoNow++ })
		}
	case core.StopForMove:
		if _, _, p, ok := a.State.Pane(c.PaneID); ok && p.MoveStop == nil {
			return a.counting(func(u *reportpb.Usage) { u.RemoteEnvironments.StopAndMovePressed++ })
		}
	case core.CancelContinue, core.CancelWorktreeMove, core.CancelRemEnvStart:
		if id, ok := a.cancelledMove(c); ok {
			return func() {
				if a.cancelsCounted[id] {
					return
				}
				if a.cancelsCounted == nil {
					a.cancelsCounted = map[core.ID]bool{}
				}
				a.cancelsCounted[id] = true
				a.count(func(u *reportpb.Usage) { u.RemoteEnvironments.MovesCancelled++ })
			}
		}
	case core.AgentInterrupted:
		was, _ := a.State.Agent(c.AgentID)
		return func() {
			a.count(func(u *reportpb.Usage) { u.Agents.Interrupted++ })
			if ag, ok := a.State.Agent(c.AgentID); ok && was.InTurn() && !ag.InTurn() {
				a.count(func(u *reportpb.Usage) { u.Agents.TurnsInterrupted++ })
			}
		}
	case core.OpenAgentInfo:
		return a.counting(func(u *reportpb.Usage) { u.Agents.InfoOpened++ })
	case core.RenameTab:
		if a.agentTab(c.ID) {
			return a.counting(func(u *reportpb.Usage) { u.Agents.Renamed++ })
		}
	case core.RenamePane:
		if _, _, p, ok := a.State.Pane(c.ID); ok && p.Kind == core.PaneAgent {
			return a.counting(func(u *reportpb.Usage) { u.Agents.Renamed++ })
		}
	case core.SleepAgents:
		if !c.Auto {
			return a.counting(func(u *reportpb.Usage) { u.Agents.PutToSleep.Asked += uint32(len(c.PaneIDs)) })
		}
	case core.AgentPrompted:
		return func() {
			a.Analytics.CountBy(analytics.You, func(u *reportpb.Usage) { u.Agents.PromptsSent++ })
			a.promptedAgent(c.AgentID)
		}
	case core.NoteBlock:
		return func() { a.countBlock(c.Kind) }
	case core.OpenShip, core.ShipWorktree:
		return a.counting(func(u *reportpb.Usage) { u.Shipping.Ship.Opened++ })
	case core.ReviseCard:
		if card, ok := a.State.Card(c.CardID); ok && card.ShipFor() != "" {
			return a.counting(func(u *reportpb.Usage) { u.Shipping.Ship.NotesSentToAgent++ })
		}
	case core.DeleteTreeFiles:
		return a.counting(func(u *reportpb.Usage) { u.Shipping.CommitWindowFiles.Deleted++ })
	case core.HandlePR:
		if c.Sent {
			return a.counting(func(u *reportpb.Usage) { u.CodeHost.PullRequests.SentToAgent++ })
		}
	case core.OpenPR:
		if !c.Quiet {
			return a.counting(func(u *reportpb.Usage) { u.CodeHost.PullRequests.ConversationOpened++ })
		}
	case core.MarkReviewed:
		if c.On {
			return func() { a.Analytics.Reviewed(c.Path) }
		}
	case core.SetMarks:
		return func() {
			for _, m := range c.Marks {
				a.Analytics.Reviewed(m.Path)
			}
		}
	case core.ConciergePrompted:
		return func() { a.Analytics.CountBy(analytics.You, conciergePromptCount(c.Typed)) }
	case core.RemoveWhenMerged:
		if _, wt, ok := a.worktreeOf(c.ID); ok && wt.RemoveOnMerge == nil {
			return a.counting(func(u *reportpb.Usage) { u.Worktrees.Removed.SetToWhenMerged++ })
		}
	case core.Run:
		return a.counting(func(u *reportpb.Usage) { u.Worktrees.RunCommand.Started++ })
	case core.StopRun:
		return a.counting(func(u *reportpb.Usage) { u.Worktrees.RunCommand.Stopped++ })
	case core.SetReviewRule, core.SetReviewSignal, core.ResetReviewRules, core.EditSpaceReview, core.EditSpaceReviews:
		return a.counting(func(u *reportpb.Usage) { u.Approvals.ReviewRulesChanged++ })
	case core.AwaitApproval:
		return a.proposalCount(c.Caller)
	case core.CallerTurnEnded:
		return a.proposalCount(c.Caller)
	}
	if f := a.answerCount(cmd); f != nil {
		return a.counting(f)
	}
	return nil
}

func (a *App) counting(f func(*reportpb.Usage)) func() {
	return func() { a.count(f) }
}

func (a *App) countingAll(fs ...func(*reportpb.Usage)) func() {
	fs = slices.DeleteFunc(fs, func(f func(*reportpb.Usage)) bool { return f == nil })
	if len(fs) == 0 {
		return nil
	}
	return a.counting(func(u *reportpb.Usage) {
		for _, f := range fs {
			f(u)
		}
	})
}

func movesByIgnored(picked *core.IgnoredMode) func(*reportpb.Usage) {
	if picked == nil {
		return nil
	}
	return func(u *reportpb.Usage) {
		switch *picked {
		case core.IgnoredAll:
			u.RemoteEnvironments.MovesByIgnoredFiles.All++
		case core.IgnoredNone:
			u.RemoteEnvironments.MovesByIgnoredFiles.None++
		default:
			u.RemoteEnvironments.MovesByIgnoredFiles.Choose++
		}
	}
}

func callerActor(caller core.ID) analytics.Actor {
	switch {
	case caller == "" || caller == core.CallerConcierge:
		return analytics.Concierge
	case caller == core.CallerStart || core.IsShipCaller(caller):
		return analytics.You
	}
	return analytics.Agents
}

func (a *App) countingRowFailure(actor analytics.Actor, done rowDone) rowDone {
	ctx := analytics.WithActor(context.Background(), actor)
	return func(r rowResult) {
		if r.Err != nil && !r.Cancelled {
			a.Analytics.Error(ctx, r.Err)
		}
		done(r)
	}
}

func (a *App) AnalyticsAllowed(switchOn bool) bool {
	return switchOn && a.AnalyticsOffBy == ""
}

func (a *App) setSharing(on bool) {
	rec := a.Analytics
	if rec == nil {
		return
	}
	on = a.AnalyticsAllowed(on)
	a.background(func() {
		if err := rec.SetSharing(on); err != nil {
			log.Printf("analytics: %v", err)
		}
	})
}

func (a *App) AnalyticsSetup(ctx context.Context) *reportpb.Environment {
	engines := runningEngines(a.sandboxEngines()(ctx))
	var loop *reportpb.Environment
	if err := a.onLoop(ctx, func() { loop = a.AnalyticsOnLoop() }); err != nil {
		return &reportpb.Environment{Setup: &reportpb.Setup{}, Tools: &reportpb.Tools{}, ContainerEngines: engines}
	}
	programs := a.analyticsPrograms()
	programs.ContainerEngines = engines
	return JoinAnalyticsSetup(loop, programs)
}

func (a *App) AnalyticsOnLoop() *reportpb.Environment {
	env := &reportpb.Environment{Setup: setupOf(a.State), Tools: &reportpb.Tools{}}
	env.Setup.RemoteEnvironments, env.Setup.RemoteEnvironmentClasses = remEnvsOf(a.State.Settings.RemEnvs, runtime.NumCPU(), perf.TotalMemory())
	env.Tools.LanguageServers = a.languageServersLocked()
	if ownAgent(a.State.Settings.AgentTypes) {
		env.Agents = []*reportpb.AgentProgram{{Agent: reportpb.Agent_AGENT_OTHER}}
	}
	return env
}

func (a *App) AnalyticsPrograms(ctx context.Context) *reportpb.Environment {
	env := a.analyticsPrograms()
	env.ContainerEngines = runningEngines(a.sandboxEngines()(ctx))
	return env
}

func (a *App) analyticsPrograms() *reportpb.Environment {
	env := &reportpb.Environment{Tools: &reportpb.Tools{}}
	env.Agents = a.agentPrograms()
	env.Tools.GithubCliInstalled = a.findProgram("gh") != ""
	env.Tools.GitlabCliInstalled = a.findProgram("glab") != ""
	env.Tools.Shell = shellOf(a.Files.Getenv("SHELL"))
	return env
}

func (a *App) AnalyticsProgramsFound() (env *reportpb.Environment, known bool) {
	shellEnv, known := a.shellEnv.known()
	env = &reportpb.Environment{Tools: &reportpb.Tools{}}
	for _, p := range agentsOnPath {
		if a.findProgramOn(string(p.kind), shellEnv) != "" {
			env.Agents = append(env.Agents, &reportpb.AgentProgram{Agent: p.agent})
		}
	}
	env.Tools.GithubCliInstalled = a.findProgramOn("gh", shellEnv) != ""
	env.Tools.GitlabCliInstalled = a.findProgramOn("glab", shellEnv) != ""
	env.Tools.Shell = shellOf(a.Files.Getenv("SHELL"))
	return env, known
}

func JoinAnalyticsSetup(loop, programs *reportpb.Environment) *reportpb.Environment {
	env := &reportpb.Environment{Setup: loop.GetSetup(), Tools: &reportpb.Tools{}}
	if env.Setup == nil {
		env.Setup = &reportpb.Setup{}
	}
	if programs != nil {
		env.ContainerEngines = programs.ContainerEngines
		env.Agents = programs.Agents
		env.Tools.GithubCliInstalled = programs.GetTools().GetGithubCliInstalled()
		env.Tools.GitlabCliInstalled = programs.GetTools().GetGitlabCliInstalled()
		env.Tools.Shell = programs.GetTools().GetShell()
	}
	env.Agents = append(slices.Clone(env.Agents), loop.GetAgents()...)
	env.Tools.LanguageServers = loop.GetTools().GetLanguageServers()
	return env
}

func setupOf(s *core.State) *reportpb.Setup {
	worktrees := 0
	for _, sp := range s.Spaces {
		worktrees += len(sp.Worktrees)
	}
	setup := &reportpb.Setup{
		Spaces:     analytics.RoundedDown(uint64(len(s.Spaces))),
		Worktrees:  uint32(worktrees),
		AgentsOpen: uint32(len(s.Agents)),
	}
	setup.AgentAccounts, setup.AgentsUseComputersSignIn = agentAccounts(s.Settings)
	setup.SpaceNetworks = spaceNetworks(s.Spaces)
	return setup
}

func spaceNetworks(spaces []core.Space) []*reportpb.SpaceNetwork {
	kinds := map[core.SandboxType]reportpb.SpaceSandboxKind{core.SandboxNone: reportpb.SpaceSandboxKind_SPACE_SANDBOX_KIND_NONE,
		core.SandboxMac: reportpb.SpaceSandboxKind_SPACE_SANDBOX_KIND_MAC, core.SandboxDocker: reportpb.SpaceSandboxKind_SPACE_SANDBOX_KIND_DOCKER,
		core.SandboxVM: reportpb.SpaceSandboxKind_SPACE_SANDBOX_KIND_VM}
	levels := map[core.NetInternet]reportpb.NetworkInternet{core.InternetEveryPort: reportpb.NetworkInternet_NETWORK_INTERNET_EVERY_PORT,
		core.InternetHTTPS: reportpb.NetworkInternet_NETWORK_INTERNET_HTTPS, core.InternetListed: reportpb.NetworkInternet_NETWORK_INTERNET_LISTED_ADDRESSES}
	type key struct {
		kind   reportpb.SpaceSandboxKind
		preset bool
		parts  core.NetParts
	}
	counts := map[key]uint64{}
	for _, sp := range spaces {
		k := key{kind: kinds[sp.Sandbox.Type], preset: sp.Sandbox.Network == core.NetUnset}
		if sp.Sandbox.Type != core.SandboxNone {
			if p, ok := sp.Sandbox.NetParts(); ok {
				k.parts = p.Normal()
			}
		}
		counts[k]++
	}
	var out []*reportpb.SpaceNetwork
	for k, n := range counts {
		out = append(out, &reportpb.SpaceNetwork{Kind: k.kind, Preset: k.preset, Internet: levels[k.parts.Internet],
			MacPorts: k.parts.MacPorts, LocalNetwork: k.parts.Local, Host: k.parts.Host, Spaces: analytics.RoundedDown(n)})
	}
	slices.SortFunc(out, func(a, b *reportpb.SpaceNetwork) int {
		return cmp.Or(cmp.Compare(a.Kind, b.Kind), cmp.Compare(boolRank(b.Preset), boolRank(a.Preset)), cmp.Compare(a.Internet, b.Internet),
			cmp.Compare(boolRank(a.MacPorts), boolRank(b.MacPorts)), cmp.Compare(boolRank(a.LocalNetwork), boolRank(b.LocalNetwork)), cmp.Compare(boolRank(a.Host), boolRank(b.Host)))
	})
	return out
}

func (a *App) agentPrograms() []*reportpb.AgentProgram {
	var out []*reportpb.AgentProgram
	for _, p := range agentsOnPath {
		if path := a.findProgram(string(p.kind)); path != "" {
			out = append(out, &reportpb.AgentProgram{Agent: p.agent, Version: versionOf(a.programVersion(p.kind, path))})
		}
	}
	return out
}

var agentsOnPath = []struct {
	agent reportpb.Agent
	kind  core.AgentKind
}{
	{reportpb.Agent_AGENT_CLAUDE_CODE, core.AgentClaude},
	{reportpb.Agent_AGENT_CODEX, core.AgentCodex},
	{reportpb.Agent_AGENT_OPENCODE, core.AgentOpencode},
}

func shellOf(path string) reportpb.Shell {
	if path == "" {
		return reportpb.Shell_SHELL_UNSPECIFIED
	}
	if s, ok := shells[filepath.Base(path)]; ok {
		return s
	}
	return reportpb.Shell_SHELL_OTHER
}

func (a *App) languageServersLocked() []*reportpb.LanguageServer {
	a.lang.mu.Lock()
	defer a.lang.mu.Unlock()
	var out []*reportpb.LanguageServer
	for id, b := range a.lang.binaries {
		if b.locating {
			continue
		}
		name, ok := languageServers[id]
		if !ok {
			name = reportpb.LanguageServerName_LANGUAGE_SERVER_NAME_OTHER
		}
		ls := &reportpb.LanguageServer{Name: name, Version: versionOf(b.bin.Version)}
		switch {
		case !b.found && b.err == "":
			ls.Found = reportpb.LanguageServerFound_LANGUAGE_SERVER_FOUND_NOT_FOUND
		case !b.found:
			ls.Found = reportpb.LanguageServerFound_LANGUAGE_SERVER_FOUND_NEEDS_TOOLCHAIN
		case b.bin.Outdated:
			ls.Found = reportpb.LanguageServerFound_LANGUAGE_SERVER_FOUND_TOO_OLD
		case b.bin.Managed:
			ls.Found = reportpb.LanguageServerFound_LANGUAGE_SERVER_FOUND_BENTOS_COPY
		default:
			ls.Found = reportpb.LanguageServerFound_LANGUAGE_SERVER_FOUND_ON_YOUR_PATH
		}
		out = append(out, ls)
	}
	return out
}

var languageServers = map[string]reportpb.LanguageServerName{
	"go":          reportpb.LanguageServerName_LANGUAGE_SERVER_NAME_GOPLS,
	"typescript":  reportpb.LanguageServerName_LANGUAGE_SERVER_NAME_VTSLS,
	"rust":        reportpb.LanguageServerName_LANGUAGE_SERVER_NAME_RUST_ANALYZER,
	"python":      reportpb.LanguageServerName_LANGUAGE_SERVER_NAME_TY,
	"c":           reportpb.LanguageServerName_LANGUAGE_SERVER_NAME_CLANGD,
	"java":        reportpb.LanguageServerName_LANGUAGE_SERVER_NAME_JDTLS,
	"kotlin":      reportpb.LanguageServerName_LANGUAGE_SERVER_NAME_KOTLIN_LSP,
	"csharp":      reportpb.LanguageServerName_LANGUAGE_SERVER_NAME_CSHARP_LS,
	"php":         reportpb.LanguageServerName_LANGUAGE_SERVER_NAME_PHPACTOR,
	"swift":       reportpb.LanguageServerName_LANGUAGE_SERVER_NAME_SOURCEKIT_LSP,
	"shellscript": reportpb.LanguageServerName_LANGUAGE_SERVER_NAME_BASH_LANGUAGE_SERVER,
	"sql":         reportpb.LanguageServerName_LANGUAGE_SERVER_NAME_SQLS,
}

var engines = map[string]reportpb.ContainerEngine{
	"OrbStack":        reportpb.ContainerEngine_CONTAINER_ENGINE_ORBSTACK,
	"Docker Desktop":  reportpb.ContainerEngine_CONTAINER_ENGINE_DOCKER_DESKTOP,
	"Colima":          reportpb.ContainerEngine_CONTAINER_ENGINE_COLIMA,
	"Rancher Desktop": reportpb.ContainerEngine_CONTAINER_ENGINE_RANCHER_DESKTOP,
	"Lima":            reportpb.ContainerEngine_CONTAINER_ENGINE_LIMA,
}

func runningEngines(found []detect.Engine) []reportpb.ContainerEngine {
	var out []reportpb.ContainerEngine
	for _, e := range found {
		if k := engineOf(e); (e.Running || e.Denied) && !slices.Contains(out, k) {
			out = append(out, k)
		}
	}
	return out
}

func engineOf(e detect.Engine) reportpb.ContainerEngine {
	if e.Product == detect.ProductPodman {
		return reportpb.ContainerEngine_CONTAINER_ENGINE_PODMAN
	}
	if k, ok := engines[e.Name]; ok {
		return k
	}
	if e.Product == detect.ProductDockerEngine {
		return reportpb.ContainerEngine_CONTAINER_ENGINE_DOCKER_ENGINE
	}
	return reportpb.ContainerEngine_CONTAINER_ENGINE_OTHER
}

func ownAgent(types []core.AgentType) bool {
	for _, t := range types {
		if t.Provider != "" {
			continue
		}
		if f := strings.Fields(t.Command); len(f) > 0 {
			if w := filepath.Base(f[0]); w != string(core.AgentClaude) && w != string(core.AgentCodex) {
				return true
			}
		}
	}
	return false
}

var shells = map[string]reportpb.Shell{
	"zsh":  reportpb.Shell_SHELL_ZSH,
	"bash": reportpb.Shell_SHELL_BASH,
	"fish": reportpb.Shell_SHELL_FISH,
	"nu":   reportpb.Shell_SHELL_NUSHELL,
}

func agentAccounts(st core.Settings) ([]*reportpb.AgentAccount, bool) {
	type pair struct {
		kind reportpb.AgentAccountKind
		from reportpb.AgentAccountKeyFrom
	}
	seen := map[pair]bool{}
	var out []*reportpb.AgentAccount
	for _, acc := range st.Accounts {
		p := pair{
			cmp.Or(accountKinds[acc.Kind], reportpb.AgentAccountKind_AGENT_ACCOUNT_KIND_OTHER),
			cmp.Or(keysFrom[acc.Way], reportpb.AgentAccountKeyFrom_AGENT_ACCOUNT_KEY_FROM_OTHER),
		}
		if !seen[p] {
			seen[p] = true
			out = append(out, &reportpb.AgentAccount{Kind: p.kind, KeyFrom: p.from})
		}
	}
	return out, len(st.DefaultAccounts) == 0
}

var accountKinds = map[core.AccountKind]reportpb.AgentAccountKind{
	core.AccountPlan:    reportpb.AgentAccountKind_AGENT_ACCOUNT_KIND_PLAN,
	core.AccountAPIKey:  reportpb.AgentAccountKind_AGENT_ACCOUNT_KIND_API_KEY,
	core.AccountGateway: reportpb.AgentAccountKind_AGENT_ACCOUNT_KIND_GATEWAY,
}

var keysFrom = map[core.AccountWay]reportpb.AgentAccountKeyFrom{
	core.WayBrowser:  reportpb.AgentAccountKeyFrom_AGENT_ACCOUNT_KEY_FROM_BROWSER_SIGN_IN,
	core.WayTerminal: reportpb.AgentAccountKeyFrom_AGENT_ACCOUNT_KEY_FROM_TERMINAL_SIGN_IN,
	core.WayPaste:    reportpb.AgentAccountKeyFrom_AGENT_ACCOUNT_KEY_FROM_PASTED,
	core.WayEnv:      reportpb.AgentAccountKeyFrom_AGENT_ACCOUNT_KEY_FROM_SHELL_VARIABLE,
	core.WayScript:   reportpb.AgentAccountKeyFrom_AGENT_ACCOUNT_KEY_FROM_SCRIPT,
	core.WayFile:     reportpb.AgentAccountKeyFrom_AGENT_ACCOUNT_KEY_FROM_FILE,
}

var versionNumbers = regexp.MustCompile(`(\d+)\.(\d+)(?:\.(\d+))?`)

func versionOf(s string) *reportpb.MajorMinor {
	m := versionNumbers.FindStringSubmatch(s)
	if m == nil {
		return nil
	}
	n := func(s string) uint32 {
		v, _ := strconv.ParseUint(s, 10, 32)
		return uint32(v)
	}
	return &reportpb.MajorMinor{Major: n(m[1]), Minor: n(m[2])}
}

func (a *App) AnalyticsSettings(ctx context.Context) *reportpb.SettingsInUse {
	out := &reportpb.SettingsInUse{}
	defaults := core.NewState()
	_ = a.onLoop(ctx, func() {
		m := out.ProtoReflect()
		for _, r := range appsettings.Rows {
			page, field, ok := settingField(m.Descriptor(), r)
			if !ok {
				continue
			}
			v := r.Get(a.State, r.Key)
			if v == r.Get(defaults, r.Key) {
				continue
			}
			value, err := settingValue(field, r.Key, v)
			switch {
			case err == nil:
				m.Mutable(page).Message().Set(field, value)
			case errors.Is(err, errNotAChoice):
				a.Analytics.Bug()
			}
		}
	})
	return out
}

func settingField(md protoreflect.MessageDescriptor, r appsettings.Row) (page, field protoreflect.FieldDescriptor, ok bool) {
	pageField, _ := reportnames.SettingsPage(r.Page)
	page = md.Fields().ByName(protoreflect.Name(pageField))
	if page == nil {
		return nil, nil, false
	}
	field = page.Message().Fields().ByName(protoreflect.Name(reportnames.Setting(r.Key)))
	return page, field, field != nil
}

var errNotAChoice = errors.New("not one of the row's choices")

func settingValue(field protoreflect.FieldDescriptor, key, v string) (protoreflect.Value, error) {
	switch field.Kind() {
	case protoreflect.BoolKind:
		b, err := strconv.ParseBool(v)
		return protoreflect.ValueOfBool(b), err
	case protoreflect.EnumKind:
		ev := reportnames.SettingValueIn(field.Enum(), key, v)
		if ev == nil {
			return protoreflect.Value{}, fmt.Errorf("%s = %q: %w", key, v, errNotAChoice)
		}
		return protoreflect.ValueOfEnum(ev.Number()), nil
	}
	return protoreflect.Value{}, fmt.Errorf("%s: a %s isn't sent", key, field.Kind())
}

func (a *App) askMoves(paneIDs []core.ID) {
	if a.movesAsked == nil {
		a.movesAsked = map[core.ID]analytics.Actor{}
	}
	for _, id := range paneIDs {
		a.movesAsked[id] = cmp.Or(a.actor, analytics.Bento)
	}
}

func (a *App) countMove(ev core.AgentMovedToAccount) {
	actor, ok := a.movesAsked[ev.PaneID]
	delete(a.movesAsked, ev.PaneID)
	if !ok {
		actor = cmp.Or(a.actor, analytics.Bento)
	}
	a.Analytics.CountBy(actor, func(u *reportpb.Usage) { movedFrom(u.AgentAccounts.AgentMovedToOtherAccount.MovedFrom, ev.From) })
}

func movedFrom(m *reportpb.AccountMovedFrom, from core.ChoiceFrom) {
	switch from {
	case core.ChoiceFromUsagePopup:
		m.UsagePopup++
	case core.ChoiceFromMoveThem:
		m.MoveThem++
	case core.ChoiceFromSearch:
		m.Search++
	case core.ChoiceFromTool:
		m.Tool++
	default:
		m.Other++
	}
}

func chosenFrom(c *reportpb.AccountChosenFrom, from core.ChoiceFrom) {
	switch from {
	case core.ChoiceFromUsagePopup:
		c.UsagePopup++
	case core.ChoiceFromSearch:
		c.Search++
	case core.ChoiceFromSettings:
		c.Settings++
	case core.ChoiceFromBalloon:
		c.Balloon++
	default:
		c.Other++
	}
}

func conciergeChosenFrom(c *reportpb.ConciergeAccountChosenFrom, from core.ChoiceFrom) {
	switch from {
	case core.ChoiceFromUsagePopup:
		c.UsagePopup++
	case core.ChoiceFromSettings:
		c.Settings++
	default:
		c.Other++
	}
}

func conciergePromptCount(typed core.TypedMessage) func(*reportpb.Usage) {
	switch typed {
	case core.TypedSetUp:
		return func(u *reportpb.Usage) { u.Concierge.MessagesTyped.SetUp++ }
	case core.TypedSpaceSetUp:
		return func(u *reportpb.Usage) { u.Concierge.MessagesTyped.SpaceSetUp++ }
	case core.TypedStartWork:
		return func(u *reportpb.Usage) { u.Concierge.MessagesTyped.StartWork++ }
	case core.TypedCardAnswer:
		return func(u *reportpb.Usage) { u.Concierge.MessagesTyped.CardAnswer++ }
	case core.TypedSandboxSetUp:
		return func(u *reportpb.Usage) { u.Concierge.MessagesTyped.SandboxSetUp++ }
	case core.TypedNewSpaceSetUp:
		return func(u *reportpb.Usage) { u.Concierge.MessagesTyped.NewSpaceSetUp++ }
	}
	return func(u *reportpb.Usage) { u.Concierge.MessagesSent++ }
}
