package usage

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type whileUntil int

const (
	untilMorning whileUntil = iota
	untilFourHours
	untilReset
	untilTyped
)

const whileSheetWidth = 580

type whileSheet struct {
	until   whileUntil
	untils  [4]widget.Clickable
	percent widget.Editor
	at      widget.Editor
	good    int
	focused bool
	tag     struct{}

	start, cancel, end, done widget.Clickable
	startOff                 widget.Clickable

	preview    []core.WhileAccount
	previewKey whilePreviewKey
}

type whilePreviewKey struct {
	rev     uint64
	percent int
	minute  time.Time
}

func (t *Tab) OpenWhileSheet() {
	s := &whileSheet{good: 10}
	s.percent.SingleLine, s.percent.Filter = true, "0123456789"
	s.percent.SetText("10")
	s.at.SingleLine = true
	t.sheet = s
}

func (t *Tab) SheetOpen() bool { return t.sheet != nil }

func (t *Tab) CloseSheet() bool {
	if t.sheet == nil {
		return false
	}
	t.sheet = nil
	return true
}

func morning(now time.Time) time.Time {
	at := time.Date(now.Year(), now.Month(), now.Day(), 8, 0, 0, 0, now.Location())
	if !at.After(now) {
		at = at.AddDate(0, 0, 1)
	}
	return at
}

func soonestReset(accounts []core.WhileAccount, now time.Time) (time.Time, bool) {
	var best time.Time
	for _, a := range accounts {
		if a.PerToken || !a.Limit.ResetsAt.After(now) {
			continue
		}
		if best.IsZero() || a.Limit.ResetsAt.Before(best) {
			best = a.Limit.ResetsAt
		}
	}
	return best, !best.IsZero()
}

func parseWhileTime(text string, now time.Time) (time.Time, bool) {
	fields := strings.Fields(strings.ToLower(text))
	if len(fields) == 0 || len(fields) > 2 {
		return time.Time{}, false
	}
	clock, err := time.Parse("15:04", fields[len(fields)-1])
	if err != nil {
		return time.Time{}, false
	}
	at := time.Date(now.Year(), now.Month(), now.Day(), clock.Hour(), clock.Minute(), 0, 0, now.Location())
	if len(fields) == 1 {
		if !at.After(now) {
			at = at.AddDate(0, 0, 1)
		}
		return at, true
	}
	day := -1
	for d := time.Sunday; d <= time.Saturday; d++ {
		name := strings.ToLower(d.String())
		if fields[0] == name || fields[0] == name[:3] {
			day = int(d)
		}
	}
	if fields[0] == "tomorrow" {
		day = int(now.AddDate(0, 0, 1).Weekday())
	}
	if day < 0 {
		return time.Time{}, false
	}
	ahead := (day - int(now.Weekday()) + 7) % 7
	at = at.AddDate(0, 0, ahead)
	if !at.After(now) {
		at = at.AddDate(0, 0, 7)
	}
	return at, true
}

const whileTimeWhy = "Type a time as 18:30, or a day and a time as Fri 18:30."

func whilePercentWhy(good int) string {
	return fmt.Sprintf("A budget for a while is between 1 and 100%% of a week. It stays at %d%% until this reads.", good)
}

func readPercent(text string) (int, bool) {
	p, err := strconv.Atoi(strings.TrimSpace(text))
	return p, err == nil && p >= 1 && p <= 100
}

func (s *whileSheet) sheetUntil(now time.Time) (time.Time, bool) {
	switch s.until {
	case untilFourHours:
		return now.Add(4 * time.Hour), true
	case untilReset:
		return soonestReset(s.preview, now)
	case untilTyped:
		return parseWhileTime(s.at.Text(), now)
	}
	return morning(now), true
}

