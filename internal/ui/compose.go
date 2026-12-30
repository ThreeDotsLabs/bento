package ui

import (
	"cmp"
	"fmt"
	"image"
	"image/color"
	"math"
	"slices"
	"strings"
	"time"

	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/compose"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/spaceconfig"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type ComposeSource interface {
	Compose(wt core.ID) compose.View
}

func (u *UI) SetComposeSource(s ComposeSource) { u.composeSrc = s }

type composeRowState struct {
	click, fold                 widget.Clickable
	primary, second, logs, more widget.Clickable
	menu, moreMenu              menus.Menu
	was                         compose.Op
	seen                        bool
	swapped                     time.Time
}

func (st *composeRowState) deaf(now time.Time, op compose.Op) bool {
	if op != st.was || !st.seen {
		if st.seen && op != "" {
			st.swapped = now
		}
		st.was, st.seen = op, true
	}
	return !st.swapped.IsZero() && now.Sub(st.swapped) < uiview.NoticeSwapGuard
}

type composeRow struct {
	id        string
	stack     compose.Stack
	container *compose.Container
}

type composeView struct {
	list   widget.List
	rows   map[string]*composeRowState
	folded map[string]bool
	sel    string
	shown  []composeRow
	wt     core.ID
}

func composeKey(wt core.ID, file string) string { return string(wt) + "\x00" + file }

func stackRowID(file string) string { return "stack:" + file }

func containerRowID(file string, c compose.Container) string {
	return "ctr:" + file + "/" + c.Name
}

func (v *composeView) state(id string) *composeRowState {
	if v.rows == nil {
		v.rows = map[string]*composeRowState{}
	}
	st, ok := v.rows[id]
	if !ok {
		st = &composeRowState{}
		st.moreMenu.Area.Activation = pointer.ButtonPrimary
		st.moreMenu.Area.AbsolutePosition = true
		v.rows[id] = st
	}
	return st
}

func (v *composeView) rowsOf(wt core.ID, view compose.View) []composeRow {
	var rows []composeRow
	for _, st := range view.Stacks {
		rows = append(rows, composeRow{id: stackRowID(st.File.Path), stack: st})
		if v.folded[composeKey(wt, st.File.Path)] {
			continue
		}
		for i := range st.Containers {
			c := &st.Containers[i]
			rows = append(rows, composeRow{id: containerRowID(st.File.Path, *c), stack: st, container: c})
		}
	}
	return rows
}

func (u *UI) composeBody(gtx layout.Context) layout.Dimensions {
	v := &u.compose
	wt, hasWT := u.state.ActiveWorktree()
	view := compose.View{Loaded: true}
	if hasWT && u.composeSrc != nil {
		view = u.composeSrc.Compose(wt.ID)
	}
	if wt.ID != v.wt {
		v.wt, v.sel = wt.ID, ""
	}
	rows := v.rowsOf(wt.ID, view)
	v.shown = rows
	live := map[string]bool{}
	for _, r := range rows {
		live[r.id] = true
		u.composeInput(gtx, wt, r)
	}
	for id := range v.rows {
		if !live[id] {
			delete(v.rows, id)
		}
	}
	if v.sel != "" && !live[v.sel] {
		v.sel = ""
	}
	return u.ToolWindow(gtx, "Compose", uiview.AreaCompose, func(gtx layout.Context) layout.Dimensions {
		if !hasWT || !view.Loaded || view.Listed || len(view.Stacks) == 0 {
			return layout.Dimensions{}
		}
		return layout.Inset{Right: theme.PadSmall}.Layout(gtx, u.spinnerSmall(theme.TextFaint))
	}, func(gtx layout.Context) layout.Dimensions {
		switch {
		case !hasWT:
			return u.composeNote(gtx, "compose:empty", "No worktree is open", "")
		case !view.Loaded:
			return u.composeNote(gtx, "compose:loading", "Looking for compose files…", "")
		case len(view.Stacks) == 0 && view.Hidden > 0:
			return u.composeNote(gtx, "compose:hidden", "Every compose file here is hidden", "[compose] hidden in "+spaceconfig.Dir+"/"+spaceconfig.SharedFile+" lists them")
		case len(view.Stacks) == 0:
			return u.composeNote(gtx, "compose:empty", "No compose files in this worktree", "docker-compose.yml, compose.yaml and the like show up here")
		}
		children := []layout.FlexChild{}
		if view.Err != "" {
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.composeError(gtx, view.Err)
			}))
		}
		children = append(children, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return u.MaterialList(gtx, &v.list, len(rows), func(gtx layout.Context, i int) layout.Dimensions {
				r := rows[i]
				selected := r.id == v.sel
				if r.container != nil {
					return u.composeContainerRow(gtx, wt, r, selected)
				}
				return u.composeStackRow(gtx, wt, r, selected)
			})
		}))
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})
}

