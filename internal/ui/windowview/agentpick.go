package windowview

import (
	"fmt"
	"strings"
	"time"

	"gioui.org/layout"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/localcmd"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/search"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type AgentSource interface {
	InstalledAgents() ([]core.FoundAgent, bool)
	RefreshInstalledAgents()
	LookForInstalledAgent()
}

type ModelSource interface {
	DefaultModel(kind core.AgentKind) (model, from string)
}

type ModelReadSource interface {
	DefaultModelRead(kind core.AgentKind) bool
}

type OpencodeModelSource interface {
	OpencodeModels(dir string) ([]core.ListedModel, bool)
}

const AgentsLookEvery = 10 * time.Second

func (u *WindowView) SpaceAgent(sp core.Space) (word, name string) {
	kind := u.State().AgentTypeOf(u.SpaceConfigOf(sp, u.Now()).Agent.Command)
	return kind.Name(), u.State().AgentTypeName(kind)
}

func (u *WindowView) NewAgentTabLabel(sp core.Space) string {
	_, name := u.SpaceAgent(sp)
	return "New " + name + " Tab"
}

func (u *WindowView) OtherAgents(sp core.Space) []core.FoundAgent {
	if u.AgentSrc() == nil {
		return nil
	}
	found, _ := u.AgentSrc().InstalledAgents()
	own, _ := u.SpaceAgent(sp)
	var out []core.FoundAgent
	for _, f := range found {
		if f.Installed() && f.Word != own && u.State().AgentOffered(f.Word) {
			out = append(out, f)
		}
	}
	return out
}

func onMacOnly(sp core.Space, word string) bool {
	return sp.Sandbox.On() && !uiview.SandboxAgentSupported(word, sp.Sandbox.Type)
}

func OtherAgentDetail(sp core.Space, f core.FoundAgent) (detail string, warn bool) {
	if onMacOnly(sp, f.Word) {
		return "with no sandbox: " + uiview.NotInSandbox(f.Name, f.Word, sp.Sandbox.Type), true
	}
	if !f.BuiltIn {
		return "your type · bento sees no status", false
	}
	return f.Name + " session" + sandboxAccounts(sp, f.Word), false
}

func sandboxAccounts(sp core.Space, word string) string {
	if sp.Sandbox.On() && word == string(core.AgentOpencode) {
		return ", on bento's accounts"
	}
	return ""
}

func (u *WindowView) AgentsSpace(sp core.Space, wt core.Worktree) core.Space {
	return u.State().WorktreePlace(wt).AgentsSpace(sp)
}

func (u *WindowView) SpaceAgentDetailAt(sp core.Space, wt core.Worktree) (detail string, warn bool) {
	h, ok := u.State().RemEnv(wt.RemEnv)
	if !ok {
		return u.SpaceAgentDetail(sp)
	}
	word, _ := u.SpaceAgent(sp)
	return "the space's agent, in Docker on " + h.Name + sandboxAccounts(u.AgentsSpace(sp, wt), word), false
}

func (u *WindowView) SpaceAgentDetail(sp core.Space) (detail string, warn bool) {
	word, name := u.SpaceAgent(sp)
	switch {
	case onMacOnly(sp, word):
		return uiview.NotInSandbox(name, word, sp.Sandbox.Type), true
	case sp.Sandbox.On():
		return "the space's agent, in " + sp.Sandbox.Type.Name() + sandboxAccounts(sp, word), false
	}
	return "the space's agent", false
}

func AgentNames(own string, others []core.FoundAgent) string {
	names := []string{own}
	for _, f := range others {
		names = append(names, f.Name)
	}
	return strings.Join(names, ", ")
}

func (u *WindowView) AgentWithItems(sp core.Space, wt core.Worktree, others []core.FoundAgent) []menus.MenuItem {
	_, name := u.SpaceAgent(sp)
	items := []menus.MenuItem{{Id: "agent-with:space", Label: name, Hint: "the space's", Action: func() { u.OpenAgentTab(sp, wt, "", nil) }}}
	for _, f := range others {
		item := menus.MenuItem{Id: "agent-with:" + f.Word, Label: f.Name, Action: func() { u.OpenAgentTab(sp, wt, f.Word, nil) }}
		if onMacOnly(sp, f.Word) {
			item.Label, item.Hint = f.Name+" · no sandbox", "not in "+sp.Sandbox.Type.Name()
		}
		items = append(items, item)
	}
	return items
}

func (u *WindowView) NewAgentTabWith(sp core.Space, wt core.Worktree) (menus.MenuItem, bool) {
	u.LookForAgents()
	others := u.OtherAgents(sp)
	if len(others) == 0 {
		return menus.MenuItem{}, false
	}
	return menus.MenuItem{Id: "new-agent-tab-with", Label: "New Agent Tab with", Sub: u.AgentWithItems(sp, wt, others)}, true
}

func (u *WindowView) OpenAgentTab(sp core.Space, wt core.Worktree, word string, t *core.SandboxType) {
	u.OpenAgentTabAt(NewTabPlace{Sp: sp, Wt: wt}, word, t)
}

func (u *WindowView) OpenAgentTabAt(at NewTabPlace, word string, t *core.SandboxType) {
	sp, wt := at.Sp, at.Wt
	if own, _ := u.SpaceAgent(sp); word == own {
		word = ""
	}
	why := ""
	if word != "" && onMacOnly(u.AgentsSpace(sp, wt), word) {
		none := core.SandboxNone
		t = &none
		why = ": " + uiview.NotInSandbox(u.State().AgentTypeName(u.State().AgentTypeOf(word)), word, sp.Sandbox.Type)
	}
	cmd := core.NewTab{WorktreeID: wt.ID, Kind: core.PaneAgent, Agent: word, Sandbox: t}
	if t == nil {
		u.OpenTab(at, cmd)
		return
	}
	picked := sandbox.Pick(sp.Sandbox, *t, u.State().Sandboxing.UsualNetwork)
	if file, _ := u.RepoFile(sp.Path); !file.Project.On() || sandbox.Rank(picked) >= sandbox.Rank(sp.Sandbox) {
		u.OpenTab(at, cmd)
		return
	}
	if at.Card {
		cmd.Background = true
		u.Overview.ExpectTab(u, cmd.WorktreeID)
	}
	where := "in " + t.Name()
	if *t == core.SandboxNone {
		where = "with no sandbox"
	}
	if word != "" {
		where = u.State().AgentTypeName(u.State().AgentTypeOf(word)) + " " + where
	}
	loses := make([]string, 0, 3)
	for _, l := range u.LooserLines(picked) {
		loses = append(loses, strings.TrimPrefix(l, "· "))
	}
	u.OpenConfirm(uiview.ConfirmSpec{
		Title:   "Open this agent with less isolation?",
		Message: fmt.Sprintf("%s follows its repository's sandbox, which asks for %s. This tab would run %s%s.", sp.Name, sp.Sandbox.Type.Name(), where, why),
		Rows: []uiview.ConfirmRow{
			{Id: "loses", Kind: "Without", Lines: loses, Prose: true},
			{Id: "keeps", Kind: "Keeps", Prose: true, Name: "the repository's file as it is; every other tab of " + sp.Name + " keeps its sandbox"},
		},
		Action: "Open It Anyway",
		Cmd:    cmd,
		Widens: true,
	})
}

func (u *WindowView) SendToNewAgentLabel(wt core.Worktree) string {
	_, name := u.SpaceAgent(u.SpaceOfWorktree(wt.ID))
	return "New " + name + " tab in " + wt.DisplayName()
}

func (u *WindowView) SpaceOfWorktree(id core.ID) core.Space {
	for _, sp := range u.State().Spaces {
		for _, wt := range sp.Worktrees {
			if wt.ID == id {
				return sp
			}
		}
	}
	return core.Space{}
}

func (u *WindowView) newAgentTabInEach(sel []uiview.Selected) menus.MenuItem {
	item := menus.MenuItem{Id: "selection-new-agent-tab", Action: func() { u.newTabInEach(sel, core.PaneAgent) }}
	names := map[string]bool{}
	name := ""
	for _, s := range sel {
		_, name = u.SpaceAgent(s.Sp)
		names[name] = true
	}
	if len(names) == 1 {
		item.Label = "New " + name + " Tab in Each"
		return item
	}
	item.Label, item.Hint = "New Agent Tab in Each", "each space's own agent"
	return item
}

func (u *WindowView) CommandTitle(c localcmd.Call) string {
	if c.Action != localcmd.NewAgent {
		return search.CommandTitle(c)
	}
	if c.Program != "" {
		return "New " + u.State().AgentNameOf(c.Program) + " Tab"
	}
	sp, ok := u.State().SpaceByName(c.Space)
	if !ok {
		sp, _ = u.State().Space(u.State().ActiveSpaceID)
	}
	return u.NewAgentTabLabel(sp)
}

func (u *WindowView) AgentActions() []search.SearchItem {
	sp, ok := u.State().Space(u.State().ActiveSpaceID)
	wt, hasWt := u.State().ActiveWorktree()
	if !ok || !hasWt {
		return nil
	}
	var items []search.SearchItem
	for _, f := range u.OtherAgents(sp) {
		detail, _ := OtherAgentDetail(sp, f)
		items = append(items, search.SearchItem{Kind: search.SearchAction, Id: "action:new-agent-tab-with:" + f.Word, Title: "New " + f.Name + " Tab", Detail: "New Agent Tab · " + detail, Runs: []func(){func() { u.OpenAgentTab(sp, wt, f.Word, nil) }}})
	}
	return items
}

func (u *WindowView) pickedAgentWord(paneID core.ID) string {
	sp, _, p, ok := u.State().Pane(paneID)
	if !ok || p.AgentPick == "" {
		return ""
	}
	if own, _ := u.SpaceAgent(sp); own == p.AgentPick {
		return ""
	}
	return p.AgentPick
}

func (u *WindowView) TabAgentMark(gtx layout.Context, tab core.Tab) layout.Dimensions {
	p, ok := tab.TitlePane()
	if !ok {
		return layout.Dimensions{}
	}
	word := u.pickedAgentWord(p.ID)
	if word == "" || word == tab.Title {
		return layout.Dimensions{}
	}
	return layout.Inset{Left: theme.PadSmall}.Layout(gtx, kit.LabelledBox("tab-agent:"+string(tab.ID),
		u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextFaint, word).Layout))
}

func (u *WindowView) SandboxGapFor(sp core.Space, t core.SandboxType) (string, bool) {
	word, name := u.SpaceAgent(sp)
	if t == core.SandboxNone || uiview.SandboxAgentSupported(word, t) {
		return "", false
	}
	return "not for " + name + ": " + core.SandboxGap(word, t), true
}