func (t *Tab) LayoutWhileSheet(gtx layout.Context) {
	s := t.sheet
	if s == nil {
		return
	}
	now := gtx.Now
	running, runs := t.State().WhileStatus(now)
	if p, ok := readPercent(s.percent.Text()); ok {
		s.good = p
	}
	if key := (whilePreviewKey{t.State().UsageTabRev, s.good, now.Truncate(time.Minute)}); key != s.previewKey || s.preview == nil {
		s.previewKey, s.preview = key, t.State().WhilePreview(s.good, now)
	}
	until, untilOK := s.sheetUntil(now)
	_, percentOK := readPercent(s.percent.Text())
	canStart := !runs && untilOK && percentOK
	startNow := func() {
		if canStart {
			t.PushCmd(core.StartBudgetWhile{Until: until, Percent: s.good})
			t.sheet = nil
		}
	}
	for i := range s.untils {
		if s.untils[i].Clicked(gtx) {
			s.until = whileUntil(i)
			if s.until == untilTyped {
				gtx.Execute(key.FocusCmd{Tag: &s.at})
			}
		}
	}
	if s.cancel.Clicked(gtx) || s.done.Clicked(gtx) {
		t.sheet = nil
		return
	}
	if s.end.Clicked(gtx) {
		t.PushCmd(core.EndBudgetWhile{})
		t.sheet = nil
		return
	}
	if s.start.Clicked(gtx) {
		startNow()
		if t.sheet == nil {
			return
		}
	}
	targets := []event.Tag{&s.tag, &s.percent, &s.at}
	filters := make([]event.Filter, 0, len(targets)+1)
	filters = append(filters, key.FocusFilter{Target: &s.tag})
	for _, tag := range targets {
		filters = append(filters, key.Filter{Focus: tag, Name: key.NameReturn, Required: keymap.Shortcut()})
	}
	for {
		ev, ok := gtx.Event(filters...)
		if !ok {
			break
		}
		if e, ok := ev.(key.Event); ok && e.State == key.Press && e.Name == key.NameReturn {
			if runs {
				t.sheet = nil
				return
			}
			startNow()
			if t.sheet == nil {
				return
			}
		}
	}
	if !s.focused {
		s.focused = true
		focus := event.Tag(&s.percent)
		if runs {
			focus = &s.tag
		}
		gtx.Execute(key.FocusCmd{Tag: focus})
	}
	t.TextField(&s.percent, uiview.AreaPane)
	t.TextField(&s.at, uiview.AreaPane)
	px := func(n int) unit.Dp { return unit.Dp(float32(n) / gtx.Metric.PxPerDp) }
	t.OverlayAt(gtx, layout.N, layout.Inset{Top: px(t.SheetTop() + gtx.Dp(12))}, whileSheetWidth, "sheet:budget-while", func(gtx layout.Context) layout.Dimensions {
		event.Op(gtx.Ops, &s.tag)
		if runs {
			return t.whileRunning(gtx, s, running, now)
		}
		return t.whileToStart(gtx, s, until, untilOK, canStart, now)
	})
}

func (t *Tab) whileHead(gtx layout.Context, title string) layout.Dimensions {
	return layout.Inset{Left: 20, Right: 20, Top: 16, Bottom: 12}.Layout(gtx, t.Area("budget-while:title", t.Label(theme.FontUIBold, theme.TextSizeTitle, theme.Text, title).Layout))
}

func (t *Tab) whileFoot(gtx layout.Context, buttons ...layout.Widget) layout.Dimensions {
	children := []layout.FlexChild{layout.Flexed(1, t.FootRoom("usage-while"))}
	for i, b := range buttons {
		if i > 0 {
			children = append(children, kit.Hspace(8))
		}
		children = append(children, layout.Rigid(b))
	}
	return layout.Background{}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		kit.FillRect(gtx, gtx.Constraints.Min, theme.SurfaceRaised)
		return layout.Dimensions{Size: gtx.Constraints.Min}
	}, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return layout.Inset{Left: 20, Right: 16, Top: 10, Bottom: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
		})
	})
}

func (t *Tab) whileToStart(gtx layout.Context, s *whileSheet, until time.Time, untilOK, canStart bool, now time.Time) layout.Dimensions {
	reset, hasReset := soonestReset(s.preview, now)
	labels := []string{morningWords(now), "in 4 hours", "the week resets", "a time…"}
	tips := []string{"", "until " + core.UsageClock(now.Add(4*time.Hour), now), "", ""}
	if hasReset {
		tips[2] = "until " + core.UsageClock(reset, now) + ", the soonest week's reset"
	}
	ends := "At " + core.UsageClock(until, now) + " it ends by itself."
	if !untilOK {
		ends = ""
	}
	body := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(t.Label(theme.FontUI, theme.TextSize, theme.Text, "Until").Layout),
				kit.Hspace(10),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return t.untilControl(gtx, s, labels, tips, hasReset)
				}),
			)
		}),
	}
	if s.until == untilTyped {
		body = append(body, kit.Vspace(8), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			why := ""
			if !untilOK {
				why = whileTimeWhy
			}
			return t.whileField(gtx, &s.at, "budget-while:time", "18:30 or Fri 18:30", 160, why)
		}))
	}
	body = append(body,
		kit.Vspace(12),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(t.Label(theme.FontUI, theme.TextSize, theme.Text, "all agents together may use at most").Layout),
				kit.Hspace(8),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return t.whileField(gtx, &s.percent, "budget-while:percent", "", 52, "")
				}),
				kit.Hspace(6),
				layout.Rigid(t.Label(theme.FontUI, theme.TextSize, theme.Text, "% of a week, on each account").Layout),
			)
		}),
	)
	if _, ok := readPercent(s.percent.Text()); !ok {
		body = append(body, kit.Vspace(4), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			l := t.Label(theme.FontUI, theme.TextSizeSmall, theme.Danger, whilePercentWhy(s.good))
			l.MaxLines = 0
			return t.Area("budget-while:percent-why", l.Layout)(gtx)
		}))
	}
	body = append(body, kit.Vspace(12), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return t.whileAccounts(gtx, s.preview, "budget-while:account:")
	}))
	body = append(body, kit.Vspace(10), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		l := t.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Counts what bento's agents use from now. Reached: every agent on that account is held before its next request, and one ask for all of them waits for you. "+t.whileUnlimited()+ends)
		l.MaxLines = 0
		return t.Area("budget-while:explain", l.Layout)(gtx)
	}))
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return t.whileHead(gtx, "Budget for a While") }),
		layout.Rigid(kit.Hline(theme.Border)),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 20, Right: 20, Top: 14, Bottom: 16}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, body...)
			})
		}),
		layout.Rigid(kit.Hline(theme.Border)),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return t.whileFoot(gtx,
				func(gtx layout.Context) layout.Dimensions {
					return t.Button(gtx, &s.cancel, "budget-while:cancel", "Cancel", false)
				},
				func(gtx layout.Context) layout.Dimensions {
					if !canStart {
						return t.ButtonWith(gtx, &s.startOff, "budget-while:start:disabled", kit.ButtonPlain, kit.ButtonRegular, t.ButtonLabel(kit.ButtonRegular, "Start"))
					}
					return t.ChordButton(gtx, &s.start, "budget-while:start", "Start", keymap.Spell("⌘Return"), true)
				},
			)
		}),
	)
}