func (u *UI) composeNote(gtx layout.Context, id, title, hint string) layout.Dimensions {
	return u.Area(id, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: 28, Left: theme.Pad * 2, Right: theme.Pad * 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(u.Label(theme.FontUIBold, theme.TextSize, theme.TextDim, title).Layout),
				kit.Vspace(6),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if hint == "" {
						return layout.Dimensions{}
					}
					l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, hint)
					l.Alignment = text.Middle
					return l.Layout(gtx)
				}),
			)
		})
	})(gtx)
}

func (u *UI) composeError(gtx layout.Context, msg string) layout.Dimensions {
	return u.Area("compose:error", func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: theme.Pad + theme.PadSmall, Right: theme.Pad, Top: 6, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.FailMark(gtx, gtx.Dp(14)) }),
				kit.Hspace(theme.Pad),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					l := u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, msg)
					l.MaxLines = 2
					return l.Layout(gtx)
				}),
			)
		})
	})(gtx)
}

func (u *UI) composeInput(gtx layout.Context, wt core.Worktree, r composeRow) {
	v := &u.compose
	st := v.state(r.id)
	file := r.stack.File.Path
	act := func(op compose.Op, service string) {
		u.sink.Push(core.ComposeAction{WorktreeID: wt.ID, File: file, Service: service, Op: string(op)})
	}
	pressed := false
	touch := func() {
		pressed = true
		v.sel = r.id
		u.focusArea, u.lastToolWindow = uiview.AreaCompose, uiview.TwCompose
	}
	rowClicks := func(open func(pin bool)) {
		spent := pressed
		for {
			_, ok := st.click.Update(gtx)
			if !ok {
				break
			}
			if spent {
				continue
			}
			touch()
			pin := u.ClickCount(gtx, "compose:"+r.id) >= 2
			open(pin)
			if pin {
				u.focusArea = uiview.AreaPane
				u.askRefocus()
			}
		}
	}
	if st.more.Clicked(gtx) {
		touch()
	}
	if r.container != nil {
		c := *r.container
		op, ok := containerPrimary(r.stack, c)
		deaf := st.deaf(gtx.Now, op)
		if st.primary.Clicked(gtx) {
			touch()
			if ok && !deaf {
				act(op, c.Service)
			}
		}
		if st.second.Clicked(gtx) {
			touch()
			if c.Up() && r.stack.ServiceOps[c.Service] == "" {
				act(compose.OpRestart, c.Service)
			}
		}
		rowClicks(func(pin bool) {
			u.sink.Push(core.OpenComposeLogs{WorktreeID: wt.ID, File: file, Service: c.Service, Pin: pin})
		})
		return
	}
	if st.fold.Clicked(gtx) {
		touch()
		u.toggleComposeFold(wt.ID, file)
	}
	op, ok := stackPrimary(r.stack)
	deaf := st.deaf(gtx.Now, op)
	if st.primary.Clicked(gtx) {
		touch()
		if ok && !deaf {
			act(op, "")
		}
	}
	if st.second.Clicked(gtx) {
		touch()
		if stackCanDown(r.stack) {
			act(compose.OpDown, "")
		}
	}
	if st.logs.Clicked(gtx) {
		touch()
		if r.stack.Created() {
			u.sink.Push(core.OpenComposeLogs{WorktreeID: wt.ID, File: file, Pin: true})
		}
	}
	rowClicks(func(pin bool) {
		if r.stack.Created() {
			u.sink.Push(core.OpenComposeLogs{WorktreeID: wt.ID, File: file, Pin: pin})
		}
	})
}

func (u *UI) toggleComposeFold(wt core.ID, file string) {
	v := &u.compose
	if v.folded == nil {
		v.folded = map[string]bool{}
	}
	k := composeKey(wt, file)
	if v.folded[k] {
		delete(v.folded, k)
	} else {
		v.folded[k] = true
	}
}

