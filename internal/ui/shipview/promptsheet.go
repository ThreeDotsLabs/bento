package shipview

import (
	"strconv"
	"strings"

	"gioui.org/io/key"
	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/asksheet"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const (
	promptDotRevise = "revise"
	promptDotOff    = "turn-off"
	promptDotEach   = "answer-each"
	promptDotAbout  = "about"
	promptDotPage   = "show-in-settings"
	promptDotKeys   = "ask:keyboard"
)

func (u *ShipView) promptTitle(p *uiview.PromptDraw) string {
	who := u.promptAgent(p.A.Ref)
	if strings.HasPrefix(who, "the ") {
		who = uiview.Capitalise(who)
	}
	what := ""
	switch {
	case len(p.Group) > 0:
		objs := make([]string, 0, len(p.Group))
		for _, m := range p.Group {
			if u.readTicked(m) {
				objs = append(objs, m.Read.Object())
			}
		}
		if len(objs) == 0 {
			return u.promptSaid(p, who, "'s "+strconv.Itoa(len(p.Group))+" reads on GitHub are all unticked")
		}
		what = "read on GitHub: " + uiview.AndWords(objs)
	case p.A.Ref.Kind == core.AskHeld:
		it := p.A.Card.Items[0]
		what = "call " + it.Param(core.MCPParamTool) + " on " + core.MCPServerWords(it.Param(core.MCPParamServer))
	case p.A.Ref.Kind == core.AskClaude && p.A.Ask.Object != "":
		what = "read " + p.A.Ask.Object
	case p.A.Ref.Kind == core.AskClaude:
		what = "call " + p.A.Ask.Tool + " on " + core.MCPServerWords(p.A.Ask.Server)
	default:
		what = "read " + p.A.Read.Object()
		if core.ReadWidens(p.A.Read) {
			if sub, ok := u.State().AskSubjectOf(p.A.Ref); ok && sub.Space != "" {
				what += ", outside " + sub.Space
			}
		}
	}
	return u.promptSaid(p, who, " wants to "+what)
}

func (u *ShipView) promptSaid(p *uiview.PromptDraw, who, rest string) string {
	if p.Home == uiview.PromptOverview {
		return uiview.UpperFirst(strings.TrimPrefix(strings.TrimPrefix(rest, " "), "'s "))
	}
	return who + rest
}

func (u *ShipView) promptWidens(p *uiview.PromptDraw) bool {
	switch {
	case len(p.Group) > 0:
		for _, m := range p.Group {
			if u.readTicked(m) && core.ReadWidens(m.Read) {
				return true
			}
		}
		return false
	case p.A.Ref.Kind == core.AskClaude:
		return core.MCPAskWidens(p.A.Ask)
	case p.A.Ref.Kind == core.AskRead:
		return core.ReadWidens(p.A.Read)
	}
	return false
}

func (u *ShipView) readTicked(m uiview.PromptAsk) bool {
	w := u.PromptWidgetsOf(m.Ref)
	if !w.TickSet {
		w.Tick.Value, w.TickSet = true, true
	}
	return w.Tick.Value
}

func (u *ShipView) promptSheet(gtx layout.Context, p *uiview.PromptDraw) asksheet.Ask {
	a := asksheet.Ask{ID: p.Id, Title: u.promptTitle(p), Caution: u.promptWidens(p), Deaf: p.Deaf}
	a.Rows = u.promptSheetRows(gtx, p)
	switch {
	case p.A.Ref.Kind == core.AskHeld && p.A.Card.Away:
		a.Fact = "Its call ended: your answer goes to " + u.promptAgent(p.A.Ref) + " as a message."
	case p.A.Ref.Kind == core.AskRead && len(p.Group) == 0:
		if gone := u.CallGoneWords(p.A.Read); gone != "" {
			a.Fact = Sentence(uiview.UpperFirst(gone))
		}
	}
	if p.A.Ref.Kind == core.AskHeld && len(p.Group) == 0 {
		a.WellID = uiview.RowLabel(p.A.Card, p.A.Card.Items[0]) + ":sec:call"
	}
	a.No = asksheet.Button{ID: p.Id + ":dont-allow", Label: "Don't Allow"}
	u.NotePromptRow(p.Id+":dont-allow", "Don't Allow", p.No.Words, false)
	once, _ := p.Rung(core.ScopeOnce)
	a.Yes = asksheet.Button{ID: promptRungID(p, once), Label: kit.CmpOr(once.Label, "Allow Once"), Kind: kit.ButtonPrimary}
	if !p.Leaks {
		a.Yes.Chord, a.Yes.ChordOff = u.BarChord(), p.Keys || p.Typed
	}
	if p.Leaks {
		a.Yes.Kind = kit.ButtonPlain
	}
	none := len(p.Group) > 0 && !u.anyReadTicked(p)
	switch {
	case p.Blocked != "":
		a.Yes.Off = Sentence(p.Blocked)
	case once.Why != "":
		a.Yes.Off = Sentence(once.Why)
	case none:
		a.Yes.Off = "Tick a read to answer it."
		a.No.Off = a.Yes.Off
	}
	for i, r := range p.Rungs {
		off := r.Why != "" || p.Blocked != "" || none
		line := u.promptLineOf(p, i)
		if r.Scope == core.ScopeSession && r.Repeats >= 2 && r.Why == "" {
			line += " " + Sentence(uiview.UpperFirst(allowedWords(r.Repeats)))
		}
		u.NotePromptRow(promptRungID(p, r), r.Label, line, off)
		it := asksheet.Item{ID: promptRungID(p, r), Label: r.Label, Line: line, Off: off,
			Caution: r.Scope == core.ScopeSpace || r.Scope == core.ScopeEverywhere}
		if r.Scope == core.ScopeOnce && a.Yes.Chord != "" && !a.Yes.ChordOff {
			it.Hint = a.Yes.Chord
		}
		if p.Keys {
			it.Hint = strconv.Itoa(i + 1)
		}
		a.More = append(a.More, it)
	}
	a.Dots = u.promptDots(p)
	if h := u.AskHead(); h != nil {
		a.Fold = h.Fold != nil
	}
	if p.Keys && !p.St.OnMuch {
		switch {
		case p.St.Sel == 0:
			a.Lit = "yes"
		case p.St.Sel >= len(p.Rungs):
			a.Lit = "no"
		}
	}
	if h := u.AskHead(); h != nil {
		a.Then = h.Then
	}
	return a
}

