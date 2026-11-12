package ui

import (
	"fmt"
	"image"
	"slices"
	"strconv"
	"strings"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/github"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type prSendPost struct {
	author, where, body string
	at                  time.Time
	thread, url         string
}

type prSendFacts struct {
	number            int
	checks            []github.Check
	unnamed           bool
	unread            string
	news              string
	threads, comments []prSendPost
	total             int
	passedNames       []string
	base              string
	auto, bypass      bool
}

func (f prSendFacts) blocks() bool {
	return f.unnamed || slices.ContainsFunc(f.checks, func(c github.Check) bool { return c.Required })
}

func prSendText(f prSendFacts) string {
	var lines []string
	pr := fmt.Sprintf("PR #%d: ", f.number)
	for _, c := range f.checks {
		line := pr + "check " + c.Name + " failed"
		if c.Why != "" {
			line += ": " + c.Why
		}
		lines = append(lines, line)
		if c.URL != "" {
			lines = append(lines, c.URL)
		}
		if logs := checkLogs(c); logs != "" {
			lines = append(lines, logs)
		}
	}
	if f.unnamed {
		if f.unread != "" {
			lines = append(lines, pr+"checks failed; which block the merge is unknown ("+f.unread+")")
		} else {
			lines = append(lines, pr+"checks failed")
		}
	}
	posts := len(f.threads) + len(f.comments)
	if f.news != "" && (len(lines) == 0 || posts == 0) {
		lines = append(lines, pr+f.news)
	}
	for _, p := range f.threads {
		lines = append(lines, p.author+" on "+p.where+": "+strconv.Quote(strings.TrimSpace(p.body)))
	}
	for _, p := range f.comments {
		lines = append(lines, p.author+" on the conversation: "+strconv.Quote(strings.TrimSpace(p.body)))
	}
	return strings.Join(lines, "\n")
}

func checkLogs(c github.Check) string {
	switch {
	case c.App == "github-actions" && c.RunID > 0:
		job := ""
		if c.JobID > 0 {
			job = fmt.Sprintf(", job %d", c.JobID)
		}
		return fmt.Sprintf("Its logs: GitHub Actions run %d%s; read them with the github tools' get_job_logs.", c.RunID, job)
	case c.App != "" && c.App != "github-actions" && c.URL != "":
		return "Its logs: on " + c.App + ", at the link above; not on GitHub."
	case c.App != "" && c.App != "github-actions":
		return "Its logs: on " + c.App + "; not on GitHub."
	}
	return ""
}

type prSendFrom struct {
	number int
	title  string
	failed []string
	unread string
	news   string
	one    bool
	text   string
}

func prSendFromNeed(n core.PRNeed) prSendFrom {
	return prSendFrom{number: n.Number, title: n.Title, failed: n.Failed, unread: n.ChecksUnread, news: n.News}
}

func (u *UI) prFactsOf(wt core.ID, from prSendFrom) prSendFacts {
	f := prSendFacts{number: from.number, unread: from.unread, news: from.news}
	var d github.Detail
	read := false
	if u.pulls != nil {
		d, read = u.pulls.PRDetail(wt, from.number)
		read = read && d.PR.Number == from.number
	}
	var latest []github.Check
	if read {
		latest = github.Latest(d.Checks)
		f.base, f.auto, f.bypass, f.total = d.PR.BaseRef, d.AutoMerge != nil, d.CanMergeAsAdmin, len(latest)
		for _, c := range latest {
			if github.CheckOutcome(c) == "SUCCESS" {
				f.passedNames = append(f.passedNames, c.Name)
			}
		}
	}
	for _, name := range from.failed {
		if name == "" {
			f.unnamed = true
			continue
		}
		c := github.Check{Name: name, Conclusion: "FAILURE"}
		for _, l := range latest {
			if l.Name == name && github.CheckOutcome(l) == "FAILURE" {
				c = l
				break
			}
		}
		f.checks = append(f.checks, c)
	}
	since := u.newsFrom(u.state.PRKeyOf(wt, from.number))
	if !read || from.news == "" || since.IsZero() {
		return f
	}
	for _, th := range d.Threads {
		if th.Resolved {
			continue
		}
		for i := len(th.Comments) - 1; i >= 0; i-- {
			c := th.Comments[i]
			if c.Author == d.Viewer || c.Pending || c.Created.Before(since) {
				continue
			}
			where := th.Path
			if th.Line > 0 {
				where += ":" + strconv.Itoa(th.Line)
			}
			f.threads = append(f.threads, prSendPost{author: c.Author, where: where, body: c.Body, at: c.Created, thread: th.ID, url: c.URL})
			break
		}
	}
	for _, e := range d.Events {
		if e.Kind == "IssueComment" && e.Actor != d.Viewer && !e.At.Before(since) {
			f.comments = append(f.comments, prSendPost{author: e.Actor, body: e.Body, at: e.At})
		}
	}
	return f
}

