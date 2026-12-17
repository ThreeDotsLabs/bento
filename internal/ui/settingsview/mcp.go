package settingsview

import (
	"strings"
	"time"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/mcp"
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
		return "MCP calls of " + who + " · " + wt.DisplayName()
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

var mcpLogColumns = [...]unit.Dp{52, 190, 0, 260}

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
	total := 0
	for _, e := range c.Entries {
		if v.agent == "" || e.Agent == string(v.agent) {
			total++
		}
	}
	small := func(f fontStyle, ink kit.Colour, s string) layout.Widget {
		l := u.Label(f.font(), theme.TextSizeNote, ink, s)
		l.MaxLines = 1
		return l.Layout
	}
	cells := func(gtx layout.Context, ws ...layout.Widget) layout.Dimensions {
		children := make([]layout.FlexChild, 0, 2*len(ws))
		for i, w := range ws {
			w, width := w, mcpLogColumns[i]
			if width == 0 {
				children = append(children, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					return w(gtx)
				}))
			} else {
				children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					px := min(gtx.Dp(width), gtx.Constraints.Max.X)
					gtx.Constraints.Min.X, gtx.Constraints.Max.X = px, px
					return w(gtx)
				}))
			}
			if i < len(ws)-1 {
				children = append(children, kit.Hspace(theme.Pad))
			}
		}
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx, children...)
	}
	count := kit.Plural(total, "call", "calls") + " · the last 500 of each agent are kept, until the worktree goes"
	if c.err != nil {
		count = "The log didn't read: " + c.err.Error()
	}
	list := func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.Y = min(gtx.Constraints.Max.Y-gtx.Dp(160), gtx.Dp(460))
		gtx.Constraints.Min.Y = gtx.Constraints.Max.Y
		switch {
		case c.at.IsZero() && c.reading:
			return u.EmptyHint(gtx, "Reading the log…")
		case len(rows) == 0 && v.writesOnly:
			return u.EmptyHint(gtx, "No writes yet: reads are under All.")
		case len(rows) == 0:
			return u.EmptyHint(gtx, "No calls yet. Every call through bento's proxy, or that claude asked about, comes here.")
		}
		return u.MaterialList(gtx, &v.list, len(rows), func(gtx layout.Context, i int) layout.Dimensions {
			e := rows[i]
			row := func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 3, Bottom: 3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					ink := theme.TextDim
					if e.Error != "" && !e.Write {
						ink = theme.Danger
					}
					return cells(gtx,
						small(fontRegular, theme.TextDim, e.At.In(gtx.Now.Location()).Format("15:04")),
						small(fontMedium, theme.Text, e.Server+" · "+e.Tool),
						small(fontRegular, theme.TextDim, e.Args),
						small(fontRegular, ink, McpHappened(e)),
					)
				})
			}
			if e.Card == "" {
				return row(gtx)
			}
			if _, ok := u.State().Card(core.ID(e.Card)); !ok {
				return row(gtx)
			}
			return u.ClickRow(gtx, &v.open[i], "mcp-call:"+e.Card, false, 24, row)
		})
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, u.Area("mcp-calls-count", u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, count).Layout)),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					on := 0
					if v.writesOnly {
						on = 1
					}
					return u.SegmentedSmall(gtx, "mcp-calls-filter", []*widget.Clickable{&v.filter[0], &v.filter[1]}, []string{"All", "Writes only"}, []string{"all", "writes"}, on)
				}),
			)
		}),
		kit.Vspace(10),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X -= gtx.Dp(mcpScrollbar)
			return cells(gtx,
				small(fontMedium, theme.TextDim, "Time"),
				small(fontMedium, theme.TextDim, "Tool"),
				small(fontMedium, theme.TextDim, "Arguments, redacted before saving"),
				small(fontMedium, theme.TextDim, "What happened"),
			)
		}),
		kit.Vspace(4),
		layout.Rigid(kit.Hline(theme.Border)),
		layout.Rigid(list),
		layout.Rigid(kit.Hline(theme.Border)),
		kit.Vspace(8),
		layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Answers are never kept. A write's decision comes from its card; a row whose card is still here opens it.").Layout),
	)
}

const mcpScrollbar unit.Dp = 10

type fontStyle uint8

const (
	fontRegular fontStyle = iota
	fontMedium
)

func (f fontStyle) font() font.Font {
	if f == fontMedium {
		return theme.FontUIMedium
	}
	return theme.FontUI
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
