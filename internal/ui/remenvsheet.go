package ui

import (
	"github.com/ThreeDotsLabs/bento/internal/filepick"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
	"image"
	"image/color"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/ui/asksheet"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/settingsview"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type remEnvSheetState struct {
	open                                        bool
	field, port, key                            widget.Editor
	jump                                        string
	jumpMenu                                    menus.Menu
	ask                                         *remEnvAsk
	askBox                                      int
	askFocus                                    bool
	askCancel, askDo, askClose, askAlt, askShow widget.Clickable
	askTick                                     widget.Bool
	viaTerminal                                 string
	answer                                      widget.Editor
	more                                        bool
	pick                                        int
	tag, askTag                                 int
	cancel, connect, foldMore                   widget.Clickable
	retry, output, close                        widget.Clickable
	answerBtn, cancelAsk, term                  widget.Clickable
	rows                                        [maxRemEnvRows]widget.Clickable
	showOutput                                  bool
	asked                                       int
	serverAsked                                 core.ID
	focused                                     bool
	connected                                   bool
}

const maxRemEnvRows = 4

func (u *UI) OpenAddRemEnv() {
	s := &u.remEnvSheet
	s.open, s.pick, s.more, s.showOutput, s.focused, s.connected, s.viaTerminal = true, 0, false, false, false, false, ""
	s.field.SingleLine, s.port.SingleLine, s.key.SingleLine = true, true, true
	s.field.Submit = true
	s.field.SetText("")
	s.port.SetText("")
	s.key.SetText("")
	s.jump = ""
	if u.remEnvSrc != nil {
		u.remEnvSrc.ForgetRemEnvConnect()
		u.remEnvSrc.RefreshSSHConfig()
	}
}

func (u *UI) AddRemEnvOpen() bool { return u.remEnvSheet.open }

type remEnvRow struct {
	name, where string
	typed       bool
	port        int
}

func (u *UI) remEnvRows() (rows []remEnvRow, more int, total int) {
	s := &u.remEnvSheet
	typed := strings.TrimSpace(s.field.Text())
	var list []remenv.ConfigHost
	if u.remEnvSrc != nil {
		list, _ = u.remEnvSrc.SSHConfigHosts()
	}
	total = len(list)
	exact := false
	var match []remEnvRow
	q := strings.ToLower(typed)
	account, machine := "", q
	if i := strings.LastIndex(typed, "@"); i >= 0 {
		account, machine = typed[:i+1], q[i+1:]
	}
	for _, c := range list {
		r := remEnvRow{name: c.Name, where: c.Where()}
		found := q == "" || strings.Contains(strings.ToLower(c.Name), q) || strings.Contains(strings.ToLower(c.Where()), q)
		if c.Known {
			r.name, r.port = account+c.Name, c.Port
			found = strings.Contains(strings.ToLower(c.Name), machine)
		}
		if found {
			match = append(match, r)
		}
		if r.name == typed {
			exact = true
		}
	}
	if typed != "" && !exact {
		rows = append(rows, remEnvRow{name: typed, where: u.newRemEnvWords(), typed: true})
	}
	for _, r := range match {
		if len(rows) == maxRemEnvRows {
			more++
			continue
		}
		rows = append(rows, r)
	}
	return rows, more, total
}

func remEnvListFrom(list []remenv.ConfigHost) string {
	config, known := false, false
	for _, c := range list {
		if c.Known {
			known = true
		} else {
			config = true
		}
	}
	switch {
	case config && known:
		return "From ~/.ssh/config and ~/.ssh/known_hosts"
	case known:
		return "From ~/.ssh/known_hosts"
	}
	return "From ~/.ssh/config"
}

func (u *UI) newRemEnvWords() string {
	s := &u.remEnvSheet
	port := strings.TrimSpace(s.port.Text())
	if port == "" {
		port = "22"
	}
	words := []string{"port " + port}
	if k := strings.TrimSpace(s.key.Text()); k != "" {
		words = append(words, "key "+filepath.Base(k))
	} else {
		words = append(words, "the keys ssh already uses")
	}
	if s.jump != "" {
		words = append(words, "through "+s.jump)
	}
	return strings.Join(words, " · ")
}

func (u *UI) remEnvTarget() (name string, t remenv.Target, problem string) {
	s := &u.remEnvSheet
	rows, _, _ := u.remEnvRows()
	if len(rows) == 0 {
		return "", remenv.Target{}, "Type a host, as after ssh"
	}
	r := rows[min(s.pick, len(rows)-1)]
	t = remenv.Target{Dest: r.name, Key: strings.TrimSpace(s.key.Text()), Jump: s.jump}
	t.Port = r.port
	if p := strings.TrimSpace(s.port.Text()); p != "" {
		n, err := strconv.Atoi(p)
		if err != nil {
			return "", t, "The port is a number"
		}
		t.Port = n
	}
	if err := t.Validate(); err != nil {
		return "", t, err.Error()
	}
	return r.name, t, ""
}

type remEnvAsk struct {
	Title, Message, Action string
	Safe                   bool
	Do                     func()
	Wide                   bool
	Cancelled              func()
	Cancel                 string
	Alt, AltNote           string
	AltDo                  func()
	Show                   string
	ShowDo                 func()
	Rows                   []remEnvAskRow
	Live                   func() []remEnvAskRow
	CancelNote             string
	Tick, TickLine         string
	Ticked                 *bool
}

func (a *remEnvAsk) LiveRows() []remEnvAskRow {
	if a.Live != nil {
		return a.Live()
	}
	return a.Rows
}

type remEnvAskRow struct{ Head, Text, Dim string }

func (u *UI) askRemEnv(a remEnvAsk) {
	s := &u.remEnvSheet
	s.ask, s.askFocus = &a, false
	s.askTick.Value = a.Ticked != nil && *a.Ticked
	u.main.refocus, u.terminal.refocus = false, false
}

func (u *UI) layoutRemEnvSheets(gtx layout.Context) {
	if u.remEnvSrc == nil {
		return
	}
	over := op.Record(gtx.Ops)
	defer func() { kit.Defer(gtx, over.Stop()) }()
	if q, ok := u.remEnvSrc.RemEnvAsks(); ok {
		u.layoutAskSheet(gtx, q)
		return
	}
	u.remEnvSheet.asked = 0
	u.pollServerAsk()
	if u.remEnvSheet.ask != nil {
		u.layoutRemEnvAsk(gtx)
		return
	}
	if u.remEnvSheet.open {
		u.layoutAddRemEnv(gtx)
	}
}

func (u *UI) layoutRemEnvAsk(gtx layout.Context) {
	s := &u.remEnvSheet
	a := s.ask
	done := func(do bool) {
		s.ask = nil
		u.askRefocus()
		if do && a.Do != nil {
			a.Do()
		}
		if !do && a.Cancelled != nil {
			a.Cancelled()
		}
	}
	for {
		ev, ok := gtx.Event(key.FocusFilter{Target: &s.askBox}, key.Filter{Focus: &s.askBox, Name: key.NameReturn, Optional: key.ModShortcut}, key.Filter{Focus: &s.askBox, Name: key.NameEnter, Optional: key.ModShortcut},
			key.Filter{Focus: &s.askBox, Name: key.NameEscape})
		if !ok {
			break
		}
		if e, ok := ev.(key.Event); ok && e.State == key.Press {
			done(e.Name != key.NameEscape && e.Modifiers.Contain(key.ModShortcut))
			return
		}
	}
	if s.askCancel.Clicked(gtx) || s.askClose.Clicked(gtx) {
		done(false)
		return
	}
	if a.Ticked != nil {
		*a.Ticked = s.askTick.Value
	}
	if s.askDo.Clicked(gtx) {
		done(true)
		return
	}
	if s.askAlt.Clicked(gtx) && a.AltDo != nil {
		s.ask = nil
		a.AltDo()
		return
	}
	if s.askShow.Clicked(gtx) && a.ShowDo != nil {
		s.ask = nil
		a.ShowDo()
		return
	}
	width := unit.Dp(480)
	if a.Wide {
		width = 640
	}
	u.sheetFrame(gtx, "sheet:remenv-ask", width, func(gtx layout.Context) layout.Dimensions {
		defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
		event.Op(gtx.Ops, &s.askBox)
		if !s.askFocus {
			gtx.Execute(key.FocusCmd{Tag: &s.askBox})
			s.askFocus = true
		}
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		ink := settingsview.SbRed()
		if a.Safe {
			ink = theme.Text
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, u.Area("remenv-ask:title", u.wrapText(theme.FontUIBold, theme.TextSizeTitle, theme.Text, a.Title))),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.IconButton(gtx, &s.askClose, "btn:remenv-ask-close", u.icons.Close, false, 16)
					}),
				)
			}),
			kit.Vspace(12),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if a.Message == "" {
					return layout.Dimensions{}
				}
				return u.para("remenv-ask:message", a.Message, theme.Text)(gtx)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				facts := a.LiveRows()
				rows := make([]layout.FlexChild, 0, 3*len(facts))
				for i, r := range facts {
					if i > 0 || a.Message != "" {
						rows = append(rows, kit.Vspace(12))
					}
					if r.Head != "" {
						rows = append(rows,
							layout.Rigid(u.Area("remenv-ask:row-head:"+strconv.Itoa(i), u.wrapText(theme.FontUIBold, theme.TextSize, theme.Text, r.Head))),
							kit.Vspace(2))
					}
					rows = append(rows, layout.Rigid(u.para("remenv-ask:row:"+strconv.Itoa(i), r.Text, theme.Text)))
					if r.Dim != "" {
						rows = append(rows, kit.Vspace(2), layout.Rigid(u.dimPara("remenv-ask:row-dim:"+strconv.Itoa(i), r.Dim)))
					}
				}
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if a.Tick == "" || a.Ticked == nil {
					return layout.Dimensions{}
				}
				return layout.Inset{Top: 14}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(u.Checkbox("remenv-ask:tick", &s.askTick, a.Tick)),
						kit.Vspace(4),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if a.TickLine == "" {
								return layout.Dimensions{}
							}
							return layout.Inset{Left: 26}.Layout(gtx, u.dimPara("remenv-ask:tick-line", a.TickLine))
						}),
					)
				})
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if a.Alt == "" {
					return layout.Dimensions{}
				}
				return layout.Inset{Top: 14}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							gtx.Constraints.Min.X = 0
							return u.Button(gtx, &s.askAlt, "btn:remenv-ask-alt", a.Alt, false)
						}),
						kit.Vspace(6),
						layout.Rigid(u.dimPara("remenv-ask:alt-note", a.AltNote)),
					)
				})
			}),
			kit.Vspace(16),
			layout.Rigid(kit.Hline(theme.BorderLight)),
			kit.Vspace(12),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						if a.Show == "" {
							return u.dimPara("remenv-ask:keys", keymap.KeyWord(key.NameReturn)+" cancels")(gtx)
						}
						full := gtx.Constraints.Max.X
						gtx.Constraints.Min.X = 0
						dims := u.Button(gtx, &s.askShow, "btn:remenv-ask-show", a.Show, false)
						dims.Size.X = full
						return dims
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						cancel := a.Cancel
						if cancel == "" {
							cancel = "Cancel"
						}
						return u.Button(gtx, &s.askCancel, "btn:remenv-ask-cancel", cancel, false)
					}),
					kit.Hspace(8),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.ButtonWith(gtx, &s.askDo, "btn:remenv-ask-do", kit.ButtonPlain, kit.ButtonRegular, func(color.NRGBA) layout.Widget {
							return func(gtx layout.Context) layout.Dimensions {
								return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
									layout.Rigid(u.Label(theme.FontUIMedium, kit.ButtonText(kit.ButtonRegular), ink, a.Action).Layout),
									kit.Hspace(8),
									layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, keymap.Spell("⌘Return")).Layout),
								)
							}
						})
					}),
				)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if a.Show == "" {
					return layout.Dimensions{}
				}
				return layout.Inset{Top: 8}.Layout(gtx, u.dimPara("remenv-ask:keys", keymap.KeyWord(key.NameReturn)+" cancels"))
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if a.CancelNote == "" {
					return layout.Dimensions{}
				}
				return layout.Inset{Top: 8}.Layout(gtx, u.dimPara("remenv-ask:cancel-note", a.CancelNote))
			}),
		)
	})
}

