package settingsview

import (
	"fmt"
	"image"
	"image/color"
	"strings"
	"time"

	"gioui.org/unit"

	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type accountsPage struct {
	list, detail widget.List
	rows         map[core.ID]*widget.Clickable
	sel          core.ID
	add          widget.Clickable
	testAll      widget.Clickable
	types        bool
	typeRows     []agentTypeRow
	editTypes    widget.Clickable
	agentPick    newSpaceAgentPick
	newAgents    newAgentsPick
	groupTop     bool
	addType      widget.Clickable
	saveTypes    widget.Clickable
	typesCancel  widget.Clickable
	offer        map[string]*widget.Bool
	err          string

	testAllShown bool
	outputLinks  map[string]*widget.Clickable
	outputBoxes  map[string]*testOutputBoxState

	joined, inPanel bool

	more             widget.Clickable
	moreMenu         menus.Menu
	renaming         bool
	focusName        bool
	name             widget.Editor
	nameFor          core.ID
	rename           widget.Clickable
	renameCancel     widget.Clickable
	test             widget.Clickable
	useNew           widget.Bool
	signInBtns       map[core.SignInPlace]*widget.Clickable
	signInAnswerBtns map[string]*widget.Clickable
	elseBtn          widget.Clickable
	elseMenu         menus.Menu
	signInLooked     core.ID
	newToken         widget.Editor
	replacing        bool
	replace          widget.Clickable
	saveToken        widget.Clickable
	signInAgain      widget.Clickable
	whatGets         widget.Clickable

	editOn     bool
	editing    core.Account
	opened     time.Time
	editKind   widget.Clickable
	save       widget.Clickable
	team       bool
	saveFor    [2]widget.Clickable
	useTeam    widget.Clickable
	forSpace   core.ID
	sheetSpace string
	placeX     []widget.Clickable
	placeAdd   widget.Clickable
	placeOK    widget.Clickable
	placeOpen  bool
	placeVar   widget.Editor
	savedAt    map[core.ID]time.Time
	carried    map[core.ID]core.AccountTest
	testID     core.ID

	sheet string
	gets  agentGetsSheet

	ocRows      map[core.ID]*widget.Clickable
	ocOwn       widget.Clickable
	ocSignIn    widget.Clickable
	ocSignOut   widget.Clickable
	ocUse       [2]widget.Bool
	ocOwnUse    [2]widget.Bool
	ocBoxed     widget.Bool
	forOpencode bool
	ocProv      core.Provider
	ocProvs     [2]widget.Clickable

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
	form        modelForm
	page        modelForm
	pageFor     core.ID
	pageErr     string
	presets     [3]widget.Clickable
	larger      widget.Clickable
	tall        bool
	addTest     widget.Clickable
	next        widget.Clickable
	back        widget.Clickable
	cancel      widget.Clickable
	addOK       widget.Clickable
}

type modelForm struct {
	rows   [4]kit.Combo
	filled [4]bool
	more   []core.GatewayPick
	add    kit.Combo
	del    []widget.Clickable
	was    core.Gateway
	again  widget.Clickable
}

var accountKeeps = []struct {
	minutes int
	label   string
}{{15, "15 minutes"}, {core.DefaultKeep, "An hour"}, {240, "4 hours"}, {core.KeepUntilQuit, "Until bento quits"}}

func (u *SettingsView) AccountGroups() []core.AgentKind {
	return u.State().AccountAgentTypes()
}

func (u *SettingsView) accountsOf(kind core.AgentKind) []core.Account {
	return append(u.State().MacAccounts(kind), u.State().ProjectAccounts(kind)...)
}

func (u *SettingsView) accountsPage(gtx layout.Context) layout.Dimensions {
	p := &u.Settings.acc
	if p.rows == nil {
		p.rows = map[core.ID]*widget.Clickable{}
		p.name.SingleLine, p.name.Submit = true, true
		p.token.SingleLine, p.token.Mask = true, '•'
		p.newToken.SingleLine, p.newToken.Mask = true, '•'
		p.addName.SingleLine, p.value.SingleLine, p.url.SingleLine = true, true, true
		for _, f := range []*modelForm{&p.form, &p.page} {
			for i := range f.rows {
				f.rows[i].Ed.SingleLine = true
			}
			f.add.Ed.SingleLine = true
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
	if p.testAll.Clicked(gtx) && u.AccountsSrc() != nil {
		p.testAllShown, p.adding, p.types = true, false, false
		for _, kind := range u.AccountGroups() {
			for _, a := range u.accountsOf(kind) {
				u.AccountsSrc().TestAccount(a, "")
			}
		}
	}
	if j := &u.Settings.jump; j.pending && j.page == uiview.PageAccounts {
		j.pending = false
		if !p.groupTop && (j.entry == "settings:new-space-agent" || strings.HasPrefix(j.entry, "settings:new-agents:")) {
			p.list.ScrollTo(newAgentsGroupInList)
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

const accountDetailMin unit.Dp = 360

const accountListW unit.Dp = 320

const accountPanelR unit.Dp = 8

func AccountPanelFill() color.NRGBA { return theme.Well }

func (u *SettingsView) accountsPageBody(gtx layout.Context) layout.Dimensions {
	p := &u.Settings.acc
	detail := func(gtx layout.Context) layout.Dimensions {
		return u.pageScrolled(gtx, &p.detail, func(gtx layout.Context) layout.Dimensions {
			if p.testAllShown {
				return u.accountTestAll(gtx)
			}
			return u.accountDetail(gtx)
		})
	}
	p.joined = gtx.Constraints.Max.X >= gtx.Dp(accountListW+16+accountDetailMin)
	p.groupTop = p.joined && gtx.Constraints.Max.Y >= gtx.Dp(newAgentsTopMinH)
	panes := func(gtx layout.Context) layout.Dimensions {
		if !p.joined {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Flexed(0.4, u.accountList),
				kit.Vspace(8),
				layout.Flexed(0.6, u.accountPanel(detail)),
			)
		}
		return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X, gtx.Constraints.Max.X = gtx.Dp(accountListW), gtx.Dp(accountListW)
				return u.accountList(gtx)
			}),
			kit.Hspace(8),
			layout.Flexed(1, u.accountPanel(detail)),
		)
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if !p.groupTop {
				return layout.Dimensions{}
			}
			return layout.Inset{Bottom: 12}.Layout(gtx, u.newAgentsGroup)
		}),
		layout.Flexed(1, panes),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if p.err == "" || p.sheet == "add" {
				return layout.Dimensions{}
			}
			return layout.Inset{Top: 6}.Layout(gtx, u.Area("account:error", u.resultLine(p.err, testFailed)))
		}),
	)
}

