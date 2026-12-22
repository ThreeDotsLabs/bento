package ui

import (
	"image"
	"strings"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/said"
	"github.com/ThreeDotsLabs/bento/internal/ui/asksheet"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type PlanSignIns interface {
	PlanSignInScreen(id core.ID) (screen, link string)
	TypePlanSignIn(id core.ID, text string)
	OpenPlanSignInLink(id core.ID)
}

func (u *UI) SetPlanSignIns(s PlanSignIns) { u.planSignIns = s }

type planSignInSheetState struct {
	tag            bool
	clicks         map[string]*widget.Clickable
	link           widget.Clickable
	code           widget.Editor
	name           widget.Editor
	useNew         widget.Bool
	shown          core.ID
	live, checking bool
	end            core.PlanSignInEnd
	since          time.Time
	land, landed   bool
	from           event.Tag
}

func (u *UI) PlanSignInShown() (core.PlanSignIn, bool) {
	for i := len(u.state.PlanSignIns) - 1; i >= 0; i-- {
		if p := u.state.PlanSignIns[i]; !p.SignOut {
			return p, true
		}
	}
	return core.PlanSignIn{}, false
}

func (u *UI) planSignInSheetOpen() bool {
	_, ok := u.PlanSignInShown()
	return ok
}

type PlanSignInBody struct {
	Title              string
	Reason             string
	Text               string
	Screen, Live, Grey bool
	Checking           bool
	Mark               signInMark
	State, Line        string
	Red                string
	Name               bool
	Buttons            []signInButton
}

func PlanSignInTitle(s *core.State, p core.PlanSignIn) string {
	who := "a new account"
	if !p.New {
		who = s.SignInWho(p.Account)
	}
	return "Sign in to " + who + " " + s.SignInPlaceWords(p.Place)
}

func PlanSignInReason(s *core.State, p core.PlanSignIn) string {
	if p.Place != core.SignInSandboxes {
		return ""
	}
	where := "its sign-ins on this Mac"
	if !p.New && s.SignedIn(p.Account, core.SignInThisMac) {
		where = "the sign-in you already have"
	}
	return "Sandboxes can't reach this Mac's Keychain, where claude keeps " + where + ", so they use one of their own: you sign in once, for every sandbox on this Mac."
}

func PlanSignInSentence(s *core.State, p core.PlanSignIn) string {
	name := "the new account"
	if !p.New {
		name = accountName(s, p.Account)
	}
	until := "until you sign it out in Settings › Accounts › " + name
	switch p.Place {
	case core.SignInThisMac:
		return "claude signs in in your browser and keeps the sign-in in this Mac's Keychain."
	case core.SignInSandboxes:
		return "Every agent on " + name + " in a Docker, VM or Mac sandbox uses it, in every space, " + until +
			". It is kept in a folder those sandboxes read: an agent there can read it."
	}
	host := strings.TrimPrefix(s.SignInPlaceWords(p.Place), "on ")
	return "Every agent on " + name + " on " + host + " uses this sign-in, " + until + ". It is kept in a folder on " + host + ": an agent there can read it."
}

func accountName(s *core.State, id core.ID) string {
	if acc, ok := s.Account(id); ok {
		return acc.Name
	}
	return "the account"
}

func planWords(r core.SignInReading) string {
	sub := strings.TrimSpace(r.Subscription)
	if sub == "" {
		return ""
	}
	return "Claude " + strings.ToUpper(sub[:1]) + sub[1:]
}

func signedInWords(r core.SignInReading) string {
	return "Signed in as " + uiview.JoinNonEmpty(" · ", kit.CmpOr(r.Email, "an account claude doesn't name"), planWords(r))
}

func PlanSignInEndLine(s *core.State, p core.PlanSignIn) string {
	name := accountName(s, p.Account)
	var starting []string
	for _, id := range p.Panes {
		if t := s.AgentTitleOfPane(id); t != "" {
			starting = append(starting, t)
		}
	}
	goesOn := ""
	switch len(starting) {
	case 0:
	case 1:
		goesOn = starting[0] + " goes on starting. "
	default:
		goesOn = andList(starting) + " go on starting. "
	}
	switch p.Place {
	case core.SignInThisMac:
		if p.New || goesOn == "" {
			return "On this Mac. Sandboxes on this Mac and remote environments each ask once, as a step of their setup."
		}
		return goesOn + "Every agent of " + name + " on this Mac uses this sign-in from now on."
	case core.SignInSandboxes:
		return goesOn + "Every sandbox of " + name + " on this Mac uses this sign-in from now on."
	}
	return goesOn + "Every agent of " + name + " " + s.SignInPlaceWords(p.Place) + " uses this sign-in from now on."
}

func (u *UI) PlanSignInBodyOf(p core.PlanSignIn) PlanSignInBody {
	push := func(cmd core.Command) func() {
		return func() {
			u.sink.Push(cmd)
			u.WakeAt(u.now)
		}
	}
	name := accountName(u.state, p.Account)
	cancel := signInButton{ID: "btn:plan-sign-in-cancel", Label: "Cancel", Do: push(core.ClosePlanSignIn{ID: p.ID})}
	again := signInButton{ID: "btn:plan-sign-in-start-again", Label: "Start Again", Do: push(core.StartPlanSignInAgain{ID: p.ID})}
	againPrimary := again
	againPrimary.Primary, againPrimary.Chord = true, keymap.Spell("⌘↩")
	b := PlanSignInBody{Title: PlanSignInTitle(u.state, p), Reason: PlanSignInReason(u.state, p), Text: PlanSignInSentence(u.state, p)}
	switch p.End {
	case core.PlanSignInRuns:
		b.Screen, b.Live = true, true
		b.Buttons = []signInButton{again, cancel}
		if p.Checking {
			b.Live, b.Checking = false, true
			b.Buttons = []signInButton{cancel}
		}
	case core.PlanSignedIn:
		b.Reason, b.Text = "", ""
		b.Mark, b.State, b.Line = markOK, signedInWords(p.Reading), PlanSignInEndLine(u.state, p)
		if p.New {
			b.Name = true
			b.Buttons = []signInButton{cancel, {ID: "btn:plan-sign-in-add", Label: "Add Account", Chord: keymap.Spell("⌘↩"), Primary: true, Do: u.addSignedInPlan(p)}}
			break
		}
		b.Buttons = []signInButton{{ID: "btn:plan-sign-in-done", Label: "Done", Chord: keymap.Spell("⌘↩"), Primary: true, Do: push(core.ClosePlanSignIn{ID: p.ID})}}
	case core.PlanSignInOtherEmail:
		b.Mark, b.State = markBad, "You signed in as "+p.Reading.Email+"; "+name+" is "+p.Was+" "+u.state.SignInPlaceWords(otherPlace(u.state, p))+"."
		b.Reason, b.Text = "", ""
		b.Buttons = []signInButton{again,
			{ID: "btn:plan-sign-in-split", Label: "Add as a New Account", Do: push(core.SplitSignIn{Account: p.Account, Place: p.Place})},
			{ID: "btn:plan-sign-in-keep", Label: "Update " + name, Primary: true, Chord: keymap.Spell("⌘↩"), Do: push(core.KeepSignInEmail{Account: p.Account, Place: p.Place})}}
	case core.PlanSignInKnown:
		b.Reason, b.Text = "", ""
		b.Mark, b.State = markWarn, "You signed in as "+p.Reading.Email+", the account of "+accountName(u.state, p.Known)
		b.Line = "Nothing was added because " + accountName(u.state, p.Known) + " is already listed."
		b.Buttons = []signInButton{again, {ID: "btn:plan-sign-in-close", Label: "Close", Chord: keymap.Spell("⌘↩"), Primary: true, Do: push(core.ClosePlanSignIn{ID: p.ID})}}
	case core.PlanSignInNoSandbox:
		b.Mark, b.State, b.Line = markWarn, "No sandbox on this Mac can run the sign-in now", uiview.UpperFirst(strings.TrimSuffix(p.Why, "."))+"."
		b.Buttons = []signInButton{cancel, {ID: "btn:plan-sign-in-start-again", Label: "Try Again", Primary: true, Chord: keymap.Spell("⌘↩"), Do: push(core.StartPlanSignInAgain{ID: p.ID})}}
	case core.PlanSignInTimedOut:
		b.Screen, b.Grey, b.Red = true, true, kit.CmpOr(p.Why, "Nothing came in 10 minutes.")
		b.Buttons = []signInButton{againPrimary, cancel}
	case core.PlanSignInCancelled:
		b.Mark, b.State, b.Line = markBad, "The sign-in was cancelled", "Nothing changed."
		b.Buttons = []signInButton{cancel, againPrimary}
	default:
		b.Screen, b.Grey = true, true
		b.Mark, b.State = markBad, uiview.UpperFirst(kit.CmpOr(p.Why, "claude's sign-in ended without signing in"))
		b.Line = "Nothing changed: " + name + " is as it was " + u.state.SignInPlaceWords(p.Place) + "."
		if p.New {
			b.Line = "No account was added."
		}
		b.Buttons = []signInButton{cancel, againPrimary}
	}
	return b
}

func otherPlace(s *core.State, p core.PlanSignIn) core.SignInPlace {
	for _, place := range s.SignInPlaces() {
		if place == p.Place {
			continue
		}
		if r, ok := s.SignInAt(p.Account, place); ok && r.SignedIn && strings.EqualFold(r.Email, p.Was) {
			return place
		}
	}
	return p.Place
}

func (u *UI) addSignedInPlan(p core.PlanSignIn) func() {
	return func() {
		st := &u.planSignInSheet
		u.sink.Push(core.AddSignedInPlan{ID: p.ID, Name: strings.TrimSpace(st.name.Text()), NewAgentsUse: st.useNew.Value})
		u.WakeAt(u.now)
	}
}

func (u *UI) layoutPlanSignInSheet(gtx layout.Context) {
	st := &u.planSignInSheet
	p, ok := u.PlanSignInShown()
	if !ok || u.signInSheetOpen() {
		if st.shown != "" && !ok {
			st.shown = ""
			st.code.SetText("")
			if st.from != nil {
				gtx.Execute(key.FocusCmd{Tag: st.from})
			} else {
				u.askRefocus()
			}
			st.from = nil
		}
		return
	}
	over := op.Record(gtx.Ops)
	defer func() { kit.Defer(gtx, over.Stop()) }()
	body := u.PlanSignInBodyOf(p)
	focus := st.shown != p.ID || st.live != body.Live || st.checking != body.Checking
	if st.shown == "" {
		st.from = u.FocusedTag(gtx)
	}
	if st.shown != p.ID || st.end != p.End {
		st.since = gtx.Now
	}
	if st.shown != p.ID {
		st.code.SetText("")
		st.name.SetText(u.freeAccountName(p.Reading.Email))
		st.useNew.Value = false
	}
	if p.New && p.End == core.PlanSignedIn && st.name.Text() == "" {
		st.name.SetText(u.freeAccountName(p.Reading.Email))
	}
	st.shown, st.live, st.checking, st.end = p.ID, body.Live, body.Checking, p.End
	u.planSignInSheetKeys(gtx, p, body)
	win := gtx.Constraints.Max
	paint.FillShape(gtx.Ops, theme.Overlay, clip.Rect{Max: win}.Op())
	u.Area("sheet:plan-sign-in:scrim", func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{Size: win} })(gtx)
	w := min(gtx.Dp(signInSheetWidth), win.X-gtx.Dp(32))
	top := gtx.Dp(asksheet.SheetTop)
	defer op.Offset(image.Pt((win.X-w)/2, top)).Push(gtx.Ops).Pop()
	gtx.Constraints = layout.Constraints{Min: image.Pt(w, 0), Max: image.Pt(w, max(win.Y-top-gtx.Dp(20), gtx.Dp(160)))}
	u.TabScoped(gtx, "sheet:plan-sign-in", func(gtx layout.Context) layout.Dimensions {
		return asksheet.Frame(&u.Kit, gtx, kit.Labelled("sheet:plan-sign-in", u.planSignInContent(p, body, focus)))
	})
}

