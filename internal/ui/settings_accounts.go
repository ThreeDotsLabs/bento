package ui

import (
	"fmt"
	"image"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type AccountsSource interface {
	AddAccount(now time.Time, acc core.Account, token string) error
	AddAccountSignIn(now time.Time, acc core.Account, email string) error
	SetAccountToken(id core.ID, token string) error
	AccountChanged(id core.ID)
	TestAccount(acc core.Account, token string)
	AccountTestOf(id core.ID) (core.AccountTest, bool)
	StartSignIn(kind core.AgentKind)
	SignIn() core.SignInStatus
	SignInToken() string
	CancelSignIn()
	ModelsOf(url string) core.GatewayModels
}

func (u *UI) SetAccounts(s AccountsSource) { u.accountsSrc = s }

type accountsPage struct {
	list, detail widget.List
	rows         map[core.ID]*widget.Clickable
	sel          core.ID
	add          widget.Clickable
	testAll      widget.Clickable
	types        bool
	typeRows     []agentTypeRow
	editTypes    widget.Clickable
	addType      widget.Clickable
	saveTypes    widget.Clickable
	typesCancel  widget.Clickable
	offer        map[string]*widget.Bool
	err          string

	testAllShown bool

	name        widget.Editor
	nameFor     core.ID
	rename      widget.Clickable
	test        widget.Clickable
	useNew      widget.Bool
	ownSignIn   widget.Bool
	remove      widget.Clickable
	newToken    widget.Editor
	replacing   bool
	replace     widget.Clickable
	saveToken   widget.Clickable
	signInAgain widget.Clickable
	whatGets    widget.Clickable

	sheet string
	gets  agentGetsSheet

	adding      bool
	step        int
	draft       core.Account
	agents      []widget.Clickable
	kinds       [3]widget.Clickable
	ways        [6]widget.Clickable
	keyFrom     [4]widget.Clickable
	keepPick    [4]widget.Clickable
	addScroll   widget.List
	examples    bool
	examplesBtn widget.Clickable
	exampleRows [3]widget.Clickable
	addName     widget.Editor
	value       widget.Editor
	script      widget.Editor
	token       widget.Editor
	url         widget.Editor
	models      [3]widget.Editor
	presets     [3]widget.Clickable
	larger      widget.Clickable
	tall        bool
	addTest     widget.Clickable
	next        widget.Clickable
	back        widget.Clickable
	cancel      widget.Clickable
	addOK       widget.Clickable
	pickFor     int
	pick        [3]widget.Clickable
	search      widget.Editor
	sorts       [4]widget.Clickable
	sortBy      int
	picks       []widget.Clickable
	pickList    widget.List
	typed       widget.Clickable
	pickClose   widget.Clickable
}

var accountKeeps = []struct {
	minutes int
	label   string
}{{15, "15 minutes"}, {core.DefaultKeep, "An hour"}, {240, "4 hours"}, {core.KeepUntilQuit, "Until bento quits"}}

func (u *UI) accountGroups() []core.AgentKind {
	out := []core.AgentKind{core.AgentClaude, core.AgentCodex}
	for _, t := range u.state.Settings.AgentTypes {
		if t.Provider != "" {
			continue
		}
		out = append(out, core.AgentKind(t.Command))
	}
	return out
}

func (u *UI) accountsOf(kind core.AgentKind) []core.Account {
	return append(u.state.MacAccounts(kind), u.state.ProjectAccounts(kind)...)
}

func (u *UI) accountsPage(gtx layout.Context) layout.Dimensions {
	p := &u.settings.acc
	if p.rows == nil {
		p.rows = map[core.ID]*widget.Clickable{}
		p.name.SingleLine, p.token.SingleLine, p.token.Mask = true, true, '•'
		p.newToken.SingleLine, p.newToken.Mask = true, '•'
		p.addName.SingleLine, p.value.SingleLine, p.url.SingleLine, p.search.SingleLine = true, true, true, true
		for i := range p.models {
			p.models[i].SingleLine = true
		}
	}
	if p.sel == "" {
		p.sel = core.TerminalAccountID(core.AgentClaude)
	}
	if p.add.Clicked(gtx) {
		u.openAddAccount()
		p.types = false
	}
	if p.editTypes.Clicked(gtx) {
		u.openAgentTypes()
	}
	if p.testAll.Clicked(gtx) && u.accountsSrc != nil {
		p.testAllShown, p.adding, p.types = true, false, false
		for _, kind := range u.accountGroups() {
			for _, a := range u.accountsOf(kind) {
				u.accountsSrc.TestAccount(a, "")
			}
		}
	}
	if p.sheet != "" {
		return layout.Stack{}.Layout(gtx,
			layout.Stacked(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min = gtx.Constraints.Max
				return u.accountsPageBody(gtx)
			}),
			layout.Expanded(u.accountSheet),
		)
	}
	return u.accountsPageBody(gtx)
}