func (u *ShipView) anyReadTicked(p *uiview.PromptDraw) bool {
	for _, m := range p.Group {
		if u.readTicked(m) {
			return true
		}
	}
	return false
}

func (u *ShipView) promptDots(p *uiview.PromptDraw) []asksheet.Item {
	var out []asksheet.Item
	if p.A.Ref.Kind == core.AskHeld && len(p.Group) == 0 {
		out = append(out, asksheet.Item{ID: promptDotRevise, Label: "Revise…", Line: "Nothing runs: the call goes back to " + u.promptAgent(p.A.Ref) + " with your note."})
	}
	if p.No.Off.Label != "" {
		line := p.No.Off.Words.Line()
		if p.No.Off.Why != "" {
			line = Sentence(p.No.Off.Why)
		}
		u.NotePromptRow(p.Id+":turn-off", p.No.Off.Label, line, p.No.Off.Why != "")
		out = append(out, asksheet.Item{ID: promptDotOff, Label: p.No.Off.Label, Line: line, Off: p.No.Off.Why != ""})
	}
	if len(p.Group) > 0 {
		out = append(out, asksheet.Item{ID: promptDotEach, Label: "Answer Each Read", Line: "A prompt for each read, each with its own answers."})
	}
	if u.promptDescription(p) != "" {
		label := "Show What It Does"
		if p.W.Showing {
			label = "Hide What It Does"
		}
		out = append(out, asksheet.Item{ID: promptDotAbout, Label: label})
	}
	if page, _ := u.promptPage(p); page != "" {
		out = append(out, asksheet.Item{ID: promptDotPage, Label: "Show in Settings", Line: page})
	}
	if p.Home != uiview.PromptOverview {
		out = append(out, asksheet.Item{ID: promptDotKeys, Label: "Choose with the Keyboard", Hint: u.Hint(keymap.PromptKeys)})
	}
	return out
}

func (u *ShipView) promptPage(p *uiview.PromptDraw) (string, core.OpenPermissions) {
	if r, ok := p.Rung(core.ScopeSpace); ok && r.Page != "" {
		return r.Page, r.Open
	}
	return u.promptWhyPage(p)
}

func (u *ShipView) promptDescription(p *uiview.PromptDraw) string {
	switch p.A.Ref.Kind {
	case core.AskHeld:
		it := p.A.Card.Items[0]
		desc := it.Param(core.MCPParamDescription)
		if t, ok := u.McpToolOf(it); ok && desc == "" {
			desc = t.Description
		}
		return desc
	case core.AskClaude:
		return p.A.Ask.Description
	}
	return p.A.Read.Description
}

