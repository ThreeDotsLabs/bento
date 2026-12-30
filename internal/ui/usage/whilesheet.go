package usage

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/asksheet"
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

const whileSheetWidth unit.Dp = 580

type whileSheet struct {
	until   whileUntil
	untils  [4]widget.Clickable
	percent widget.Editor
	at      widget.Editor
	good    int
	focused bool
	tag     struct{}

	start, cancel, end, done widget.Clickable
	frame                    asksheet.Sheet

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
	return fmt.Sprintf("Enter a number between 1 and 100%%. Keeps %d%% until valid.", good)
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
	a := t.whileToStart(gtx, s, until, untilOK, canStart, now)
	if runs {
		a = t.whileRunning(s, running, now)
	}
	macro := op.Record(gtx.Ops)
	asksheet.Scrim(t.Kit, gtx, "sheet:budget-while")
	t.TabScoped(gtx, "sheet:budget-while", func(gtx layout.Context) layout.Dimensions {
		return asksheet.Box{ID: "sheet:budget-while", Width: whileSheetWidth, Top: t.SheetTop() + gtx.Dp(12), Tag: &s.tag}.Layout(t.Kit, t.TabMenus(), gtx, &s.frame, &a)
	})
	kit.Defer(gtx, macro.Stop())
}

func (t *Tab) whileFoot(left *asksheet.Button, buttons ...asksheet.Button) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		var first layout.Widget
		if left != nil {
			first = asksheet.FootButton(t.TabMenus(), *left)
		}
		faces := make([]layout.Widget, len(buttons))
		for i, b := range buttons {
			faces[i] = asksheet.FootButton(t.TabMenus(), b)
		}
		return asksheet.FootRow(gtx, first, t.FootRoom("usage-while"), faces...)
	}
}

func (t *Tab) whileToStart(gtx layout.Context, s *whileSheet, until time.Time, untilOK, canStart bool, now time.Time) asksheet.Ask {
	reset, hasReset := soonestReset(s.preview, now)
	labels := []string{morningWords(now), "in 4 hours", "the week resets", "a time…"}
	tips := []string{"", "until " + core.UsageClock(now.Add(4*time.Hour), now), "", ""}
	if hasReset {
		tips[2] = "until " + core.UsageClock(reset, now) + " (soonest weekly reset)"
	}
	_, percentOK := readPercent(s.percent.Text())
	word := func(text string) layout.FlexChild {
		return layout.Rigid(t.Label(theme.FontUI, theme.TextSize, theme.Text, text).Layout)
	}
	sentence := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, word("Until"), kit.Hspace(10),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return t.untilControl(gtx, s, labels, tips, hasReset) }))
		}),
	}
	if s.until == untilTyped {
		sentence = append(sentence, kit.Vspace(8), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			why := ""
			if !untilOK {
				why = whileTimeWhy
			}
			return t.whileField(gtx, &s.at, "budget-while:time", "18:30 or Fri 18:30", 160, why)
		}))
	}
	sentence = append(sentence, kit.Vspace(12), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			word("all agents together may use at most"), kit.Hspace(8),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return t.whileField(gtx, &s.percent, "budget-while:percent", "", 52, "")
			}),
			kit.Hspace(8), word("% of a week, on each account"))
	}))
	if !percentOK {
		sentence = append(sentence, kit.Vspace(6), layout.Rigid(t.Area("budget-while:percent-why", t.NoteColour(whilePercentWhy(s.good), theme.Danger))))
	}
	body := func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return asksheet.Group(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.UniformInset(asksheet.RowPadX()).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx, sentence...)
					})
				})
			}),
			kit.Vspace(12),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return t.whileAccounts(gtx, s.preview, "budget-while:account:", [2]string{"Used now", "They stop at"}, func(a core.WhileAccount) [2]string {
					return [2]string{wholePercent(a.Stood), whileStops(a)}
				})
			}),
			kit.Vspace(8),
			layout.Rigid(t.Area("budget-while:explain", t.NoteColour("It counts what agents use from now on. An agent whose account reaches it pauses before its next request until you allow more. "+t.whileUnlimited(), theme.TextDim))),
		)
	}
	off := ""
	switch {
	case !percentOK:
		off = whilePercentWhy(s.good)
	case !untilOK:
		off = whileTimeWhy
	}
	says := "It ends by itself " + atClock(core.UsageClock(until, now)) + "."
	if !untilOK {
		says = "It ends by itself at the time you set."
	}
	if canStart {
		off = ""
	}
	return asksheet.Ask{ID: "budget-while", Title: "Budget for a while", Fact: says, Body: body, Answers: t.whileFoot(nil,
		asksheet.Button{Click: &s.cancel, ID: "budget-while:cancel", Label: "Cancel", Chord: keymap.Spell("Esc")},
		asksheet.Button{Click: &s.start, ID: "budget-while:start", Label: "Start", Chord: keymap.Spell("⌘↩"), Kind: kit.ButtonPrimary, Off: off})}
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

