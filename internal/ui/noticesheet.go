package ui

import (
	"cmp"
	"image"
	"strconv"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/asksheet"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/shipview"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
	"github.com/ThreeDotsLabs/bento/internal/ui/windowview"
)

type noticeLook uint8

const (
	lookBalloon noticeLook = iota
	lookLine
	lookSheet
)

func lookOf(n core.Notice) noticeLook {
	switch {
	case n.Progress != nil && n.Progress.Running, n.Kind == core.ScriptAskKind:
		return lookBalloon
	case hasUndo(n), n.Info && !n.Asks:
		return lookLine
	}
	return lookSheet
}

func undoOf(n core.Notice) int {
	for i, a := range n.Actions {
		if isUndo(a.Label) {
			return i
		}
	}
	return -1
}

func isUndo(label string) bool {
	return label == "Undo" || strings.HasPrefix(label, "Undo ")
}

func drainLeft(n core.Notice, total time.Duration, now time.Time) float32 {
	if total <= 0 {
		return 1
	}
	left := n.Until.Sub(now)
	if n.Held {
		left = n.Left
	}
	return float32(min(max(float64(left)/float64(total), 0), 1))
}

func (u *UI) undoTime(n core.Notice, b *shipview.NoticeButtons, now time.Time) time.Duration {
	if n.Until.IsZero() {
		return 0
	}
	return b.TimeFor(n, now)
}

func (u *UI) noticeLine(gtx layout.Context, n core.Notice, b *shipview.NoticeButtons) layout.Dimensions {
	id := string(n.ID)
	undo := undoOf(n)
	r := asksheet.Result{ID: "notice:" + id, What: n.Title, Line: lineOf(n)}
	if n.Kind == core.AtOnceNoticeKind {
		r.What += "."
	}
	if n.Kind == core.CloseNoticeKind {
		r.Line = uiview.JoinNonEmpty(" · ", r.Line, closeLine(n))
	}
	next := make([]int, 0, len(n.Actions))
	for i, a := range n.Actions {
		if i == undo {
			continue
		}
		next = append(next, i)
		if a.InDots {
			r.Dots = append(r.Dots, asksheet.Item{ID: a.Label, Label: a.Label, Danger: a.Danger})
			continue
		}
		r.Next = append(r.Next, asksheet.Action{ID: a.Label, Label: a.Label})
	}
	openUndo := n.Open != nil && n.OpenLabel == "Undo"
	if n.Open != nil && !openUndo {
		r.Next = append(r.Next, asksheet.Action{ID: "open", Label: openLabel(n)})
	}
	if label := u.settingsLabel(n); label != "" {
		r.Next = append(r.Next, asksheet.Action{ID: "settings", Label: label})
	}
	if n.Kind == core.AtOnceNoticeKind && n.AtOnce != nil {
		if label := u.restartsLabel(n.AtOnce.Changes, ""); label != "" {
			r.Next = append(r.Next, asksheet.Action{ID: "restart-agents", Label: label})
		}
	}
	if _, back := wayBack(n); (back || undo >= 0 || openUndo) && timed(n) {
		total := b.TimeFor(n, gtx.Now)
		r.Drains, r.Left, r.DrainFor = true, drainLeft(n, total, gtx.Now), total
	}
	if undo >= 0 || openUndo {
		d := u.undoTime(n, b, gtx.Now)
		switch {
		case u.closeUndoArmed(n):
			r.Undo = true
			if !n.Until.IsZero() && d > 0 && d.Round(time.Second) != 10*time.Second {
				r.UndoFor = "for " + uiview.ForWords(d)
			}
		default:
			r.Next = append(r.Next, asksheet.Action{ID: "undo", Label: "Undo"})
			if d > 0 && !r.Drains {
				r.Line = uiview.JoinNonEmpty(" · ", r.Line, "Undo for "+uiview.ForWords(d))
			}
		}
	}
	if r.Line != "" {
		r.LineWords = u.noticeWords(n, r.ID+":line", r.Line, cmp.Or(n.Body, r.Line), theme.FontUI, theme.TextSizeNote)
	}
	guarded := b.Guarded(&u.ShipView, gtx, n)
	dims, press := b.Line.Layout(u.MenusOf(), gtx, &r)
	if guarded {
		return dims
	}
	switch {
	case press.Undo || press.Next == "undo":
		u.noticeUndo(n)
	case press.Next == "open":
		u.noticeOpen(n)
	case press.Next == "settings":
		u.noticeSettings(n)
	case press.Next == "restart-agents" && n.AtOnce != nil:
		u.openRestarts(n.AtOnce.Changes, "")
	case press.Next != "" || press.Dots != "":
		for _, i := range next {
			if label := n.Actions[i].Label; label == press.Next || label == press.Dots {
				u.noticeAction(n, n.Actions[i])
			}
		}
	}
	return dims
}