func (u *UI) planSignInContent(p core.PlanSignIn, body PlanSignInBody, focus bool) layout.Widget {
	st := &u.planSignInSheet
	return func(gtx layout.Context) layout.Dimensions {
		defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
		event.Op(gtx.Ops, &st.tag)
		u.NoTabStop(&st.tag)
		if focus {
			st.land = false
			switch {
			case body.Live:
				gtx.Execute(key.FocusCmd{Tag: &st.code})
			case body.Name:
				gtx.Execute(key.FocusCmd{Tag: &st.name})
			default:
				gtx.Execute(key.FocusCmd{Tag: &st.tag})
				st.land, st.landed = true, false
			}
		}
		if st.land {
			u.planSignInLand(gtx, body)
		}
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		children := []layout.FlexChild{
			layout.Rigid(u.Area("plan-sign-in:title", u.Label(theme.FontUIBold, theme.TextSizeTitle, theme.Text, body.Title).Layout)),
		}
		if body.Reason != "" {
			children = append(children, kit.Vspace(4), layout.Rigid(u.signInPara("plan-sign-in:reason", body.Reason, theme.Text, theme.TextSizeNote)))
		}
		if body.Text != "" {
			children = append(children, kit.Vspace(4), layout.Rigid(u.signInPara("plan-sign-in:text", body.Text, theme.TextDim, theme.TextSizeNote)))
		}
		if body.Screen {
			children = append(children, kit.Vspace(10), layout.Rigid(u.planSignInScreen(p, body)))
		}
		if body.Red != "" {
			children = append(children, kit.Vspace(8), layout.Rigid(u.signInPara("plan-sign-in:red", body.Red, theme.Danger, theme.TextSizeNote)))
		}
		if body.State != "" {
			children = append(children, kit.Vspace(10), layout.Rigid(u.signInStateBox(core.SignInView{}, SignInBody{Title: body.State, Line: body.Line, Mark: body.Mark})))
		}
		if body.Name {
			children = append(children, kit.Vspace(12), layout.Rigid(u.planSignInName()))
		}
		children = append(children,
			kit.Vspace(14),
			layout.Rigid(kit.Hline(theme.BorderLight)),
			kit.Vspace(10),
			layout.Rigid(u.planSignInFoot(body)),
		)
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	}
}

