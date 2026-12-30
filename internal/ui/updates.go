package ui

import (
	"fmt"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/adapters/selfupdate"
	"github.com/ThreeDotsLabs/bento/internal/changelog"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/settingsview"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type UpdateSource interface {
	Snapshot() selfupdate.Status
	Start()
	StartBuild()
	Cancel()
}

type typedUpdates interface{ UpdateCommand() string }

type updateView struct {
	source         UpdateSource
	button, cancel widget.Clickable
	lastError      string
	recovered      selfupdate.Note
	upToDate       time.Time
	held           core.UpdateHeld
	home           string
	heldSaid       bool
	restart        func()
	readyVersion   func() (core.MacVersionSaid, error)
	ready          *readyAnswer
	checking       bool
}

type readyAnswer struct {
	done chan struct{}
	said core.MacVersionSaid
	err  error
}

func (u *UI) SetUpdateReadyVersion(read func() (core.MacVersionSaid, error)) {
	u.updates.readyVersion = read
}

func (u *UI) askReadyVersion() {
	v := &u.updates
	if v.readyVersion == nil || v.ready != nil {
		return
	}
	r := &readyAnswer{done: make(chan struct{})}
	v.ready = r
	read := v.readyVersion
	crash.Go("reading the ready build's version", func() {
		defer close(r.done)
		r.said, r.err = read()
	})
}

func (u *UI) readyMacVersion() (said core.MacVersionSaid, ok, in bool) {
	v := &u.updates
	u.askReadyVersion()
	if v.ready == nil {
		return core.MacVersionSaid{}, false, true
	}
	select {
	case <-v.ready.done:
		return v.ready.said, v.ready.err == nil, true
	default:
		return core.MacVersionSaid{}, false, false
	}
}

func (u *UI) SetUpdates(source UpdateSource) { u.updates.source = source }

func (u *UI) SetUpdateHeld(held core.UpdateHeld, home string) {
	u.updates.held, u.updates.home = held, home
}

func (u *UI) sayUpdateHeld(s selfupdate.Status) {
	v := &u.updates
	if v.heldSaid || !v.held.Held() {
		return
	}
	if !v.held.EachStart() {
		if !s.Available || s.Latest == u.state.Settings.UpdateHeldSaid {
			return
		}
		u.sink.Push(core.UpdateHeldSaid{Version: s.Latest})
	}
	v.heldSaid = true
	u.sink.Push(core.AddNotice{Notice: v.held.Notice(v.home)})
}

func (u *UI) SetUpdateRestart(restart func()) { u.updates.restart = restart }

func (u *UI) updateButton(gtx layout.Context) layout.Dimensions {
	v := &u.updates
	if v.source == nil {
		return layout.Dimensions{}
	}
	s := v.source.Snapshot()
	u.sayUpdateHeld(s)
	if !s.Ready {
		v.ready, v.checking = nil, false
	}
	if s.Error != "" && s.Error != v.lastError {
		u.sink.Push(core.AddNotice{Notice: updateFailed(s)})
	}
	v.lastError = s.Error
	if s.Recovered != (selfupdate.Note{}) && s.Recovered != v.recovered {
		v.recovered = s.Recovered
		u.sink.Push(core.AddNotice{Notice: core.Notice{Title: s.Recovered.Title, Body: s.Recovered.Body}})
	}
	if !s.UpToDateAt.IsZero() && !s.UpToDateAt.Equal(v.upToDate) {
		v.upToDate = s.UpToDateAt
		u.sink.Push(core.AddNotice{Notice: upToDateNotice(s)})
	}
	var w layout.Widget
	switch {
	case s.Busy:
		w = func(gtx layout.Context) layout.Dimensions { return u.updateProgress(gtx, s) }
	case s.Ready && v.checking:
		if _, _, in := u.readyMacVersion(); in {
			v.checking = false
			u.RestartToUpdate()
		}
		w = func(gtx layout.Context) layout.Dimensions {
			return u.Area("btn:app-update", func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(u.Spinner(theme.TextDim)),
					kit.Hspace(6),
					layout.Rigid(u.Label(theme.FontUIMedium, theme.TextSize, theme.TextDim, "Checking the update…").Layout),
				)
			})(gtx)
		}
	case s.Ready:
		u.askReadyVersion()
		if v.button.Clicked(gtx) {
			u.RestartToUpdate()
		}
		w = func(gtx layout.Context) layout.Dimensions {
			return u.Button(gtx, &v.button, "btn:app-update", "Restart to Update", true)
		}
	case s.Available || s.Error != "":
		label := "Update"
		if s.Error != "" {
			label = "Retry Update"
			if s.Build {
				label = "Retry Build"
			}
		}
		if v.button.Clicked(gtx) {
			u.pressUpdate(s)
		}
		w = func(gtx layout.Context) layout.Dimensions {
			return u.Button(gtx, &v.button, "btn:app-update", label, false)
		}
	default:
		return layout.Dimensions{}
	}
	wide := gtx.Constraints.Max.X >= gtx.Dp(whatsNewNarrow)
	const words unit.Dp = 12
	left, right := capsulePad, capsulePad
	if s.Busy || s.Ready && v.checking {
		left = words
		if !wide && (s.Cancelling || !s.Busy) {
			right = words
		}
	}
	return layout.Inset{Right: barGap}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return capsuleGroundAt(gtx, gtx.Dp(left), gtx.Dp(right), kit.BarCapsuleFill(), func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(layout.Spacer{Height: capsuleHeight - 2*capsulePad}.Layout),
				layout.Rigid(w),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if !wide {
						return layout.Dimensions{}
					}
					return layout.Inset{Left: capsulePad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return u.whatsNewButton(gtx, s)
					})
				}),
			)
		})
	})
}