func (t *Tab) whileRunning(s *whileSheet, st core.WhileStatus, now time.Time) asksheet.Ask {
	body := func(gtx layout.Context) layout.Dimensions {
		note := "End Now resumes the agents it holds."
		if words := t.whileUnlimited(); words != "" {
			note = words + note
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return t.whileAccounts(gtx, st.Accounts, "budget-while:running-account:", [2]string{"Used since " + core.UsageClock(st.Started, now), "They stop at"}, func(a core.WhileAccount) [2]string {
					return [2]string{core.UsedPercent(a.Used) + " of " + strconv.Itoa(a.MayUse) + "%", whileStops(a)}
				})
			}),
			kit.Vspace(8),
			layout.Rigid(t.NoteColour(note, theme.TextDim)),
		)
	}
	return asksheet.Ask{ID: "budget-while", Title: "Budget for a while",
		Fact: fmt.Sprintf("Until %s, all agents together may use at most %d%% of a week, on each account.", core.UsageClock(st.Until, now), st.Percent),
		Body: body, Answers: t.whileFoot(&asksheet.Button{Click: &s.end, ID: "budget-while:end", Label: "End Now"},
			asksheet.Button{Click: &s.done, ID: "budget-while:done", Label: "Close", Chord: keymap.Spell("Esc")})}
}

func wholePercent(p float64) string { return strconv.Itoa(int(math.Floor(p+1e-6))) + "%" }

func whileStops(a core.WhileAccount) string {
	if a.PlanFirst {
		return "100%"
	}
	return wholePercent(a.HoldsAt)
}

func (t *Tab) whileAccounts(gtx layout.Context, accounts []core.WhileAccount, prefix string, heads [2]string, numbers func(core.WhileAccount) [2]string) layout.Dimensions {
	if len(accounts) == 0 {
		return t.NoteColour("No account has been read yet: it counts from the first reading.", theme.TextDim)(gtx)
	}
	cols := []asksheet.Col{{Head: "Account"}, {Head: heads[0], W: 132, End: true}, {Head: heads[1], W: 92, End: true}}
	return asksheet.Group(gtx, func(gtx layout.Context) layout.Dimensions {
		rows := []layout.FlexChild{layout.Rigid(func(gtx layout.Context) layout.Dimensions { return asksheet.TableHeads(t.TabMenus(), gtx, cols, false) })}
		for _, a := range accounts {
			name := a.Name
			if acc, ok := t.State().Account(a.AccountID); ok && acc.Agent.Name() != core.AgentClaude.Name() {
				name += " · " + t.State().AgentTypeName(acc.Agent)
			}
			cells, under, ink := numbers(a), "", theme.TextDim
			switch {
			case a.PerToken:
				cells, under = [2]string{}, uiview.UpperFirst(a.Line)+"."
			case !a.Reached.IsZero():
				under, ink = "Its agents are held since "+core.UsageClock(a.Reached, t.Now())+".", theme.Danger
			case a.PlanFirst:
				under, ink = "The plan's own limit comes first.", theme.Batch
			}
			rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return asksheet.Hair(gtx, false) }),
				layout.Rigid(t.Area(prefix+string(a.AccountID), func(gtx layout.Context) layout.Dimensions {
					return asksheet.TableLine(gtx, cols, func(gtx layout.Context, i int) layout.Dimensions {
						if i > 0 {
							return t.Label(theme.FontUI, theme.TextSize, theme.Text, cells[i-1]).Layout(gtx)
						}
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
							layout.Rigid(t.Label(theme.FontUI, theme.TextSize, theme.Text, name).Layout),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								if under == "" {
									return layout.Dimensions{}
								}
								return t.NoteColour(under, ink)(gtx)
							}))
					})
				})))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
	})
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
			es.TextSize, es.Color, es.HintColor, es.SelectionColor = theme.TextSize, theme.Text, theme.TextFaint, theme.TextSelection
			return t.Area(id, t.FieldEditor(es, kit.FieldNumber))(gtx)
		})
	}
	if why == "" {
		return field(gtx)
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(field),
		kit.Vspace(4),
		layout.Rigid(t.Area(id+"-why", t.Label(theme.FontUI, theme.TextSizeNote, theme.Danger, why).Layout)),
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
				return t.Tipped(gtx, "tooltip:"+id+":off", "No weekly usage data yet, so reset time is unknown.", kit.LabelledBox(id+":off", seg))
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

func atClock(clock string) string {
	if clock != "" && clock[0] >= '0' && clock[0] <= '9' {
		return "at " + clock
	}
	return clock
}