func (u *ShipView) promptSheetRows(gtx layout.Context, p *uiview.PromptDraw) []asksheet.Row {
	var rows []asksheet.Row
	if p.W.Showing {
		if desc := u.promptDescription(p); desc != "" {
			rows = append(rows, asksheet.Row{ID: "about", Kind: "Does", Value: desc, Sub: uiview.UpperFirst(u.promptWhyWords(p))})
		}
	}
	switch {
	case len(p.Group) > 0:
		for i, m := range p.Group {
			sub := u.memberDraw(p, m)
			sub.Much = p.GroupMuch[i]
			w := u.PromptWidgetsOf(m.Ref)
			u.readTicked(m)
			id := "read:" + string(m.Ref.ID)
			why := kit.CmpOr(m.Read.Asks, u.State().GitHubAskWhy(m.Read))
			if m.Read.Leaks() {
				why = uiview.LeakWords(m.Read)
			}
			rows = append(rows, asksheet.Row{ID: id, Tick: &w.Tick, Kind: "Reads", Caution: core.ReadWidens(m.Read),
				Field: func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(u.Area(p.Id+":"+id+":what", u.Label(theme.FontUIMedium, theme.TextSize, theme.Text, uiview.UpperFirst(m.Read.Object())).Layout)),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							l := u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, Sentence(why))
							l.MaxLines = 0
							return layout.Inset{Top: 1}.Layout(gtx, u.Area(p.Id+":"+id+":why", l.Layout))
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return layout.Inset{Top: theme.PadSmall + 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								return u.promptMuch(gtx, sub)
							})
						}),
					)
				}})
		}
	case p.A.Ref.Kind == core.AskHeld && p.W.Editing:
		card, it := p.A.Card, p.A.Card.Items[0]
		r := u.RowOf(card, it, true)
		u.RowInput(gtx, card, it, r)
		form := u.McpForm(gtx, card, it, r, "card:"+string(card.Caller)+":row:"+string(it.ID), p.Home == uiview.PromptOverview)
		rows = append(rows, asksheet.Row{ID: "edit", Field: func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, form...)
		}})
	case p.A.Ref.Kind == core.AskRead:
		r := p.A.Read
		_, where, amber := ReadFactsLines(r)
		shows := r.Area.What()
		if r.Number > 0 {
			shows = "its " + shows
		}
		rows = append(rows, asksheet.Row{ID: "reads", Kind: "Reads", Value: uiview.UpperFirst(r.Object()), Caution: core.ReadWidens(r)})
		rows = append(rows, asksheet.Row{ID: "much", Kind: "How much", Field: func(gtx layout.Context) layout.Dimensions {
			return u.promptMuchTrack(gtx, p)
		}})
		rows = append(rows, asksheet.Row{ID: "shows", Kind: "Shows", Value: shows})
		if where != "" {
			rows = append(rows, asksheet.Row{ID: "where", Kind: "Where", Value: strings.TrimSuffix(where, "."), Caution: amber})
		}
	default:
		held := p.A.Ref.Kind == core.AskHeld
		editable := map[string]bool{}
		if held {
			for _, k := range p.A.Card.Items[0].Editable {
				editable[strings.TrimPrefix(k, "arg.")] = true
			}
		}
		for _, arg := range u.promptArgsOf(p) {
			row := asksheet.Row{ID: "arg:" + arg[0], Kind: arg[0], KindMono: true, Value: arg[1], Mono: promptArgMono(arg[1])}
			if held && editable[arg[0]] {
				row.Click = p.W.ArgClick(arg[0])
			}
			if held {
				u.NoteDrawn(p.A.Card.ID, p.A.Card.Items[0].ID, "arg."+arg[0], arg[1])
			}
			rows = append(rows, row)
		}
	}
	return rows
}

func promptArgMono(v string) bool {
	return len(v) <= 48 && !strings.Contains(strings.TrimSpace(v), " ")
}

func (u *ShipView) promptMuchTrack(gtx layout.Context, p *uiview.PromptDraw) layout.Dimensions {
	return u.promptMuchIn(gtx, p, false)
}

func (u *ShipView) promptSheetPress(gtx layout.Context, p *uiview.PromptDraw, press asksheet.Press) {
	switch press.Kind {
	case asksheet.PressYes:
		u.PromptAllow(p, core.ScopeOnce)
	case asksheet.PressNo:
		u.promptRefuse(p, false)
	case asksheet.PressMore:
		if _, scope, ok := strings.Cut(press.ID, ":rung:"); ok {
			u.PromptAllow(p, core.GrantScope(scope))
		}
	case asksheet.PressThen:
		if h := u.AskHead(); h != nil && h.Pick != nil {
			h.Pick(press.ID)
		}
	case asksheet.PressFold:
		if h := u.AskHead(); h != nil && h.Fold != nil {
			h.Fold()
		}
	case asksheet.PressDots:
		switch press.ID {
		case promptDotRevise:
			if u.NoteHere(p.A.Card, "card") {
				u.CloseComposer()
			} else {
				u.NoteOnCard(gtx, p.A.Card)
			}
		case promptDotOff:
			u.promptRefuse(p, true)
		case promptDotEach:
			u.answerEach(p)
		case promptDotAbout:
			p.W.Showing = !p.W.Showing
		case promptDotPage:
			if page, open := u.promptPage(p); page != "" {
				u.RunCommand(open)
			}
		case promptDotKeys:
			p.St.Sel = 0
			gtx.Execute(key.FocusCmd{Tag: &p.St.Tag})
			u.WakeAt(gtx.Now)
		}
	}
}

func (u *ShipView) promptArgEdits(gtx layout.Context, p *uiview.PromptDraw) {
	if p.A.Ref.Kind != core.AskHeld {
		return
	}
	for _, c := range p.W.ArgClicks {
		if c.Clicked(gtx) {
			p.W.Editing = true
		}
	}
}
