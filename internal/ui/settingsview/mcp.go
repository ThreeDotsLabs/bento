package settingsview

import (
	"io"
	"strconv"
	"strings"
	"time"

	"gioui.org/io/clipboard"
	"gioui.org/layout"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/mcp"
	"github.com/ThreeDotsLabs/bento/internal/ui/asksheet"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/search"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type MCPSource interface {
	MCPTools(url string) []mcp.Tool
	MCPCredential(url string) (mcp.CredentialInfo, bool)
	ReadMCPCalls(worktree core.ID, done func([]mcp.Entry, error))
	SignInMCP(url string)
	MCPSignIn(url string) mcp.SignInRun
	CancelMCPSignIn(url string)
	PasteMCPKey(url, key string)
	SignOutMCPServer(url string)
	MCPSignInApp(url string) mcp.AppAsk
	SignInMCPWith(url string, app mcp.App)
	KeepMCPApp(url string, app mcp.App)
	MCPGoogleClients(chosen string) mcp.GoogleClients
	MCPSpacePlan(space core.ID) (mcp.SpacePlan, bool)
	RefreshMCPSpacePlan(space core.ID)
	ListMCPTools(space core.ID, server string)
	MCPListing(url string) bool
	MCPListingSince(url string) time.Time
	MCPServerFacts(worktree core.ID, name, hash string) (mcp.ServerFacts, bool)
	ReadMCPServerFacts(space, worktree core.ID, use core.MCPServerUse)
	MCPReach(url string) (mcp.Reach, bool)
	CheckMCPServer(url string)
	MCPChecking(url string) bool
	MCPKeyRefused(url string) (mcp.KeyRefused, bool)
	MCPToolRows(space core.ID, x mcp.Use) []mcp.ToolRow
	MCPServerCounts(space core.ID, x mcp.Use) (runs, asks, off int)
	MCPToolsGen() uint64
	MCPOldSignIns() ([]mcp.OldSignIn, bool)
	RefreshMCPOldSignIns()
	RemoveMCPOldSignIn(key string)
}

func (u *SettingsView) SetMCPSource(s MCPSource) { u.McpSrc = s }

type McpViews struct {
	calls         map[core.ID]*mcpCalls
	log           mcpLogView
	notNowRestart map[string]bool
	SignIns       map[string]*uiview.SignInControls
	apps          map[string]*ownAppFields
}

type mcpCalls struct {
	Entries []mcp.Entry
	err     error
	at      time.Time
	reading bool
}

const mcpCallsFresh = 5 * time.Second

func (u *SettingsView) CallsOf(wt core.ID, now time.Time) *mcpCalls {
	v := &u.Mcpv
	if v.calls == nil {
		v.calls = map[core.ID]*mcpCalls{}
	}
	c, ok := v.calls[wt]
	if !ok {
		c = &mcpCalls{}
		v.calls[wt] = c
	}
	if u.McpSrc != nil && !c.reading && now.Sub(c.at) > mcpCallsFresh {
		c.reading = true
		u.McpSrc.ReadMCPCalls(wt, func(e []mcp.Entry, err error) {
			c.Entries, c.err, c.at, c.reading = e, err, time.Now(), false
		})
	}
	if c.reading {
		u.WakeAt(now.Add(mcpCallsFresh))
	}
	return c
}

func mcpSummary(uses []core.MCPServerUse) string {
	plan := make([]mcp.Use, len(uses))
	for i, x := range uses {
		plan[i].Route, plan[i].Why = mcp.Route(x.Route), x.Why
	}
	return mcp.Summary(plan)
}

const mcpStepName = "MCP servers"

func McpHappened(e mcp.Entry) string {
	var w string
	switch {
	case e.Write && e.Decision != "":
		w = e.Decision
		if w == mcp.DecisionRejected {
			w = "not allowed"
		}
		if !e.OK && e.Error != "" && e.Error != e.Decision {
			w += " · " + e.Error
		}
	case e.Error != "":
		w = "error · " + e.Error
	case e.Write:
		w = "ok"
	default:
		w = "read · ok"
	}
	if e.Via == mcp.ViaAsk {
		w += " · asked by claude"
	}
	return w
}

func askedConnectors(lines []core.CommandLine) int {
	n := 0
	for _, l := range lines {
		if l.Depth == 2 && strings.HasPrefix(l.Text, "mcp__"+core.ClaudeAIPrefix) {
			n++
		}
	}
	return n
}