type prSend struct {
	ed                          widget.Editor
	open, focus                 bool
	from                        prSendFrom
	agent                       core.ID
	start                       bool
	facts                       prSendFacts
	key                         prSendKey
	filled                      string
	made                        bool
	send, cancel, merge, change widget.Clickable
	links                       map[string]*widget.Clickable
}

type prSendKey struct {
	number int
	news   string
	failed []string
	read   time.Time
}

func (k prSendKey) same(o prSendKey) bool {
	return k.number == o.number && k.news == o.news && k.read.Equal(o.read) && slices.Equal(k.failed, o.failed)
}

func (ps *prSend) link(id string) *widget.Clickable {
	if ps.links == nil {
		ps.links = map[string]*widget.Clickable{}
	}
	c, ok := ps.links[id]
	if !ok {
		c = &widget.Clickable{}
		ps.links[id] = c
	}
	return c
}

func (u *UI) prSendOf(wt core.ID) *prSend {
	if u.prSends == nil {
		u.prSends = map[core.ID]*prSend{}
	}
	ps, ok := u.prSends[wt]
	if !ok {
		ps = &prSend{}
		u.prSends[wt] = ps
	}
	return ps
}

func (u *UI) prSendFor(wt, agent core.ID, from prSendFrom) *prSend {
	ps := u.prSendOf(wt)
	if ps.from.number != from.number || ps.from.one != from.one || ps.from.news != from.news || ps.from.text != from.text || !slices.Equal(ps.from.failed, from.failed) {
		from.failed = slices.Clone(from.failed)
		ps.from, ps.made = from, false
	}
	ps.agent, ps.start = agent, agent == ""
	return ps
}

func (u *UI) openPRSend(wt, agent core.ID, from prSendFrom) {
	ps := u.prSendFor(wt, agent, from)
	ps.open, ps.focus = true, true
}

func (u *UI) prSendFill(wt core.ID, ps *prSend) {
	k := prSendKey{number: ps.from.number, news: ps.from.news, failed: ps.from.failed}
	if u.pulls != nil {
		k.read = u.pulls.PRDetailRead(wt, ps.from.number).At
	}
	if ps.made && k.same(ps.key) {
		return
	}
	ps.facts = u.prFactsOf(wt, ps.from)
	text := prSendText(ps.facts)
	if ps.from.text != "" {
		ps.facts, text = prSendFacts{}, ps.from.text
	}
	if ps.ed.Text() == ps.filled {
		ps.ed.SetText(text)
		ps.ed.SetCaret(ps.ed.Len(), ps.ed.Len())
	}
	ps.filled, ps.key, ps.made = text, k, true
}

func (u *UI) prSendGo(wt core.ID, ps *prSend) bool {
	text := strings.TrimSpace(ps.ed.Text())
	if text == "" {
		return false
	}
	if ps.start {
		u.sink.Push(core.NewTab{WorktreeID: wt, Kind: core.PaneAgent, Prompt: text})
	} else {
		if _, ok := u.state.Agent(ps.agent); !ok {
			return false
		}
		u.sink.Push(core.QueuePrompt{AgentID: ps.agent, Text: text, At: u.now})
	}
	if !ps.from.one {
		u.sink.Push(core.HandlePR{WorktreeID: wt, Sent: true})
	}
	ps.open, ps.made = false, false
	ps.ed.SetText("")
	ps.filled = ""
	return true
}

