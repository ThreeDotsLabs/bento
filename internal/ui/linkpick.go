package ui

import (
	"fmt"
	"image"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"gioui.org/io/key"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/term"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type LinkSource interface {
	LinkTargets(pane core.ID, text string) core.LinkTargets
}

func (u *UI) SetLinkSource(s LinkSource) { u.links = s }

const linkPickRows = 10

type linkPick struct {
	pane  core.ID
	link  term.Link
	found core.LinkTargets
	shown []int
	fresh bool
	drawn time.Time
	more  widget.Clickable
}

func (u *UI) pathTargets(pane core.ID, text string) (core.LinkTargets, bool) {
	if u.links == nil {
		return core.LinkTargets{Text: text}, false
	}
	return u.linkTargets(pane, text), true
}

const linkTargetsRetry = 40 * time.Millisecond

func (u *UI) linkTargets(pane core.ID, text string) core.LinkTargets {
	found := u.links.LinkTargets(pane, text)
	if found.Pending {
		u.linksPending = true
	}
	return found
}

func (v *termPane) pathLink(st *termTag, l term.Link) (term.Link, core.LinkTargets, bool) {
	found, have := v.u.pathTargets(v.paneOf(st), l.Text)
	if !have {
		return l, found, true
	}
	if len(found.Targets) == 0 {
		return l, found, false
	}
	return withoutSentenceEnd(l, l.Text, found), found, true
}

func withoutSentenceEnd(l term.Link, asked string, found core.LinkTargets) term.Link {
	cut, n := len(asked)-len(found.Text), len(l.Spans)
	if cut <= 0 || n == 0 || !strings.HasPrefix(asked, found.Text) || l.Spans[n-1].EndCol-cut < l.Spans[n-1].StartCol {
		return l
	}
	l.Text, l.Spans = l.Text[:len(l.Text)-cut], slices.Clone(l.Spans)
	l.Spans[n-1].EndCol -= cut
	return l
}

func (v *termPane) placedLink(st *termTag, snap term.Snapshot, l term.Link) (link term.Link, target string, found core.LinkTargets, ok bool) {
	if v.u.links == nil {
		return l, "", core.LinkTargets{}, false
	}
	pane := v.paneOf(st)
	_, elided := term.ElidedSuffix(l.Text)
	name := !elided && !strings.Contains(l.Text, "/")
	for _, full := range term.Completions(snap, l) {
		found := v.u.linkTargets(pane, full)
		if len(found.Targets) == 0 || !found.Whole || (name && found.Targets[0].Dir) {
			continue
		}
		return withoutSentenceEnd(l, full, found), found.Text, found, true
	}
	return l, "", core.LinkTargets{}, false
}

func (v *termPane) textPathLink(st *termTag, snap term.Snapshot, l term.Link, onScreen bool) (link term.Link, target string, found core.LinkTargets, ok bool) {
	if _, elided := term.ElidedSuffix(l.Text); !elided {
		link, found, ok = v.pathLink(st, l)
		target = link.Text
		if v.u.links == nil || (ok && found.Whole) {
			return link, target, found, ok
		}
	}
	if onScreen {
		if placed, full, there, ok := v.placedLink(st, snap, l); ok {
			return placed, full, there, true
		}
	}
	return link, target, found, ok
}

func (v *termPane) openPathLink(st *termTag, pane core.ID, text string, link term.Link) {
	u := v.u
	found, ok := u.pathTargets(pane, text)
	if !ok {
		u.sink.Push(core.OpenLink{PaneID: pane, Target: text, Kind: core.LinkPath})
		return
	}
	switch len(found.Targets) {
	case 0:
	case 1:
		u.openLinkTarget(pane, found, found.Targets[0])
	default:
		u.popup = popupState{kind: popupLinkPick, pick: &linkPick{pane: pane, link: link, found: found, fresh: true}}
		u.popup.query.SingleLine, u.popup.query.Submit = true, true
		u.popup.pick.filter("")
	}
}

