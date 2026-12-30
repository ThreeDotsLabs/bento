package ui

import (
	"slices"
	"strings"

	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/oswords"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/settingsview"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type grantWords struct {
	Box, With, Line, Without, NotHeld, More string
	Own                                     string
}

type lead struct{ lo, up string }

func ownWords(s string) lead  { return lead{s, uiview.UpperFirst(s)} }
func nameFirst(s string) lead { return lead{s, s} }

func (l lead) says(rest string) (after, alone string) { return l.lo + rest, l.up + rest }

func keyAgents(acc core.Account, space string) lead {
	switch {
	case acc.Agent == core.AgentCodex:
		return nameFirst("Codex agents using " + acc.Name)
	case space == "":
		return ownWords("agents using " + acc.Name)
	case space == acc.Name:
		return nameFirst(space + "'s agents")
	}
	return nameFirst(space + "'s agents using " + acc.Name)
}

func keyFrom(acc core.Account, space string) string {
	if space == acc.Name {
		return ", from its space's files,"
	}
	return ", from " + space + "'s files,"
}

func remEnvKeyWords(acc core.Account, h core.RemEnv, agents, space string) grantWords {
	var w grantWords
	name := remenv.Name(h.Facts.Account, h.Name)
	until := " Until you remove it on " + h.Name + "'s page, people who can sign in as " + name
	who := keyAgents(acc, space)
	if acc.Agent == core.AgentCodex && acc.Kind == core.AccountPlan {
		w.Box = "Sign " + h.Name + " in to " + acc.Name + ", for Codex"
		w.With, w.Line = who.says(" can start on " + h.Name + "." + until + " could take a copy of it, which works from anywhere until OpenAI ends it.")
		w.Without = "they don't start on " + h.Name + "."
		w.NotHeld = who.up + " don't start on " + h.Name + " until it is signed in."
		w.More = "A ChatGPT sign-in of " + h.Name + "'s own, not this Mac's: your browser opens once, on this Mac. It goes into the memory of bento's server on " + h.Name + ", never into Codex's container, and renews itself there. Removing it signs it out at OpenAI."
		return w
	}
	w.Box = "Hand over the key of " + acc.Name + " to " + h.Name
	if space != "" {
		w.Box = "Hand over the key of " + acc.Name + keyFrom(acc, space) + " to " + h.Name
	}
	if agents != core.AgentClaude.Display() {
		w.Box += ", for " + agents
	}
	rest := " can start on " + h.Name + "." + until + " could use it too, for more than model requests and with no end date."
	what := "An API key, with no end date."
	if acc.Kind == core.AccountGateway {
		what = "A key of " + gatewayHost(acc) + ", with no end date; bento's server sends it there alone."
	}
	w.More = what + " It goes into the memory of bento's server on " + h.Name + ", never into " + acc.Agent.Name() + "'s container."
	if space != "" {
		rest += " If " + space + "'s script later gives a new key, that one goes over when the next agent starts there."
		w.More = what + " " + space + "'s script reads it on this Mac, as for this Mac's agents; nothing of the script goes to " + h.Name + ". It goes into the memory of bento's server on " + h.Name + ", never into " + acc.Agent.Name() + "'s container."
	}
	w.With, w.Line = who.says(rest)
	w.Without = "they don't start on " + h.Name + "."
	w.NotHeld = who.up + " don't start on " + h.Name + " until it is handed over."
	return w
}

func gatewayHost(acc core.Account) string {
	if u, err := remenv.CheckGatewayURL(acc.Gateway.URL); err == nil {
		return u.Hostname()
	}
	return acc.Gateway.URL
}

type RemEnvGrantRow struct {
	ID                                             string
	Label, Box, Line, With, Without, More          string
	Own                                            string
	Ticked                                         bool
	Tick                                           func(on bool) core.Command
	Held                                           bool
	HeldLine, NotHeldLine                          string
	Hand, Back                                     func()
	BackTitle, BackMessage                         string
	BackLabel, BackAction                          string
	Control                                        string
	Permission                                     bool
	HandLabel, HandAction, HeldWords, NotHeldWords string
}

func or(own, key string) string {
	if own != "" {
		return own
	}
	return key
}

var remEnvGrantSources = []func(u *UI, h core.RemEnv) []RemEnvGrantRow{
	(*UI).remEnvKeyRows,
	(*UI).remEnvOpencodeRows,
	(*UI).remEnvToolsRows,
	(*UI).remEnvMCPRows,
}

func (u *UI) stepGrantRows(h core.RemEnv) []RemEnvGrantRow {
	return slices.DeleteFunc(u.remEnvGrantRows(h), func(r RemEnvGrantRow) bool { return r.Tick == nil })
}

func (u *UI) remEnvGrantRows(h core.RemEnv) []RemEnvGrantRow {
	var out []RemEnvGrantRow
	for _, src := range remEnvGrantSources {
		out = append(out, src(u, h)...)
	}
	return out
}

func (u *UI) remEnvKeyRows(h core.RemEnv) []RemEnvGrantRow {
	var out []RemEnvGrantRow
	for _, acc := range u.state.RemEnvKeyAccounts() {
		acc := acc
		agents := u.state.AccountAgentsDisplay(acc)
		space, label := "", acc.Name
		if acc.Project() {
			if sp, ok := u.state.Space(acc.SpaceID); ok {
				space = sp.Name
			}
			if space != acc.Name {
				label = acc.Name + " · " + space
			}
		}
		w := remEnvKeyWords(acc, h, agents, space)
		out = append(out, RemEnvGrantRow{
			ID: "key:" + string(acc.ID), Label: label, Box: w.Box, Line: w.Line, With: w.With, Without: w.Without, More: w.More,
			Ticked: slices.Contains(h.Choice.Keys, string(acc.ID)),
			Tick: func(on bool) core.Command {
				ch := h.Choice
				ch.Keys = slices.DeleteFunc(slices.Clone(ch.Keys), func(s string) bool { return s == string(acc.ID) })
				if on {
					ch.Keys = append(ch.Keys, string(acc.ID))
				}
				return core.SetRemEnvChoice{ID: h.ID, Choice: ch}
			},
			Held:        slices.Contains(h.Keys, acc.ID),
			HeldLine:    "Kept in the memory of bento's server on " + h.Name + " for " + agents + "'s agents of " + acc.Name + ".",
			NotHeldLine: w.NotHeld,
			Hand: func() {
				if u.remEnvSrc != nil {
					u.remEnvSrc.HandOverRemEnvKey(h.ID, acc.ID)
				}
			},
			Back: func() {
				if u.remEnvSrc != nil {
					u.remEnvSrc.TakeBackRemEnvKey(h.ID, acc.ID)
				}
			},
			BackTitle:   "Remove the key of " + acc.Name + " from " + h.Name + "?",
			BackMessage: "It leaves the memory of bento's server on " + h.Name + ". Agents there on " + acc.Name + " don't start again until it is handed over again. " + acc.Name + " stays on this Mac as it is.",
			BackAction:  "Remove Key",
			Control:     remenv.ControlKeys,
		})
		if acc.Project() {
			r, who := &out[len(out)-1], keyAgents(acc, space)
			r.HeldLine = "Kept in the memory of bento's server on " + h.Name + " for " + who.lo + "; if " + space + "'s script later gives a new key, that one goes over when the next agent starts there."
			r.BackMessage = "It leaves the memory of bento's server on " + h.Name + ". " + who.up + " there don't start again until it is handed over again. " + acc.Name + " stays on this Mac as it is."
		}
		if acc.Agent == core.AgentCodex && acc.Kind == core.AccountPlan {
			r := &out[len(out)-1]
			r.HeldLine = h.Name + "'s own ChatGPT sign-in for " + acc.Name + ", in the memory of bento's server there; it renews itself."
			r.BackTitle = "Remove the ChatGPT sign-in for " + acc.Name + " from " + h.Name + "?"
			r.BackAction = "Remove Sign-In"
			r.BackMessage = "It leaves the memory of bento's server on " + h.Name + " and this Mac's Keychain, and this Mac asks OpenAI to sign it out. " + h.Name + " may have renewed it since this Mac last heard: to be sure, sign that session out at chatgpt.com › Settings › Security. Codex agents there on " + acc.Name + " don't start again until you sign in again."
			r.HandLabel, r.HandAction = "Sign In…", "Sign In Until You Remove It"
			r.HeldWords, r.NotHeldWords = "signed in, renewing itself until you remove it", "not signed in"
		}
	}
	return out
}

type remEnvKeyState struct {
	box  map[string]*widget.Bool
	sent map[string]bool
	hand map[string]*widget.Clickable
	back map[string]*widget.Clickable
}

func (k *remEnvKeyState) boxOf(id string) *widget.Bool {
	if k.box == nil {
		k.box, k.sent = map[string]*widget.Bool{}, map[string]bool{}
	}
	if k.box[id] == nil {
		k.box[id] = &widget.Bool{}
	}
	return k.box[id]
}

func keyClick(m *map[string]*widget.Clickable, id string) *widget.Clickable {
	if *m == nil {
		*m = map[string]*widget.Clickable{}
	}
	if (*m)[id] == nil {
		(*m)[id] = &widget.Clickable{}
	}
	return (*m)[id]
}

func (u *UI) stepKeyWellRows(gtx layout.Context, h core.RemEnv, k *remEnvKeyState) []layout.Widget {
	var out []layout.Widget
	shared := false
	for _, r := range u.stepGrantRows(h) {
		if r.Own != "" && !shared {
			shared = true
			out = append(out, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 12, Right: 12, Top: 10, Bottom: 10}.Layout(gtx, u.Area("remenv-grants:shared", u.NoteColour(grantShared(h), theme.TextDim)))
			})
		}
		b := k.boxOf(r.ID)
		if k.sent[r.ID] && b.Value == r.Ticked {
			k.sent[r.ID] = false
		}
		if !k.sent[r.ID] {
			b.Value = r.Ticked
		}
		if b.Update(gtx) && r.Tick != nil {
			k.sent[r.ID] = true
			u.sink.Push(r.Tick(b.Value))
		}
		id := "remenv-grant:" + r.ID
		out = append(out, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 12, Right: 12, Top: 9, Bottom: 9}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Flexed(1, u.Checkbox("check:"+id, b, r.Box)),
							kit.Hspace(6),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.Caution(gtx, id+":caution", 14) }),
						)
					}),
					kit.Vspace(3),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Left: kit.CheckWords}.Layout(gtx, u.grantLines(id, r))
					}),
				)
			})
		})
	}
	return out
}