func (u *UI) mergeAnyway(wt core.ID, number int) {
	u.sink.Push(core.OpenPR{WorktreeID: wt, Number: number, As: core.TabBranch})
	var d github.Detail
	if u.pulls != nil {
		d, _ = u.pulls.PRDetail(wt, number)
	}
	st := u.prTab.stepOf(u.state.PRKeyOf(wt, number))
	st.start(false, d)
	st.anyway = true
	u.prTab.scrollChecks = true
}

func (u *UI) prSendWho(ps *prSend) string {
	if ag, ok := u.state.Agent(ps.agent); ok && !ps.start {
		return ag.Name
	}
	return "claude"
}

func (u *UI) prSendSendLabel(ps *prSend) string {
	if ps.start {
		return "Start " + u.prSendWho(ps)
	}
	return "Send"
}

func (u *UI) prSendKeys(gtx layout.Context, wt core.ID, ps *prSend, folds bool) {
	filters := []event.Filter{key.Filter{Focus: &ps.ed, Name: key.NameReturn, Required: key.ModShortcut}}
	if folds {
		filters = append(filters, key.Filter{Focus: &ps.ed, Name: key.NameEscape})
	}
	for {
		ev, ok := gtx.Event(filters...)
		if !ok {
			break
		}
		e, ok := ev.(key.Event)
		if !ok || e.State != key.Press {
			continue
		}
		if e.Name == key.NameEscape {
			if folds {
				ps.open = false
				u.refocus = true
			}
			continue
		}
		u.prSendGo(wt, ps)
	}
}

func (u *UI) prSendBody(gtx layout.Context, wt core.Worktree, ps *prSend, foot bool) layout.Dimensions {
	u.prSendFill(wt.ID, ps)
	u.prSendKeys(gtx, wt.ID, ps, foot)
	f := ps.facts
	if ps.send.Clicked(gtx) {
		u.prSendGo(wt.ID, ps)
	}
	if ps.cancel.Clicked(gtx) {
		ps.open = false
		u.refocus = true
	}
	if ps.merge.Clicked(gtx) {
		u.mergeAnyway(wt.ID, f.number)
	}
	if ps.change.Clicked(gtx) {
		u.openSpaceSettingsOn(u.spaceOfWorktree(wt.ID), spaceTabSandbox)
	}
	if foot && !ps.open {
		return layout.Dimensions{}
	}
	if ps.focus {
		ps.focus = false
		gtx.Execute(key.FocusCmd{Tag: &ps.ed})
	}
	who := u.prSendWho(ps)
	var rows []layout.FlexChild
	add := func(top unit.Dp, w layout.Widget) {
		if len(rows) > 0 {
			rows = append(rows, vspace(theme.PadSmall+top))
		}
		rows = append(rows, layout.Rigid(w))
	}
	dim := func(id, s string) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			l := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, s)
			l.MaxLines = 2
			return u.area(id, l.Layout)(gtx)
		}
	}
	if n := len(f.checks); n > 0 || f.unnamed {
		head := "Failed"
		if f.total > 0 {
			head += fmt.Sprintf(" · %d of %d checks", max(n, 1), f.total)
		}
		if len(f.passedNames) > 0 {
			head += " · " + andList(f.passedNames, 3) + " passed"
		}
		add(0, dim("pr-send:checks-head", head))
		for i := range f.checks {
			c := f.checks[i]
			add(0, func(gtx layout.Context) layout.Dimensions { return u.prSendCheck(gtx, ps, c) })
		}
		if f.unnamed {
			words := "checks failed; which block the merge is unknown"
			if f.unread != "" {
				words += " (" + f.unread + ")"
			}
			add(0, dim("pr-send:unread", upperFirst(words)))
		}
	}
	if posts := len(f.threads) + len(f.comments); posts > 0 {
		var parts []string
		if n := len(f.threads); n > 0 {
			parts = append(parts, plural(n, "thread", "threads"))
		}
		if n := len(f.comments); n > 0 {
			parts = append(parts, plural(n, "comment", "comments"))
		}
		add(4, dim("pr-send:news-head", "New on #"+strconv.Itoa(f.number)+" · "+strings.Join(parts, ", ")))
		for i := range f.threads {
			p := f.threads[i]
			add(0, func(gtx layout.Context) layout.Dimensions { return u.prSendPostRow(gtx, wt, ps, f.number, p) })
		}
		for i := range f.comments {
			p := f.comments[i]
			add(0, func(gtx layout.Context) layout.Dimensions { return u.prSendPostRow(gtx, wt, ps, f.number, p) })
		}
	} else if f.news != "" {
		add(4, dim("pr-send:news-head", "New on #"+strconv.Itoa(f.number)+" · "+f.news))
	}
	goes := "Goes to " + who + "'s terminal as written here, when its turn allows"
	if ps.start {
		goes = "Goes to a new " + who + " in " + wt.Branch + " as its first message"
	}
	add(4, dim("pr-send:goes", goes))
	add(0, func(gtx layout.Context) layout.Dimensions { return u.prSendField(gtx, ps) })
	if ps.start {
		add(0, func(gtx layout.Context) layout.Dimensions { return u.prSendRunsIn(gtx, wt, ps) })
	}
	if foot {
		add(4, func(gtx layout.Context) layout.Dimensions { return u.prSendFoot(gtx, ps, f) })
	}
	return u.area("pr-send:"+string(wt.ID), func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
	})(gtx)
}