func (u *UI) openLinkTarget(pane core.ID, found core.LinkTargets, t core.LinkTarget) {
	if _, ok := u.worktreeByID(t.WorktreeID); ok && t.Dir {
		if t.WorktreeID != u.state.ActiveWorktreeID {
			u.sink.Push(core.OpenWorktree{ID: t.WorktreeID})
		}
		u.showDirInFiles(t.WorktreeID, t.Path)
		return
	}
	target := t.Full
	if !t.Dir && found.Line > 0 {
		target += ":" + strconv.Itoa(found.Line)
		if found.Col > 0 {
			target += ":" + strconv.Itoa(found.Col+1)
		}
	}
	u.sink.Push(core.OpenLink{PaneID: pane, Target: target, Kind: core.LinkPath})
}

func (u *UI) showDirInFiles(wt core.ID, dir string) {
	if !u.docks.shown(twFiles) {
		u.showToolWindow(twFiles)
	}
	if f := u.projectFilter("files", wt); f.open {
		f.close()
	}
	if dir == "" || dir == "." {
		return
	}
	for d := dir; d != "." && d != "" && d != "/"; d = path.Dir(d) {
		u.dirOpen.set(dirKey(wt, d), true)
	}
	u.filesSelFile = dirKey(wt, dir)
	u.files.scrollTo = true
}

func linkTargetName(t core.LinkTarget) (name, in string) {
	p := t.Path
	if t.WorktreeID == "" {
		p = filepath.ToSlash(t.Full)
	}
	name, in = path.Base(p), path.Dir(p)
	if in == "." {
		in = ""
	}
	if t.Dir {
		name += "/"
	}
	return name, in
}

func (u *UI) linkPreview(found core.LinkTargets) string {
	switch n := len(found.Targets); {
	case n == 0:
		return found.Text
	case n > 1:
		what := "files"
		if found.Targets[0].Dir {
			what = "folders"
		}
		return fmt.Sprintf("%s · %d %s, click to pick", found.Text, n, what)
	}
	t := found.Targets[0]
	p := t.Path
	if t.WorktreeID == "" || p == "" {
		p = t.Full
	}
	wt, known := u.worktreeByID(t.WorktreeID)
	switch {
	case t.Dir && known && wt.ID == u.state.ActiveWorktreeID:
		return strings.TrimSuffix(p, "/") + "/ · folder, shown in Files"
	case t.Dir && known && t.Path == "":
		return wt.DisplayName() + " · worktree, click to go to it"
	case t.Dir && known:
		return strings.TrimSuffix(p, "/") + "/ · folder of " + wt.DisplayName() + ", shown in Files"
	case t.Dir:
		return strings.TrimSuffix(p, "/") + "/ · folder, opens in Finder"
	case found.Line > 0:
		return p + ":" + strconv.Itoa(found.Line)
	}
	return p
}

func (c *linkPick) filter(q string) {
	q = strings.ToLower(strings.TrimSpace(q))
	c.shown = c.shown[:0]
	for i, t := range c.found.Targets {
		p := t.Path
		if p == "" {
			p = t.Full
		}
		if q == "" || strings.Contains(strings.ToLower(p), q) {
			c.shown = append(c.shown, i)
		}
	}
}

func (u *UI) goToFileFor(text string) {
	name := path.Base(strings.TrimSuffix(filepath.ToSlash(text), "/"))
	if i := strings.Index(name, ":"); i > 0 {
		name = name[:i]
	}
	u.openGotoFile()
	p := &u.popup
	if p.kind != popupGotoFile {
		return
	}
	p.query.SetText(name)
	p.query.SetCaret(len(name), len(name))
	if wt, ok := u.state.ActiveWorktree(); ok {
		p.gotoEntries = u.gotoFileEntries(wt, name)
	}
}

func (v *termPane) linkAnchor(gtx layout.Context, link term.Link, panel, size image.Point, inset, sub int) image.Point {
	pad := gtx.Dp(theme.PadSmall)
	if len(link.Spans) == 0 {
		return image.Pt(pad, pad)
	}
	first, last := link.Spans[0], link.Spans[len(link.Spans)-1]
	x := inset + first.StartCol*v.cellW
	if last.Row > first.Row {
		x = inset
	}
	x = max(min(x, size.X-pad-panel.X), pad)
	y := inset - sub + (last.Row+1)*v.cellH + gtx.Dp(2)
	if y+panel.Y > size.Y-pad {
		if above := inset - sub + first.Row*v.cellH - gtx.Dp(2) - panel.Y; above >= pad {
			y = above
		}
	}
	return image.Pt(x, y)
}

