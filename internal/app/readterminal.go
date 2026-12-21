package app

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/agents"
	"github.com/ThreeDotsLabs/bento/internal/concierge"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/oswords"
	"github.com/ThreeDotsLabs/bento/internal/secrets"
)

type terminalArgs struct {
	Agent string `json:"agent"`
	Shell string `json:"shell"`
	Lines int    `json:"lines"`
}

type terminalTarget struct {
	pane      core.ID
	space     core.Space
	worktree  core.Worktree
	agent     *core.Agent
	shellName string
	session   agents.Terminal
	kept      bool
	window    bool
}

func (t terminalTarget) words() string {
	if t.agent != nil {
		return "the terminal of " + cmp.Or(t.agent.Name, "the agent") + " in " + t.worktree.DisplayName()
	}
	if t.window {
		return "the shell " + cmp.Or(t.shellName, "tab") + " in " + oswords.Say(terminalWindowWords)
	}
	return "the shell " + cmp.Or(t.shellName, "tab") + " in " + t.worktree.DisplayName()
}

type terminalOut struct {
	Agent       string   `json:"agent,omitempty"`
	Shell       string   `json:"shell,omitempty"`
	Space       string   `json:"space"`
	Worktree    string   `json:"worktree"`
	Status      string   `json:"status,omitempty"`
	Screen      string   `json:"screen"`
	Before      string   `json:"lines_before_screen,omitempty"`
	BeforeCount int      `json:"lines_before_screen_count,omitempty"`
	Answer      string   `json:"last_answer,omitempty"`
	Hidden      []string `json:"hidden,omitempty"`
	Warning     string   `json:"warning,omitempty"`
	Note        string   `json:"note"`
}

var errTerminalsNone = errors.New("Agents can read terminals is Nothing (" + core.AgentsPlace + "): you read the lists and states of agents and shells (list_agents, list_worktrees), never a screen. Only the user changes it, there; for one command's output they can use Send to claude… on its notice. Say so; don't look for another way to the screen")

var errNotATerminal = errors.New("editor tabs aren't terminals: read the file")

func errReadNotAllowed(t string) error {
	return fmt.Errorf("the user didn't allow it: you don't read %s. Don't try that read again this task; if you need what it shows, ask the user in words", t)
}

func (a *App) readTerminal(ctx context.Context, caller concierge.Caller, raw json.RawMessage) (any, error) {
	var args terminalArgs
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &args); err != nil {
			return nil, err
		}
	}
	lines := args.Lines
	switch {
	case lines <= 0:
		lines = concierge.TerminalLinesDefault
	case lines > concierge.TerminalLinesMax:
		lines = concierge.TerminalLinesMax
	}
	var target terminalTarget
	var refused error
	var asked chan core.MCPAskAnswered
	var askID core.ID
	if err := a.onLoop(ctx, func() {
		if caller.Agent() && caller.Terminals == core.TerminalsNone {
			refused = errTerminalsNone
			return
		}
		sc := a.scopeOf(caller.ID)
		if target, refused = a.terminalTarget(sc, args); refused != nil {
			return
		}
		if !caller.Agent() || a.terminalInReach(sc, caller, target.space.ID) {
			return
		}
		home, _, _, _ := a.State.Pane(caller.ID)
		readTool := core.ReadTerminalTool
		if target.window {
			readTool = core.ReadTerminalWindowTool
		}
		perm := a.State.Permission(core.PermissionCall{Caller: caller.ID, SpaceID: home.ID, Server: core.BentoServer, Tool: readTool, Mark: core.MarkUnknown})
		tool := perm.By.Tool == readTool
		switch {
		case perm.Off() && tool:
			refused = errors.New(core.OffWords(perm, readTool, home.Name))
			return
		case perm.Runs() && (tool || perm.Grant != nil):
			return
		}
		askID, asked = a.askTerminalRead(caller.ID, home, target)
		if asked == nil {
			refused = errors.New("bento could not ask the user about this read")
		}
	}); err != nil {
		return nil, err
	}
	if refused != nil {
		return nil, refused
	}
	if asked != nil {
		if say, ok := concierge.WaitOf(ctx); ok {
			say("Waiting for you in bento: allow the read of " + target.words())
		}
		select {
		case answer := <-asked:
			if answer.Ended || !answer.Allow {
				return nil, errReadNotAllowed(target.words())
			}
		case <-ctx.Done():
			_ = a.onLoop(context.Background(), func() {
				delete(a.mcpRT().asks, askID)
				a.apply(a.now(), core.EndMCPAsks{Caller: caller.ID, ID: askID})
			})
			return nil, ctx.Err()
		case <-a.closing.Done():
			return nil, errClosing
		}
	}
	var hides []terminalHide
	var out terminalOut
	var stopped, unattached string
	if err := a.onLoop(ctx, func() {
		sc := a.scopeOf(caller.ID)
		if target, refused = a.terminalTarget(sc, args); refused != nil {
			return
		}
		hides = a.terminalHides(sc)
		out = terminalOut{Space: target.space.Name, Worktree: target.worktree.DisplayName(), Note: "Read-only: you can't type there. To ask its agent something, send_prompts."}
		if target.window {
			out.Worktree = core.TerminalName
		}
		if ag := target.agent; ag != nil {
			stopped = a.stoppedOrFailedScreen(ag.PaneID)
			out.Agent, out.Status = cmp.Or(ag.Name, string(ag.ID)), ag.Status.String()
			if r := ag.Reply(); ag.Status == core.Done && r.Has() {
				out.Answer = r.Text
			}
		} else {
			out.Shell, out.Note = target.shellName, "Read-only: you can't type there."
		}
		if _, _, p, ok := a.State.Pane(target.pane); ok && p.StartErrorAttach {
			unattached = p.StartError
		}
	}); err != nil {
		return nil, err
	}
	if refused != nil {
		return nil, refused
	}
	if s := target.session; s != nil && target.kept {
		text, above := s.ReadText()
		if strings.TrimSpace(text) == "" && out.Answer == "" {
			return nil, fmt.Errorf("%s isn't running and bento kept no screen of it: there is no screen to read", target.words())
		}
		out.Screen, out.Before, out.BeforeCount = splitScreen(text, above, lines)
		out.Warning = target.words() + " isn't running: this is the screen it left when it stopped, as its tab shows it; it doesn't change until the agent starts again"
	} else if s != nil {
		text, above := s.ReadText()
		out.Screen, out.Before, out.BeforeCount = splitScreen(text, above, lines)
	} else if stopped != "" {
		out.Screen, out.Status = stopped, "start stopped"
	} else if unattached != "" && out.Answer == "" {
		return nil, fmt.Errorf("bento couldn't attach to %s: %s; it may still run", target.words(), unattachedWhy(unattached))
	} else if out.Answer == "" {
		return nil, fmt.Errorf("%s isn't running: there is no screen to read", target.words())
	}
	var hidden []string
	out.Screen, hidden = hideTerminal(out.Screen, hides, hidden)
	out.Before, hidden = hideTerminal(out.Before, hides, hidden)
	out.Answer, hidden = hideTerminal(out.Answer, hides, hidden)
	out.Hidden = hiddenWords(hidden)
	return out, nil
}