func (u *UI) planSignInLand(gtx layout.Context, body PlanSignInBody) {
	st := &u.planSignInSheet
	if at := u.FocusedTag(gtx); st.landed && at != nil && at != event.Tag(&st.tag) {
		st.land = false
		return
	}
	st.landed = true
	if left := uiview.SwapGuard - gtx.Now.Sub(st.since); left > 0 {
		gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(left)})
		return
	}
	for _, b := range body.Buttons {
		if c := st.clicks[b.ID]; b.Primary && b.Off == "" && c != nil {
			gtx.Execute(key.FocusCmd{Tag: c})
			st.land = false
		}
	}
}

func (u *UI) planSignInSheetKeys(gtx layout.Context, p core.PlanSignIn, body PlanSignInBody) {
	st := &u.planSignInSheet
	for {
		ev, ok := gtx.Event(key.FocusFilter{Target: &st.tag},
			key.Filter{Name: key.NameReturn, Required: key.ModShortcut})
		if !ok {
			break
		}
		e, ok := ev.(key.Event)
		if !ok || e.State != key.Press || e.Repeat || gtx.Now.Sub(st.since) < uiview.SwapGuard {
			continue
		}
		for _, b := range body.Buttons {
			if b.Primary && b.Off == "" && b.Do != nil {
				b.Do()
			}
		}
	}
	for {
		ev, ok := st.code.Update(gtx)
		if !ok {
			break
		}
		if _, ok := ev.(widget.SubmitEvent); ok && u.planSignIns != nil {
			u.planSignIns.TypePlanSignIn(p.ID, st.code.Text())
			st.code.SetText("")
		}
	}
}

