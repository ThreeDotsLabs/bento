package windowview

import (
	"fmt"
	"image"
	"net/url"
	"strings"

	"gioui.org/io/key"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/term"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type linkWay struct {
	keys string
	name string
	app  string
	none string
}

func (w linkWay) words(u *WindowView) string {
	if w.name != "" {
		return w.name
	}
	if n := u.OpensWith(w.app); n != "" {
		return n
	}
	return w.none
}

const (
	hintDefaultApp = "Default App"
	hintBrowser    = "Browser"
)

func linkKeys() (cmd, alt string) {
	if keymap.Shortcut() == key.ModCommand {
		if keymap.KeyWords() {
			return "Cmd", "Opt+Cmd"
		}
		return "⌘", "⌥⌘"
	}
	return "Ctrl", "Ctrl+Alt"
}

func fileManager() string {
	if keymap.Shortcut() == key.ModCommand {
		return "Finder"
	}
	return "File Manager"
}

func modifierKey(n key.Name) bool {
	switch n {
	case key.NameCommand, key.NameAlt, key.NameShift, key.NameCtrl, key.NameSuper:
		return true
	}
	return false
}

func (v *TermPane) linkWays(u *WindowView, st *TermTag) []linkWay {
	cmd, alt := linkKeys()
	if st.Hover.Kind == term.LinkImage {
		return []linkWay{{keys: cmd, name: "Editor"}, {keys: alt, app: st.hoverImage.Path, none: hintDefaultApp}}
	}
	if st.Hover.Kind == term.LinkPath {
		return pathWays(u, st.hoverFound, cmd, alt)
	}
	if st.Hover.Kind == term.LinkHash {
		return []linkWay{{keys: cmd, name: "Show Commit"}}
	}
	if wt, pull := u.PullNewWorktree(v.paneOf(st), st.hoverTarget); pull {
		w := uiview.WordsOf(u.Pulls(), wt.ID)
		return []linkWay{{keys: cmd, name: "Create " + w.PRTitle}, {keys: alt, name: w.Site}}
	}
	return urlWays(st.hoverTarget, st.Hover.Kind == term.LinkHyperlink, cmd, alt)
}

func pathWays(u *WindowView, found core.LinkTargets, cmd, alt string) []linkWay {
	switch n := len(found.Targets); {
	case n == 0:
		return nil
	case n > 1:
		what := "files"
		if found.Targets[0].Dir {
			what = "folders"
		}
		return []linkWay{{keys: cmd, name: fmt.Sprintf("Pick of %d %s", n, what)}}
	}
	t := found.Targets[0]
	_, known := u.WorktreeByID(t.WorktreeID)
	switch {
	case t.Dir && known && t.Path == "":
		return []linkWay{{keys: cmd, name: "Go to Worktree"}, {keys: alt, name: fileManager()}}
	case t.Dir && known:
		return []linkWay{{keys: cmd, name: "Files"}, {keys: alt, name: fileManager()}}
	case t.Dir:
		return []linkWay{{keys: cmd, name: fileManager()}}
	case core.RunsWhenOpened(t.Full):
		return []linkWay{{keys: cmd, name: fileManager()}}
	}
	return []linkWay{{keys: cmd, name: "Editor"}, {keys: alt, app: t.Full, none: hintDefaultApp}}
}

func urlWays(target string, program bool, cmd, alt string) []linkWay {
	l, err := url.Parse(target)
	if err != nil || l.Scheme == "" {
		return nil
	}
	switch scheme := strings.ToLower(l.Scheme); {
	case scheme == "http" || scheme == "https":
		return []linkWay{{keys: cmd, app: target, none: hintBrowser}}
	case scheme == "file":
		switch {
		case l.Path == "" || (program && core.RunsWhenOpened(l.Path)):
			return nil
		case core.RunsWhenOpened(l.Path):
			return []linkWay{{keys: cmd, name: fileManager()}}
		}
		return []linkWay{{keys: cmd, name: "Editor"}, {keys: alt, app: l.Path, none: hintDefaultApp}}
	case program && scheme != "mailto":
		return nil
	}
	return []linkWay{{keys: cmd, app: target, none: hintDefaultApp}}
}

func linkHintKey(l term.Link) string {
	if len(l.Spans) == 0 {
		return l.Text
	}
	return fmt.Sprintf("%d:%d:%s", l.Spans[0].Row, l.Spans[0].StartCol, l.Text)
}

func linkHintAt(box image.Point, x, top, bottom, gap, pad int, size image.Point) image.Point {
	y := top - gap - box.Y
	if y < 0 {
		y = bottom + gap
	}
	x = max(min(x, size.X-pad-box.X), pad)
	return image.Pt(x, y)
}

