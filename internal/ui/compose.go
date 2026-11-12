package ui

import (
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
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type ComposeSource interface {
	Compose(wt core.ID) compose.View
}

func (u *UI) SetComposeSource(s ComposeSource) { u.composeSrc = s }

type composeRowState struct {
	click, fold                 widget.Clickable
	primary, second, logs, more widget.Clickable
	menu, moreMenu              menu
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
	return !st.swapped.IsZero() && now.Sub(st.swapped) < noticeSwapGuard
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
		st.moreMenu.area.Activation = pointer.ButtonPrimary
		st.moreMenu.area.AbsolutePosition = true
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
	return u.toolWindow(gtx, "Compose", areaCompose, func(gtx layout.Context) layout.Dimensions {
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
			return u.materialList(gtx, &v.list, len(rows), func(gtx layout.Context, i int) layout.Dimensions {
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
	return u.area(id, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: 28, Left: theme.Pad * 2, Right: theme.Pad * 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(u.label(theme.FontUIBold, theme.TextSize, theme.TextDim, title).Layout),
				vspace(6),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if hint == "" {
						return layout.Dimensions{}
					}
					l := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, hint)
					l.Alignment = text.Middle
					return l.Layout(gtx)
				}),
			)
		})
	})(gtx)
}

func (u *UI) composeError(gtx layout.Context, msg string) layout.Dimensions {
	return u.area("compose:error", func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: theme.Pad + theme.PadSmall, Right: theme.Pad, Top: 6, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.warningTriangle(gtx, gtx.Dp(14)) }),
				hspace(theme.Pad),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					l := u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, msg)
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
		u.focusArea, u.lastToolWindow = areaCompose, twCompose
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
			pin := u.clickCount(gtx, "compose:"+r.id) >= 2
			open(pin)
			if pin {
				u.focusArea = areaPane
				u.refocus = true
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
		return plural(up, "container", "containers") + " running"
	}
	return fmt.Sprintf("%d of %d containers running", up, len(st.Containers))
}

func (u *UI) composeButton(gtx layout.Context, c *widget.Clickable, id, tip string, ic *widget.Icon, col color.NRGBA) layout.Dimensions {
	return u.textTip(gtx, id, tip, func(gtx layout.Context) layout.Dimensions {
		return u.glyphButton(gtx, c, id, func(gtx layout.Context, _ color.NRGBA) layout.Dimensions {
			return drawIcon(gtx, ic, col)
		}, false, 22)
	})
}

func (u *UI) composeBusy(gtx layout.Context, id string) layout.Dimensions {
	return labelledBox(id, func(gtx layout.Context) layout.Dimensions {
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
	editing := u.rename.active(renameProfile, core.ID(composeKey(wt.ID, file)))
	return st.menu.layoutLazy(u, gtx, func(gtx layout.Context) layout.Dimensions {
		return u.treeRowFill(gtx, &st.click, "compose:"+r.id, selected, false, areaCompose, theme.RowHeight+4, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: theme.PadSmall, Right: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if !stack.Created() {
							return layout.Spacer{Width: 18}.Layout(gtx)
						}
						chevron, state := u.icons.expanded, "open"
						if v.folded[composeKey(wt.ID, file)] {
							chevron, state = u.icons.collapsed, "closed"
						}
						return st.fold.Layout(gtx, labelled("compose-fold:"+file+":"+state, func(gtx layout.Context) layout.Dimensions {
							return layout.UniformInset(2).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								return smallIconColour(gtx, chevron, 14, theme.TextDim)
							})
						}))
					}),
					hspace(2),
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
							l := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, status)
							l.MaxLines = 1
							return labelledBox("compose-status:"+file+":"+status, l.Layout)(gtx)
						})
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.composeStackButtons(gtx, wt, st, stack)
					}),
				)
			})
		})
	}, func() []menuItem { return u.composeStackMenu(wt, stack) })
}