func (u *SettingsView) accountPanel(w layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min = gtx.Constraints.Max
		r := gtx.Dp(accountPanelR)
		rr := clip.RRect{Rect: image.Rectangle{Max: gtx.Constraints.Max}, NE: r, SE: r, SW: r, NW: r}
		paint.FillShape(gtx.Ops, AccountPanelFill(), rr.Op(gtx.Ops))
		u.Settings.acc.inPanel = true
		u.Area("account-panel", func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 14, Left: 16, Bottom: 6, Right: 4}.Layout(gtx, w)
		})(gtx)
		u.Settings.acc.inPanel = false
		return layout.Dimensions{Size: gtx.Constraints.Max}
	}
}

func (u *SettingsView) pageScrolled(gtx layout.Context, l *widget.List, w layout.Widget) layout.Dimensions {
	l.Axis = layout.Vertical
	gtx.Constraints.Min.Y = 0
	return u.MaterialList(gtx, l, 1, func(gtx layout.Context, _ int) layout.Dimensions {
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

func (u *SettingsView) dispatchNow(cmd core.Command) error {
	if c, ok := cmd.(core.UpdateAccount); ok {
		if err := u.State().ValidateAccount(c.Account); err != nil {
			return err
		}
	}
	u.Sink().Push(cmd)
	return nil
}

func (u *SettingsView) scriptBox(gtx layout.Context, id string, ed *widget.Editor, hint string, lines int, readOnly bool) layout.Dimensions {
	h := gtx.Dp(8) + lines*gtx.Dp(18)
	gtx.Constraints.Min.Y, gtx.Constraints.Max.Y = h, h
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	border := theme.BorderLight
	if gtx.Source.Focused(ed) {
		border = theme.Accent
	}
	ed.ReadOnly = readOnly
	return layout.Background{}.Layout(gtx,
		func(gtx layout.Context) layout.Dimensions {
			u.AreaFace(gtx, gtx.Constraints.Min, border)
			return layout.Dimensions{Size: gtx.Constraints.Min}
		},
		func(gtx layout.Context) layout.Dimensions {
			return layout.UniformInset(6).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min = gtx.Constraints.Max
				es := u.Editor(ed, hint)
				es.Font = theme.FontMono
				es.TextSize = theme.TextSizeSmall
				es.Color, es.HintColor, es.SelectionColor = theme.Text, theme.TextFaint, theme.TextSelection
				return u.Area(id, es.Layout)(gtx)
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