func (u *UI) settingsLabel(n core.Notice) string {
	if n.Kind == core.MarkdownSmartNoticeKind {
		return "Editor Settings…"
	}
	if _, ok := u.noticeSpace(n); !ok {
		return ""
	}
	switch n.Kind {
	case core.TeamNoticeKind:
		return "Show"
	case core.ReviewNoticeKind:
		return "Edit Pattern…"
	}
	return "Space Settings…"
}

func openLabel(n core.Notice) string {
	switch {
	case n.OpenInBody:
		return "Show in Settings"
	case n.OpenLabel != "":
		return n.OpenLabel
	}
	return "Open"
}

func lineOf(n core.Notice) string {
	body, _ := noticeFoot(n)
	return strings.ReplaceAll(body, "\n", " ")
}

func closeLine(n core.Notice) string {
	if len(n.TabIDs) > 1 {
		return "They keep running until the Undo is gone, then stop."
	}
	return "It keeps running until the Undo is gone, then stops."
}

func (u *UI) noticeUndo(n core.Notice) {
	if i := undoOf(n); i >= 0 {
		u.noticeAction(n, n.Actions[i])
		return
	}
	if n.Open != nil {
		u.noticeOpen(n)
	}
}

func (u *UI) noticeAction(n core.Notice, a core.NoticeAction) {
	if a.Cmd == nil {
		return
	}
	if ask, ok := a.Cmd.(core.AskForcePush); ok {
		u.AskForcePush(ask, core.DismissNotice{ID: n.ID})
		return
	}
	if ask, ok := a.Cmd.(core.AskMergeWithAgent); ok {
		for _, sp := range u.state.Spaces {
			for _, wt := range sp.Worktrees {
				if wt.ID != ask.WorktreeID {
					continue
				}
				f, _ := u.FreshnessOf(wt.ID)
				ref := f.Ref
				if ref == "" {
					ref = "origin/main"
				}
				u.mergeWithAgent(sp, wt, ref, ask.Rebase)
			}
		}
		return
	}
	if _, ok := a.Cmd.(core.AskRemove); ok {
		u.sink.Push(a.Cmd)
		return
	}
	if _, ok := a.Cmd.(core.SignInAgain); ok {
		u.RunCommand(a.Cmd)
		return
	}
	u.sink.Push(core.DismissNotice{ID: n.ID})
	u.RunCommand(a.Cmd)
}

func (u *UI) noticeOpen(n core.Notice) {
	u.sink.Push(core.DismissNotice{ID: n.ID})
	if rt, ok := n.Open.(core.RevealThread); ok {
		if wt, t, ok := u.state.Thread(rt.ThreadID); ok {
			u.revealThread(wt, t)
		}
		return
	}
	u.RunCommand(n.Open)
	if n.Kind == core.ReviewNoticeKind {
		u.forgetSpaceConfig()
	}
}