func andList(names []string, n int) string {
	if len(names) > n {
		return plural(len(names), "check", "checks")
	}
	if len(names) == 1 {
		return names[0]
	}
	return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
}

func (u *UI) prSendCheck(gtx layout.Context, ps *prSend, c github.Check) layout.Dimensions {
	id := "pr-send:check:" + c.Name
	details := ps.link("details:" + c.Name)
	if details.Clicked(gtx) && c.URL != "" && u.pulls != nil {
		u.pulls.OpenURL(c.URL)
	}
	ran := cmpOr(c.Workflow, c.App)
	if took := strings.TrimPrefix(checkTime(gtx.Now, c), "failed · "); took != "" {
		ran = strings.TrimPrefix(ran+" · "+took, " · ")
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return smallIconColour(gtx, u.icons.checkFail, theme.IconInline, theme.Danger)
		}),
		hspace(theme.PadSmall),
		layout.Rigid(u.area(id, u.label(theme.FontUIMedium, theme.TextSizeNote, theme.Text, c.Name).Layout)),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if ran == "" {
				return layout.Dimensions{}
			}
			return layout.Inset{Left: theme.PadSmall}.Layout(gtx, u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, ran).Layout)
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			if c.Why == "" {
				return layout.Dimensions{Size: image.Pt(gtx.Constraints.Min.X, 0)}
			}
			return layout.Inset{Left: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				l := u.label(theme.FontMono, theme.TextSizeSmall, theme.Text, c.Why)
				l.MaxLines = 1
				return u.area(id+":why", l.Layout)(gtx)
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if c.URL == "" {
				return layout.Dimensions{}
			}
			return layout.Inset{Left: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.linkSized(gtx, details, id+":details", "Details ↗", theme.TextSizeSmall)
			})
		}),
	)
}