func (a *App) terminalTarget(sc toolScope, args terminalArgs) (terminalTarget, error) {
	var t terminalTarget
	known := func(id core.ID) bool { return sc.space == "" || sc.sees(id) }
	switch {
	case strings.TrimSpace(args.Agent) != "":
		var agents []core.Agent
		for _, ag := range a.State.Agents {
			if known(ag.SpaceID) {
				agents = append(agents, ag)
			}
		}
		ag, err := a.findAgentIn(agents, args.Agent)
		if err != nil {
			return t, err
		}
		t.pane, t.agent = ag.PaneID, &ag
	case strings.TrimSpace(args.Shell) != "":
		ref := core.ID(strings.TrimSpace(args.Shell))
		found := false
		for _, sp := range a.State.Spaces {
			if !known(sp.ID) {
				continue
			}
			for _, wt := range sp.Worktrees {
				for _, tab := range wt.Tabs {
					for _, p := range tab.Panes {
						if p.ID != ref && tab.ID != ref {
							continue
						}
						if p.Kind == core.PaneEditor || p.Kind == core.PaneDiff {
							return t, errNotATerminal
						}
						t.pane, t.shellName, found = p.ID, tab.Title, true
					}
				}
			}
		}
		if !found {
			if tab, ok := a.windowTab(ref); ok {
				if err := a.windowRefused(sc); err != nil {
					return t, err
				}
				p := tab.Active()
				if tp, ok := tab.Pane(ref); ok {
					p = tp
				}
				t.pane, t.shellName, t.window = p.ID, tab.Title, true
				if s, ok := a.sessions.lookup(t.pane); ok {
					t.session = s.terminal()
				}
				return t, nil
			}
			return t, fmt.Errorf("no shell %q (list_worktrees names each worktree's shells and the Terminal window's)", ref)
		}
		if ag, ok := a.State.AgentForPane(t.pane); ok {
			t.agent = &ag
		}
	default:
		return t, errors.New("pass agent (from list_agents) or shell (from list_worktrees)")
	}
	sp, wt, p, ok := a.State.Pane(t.pane)
	if !ok {
		return t, errors.New("its tab is gone")
	}
	switch p.Kind {
	case core.PaneAgent, core.PaneShell, core.PaneRun, core.PaneTask:
	case core.PaneEditor, core.PaneDiff:
		return t, errNotATerminal
	default:
		return t, fmt.Errorf("%s tabs aren't terminals", p.Kind)
	}
	t.space, t.worktree = sp, wt
	if s, ok := a.sessions.lookup(t.pane); ok {
		t.session = s.terminal()
	} else if st, ok := a.boot.stills[t.pane]; ok && st != nil {
		t.session, t.kept = st, true
	}
	return t, nil
}