func (u *UI) composeStackName(gtx layout.Context, stack compose.Stack) layout.Dimensions {
	children := []layout.FlexChild{}
	if dir := stack.File.Dir(); dir != "" {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = gtx.Constraints.Max.X * 2 / 5
			l := u.label(theme.FontUI, theme.TextSize, theme.TextDim, dir+"/")
			l.MaxLines = 1
			return l.Layout(gtx)
		}))
	}
	colour := theme.Text
	if !stack.Created() {
		colour = theme.TextDim
	}
	name := u.label(theme.FontUIMedium, theme.TextSize, colour, stack.File.Name())
	name.MaxLines = 1
	children = append(children, layout.Rigid(name.Layout))
	if len(stack.Profiles) > 0 {
		profiles := strings.Join(stack.Profiles, ",")
		children = append(children, hspace(theme.Pad), layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			l := u.label(theme.FontUI, theme.TextSizeSmall, theme.Accent, strings.Join(stack.Profiles, ", "))
			l.MaxLines = 1
			return labelledBox("compose-profiles:"+stack.File.Path+":"+profiles, l.Layout)(gtx)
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
				return u.composeButton(gtx, &st.primary, "compose-kill:"+file, "Kill: stop without waiting", u.icons.stop, theme.Danger)
			case op == compose.OpStop:
				return u.composeButton(gtx, &st.primary, "compose-stop:"+file, "Stop", u.icons.stop, theme.TextDim)
			}
			return u.composeButton(gtx, &st.primary, "compose-up:"+file, "Up: create and start", u.icons.play, theme.PROpen)
		}),
	}
	if stackCanDown(stack) {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.composeButton(gtx, &st.second, "compose-down:"+file, "Down: remove the containers", u.icons.trash, theme.TextDim)
		}))
	}
	if stack.Created() {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.composeButton(gtx, &st.logs, "compose-logs:"+file, "Logs of all containers", u.icons.logs, theme.TextDim)
		}))
	}
	children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return st.moreMenu.layoutLazy(u, gtx, func(gtx layout.Context) layout.Dimensions {
			return u.iconButton(gtx, &st.more, "compose-more:"+file, u.icons.more, false, 22)
		}, func() []menuItem { return u.composeStackMenu(wt, stack) })
	}))
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
}

func (u *UI) composeStackMenu(wt core.Worktree, stack compose.Stack) []menuItem {
	file := stack.File.Path
	act := func(op compose.Op) func() {
		return func() {
			u.sink.Push(core.ComposeAction{WorktreeID: wt.ID, File: file, Op: string(op)})
		}
	}
	busy := stack.Op != ""
	up := "Up"
	if stack.Up() {
		up = "Up (Apply Changes)"
	}
	return []menuItem{
		{id: "compose-up", label: up, disabled: busy, action: act(compose.OpUp)},
		{id: "compose-stop", label: "Stop", disabled: busy || !stack.Up(), action: act(compose.OpStop)},
		{id: "compose-restart", label: "Restart", disabled: busy || !stack.Up(), action: act(compose.OpRestart)},
		{id: "compose-kill", label: "Kill", disabled: !stack.Up() || stack.Op == compose.OpKill, danger: true, action: act(compose.OpKill)},
		{id: "compose-down", label: "Down (Remove Containers)", disabled: busy || !stack.Created(), danger: true, action: act(compose.OpDown)},
		separator(),
		{id: "compose-logs", label: "Show All Logs", disabled: !stack.Created(), action: func() {
			u.sink.Push(core.OpenComposeLogs{WorktreeID: wt.ID, File: file, Pin: true})
		}},
		{id: "compose-profiles", label: "Profiles", sub: u.composeProfilesMenu(wt, stack)},
		separator(),
		{id: "compose-open", label: "Open " + stack.File.Name(), action: func() {
			u.sink.Push(core.OpenFile{WorktreeID: wt.ID, Path: file, Pin: true})
		}},
		u.composeHideItem(wt, stack),
	}
}

func (u *UI) composeHideItem(wt core.Worktree, stack compose.Stack) menuItem {
	file := stack.File.Path
	return menuItem{id: "compose-hide", label: "Hide (" + spaceconfig.Dir + "/" + spaceconfig.SharedFile + ")", action: func() {
		u.sink.Push(core.SetComposeHidden{WorktreeID: wt.ID, File: file, Hidden: true})
	}}
}

func (u *UI) composeProfilesMenu(wt core.Worktree, stack compose.Stack) []menuItem {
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
	var items []menuItem
	for _, p := range names {
		on := slices.Contains(stack.Profiles, p)
		items = append(items, menuItem{id: "compose-profile:" + p, label: p, ticked: on, action: func() {
			next := slices.DeleteFunc(slices.Clone(stack.Profiles), func(x string) bool { return x == p })
			if !on {
				next = append(next, p)
			}
			set(next)
		}})
	}
	if len(items) > 0 {
		items = append(items, separator())
	}
	items = append(items,
		menuItem{id: "compose-profile-other", label: "Other…", action: func() {
			u.startRename(renameProfile, core.ID(composeKey(wt.ID, file)), "")
		}},
		menuItem{id: "compose-profile-none", label: "None", disabled: len(stack.Profiles) == 0, action: func() { set(nil) }},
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
	return st.menu.layoutLazy(u, gtx, func(gtx layout.Context) layout.Dimensions {
		return u.treeRowFill(gtx, &st.click, "compose:"+r.id, selected, false, areaCompose, theme.RowHeight, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: theme.PadSmall + 22, Right: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(labelledBox("compose-state:"+ref+":"+c.Label(), func(gtx layout.Context) layout.Dimensions {
						return u.composeStateIcon(gtx, c, 14)
					})),
					hspace(theme.Pad),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Max.X = gtx.Constraints.Max.X * 3 / 5
						colour := theme.Text
						if !c.Up() {
							colour = theme.TextDim
						}
						l := u.label(theme.FontMonoName, theme.TextSizeMono, colour, name)
						l.MaxLines = 1
						return l.Layout(gtx)
					}),
					hspace(theme.Pad),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						l := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, containerStatus(c))
						l.MaxLines = 1
						return l.Layout(gtx)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.composeContainerButtons(gtx, st, r.stack, c, ref)
					}),
				)
			})
		})
	}, func() []menuItem { return u.composeContainerMenu(wt, r.stack, c) })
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
			return u.composeButton(gtx, &st.second, "compose-restart:"+ref, "Restart", u.icons.restart, theme.TextDim)
		}))
	}
	children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		switch {
		case !ok:
			return u.composeBusy(gtx, "compose-busy:"+ref)
		case op == compose.OpKill:
			return u.composeButton(gtx, &st.primary, "compose-kill:"+ref, "Kill: stop without waiting", u.icons.stop, theme.Danger)
		case op == compose.OpStop:
			return u.composeButton(gtx, &st.primary, "compose-stop:"+ref, "Stop", u.icons.stop, theme.TextDim)
		}
		return u.composeButton(gtx, &st.primary, "compose-start:"+ref, "Start", u.icons.play, theme.PROpen)
	}))
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
}