func (u *UI) sheetFrame(gtx layout.Context, id string, width unit.Dp, content layout.Widget) {
	win := gtx.Constraints.Max
	paint.FillShape(gtx.Ops, theme.Overlay, clip.Rect{Max: win}.Op())
	u.Area(id+":scrim", func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{Size: win} })(gtx)
	w := min(gtx.Dp(width), win.X-gtx.Dp(32))
	top := gtx.Dp(asksheet.SheetTop)
	defer op.Offset(image.Pt((win.X-w)/2, top)).Push(gtx.Ops).Pop()
	gtx.Constraints = layout.Constraints{Min: image.Pt(w, 0), Max: image.Pt(w, max(win.Y-top-gtx.Dp(20), gtx.Dp(160)))}
	asksheet.Frame(&u.Kit, gtx, kit.Labelled(id, content))
}

func (u *UI) layoutAddRemEnv(gtx layout.Context) {
	s := &u.remEnvSheet
	conn, hasConn := u.remEnvSrc.RemEnvConnecting()
	running := hasConn && conn.Running
	if s.connected && !hasConn {
		s.connected = false
		u.closeAddRemEnv()
		if settingsview.SettingsWindow(u.dialog.kind) {
			u.CloseDialog()
		}
		return
	}
	s.connected = running
	rows, more, total := u.remEnvRows()
	if s.pick >= len(rows) {
		s.pick = max(len(rows)-1, 0)
	}
	for {
		ev, ok := gtx.Event(key.Filter{Focus: &s.field, Name: key.NameDownArrow}, key.Filter{Focus: &s.field, Name: key.NameUpArrow})
		if !ok {
			break
		}
		if e, ok := ev.(key.Event); ok && e.State == key.Press {
			if e.Name == key.NameDownArrow && s.pick < len(rows)-1 {
				s.pick++
			}
			if e.Name == key.NameUpArrow && s.pick > 0 {
				s.pick--
			}
		}
	}
	name, target, problem := u.remEnvTarget()
	connect := func() {
		if problem == "" && !running {
			u.remEnvSrc.ConnectRemEnv(name, target)
		}
	}
	for {
		ev, ok := s.field.Update(gtx)
		if !ok {
			break
		}
		switch ev.(type) {
		case widget.SubmitEvent:
			connect()
		case widget.ChangeEvent:
			s.pick = 0
		}
	}
	for i := range rows {
		if s.rows[i].Clicked(gtx) {
			s.pick = i
			name, target, problem = u.remEnvTarget()
			connect()
		}
	}
	if s.connect.Clicked(gtx) || s.retry.Clicked(gtx) {
		s.viaTerminal = ""
		connect()
	}
	if s.cancel.Clicked(gtx) || s.close.Clicked(gtx) {
		u.closeAddRemEnv()
		return
	}
	if s.foldMore.Clicked(gtx) {
		s.more = !s.more
	}
	if s.output.Clicked(gtx) {
		s.showOutput = !s.showOutput
	}
	u.sheetFrame(gtx, "sheet:add-remenv", 520, func(gtx layout.Context) layout.Dimensions {
		defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
		event.Op(gtx.Ops, &s.tag)
		if !s.focused {
			gtx.Execute(key.FocusCmd{Tag: &s.field})
			s.focused = true
		}
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		children := []layout.FlexChild{
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, u.Area("add-remenv:title", u.Label(theme.FontUIBold, theme.TextSizeTitle, theme.Text, "Add a Remote Environment").Layout)),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.IconButton(gtx, &s.close, "btn:add-remenv-close", u.icons.Close, false, 16)
					}),
				)
			}),
			kit.Vspace(12),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				border := theme.BorderLight
				if gtx.Source.Focused(&s.field) {
					border = theme.Accent
				}
				return u.InputBox(gtx, border, u.fieldEditor("add-remenv:field", &s.field, "user@host, or a name from ~/.ssh/config", theme.TextSizeMono))
			}),
			kit.Vspace(8),
			layout.Rigid(u.dimPara("add-remenv:how", "Type an address, or pick a host ssh already knows.")),
			kit.Vspace(10),
		}
		typed := strings.TrimSpace(s.field.Text())
		known, read := u.remEnvSrc.SSHConfigHosts()
		from := remEnvListFrom(known)
		fromHead := func() {
			switch {
			case !read:
				children = append(children, layout.Rigid(u.dimPara("add-remenv:reading", "Reading ~/.ssh/config…")), kit.Vspace(4))
			case total == 0:
			case typed == "":
				children = append(children, layout.Rigid(u.dimPara("add-remenv:from", from+" · "+strconv.Itoa(total)+" hosts")), kit.Vspace(4))
			case len(rows) == 0 || len(rows) == 1 && rows[0].typed:
				children = append(children, layout.Rigid(u.dimPara("add-remenv:from", from+" · no name matches")), kit.Vspace(4))
			default:
				children = append(children, layout.Rigid(u.dimPara("add-remenv:from", from)), kit.Vspace(4))
			}
		}
		if len(rows) == 0 || !rows[0].typed {
			fromHead()
		}
		for i, r := range rows {
			i, r := i, r
			if r.typed {
				children = append(children, layout.Rigid(u.dimPara("add-remenv:new", "A new host")), kit.Vspace(4))
			}
			if i == 1 && rows[0].typed {
				children = append(children, kit.Vspace(6))
				fromHead()
			}
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				id := "add-remenv:row:" + r.name
				return u.ClickRow(gtx, &s.rows[i], id, i == s.pick, 32, func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: 8, Right: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(u.Label(theme.FontMono, theme.TextSizeMono, theme.Text, r.name).Layout),
							kit.Hspace(12),
							layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, r.where).Layout),
						)
					})
				})
			}))
		}
		if len(rows) == 1 && rows[0].typed {
			children = append(children, kit.Vspace(6))
			fromHead()
		}
		if more > 0 {
			children = append(children, kit.Vspace(4), layout.Rigid(u.dimPara("add-remenv:more", strconv.Itoa(more)+" more: type to find one")))
		}
		children = append(children, kit.Vspace(8), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.disclosure(gtx, &s.foldMore, "add-remenv:options", "Port, key, jump host", s.more)
		}))
		if s.more {
			children = append(children, kit.Vspace(6), layout.Rigid(u.remEnvOptions()),
				kit.Vspace(6), layout.Rigid(u.dimPara("add-remenv:options-line", "bento passes these to ssh. It writes nothing into ~/.ssh/config.")))
		}
		switch {
		case s.viaTerminal != "" && !running:
			children = append(children, kit.Vspace(10), layout.Rigid(u.para("add-remenv:via-terminal",
				"ssh asks in a tab of its own, \"ssh "+s.viaTerminal+"\", in the window. Once ssh got in there, Connect again here: bento goes through that connection.", theme.Text)))
		case hasConn && !running:
			children = append(children, kit.Vspace(10), layout.Rigid(u.connectProblem(conn)))
		}
		children = append(children, kit.Vspace(14), layout.Rigid(kit.Hline(theme.BorderLight)), kit.Vspace(10),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				hint := "↑↓ pick · " + keymap.KeyWord(key.NameReturn) + " connects"
				if running {
					hint = connectingWords(conn, gtx.Now)
					gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(time.Second)})
				}
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, u.dimPara("add-remenv:hint", hint)),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.Button(gtx, &s.cancel, "btn:add-remenv-cancel", "Cancel", false)
					}),
					kit.Hspace(8),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if problem != "" && !running {
							return u.DisabledButton(gtx, "btn:add-remenv-connect", "Connect", problem)
						}
						return u.BusyButton(gtx, &s.connect, "btn:add-remenv-connect", "Connect", true, running)
					}),
				)
			}))
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})
}