func withMCPStep(pane core.Pane, steps []core.StartStep) []core.StartStep {
	if pane.Kind != core.PaneAgent || pane.MCP == nil {
		return steps
	}
	detail := mcpSummary(pane.MCP)
	if n := askedConnectors(pane.Started); n > 0 {
		detail += " · " + kit.Plural(n, "claude.ai connector", "claude.ai connectors") + ", asked by claude"
	}
	return append(steps, core.StartStep{Name: mcpStepName, State: core.StepDone, Detail: detail})
}

func (u *SettingsView) PaneAgentName(p core.Pane) string {
	if ag, ok := u.State().AgentForPane(p.ID); ok {
		return ag.Name
	}
	return ""
}

type mcpLogView struct {
	worktree, agent core.ID
	writesOnly      bool
	filter          [2]widget.Clickable
	list            widget.List
	shown           []mcp.Entry
	builtAt         time.Time
	builtW          bool
	open            []widget.Clickable
	copy            widget.Clickable
}

func (u *SettingsView) OpenMCPCalls(wt, agent core.ID) {
	u.Mcpv.log = mcpLogView{worktree: wt, agent: agent}
	u.Mcpv.log.list.Axis = layout.Vertical
	d := u.NewDialog(uiview.DialogMCPCalls, wt)
	d.SetHeading(u.mcpLogTitle())
	u.SetDialog(d)
}

func (u *SettingsView) mcpLogTitle() string {
	v := &u.Mcpv.log
	who := "agents"
	if ag, ok := u.State().AgentForPane(v.agent); ok {
		who = ag.Name
	}
	if wt, ok := u.State().Worktree(v.worktree); ok {
		return "MCP calls of " + who + " in " + wt.DisplayName()
	}
	return "MCP calls of " + who
}

func (v *mcpLogView) rows(c *mcpCalls) []mcp.Entry {
	if v.builtAt.Equal(c.at) && v.builtW == v.writesOnly && v.shown != nil {
		return v.shown
	}
	v.shown = v.shown[:0]
	for i := len(c.Entries) - 1; i >= 0; i-- {
		e := c.Entries[i]
		if v.agent != "" && e.Agent != string(v.agent) || v.writesOnly && !e.Write {
			continue
		}
		v.shown = append(v.shown, e)
	}
	if v.shown == nil {
		v.shown = []mcp.Entry{}
	}
	v.builtAt, v.builtW = c.at, v.writesOnly
	if len(v.open) < len(v.shown) {
		v.open = make([]widget.Clickable, len(v.shown))
	}
	return v.shown
}

var mcpLogCols = []Col{{Head: "When", W: 48}, {Head: "Server", W: 100}, {Head: "Tool", W: 150}, {Head: "With", Flex: 1}, {Head: "Outcome", W: 168}}

func mcpOutcomeInk(e mcp.Entry) kit.Colour {
	switch {
	case e.Write && e.Decision == mcp.DecisionRejected, e.Error != "" && e.Error != e.Decision:
		return theme.Danger
	case e.Write && e.Decision != "" && !e.OK:
		return theme.Batch
	case e.Write:
		return theme.Text
	}
	return theme.TextDim
}

func (u *SettingsView) McpCallsSays() string {
	v := &u.Mcpv.log
	c := u.CallsOf(v.worktree, u.Now())
	if c.err != nil {
		return "The log didn't read: " + c.err.Error()
	}
	total := 0
	for _, e := range c.Entries {
		if v.agent == "" || e.Agent == string(v.agent) {
			total++
		}
	}
	if n := len(v.rows(c)); n != total {
		return strconv.Itoa(n) + " of " + kit.Plural(total, "call", "calls") + "."
	}
	return kit.Plural(total, "call", "calls") + "."
}

func (u *SettingsView) McpCallsCopy(gtx layout.Context) layout.Dimensions {
	v := &u.Mcpv.log
	if v.copy.Clicked(gtx) {
		var b strings.Builder
		for _, e := range v.shown {
			b.WriteString(strings.Join([]string{e.At.In(gtx.Now.Location()).Format("2006-01-02 15:04:05"), e.Server, e.Tool, e.Args, McpHappened(e)}, "\t") + "\n")
		}
		gtx.Execute(clipboard.WriteCmd{Type: "text/plain", Data: io.NopCloser(strings.NewReader(b.String()))})
	}
	return asksheet.FootButton(u.MenusOf(), asksheet.Button{Click: &v.copy, ID: "btn:mcp-calls-copy", Label: "Copy All"})(gtx)
}

