package ui

import (
	"fmt"
	"strings"

	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/remenvapi"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/settingsview"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type remEnvProblem struct {
	title, text, raw string
	said             string
}

func (u *UI) remEnvProblemOf(h core.RemEnv, st core.RemEnvState, live remenv.Live) (remEnvProblem, bool) {
	said := live.Problem
	if said == "" && st.NotAnswering {
		if f, ok := u.state.Reached(h.ID); ok {
			if said = remenv.SSHLine(f.Error); said == "" {
				said = f.Why
			}
		}
	}
	if said == "" {
		return remEnvProblem{}, false
	}
	p := remEnvProblem{said: said, title: "bento couldn't read " + h.Name}
	if st.NotAnswering {
		p.title = "bento can't reach " + h.Name
	}
	own, _, cut := strings.Cut(said, " ssh said: ")
	line := remenv.SSHLine(said)
	switch {
	case line != "":
		p.title, p.text, p.raw = "bento can't reach "+h.Name, remenv.SSHReading(line), line
		if _, refused := remenv.ReachWhy(fmt.Errorf("%s", line)); refused {
			p.title = h.Name + " refused bento's key"
		}
		if i := strings.Index(line, "ssh: "); i > 0 {
			p.raw = line[i:]
		}
	case cut:
		p.text = uiview.Sentence(own)
	case remenv.SSHReading(said) != "":
		p.text, p.raw = remenv.SSHReading(said), said
	default:
		p.text = uiview.Sentence(said)
	}
	return p, true
}

func (u *UI) remEnvHero(h core.RemEnv, st core.RemEnvState, live remenv.Live) settingsview.Hero {
	title, more, _ := strings.Cut(st.Words, " · ")
	ink := kit.Colour{}
	if st.Ink == core.RemEnvInkRed || st.Ink == core.RemEnvInkAmber {
		ink = remEnvInk(st.Ink)
	}
	n := u.state.AgentsOnRemEnv(h.ID)
	says := ""
	switch {
	case st.NotAnswering:
		says = uiview.Sentence(more)
		if n > 0 {
			says += " " + plural(n, "agent", "agents") + " ran there then."
		}
	case st.Unread:
		says = "It was ready when bento last read it."
		if !live.At.IsZero() {
			says = "It was ready at " + live.At.Local().Format("15:04") + ", when bento last read it."
		}
	case title == "Ready":
		says = "No agents there now"
		if n > 0 {
			says = plural(n, "agent there now", "agents there now")
		}
	default:
		says = uiview.UpperFirst(more)
	}
	facts := strings.Join(u.remEnvHeadFacts(h), " · ")
	words := strings.Join([]string{st.Words, says, facts}, " · ")
	line := func(id, text string, ink kit.Colour) layout.Widget {
		return u.Area(id, u.NoteColour(text, ink))
	}
	hero := settingsview.Hero{ID: remEnvHeadKey, Tile: u.HeroIcon("hard-drives"), Title: title, Ink: ink,
		Under: u.Area("remenv-page:state", u.Area(words, func(gtx layout.Context) layout.Dimensions {
			children := make([]layout.FlexChild, 0, 3)
			if says != "" {
				children = append(children, layout.Rigid(line("remenv-page:says", says, theme.Text)), kit.Vspace(2))
			}
			children = append(children, layout.Rigid(line("remenv-page:facts", facts, theme.TextDim)))
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
		})),
	}
	setup := u.remEnvPageSetup(h, st)
	hero.Action = setup
	switch why := u.setupWhy(); {
	case st.NotAnswering:
		hero.Action = settingsview.Actions(setup, func(gtx layout.Context) layout.Dimensions {
			return u.RowPrimaryButton(gtx, &u.remEnvSet.tryAgain, "btn:remenv-try-again", "Try Again")
		})
		hero.Line = line("remenv-page:away", RemEnvAwayLine(h), theme.TextDim)
	case live.Doing != "":
		hero.Line = line("remenv-page:doing", core.ChoreLine(live.Doing, live.Chore, u.now), theme.Text)
	case why != "":
		hero.Line = line("remenv-page:setup-why", why, theme.TextDim)
	}
	return hero
}

func (u *UI) remEnvHeadFacts(h core.RemEnv) []string {
	facts := []string{h.Account()}
	if m := h.Facts.Machine(); m != "" {
		facts = append(facts, m)
	}
	return facts
}

func (u *UI) remEnvNotices(gtx layout.Context, b *settingsview.PageRows, h core.RemEnv, st core.RemEnvState, live remenv.Live, up remEnvUpdateNotice, p remEnvProblem, problem bool) {
	s := &u.remEnvSet
	switch {
	case problem:
		b.Notice(u.remEnvProblemNotice(gtx, h, st, live, p))
	case up.offered():
		b.Notice(u.remEnvUpdateNoticeOf(gtx, h, live, up))
	}
	if live.Said != "" {
		title, text := "", live.Said
		if first, rest, ok := strings.Cut(live.Said, ". "); ok {
			title, text = first+".", rest
		} else {
			title, text = uiview.Sentence(live.Said), ""
		}
		b.Notice(kit.Notice{ID: "remenv-page:said", Kind: kit.NoticeWaits, Title: title, Text: text})
	}
	if shown := live.Shown(); len(shown) > 0 {
		b.Group("remenv-standing", "", nil)
		b.Gap(12)
		for _, st := range shown {
			b.InGroup(u.remEnvStanding(s, st))
		}
	}
}

func (u *UI) remEnvProblemNotice(gtx layout.Context, h core.RemEnv, st core.RemEnvState, live remenv.Live, p remEnvProblem) kit.Notice {
	s := &u.remEnvSet
	n := kit.Notice{ID: "remenv-page:problem-notice", Title: p.title, Text: p.text, Raw: p.raw}
	var acts []layout.Widget
	says, open := u.LocalNetworkParts("remenv-page", h.Target, p.said+"\n"+live.UpdateNot+"\n"+live.UpdateSaid)
	if open != nil {
		n.ID, n.Text = "remenv-local-network:remenv-page", says
		acts = append(acts, open)
	}
	if !st.NotAnswering {
		id := "btn:remenv-page-again"
		if open != nil {
			id = "btn:remenv-local-network-again:remenv-page"
		}
		acts = append(acts, func(gtx layout.Context) layout.Dimensions {
			return u.RowButton(gtx, &s.netAgain, id, "Try Again")
		})
	}
	n.Actions = settingsview.Actions(acts...)
	if live.ProblemOutput != "" {
		if u.remEnvPressed(gtx, &s.showProblem) {
			s.problemOpen = !s.problemOpen
		}
		out := live.ProblemOutput
		n.More = u.unfold(&s.showProblem, "remenv-page:show-problem", "Show the Whole Log", s.problemOpen, func(gtx layout.Context) layout.Dimensions {
			return u.OutputBox(gtx, "remenv-page:problem", uiview.Output{Text: out, Failed: true, Ended: true,
				Open: &core.OpenOutputTab{Name: "The look at " + h.Name, Text: out}}, &s.problemOut)
		})
	}
	return n
}

func (u *UI) unfold(c *widget.Clickable, id, name string, open bool, w layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.disclosure(gtx, c, id, name, open) }),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !open {
					return layout.Dimensions{}
				}
				return layout.Inset{Top: 6}.Layout(gtx, w)
			}),
		)
	}
}

