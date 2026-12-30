package windowview

import (
	"image"
	"strings"
	"unicode"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const keptRows = 4

type keptTyping struct {
	uiview.Terminal
	typed func(string)
}

func (k keptTyping) Write(p []byte) error {
	if s := strings.Map(printable, string(p)); s != "" {
		k.typed(s)
	}
	return nil
}

func (k keptTyping) SendKey(key.Event, string) (bool, error) { return false, nil }
func (k keptTyping) EncodeKey(key.Event, string) []byte      { return nil }

func (k keptTyping) Paste(text string) error {
	k.typed(text)
	return nil
}

func printable(r rune) rune {
	if r == '\n' || !unicode.IsControl(r) {
		return r
	}
	return -1
}

func keptTo(t uiview.Terminal) bool {
	_, ok := t.(keptTyping)
	return ok
}

type wakeBoxView struct {
	kept, waits, open bool
	h                 int
}

func (b wakeBoxView) room(gtx layout.Context, cellH int) int {
	switch {
	case b.kept && b.open:
		return max(b.h-keptRows*cellH, 0)
	case b.waits:
		return b.h
	}
	return 0
}

func (v *TermPane) wakeBoxState(u *WindowView, gtx layout.Context, st *TermTag, pane core.Pane, t uiview.Terminal) wakeBoxView {
	var b wakeBoxView
	ag, ok := u.State().AgentForPane(pane.ID)
	if ok && t != nil {
		b.kept = resuming(t) && !startGivesWay(pane) || u.ContinueHolds(pane.ID) ||
			st.kept && comingUp(t, ag, pane) && u.WakeBoxOpen(pane.ID, false)
		_, exited := t.ExitCode()
		b.waits = !b.kept && !exited && !resuming(t) && !ag.WakeDraft.Empty()
	}
	if !b.kept && st.kept {
		u.WakeBoxGone(gtx, pane.ID, &st.Tag)
	}
	st.kept = b.kept
	switch {
	case b.kept:
		b.open = u.WakeBoxOpen(pane.ID, true)
	case b.waits:
		b.open = u.WakeBoxOpen(pane.ID, false)
	}
	if !b.open && !b.waits {
		st.wakeBoxH = 0
	}
	b.h = st.wakeBoxH
	return b
}

func comingUp(t uiview.Terminal, ag core.Agent, pane core.Pane) bool {
	d, ok := t.(drawnTerminal)
	if !ok || !d.Drew() || ag.StartAsks != "" || startGivesWay(pane) {
		return false
	}
	if ag.Ready && !ag.WakeDraft.Handing && (ag.WakeDraft.Empty() || !ag.WakeDraftGoes()) {
		return false
	}
	_, exited := t.ExitCode()
	return !exited
}

func (v *TermPane) layoutWakeBox(u *WindowView, gtx layout.Context, st *TermTag, pane core.Pane, b wakeBoxView, size, full image.Point) {
	if !b.open && !b.waits {
		return
	}
	if b.open && full.Y > size.Y {
		func() {
			defer op.Offset(image.Pt(0, size.Y)).Push(gtx.Ops).Pop()
			WakeBoxDim(gtx, image.Pt(full.X, full.Y-size.Y))
		}()
	}
	margin := gtx.Dp(theme.Pad)
	gtx.Constraints = layout.Constraints{Max: image.Pt(max(full.X-2*margin, 0), full.Y)}
	macro := op.Record(gtx.Ops)
	var dims layout.Dimensions
	if b.open {
		dims = u.WakeBox(gtx, pane, &st.Tag)
	} else {
		dims = u.WakeBoxWaiting(gtx, pane)
	}
	call := macro.Stop()
	h := 0
	if dims.Size.Y > 0 {
		h = dims.Size.Y + margin
	}
	if h != st.wakeBoxH {
		st.wakeBoxH = h
		gtx.Execute(op.InvalidateCmd{})
	}
	defer op.Offset(image.Pt(margin, full.Y-h)).Push(gtx.Ops).Pop()
	call.Add(gtx.Ops)
}

func WakeBoxDim(gtx layout.Context, size image.Point) {
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	kit.FillRect(gtx, size, theme.Overlay)
	kit.SemanticArea(gtx, "wake-dim")
}