func (u *UI) remEnvOptions() layout.Widget {
	s := &u.remEnvSheet
	row := func(id, name string, w layout.Widget) layout.FlexChild {
		return layout.Rigid(u.Area(id, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 6, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X, gtx.Constraints.Max.X = gtx.Dp(96), gtx.Dp(96)
						return u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, name).Layout(gtx)
					}),
					layout.Flexed(1, w),
				)
			})
		}))
	}
	return func(gtx layout.Context) layout.Dimensions {
		return u.Box(gtx, theme.BorderLight, theme.SurfaceRaised, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 14, Right: 14, Top: 4, Bottom: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					row("add-remenv:port-row", "Port", func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X, gtx.Constraints.Max.X = 0, gtx.Dp(76)
						return u.Field("add-remenv:port", "", &s.port, "22", false)(gtx)
					}),
					row("add-remenv:key-row", "Key", u.PathAround("add-remenv:key", &s.key, uiview.PathOpts{Kind: filepick.File, Title: "The ssh key to use", Button: "Choose Key", Hidden: true},
						u.Field("add-remenv:key", "", &s.key, "~/.ssh/id_ed25519", false))),
					row("add-remenv:jump-row", "Jump host", func(gtx layout.Context) layout.Dimensions {
						words := s.jump
						if words == "" {
							words = "None"
						}
						return layout.Flex{Axis: layout.Horizontal}.Layout(gtx, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.lookMenuValue(gtx, &s.jumpMenu, "add-remenv:jump", func(gtx layout.Context) layout.Dimensions {
								gtx.Constraints.Min = image.Point{}
								return u.BoxPadded(gtx, theme.BorderLight, theme.Bg, 0, func(gtx layout.Context) layout.Dimensions {
									return layout.Inset{Left: 10, Right: 8, Top: 5, Bottom: 5}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
										return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
											layout.Rigid(u.Label(theme.FontMono, theme.TextSizeMono, theme.Text, words).Layout),
											kit.Hspace(6),
											layout.Rigid(func(gtx layout.Context) layout.Dimensions {
												return uiview.SmallIcon(gtx, u.icons.Dropdown, theme.IconChevron)
											}),
										)
									})
								})
							}, u.jumpMenu)
						}))
					}),
				)
			})
		})
	}
}