type remEnvUpdateNotice struct {
	title, text string
	label       string
	waits       bool
	lacks       string
}

func (up remEnvUpdateNotice) offered() bool { return up.label != "" }

func (u *UI) remEnvUpdateOf(h core.RemEnv, live remenv.Live, c remenv.Carried) remEnvUpdateNotice {
	if h.Revision == 0 {
		return remEnvUpdateNotice{}
	}
	rev := h.Revision
	if live.Hello.Revision != 0 {
		rev = live.Hello.Revision
	}
	var up remEnvUpdateNotice
	switch {
	case live.Hello.Revision == c.Revision && live.Hello.SHA256 != "" && !c.Checks(live.Hello) && c.Missing == "":
		up = remEnvUpdateNotice{title: "bento's server there isn't the one this bento carries", label: "Replace It…",
			text: fmt.Sprintf("It says revision %d as this Mac's does, but the program differs.", c.Revision)}
	case c.Revision > rev && c.Missing == "":
		to := c.VersionOf().Words()
		up = remEnvUpdateNotice{title: "An update for bento's server waits", label: "Update to " + to + "…",
			text: uiview.UpperFirst(core.VersionNamed(c.VersionOf())) + " comes with this bento."}
		if c.Version != "" {
			up.text = uiview.UpperFirst(core.VersionNamed(c.VersionOf())) + " comes with bento " + c.Version + "."
		}
		up.lacks = remenvapi.OlderLacks(rev)
		if up.lacks != "" {
			up.text += " " + OlderServerLine
		}
		if h.UpdateWhenIdle {
			up.label, up.waits, up.text = "Update Now…", true, "The update to "+to+" waits until no agent works there."
		} else if when := u.remindsWords(core.RemindRemEnvUpdate, h.ID); when != "" {
			up.waits, up.text = true, "The update to "+to+" waits. bento "+strings.Replace(when, "reminds ", "reminds you ", 1)+"."
		}
	default:
		return remEnvUpdateNotice{}
	}
	if live.UpdateNot != "" && (live.UpdateAgain.IsZero() || u.now.Before(live.UpdateAgain)) {
		up.text = live.UpdateNot
	}
	return up
}

