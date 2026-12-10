package shipview

import (
	"fmt"
	"image/color"
	"strings"

	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type mergeStep struct {
	open                    bool
	auto, anyway            bool
	head                    string
	texts                   map[string]*mergeFields
	focus                   bool
	keys                    bool
	confirm, cancel, reread widget.Clickable
	run                     uiview.ActionRun
}

type mergeFields struct {
	title, message widget.Editor
	github         forge.CommitText
}

func (v *mergeBox) stepOf(key core.PRKey) *mergeStep {
	if v.steps == nil {
		v.steps = map[core.PRKey]*mergeStep{}
	}
	st, ok := v.steps[key]
	if !ok {
		st = &mergeStep{}
		v.steps[key] = st
	}
	return st
}

func (st *mergeStep) start(auto bool, d forge.Detail) {
	st.open, st.auto, st.anyway, st.head, st.focus = true, auto, false, d.PR.HeadOID, true
	st.run.Refused, st.run.Reason = false, ""
}

func (st *mergeStep) fields(method string, d forge.Detail) (*mergeFields, bool) {
	text, ok := d.CommitTextFor(method)
	if !ok {
		return nil, false
	}
	if st.texts == nil {
		st.texts = map[string]*mergeFields{}
	}
	f, have := st.texts[method]
	if !have {
		f = &mergeFields{github: text}
		f.title.SingleLine, f.title.Submit = true, true
		f.title.SetText(text.Headline)
		f.message.SetText(text.Body)
		st.texts[method] = f
	}
	return f, true
}

func (st *mergeStep) moved(d forge.Detail) bool {
	return st.head != "" && d.PR.HeadOID != "" && d.PR.HeadOID != st.head
}

type stepKind struct {
	auto, stacked bool
	method        string
	site, pr      string
	project       bool
}

func (st *mergeStep) action(wt core.Worktree, d forge.Detail, k stepKind) core.PRAction {
	act := core.PRAction{WorktreeID: wt.ID, Number: d.PR.Number, Kind: core.PRMerge, Method: k.method, Head: st.head}
	if k.auto {
		act.Kind = core.PRAutoMerge
	}
	if f, ok := st.texts[k.method]; ok && !k.stacked {
		act.Title, act.Body = f.title.Text(), f.message.Text()
	}
	return act
}

func (st *mergeStep) shown(d forge.Detail, s forge.Standing) bool {
	if st.run.Running() {
		return true
	}
	if !st.open {
		return false
	}
	ok := s.CanMerge || st.anyway && d.CanMergeAsAdmin && d.PR.Open()
	if st.auto {
		ok = !s.CanMerge && d.CanAutoMerge && d.AutoMerge == nil
	}
	if !ok {
		st.open = false
	}
	return ok
}

func (v *mergeBox) layoutMergeStep(u *ShipView, gtx layout.Context, wt core.Worktree, d forge.Detail, info forge.RepoInfo, st *mergeStep) layout.Dimensions {
	h := u.HostOf(wt.ID)
	picks, _ := h.Can(forge.CanPickMethod)
	k := stepKind{auto: st.auto, method: v.mergeMethod(info), site: h.Words.Site, pr: h.Words.PR, project: !picks}
	k.stacked = !k.auto && StackBelow(d) > 0
	f, hasFields := st.fields(k.method, d)
	hasFields = hasFields && !k.stacked
	running := st.run.Running()
	moved := st.moved(d)
	if f != nil {
		f.title.ReadOnly, f.message.ReadOnly = running, running
	}

	confirm := func() {
		if running || moved {
			return
		}
		st.run.Start(u.RunHost(), gtx, st.action(wt, d, k))
	}
	closeStep := func() {
		if running {
			return
		}
		st.open = false
		u.SetRefocus()
	}
	if st.confirm.Clicked(gtx) {
		confirm()
	}
	if st.cancel.Clicked(gtx) {
		closeStep()
	}
	if st.reread.Clicked(gtx) {
		u.Sink().Push(core.RefreshPRs{WorktreeID: wt.ID})
		st.head = d.PR.HeadOID
		st.run.Refused, st.run.Reason = false, ""
		moved = false
	}
	tags := []event.Tag{&st.keys}
	if hasFields {
		tags = append(tags, &f.title, &f.message)
	}
	for _, tag := range tags {
		filters := []event.Filter{key.Filter{Focus: tag, Name: key.NameReturn, Required: keymap.Shortcut()}, key.Filter{Focus: tag, Name: key.NameEscape}}
		if tag == event.Tag(&st.keys) {
			filters = append(filters, key.FocusFilter{Target: tag})
		}
		for {
			ev, ok := gtx.Event(filters...)
			if !ok {
				break
			}
			if e, ok := ev.(key.Event); ok && e.State == key.Press {
				if e.Name == key.NameEscape {
					closeStep()
				} else {
					confirm()
				}
			}
		}
	}
	if hasFields {
		for {
			ev, ok := f.title.Update(gtx)
			if !ok {
				break
			}
			if _, ok := ev.(widget.SubmitEvent); ok {
				gtx.Execute(key.FocusCmd{Tag: &f.message})
			}
		}
	}
	if st.focus {
		st.focus = false
		if hasFields {
			f.title.SetCaret(f.title.Len(), f.title.Len())
			gtx.Execute(key.FocusCmd{Tag: &f.title})
		} else {
			gtx.Execute(key.FocusCmd{Tag: &st.keys})
		}
	}
	if !st.open && !running {
		return layout.Dimensions{}
	}

	var rows []layout.FlexChild
	row := func(w layout.Widget) {
		if len(rows) > 0 {
			rows = append(rows, kit.Vspace(theme.Pad))
		}
		rows = append(rows, layout.Rigid(w))
	}
	if k.project {
		row(func(gtx layout.Context) layout.Dimensions {
			return u.Area("pr-merge-step:method", u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "into "+d.PR.BaseRef+" · "+projectMergeOfInfo(info).words()).Layout)(gtx)
		})
		row(func(gtx layout.Context) layout.Dimensions {
			lines := u.projectMergeLines(gtx, "pr-merge", h, projectMergeOfInfo(info), info.DeleteBranchOnMerge, k.method, !running, &v.squash, func(m string) { v.chosen = m })
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, lines...)
		})
	} else {
		row(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return v.methodLink(u, gtx, info, k.method) }),
				kit.Hspace(theme.PadSmall),
				layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "into "+d.PR.BaseRef).Layout),
			)
		})
	}
	if hasFields {
		row(func(gtx layout.Context) layout.Dimensions {
			return v.mergeFieldsLayout(u, gtx, info, k.method, k.site, f, running)
		})
	}
	if k.stacked {
		row(func(gtx layout.Context) layout.Dimensions { return stackRows(u, gtx, d) })
	}
	if standing := forge.StandingWith(d, h.Words); st.anyway && !standing.CanMerge {
		row(func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontUI, theme.TextSize, uiview.SbAmber(), "Merges past "+d.PR.BaseRef+"'s rules, as you may: "+kit.LowerFirst(standing.Line)+".")
			l.MaxLines = 0
			return u.Area("pr-merge-step:anyway", l.Layout)(gtx)
		})
	}
	what := mergeWhat(d, k, st.head, info.CommitEmail)
	row(func(gtx layout.Context) layout.Dimensions {
		var parts []layout.FlexChild
		add := func(f font.Font, size unit.Sp, colour color.NRGBA, s string) {
			if s != "" {
				parts = append(parts, layout.Rigid(u.Label(f, size, colour, s).Layout))
			}
		}
		add(theme.FontUI, theme.TextSize, theme.TextDim, what.lead)
		add(theme.FontUIBold, theme.TextSize, theme.Text, what.strong)
		add(theme.FontUI, theme.TextSize, theme.TextDim, what.mid)
		add(theme.FontMono, theme.TextSizeSmall, theme.Accent, what.sha)
		parts = append(parts, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontUI, theme.TextSize, theme.TextDim, what.tail)
			l.MaxLines = 0
			return l.Layout(gtx)
		}))
		return u.Area("pr-merge-step:what", kit.Labelled(what.String(), func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx, parts...)
		}))(gtx)
	})
	if moved {
		row(func(gtx layout.Context) layout.Dimensions {
			colour := theme.CheckPending
			if st.run.Refused {
				colour = theme.Danger
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					l := u.Label(theme.FontUI, theme.TextSize, colour, movedText(d, st.head, st.run.Refused))
					l.MaxLines = 0
					return u.Area("pr-merge-step:moved", l.Layout)(gtx)
				}),
				kit.Hspace(theme.Pad),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.Button(gtx, &st.reread, "btn:pr-merge-reread", "Read Again", false)
				}),
			)
		})
	} else if st.run.Refused && !running {
		row(func(gtx layout.Context) layout.Dimensions { return u.Refusal(gtx, "pr-merge-step", &st.run) })
	}
	if line := agentsStillWorking(u, wt, gtx); line != "" {
		row(func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontUI, theme.TextSize, theme.CheckPending, line)
			l.MaxLines = 0
			return u.Area("pr-merge-step:agent", l.Layout)(gtx)
		})
	}
	row(func(gtx layout.Context) layout.Dimensions {
		var load kit.Load
		if running {
			site, pr := kit.CmpOr(k.site, "the code host"), kit.CmpOr(k.pr, "pull request")
			load = kit.Load{What: site + " is merging the " + pr, Op: "pr/merge", Since: st.run.Since()}
			if k.auto {
				load = kit.Load{What: site + " is turning auto-merge on for the " + pr, Op: "pr/auto-merge-on", Since: st.run.Since()}
			}
		}
		return u.UnderLoad(gtx, "pr-merge-confirm-wait", load, layout.Inset{}, func(gtx layout.Context) layout.Dimensions {
			return v.mergeButtons(u, gtx, st, k, running, moved)
		})
	})

	return u.Area("pr-merge-step", func(gtx layout.Context) layout.Dimensions {
		dims := layout.Inset{Top: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(kit.Hline(theme.Border)),
				kit.Vspace(theme.Pad),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
				}),
			)
		})
		area := clip.Rect{}.Push(gtx.Ops)
		event.Op(gtx.Ops, &st.keys)
		area.Pop()
		return dims
	})(gtx)
}