func stackPrimary(st compose.Stack) (compose.Op, bool) {
	switch {
	case st.Op == compose.OpStop:
		return compose.OpKill, true
	case st.Op != "":
		return "", false
	case st.Up():
		return compose.OpStop, true
	}
	return compose.OpUp, true
}

func stackCanDown(st compose.Stack) bool {
	return st.Op == "" && st.Created() && !st.Up()
}

func containerPrimary(st compose.Stack, c compose.Container) (compose.Op, bool) {
	switch op := st.ServiceOps[c.Service]; {
	case op == compose.OpStop:
		return compose.OpKill, true
	case op != "":
		return "", false
	case c.Up():
		return compose.OpStop, true
	}
	return compose.OpStart, true
}

func stackStatus(st compose.Stack) string {
	if st.Op != "" {
		if st.Progress != "" {
			return st.Op.Doing() + "… " + st.Progress
		}
		return st.Op.Doing() + "…"
	}
	if !st.Created() {
		return ""
	}
	up := 0
	for _, c := range st.Containers {
		if c.Up() {
			up++
		}
	}
	switch {
	case up == 0:
		return "stopped"
	case up == len(st.Containers):
		return kit.Plural(up, "container", "containers") + " running"
	}
	return fmt.Sprintf("%d of %d containers running", up, len(st.Containers))
}

func (u *UI) composeButton(gtx layout.Context, c *widget.Clickable, id, tip string, ic *widget.Icon, col color.NRGBA) layout.Dimensions {
	return u.TextTip(gtx, id, tip, func(gtx layout.Context) layout.Dimensions {
		return u.GlyphButton(gtx, c, id, func(gtx layout.Context, _ color.NRGBA) layout.Dimensions {
			return kit.DrawIcon(gtx, ic, col)
		}, false, 22)
	})
}

func (u *UI) composeWaitUnder(gtx layout.Context, wt core.Worktree, id string, op compose.Op, since time.Time, name string, row layout.Widget) layout.Dimensions {
	if op == "" {
		return row(gtx)
	}
	who := "Docker"
	if wt.RemEnv != "" {
		if h, ok := u.state.RemEnv(wt.RemEnv); ok {
			who = "Docker on " + h.Name
		}
	}
	load := kit.Load{What: who + " is " + composeOpWords(op) + " " + name, Op: "compose/" + string(op), Place: string(wt.RemEnv), Since: since}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(row),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: theme.Pad, Right: theme.Pad, Bottom: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.LoadLine(gtx, id, load)
			})
		}),
	)
}

func composeOpWords(op compose.Op) string {
	switch op {
	case compose.OpUp:
		return "creating and starting"
	case compose.OpStop:
		return "stopping"
	case compose.OpKill:
		return "killing"
	case compose.OpDown:
		return "removing the containers of"
	case compose.OpStart:
		return "starting"
	case compose.OpRestart:
		return "restarting"
	}
	return "working on"
}

func (u *UI) composeBusy(gtx layout.Context, id string) layout.Dimensions {
	return kit.LabelledBox(id, func(gtx layout.Context) layout.Dimensions {
		px := gtx.Dp(22)
		gtx.Constraints = layout.Exact(image.Pt(px, px))
		return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return u.checksRunning(gtx, 14, theme.TextDim)
		})
	})(gtx)
}

func (u *UI) composeStackRow(gtx layout.Context, wt core.Worktree, r composeRow, selected bool) layout.Dimensions {
	v := &u.compose
	st := v.state(r.id)
	stack := r.stack
	file := stack.File.Path
	editing := u.rename.active(uiview.RenameProfile, core.ID(composeKey(wt.ID, file)))
	return u.composeWaitUnder(gtx, wt, "compose-wait:"+file, stack.Op, stack.OpSince, stack.File.Name(), func(gtx layout.Context) layout.Dimensions {
		return u.composeStackRowLine(gtx, wt, r, selected, st, stack, file, editing)
	})
}

