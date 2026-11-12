package ui

import (
	"fmt"
	"strings"
	"time"

	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/localcmd"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/spaceconfig"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type AgentSource interface {
	InstalledAgents() ([]core.FoundAgent, bool)
	RefreshInstalledAgents()
}

func (u *UI) SetAgentSource(s AgentSource) { u.agentSrc = s }

const agentsLookEvery = 10 * time.Second

func (u *UI) lookForAgents() {
	if u.agentSrc == nil || !u.agentsLooked.IsZero() && u.now.Sub(u.agentsLooked) < agentsLookEvery {
		return
	}
	u.agentsLooked = u.now
	u.agentSrc.RefreshInstalledAgents()
}

func (u *UI) spaceConfigOf(sp core.Space, now time.Time) spaceconfig.Config {
	if u.spaceConfig == nil || sp.Path == "" {
		return spaceconfig.Config{}
	}
	if u.spaceCfgCache == nil {
		u.spaceCfgCache = map[string]cachedSpaceConfig{}
	}
	c, ok := u.spaceCfgCache[sp.Path]
	if c.read == nil && (!ok || now.Sub(c.at) > spaceConfigTTL) {
		c.read = u.readSpaceConfig(sp.Path)
		if !ok {
			c = takeSpaceConfig(c, now, time.After(spaceConfigFirstWait))
		}
	}
	if c.read != nil {
		c = takeSpaceConfig(c, now, nil)
	}
	if c.read != nil {
		u.wakeAt(now.Add(40 * time.Millisecond))
	}
	u.spaceCfgCache[sp.Path] = c
	return c.cfg
}

const spaceConfigFirstWait = 2 * time.Millisecond

func (u *UI) readSpaceConfig(root string) chan spaceconfig.Config {
	ch := make(chan spaceconfig.Config, 1)
	src := u.spaceConfig
	read := func() {
		cfg, _ := src.SpaceConfig(root)
		ch <- cfg
	}
	if u.spaceCfgReads == nil {
		read()
	} else {
		u.spaceCfgReads(read)
	}
	return ch
}

func takeSpaceConfig(c cachedSpaceConfig, now time.Time, wait <-chan time.Time) cachedSpaceConfig {
	if wait == nil {
		select {
		case cfg := <-c.read:
			return cachedSpaceConfig{cfg: cfg, at: now}
		default:
			return c
		}
	}
	select {
	case cfg := <-c.read:
		return cachedSpaceConfig{cfg: cfg, at: now}
	case <-wait:
		return c
	}
}

func (u *UI) SetSpaceConfigReads(run func(read func())) { u.spaceCfgReads = run }

func (u *UI) spaceAgent(sp core.Space) (word, name string) {
	kind := u.state.AgentTypeOf(u.spaceConfigOf(sp, u.now).Agent.Command)
	return kind.Name(), u.state.AgentTypeName(kind)
}

func (u *UI) newAgentTabLabel(sp core.Space) string {
	_, name := u.spaceAgent(sp)
	return "New " + name + " Tab"
}

func (u *UI) otherAgents(sp core.Space) []core.FoundAgent {
	if u.agentSrc == nil {
		return nil
	}
	found, _ := u.agentSrc.InstalledAgents()
	own, _ := u.spaceAgent(sp)
	var out []core.FoundAgent
	for _, f := range found {
		if f.Installed() && f.Word != own && u.state.AgentOffered(f.Word) {
			out = append(out, f)
		}
	}
	return out
}

func onMacOnly(sp core.Space, word string) bool {
	return sp.Sandbox.On() && !sandboxAgentSupported(word)
}

func sandboxAgentSupported(word string) bool {
	return word == string(core.AgentClaude) || word == string(core.AgentCodex)
}

func otherAgentDetail(sp core.Space, f core.FoundAgent) (detail string, warn bool) {
	if onMacOnly(sp, f.Word) {
		return "with no sandbox: " + notInSandboxYet(f.Name), true
	}
	if !f.BuiltIn {
		return "your type · bento sees no status", false
	}
	return f.Name + " session", false
}

func notInSandboxYet(name string) string {
	return name + " doesn't run in a sandbox yet"
}

func (u *UI) spaceAgentDetail(sp core.Space) (detail string, warn bool) {
	word, name := u.spaceAgent(sp)
	switch {
	case onMacOnly(sp, word):
		return notInSandboxYet(name) + " (planned)", true
	case sp.Sandbox.On():
		return "the space's agent, in " + sp.Sandbox.Type.Name(), false
	}
	return "the space's agent", false
}

func agentNames(own string, others []core.FoundAgent) string {
	names := []string{own}
	for _, f := range others {
		names = append(names, f.Name)
	}
	return strings.Join(names, ", ")
}

func (u *UI) agentWithItems(sp core.Space, wt core.Worktree, others []core.FoundAgent) []menuItem {
	_, name := u.spaceAgent(sp)
	items := []menuItem{{id: "agent-with:space", label: name, hint: "the space's", ticked: true, action: func() { u.openAgentTab(sp, wt, "", nil) }}}
	for _, f := range others {
		item := menuItem{id: "agent-with:" + f.Word, label: f.Name, action: func() { u.openAgentTab(sp, wt, f.Word, nil) }}
		if onMacOnly(sp, f.Word) {
			item.label, item.hint = f.Name+" · no sandbox", "not in a sandbox yet"
		}
		items = append(items, item)
	}
	return items
}

func (u *UI) newAgentTabWith(sp core.Space, wt core.Worktree) (menuItem, bool) {
	u.lookForAgents()
	others := u.otherAgents(sp)
	if len(others) == 0 {
		return menuItem{}, false
	}
	return menuItem{id: "new-agent-tab-with", label: "New Agent Tab with", sub: u.agentWithItems(sp, wt, others)}, true
}

func (u *UI) openAgentTab(sp core.Space, wt core.Worktree, word string, t *core.SandboxType) {
	u.openAgentTabAt(newTabPlace{sp: sp, wt: wt}, word, t)
}

func (u *UI) openAgentTabAt(at newTabPlace, word string, t *core.SandboxType) {
	sp, wt := at.sp, at.wt
	if own, _ := u.spaceAgent(sp); word == own {
		word = ""
	}
	why := ""
	if word != "" && onMacOnly(sp, word) {
		none := core.SandboxNone
		t = &none
		why = ": " + notInSandboxYet(u.state.AgentTypeName(u.state.AgentTypeOf(word)))
	}
	cmd := core.NewTab{WorktreeID: wt.ID, Kind: core.PaneAgent, Agent: word, Sandbox: t}
	if t == nil {
		u.openTab(at, cmd)
		return
	}
	picked := sandbox.Pick(sp.Sandbox, *t, u.state.Sandboxing.UsualNetwork)
	if file, _ := u.repoFile(sp.Path); !file.Project.On() || sandbox.Rank(picked) >= sandbox.Rank(sp.Sandbox) {
		u.openTab(at, cmd)
		return
	}
	if at.card {
		cmd.Background = true
		u.overview.expectTab(u, cmd.WorktreeID)
	}
	where := "in " + t.Name()
	if *t == core.SandboxNone {
		where = "with no sandbox"
	}
	if word != "" {
		where = u.state.AgentTypeName(u.state.AgentTypeOf(word)) + " " + where
	}
	u.openConfirm(confirmSpec{
		title: "Open this agent with less isolation?",
		message: fmt.Sprintf("%s follows its repository's sandbox, which asks for %s. This tab would run %s%s.\n\n%s\n\nThe repository's file is not changed, and every other tab of the space keeps its sandbox.",
			sp.Name, sp.Sandbox.Type.Name(), where, why, strings.Join(u.looserLines(picked), "\n")),
		action: "Open It Anyway",
		cmd:    cmd,
	})
}

func (u *UI) sendToNewAgentLabel(wt core.Worktree) string {
	_, name := u.spaceAgent(u.spaceOfWorktree(wt.ID))
	return "New " + name + " tab in " + wt.DisplayName()
}

func (u *UI) spaceOfWorktree(id core.ID) core.Space {
	for _, sp := range u.state.Spaces {
		for _, wt := range sp.Worktrees {
			if wt.ID == id {
				return sp
			}
		}
	}
	return core.Space{}
}

func (u *UI) newAgentTabInEach(sel []selected) menuItem {
	item := menuItem{id: "selection-new-agent-tab", action: func() { u.newTabInEach(sel, core.PaneAgent) }}
	names := map[string]bool{}
	name := ""
	for _, s := range sel {
		_, name = u.spaceAgent(s.sp)
		names[name] = true
	}
	if len(names) == 1 {
		item.label = "New " + name + " Tab in Each"
		return item
	}
	item.label, item.hint = "New Agent Tab in Each", "each space's own agent"
	return item
}

func (u *UI) commandTitle(c localcmd.Call) string {
	if c.Action != localcmd.NewAgent {
		return commandTitle(c)
	}
	sp, ok := u.state.SpaceByName(c.Space)
	if !ok {
		sp, _ = u.state.Space(u.state.ActiveSpaceID)
	}
	return u.newAgentTabLabel(sp)
}

func (u *UI) agentActions() []searchItem {
	sp, ok := u.state.Space(u.state.ActiveSpaceID)
	wt, hasWt := u.state.ActiveWorktree()
	if !ok || !hasWt {
		return nil
	}
	var items []searchItem
	for _, f := range u.otherAgents(sp) {
		detail, _ := otherAgentDetail(sp, f)
		items = append(items, searchItem{kind: searchAction, id: "action:new-agent-tab-with:" + f.Word, title: "New " + f.Name + " Tab", detail: "New Agent Tab · " + detail, runs: []func(){func() { u.openAgentTab(sp, wt, f.Word, nil) }}})
	}
	return items
}

func (u *UI) pickedAgentWord(paneID core.ID) string {
	sp, _, p, ok := u.state.Pane(paneID)
	if !ok || p.AgentPick == "" {
		return ""
	}
	if own, _ := u.spaceAgent(sp); own == p.AgentPick {
		return ""
	}
	return p.AgentPick
}

func (u *UI) tabAgentMark(gtx layout.Context, tab core.Tab) layout.Dimensions {
	p, ok := tab.TitlePane()
	if !ok {
		return layout.Dimensions{}
	}
	word := u.pickedAgentWord(p.ID)
	if word == "" {
		return layout.Dimensions{}
	}
	return layout.Inset{Left: theme.PadSmall}.Layout(gtx, labelledBox("tab-agent:"+string(tab.ID),
		u.label(theme.FontMono, theme.TextSizeSmall, theme.TextFaint, word).Layout))
}

func (u *UI) sandboxPlannedFor(sp core.Space, t core.SandboxType) (string, bool) {
	word, name := u.spaceAgent(sp)
	if t == core.SandboxNone || sandboxAgentSupported(word) {
		return "", false
	}
	return "not for " + name + " yet (planned)", true
}