func grantShared(h core.RemEnv) string {
	return "Each of these holds until you remove it on " + h.Name + "'s page. People who can sign in as " + remenv.Name(h.Facts.Account, h.Name) + " could make those calls too."
}

func (u *UI) grantLines(id string, r RemEnvGrantRow) layout.Widget {
	if r.Own != "" {
		return u.dimPara(id+":line", r.Own)
	}
	if r.With == "" {
		return u.dimPara(id+":line", r.Line)
	}
	with := u.labelledLine(id+":line", "With it:", r.With)
	if r.Without == "" {
		return with
	}
	without := u.labelledLine(id+":without", "Without it:", r.Without)
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, layout.Rigid(with), kit.Vspace(3), layout.Rigid(without))
	}
}

func (u *UI) labelledLine(id, label, text string) layout.Widget {
	l := noted(sayBold(label + " "))[0]
	l.Color = theme.Text
	return u.Area(id, u.Area(oswords.Say(label+" "+text), u.flow(append(words{l}, noted(say(text))...)...)))
}

func (u *UI) pageGrants(h core.RemEnv) (keys, perms []RemEnvGrantRow) {
	if h.Revision == 0 {
		return nil, nil
	}
	for _, r := range u.remEnvGrantRows(h) {
		if r.Permission {
			perms = append(perms, r)
		} else {
			keys = append(keys, r)
		}
	}
	return keys, perms
}