func (u *UI) composeStackRowLine(gtx layout.Context, wt core.Worktree, r composeRow, selected bool, st *composeRowState, stack compose.Stack, file string, editing bool) layout.Dimensions {
	v := &u.compose
	return st.menu.LayoutLazy(&u.Menus, gtx, func(gtx layout.Context) layout.Dimensions {
		return u.TreeRowFill(gtx, &st.click, "compose:"+r.id, selected, false, uiview.AreaCompose, theme.RowHeight+4, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: theme.PadSmall, Right: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if !stack.Created() {
							return layout.Spacer{Width: 18}.Layout(gtx)
						}
						chevron, state := u.icons.Expanded, "open"
						if v.folded[composeKey(wt.ID, file)] {
							chevron, state = u.icons.Collapsed, "closed"
						}
						return st.fold.Layout(gtx, kit.Labelled("compose-fold:"+file+":"+state, func(gtx layout.Context) layout.Dimensions {
							return layout.UniformInset(2).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								return kit.SmallIconColour(gtx, chevron, 14, theme.TextDim)
							})
						}))
					}),
					kit.Hspace(2),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						if editing {
							return u.rename.editor(u, gtx, "rename:compose-profile:"+file)
						}
						return u.composeStackName(gtx, stack)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						status := stackStatus(stack)
						if status == "" || editing {
							return layout.Dimensions{}
						}
						gtx.Constraints.Max.X = gtx.Constraints.Max.X / 2
						return layout.Inset{Left: theme.Pad, Right: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, status)
							l.MaxLines = 1
							return kit.LabelledBox("compose-status:"+file+":"+status, l.Layout)(gtx)
						})
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.composeStackButtons(gtx, wt, st, stack)
					}),
				)
			})
		})
	}, func() []menus.MenuItem { return u.composeStackMenu(wt, stack) })
}

func (u *UI) composeStackName(gtx layout.Context, stack compose.Stack) layout.Dimensions {
	children := []layout.FlexChild{}
	if dir := stack.File.Dir(); dir != "" {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = gtx.Constraints.Max.X * 2 / 5
			l := u.Label(theme.FontUI, theme.TextSize, theme.TextDim, dir+"/")
			l.MaxLines = 1
			return l.Layout(gtx)
		}))
	}
	colour := theme.Text
	if !stack.Created() {
		colour = theme.TextDim
	}
	name := u.Label(theme.FontUIMedium, theme.TextSize, colour, stack.File.Name())
	name.MaxLines = 1
	children = append(children, layout.Rigid(name.Layout))
	if len(stack.Profiles) > 0 {
		profiles := strings.Join(stack.Profiles, ",")
		children = append(children, kit.Hspace(theme.Pad), layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.Accent, strings.Join(stack.Profiles, ", "))
			l.MaxLines = 1
			return kit.LabelledBox("compose-profiles:"+stack.File.Path+":"+profiles, l.Layout)(gtx)
		}))
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx, children...)
}

func (u *UI) composeStackButtons(gtx layout.Context, wt core.Worktree, st *composeRowState, stack compose.Stack) layout.Dimensions {
	file := stack.File.Path
	children := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			switch op, ok := stackPrimary(stack); {
			case !ok:
				return u.composeBusy(gtx, "compose-busy:"+file)
			case op == compose.OpKill:
				return u.composeButton(gtx, &st.primary, "compose-kill:"+file, "Kill: stop without waiting", u.icons.Stop, theme.Danger)
			case op == compose.OpStop:
				return u.composeButton(gtx, &st.primary, "compose-stop:"+file, "Stop", u.icons.Stop, theme.TextDim)
			}
			return u.composeButton(gtx, &st.primary, "compose-up:"+file, "Up: create and start", u.icons.Play, theme.PROpen)
		}),
	}
	if stackCanDown(stack) {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.composeButton(gtx, &st.second, "compose-down:"+file, "Down: remove the containers", u.icons.Trash, theme.TextDim)
		}))
	}
	if stack.Created() {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.composeButton(gtx, &st.logs, "compose-logs:"+file, "Logs of all containers", u.icons.Logs, theme.TextDim)
		}))
	}
	children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return st.moreMenu.LayoutLazy(&u.Menus, gtx, func(gtx layout.Context) layout.Dimensions {
			return u.IconButton(gtx, &st.more, "compose-more:"+file, u.icons.More, false, 22)
		}, func() []menus.MenuItem { return u.composeStackMenu(wt, stack) })
	}))
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
}

func composeDoing(op compose.Op) string { return strings.ToLower(op.Doing()) }

func killing(op compose.Op) string {
	if op == compose.OpKill {
		return composeDoing(op)
	}
	return ""
}

