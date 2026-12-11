package ui

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type quitWait struct {
	restart     bool
	then        func()
	began, from time.Time
	seen        map[core.ID]core.QuitHold
	asked       *dialogState
	dont        widget.Clickable
}

func (u *UI) quitHoldsNow() (run, waits []core.QuitHold) {
	for _, h := range u.state.QuitHolds() {
		if h.Runs() {
			run = append(run, h)
		} else {
			waits = append(waits, h)
		}
	}
	return run, waits
}

func (u *UI) movesInFlight() []string {
	run, _ := u.quitHoldsNow()
	out := make([]string, 0, len(run))
	for _, h := range run {
		out = append(out, h.Sentence)
	}
	return out
}

func (u *UI) LeaveNeedsAnswer() bool {
	if u.quitWait != nil || u.CodeView.LeaveNeedsAnswer() || len(u.state.CutByRestart()) > 0 {
		return true
	}
	for _, h := range u.state.QuitHolds() {
		if h.Runs() {
			return true
		}
	}
	return false
}

func (u *UI) AskToLeave(restart bool, leave func()) {
	if u.quitWait != nil {
		return
	}
	then := func() { u.CodeView.AskToLeave(restart, leave) }
	cut := func() {
		if names := u.cutNames(); len(names) > 0 && !restart {
			u.OpenConfirm(quitCutSpec(names, u.state, then))
			return
		}
		then()
	}
	u.askHolds(restart, cut, cut)
}

func quitCutSpec(cut []string, s *core.State, quit func()) uiview.ConfirmSpec {
	agents, shells := s.HelperKeeps()
	return uiview.ConfirmSpec{
		Title:   "Quit Bento?",
		Message: askCost("Quitting", cut, agents, shells, s.WorkingOnRemEnvs(), false),
		Action:  "Quit",
		Do:      quit,
	}
}

func (u *UI) LeaveAnswered(restart, afterMoves bool, leave func()) {
	then := func() { u.CodeView.AskToLeave(restart, leave) }
	if afterMoves && len(u.movesInFlight()) > 0 {
		u.waitHolds(restart, then)
		return
	}
	then()
}

func (u *UI) askHolds(restart bool, after, now func()) {
	run, waits := u.quitHoldsNow()
	if len(run) == 0 {
		now()
		return
	}
	if !slices.ContainsFunc(run, func(h core.QuitHold) bool { return h.Tier == core.TierAsk }) {
		u.waitHolds(restart, after)
		return
	}
	u.OpenConfirm(holdsQuitSpec(quitVerb(restart), run, waits, func() { u.waitHolds(restart, after) }, now))
}

func quitVerb(restart bool) string {
	if restart {
		return "Restart"
	}
	return "Quit"
}

func holdsQuitSpec(verb string, run, waits []core.QuitHold, after, now func()) uiview.ConfirmSpec {
	var title []string
	for _, h := range run {
		title = append(title, h.Sentence)
	}
	action, wait := verb+" After It", verb+" After It waits until the move ended."
	if len(run) > 1 {
		action, wait = verb+" After Them", verb+" After Them waits until they ended."
	} else if run[0].Noun != "move" {
		wait = verb + " After It waits until it ended."
	}
	msg := []string{wait}
	for _, h := range waits {
		msg = append(msg, h.Sentence)
	}
	line, rows := nowSaid(verb, run)
	head := strings.Join(title, "; ")
	if len(run) > 1 {
		head = heldTitle(len(run))
	}
	return uiview.ConfirmSpec{
		Title:       head,
		Message:     strings.Join(msg, "\n"),
		Rows:        rows,
		Action:      action,
		Safe:        true,
		Do:          after,
		Other:       verb + " Now",
		OtherLine:   line,
		OtherBeside: true,
		OtherDo:     now,
	}
}

func nowSaid(verb string, run []core.QuitHold) (line string, rows []uiview.ConfirmRow) {
	if len(run) == 1 {
		if run[0].NowLine == "" {
			return "", nil
		}
		return verb + " Now: " + run[0].NowLine, nil
	}
	for _, h := range run {
		r := uiview.ConfirmRow{Id: "hold:" + string(h.ID), Name: h.Sentence, Prose: true}
		if h.NowLine != "" {
			r.What = verb + " Now: " + h.NowLine
		}
		rows = append(rows, r)
	}
	return "", rows
}

func heldTitle(n int) string {
	return fmt.Sprintf("%d things are still running", n)
}

func (u *UI) waitHolds(restart bool, then func()) {
	u.quitWait = &quitWait{restart: restart, then: then, began: u.now, from: u.now, seen: map[core.ID]core.QuitHold{}}
	u.quitWhenHoldsEnded()
}

func (u *UI) DontQuit() {
	w := u.quitWait
	if w == nil {
		return
	}
	u.quitWait = nil
	if w.asked != nil && u.dialog == w.asked {
		u.CloseDialog()
	}
}

func (u *UI) QuitWaiting() bool { return u.quitWait != nil }