func (u *UI) pagePermissionRows(gtx layout.Context, b *settingsview.PageRows, h core.RemEnv, live remenv.Live) {
	_, perms := u.pageGrants(h)
	if len(perms) == 0 {
		return
	}
	b.Group("remenv-permissions", "What its agents may use", nil)
	u.pageGrantRows(gtx, b, h, live, &u.remEnvTab(h.ID).keys, perms)
}

func (u *UI) pageKeyRows(gtx layout.Context, b *settingsview.PageRows, h core.RemEnv, live remenv.Live, k *remEnvKeyState, grouped bool) {
	keys, _ := u.pageGrants(h)
	if len(keys) > 0 && !grouped {
		b.Group("remenv-grants", remEnvKeysGroup, nil)
	}
	u.pageGrantRows(gtx, b, h, live, k, keys)
}

const remEnvKeysGroup = "Sign-ins and keys"

func (u *UI) askHand(r RemEnvGrantRow) {
	u.askRemEnv(remEnvAsk{Title: r.Box + "?", Message: uiview.JoinNonEmpty(" ", r.Line, r.More), Action: or(r.HandAction, "Hand It Over Until You Remove It"), Do: r.Hand})
}

func (u *UI) askHandOver(h core.RemEnv, id core.ID) {
	for _, r := range u.remEnvKeyRows(h) {
		if r.ID == "key:"+string(id) && r.Hand != nil {
			u.askHand(r)
			return
		}
	}
}