func (u *UI) composeStackMenu(wt core.Worktree, stack compose.Stack) []menus.MenuItem {
	file := stack.File.Path
	act := func(op compose.Op) func() {
		return func() {
			u.sink.Push(core.ComposeAction{WorktreeID: wt.ID, File: file, Op: string(op)})
		}
	}
	doing, down, none := composeDoing(stack.Op), "not running", ""
	up := "Up"
	if stack.Up() {
		up, down = "Up (Apply Changes)", ""
	}
	if !stack.Created() {
		none = "no containers"
	}
	return []menus.MenuItem{
		menus.MenuItem{Id: "compose-up", Label: up, Action: act(compose.OpUp)}.Unless(doing),
		menus.MenuItem{Id: "compose-stop", Label: "Stop", Action: act(compose.OpStop)}.Unless(cmp.Or(doing, down)),
		menus.MenuItem{Id: "compose-restart", Label: "Restart", Action: act(compose.OpRestart)}.Unless(cmp.Or(doing, down)),
		menus.MenuItem{Id: "compose-kill", Label: "Kill", Danger: true, Action: act(compose.OpKill)}.Unless(cmp.Or(killing(stack.Op), down)),
		menus.MenuItem{Id: "compose-down", Label: "Down (Remove Containers)", Danger: true, Action: act(compose.OpDown)}.Unless(cmp.Or(doing, none)),
		menus.Separator(),
		menus.MenuItem{Id: "compose-logs", Label: "Show All Logs", Action: func() {
			u.sink.Push(core.OpenComposeLogs{WorktreeID: wt.ID, File: file, Pin: true})
		}}.Unless(none),
		{Id: "compose-profiles", Label: "Profiles", Sub: u.composeProfilesMenu(wt, stack)},
		menus.Separator(),
		{Id: "compose-open", Label: "Open " + stack.File.Name(), Action: func() {
			u.sink.Push(core.OpenFile{WorktreeID: wt.ID, Path: file, Pin: true})
		}},
		u.composeHideItem(wt, stack),
	}
}

func (u *UI) composeHideItem(wt core.Worktree, stack compose.Stack) menus.MenuItem {
	file := stack.File.Path
	return menus.MenuItem{Id: "compose-hide", Label: "Hide (" + spaceconfig.Dir + "/" + spaceconfig.SharedFile + ")", Action: func() {
		u.sink.Push(core.SetComposeHidden{WorktreeID: wt.ID, File: file, Hidden: true})
	}}
}

func (u *UI) composeProfilesMenu(wt core.Worktree, stack compose.Stack) []menus.MenuItem {
	file := stack.File.Path
	set := func(profiles []string) {
		u.sink.Push(core.SetComposeProfiles{WorktreeID: wt.ID, File: file, Profiles: profiles})
	}
	names := slices.Clone(stack.File.Profiles)
	for _, p := range stack.Profiles {
		if !slices.Contains(names, p) {
			names = append(names, p)
		}
	}
	var items []menus.MenuItem
	for _, p := range names {
		on := slices.Contains(stack.Profiles, p)
		items = append(items, menus.MenuItem{Id: "compose-profile:" + p, Label: p, Ticked: on, Action: func() {
			next := slices.DeleteFunc(slices.Clone(stack.Profiles), func(x string) bool { return x == p })
			if !on {
				next = append(next, p)
			}
			set(next)
		}})
	}
	if len(items) > 0 {
		items = append(items, menus.Separator())
	}
	noProfile := ""
	if len(stack.Profiles) == 0 {
		noProfile = "none chosen"
	}
	items = append(items,
		menus.MenuItem{Id: "compose-profile-other", Label: "Other…", Action: func() {
			u.StartRename(uiview.RenameProfile, core.ID(composeKey(wt.ID, file)), "")
		}},
		menus.MenuItem{Id: "compose-profile-none", Label: "None", Action: func() { set(nil) }}.Unless(noProfile),
	)
	return items
}

func (u *UI) commitComposeProfile(key core.ID, text string) {
	wt, file, ok := strings.Cut(string(key), "\x00")
	if !ok {
		return
	}
	var profiles []string
	if u.composeSrc != nil {
		for _, st := range u.composeSrc.Compose(core.ID(wt)).Stacks {
			if st.File.Path == file {
				profiles = slices.Clone(st.Profiles)
			}
		}
	}
	for _, p := range strings.FieldsFunc(text, func(r rune) bool { return r == ',' || r == ' ' || r == '\t' }) {
		if !slices.Contains(profiles, p) {
			profiles = append(profiles, p)
		}
	}
	u.sink.Push(core.SetComposeProfiles{WorktreeID: core.ID(wt), File: file, Profiles: profiles})
}