func (u *UI) quitWhenHoldsEnded() {
	w := u.quitWait
	if w == nil {
		return
	}
	if w.asked != nil && u.dialog != w.asked {
		u.quitWait = nil
		return
	}
	run, _ := u.quitHoldsNow()
	running := map[core.ID]bool{}
	for _, h := range run {
		running[h.ID] = true
	}
	for id, h := range w.seen {
		if running[id] {
			continue
		}
		if why, failed := u.state.HoldFailed(id); failed {
			u.DontQuit()
			u.sink.Push(core.AddNotice{Notice: core.Notice{Title: "bento stayed open: " + h.Of + " failed", Body: strings.TrimSuffix(why, ".") + ".", Info: true}})
			return
		}
		delete(w.seen, id)
	}
	for _, h := range run {
		w.seen[h.ID] = h
	}
	if len(run) == 0 {
		u.quitWait = nil
		w.then()
		return
	}
	waited := u.now.Sub(w.from)
	var past []core.QuitHold
	for _, h := range run {
		if h.Limit > 0 && waited >= h.Limit {
			past = append(past, h)
		}
	}
	if len(past) > 0 && w.asked == nil {
		u.askPastLimit(w, past, run)
		return
	}
	u.WakeAt(u.now.Add(time.Second))
}

func (u *UI) askPastLimit(w *quitWait, past, run []core.QuitHold) {
	verb := quitVerb(w.restart)
	line, rows := nowSaid(verb, run)
	h, who := past[0], past[0].Of
	if n := len(past) - 1; n > 0 {
		who += fmt.Sprintf(" and %d more", n)
	}
	if rest, ok := strings.CutPrefix(who, "the "); ok {
		who = "The " + rest
	}
	u.OpenConfirm(uiview.ConfirmSpec{
		Title:   who + ": still running after " + holdTimeWords(u.now.Sub(w.from)),
		Message: "Keep Waiting waits " + holdTimeWords(h.Limit) + " more, then asks again. Cancel takes the " + strings.ToLower(verb) + " back.",
		Rows:    rows,
		Action:  "Keep Waiting",
		Safe:    true,
		Do: func() {
			w.from, w.asked = u.now, nil
		},
		Other:       verb + " Now",
		OtherLine:   line,
		OtherBeside: true,
		OtherDo: func() {
			u.quitWait = nil
			w.then()
		},
	})
	w.asked = u.dialog
}

func holdTimeWords(d time.Duration) string {
	d = d.Round(time.Second)
	switch {
	case d < time.Minute:
		return fmt.Sprintf("%d s", int(d.Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("%d min", int(d.Minutes()))
	case d%time.Hour < time.Minute:
		return fmt.Sprintf("%d h", int(d.Hours()))
	}
	return fmt.Sprintf("%d h %d min", int(d.Hours()), int(d.Minutes())%60)
}

func QuitWaitWords(restart bool, run []core.QuitHold, began, now time.Time) (title, line string) {
	var of []string
	for _, h := range run {
		of = append(of, h.Of)
	}
	ends := " ends"
	if len(of) > 1 {
		ends = " end"
	}
	verb := "quits"
	title = "Quitting bento"
	if restart {
		verb, title = "restarts", "Restarting bento"
	}
	return title, "bento " + verb + " when " + core.JoinNames(of) + ends + " · " + core.WaitClockOf(now.Sub(began))
}

func (u *UI) layoutQuitWait(gtx layout.Context) {
	w := u.quitWait
	if w == nil {
		return
	}
	run, _ := u.quitHoldsNow()
	if len(run) == 0 {
		return
	}
	if w.dont.Clicked(gtx) {
		u.DontQuit()
		return
	}
	u.scrim(gtx, gtx.Constraints.Max)
	if u.dialog.kind == uiview.DialogNone && !gtx.Source.Focused(&w.dont) {
		gtx.Execute(key.FocusCmd{Tag: &w.dont})
	}
	title, line := QuitWaitWords(w.restart, run, w.began, u.now)
	u.TabScoped(gtx, "quit-wait", func(gtx layout.Context) layout.Dimensions {
		return u.quitWaitBox(gtx, w, title, line)
	})
}

func (u *UI) quitWaitBox(gtx layout.Context, w *quitWait, title, line string) layout.Dimensions {
	return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return u.Surface(gtx, gtx.Dp(8), func(gtx layout.Context) layout.Dimensions {
			return layout.UniformInset(theme.Pad*2).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(u.Spinner(theme.StatusColor(core.Working))),
							kit.Hspace(theme.Pad),
							layout.Rigid(kit.LabelledBox("quit-wait:title", u.Label(theme.FontUIBold, theme.TextSize, theme.Text, title).Layout)),
						)
					}),
					kit.Vspace(theme.PadSmall),
					layout.Rigid(kit.LabelledBox("quit-wait:line", u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, line).Layout)),
					kit.Vspace(theme.Pad),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return kit.WordsThen(gtx, theme.Pad, func(gtx layout.Context) layout.Dimensions {
							return u.FootKeys(gtx, "quit-wait")
						}, func(gtx layout.Context) layout.Dimensions {
							return u.Button(gtx, &w.dont, "btn:quit-wait-dont", dontQuitLabel(u), false)
						})
					}),
				)
			})
		})
	})
}

func dontQuitLabel(u *UI) string {
	if u.quitWait != nil && u.quitWait.restart {
		return "Don't Restart"
	}
	return "Don't Quit"
}