func (t *Tab) whileUnlimited() string {
	if words := core.UnlimitedWords(t.State().UnlimitedAgents()); words != "" {
		return words + ": not held, not counted. "
	}
	return ""
}

func morningWords(now time.Time) string {
	if at := morning(now); at.Day() == now.Day() {
		return "today 08:00"
	}
	return "tomorrow 08:00"
}

func (t *Tab) whileRunning(gtx layout.Context, s *whileSheet, st core.WhileStatus, now time.Time) layout.Dimensions {
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return t.whileHead(gtx, "Budget for a While: running") }),
		layout.Rigid(kit.Hline(theme.Border)),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 20, Right: 20, Top: 14, Bottom: 16}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						text := fmt.Sprintf("Until %s, all agents together may use at most %d%% of a week, on each account. %sSince %s:", core.UsageClock(st.Until, now), st.Percent, t.whileUnlimited(), core.UsageClock(st.Started, now))
						l := t.Label(theme.FontUI, theme.TextSize, theme.Text, text)
						l.MaxLines = 0
						return t.Area("budget-while:running", l.Layout)(gtx)
					}),
					kit.Vspace(10),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return t.whileAccounts(gtx, st.Accounts, "budget-while:running-account:")
					}),
					kit.Vspace(10),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						l := t.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "One runs at a time. End Now lets every agent it holds go on; its balloon has Undo. At "+core.UsageClock(st.Until, now)+" it ends by itself.")
						l.MaxLines = 0
						return l.Layout(gtx)
					}),
				)
			})
		}),
		layout.Rigid(kit.Hline(theme.Border)),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return t.whileFoot(gtx,
				func(gtx layout.Context) layout.Dimensions {
					return t.Button(gtx, &s.end, "budget-while:end", "End Now", false)
				},
				func(gtx layout.Context) layout.Dimensions {
					return t.ChordButton(gtx, &s.done, "budget-while:done", "Done", keymap.Spell("⌘Return"), true)
				},
			)
		}),
	)
}

func (t *Tab) whileAccounts(gtx layout.Context, accounts []core.WhileAccount, prefix string) layout.Dimensions {
	rows := make([]layout.FlexChild, 0, len(accounts))
	for _, a := range accounts {
		name := a.Name
		if acc, ok := t.State().Account(a.AccountID); ok && acc.Agent.Name() != core.AgentClaude.Name() {
			name += " · " + t.State().AgentTypeName(acc.Agent)
		}
		c := theme.TextDim
		switch {
		case !a.Reached.IsZero():
			c = theme.Danger
		case a.PlanFirst:
			c = theme.StatusColor(core.Working)
		}
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 2, Bottom: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X = gtx.Dp(170)
						l := t.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.Text, name)
						l.MaxLines = 1
						return l.Layout(gtx)
					}),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						l := t.Label(theme.FontUI, theme.TextSizeSmall, c, a.Line)
						l.MaxLines = 0
						return t.Area(prefix+string(a.AccountID), l.Layout)(gtx)
					}),
				)
			})
		}))
	}
	if len(rows) == 0 {
		return t.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "No account has been read yet: it counts from the first reading.").Layout(gtx)
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
}