func (u *UI) pageGrantRows(gtx layout.Context, b *settingsview.PageRows, h core.RemEnv, live remenv.Live, k *remEnvKeyState, rows []RemEnvGrantRow) {
	for _, r := range rows {
		r := r
		hand, back := keyClick(&k.hand, r.ID), keyClick(&k.back, r.ID)
		if u.remEnvPressed(gtx, hand) && r.Hand != nil {
			u.askHand(r)
		}
		if u.remEnvPressed(gtx, back) && r.Back != nil {
			u.askRemEnv(remEnvAsk{Title: r.BackTitle, Message: r.BackMessage, Action: r.BackAction, Do: r.Back})
		}
		id := "remenv-grant:" + r.ID
		handID, backID := "btn:remenv-grant-hand:"+r.ID, "btn:remenv-grant-take-back:"+r.ID
		if r.Permission {
			handID, backID = "btn:remenv-permission-allow:"+r.ID, "btn:remenv-permission-take-back:"+r.ID
		}
		t := settingsview.Thing{ID: "remenv-page:" + id, Tile: u.IconMark(remEnvGrantIcon(r)), Name: remEnvGrantName(r.Label)}
		if r.Held {
			state, until, _ := strings.Cut(or(r.HeldWords, "handed over, until you remove it"), ", ")
			t.State, t.StateUnder, t.Ink, t.Line, t.Caution = uiview.UpperFirst(state), uiview.UpperFirst(until), settingsview.StateFine(), r.HeldLine, true
			t.Actions = func(gtx layout.Context) layout.Dimensions {
				return u.doingButton(gtx, live, back, backID, or(r.BackLabel, or(r.BackAction, "Remove")+"…"), r.Control)
			}
		} else {
			t.State, t.Ink, t.Line = uiview.UpperFirst(or(r.NotHeldWords, "not handed over")), settingsview.StateFine(), r.NotHeldLine
			t.Actions = func(gtx layout.Context) layout.Dimensions {
				return u.doingButton(gtx, live, hand, handID, or(r.HandLabel, "Hand It Over…"), r.Control)
			}
		}
		b.Thing(t, r.Label, r.Box)
	}
}

func remEnvGrantName(label string) string {
	if strings.HasPrefix(label, "bento") {
		return label
	}
	return uiview.UpperFirst(label)
}

func remEnvGrantIcon(r RemEnvGrantRow) string {
	switch {
	case r.ID == "tools":
		return "wrench"
	case r.Permission:
		return "plugs-connected"
	}
	return "key"
}

func (u *UI) remEnvOpencodeRows(h core.RemEnv) []RemEnvGrantRow {
	if h.Revision == 0 {
		return nil
	}
	name := remenv.Name(h.Facts.Account, h.Name)
	r := RemEnvGrantRow{
		ID: "opencode-sign-in", Label: "OpenCode",
		Box:         "Sign " + h.Name + " in to an OpenCode account, for OpenCode agents",
		Line:        "OpenCode agents on " + h.Name + " can use OpenCode Zen and Go. Until you sign it out on " + h.Name + "'s page, people who can sign in as " + name + " could take a copy of the sign-in, which works from anywhere until OpenCode ends it.",
		More:        "A sign-in of " + h.Name + "'s own, separate from this Mac's. OpenCode's sign-in opens in a terminal on this Mac, and your browser opens once. The sign-in goes into the memory of bento's server on " + h.Name + ", never into OpenCode's container, and renews itself there.",
		Held:        h.OpencodeSignIn != "",
		HeldLine:    h.Name + "'s own OpenCode sign-in, kept in the memory of bento's server there. It renews itself.",
		NotHeldLine: "OpenCode Zen and Go don't run on " + h.Name + " until you sign it in.",
		Hand:        func() { u.sink.Push(core.SignInRemEnvOpencode{ID: h.ID}) },
		Back:        func() { u.sink.Push(core.SignOutRemEnvOpencode{ID: h.ID}) },
		BackTitle:   "Sign " + h.Name + " out of OpenCode?",
		BackMessage: "The sign-in leaves the memory of bento's server on " + h.Name + " and this Mac's Keychain, and OpenCode Zen and Go don't run there until you sign in again. bento can't end it at OpenCode, so a copy taken on " + h.Name + " before now works until OpenCode ends it.",
		BackLabel:   "Sign Out…", BackAction: "Sign Out",
		HandLabel: "Sign In…", HandAction: "Sign In Until You Sign It Out",
		HeldWords: "signed in as " + h.OpencodeSignIn, NotHeldWords: "not signed in here",
		Control: remenv.ControlKeys,
	}
	return []RemEnvGrantRow{r}
}