func (v *termPane) layoutLinkPick(u *UI, gtx layout.Context, st *termTag, size image.Point, inset int) {
	p := &u.popup
	c := p.pick
	if p.kind != popupLinkPick || c == nil || c.pane != v.paneOf(st) {
		return
	}
	c.fresh, c.drawn = false, gtx.Now
	if u.clickedOutside(gtx, popupIDs[popupLinkPick]) {
		u.escape()
		return
	}
	if !p.focused {
		p.focused = true
		gtx.Execute(key.FocusCmd{Tag: &p.query})
	}
	total := len(c.found.Targets)
	more := total > linkPickRows
	rows := func() int {
		if more {
			return len(c.shown) + 1
		}
		return len(c.shown)
	}
	pick := func() {
		switch {
		case p.selected >= 0 && p.selected < len(c.shown):
			found, t := c.found, c.found.Targets[c.shown[p.selected]]
			u.closePopup()
			u.openLinkTarget(c.pane, found, t)
		case more && p.selected == len(c.shown):
			text := c.found.Text
			u.closePopup()
			u.goToFileFor(text)
		}
	}
	if p.pickNow {
		p.pickNow = false
		pick()
		return
	}
	for {
		ev, ok := gtx.Event(digitFilters(&p.query,
			key.Filter{Focus: &p.query, Name: key.NameUpArrow},
			key.Filter{Focus: &p.query, Name: key.NameDownArrow},
			key.Filter{Focus: &p.query, Name: key.NameReturn},
			key.Filter{Focus: &p.query, Name: key.NameEscape},
		)...)
		if !ok {
			break
		}
		e, ok := ev.(key.Event)
		if !ok || e.State != key.Press {
			continue
		}
		if i := p.digitRow(fieldDigit(e, p.query.Text())); i >= 0 {
			p.selected = i
			pick()
			return
		}
		n := rows()
		switch {
		case e.Name == key.NameEscape:
			u.escape()
			return
		case n == 0:
		case e.Name == key.NameDownArrow:
			p.selected = (p.selected + 1) % n
		case e.Name == key.NameUpArrow:
			p.selected = (p.selected - 1 + n) % n
		case e.Name == key.NameReturn:
			pick()
			return
		}
	}
	for {
		ev, ok := p.query.Update(gtx)
		if !ok {
			break
		}
		switch ev.(type) {
		case widget.ChangeEvent:
			c.filter(p.query.Text())
			p.selected, p.scroll = 0, 0
		case widget.SubmitEvent:
			pick()
			return
		}
	}
	for len(p.clicks) < total {
		p.clicks = append(p.clicks, widget.Clickable{})
	}
	for k := range c.shown {
		if p.clicks[k].Clicked(gtx) {
			p.selected = k
			pick()
			return
		}
	}
	if more && c.more.Clicked(gtx) {
		p.selected = len(c.shown)
		pick()
		return
	}
	p.scroll = scrollToShow(p.scroll, min(p.selected, max(len(c.shown)-1, 0)), linkPickRows, len(c.shown))

	pad := gtx.Dp(theme.PadSmall)
	width := min(gtx.Dp(560), size.X-2*pad)
	g := gtx
	g.Constraints = layout.Constraints{Min: image.Pt(width, 0), Max: image.Pt(width, max(size.Y, gtx.Dp(400)))}
	macro := op.Record(gtx.Ops)
	dims := u.surface(g, 6, u.area("popup:link-pick", func(gtx layout.Context) layout.Dimensions {
		return v.linkPickPanel(u, gtx, c, more)
	}))
	panel := macro.Stop()

	deferred := op.Record(gtx.Ops)
	far := gtx.Dp(20000)
	scrim := op.Offset(image.Pt(-far, -far)).Push(gtx.Ops)
	u.area("popup:link-pick:scrim", func(gtx layout.Context) layout.Dimensions {
		return layout.Dimensions{Size: image.Pt(2*far, 2*far)}
	})(gtx)
	scrim.Pop()
	at := op.Offset(v.linkAnchor(gtx, c.link, dims.Size, size, inset, st.subPx())).Push(gtx.Ops)
	panel.Add(gtx.Ops)
	at.Pop()
	op.Defer(gtx.Ops, deferred.Stop())
}