func (t *Tab) whileField(gtx layout.Context, ed *widget.Editor, id, hint string, width unit.Dp, why string) layout.Dimensions {
	field := func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X, gtx.Constraints.Max.X = gtx.Dp(width), gtx.Dp(width)
		border := theme.BorderLight
		switch {
		case why != "":
			border = theme.Danger
		case gtx.Source.Focused(ed):
			border = theme.Accent
		}
		return t.InputBox(gtx, border, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			es := t.Editor(ed, hint)
			es.Font, es.TextSize, es.Color, es.HintColor, es.SelectionColor = theme.FontMono, theme.TextSize, theme.Text, theme.TextFaint, theme.TextSelection
			return t.Area(id, es.Layout)(gtx)
		})
	}
	if why == "" {
		return field(gtx)
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(field),
		kit.Vspace(4),
		layout.Rigid(t.Area(id+"-why", t.Label(theme.FontUI, theme.TextSizeSmall, theme.Danger, why).Layout)),
	)
}

func (t *Tab) untilControl(gtx layout.Context, s *whileSheet, labels, tips []string, hasReset bool) layout.Dimensions {
	children := make([]layout.FlexChild, len(labels))
	for i, name := range labels {
		off := whileUntil(i) == untilReset && !hasReset
		on := whileUntil(i) == s.until
		id := "budget-while:until:" + []string{"morning", "four-hours", "reset", "time"}[i]
		if on {
			id += ":on"
		}
		children[i] = layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			seg := func(gtx layout.Context) layout.Dimensions {
				trackH := gtx.Dp(kit.ControlRegular.Height())
				h := trackH - 2*gtx.Dp(kit.ControlInset)
				return layout.Background{}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					size := gtx.Constraints.Min
					kit.SegThumbFace(gtx, size, trackH, on, !off && s.untils[i].Hovered(), false)
					return layout.Dimensions{Size: size}
				}, func(gtx layout.Context) layout.Dimensions {
					c, f := theme.TextDim, theme.FontUIMedium
					switch {
					case off:
						c = theme.TextFaint
					case on:
						c, f = theme.Text, theme.FontUIBold
					}
					return layout.Inset{Left: 10, Right: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.Y = h
						gtx.Constraints.Max.Y = max(gtx.Constraints.Max.Y, h)
						return layout.Center.Layout(gtx, t.Label(f, kit.ControlRegular.Words(), c, name).Layout)
					})
				})
			}
			if off {
				return t.Tipped(gtx, "tooltip:"+id+":off", "No week has been read yet: there is no reset to end at.", kit.LabelledBox(id+":off", seg))
			}
			btn := func(gtx layout.Context) layout.Dimensions { return s.untils[i].Layout(gtx, kit.Labelled(id, seg)) }
			if tips[i] != "" {
				return t.Tipped(gtx, "tooltip:"+id, tips[i], btn)
			}
			return btn(gtx)
		})
	}
	return layout.Background{}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		kit.WellFace(gtx, gtx.Constraints.Min)
		return layout.Dimensions{Size: gtx.Constraints.Min}
	}, func(gtx layout.Context) layout.Dimensions {
		return layout.UniformInset(kit.ControlInset).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal}.Layout(gtx, children...)
		})
	})
}

func (t *Tab) LayoutWhileStatus(gtx layout.Context) layout.Dimensions {
	if t.State().While == nil {
		return layout.Dimensions{}
	}
	sw := &t.statusWords
	if key := (whilePreviewKey{rev: t.State().UsageTabRev, minute: gtx.Now.Truncate(time.Minute)}); key != sw.key || sw.words == "" {
		sw.key = key
		sw.words, sw.reached, _ = WhileStatusWords(t.State(), gtx.Now)
	}
	words, reached := sw.words, sw.reached
	if t.status.Clicked(gtx) {
		t.OpenWhileSheet()
	}
	c, id := theme.Text, "status:budget-while"
	if reached {
		c, id = theme.Danger, "status:budget-while:reached"
	}
	return layout.Inset{Right: 14}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return t.status.Layout(gtx, kit.Labelled(id, t.Label(theme.FontUI, theme.TextSizeSmall, c, words).Layout))
	})
}

func WhileStatusWords(s *core.State, now time.Time) (words string, reached, ok bool) {
	st, ok := s.WhileStatus(now)
	if !ok {
		return "", false, false
	}
	var first time.Time
	for _, a := range st.Accounts {
		if !a.Reached.IsZero() && (first.IsZero() || a.Reached.Before(first)) {
			first = a.Reached
		}
	}
	if !first.IsZero() {
		return "budget until " + core.UsageClock(st.Until, now) + " · reached " + core.UsageClock(first, now), true, true
	}
	return st.Words, false, true
}

type whileWords struct {
	key     whilePreviewKey
	words   string
	reached bool
}