func (a *App) terminalInReach(sc toolScope, caller concierge.Caller, space core.ID) bool {
	if space == "" {
		return false
	}
	home, _, _, ok := a.State.Pane(caller.ID)
	if ok && home.ID == space {
		return true
	}
	return caller.Terminals == core.TerminalsSeen && sc.sees(space)
}

func (a *App) askTerminalRead(caller core.ID, home core.Space, t terminalTarget) (core.ID, chan core.MCPAskAnswered) {
	reach := "Their own space"
	if c := a.conc.caller(caller); c.Terminals == core.TerminalsSeen {
		reach = "Every space they see"
	}
	what := t.words()
	ask := core.MCPAsk{Caller: caller, SpaceID: home.ID, Server: core.BentoServer, Tool: core.ReadTerminalTool,
		Args: "read: " + what, Fields: []core.MCPArg{{Name: "read", Value: what}}, Object: what,
		Description: "Reads the screen and the lines above it, read-only; bento hides the secrets it knows first.",
		Asks:        "Agents can read terminals is " + reach + " in " + core.AgentsPlace + ": " + t.space.Name + " is past it",
		Why:         "bento asks before it reads a terminal past the agent's row", Mark: core.MarkReadOnly, At: a.now()}
	if t.window {
		ask.Tool = core.ReadTerminalWindowTool
		ask.Asks = "it is outside " + cmp.Or(home.Name, "its space") + ": the Terminal window belongs to no space"
		ask.Why = ""
	}
	a.apply(a.now(), core.AskMCPCall{Ask: ask})
	asks := a.State.MCPAsksOf(caller)
	if len(asks) == 0 {
		return "", nil
	}
	id := asks[len(asks)-1].ID
	ch := make(chan core.MCPAskAnswered, 1)
	r := a.mcpRT()
	if r.asks == nil {
		r.asks = map[core.ID]chan core.MCPAskAnswered{}
	}
	r.asks[id] = ch
	return id, ch
}

func splitScreen(text string, above, n int) (screen, before string, count int) {
	lines := strings.Split(text, "\n")
	above = min(max(above, 0), len(lines))
	screen = strings.TrimRight(strings.Join(lines[above:], "\n"), "\n ")
	from := max(above-n, 0)
	return screen, strings.Join(lines[from:above], "\n"), above - from
}

type terminalHide struct {
	value, what string
}

const hideMin = 6

func (a *App) terminalHides(sc toolScope) []terminalHide {
	var out []terminalHide
	add := func(value, what string) {
		if len(strings.TrimSpace(value)) >= hideMin {
			out = append(out, terminalHide{value: value, what: what})
		}
	}
	for _, sp := range a.State.Spaces {
		name := "another space"
		if sc.knows(sp.ID) {
			name = sp.Name
		}
		for _, v := range a.resolver().Known(sp.ID) {
			add(v.Reveal(), "a secret of "+name)
		}
	}
	a.keys.mu.Lock()
	for id, e := range a.keys.cache {
		name := "an account"
		if acc, ok := a.State.Account(id); ok {
			name = "the account " + acc.Name
		}
		add(e.value.Reveal(), "the key of "+name)
	}
	a.keys.mu.Unlock()
	if a.hooks != nil {
		for _, tok := range a.hooks.IssuedTokens() {
			add(tok, "a token of bento")
		}
	}
	slices.SortStableFunc(out, func(x, y terminalHide) int { return len(y.value) - len(x.value) })
	return out
}

func hideTerminal(text string, hides []terminalHide, hidden []string) (string, []string) {
	if text == "" {
		return text, hidden
	}
	for _, h := range hides {
		if n := strings.Count(text, h.value); n > 0 {
			text = strings.ReplaceAll(text, h.value, "[hidden: "+h.what+"]")
			for range n {
				hidden = append(hidden, h.what)
			}
		}
	}
	text, found := secrets.Hide(text, func(f secrets.Finding) string { return "[hidden: " + lookedLike(f) + "]" })
	for _, f := range found {
		hidden = append(hidden, lookedLike(f))
	}
	return text, hidden
}

func lookedLike(f secrets.Finding) string {
	return "what " + strings.ToLower(secrets.Words(f)[:1]) + secrets.Words(f)[1:]
}

func hiddenWords(hidden []string) []string {
	var order []string
	count := map[string]int{}
	for _, h := range hidden {
		if count[h] == 0 {
			order = append(order, h)
		}
		count[h]++
	}
	var out []string
	for _, h := range order {
		if n := count[h]; n > 1 {
			out = append(out, fmt.Sprintf("%s (%d)", h, n))
			continue
		}
		out = append(out, h)
	}
	return out
}

func unattachedWhy(line string) string {
	if strings.HasPrefix(line, "Waiting for Bento's daemon") {
		return "Bento's daemon doesn't answer"
	}
	first, _, _ := strings.Cut(line, ". ")
	return strings.TrimSuffix(first, ".")
}
