package app

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/agents"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/term"
)

func (a *App) anyPane(id core.ID) (core.Pane, bool) {
	_, _, p, ok := a.State.PaneHome(id)
	if !ok {
		return core.Pane{}, false
	}
	return *p, true
}

func (a *App) homeFolder() string {
	home, err := a.Files.UserHomeDir()
	if err != nil || home == "" {
		return a.Files.Getenv("HOME")
	}
	return home
}

func (a *App) terminalWindowShell(paneID core.ID, p core.Pane) agents.Terminal {
	if a.StartTerminal == nil || p.Kind != core.PaneShell || waitsForRetry(p) {
		return nil
	}
	env := append(core.NoTrackEnv(a.State.Settings.AskNotToTrack), a.ExtraEnv...)
	cols, rows := a.startSize(paneID)
	opts := term.Options{Dir: shellStartDir(a.Files, a.homeFolder(), p), Cols: cols, Rows: rows, Env: env, OnOutput: a.OnOutput, Preload: a.loadHistory(paneID)}
	if st, ok := a.shellIntegration(); ok {
		opts.Command, opts.Args = a.shellPath(), st.Args
		opts.Env = append(opts.Env, st.Env...)
	}
	if p.HelperTerm != "" && a.Helper != nil && a.helperRun.silent.Load() {
		return nil
	}
	takes, why := a.helperTakesWhy(sandbox.KindShell, "", "", false, core.Sandbox{})
	inHelper := a.keepsRunning() && !a.helperRun.silent.Load() && takes || a.Helper != nil && p.HelperTerm != ""
	if !inHelper {
		a.noteInBento(paneID, a.inBentoWhy(paneID, takes, why))
	}
	if inHelper {
		if opts.Environ == nil {
			opts.Environ = a.Files.Environ()
		}
		s := a.startHelperShell(paneID, p, opts, nil, "")
		if s == nil {
			return nil
		}
		if p.HelperTerm == "" {
			a.noteStartedLater(paneID)
		}
		sess := &session{term: s, started: a.now(), there: a.helperShellDir(paneID)}
		if p.HelperTerm != "" && p.KeptCmd != nil {
			kept := *p.KeptCmd
			sess.keptCmd = &kept
		}
		a.sessions.put(paneID, sess)
		return s
	}
	s, err := a.StartTerminal(opts)
	if err != nil {
		a.lookDidntStart(paneID, err)
		return nil
	}
	a.noteStartedLater(paneID)
	a.sessions.put(paneID, &session{term: s, started: a.now()})
	return s
}

const terminalWindowWords = "the Terminal window on your Mac"

func (a *App) windowRefused(sc toolScope) error {
	if sc.space == "" {
		return nil
	}
	who, where := "you", "your sandbox"
	if ag, ok := a.State.AgentForPane(sc.pane); ok && ag.Name != "" {
		who = ag.Name
	}
	if sp, _, p, ok := a.State.Pane(sc.pane); ok {
		where = sandboxWords(a.paneSandbox(sp, p).Type)
	}
	space := "its space"
	if sp, ok := a.State.Space(sc.space); ok {
		space = sp.Name
	}
	return fmt.Errorf("refused: %s runs %s and reaches only %s; the Terminal window is on the user's Mac. Ask them to send its output", who, where, space)
}

func isTerminalHome(ref string) bool {
	return strings.EqualFold(strings.TrimSpace(ref), string(core.TerminalHome))
}

func (a *App) windowTab(ref core.ID) (core.Tab, bool) {
	if h, t, ok := a.State.TabHomeOf(ref); ok && h.IsWindow() {
		return *t, true
	}
	if t, ok := a.State.TabOfPane(ref); ok && a.State.InTerminalWindow(ref) {
		return t, true
	}
	return core.Tab{}, false
}

func (a *App) terminalTabRow(sc toolScope, row core.ApprovalItem, p map[string]string, what string) (core.ApprovalItem, error) {
	if err := a.windowRefused(sc); err != nil {
		return row, err
	}
	if what != core.TabShell {
		return row, errors.New("the Terminal window holds shells only: open an agent in a worktree")
	}
	for _, k := range []string{core.TabParamAgent, core.TabParamSandbox} {
		if p[k] != "" {
			return row, fmt.Errorf("%s is for an agent tab, not a shell", k)
		}
	}
	if p[core.TabParamInSandbox] != "" {
		return row, errors.New("in_sandbox is for a worktree's shell: the Terminal window's has no space's sandbox")
	}
	dir := strings.Trim(filepath.ToSlash(filepath.Clean("/"+p[core.TabParamDir])), "/")
	place := core.TerminalName + " · ~"
	if dir != "" {
		full := filepath.Join(a.homeFolder(), filepath.FromSlash(dir))
		if st, err := a.Files.Stat(full); err != nil || !st.IsDir() {
			return row, fmt.Errorf("%s is no folder of your home folder", dir)
		}
		place += "/" + dir
	}
	p[core.TabParamWorktree], p[core.TabParamDir] = string(core.TerminalHome), dir
	p[core.HandParamWhere] = place + " · a shell on your Mac, as you"
	row.Title, row.Verb = "Open a shell in the Terminal window", "Open Shell"
	if cmd := p[core.TabParamCommand]; cmd != "" {
		if strings.ContainsAny(cmd, "\r\n") {
			return row, errors.New("command is one line: it is typed at the prompt and not run, so a line break would run it")
		}
		row.Facts = append(row.Facts, core.RowFact{Kind: core.FactWaits, Text: "Typed at its prompt, not run: it runs only when you press " + core.ReturnKey() + " there"})
		row.Editable = []string{core.TabParamCommand}
	}
	if agentCaller(sc) {
		p[core.ParamReach] = core.ReachOutside
	}
	return row, nil
}

func (a *App) executeTerminalTab(now time.Time, it core.ApprovalItem, done rowDone) {
	p := it.Params
	before := tabIDsOf(a.State.Terminal.Tabs)
	c := core.NewTab{Home: core.TerminalHome, Kind: core.PaneShell, Background: p["open"] != "true"}
	if d := p[core.TabParamDir]; d != "" {
		c.Dir = filepath.Join(a.homeFolder(), filepath.FromSlash(d))
	}
	if err := a.Dispatch(now, c); err != nil {
		done.onErr(err)
		return
	}
	var opened core.Tab
	for _, t := range a.State.Terminal.Tabs {
		if !slices.Contains(before, t.ID) {
			opened = t
		}
	}
	if len(opened.Panes) == 0 {
		done.onErr(errors.New("the shell didn't open"))
		return
	}
	out := map[string]string{"tab": string(opened.ID), "shell": string(opened.Panes[0].ID)}
	note := "opened “" + opened.Title + "” in the Terminal window"
	if text := p[core.TabParamCommand]; text != "" {
		if a.typeAtPrompt(a.now(), opened.Panes[0].ID, text) {
			note += ", “" + text + "” typed at its prompt, not run"
		}
	}
	done(rowResult{Out: out, Note: note})
}

func tabIDsOf(tabs []core.Tab) []core.ID {
	out := make([]core.ID, 0, len(tabs))
	for _, t := range tabs {
		out = append(out, t.ID)
	}
	return out
}

func (a *App) terminalWindowOut() worktreeOut {
	w := worktreeOut{ID: core.TerminalHome, Space: core.TerminalName, Path: "~", Agents: []agentOut{}, Place: core.ThisMac}
	for _, tab := range a.State.Terminal.Tabs {
		for _, p := range tab.Panes {
			w.Shells = append(w.Shells, shellOut{Shell: p.ID, Title: tab.Title})
		}
	}
	return w
}