func (v *mergeBox) mergeFieldsLayout(u *ShipView, gtx layout.Context, info forge.RepoInfo, method, site string, f *mergeFields, running bool) layout.Dimensions {
	colour := theme.Text
	if running {
		colour = theme.TextDim
	}
	field := func(ed *widget.Editor, id string, minLines, maxLines int) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			line := gtx.Dp(20)
			gtx.Constraints.Min.Y = line*minLines + gtx.Dp(12)
			gtx.Constraints.Max.Y = line*maxLines + gtx.Dp(12)
			return u.Box(gtx, theme.BorderLight, theme.Bg, func(gtx layout.Context) layout.Dimensions {
				u.TextField(ed, uiview.AreaPane)
				es := u.Editor(ed, "")
				es.Font, es.TextSize, es.Color, es.HintColor, es.SelectionColor = theme.FontUI, theme.TextSize, colour, theme.TextFaint, theme.TextSelection
				return u.Area(id, es.Layout)(gtx)
			})
		}
	}
	caption := func(s string) layout.Widget {
		return u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, s).Layout
	}
	body := f.message.Text()
	lines := 0
	if body != "" {
		lines = strings.Count(body, "\n") + 1
	}
	source := mergeTextSourceOn(site, info, method)
	if f.title.Text() != f.github.Headline || body != f.github.Body {
		source = "Edited"
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(caption("Commit title")),
		kit.Vspace(theme.PadSmall),
		layout.Rigid(field(&f.title, "field:pr-merge-title", 1, 1)),
		kit.Vspace(theme.Pad),
		layout.Rigid(caption("Commit message")),
		kit.Vspace(theme.PadSmall),
		layout.Rigid(field(&f.message, "field:pr-merge-message", 6, 12)),
		kit.Vspace(theme.PadSmall),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.Area("pr-merge-step:source", caption(source+" · "+kit.Plural(lines, "line", "lines")))(gtx)
		}),
	)
}