func (u *UI) composeContainerRow(gtx layout.Context, wt core.Worktree, r composeRow, selected bool) layout.Dimensions {
	v := &u.compose
	st := v.state(r.id)
	c := *r.container
	file := r.stack.File.Path
	ref := file + "/" + c.Name
	name := c.Service
	if name == "" || slices.ContainsFunc(r.stack.Containers, func(o compose.Container) bool { return o.Service == c.Service && o.Name != c.Name }) {
		name = c.Name
	}
	return u.composeWaitUnder(gtx, wt, "compose-wait:"+ref, r.stack.ServiceOps[c.Service], r.stack.ServiceOpsSince[c.Service], name, func(gtx layout.Context) layout.Dimensions {
		return st.menu.LayoutLazy(&u.Menus, gtx, func(gtx layout.Context) layout.Dimensions {
			return u.TreeRowFill(gtx, &st.click, "compose:"+r.id, selected, false, uiview.AreaCompose, theme.RowHeight, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: theme.PadSmall + 22, Right: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(kit.LabelledBox("compose-state:"+ref+":"+c.Label(), func(gtx layout.Context) layout.Dimensions {
							return u.composeStateIcon(gtx, c, 14)
						})),
						kit.Hspace(theme.Pad),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							gtx.Constraints.Max.X = gtx.Constraints.Max.X * 3 / 5
							colour := theme.Text
							if !c.Up() {
								colour = theme.TextDim
							}
							l := u.Label(theme.FontMonoName, theme.TextSizeMono, colour, name)
							l.MaxLines = 1
							return l.Layout(gtx)
						}),
						kit.Hspace(theme.Pad),
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, containerStatus(c))
							l.MaxLines = 1
							return l.Layout(gtx)
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.composeContainerButtons(gtx, st, r.stack, c, ref)
						}),
					)
				})
			})
		}, func() []menus.MenuItem { return u.composeContainerMenu(wt, r.stack, c) })
	})
}

func containerStatus(c compose.Container) string {
	s := c.Label()
	if ports := publishedPorts(c.Ports); ports != "" && c.Up() {
		s += " · " + ports
	}
	return s
}

func publishedPorts(ports string) string {
	var out []string
	for p := range strings.SplitSeq(ports, ",") {
		host, _, ok := strings.Cut(strings.TrimSpace(p), "->")
		if !ok {
			continue
		}
		port := host[strings.LastIndex(host, ":")+1:]
		if port = ":" + port; !slices.Contains(out, port) {
			out = append(out, port)
		}
	}
	return strings.Join(out, " ")
}

func (u *UI) composeContainerButtons(gtx layout.Context, st *composeRowState, stack compose.Stack, c compose.Container, ref string) layout.Dimensions {
	children := []layout.FlexChild{}
	op, ok := containerPrimary(stack, c)
	if ok && c.Up() && op == compose.OpStop {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.composeButton(gtx, &st.second, "compose-restart:"+ref, "Restart", u.icons.Restart, theme.TextDim)
		}))
	}
	children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		switch {
		case !ok:
			return u.composeBusy(gtx, "compose-busy:"+ref)
		case op == compose.OpKill:
			return u.composeButton(gtx, &st.primary, "compose-kill:"+ref, "Kill: stop without waiting", u.icons.Stop, theme.Danger)
		case op == compose.OpStop:
			return u.composeButton(gtx, &st.primary, "compose-stop:"+ref, "Stop", u.icons.Stop, theme.TextDim)
		}
		return u.composeButton(gtx, &st.primary, "compose-start:"+ref, "Start", u.icons.Play, theme.PROpen)
	}))
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
}