func (u *UI) jumpMenu() []menus.MenuItem {
	s := &u.remEnvSheet
	items := []menus.MenuItem{{Id: "jump:none", Label: "None", Ticked: s.jump == "", Action: func() { s.jump = "" }}}
	if u.remEnvSrc == nil {
		return items
	}
	list, _ := u.remEnvSrc.SSHConfigHosts()
	for _, c := range list {
		name := c.Name
		if c.Known || remenv.ValidName(name) != nil {
			continue
		}
		items = append(items, menus.MenuItem{Id: "jump:" + name, Label: name, Hint: c.Where(), Ticked: s.jump == name, Action: func() { s.jump = name }})
	}
	return items
}

func (u *UI) closeAddRemEnv() {
	if c, ok := u.remEnvSrc.RemEnvConnecting(); ok && c.Running {
		u.remEnvSrc.CancelRemEnvConnect()
	}
	u.remEnvSheet.open = false
	u.askRefocus()
}

func connectingWords(c remenv.Connecting, now time.Time) string {
	return core.ChoreLine("Connecting to "+c.Name+"…", remenv.Chore{Who: "ssh is connecting to " + c.Name, Since: c.Since, Typical: c.Typical, Forecast: c.Forecast}, now)
}

func (u *UI) connectProblem(c remenv.Connecting) layout.Widget {
	s := &u.remEnvSheet
	return func(gtx layout.Context) layout.Dimensions {
		switch {
		case c.ChangedKey != nil:
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(u.Area("add-remenv:changed-key", u.wrapText(theme.FontMono, theme.TextSizeSmall, settingsview.SbRed(), c.ChangedKey.Warning))),
				kit.Vspace(6),
				layout.Rigid(u.para("add-remenv:remove-line", c.ChangedKey.RemoveLine(), theme.Text)),
			)
		case c.Sentence != "":
			children := []layout.FlexChild{
				layout.Rigid(u.Area("add-remenv:ssh-said", u.wrapText(theme.FontMono, theme.TextSizeSmall, settingsview.SbRed(), c.Sentence))),
			}
			children = append(children, kit.Vspace(4), layout.Rigid(u.dimPara("add-remenv:nothing-added", "Nothing was added.")))
			if w := u.LocalNetwork("add-remenv", c.Target, c.Sentence, nil); w != nil {
				children = append(children, kit.Vspace(8), layout.Rigid(w))
			}
			children = append(children,
				kit.Vspace(8),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.Button(gtx, &s.retry, "btn:add-remenv-retry", "Try Again", false)
						}),
						kit.Hspace(8),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.Button(gtx, &s.output, "btn:add-remenv-output", "Show ssh's Output", false)
						}),
					)
				}),
			)
			if s.showOutput {
				children = append(children, kit.Vspace(6), layout.Rigid(u.Area("add-remenv:output", u.wrapText(theme.FontMono, theme.TextSizeSmall, theme.TextDim, c.Output))))
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
		}
		return u.para("add-remenv:problem", c.Problem, settingsview.SbRed())(gtx)
	}
}