func (v *termPane) linkPickPanel(u *UI, gtx layout.Context, c *linkPick, more bool) layout.Dimensions {
	p := &u.popup
	total := len(c.found.Targets)
	what := "files"
	if total > 0 && c.found.Targets[0].Dir {
		what = "folders"
	}
	count := fmt.Sprintf("%d %s", total, what)
	if _, wt, _, ok := u.state.Pane(c.pane); ok {
		count += " in " + wt.DisplayName()
	}
	if len(c.shown) != total {
		count = fmt.Sprintf("%d of %d %s", len(c.shown), total, what)
	}
	children := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 12, Right: 12, Top: 8, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(labelledBox("link-pick:title", u.label(theme.FontMono, theme.TextSizeMono, theme.Text, c.found.Text).Layout)),
					hspace(theme.Pad),
					layout.Rigid(labelledBox("link-pick:count:"+countIDOf(count, len(c.shown) != total), u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, count).Layout)),
					hspace(theme.Pad),
					layout.Flexed(1, u.area("field:link-pick", func(gtx layout.Context) layout.Dimensions {
						return u.editor(&p.query, "type to filter").Layout(gtx)
					})),
				)
			})
		}),
		layout.Rigid(hline(theme.BorderLight)),
		vspace(4),
	}
	if len(c.shown) == 0 {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 12, Top: 6, Bottom: 6}.Layout(gtx,
				labelled("link-pick:empty", u.label(theme.FontUI, theme.TextSize, theme.TextDim, "nothing matches").Layout))
		}))
	}
	for k := p.scroll; k < min(p.scroll+linkPickRows, len(c.shown)); k++ {
		children = append(children, layout.Rigid(v.linkPickRow(u, c, k)))
	}
	children = append(children, vspace(4))
	if more {
		children = append(children,
			layout.Rigid(hline(theme.BorderLight)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.clickRow(gtx, &c.more, "link-pick:more", p.selected == len(c.shown), theme.MenuRowHeight, func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: 12, Right: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(u.label(theme.FontUI, theme.TextSize, theme.Accent, fmt.Sprintf("All %d in Go to File…", total)).Layout),
							layout.Flexed(1, layout.Spacer{}.Layout),
							layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, u.hint(keymap.GotoFile)).Layout),
						)
					})
				})
			}),
		)
	}
	verb := "open"
	if what == "folders" {
		verb = "show in Files"
	}
	children = append(children,
		layout.Rigid(hline(theme.BorderLight)),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 12, Right: 12, Top: 5, Bottom: 5}.Layout(gtx,
				u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "↑↓ move · ↩ "+verb+" · type to filter · Esc close").Layout)
		}),
	)
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (v *termPane) linkPickRow(u *UI, c *linkPick, k int) layout.Widget {
	p := &u.popup
	t := c.found.Targets[c.shown[k]]
	name, in := linkTargetName(t)
	id := in + "/" + name
	if in == "" {
		id = name
	}
	mark, markColour := "", theme.TextDim
	switch {
	case t.Changed:
		mark, markColour = "changed", theme.StatusColor(core.Working)
	case t.Open:
		mark = "open in a tab"
	}
	return func(gtx layout.Context) layout.Dimensions {
		return u.clickRow(gtx, &p.clicks[k], "link-pick:"+id, k == p.selected, theme.MenuRowHeight, func(gtx layout.Context) layout.Dimensions {
			semantic.SelectedOp(k == p.selected).Add(gtx.Ops)
			return layout.Inset{Left: 12, Right: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					u.rowNumber("link-pick:"+id, p.rowKey(k)),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if t.Dir {
							return smallIconColour(gtx, u.icons.folder, theme.IconInline, theme.TextDim)
						}
						return u.fileIcon("link-pick:"+id, name, theme.IconInline)(gtx)
					}),
					hspace(theme.Pad),
					layout.Rigid(u.label(theme.FontUIMedium, theme.TextSize, theme.Text, name).Layout),
					hspace(theme.Pad),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						l := u.label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, in)
						l.MaxLines, l.Truncator = 1, "…"
						return l.Layout(gtx)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if mark == "" {
							return layout.Dimensions{}
						}
						return layout.Inset{Left: unit.Dp(8)}.Layout(gtx,
							labelledBox("link-pick:mark:"+id+":"+mark, u.label(theme.FontUI, theme.TextSizeSmall, markColour, mark).Layout))
					}),
				)
			})
		})
	}
}