func (u *UI) sheetOf(n core.Notice, b *shipview.NoticeButtons) (a asksheet.Ask, yes, no int) {
	id := string(n.ID)
	a = asksheet.Ask{ID: "notice:" + id, Title: n.Title, Reason: n.Reason, By: n.ReasonBy, ReasonMono: n.ReasonBy == "git", Fold: true}
	body, foot := noticeFoot(n)
	if a.Reason == "" {
		a.Fact = strings.TrimSpace(body + "\n" + foot)
	}
	switch {
	case a.Reason != "":
		face, size := theme.FontUI, theme.TextSize
		if a.ReasonMono {
			face, size = theme.FontMono, theme.TextSizeMono
		}
		shown := "“" + a.Reason + "”"
		if a.By != "" {
			shown += " · " + a.By
		}
		a.Words = u.noticeWords(n, a.ID+":reason", shown, a.Reason, face, size)
	case a.Fact != "":
		a.Words = u.noticeWords(n, a.ID+":reason", a.Fact, a.Fact, theme.FontUI, theme.TextSize)
	}
	for i, r := range n.Rows {
		a.Rows = append(a.Rows, asksheet.Row{ID: "r" + itoa(i), Kind: r.Kind, KindLost: r.Lost, Value: r.Value, Mono: r.Mono})
	}
	if p := n.Progress; p != nil && p.Failed() {
		for i, s := range p.Steps {
			mk := asksheet.MarkSkipped
			switch s.State {
			case core.StepDone:
				mk = asksheet.MarkRan
			case core.StepFailed:
				mk = asksheet.MarkFailed
			}
			a.Rows = append(a.Rows, asksheet.Row{ID: "step" + itoa(i), Mark: mk, Value: s.Name, Aside: s.Sub})
		}
	}
	if p := n.Progress; p != nil && p.Output != "" && b.OutputShown(n) {
		out := p.Output
		a.Rows = append(a.Rows, asksheet.Row{ID: "output", Kind: "Output", Field: func(gtx layout.Context) layout.Dimensions {
			return u.OutputBox(gtx, "notice-output-text:"+id, out, &b.Sel)
		}})
	}
	yes, no = -1, -1
	for i, act := range n.Actions {
		switch {
		case act.InDots || act.Quiet || act.Variant:
		case yes < 0 && !act.Plain:
			yes = i
		case no < 0 && act.Plain:
			no = i
		}
	}
	if yes < 0 && no >= 0 && n.Retry == nil {
		yes, no = no, -1
	}
	switch {
	case yes >= 0:
		act := n.Actions[yes]
		a.Yes = asksheet.Button{Label: act.Label, Kind: kit.ButtonPrimary}
		if act.Danger {
			a.Yes.Kind = kit.ButtonDanger
		}
	case n.Retry != nil:
		a.Yes = asksheet.Button{Label: "Retry", Kind: kit.ButtonPrimary}
	}
	a.No = asksheet.Button{Label: "Not Now"}
	if no >= 0 {
		a.No = asksheet.Button{Label: n.Actions[no].Label}
	}
	for i, act := range n.Actions {
		switch {
		case i == yes || i == no:
		case act.Variant && yes >= 0:
			a.More = append(a.More, asksheet.Item{ID: act.Label, Label: act.Label})
		default:
			a.Dots = append(a.Dots, asksheet.Item{ID: act.Label, Label: act.Label, Danger: act.Danger})
		}
	}
	if len(a.More) > 0 {
		a.More = append([]asksheet.Item{{ID: n.Actions[yes].Label, Label: n.Actions[yes].Label}}, a.More...)
	}
	if n.Retry != nil && yes >= 0 {
		a.Dots = append(a.Dots, asksheet.Item{ID: "retry", Label: "Retry"})
	}
	if n.Open != nil {
		label := n.OpenLabel
		if label == "" {
			label = "Open"
		}
		a.Dots = append(a.Dots, asksheet.Item{ID: "open", Label: label})
	}
	if label := u.settingsLabel(n); label != "" {
		a.Dots = append(a.Dots, asksheet.Item{ID: "settings", Label: label})
	}
	if p := n.Progress; p != nil && p.Output != "" {
		label := "Show Output"
		if b.OutputShown(n) {
			label = "Hide Output"
		}
		a.Dots = append(a.Dots, asksheet.Item{ID: "output", Label: label})
	}
	if no >= 0 {
		a.Dots = append(a.Dots, asksheet.Item{ID: "not-now", Label: "Not Now"})
	}
	return a, yes, no
}

func (u *UI) noticeSheet(gtx layout.Context, n core.Notice, b *shipview.NoticeButtons) layout.Dimensions {
	a, yes, no := u.sheetOf(n, b)
	guarded := b.Guarded(&u.ShipView, gtx, n)
	dims, press := b.Sheet.Layout(u.MenusOf(), gtx, &a)
	if guarded {
		return dims
	}
	switch press.Kind {
	case asksheet.PressYes:
		switch {
		case yes >= 0:
			u.noticeAction(n, n.Actions[yes])
		case n.Retry != nil:
			u.sink.Push(core.DismissNotice{ID: n.ID})
			u.sink.Push(n.Retry)
		}
	case asksheet.PressNo:
		if no >= 0 {
			u.noticeAction(n, n.Actions[no])
		} else {
			u.noticeNotNow(n)
		}
	case asksheet.PressFold:
		u.noticeNotNow(n)
	case asksheet.PressMore, asksheet.PressDots:
		u.noticeDots(n, b, press.ID)
	}
	return dims
}

func (u *UI) noticeDots(n core.Notice, b *shipview.NoticeButtons, id string) {
	switch id {
	case "not-now":
		u.noticeNotNow(n)
	case "retry":
		u.sink.Push(core.DismissNotice{ID: n.ID})
		u.sink.Push(n.Retry)
	case "open":
		u.noticeOpen(n)
	case "output":
		shown := !b.OutputShown(n)
		b.OutputOpen = &shown
	case "settings":
		u.noticeSettings(n)
	default:
		for _, act := range n.Actions {
			if act.Label == id {
				u.noticeAction(n, act)
				return
			}
		}
	}
}