func (u *UI) layoutAskSheet(gtx layout.Context, q remenv.Question) {
	s := &u.remEnvSheet
	fresh := s.asked != q.Seq
	if fresh {
		s.asked = q.Seq
		s.answer.SetText("")
		s.answer.SingleLine, s.answer.Submit = true, true
		s.answer.Mask = 0
		if q.Kind().Secret() {
			s.answer.Mask = '•'
		}
	}
	for {
		ev, ok := s.answer.Update(gtx)
		if !ok {
			break
		}
		if _, ok := ev.(widget.SubmitEvent); ok {
			u.remEnvSrc.AnswerRemEnvQuestion(s.asked, s.answer.Text())
			s.answer.SetText("")
		}
	}
	if s.answerBtn.Clicked(gtx) {
		u.remEnvSrc.AnswerRemEnvQuestion(s.asked, s.answer.Text())
		s.answer.SetText("")
	}
	if s.cancelAsk.Clicked(gtx) {
		u.remEnvSrc.CancelRemEnvQuestion(s.asked)
	}
	if s.term.Clicked(gtx) {
		u.terminalInstead(q)
	}
	u.sheetFrame(gtx, "sheet:remenv-asks", 520, func(gtx layout.Context) layout.Dimensions {
		defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
		event.Op(gtx.Ops, &s.askTag)
		if fresh {
			gtx.Execute(key.FocusCmd{Tag: &s.answer})
		}
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		title, whose := q.RemEnv+" asks", "These are "+q.RemEnv+"'s words, as its ssh server sent them; what you type goes to "+q.RemEnv+"."
		if k := q.Kind(); k == remenv.AsksHostKey || k == remenv.AsksPassphrase {
			title, whose = "ssh asks, connecting to "+q.RemEnv, "These are ssh's own words; what you type goes to ssh on this Mac and nowhere else."
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(u.Area("remenv-asks:title", u.Label(theme.FontUIBold, theme.TextSizeTitle, theme.Text, title).Layout)),
			kit.Vspace(10),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.Box(gtx, theme.BorderLight, theme.SurfaceRaised, u.Area("remenv-asks:prompt", u.wrapText(theme.FontMono, theme.TextSizeMono, theme.Text, strings.TrimRight(q.Prompt, " "))))
			}),
			kit.Vspace(10),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.InputBox(gtx, theme.Accent, u.fieldEditor("remenv-asks:field", &s.answer, "", theme.TextSizeMono))
			}),
			kit.Vspace(6),
			layout.Rigid(u.dimPara("remenv-asks:words", whose)),
			kit.Vspace(14),
			layout.Rigid(kit.Hline(theme.BorderLight)),
			kit.Vspace(10),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.QuietControl(gtx, &s.term, "btn:remenv-asks-terminal", u.Label(theme.FontUI, theme.TextSize, theme.Accent, "Use a Terminal Instead").Layout)
					}),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Left: theme.Pad}.Layout(gtx, u.FootRoom("remenv-ssh"))
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.Button(gtx, &s.cancelAsk, "btn:remenv-asks-cancel", "Cancel", false)
					}),
					kit.Hspace(8),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.Button(gtx, &s.answerBtn, "btn:remenv-asks-answer", "Answer", true)
					}),
				)
			}),
		)
	})
}

func (u *UI) terminalInstead(q remenv.Question) {
	u.remEnvSrc.RemEnvTerminalInstead(q.RemEnv)
	u.remEnvSheet.viaTerminal = q.RemEnv
}

func (u *UI) remEnvSheetEscape() bool {
	if u.remEnvSrc == nil {
		return false
	}
	if q, ok := u.remEnvSrc.RemEnvAsks(); ok {
		u.remEnvSrc.CancelRemEnvQuestion(q.Seq)
		return true
	}
	if u.remEnvSheet.ask != nil {
		u.remEnvSheet.ask = nil
		u.askRefocus()
		return true
	}
	if u.remEnvSheet.open {
		u.closeAddRemEnv()
		return true
	}
	return false
}