func (u *UI) planSignInEscape() bool {
	p, ok := u.PlanSignInShown()
	if !ok || u.signInSheetOpen() {
		return false
	}
	u.sink.Push(core.ClosePlanSignIn{ID: p.ID})
	u.WakeAt(u.now)
	return true
}

func (u *UI) planSignInScreen(p core.PlanSignIn, b PlanSignInBody) layout.Widget {
	st := &u.planSignInSheet
	st.code.SingleLine, st.code.Submit = true, true
	return func(gtx layout.Context) layout.Dimensions {
		if st.link.Clicked(gtx) && u.planSignIns != nil {
			u.planSignIns.OpenPlanSignInLink(p.ID)
		}
		screen, link := "", ""
		if u.planSignIns != nil {
			screen, link = u.planSignIns.PlanSignInScreen(p.ID)
		}
		screen = said.Tail(screen, 12)
		live := b.Live && u.planSignIns != nil && screen != ""
		if screen == "" && b.Live {
			screen = "Starting claude…"
		}
		ink := theme.Text
		if b.Grey || !live && !b.Checking {
			ink = theme.TextDim
		}
		return layout.Background{}.Layout(gtx,
			func(gtx layout.Context) layout.Dimensions {
				kit.GroupFace(gtx, gtx.Constraints.Min)
				return layout.Dimensions{Size: gtx.Constraints.Min}
			},
			func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return layout.Inset{Top: 8, Bottom: 8, Left: 10, Right: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					var rows []layout.FlexChild
					for i, line := range strings.Split(screen, "\n") {
						isLink := link != "" && linkPart(link, line) && !b.Grey
						rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if isLink {
								l := u.Label(theme.FontMono, theme.TextSizeSmall, theme.Accent, line)
								l.MaxLines = 0
								return u.RingedLine(gtx, &st.link, func(gtx layout.Context) layout.Dimensions {
									return st.link.Layout(gtx, kit.Labelled("plan-sign-in:link", l.Layout))
								})
							}
							l := u.Label(theme.FontMono, theme.TextSizeSmall, ink, line)
							l.MaxLines, l.LineHeightScale = 0, 1.4
							if i == 0 {
								return u.Area("plan-sign-in:screen", l.Layout)(gtx)
							}
							return l.Layout(gtx)
						}))
					}
					if live {
						rows = append(rows, layout.Rigid(u.fieldEditor("plan-sign-in:type", &st.code, "type or paste here, then "+keymap.KeyWord(key.NameReturn), theme.TextSizeSmall)))
					}
					if b.Checking {
						rows = append(rows, layout.Rigid(u.signInPara("plan-sign-in:checking", "Checking which account signed in…", theme.TextDim, theme.TextSizeSmall)))
					}
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
				})
			})
	}
}