func (u *UI) noticeSettings(n core.Notice) {
	if n.Kind == core.MarkdownSmartNoticeKind {
		u.sink.Push(core.DismissNotice{ID: n.ID})
		u.OpenSettingsOn(uiview.PageEditor, "md-keys")
		return
	}
	sp, ok := u.noticeSpace(n)
	if !ok {
		return
	}
	u.sink.Push(core.DismissNotice{ID: n.ID})
	switch n.Kind {
	case core.ReviewNoticeKind:
		u.OpenSpaceSettingsOn(sp, uiview.SpaceTabReview)
	case core.TeamNoticeKind:
		u.OpenSpaceSettingsOn(sp, uiview.SpaceTabOverview)
	default:
		u.OpenSpaceSettings(sp)
	}
}

func (u *UI) noticeNotNow(n core.Notice) {
	if n.Progress != nil && n.Progress.Running {
		u.sink.Push(core.SetNoticeHidden{ID: n.ID, Hidden: true})
		return
	}
	u.sink.Push(core.DismissNotice{ID: n.ID})
}

func (u *UI) noticeLookDraw(gtx layout.Context, n core.Notice) layout.Dimensions {
	b := u.noticeButtons(n.ID)
	switch lookOf(n) {
	case lookLine:
		return asksheet.ResultFrame(&u.Kit, gtx, u.Area("notice:"+string(n.ID), func(gtx layout.Context) layout.Dimensions {
			xgtx := gtx
			xgtx.Constraints.Min = image.Point{}
			m := op.Record(gtx.Ops)
			x := layout.Inset{Left: 6}.Layout(xgtx, func(gtx layout.Context) layout.Dimensions {
				return u.TextButton(gtx, &b.Close, "notice-close:"+string(n.ID), "×")
			})
			closeCall := m.Stop()
			lgtx := gtx
			lgtx.Constraints.Max.X = max(gtx.Constraints.Max.X-x.Size.X, 0)
			lgtx.Constraints.Min.X = lgtx.Constraints.Max.X
			line := u.noticeLine(lgtx, n, b)
			y := 0
			if line.Size.Y <= gtx.Dp(shortLine) {
				y = max((line.Size.Y-x.Size.Y)/2, 0)
			}
			st := op.Offset(image.Pt(line.Size.X, y)).Push(gtx.Ops)
			closeCall.Add(gtx.Ops)
			st.Pop()
			return layout.Dimensions{Size: image.Pt(line.Size.X+x.Size.X, max(line.Size.Y, y+x.Size.Y))}
		}))
	case lookSheet:
		return asksheet.Frame(&u.Kit, gtx, u.Area("notice:"+string(n.ID), func(gtx layout.Context) layout.Dimensions {
			return u.noticeSheet(gtx, n, b)
		}))
	}
	return u.Surface(gtx, 6, u.Area("notice:"+string(n.ID), func(gtx layout.Context) layout.Dimensions {
		return u.notice(gtx, n)
	}))
}

const shortLine = unit.Dp(48)

func noticeLookWidth(gtx layout.Context, n core.Notice, own int) int {
	switch lookOf(n) {
	case lookBalloon:
		return own
	case lookLine:
		next := len(n.Actions)
		if undoOf(n) >= 0 {
			next--
		}
		if next == 0 && (n.Open == nil || n.OpenLabel == "Undo") {
			return gtx.Dp(windowview.NoticeWidth)
		}
	}
	return gtx.Dp(windowview.NoticeWideWidth)
}

func itoa(i int) string { return strconv.Itoa(i) }

func (u *UI) NoticeClicks(n core.Notice, label string) []string {
	id := "notice:" + string(n.ID)
	switch lookOf(n) {
	case lookLine:
		if isUndo(label) || label == n.OpenLabel && label == "Undo" {
			if u.closeUndoArmed(n) {
				return []string{id + ":undo"}
			}
			return []string{id + ":next:undo"}
		}
		if n.Open != nil && (label == n.OpenLabel || label == openLabel(n)) {
			return []string{id + ":next:open"}
		}
		if label == u.settingsLabel(n) {
			return []string{id + ":next:settings"}
		}
		return []string{id + ":next:" + label}
	case lookSheet:
		a, _, _ := u.sheetOf(n, u.noticeButtons(n.ID))
		switch label {
		case a.Yes.Label:
			return []string{id + ":yes"}
		case a.No.Label:
			return []string{id + ":no"}
		}
		for _, it := range a.More {
			if it.Label == label {
				return []string{id + ":more", "menu:" + it.ID}
			}
		}
		for _, it := range a.Dots {
			if it.Label == label {
				return []string{id + ":dots", "menu:" + it.ID}
			}
		}
		return nil
	}
	return []string{"notice-action:" + string(n.ID) + ":" + label}
}