func (u *UI) prSendPostRow(gtx layout.Context, wt core.Worktree, ps *prSend, number int, p prSendPost) layout.Dimensions {
	id := "pr-send:post:" + cmpOr(p.thread, p.author+":"+p.at.Format(time.RFC3339))
	open := ps.link("open:" + id)
	if open.Clicked(gtx) {
		switch {
		case p.thread != "":
			u.openThread(wt.ID, number, p.thread)
		case p.url != "" && u.pulls != nil:
			u.pulls.OpenURL(p.url)
		}
	}
	where := "the conversation"
	if p.where != "" {
		where = p.where
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
				layout.Rigid(u.label(theme.FontUIMedium, theme.TextSizeNote, theme.Text, p.author).Layout),
				layout.Rigid(u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, " on ").Layout),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					text := where
					if s := ago(gtx.Now, p.at); s != "" && !p.at.IsZero() {
						text += " · " + s
					}
					l := u.label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, text)
					l.MaxLines = 1
					return u.area(id, l.Layout)(gtx)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					switch {
					case p.thread != "":
						return u.linkSized(gtx, open, id+":open", "Open Thread", theme.TextSizeSmall)
					case p.url != "":
						return u.linkSized(gtx, open, id+":open", "Open ↗", theme.TextSizeSmall)
					}
					return layout.Dimensions{}
				}),
			)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				m := op.Record(gtx.Ops)
				dims := layout.Inset{Left: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					l := u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, strings.TrimSpace(p.body))
					l.MaxLines = 3
					return u.area(id+":quote", l.Layout)(gtx)
				})
				call := m.Stop()
				fillRect(gtx, image.Pt(gtx.Dp(2), dims.Size.Y), theme.BorderLight)
				call.Add(gtx.Ops)
				return dims
			})
		}),
	)
}

func (u *UI) prSendField(gtx layout.Context, ps *prSend) layout.Dimensions {
	u.textField(&ps.ed, areaPane)
	border := theme.BorderLight
	if gtx.Source.Focused(&ps.ed) {
		border = theme.Accent
	}
	gtx.Constraints.Max.Y = min(gtx.Constraints.Max.Y, gtx.Dp(160))
	return u.boxPadded(gtx, border, theme.Bg, theme.PadSmall+2, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		gtx.Constraints.Min.Y = gtx.Dp(56)
		es := material.Editor(u.th.Theme, &ps.ed, "")
		es.Font, es.TextSize, es.Color, es.SelectionColor = theme.FontUI, theme.TextSizeNote, theme.Text, theme.TextSelection
		return u.area("pr-send:text", es.Layout)(gtx)
	})
}

func (u *UI) prSendRunsIn(gtx layout.Context, wt core.Worktree, ps *prSend) layout.Dimensions {
	sp := u.spaceOfWorktree(wt.ID)
	words, amber := runsInWords(sp.Sandbox, agent.SkipsPermissions(u.spaceConfigOf(sp, u.now).Agent.Command))
	ink := theme.Text
	if amber {
		ink = sbAmber()
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
		layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Runs in ").Layout),
		layout.Rigid(u.area("pr-send:runs-in", u.label(theme.FontUI, theme.TextSizeSmall, ink, words).Layout)),
		hspace(theme.PadSmall),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.linkSized(gtx, &ps.change, "pr-send:runs-in:change", "Change…", theme.TextSizeSmall)
		}),
	)
}

func (u *UI) prSendFoot(gtx layout.Context, ps *prSend, f prSendFacts) layout.Dimensions {
	children := []layout.FlexChild{}
	if f.bypass && f.blocks() {
		children = append(children,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.button(gtx, &ps.merge, "pr-send:merge-anyway", "Merge Anyway…", false)
			}),
			hspace(theme.PadSmall),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				l := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "you can bypass "+cmpOr(f.base, "the base")+"'s rules")
				l.MaxLines = 1
				return u.area("pr-send:bypass", l.Layout)(gtx)
			}))
	} else {
		children = append(children, layout.Flexed(1, layout.Spacer{}.Layout))
	}
	children = append(children,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.button(gtx, &ps.cancel, "pr-send:cancel", "Cancel", false)
		}),
		hspace(theme.PadSmall),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.chordButton(gtx, &ps.send, "pr-send:send", u.prSendSendLabel(ps), u.hint(keymap.ShipApprove), true)
		}),
	)
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
}

func (u *UI) openThread(wt core.ID, number int, thread string) {
	as := core.TabPR
	if u.pulls != nil {
		if pr, ok := u.pulls.PRForBranch(wt); ok && pr.Number == number {
			as = core.TabBranch
		}
	}
	if f, ok := u.freshnessOf(wt); ok && f.PR != nil && f.PR.Number == number {
		as = core.TabPR
	}
	u.sink.Push(core.OpenPR{WorktreeID: wt, Number: number, As: as, At: core.ID(thread)})
	u.prTab.scrollTo = core.ID(thread)
}