func (v *mergeBox) methodLink(u *ShipView, gtx layout.Context, info forge.RepoInfo, method string) layout.Dimensions {
	var items []menus.MenuItem
	for _, m := range allowedMethods(info) {
		items = append(items, menus.MenuItem{Id: "merge-method-" + strings.ToLower(m), Label: methodLabel(m), Action: func() { v.chosen = m }})
	}
	return v.methodMenu.Layout(u.MenusOf(), gtx, func(gtx layout.Context) layout.Dimensions {
		return uiview.PopLink(u.Kit, gtx, &v.method, "pr-merge:method", methodLabel(method), theme.TextSizeSmall, u.Icons().Dropdown)
	}, items)
}

func (v *mergeBox) mergeButtons(u *ShipView, gtx layout.Context, st *mergeStep, k stepKind, running, moved bool) layout.Dimensions {
	label, busy, verb := confirmLabel(k), "Merging…", "Merge"
	if k.auto {
		busy, verb = "Enabling…", "Enable"
	}
	if st.run.Refused {
		verb = "Try Again"
	}
	keys := keymap.Chord{Mods: keymap.Shortcut(), Name: key.NameReturn}.String() + " " + verb + " · Esc Cancel"
	if moved {
		keys = "Esc Cancel"
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			switch {
			case running:
				return u.BusyButton(gtx, &st.confirm, "btn:pr-merge-confirm", busy, true, true)
			case moved:
				return u.DisabledButton(gtx, "btn:pr-merge-confirm", label, "New commits arrived on the "+kit.CmpOr(k.pr, "pull request")+" since you opened this: Read Again to merge what is there now")
			}
			return u.BusyButton(gtx, &st.confirm, "btn:pr-merge-confirm", label, true, false)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if running {
				return layout.Dimensions{}
			}
			return layout.Inset{Left: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.Button(gtx, &st.cancel, "btn:pr-merge-cancel", "Cancel", false)
			})
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			if running {
				return layout.Dimensions{Size: gtx.Constraints.Min}
			}
			return layout.E.Layout(gtx, u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, keys).Layout)
		}),
	)
}