func (v *TermPane) drawLinkHint(u *WindowView, gtx layout.Context, st *TermTag, size image.Point, inset int) {
	if u.Quiet || len(st.Hover.Spans) == 0 {
		return
	}
	if k := linkHintKey(st.Hover); k != st.hintKey {
		st.hintKey, st.hintSince, st.hintGone, st.hintX = k, gtx.Now, false, int(st.lastPos.X)
		if gtx.Now.Before(u.TipWarmUntil) {
			st.hintSince = gtx.Now.Add(-kit.TooltipDelay)
		}
	}
	if st.hintGone {
		return
	}
	if due := st.hintSince.Add(kit.TooltipDelay); gtx.Now.Before(due) {
		gtx.Execute(op.InvalidateCmd{At: due})
		return
	}
	ways := v.linkWays(u, st)
	if len(ways) == 0 {
		return
	}
	lit := -1
	if st.hoverCmd {
		lit = 0
		if st.hoverAlt && len(ways) > 1 {
			lit = 1
		}
	}
	pad := gtx.Dp(theme.PadSmall)
	var call op.CallOp
	var dims layout.Dimensions
	for n := len(ways); ; n-- {
		if n == 0 {
			return
		}
		m := op.Record(gtx.Ops)
		cgtx := gtx
		cgtx.Constraints = layout.Constraints{Max: image.Pt(1<<20, size.Y)}
		dims = kit.LabelBox(cgtx, "term:link-hint", func(gtx layout.Context) layout.Dimensions {
			if st.Hover.Kind == term.LinkImage {
				return v.imageCard(u, gtx, st, ways[:n], lit, size)
			}
			return v.linkHintChip(u, gtx, ways[:n], lit)
		})
		call = m.Stop()
		if dims.Size.X <= size.X-2*pad {
			break
		}
	}
	top, bottom := st.Hover.Spans[0].Row, st.Hover.Spans[0].Row
	for _, sp := range st.Hover.Spans {
		top, bottom = min(top, sp.Row), max(bottom, sp.Row)
	}
	sub := st.SubPx()
	at := linkHintAt(dims.Size, st.hintX-gtx.Dp(10), inset-sub+top*v.CellH, inset-sub+(bottom+1)*v.CellH, gtx.Dp(3), pad, size)
	off := op.Offset(at).Push(gtx.Ops)
	call.Add(gtx.Ops)
	off.Pop()
	u.TipWarmUntil = gtx.Now.Add(kit.TooltipWarm)
}

func (v *TermPane) linkHintChip(u *WindowView, gtx layout.Context, ways []linkWay, lit int) layout.Dimensions {
	return u.Surface(gtx, gtx.Dp(theme.Radius), func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: 7, Right: 7, Top: 2, Bottom: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return v.linkHintWays(u, gtx, ways, lit)
		})
	})
}

func (v *TermPane) linkHintWays(u *WindowView, gtx layout.Context, ways []linkWay, lit int) layout.Dimensions {
	children := make([]layout.FlexChild, 0, 2*len(ways))
	for i, w := range ways {
		if i > 0 {
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 6, Right: 6}.Layout(gtx, u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextFaint, "·").Layout)
			}))
		}
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return v.linkHintHalf(u, gtx, w, lit, i)
		}))
	}
	return layout.Flex{Alignment: layout.Baseline}.Layout(gtx, children...)
}

func (v *TermPane) linkHintHalf(u *WindowView, gtx layout.Context, w linkWay, lit, i int) layout.Dimensions {
	words := w.words(u)
	keyInk, wordInk := theme.Text, theme.TextDim
	switch {
	case lit == i:
		wordInk = theme.Text
	case lit >= 0:
		keyInk, wordInk = theme.TextFaint, theme.TextFaint
	}
	keys := u.Label(theme.FontUI, theme.TextSizeSmall, keyInk, w.keys).Layout
	if keymap.Shortcut() != key.ModCommand {
		keys = kit.LabelledBox("term:link-hint-key:"+w.keys, linkHintKeycap(u, keys))
	}
	m := op.Record(gtx.Ops)
	dims := layout.Flex{Alignment: layout.Baseline}.Layout(gtx,
		layout.Rigid(keys),
		layout.Rigid(layout.Spacer{Width: unit.Dp(4)}.Layout),
		layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, wordInk, words).Layout),
	)
	call := m.Stop()
	defer clip.Rect{Max: dims.Size}.Push(gtx.Ops).Pop()
	semantic.LabelOp("term:link-hint:" + w.keys + " " + words).Add(gtx.Ops)
	semantic.SelectedOp(lit == i).Add(gtx.Ops)
	call.Add(gtx.Ops)
	return dims
}

func linkHintKeycap(u *WindowView, keys layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Background{}.Layout(gtx,
			func(gtx layout.Context) layout.Dimensions {
				kit.KeyFace(gtx, gtx.Constraints.Min)
				return layout.Dimensions{Size: gtx.Constraints.Min}
			},
			func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 4, Right: 4}.Layout(gtx, keys)
			},
		)
	}
}