func (u *SettingsView) McpCallsBody(gtx layout.Context) layout.Dimensions {
	v := &u.Mcpv.log
	for i := range v.filter {
		if v.filter[i].Clicked(gtx) {
			v.writesOnly = i == 1
		}
	}
	c := u.CallsOf(v.worktree, gtx.Now)
	rows := v.rows(c)
	for i := range rows {
		if i < len(v.open) && v.open[i].Clicked(gtx) && rows[i].Card != "" {
			if card, ok := u.State().Card(core.ID(rows[i].Card)); ok {
				u.CloseDialog()
				u.GoToCard(card)
				return layout.Dimensions{}
			}
		}
	}
	empty := ""
	switch {
	case c.at.IsZero() && c.reading:
		empty = "Reading the log…"
	case len(rows) == 0 && v.writesOnly:
		empty = "No writes yet: reads are under All."
	case len(rows) == 0:
		empty = "No calls yet. Every call through bento's proxy, or that claude asked about, comes here."
	}
	on := 0
	if v.writesOnly {
		on = 1
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = 0
			return u.Segmented(gtx, "mcp-calls-filter", []*widget.Clickable{&v.filter[0], &v.filter[1]}, []string{"All", "Writes only"}, []string{"all", "writes"}, on)
		}),
		kit.Vspace(12),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.Y = min(max(0, gtx.Constraints.Max.Y-gtx.Dp(56)), gtx.Dp(460))
			if empty != "" {
				return asksheet.Group(gtx, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.Y = gtx.Dp(72)
					return u.EmptyHint(gtx, empty)
				})
			}
			return asksheet.Group(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.tableHeads(gtx, mcpLogCols) }),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.OverlayList(gtx, &v.list, len(rows), func(gtx layout.Context, i int) layout.Dimensions {
							return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
								layout.Rigid(func(gtx layout.Context) layout.Dimensions { return asksheet.Hair(gtx, false) }),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.mcpCallRow(gtx, i, rows[i]) }),
							)
						})
					}),
				)
			})
		}),
		kit.Vspace(8),
		layout.Rigid(u.Area("mcp-calls-count", u.NoteColour("bento takes keys out before it writes a call down, and never keeps the answers. The last 500 calls of each agent stay until the worktree goes. A row whose card is still here opens that card.", theme.TextDim))),
	)
}

func (u *SettingsView) mcpCallRow(gtx layout.Context, i int, e mcp.Entry) layout.Dimensions {
	cells := []string{e.At.In(gtx.Now.Location()).Format("15:04"), e.Server, e.Tool, e.Args, uiview.UpperFirst(McpHappened(e))}
	row := func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: 3, Bottom: 3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return tableLine(gtx, mcpLogCols, 24, nil, func(gtx layout.Context, i int) layout.Dimensions {
				ink := theme.Text
				switch i {
				case 0, 3:
					ink = theme.TextDim
				case 4:
					ink = mcpOutcomeInk(e)
				}
				l := u.Label(theme.FontUI, theme.TextSizeNote, ink, cells[i])
				l.MaxLines, l.LineHeightScale = 0, theme.Leading
				return l.Layout(gtx)
			})
		})
	}
	if _, ok := u.State().Card(core.ID(e.Card)); e.Card == "" || !ok {
		return row(gtx)
	}
	return u.RingedRow(gtx, &u.Mcpv.log.open[i], false, func(gtx layout.Context) layout.Dimensions {
		return u.Mcpv.log.open[i].Layout(gtx, kit.Labelled("mcp-call:"+e.Card, row))
	})
}

func (u *SettingsView) McpActions() []search.SearchItem {
	out := []search.SearchItem{
		{Kind: search.SearchAction, Id: "action:settings-mcp", Title: "MCP Sign-ins Settings", Detail: "Settings › MCP Sign-ins: what bento keeps for each server", About: "mcp sign in keys keychain", Runs: []func(){func() {
			u.OpenSettingsAt(uiview.PageMCP)
		}}},
	}
	if sp, ok := u.State().Space(u.State().ActiveSpaceID); ok {
		out = append(out, search.SearchItem{Kind: search.SearchAction, Id: "action:settings-github", Title: "GitHub Reads of " + sp.Name, Detail: uiview.SpaceSettingsName(sp) + " › GitHub: what its agents may read, per repository and area", About: "github grants read access repos", Runs: []func(){func() {
			u.OpenSpaceSettingsOn(sp, uiview.SpaceTabGitHub)
		}}})
	}
	out = append(out, u.spaceMCPSearch()...)
	ag, _, ok := u.ActiveAgent()
	if ok && u.McpSrc != nil {
		out = append(out, search.SearchItem{Kind: search.SearchAction, Id: "action:mcp-calls", Title: "Show MCP Calls of This Agent", Detail: "every call through bento's proxy, or that claude asked about", Runs: []func(){func() {
			u.OpenMCPCalls(ag.WorktreeID, ag.PaneID)
		}}})
	}
	return out
}