func (u *UI) composeContainerMenu(wt core.Worktree, stack compose.Stack, c compose.Container) []menuItem {
	file := stack.File.Path
	act := func(op compose.Op) func() {
		return func() {
			u.sink.Push(core.ComposeAction{WorktreeID: wt.ID, File: file, Service: c.Service, Op: string(op)})
		}
	}
	busy := stack.ServiceOps[c.Service] != ""
	return []menuItem{
		{id: "compose-logs", label: "Show Logs", action: func() {
			u.sink.Push(core.OpenComposeLogs{WorktreeID: wt.ID, File: file, Service: c.Service, Pin: true})
		}},
		separator(),
		{id: "compose-start", label: "Start", disabled: busy || c.Up(), action: act(compose.OpStart)},
		{id: "compose-stop", label: "Stop", disabled: busy || !c.Up(), action: act(compose.OpStop)},
		{id: "compose-restart", label: "Restart", disabled: busy || !c.Up(), action: act(compose.OpRestart)},
		{id: "compose-kill", label: "Kill", disabled: !c.Up() || stack.ServiceOps[c.Service] == compose.OpKill, danger: true, action: act(compose.OpKill)},
	}
}

func (u *UI) composeStateIcon(gtx layout.Context, c compose.Container, size unit.Dp) layout.Dimensions {
	px := gtx.Dp(size)
	dims := layout.Dimensions{Size: image.Pt(px, px)}
	ring := func(col color.NRGBA) layout.Dimensions {
		width := max(float32(px)*2/14, 1.5)
		u.strokes.arc(gtx, px, float32(px)*5/14-width/2+1, 0, 2*math.Pi, width, col)
		return dims
	}
	switch c.Phase() {
	case compose.PhaseRunning:
		d := px * 8 / 14
		off := (px - d) / 2
		fillEllipse(gtx, image.Rectangle{Min: image.Pt(off, off), Max: image.Pt(off+d, off+d)}, theme.PROpen)
		return dims
	case compose.PhaseHealthy:
		return smallIconColour(gtx, u.icons.checkOK, size, theme.PROpen)
	case compose.PhaseStarting:
		return u.checksRunning(gtx, size, theme.CheckPending)
	case compose.PhaseUnhealthy:
		return smallIconColour(gtx, u.icons.checkFail, size, theme.CheckPending)
	case compose.PhaseRestarting:
		return u.checksRunning(gtx, size, theme.Danger)
	case compose.PhasePaused:
		return smallIconColour(gtx, u.icons.pause, size, theme.TextDim)
	case compose.PhaseFailed:
		return smallIconColour(gtx, u.icons.checkFail, size, theme.Danger)
	case compose.PhaseRemoving:
		return u.checksRunning(gtx, size, theme.TextFaint)
	case compose.PhaseExited:
		return ring(theme.TextDim)
	}
	return ring(theme.TextFaint)
}

func (u *UI) navigateCompose(e key.Event) bool {
	if e.Modifiers != 0 {
		return false
	}
	v := &u.compose
	rows := v.shown
	at := slices.IndexFunc(rows, func(r composeRow) bool { return r.id == v.sel })
	switch e.Name {
	case key.NameDownArrow, key.NameUpArrow:
		if len(rows) == 0 {
			return true
		}
		next := min(at+1, len(rows)-1)
		if e.Name == key.NameUpArrow {
			next = max(at-1, 0)
		}
		v.sel = rows[next].id
		v.list.ScrollTo(next)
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