func confirmLabel(k stepKind) string {
	switch {
	case k.auto:
		return "Confirm Auto-Merge"
	case k.stacked:
		return "Confirm Stack Merge"
	case k.project:
		return "Confirm Merge"
	}
	switch k.method {
	case "SQUASH":
		return "Confirm Squash and Merge"
	case "REBASE":
		return "Confirm Rebase and Merge"
	}
	return "Confirm Merge"
}

func stackRows(u *ShipView, gtx layout.Context, d forge.Detail) layout.Dimensions {
	var rows []layout.FlexChild
	for _, e := range stackMerging(d) {
		e := e
		rows = append(rows, layout.Rigid(u.Area(fmt.Sprintf("pr-merge-step:stack:%d", e.Number), func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 2, Bottom: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				children := []layout.FlexChild{
					layout.Rigid(u.Label(theme.FontUI, theme.TextSize, theme.Accent, fmt.Sprintf("#%d", e.Number)).Layout),
					kit.Hspace(theme.Pad),
					layout.Rigid(u.Label(theme.FontUI, theme.TextSize, theme.Text, e.Title).Layout),
				}
				if e.Number == d.PR.Number {
					children = append(children, kit.Hspace(theme.Pad), layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "this one").Layout))
				}
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx, children...)
			})
		})))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
}

func stackMerging(d forge.Detail) []forge.StackEntry {
	if d.Stack == nil {
		return nil
	}
	pos := 0
	for _, e := range d.Stack.Entries {
		if e.Number == d.PR.Number {
			pos = e.Position
		}
	}
	var out []forge.StackEntry
	for _, e := range d.Stack.Entries {
		if e.Position <= pos && (e.State == "OPEN" || e.Number == d.PR.Number) {
			out = append(out, e)
		}
	}
	return out
}

func shortOf(d forge.Detail, oid string) string {
	for _, c := range d.Commits {
		if c.OID == oid && c.Short != "" {
			return c.Short
		}
	}
	if len(oid) > 7 {
		return oid[:7]
	}
	return oid
}

type whatParts struct{ lead, strong, mid, sha, tail string }

func (p whatParts) String() string { return p.lead + p.strong + p.mid + p.sha + p.tail }