const whatsNewNarrow unit.Dp = 640

func (u *UI) whatsNewButton(gtx layout.Context, s selfupdate.Status) layout.Dimensions {
	if u.whatsNewNew.Clicked(gtx) {
		u.sink.Push(core.OpenWhatsNew{})
	}
	count := ""
	if s.Commits == 0 {
		count = whatsNewCount(u.appVersion, s, u.whatsNewFetched(false), u.whatsNewGap)
	} else {
		count = whatsNewCount(u.appVersion, s, changelog.Fetched{}, u.whatsNewGap)
	}
	label := "What's New"
	if count != "" {
		label += " · " + count
	}
	return u.Button(gtx, &u.whatsNewNew, "btn:whats-new", label, false)
}

func (u *UI) PressUpdate() {
	if u.updates.source == nil {
		return
	}
	u.pressUpdate(u.updates.source.Snapshot())
}

func upToDateNotice(s selfupdate.Status) core.Notice {
	body := "No newer version is out."
	if s.Latest != "" {
		body = s.Latest + " is the latest version."
	}
	return core.Notice{Title: "bento is up to date", Body: body, Info: true}
}

func (u *UI) pressUpdate(s selfupdate.Status) {
	v := &u.updates
	switch {
	case v.source == nil || s.Busy:
	case v.held.Held():
		u.sink.Push(core.AddNotice{Notice: v.held.Notice(v.home)})
	case s.Ready:
		u.RestartToUpdate()
	case s.Build:
		v.source.StartBuild()
	default:
		if t, ok := v.source.(typedUpdates); ok && t.UpdateCommand() != "" {
			u.focusArea = uiview.AreaTerminal
			u.terminal.focusedTab = ""
		}
		v.source.Start()
	}
}

func (u *UI) updateProgress(gtx layout.Context, s selfupdate.Status) layout.Dimensions {
	v := &u.updates
	if v.cancel.Clicked(gtx) && !s.Cancelling {
		v.source.Cancel()
	}
	stage := s.Stage
	if s.Cancelling {
		stage = "Cancelling"
	}
	if !s.Since.IsZero() {
		stage += " · " + elapsedText(gtx.Now.Sub(s.Since))
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(u.Area("btn:app-update", func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(u.Spinner(theme.TextDim)),
				kit.Hspace(6),
				layout.Rigid(u.Label(theme.Digits(theme.FontUIMedium), theme.TextSize, theme.TextDim, stage).Layout),
			)
		})),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if s.Cancelling {
				return layout.Dimensions{}
			}
			return layout.Inset{Left: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.Button(gtx, &v.cancel, "btn:app-update-cancel", "Cancel", false)
			})
		}),
	)
}

func elapsedText(d time.Duration) string {
	if d < time.Minute {
		return fmt.Sprintf("%d s", int(max(d, 0).Seconds()))
	}
	return settingsview.ClockText(d)
}