func (u *UI) remEnvUpdateNoticeOf(gtx layout.Context, h core.RemEnv, live remenv.Live, up remEnvUpdateNotice) kit.Notice {
	s := &u.remEnvSet
	n := kit.Notice{ID: "remenv-page:update-waits", Kind: kit.NoticeWaits, Title: up.title, Text: up.text}
	var open layout.Widget
	if line := live.UpdateSaid; line != "" && up.text == live.UpdateNot {
		if !strings.Contains(up.text, line) {
			n.Raw = line
		}
		var says string
		if says, open = u.LocalNetworkParts("remenv-page", h.Target, line); open != nil {
			n.ID, n.Text = "remenv-local-network:remenv-page", up.text+" "+says
		}
	} else if line := remenv.SSHLine(up.text); strings.Contains(" "+line, " ssh: ") {
		_, line, _ = strings.Cut(" "+line, " ssh: ")
		n.Text, n.Raw = strings.TrimSpace("The last try didn't get there. "+remenv.SSHReading(line)), "ssh: "+line
		var says string
		if says, open = u.LocalNetworkParts("remenv-page", h.Target, up.text); open != nil {
			n.ID, n.Text = "remenv-local-network:remenv-page", says
		}
	}
	update := func(gtx layout.Context) layout.Dimensions {
		switch {
		case live.UpdateWaits:
			return u.RowButton(gtx, &s.stopWait, "btn:remenv-update-stop-wait", "Stop Waiting")
		case u.now.Before(live.UpdateAgain):
			return u.DisabledRowButton(gtx, "btn:remenv-update", up.label, live.UpdateNot)
		}
		if why := u.doingWhy(live); why != "" {
			return u.DisabledRowButton(gtx, "btn:remenv-update", up.label, why)
		}
		if up.waits {
			return u.RowButton(gtx, &s.update, "btn:remenv-update", up.label)
		}
		return u.RowPrimaryButton(gtx, &s.update, "btn:remenv-update", up.label)
	}
	n.Actions = settingsview.Actions(open, update)
	n.More = u.remEnvLacks(gtx, up.lacks)
	return n
}

func (u *UI) remEnvLacks(gtx layout.Context, lacks string) layout.Widget {
	if lacks == "" {
		return nil
	}
	s := &u.remEnvSet
	if u.remEnvPressed(gtx, &s.showLacks) {
		s.lacksOpen = !s.lacksOpen
	}
	return u.unfold(&s.showLacks, "remenv-page:show-lacks", "What Needs the Update", s.lacksOpen, u.Area("remenv-page:lacks", u.NoteColour(lacks, theme.TextDim)))
}