func mergeWhat(d forge.Detail, k stepKind, head, email string) whatParts {
	base, at, n := d.PR.BaseRef, shortOf(d, head), len(d.Commits)
	for i, c := range d.Commits {
		if c.OID == head {
			n = i + 1
		}
	}
	if k.auto {
		verb := "merges it"
		switch k.method {
		case "SQUASH":
			verb = "squashes and merges it"
		case "REBASE":
			verb = "rebases and merges it"
		}
		text := ", with this text,"
		if k.method == "REBASE" {
			text = ""
		}
		return whatParts{tail: fmt.Sprintf("%s %s by itself%s once the required reviews and checks are in. Nobody is asked again.", kit.CmpOr(k.site, "GitHub"), verb, text)}
	}
	if k.stacked {
		each := "with a merge commit"
		switch k.method {
		case "SQUASH":
			each = "squashed"
		case "REBASE":
			each = "rebased"
		}
		return whatParts{tail: fmt.Sprintf("The %d merge together, atomically, each %s.", len(stackMerging(d)), each)}
	}
	by := ""
	if email != "" {
		by = " · by " + email
	}
	commits := kit.Plural(n, "commit", "commits")
	switch k.method {
	case "SQUASH":
		if n <= 1 {
			return whatParts{lead: "The commit ", sha: at, tail: " becomes one commit on " + base + by}
		}
		return whatParts{strong: commits, mid: " up to ", sha: at, tail: " become one commit on " + base + by}
	case "REBASE":
		if n <= 1 {
			return whatParts{lead: "The commit ", sha: at, tail: " goes onto " + base + " with its own message. No merge commit."}
		}
		return whatParts{lead: "The ", strong: commits, mid: " up to ", sha: at, tail: " go onto " + base + " one by one, each with its own message. No merge commit."}
	}
	if n <= 1 {
		return whatParts{lead: "A merge commit on " + base + " joins the commit ", sha: at, tail: by}
	}
	return whatParts{lead: "A merge commit on " + base + " joins the ", strong: commits, mid: " up to ", sha: at, tail: by}
}

func mergeTextSource(info forge.RepoInfo, method string) string {
	return mergeTextSourceOn("", info, method)
}

func mergeTextSourceOn(site string, info forge.RepoInfo, method string) string {
	if site != "" && site != forge.GitHubWords.Site {
		return site + "'s text for this project"
	}
	title, message := info.SquashTitle, info.SquashMessage
	if method == "MERGE" {
		title, message = info.MergeTitle, info.MergeMessage
	}
	var t, m string
	switch title {
	case "PR_TITLE":
		t = "the pull request's title"
	case "COMMIT_OR_PR_TITLE":
		t = "the commit's title, or the pull request's for several"
	case "MERGE_MESSAGE":
		t = "\"Merge pull request #N from …\""
	}
	switch message {
	case "PR_BODY":
		m = "its description"
	case "COMMIT_MESSAGES":
		m = "the commits' messages"
	case "PR_TITLE":
		m = "the pull request's title"
	case "BLANK":
		m = "no message"
	}
	if t == "" || m == "" {
		return "GitHub's text for this repository"
	}
	return "GitHub's text for this repository: " + t + " and " + m
}

func movedText(d forge.Detail, from string, refused bool) string {
	branch, idx := d.PR.HeadRef, -1
	for i, c := range d.Commits {
		if c.OID == from {
			idx = i
		}
	}
	var s string
	switch {
	case idx < 0:
		s = fmt.Sprintf("%s was rewritten since this step opened; it is now at %s.", branch, shortOf(d, d.PR.HeadOID))
	case idx == len(d.Commits)-1:
		s = fmt.Sprintf("%s moved since this step opened; it is now at %s.", branch, shortOf(d, d.PR.HeadOID))
	default:
		news := d.Commits[idx+1:]
		last := news[len(news)-1]
		s = fmt.Sprintf("%s moved since this step opened: %d new commits, the last %s %s.", branch, len(news), last.Short, last.Headline)
		if len(news) == 1 {
			s = fmt.Sprintf("%s moved since this step opened: 1 new commit, %s %s.", branch, last.Short, last.Headline)
		}
	}
	if refused {
		s = "Not merged: " + s
	}
	return s
}

func agentsStillWorking(u *ShipView, wt core.Worktree, gtx layout.Context) string {
	var names []string
	var since string
	for _, ag := range u.State().Agents {
		if ag.WorktreeID != wt.ID || ag.Status != core.Working {
			continue
		}
		names = append(names, ag.Name)
		if since == "" && !ag.TurnAt.IsZero() {
			since = uiview.ShortDuration(gtx.Now.Sub(ag.TurnAt))
		}
	}
	if len(names) == 0 {
		return ""
	}
	who, verb := names[0], "is"
	if len(names) > 1 {
		who, verb = strings.Join(names, " and "), "are"
	}
	s := fmt.Sprintf("%s %s still working in %s", who, verb, wt.DisplayName())
	if since != "" {
		s += " (" + since + ")"
	}
	return s + ". What it pushes after the merge needs another pull request."
}