func (u *UI) composeContainerMenu(wt core.Worktree, stack compose.Stack, c compose.Container) []menus.MenuItem {
	file := stack.File.Path
	act := func(op compose.Op) func() {
		return func() {
			u.sink.Push(core.ComposeAction{WorktreeID: wt.ID, File: file, Service: c.Service, Op: string(op)})
		}
	}
	op := stack.ServiceOps[c.Service]
	doing, up, down := composeDoing(op), "", "not running"
	if c.Up() {
		up, down = "already running", ""
	}
	return []menus.MenuItem{
		{Id: "compose-logs", Label: "Show Logs", Action: func() {
			u.sink.Push(core.OpenComposeLogs{WorktreeID: wt.ID, File: file, Service: c.Service, Pin: true})
		}},
		menus.Separator(),
		menus.MenuItem{Id: "compose-start", Label: "Start", Action: act(compose.OpStart)}.Unless(cmp.Or(doing, up)),
		menus.MenuItem{Id: "compose-stop", Label: "Stop", Action: act(compose.OpStop)}.Unless(cmp.Or(doing, down)),
		menus.MenuItem{Id: "compose-restart", Label: "Restart", Action: act(compose.OpRestart)}.Unless(cmp.Or(doing, down)),
		menus.MenuItem{Id: "compose-kill", Label: "Kill", Danger: true, Action: act(compose.OpKill)}.Unless(cmp.Or(killing(op), down)),
	}
}

func (u *UI) composeStateIcon(gtx layout.Context, c compose.Container, size unit.Dp) layout.Dimensions {
	px := gtx.Dp(size)
	dims := layout.Dimensions{Size: image.Pt(px, px)}
	ring := func(col color.NRGBA) layout.Dimensions {
		width := max(float32(px)*2/14, 1.5)
		u.Strokes.Arc(gtx, px, float32(px)*5/14-width/2+1, 0, 2*math.Pi, width, col)
		return dims
	}
	switch c.Phase() {
	case compose.PhaseRunning:
		d := px * 8 / 14
		off := (px - d) / 2
		kit.FillEllipse(gtx, image.Rectangle{Min: image.Pt(off, off), Max: image.Pt(off+d, off+d)}, theme.PROpen)
		return dims
	case compose.PhaseHealthy:
		return kit.SmallIconColour(gtx, u.icons.CheckOK, size, theme.PROpen)
	case compose.PhaseStarting:
		return u.checksRunning(gtx, size, theme.CheckPending)
	case compose.PhaseUnhealthy:
		return kit.SmallIconColour(gtx, u.icons.CheckFail, size, theme.CheckPending)
	case compose.PhaseRestarting:
		return u.checksRunning(gtx, size, theme.Danger)
	case compose.PhasePaused:
		return kit.SmallIconColour(gtx, u.icons.Pause, size, theme.TextDim)
	case compose.PhaseFailed:
		return kit.SmallIconColour(gtx, u.icons.CheckFail, size, theme.Danger)
	case compose.PhaseRemoving:
		return u.checksRunning(gtx, size, theme.TextFaint)
	case compose.PhaseExited:
		return ring(theme.TextDim)
	}
	return ring(theme.TextFaint)
}

func (u *UI) stepCompose(step int) {
	v := &u.compose
	rows := v.shown
	if len(rows) == 0 {
		return
	}
	at := slices.IndexFunc(rows, func(r composeRow) bool { return r.id == v.sel })
	next := min(max(at+step, 0), len(rows)-1)
	v.sel = rows[next].id
	v.list.ScrollTo(next)
}

func (u *UI) navigateCompose(e key.Event) bool {
	if e.Modifiers != 0 {
		return false
	}
	v := &u.compose
	rows := v.shown
	at := slices.IndexFunc(rows, func(r composeRow) bool { return r.id == v.sel })
	switch e.Name {
	case key.NameDownArrow:
		u.stepCompose(1)
	case key.NameUpArrow:
		u.stepCompose(-1)
	case key.NameLeftArrow, key.NameRightArrow:
		if at < 0 {
			return true
		}
		r := rows[at]
		file := r.stack.File.Path
		folded := v.folded[composeKey(v.wt, file)]
		switch {
		case e.Name == key.NameLeftArrow && r.container != nil:
			v.sel = stackRowID(file)
		case (e.Name == key.NameLeftArrow) != folded && r.stack.Created():
			u.toggleComposeFold(v.wt, file)
		}
	case key.NameReturn:
		if at < 0 {
			return true
		}
		r := rows[at]
		switch {
		case r.container != nil:
			u.sink.Push(core.OpenComposeLogs{WorktreeID: v.wt, File: r.stack.File.Path, Service: r.container.Service})
		case r.stack.Created():
			u.sink.Push(core.OpenComposeLogs{WorktreeID: v.wt, File: r.stack.File.Path})
		}
	default:
		return false
	}
	return true
}