func (u *UI) planSignInName() layout.Widget {
	st := &u.planSignInSheet
	st.name.SingleLine = true
	label := func(text string) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Dp(56)
			return u.Label(theme.FontUI, theme.TextSize, theme.TextDim, text).Layout(gtx)
		}
	}
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(label("Name")),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						w := min(gtx.Dp(220), gtx.Constraints.Max.X)
						gtx.Constraints.Min.X, gtx.Constraints.Max.X = w, w
						return u.UIField(gtx, "field:plan-sign-in-name", &st.name, "Name")
					}),
					kit.Hspace(10),
					layout.Flexed(1, u.signInPara("plan-sign-in:name-note", "Shown in the account list and on tabs.", theme.TextDim, theme.TextSizeNote)),
				)
			}),
			kit.Vspace(8),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(label("Use")),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.Switch(gtx, "checkbox:plan-sign-in-new-agents", &st.useNew)
					}),
					kit.Hspace(10),
					layout.Rigid(u.Label(theme.FontUI, theme.TextSize, theme.Text, "New Claude Code agents use it").Layout),
					kit.Hspace(10),
					layout.Flexed(1, u.signInPara("plan-sign-in:use-note", "Off: you pick it per space or tab.", theme.TextDim, theme.TextSizeNote)),
				)
			}),
		)
	}
}

func (u *UI) planSignInFoot(b PlanSignInBody) layout.Widget {
	st := &u.planSignInSheet
	if st.clicks == nil {
		st.clicks = map[string]*widget.Clickable{}
	}
	return func(gtx layout.Context) layout.Dimensions {
		for _, btn := range b.Buttons {
			c := st.clicks[btn.ID]
			if c == nil {
				c = &widget.Clickable{}
				st.clicks[btn.ID] = c
			}
			if c.Clicked(gtx) && btn.Off == "" && btn.Do != nil {
				btn.Do()
			}
		}
		children := []layout.FlexChild{layout.Flexed(1, u.FootRoom("plan-sign-in"))}
		for _, btn := range b.Buttons {
			children = append(children, kit.Hspace(8), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if btn.Off != "" {
					return u.DisabledButton(gtx, btn.ID, btn.Label, btn.Off)
				}
				kind := kit.ButtonPlain
				if btn.Primary {
					kind = kit.ButtonPrimary
				}
				return u.ButtonWith(gtx, st.clicks[btn.ID], btn.ID, kind, kit.ButtonRegular, chordContent(u, btn.Label, btn.Chord, kind))
			}))
		}
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
	}
}
