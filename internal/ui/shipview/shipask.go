package shipview

import (
	"fmt"
	"strings"
	"time"

	"gioui.org/io/event"
	"gioui.org/layout"
	"gioui.org/text"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/oswords"
	"github.com/ThreeDotsLabs/bento/internal/review"
	"github.com/ThreeDotsLabs/bento/internal/shipleft"
	"github.com/ThreeDotsLabs/bento/internal/ui/codeview"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type ShipAsk struct {
	ask, prs widget.Clickable
	start    kit.ActionClick
	goTo     widget.Clickable
	agent    core.ID
}

func (u *ShipView) shipAskOf(wt core.ID) *ShipAsk {
	if u.ShipAsks == nil {
		u.ShipAsks = map[core.ID]*ShipAsk{}
	}
	a, ok := u.ShipAsks[wt]
	if !ok {
		a = &ShipAsk{}
		u.ShipAsks[wt] = a
	}
	return a
}

func (u *ShipView) shipAgentOf(wt core.ID) (core.Agent, bool) {
	var asked core.ID
	if a := u.ShipAsks[wt]; a != nil {
		asked = a.agent
	}
	first, found := core.Agent{}, false
	for _, ag := range u.State().Agents {
		if ag.WorktreeID != wt {
			continue
		}
		if ag.ID == asked {
			return ag, true
		}
		if !found {
			first, found = ag, true
		}
	}
	return first, found
}

func (u *ShipView) CantAskToShip(ag core.Agent) string {
	if why := u.TakesNoAsk(ag); why != "" {
		return why
	}
	_, why := u.State().NoToolsWhy(ag.PaneID)
	if why == "" {
		return ""
	}
	return oswords.Say(ag.Name + " has none of bento's tools: " + why)
}

func (u *ShipView) TakesNoAsk(ag core.Agent) string {
	switch {
	case !uiview.TakesPrompts(u.Pulls(), ag.PaneID):
		return core.TakesNoPromptWords(ag.Name)
	case ag.Exited:
		return ag.Name + " isn't running"
	case ag.Status == core.Interrupted:
		return ag.Name + " was cut off"
	}
	if v, refused := u.State().RefusedTurn(&ag); refused {
		return strings.TrimSuffix(v.Says, ".")
	}
	return ""
}

func (u *ShipView) ShipStart(wt core.Worktree) {
	switch by := u.ShipByHand(wt); {
	case by.Why != "":
		u.Sink().Push(core.ShipWorktree{WorktreeID: wt.ID, IfLeft: true})
	case by.PR:
		u.OpenCreatePR(wt)
	default:
		u.Sink().Push(core.ShipWorktree{WorktreeID: wt.ID})
	}
}

func (u *ShipView) askedAgent(wt, agent core.ID) (core.Agent, bool) {
	if ag, ok := u.State().Agent(agent); ok && ag.WorktreeID == wt {
		return ag, true
	}
	return u.shipAgentOf(wt)
}

func (u *ShipView) AskToShipWhy(wt core.Worktree, agent core.ID) string {
	ag, ok := u.askedAgent(wt.ID, agent)
	if !ok {
		return "No agent in " + wt.DisplayName() + ": start one there first"
	}
	if why := u.cantAsk(wt.ID, ag); why != "" {
		return why
	}
	place := wt.WorkPlace()
	if card, open := u.State().ShipCardOf(wt.ID); open {
		if core.IsShipCaller(card.Caller) {
			return YourShip(place, "open")
		}
		who := kit.CmpOr(card.CallerName, ag.Name)
		if by, ok := u.State().AgentForPane(card.Caller); ok {
			who = u.otherAgent(by, ag)
		}
		return who + " has a ship" + core.Placed(" of ", place) + " open"
	}
	if ask, state, asked := u.State().ShipAskOf(wt.ID); asked && state.Open() {
		who := ask.Name
		if by, ok := u.State().Agent(ask.AgentID); ok {
			who = u.otherAgent(by, ag)
		}
		return who + " is asked to ship" + core.Placed(" ", place) + " already"
	}
	return ""
}

func YourShip(place, is string) string {
	if place == "" {
		return "You have a ship " + is
	}
	return "Your ship of " + place + " is " + is
}

const otherTitleRunes = 40

func (u *ShipView) otherAgent(by, here core.Agent) string {
	if by.ID == here.ID {
		return by.Name
	}
	switch title := u.State().RowTitle(&by); title {
	case by.Name, "":
		if by.Name == here.Name {
			return "Another " + by.Name
		}
		return by.Name
	default:
		return "“" + codeview.TruncateRunes(title, otherTitleRunes) + "”"
	}
}

func (u *ShipView) AskToShip(wt core.Worktree, agent core.ID) {
	if why := u.AskToShipWhy(wt, agent); why != "" {
		if ag, ok := u.askedAgent(wt.ID, agent); !ok || !strings.HasPrefix(why, ag.Name+" ") {
			why = uiview.UpperFirst(why)
		}
		u.Sink().Push(core.AddNotice{Notice: core.Notice{Title: why, Info: true}})
		return
	}
	ag, _ := u.askedAgent(wt.ID, agent)
	u.shipAskOf(wt.ID).agent = ag.ID
	u.CountUse(func(c *reportpb.Usage) { c.Shipping.Ship.AgentAsked++ })
	u.Sink().Push(core.QueuePrompt{AgentID: ag.ID, Text: u.ShipRequestOf(wt, ag).Text, At: u.Now(), Ship: wt.ID})
	if u.shipAskShows(wt.ID, ag) {
		return
	}
	n := core.Notice{Title: "Asked " + ag.Name + " to ship" + core.Placed(" ", wt.WorkPlace()), Info: true,
		Open: core.FocusAgent{ID: ag.ID}, OpenLabel: "Open " + ag.Name, Until: u.Now().Add(shipAskSaid)}
	if ag.InTurn() {
		n.Body = ag.Name + " gets it when its turn ends."
	}
	u.Sink().Push(core.AddNotice{Notice: n})
}

const shipAskSaid = 8 * time.Second

func (u *ShipView) shipAskShows(wt core.ID, ag core.Agent) bool {
	front := u.State().ShownTab()
	if front == "" {
		return false
	}
	if front == ag.TabID {
		return true
	}
	tab, ok := u.State().ActiveTab()
	return ok && tab.ID == front && tab.Kind() == core.PaneShip && u.State().ActiveWorktreeID == wt
}

func (u *ShipView) shipNothing(gtx layout.Context, wt core.Worktree) layout.Dimensions {
	a := u.shipAskOf(wt.ID)
	ag, hasAg := u.shipAgentOf(wt.ID)
	cant := ""
	if hasAg {
		cant = u.cantAsk(wt.ID, ag)
	}
	drafting := u.State().ShipDrafting(wt.ID)
	byHand := u.DrawnByHand("tab", wt)
	if a.start.Clicked(gtx) && !drafting {
		u.ShareClick(keymap.ShipStart)
		u.ShipStart(wt)
	}
	if a.ask.Clicked(gtx) && hasAg {
		u.AskToShip(wt, ag.ID)
	}
	if a.prs.Clicked(gtx) {
		u.ShowToolWindow(uiview.TwPulls)
	}
	if u.FocusArea() == uiview.AreaPane && u.Modal() == "" && !drafting {
		var first event.Tag = u.For(&a.start, keymap.ShipStart)
		if byHand.Why != "" {
			first = u.GreyedTag("ship:start")
		}
		u.KeyboardComes(gtx, "ship:"+string(wt.ID), "nothing", first)
	}
	facts, leftOut, read := "", "", false
	if u.Changes() != nil {
		if ch, ok := u.Changes().Changes(wt.ID); ok {
			read = true
			takes := 0
			for _, f := range ch.Files {
				if review.Ticked(wt.Changes, f) {
					takes++
				}
			}
			if takes > 0 {
				facts, leftOut = kit.Plural(takes, "changed file", "changed files"), shipleft.AndLeftOut(len(ch.Files)-takes)
			}
		}
	}
	if f, ok := u.FreshnessOf(wt.ID); ok && f.Ahead > 0 {
		facts = strings.TrimPrefix(facts+", "+kit.Plural(f.Ahead, "commit", "commits")+" not on "+f.Base, ", ")
	}
	facts += leftOut
	centred := func(w layout.Widget) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Center.Layout(gtx, w)
		})
	}
	line := func(id, s string, ink kit.Colour) layout.FlexChild {
		return centred(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(560))
			l := u.Label(theme.FontUI, theme.TextSizeNote, ink, s)
			l.MaxLines = 3
			l.Alignment = text.Middle
			return u.Area(id, l.Layout)(gtx)
		})
	}
	title := "Nothing to ship" + core.Placed(" in ", wt.WorkPlace())
	if facts != "" || drafting || !read {
		title = "Ship" + core.Placed(" ", wt.WorkPlace())
	}
	children := []layout.FlexChild{
		centred(u.Area("ship:nothing", u.Label(theme.FontUIMedium, theme.TextSizeTitle, theme.Text, title).Layout)),
	}
	if facts != "" {
		children = append(children, kit.Vspace(theme.PadSmall), line("ship:nothing:facts", facts, theme.TextDim))
	}
	buttonsRow := func(gtx layout.Context) layout.Dimensions {
		buttons := []layout.FlexChild{layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if drafting {
				return u.BusyButton(gtx, u.For(&a.start, keymap.ShipStart), "ship:start", "Ship…", true, true)
			}
			if byHand.Why != "" {
				return u.DisabledButton(gtx, "ship:start", byHand.Label, byHand.Why)
			}
			return u.ChordButton(gtx, u.For(&a.start, keymap.ShipStart), "ship:start", byHand.Label, u.Hint(keymap.ShipStart), true)
		})}
		if hasAg {
			buttons = append(buttons, kit.Hspace(theme.PadSmall), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if cant != "" {
					return u.DisabledButton(gtx, "ship:ask", u.ShipRequestOf(wt, ag).Label, cant)
				}
				return u.Button(gtx, &a.ask, "ship:ask", u.ShipRequestOf(wt, ag).Label, false)
			}))
		}
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, buttons...)
	}
	children = append(children, kit.Vspace(theme.Pad*2), centred(buttonsRow))
	if cant != "" {
		children = append(children, kit.Vspace(theme.PadSmall), line("ship:ask:why", uiview.UpperFirst(cant)+".", theme.TextDim))
	}
	switch {
	case drafting:
		words := "Reading what is here: the draft and its files, where the branch goes, the " + u.WordsOf(wt.ID).PR + "…"
		if sc, ok := u.State().ShipScanOf(wt.ID); ok {
			words = sc.Words()
		}
		children = append(children, kit.Vspace(theme.Pad), line("ship:drafting", words, theme.TextDim))
	case u.State().ShipDraftErr(wt.ID) != "":
		children = append(children, kit.Vspace(theme.Pad), line("ship:draft-err", uiview.UpperFirst(u.State().ShipDraftErr(wt.ID)), theme.Danger))
	}
	children = append(children, kit.Vspace(theme.Pad), line("ship:nothing:ship", "Nothing is committed or pushed until you approve.", theme.TextDim))
	if f, ok := u.FreshnessOf(wt.ID); ok && f.PR != nil {
		pr := f.PR
		children = append(children, kit.Vspace(theme.Pad*2), centred(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
				layout.Rigid(u.Area("ship:last", u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, fmt.Sprintf("Last shipped from here: #%d, merged %s ·", pr.Number, uiview.Ago(gtx.Now, pr.MergedAt))).Layout)),
				kit.Hspace(4),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.LinkSized(gtx, &a.prs, "ship:last:pulls", "Pull Requests", theme.TextSizeNote)
				}),
			)
		}))
	}
	return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx, children...)
	})
}