func (u *UI) accountsPageBody(gtx layout.Context) layout.Dimensions {
	p := &u.settings.acc
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			l := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Who pays for an agent's work, and where bento gets the key when an agent asks for one.")
			l.MaxLines = 0
			return l.Layout(gtx)
		}),
		vspace(10),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X, gtx.Constraints.Max.X = gtx.Dp(320), gtx.Dp(320)
					return u.accountList(gtx)
				}),
				layout.Rigid(vline(theme.Border)),
				hspace(16),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return u.pageScrolled(gtx, &p.detail, func(gtx layout.Context) layout.Dimensions {
						if p.testAllShown {
							return u.accountTestAll(gtx)
						}
						return u.accountDetail(gtx)
					})
				}),
			)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if p.err == "" {
				return layout.Dimensions{}
			}
			return layout.Inset{Top: 6}.Layout(gtx, u.area("account:error", u.label(theme.FontUI, theme.TextSizeSmall, sbRed(), p.err).Layout))
		}),
		vspace(6),
		layout.Rigid(u.nowNote),
	)
}

func (u *UI) pageScrolled(gtx layout.Context, l *widget.List, w layout.Widget) layout.Dimensions {
	l.Axis = layout.Vertical
	gtx.Constraints.Min.Y = 0
	return u.materialList(gtx, l, 1, func(gtx layout.Context, _ int) layout.Dimensions {
		return layout.Inset{Right: 10}.Layout(gtx, w)
	})
}

func firstScriptLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i] + " …"
	}
	return s
}

func (u *UI) dispatchNow(cmd core.Command) error {
	if c, ok := cmd.(core.UpdateAccount); ok {
		if err := u.state.ValidateAccount(c.Account); err != nil {
			return err
		}
	}
	u.sink.Push(cmd)
	return nil
}

func (u *UI) cancelSignIn() {
	if u.accountsSrc != nil {
		u.accountsSrc.CancelSignIn()
	}
}

func (u *UI) signInStatus(agent string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		if u.accountsSrc == nil {
			return layout.Dimensions{}
		}
		st := u.accountsSrc.SignIn()
		text, c := "", theme.TextDim
		switch {
		case st.Found:
			text, c = "Token found on its screen", sbGreen()
		case st.Err != "":
			text, c = st.Err+" · paste the token instead", sbAmber()
		case st.Running:
			return u.accountSignInWait(gtx, st, agent)
		default:
			return layout.Dimensions{}
		}
		l := u.label(theme.FontUI, theme.TextSizeSmall, c, text)
		l.MaxLines = 2
		return u.area("account-sign-in", l.Layout)(gtx)
	}
}

func (u *UI) accountSignInWait(gtx layout.Context, st core.SignInStatus, agent string) layout.Dimensions {
	v := signInView{name: agent, words: "Waiting for the browser", ink: theme.Text, detailInk: theme.TextDim, loading: true, waits: true, link: st.Link,
		detail: agent + "'s sign-in page opened in your browser"}
	if !st.Started.IsZero() {
		v.words += " · " + clock(gtx.Now.Sub(st.Started))
		u.wakeAt(st.Started.Add(gtx.Now.Sub(st.Started).Truncate(time.Second) + time.Second))
	}
	c := u.signInControlsOf("account:" + agent)
	if c.copy.Clicked(gtx) && v.link != "" {
		u.pendingCopy, c.copied = v.link, gtx.Now
		u.wakeAt(gtx.Now)
	}
	if c.cancel.Clicked(gtx) {
		u.cancelSignIn()
		u.wakeAt(gtx.Now)
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.signInState(gtx, "account-sign-in", v) }),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.signInLinks(gtx, c, "account-", agent, v, false)
		}),
	)
}

func (u *UI) scriptBox(gtx layout.Context, id string, ed *widget.Editor, hint string, lines int, readOnly bool) layout.Dimensions {
	h := gtx.Dp(8) + lines*gtx.Dp(18)
	gtx.Constraints.Min.Y, gtx.Constraints.Max.Y = h, h
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	border, fill := theme.BorderLight, theme.Bg
	if gtx.Source.Focused(ed) {
		border = theme.Accent
	}
	if readOnly {
		fill = theme.SurfaceRaised
	}
	ed.ReadOnly = readOnly
	return layout.Background{}.Layout(gtx,
		func(gtx layout.Context) layout.Dimensions {
			rr := clip.RRect{Rect: image.Rectangle{Max: gtx.Constraints.Min}, SE: gtx.Dp(theme.Radius), SW: gtx.Dp(theme.Radius), NE: gtx.Dp(theme.Radius), NW: gtx.Dp(theme.Radius)}
			fillRoundRect(gtx, gtx.Constraints.Min, fill, gtx.Dp(theme.Radius))
			u.strokes.rrect(gtx, rr.Rect, gtx.Dp(theme.Radius), 1, border)
			return layout.Dimensions{Size: gtx.Constraints.Min}
		},
		func(gtx layout.Context) layout.Dimensions {
			return layout.UniformInset(6).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min = gtx.Constraints.Max
				es := u.editor(ed, hint)
				es.Font = theme.FontMono
				es.TextSize = theme.TextSizeSmall
				es.Color, es.HintColor, es.SelectionColor = theme.Text, theme.TextFaint, theme.TextSelection
				return u.area(id, es.Layout)(gtx)
			})
		})
}

func keepName(minutes int) string {
	for _, k := range accountKeeps {
		if k.minutes == minutes {
			if minutes == core.KeepUntilQuit {
				return "until bento quits"
			}
			return "for " + strings.ToLower(k.label)
		}
	}
	return fmt.Sprintf("for %d minutes", minutes)
}