func (u *UI) RestartToUpdate() {
	v := &u.updates
	if v.restart == nil || v.source == nil || !v.source.Snapshot().Ready {
		return
	}
	if u.dialog.kind != uiview.DialogNone {
		u.sink.Push(core.AddNotice{Notice: core.Notice{Title: "The update is ready", Body: "Answer the open dialog first, then Restart to Update.", Info: true}})
		return
	}
	rows := u.cutRows()
	cut := len(rows)
	said, known, in := u.readyMacVersion()
	if !in {
		v.checking = true
		return
	}
	var e core.UpdateEffect
	if known {
		e = u.state.UpdateEffectOf("", core.MacVersion, said.Version, said.Changes, true)
	}
	if cut == 0 && len(e.Panes) == 0 {
		v.restart()
		return
	}
	spec := uiview.ConfirmSpec{
		Title:   "Restart to update?",
		Message: u.restartAskCost(cut),
		Rows:    rows,
		Action:  "Restart",
		Safe:    true,
		Do:      v.restart,
	}
	if len(e.Panes) > 0 {
		spec.Message, spec.Action = restartsAfterWords(said.App, cut, u.restartAskCost(cut), e), "Restart to Update"
		w := u.rollingWords(core.RollingView{Waiting: e.Panes})
		if e.AtOnce {
			spec.Safe, spec.Plain = false, true
			spec.Rows = append(spec.Rows, uiview.ConfirmRow{Id: "restart-at-once", Kind: "Restart at once", Name: strings.Join(w.WhoAll(), " · "), Prose: true})
		} else {
			keep := w.WhoAll()
			spec.Rows = append(spec.Rows,
				uiview.ConfirmRow{Id: "keep-working", Kind: "Keep working", Name: strings.Join(keep, " · "), Prose: true},
				uiview.ConfirmRow{Id: "then-restart", Kind: "Then restart", Name: w.ThenRestart(), Prose: true})
		}
	}
	u.OpenConfirm(spec)
}

func (u *UI) cutRows() []uiview.ConfirmRow {
	var rows []uiview.ConfirmRow
	now := time.Now()
	for _, ag := range u.state.CutByRestart() {
		rows = append(rows, uiview.ConfirmRow{Id: string(ag.ID), Kind: u.brokenAgentName(ag), Name: u.brokenAgentPlace(ag), What: u.ActivityText(ag, now), Prose: true})
	}
	return rows
}

func (u *UI) AskRestart(restart func()) {
	if u.dialog.kind != uiview.DialogNone {
		u.sink.Push(core.AddNotice{Notice: core.Notice{Title: "bento didn't restart", Body: "A dialog was open. Answer it, then run bento restart again.", Info: true}})
		return
	}
	rows := u.cutRows()
	if len(rows) == 0 {
		restart()
		return
	}
	u.OpenConfirm(uiview.ConfirmSpec{
		Title:   "Restart bento?",
		Message: u.restartAskCost(len(rows)),
		Rows:    rows,
		Action:  "Restart",
		Safe:    true,
		Do:      restart,
	})
}

func restartsAfterWords(app string, cut int, cost string, e core.UpdateEffect) string {
	name := "The new bento"
	if app != "" {
		name = "bento " + app
	}
	head := name + " is ready."
	if cut > 0 {
		head += " " + cost
	}
	if e.AtOnce {
		return head + " " + core.RestartAllWords("that runs in the background", e.Agents(), e.Shells(), e.Ends())
	}
	then := e.Sentence("Restarting", "on this Mac")
	if cut > 0 {
		then = "Then" + strings.TrimPrefix(then, "Restarting keeps everything working; then")
	}
	return head + " " + then
}

func updateFailed(s selfupdate.Status) core.Notice {
	head, rest, _ := strings.Cut(strings.TrimSpace(s.Error), "\n")
	again := "Retry Update"
	if s.Build {
		again = "Retry Build"
	}
	again += " in the title bar tries again."
	body := strings.TrimSuffix(head, ".") + ". " + again
	if i := strings.Index(head, " said: "); i >= 0 {
		if j := strings.LastIndex(head[:i], ". "); j >= 0 {
			body = head[:j+1] + " " + again + " " + head[j+2:]
		}
	}
	n := core.Notice{Title: "App update failed", Body: body}
	out := s.Output
	if rest = strings.TrimLeft(rest, "\n"); out == "" && rest != "" {
		out = rest + "\n"
	}
	n.Failure = &core.FeedbackFailure{Kind: core.FailureUpdate, Sentence: head, Output: out}
	if out != "" {
		n.Progress = &core.NoticeProgress{Output: out, Opened: true}
	}
	return n
}

func (u *UI) restartAskCost(cut int) string {
	agents, shells := u.state.HelperKeeps()
	if cut == 0 {
		return restartCost(0, u.state.WorkingInHelper(), u.state.WorkingOnRemEnvs())
	}
	return askCost("Restarting", make([]string, cut), agents, shells, u.state.WorkingOnRemEnvs(), true)
}
