package ui

import (
	"cmp"
	"fmt"
	"image"
	"image/color"
	"strings"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type composerState struct {
	open              bool
	ctx               core.ThreadContext
	path              string
	hunkID            string
	start             int
	end               int
	side              core.ThreadSide
	quote             []string
	before, after     []string
	anchor            int
	pane              core.ID
	seg               string
	editor            widget.Editor
	focused           bool
	card              core.ID
	agent             core.ID
	cardOnly, editing bool
	sendBack          bool
	suggestion        widget.Editor
	suggesting        bool
	suggest           widget.Clickable
	kept              string

	cancel, batch, send, sendArrow widget.Clickable
	github, addToReview, gotIt     widget.Clickable
	sendMenu                       menu
	run                            actionRun
	runPending                     bool
	preview                        writePreview
}

type reviewTarget struct {
	agent    core.ID
	newAgent bool
}

type reviewState struct {
	composer    composerState
	sendBackTag int
	picked      map[core.ID]reviewTarget
	now         bool
	threads     map[core.ID]*threadWidgets
	batch       batchWidgets
	discarded   map[int]discardedDraft
	discardSeq  int
	kept        githubDrafts
	moving      noteMoving
	restored    map[string]bool
}

type discardedDraft struct {
	wt            core.ID
	ctx           core.ThreadContext
	path, hunkID  string
	start, end    int
	side          core.ThreadSide
	quote         []string
	before, after []string
	anchor        int
	pane          core.ID
	seg           string
	card, agent   core.ID
	text          string
	suggestion    string
}

const (
	draftRestoreFor = 10 * time.Second
	keptDrafts      = 8
)

type threadFold struct {
	collapsed bool
	known     bool
	resolved  bool
}

func (f *threadFold) folded(resolved bool) bool {
	if !f.known || f.resolved != resolved {
		f.collapsed, f.known, f.resolved = resolved, true, resolved
	}
	return f.collapsed
}

func (f *threadFold) toggle() bool {
	f.collapsed = !f.collapsed
	return f.collapsed
}

type threadWidgets struct {
	fold, del, edit, open, beside, sendNow, resolve, sendArrow, sendBatch widget.Clickable
	sendTo                                                                widget.Clickable
	move                                                                  widget.Clickable
	save, cancelEdit                                                      widget.Clickable
	sendMenu                                                              menu
	editor                                                                widget.Editor
	editing                                                               bool
	folds                                                                 threadFold
	seen                                                                  int
}

func (r *reviewState) widgets(id core.ID, frame int) *threadWidgets {
	if r.threads == nil {
		r.threads = map[core.ID]*threadWidgets{}
	}
	w, ok := r.threads[id]
	if !ok {
		w = &threadWidgets{}
		r.threads[id] = w
	}
	w.seen = frame
	return w
}

func (v *diffPane) openComposer(u *UI, wt core.Worktree, path, hunkID string, start, end int, side core.ThreadSide, quote []string, anchor int) {
	c, ok := u.placeComposer(composerState{ctx: v.threadContext(u, wt), path: path, hunkID: hunkID, start: start, end: end, side: side, quote: quote, anchor: anchor, seg: v.seg})
	if !ok {
		return
	}
	c.before, c.after = linesAround(v.sideLine(side), start, end)
}

func (u *UI) placeComposer(next composerState) (*composerState, bool) {
	c := &u.review.composer
	if c.open && c.run.running() {
		return c, false
	}
	if u.review.moving.thread != "" {
		u.repointNote(next)
		return c, false
	}
	text := ""
	if c.open {
		text = c.editor.Text()
	}
	*c = next
	c.open = true
	c.editor.Submit = false
	if strings.TrimSpace(text) != "" {
		setEditorText(&c.editor, text)
	}
	return c, true
}

func (u *UI) discardComposer(wt core.Worktree) {
	c := &u.review.composer
	u.forgetNote(wt.ID)
	if text := c.editor.Text(); c.open && (strings.TrimSpace(text) != "" || c.suggesting && strings.TrimSpace(c.suggestion.Text()) != "") {
		r := &u.review
		if r.discarded == nil {
			r.discarded = map[int]discardedDraft{}
		}
		r.discardSeq++
		delete(r.discarded, r.discardSeq-keptDrafts)
		d := discardedDraft{
			wt: wt.ID, ctx: c.ctx, path: c.path, hunkID: c.hunkID, start: c.start, end: c.end, side: c.side,
			quote: c.quote, before: c.before, after: c.after, anchor: c.anchor, pane: c.pane, seg: c.seg, text: text,
			card: c.card, agent: c.agent,
		}
		if c.suggesting {
			d.suggestion = c.suggestion.Text()
		}
		r.discarded[r.discardSeq] = d
		u.offerDraft(r.discardSeq, cmp.Or(strings.TrimSpace(text), d.suggestion))
	}
	u.closeComposer()
}

func (u *UI) offerDraft(n int, text string) {
	first, _, _ := strings.Cut(strings.TrimSpace(text), "\n")
	u.sink.Push(core.AddNotice{Notice: core.Notice{
		Title: "Draft discarded", Body: "“" + truncateRunes(first, 60) + "”", Info: true,
		Until:   u.now.Add(draftRestoreFor),
		Actions: []core.NoticeAction{{Label: "Restore", Cmd: core.RestoreDraft{Draft: n}}},
	}})
}

func (u *UI) restoreDraft(n int) {
	d, ok := u.review.discarded[n]
	if !ok {
		return
	}
	wt, found := u.worktreeByID(d.wt)
	if !found {
		return
	}
	if c := &u.review.composer; c.open && c.run.running() {
		u.offerDraft(n, d.text)
		return
	}
	delete(u.review.discarded, n)
	u.discardComposer(wt)
	c, ok := u.placeComposer(composerState{ctx: d.ctx, path: d.path, hunkID: d.hunkID, start: d.start, end: d.end, side: d.side, quote: d.quote, anchor: d.anchor, pane: d.pane, seg: d.seg, card: d.card, agent: d.agent})
	if !ok {
		return
	}
	c.before, c.after = d.before, d.after
	setEditorText(&c.editor, d.text)
	if d.suggestion != "" {
		c.suggesting = true
		setEditorText(&c.suggestion, d.suggestion)
	}
	tab, _ := u.state.ActiveTab()
	switch {
	case d.pane != "":
		if len(tab.Panes) == 0 || tab.Active().ID != d.pane {
			u.sink.Push(core.OpenFile{WorktreeID: wt.ID, Path: d.path, Line: d.start})
		}
	case tab.Kind() == core.PaneDiff && u.diff.path == d.path && u.diff.contextKey().Same(d.ctx):
	case d.ctx.Kind == core.ContextPR:
		u.sink.Push(core.SelectPRFile{WorktreeID: wt.ID, Path: d.path, Open: true})
	case d.ctx.Kind == core.ContextBranch:
		u.sink.Push(core.SelectBranchFile{WorktreeID: wt.ID, Path: d.path, Open: true})
	case d.ctx.Kind == core.ContextChanges:
		u.sink.Push(core.SelectChange{WorktreeID: wt.ID, Path: d.path, Open: true})
	}
}

func (u *UI) targetFor(wt core.Worktree, path string) reviewTarget {
	if t, ok := u.review.picked[wt.ID]; ok {
		if t.newAgent {
			return t
		}
		if ag, ok := u.state.Agent(t.agent); ok && ag.WorktreeID == wt.ID {
			return t
		}
	}
	if path != "" {
		if ag, ok := u.state.LastEditor(wt.ID, path); ok {
			return reviewTarget{agent: ag.ID}
		}
	}
	if ags := u.newestAgents(wt.ID); len(ags) > 0 {
		return reviewTarget{agent: ags[0].ID}
	}
	return reviewTarget{newAgent: true}
}

func (u *UI) pickTarget(wt core.ID, t reviewTarget) {
	if u.review.picked == nil {
		u.review.picked = map[core.ID]reviewTarget{}
	}
	u.review.picked[wt] = t
}

func (u *UI) defaultAgent(wt core.Worktree, path string) (core.ID, bool) {
	t := u.targetFor(wt, path)
	return t.agent, t.newAgent
}

func (u *UI) sendMode() core.SendMode {
	if u.review.now {
		return core.SendNow
	}
	return core.SendWhenDone
}

func (u *UI) closeComposer() { u.review.composer = composerState{} }

func (u *UI) activityText(ag core.Agent, now time.Time) string {
	if scan, ok := u.state.AgentScan(ag); ok && ag.Status == core.Working {
		return scan
	}
	switch {
	case ag.Status == core.Blocked:
		return "Permission prompt · will wait"
	case ag.Prompting:
		return ag.Activity + " · will wait"
	case ag.Status == core.Working && !ag.API.None():
		return ag.API.Words(now)
	case ag.Status == core.Working && ag.Activity != "":
		return fmt.Sprintf("%s · %s", ag.Activity, since(now, ag.ActivityAt))
	case ag.Status == core.Working:
		return "Thinking"
	case ag.Status == core.Done:
		return "done"
	case ag.Status == core.Interrupted:
		return "interrupted by the restart"
	}
	if !ag.ActivityAt.IsZero() {
		return "idle " + since(now, ag.ActivityAt)
	}
	return "idle"
}

func since(now, t time.Time) string {
	if t.IsZero() {
		return ""
	}
	d := now.Sub(t)
	switch {
	case d < 5*time.Second:
		return "just now"
	case d < time.Minute:
		return fmt.Sprintf("%d s", int(d.Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("%d min", int(d.Minutes()))
	}
	return fmt.Sprintf("%d h", int(d.Hours()))
}

func ago(now, t time.Time) string {
	s := since(now, t)
	if s == "just now" || s == "" {
		return s
	}
	return s + " ago"
}

func (u *UI) agentLabel(ag core.Agent) string {
	if tab, ok := u.tabOf(&ag); ok && tab.Title != "" && !isNumber(tab.Title) {
		return tab.Title
	}
	return ag.Name
}

func (u *UI) targetLabel(t reviewTarget, n int) string {
	if t.newAgent {
		return "New Agent"
	}
	if ag, ok := u.state.Agent(t.agent); ok {
		return truncate(u.agentLabel(ag), n)
	}
	return "Agent"
}

func (u *UI) sendLabel(t reviewTarget) string {
	who := "Send to " + u.targetLabel(t, 22)
	ag, ok := u.state.Agent(t.agent)
	if t.newAgent || !ok {
		return who
	}
	switch {
	case !ag.Ready:
		return who + " · once it has started"
	case ag.Held():
		return who + " · after its prompt"
	case ag.Status == core.Working && u.review.now:
		return who + " · now"
	case ag.Status == core.Working:
		return who + " · when its turn ends"
	}
	return who
}

func (u *UI) targetLead(t reviewTarget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		if t.newAgent {
			return smallIconColour(gtx, u.icons.add, theme.IconInline, theme.Accent)
		}
		ag, _ := u.state.Agent(t.agent)
		return u.dotSized(gtx, u.state.AgentStatus(&ag), false, theme.DotSmall)
	}
}

func (u *UI) chooseTarget(wt core.Worktree) func(id core.ID, newAgent bool) {
	return func(id core.ID, newAgent bool) { u.pickTarget(wt.ID, reviewTarget{agent: id, newAgent: newAgent}) }
}

func (u *UI) agentItems(gtx layout.Context, wt core.Worktree, current reviewTarget, pick func(id core.ID, newAgent bool)) []menuItem {
	var items []menuItem
	for _, ag := range u.newestAgents(wt.ID) {
		items = append(items, u.agentItem(gtx, ag, current, pick))
	}
	items = append(items, menuItem{id: "agent-new", label: checkMark(current.newAgent) + u.sendToNewAgentLabel(wt), action: func() { pick("", true) }})
	return items
}

func (u *UI) newestAgents(wt core.ID) []core.Agent {
	var ags []core.Agent
	for i := len(u.state.Agents) - 1; i >= 0; i-- {
		if ag := u.state.Agents[i]; ag.WorktreeID == wt {
			ags = append(ags, ag)
		}
	}
	return ags
}

func (u *UI) agentItem(gtx layout.Context, ag core.Agent, current reviewTarget, pick func(id core.ID, newAgent bool)) menuItem {
	id := ag.ID
	return menuItem{id: "agent-" + string(ag.ID), label: checkMark(!current.newAgent && current.agent == id) + dotGlyph(u.state.AgentStatus(&ag)) + " " + truncate(u.agentLabel(ag), 28), hint: u.activityText(ag, gtx.Now), action: func() { pick(id, false) }}
}

func (u *UI) sendNowItems(gtx layout.Context, wt core.Worktree, current reviewTarget, pick func(id core.ID, newAgent bool)) []menuItem {
	items := []menuItem{{id: "send-to-head", label: "Send to · agents in " + wt.DisplayName(), disabled: true}}
	items = append(items, u.agentItems(gtx, wt, current, pick)...)
	return append(items,
		separator(),
		menuItem{id: "when-head", label: "When", disabled: true},
		menuItem{id: "send-when-done", label: checkMark(!u.review.now) + "When its turn ends", hint: "default while it works", action: func() { u.review.now = false }},
		menuItem{id: "send-now", label: checkMark(u.review.now) + "Now", hint: "the agent queues it", action: func() { u.review.now = true }},
	)
}

func checkMark(on bool) string {
	if on {
		return "✓ "
	}
	return "   "
}

func dotGlyph(s core.Status) string {
	switch s {
	case core.Blocked, core.Working, core.Done, core.Interrupted:
		return "●"
	}
	return "○"
}

func (u *UI) layoutComposer(gtx layout.Context, wt core.Worktree) layout.Dimensions {
	c := &u.review.composer
	if !c.focused {
		c.focused = true
		gtx.Execute(key.FocusCmd{Tag: &c.editor})
	}
	pr := c.ctx.Kind == core.ContextPR
	var target reviewTarget
	toCard := c.cardOnly
	cardOnly, _ := u.state.Card(c.card)
	if !c.cardOnly {
		target, toCard = u.noteFor(wt, c)
	}
	for {
		ev, ok := gtx.Event(
			key.Filter{Focus: &c.editor, Name: key.NameReturn, Required: key.ModCommand, Optional: key.ModShift | key.ModAlt},
			key.Filter{Focus: &c.editor, Name: key.NameEscape},
			key.Filter{Focus: &c.suggestion, Name: key.NameReturn, Required: key.ModCommand, Optional: key.ModShift | key.ModAlt},
			key.Filter{Focus: &c.suggestion, Name: key.NameEscape},
		)
		if !ok {
			break
		}
		e, ok := ev.(key.Event)
		if !ok || e.State != key.Press {
			continue
		}
		switch {
		case c.run.running():
		case e.Name == key.NameEscape:
			u.discardComposer(wt)
			return layout.Dimensions{}
		case e.Modifiers.Contain(key.ModShift):
			if pr {
				u.sendComposerToGitHub(gtx, wt, true)
			}
		case c.cardOnly:
			u.sendCardNote(c, e.Modifiers.Contain(key.ModAlt))
			return layout.Dimensions{}
		case c.sendBack && e.Modifiers.Contain(key.ModAlt):
			u.sendBackNow(wt)
			return layout.Dimensions{}
		case e.Modifiers.Contain(key.ModAlt):
			u.sendComposer(wt, target, u.sendMode())
			return layout.Dimensions{}
		default:
			u.sendComposer(wt, reviewTarget{}, core.AddToBatch)
			return layout.Dimensions{}
		}
	}
	running, done, ok := c.run.poll(u, gtx)
	if done && ok {
		u.forgetNote(wt.ID)
		u.closeComposer()
		return layout.Dimensions{}
	}
	cancel, batch, send := c.cancel.Clicked(gtx), c.batch.Clicked(gtx), c.send.Clicked(gtx)
	github, review := c.github.Clicked(gtx), c.addToReview.Clicked(gtx)
	switch {
	case running:
	case cancel:
		u.discardComposer(wt)
		return layout.Dimensions{}
	case c.cardOnly && (batch || send):
		u.sendCardNote(c, send)
		return layout.Dimensions{}
	case c.sendBack && send:
		u.sendBackNow(wt)
		return layout.Dimensions{}
	case batch:
		u.sendComposer(wt, reviewTarget{}, core.AddToBatch)
		return layout.Dimensions{}
	case send:
		u.sendComposer(wt, target, u.sendMode())
		return layout.Dimensions{}
	case github:
		u.sendComposerToGitHub(gtx, wt, false)
	case review:
		u.sendComposerToGitHub(gtx, wt, true)
	}
	if c.suggest.Clicked(gtx) {
		c.suggesting = !c.suggesting
		if c.suggesting {
			if c.suggestion.Text() == "" {
				setEditorText(&c.suggestion, suggestionFrom(c.quote))
			}
			gtx.Execute(key.FocusCmd{Tag: &c.suggestion})
		} else {
			gtx.Execute(key.FocusCmd{Tag: &c.editor})
		}
	}
	running = c.run.running()
	c.editor.ReadOnly = running
	if c.gotIt.Clicked(gtx) {
		u.sink.Push(core.DismissHint{Hint: core.HintBatchIntro})
	}
	title := ""
	sendLabel := ""
	n := 0
	if c.cardOnly {
		callee := u.cardCallee(cardOnly)
		title = "Note for " + callee + " · " + noteOnWords(c.ctx, c.path, c.start, c.end)
		sendLabel, n = "Send to "+callee+" Now", cardOnly.Suggestions()
		if cardOnly.MCP {
			title, sendLabel = "Note for "+callee+" · the call", sendLabelOf(0, callee)
		}
	} else {
		title = u.noteTitle(wt, c, toCard)
		sendLabel = u.sendLabel(target)
		if toCard {
			sendLabel = "Send to " + u.agentName(target.agent) + " Now"
		}
		n = u.state.BatchCount(wt.ID)
	}
	batchLabel := "Add to Batch"
	if n > 0 {
		batchLabel = "Add to Batch · " + plural(n, "note", "notes")
	}
	if c.sendBack && !c.cardOnly {
		callee := u.cardCallee(cardOnly)
		title = "Note for " + callee + " · the whole card"
		sendLabel = "Send to " + callee + " Now"
		if n > 0 {
			batchLabel = "Add to the " + plural(n, "Comment", "Comments")
			sendLabel = "Send All " + itoa(n+1) + " to " + callee
		}
	}
	pending := pr && u.pendingReview(wt.ID, c.ctx.PR)
	ghBlocked := u.composerGitHubBlocked()
	commentLabel, reviewLabel := "Comment", "Start a review"
	if pending {
		commentLabel, reviewLabel = "Add single comment", "Add review comment"
	}
	keys := "⌘↩ add to the batch · ⌥⌘↩ send to the agent"
	switch {
	case c.cardOnly && cardOnly.MCP:
		keys = "⌘↩ sends the call back to " + u.cardCallee(cardOnly) + " with your note: nothing runs"
	case c.cardOnly:
		keys = "⌘↩ add to the card's notes · ⌥⌘↩ send to " + u.cardCallee(cardOnly) + " now"
	case c.sendBack:
		keys = "⌘↩ joins your comments · ⌥⌘↩ sends all now: the card goes back to " + u.cardCallee(cardOnly) + ", nothing runs"
	case toCard:
		keys = "⌘↩ add to the batch · ⌥⌘↩ send to " + u.agentName(target.agent) + " now"
	}
	if pr {
		keys += " · ⇧⌘↩ " + strings.ToLower(reviewLabel)
	}
	pick := u.chooseTarget(wt)
	lead := u.targetLead(target)
	cancelButton := layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return u.link(gtx, &c.cancel, "btn:composer-cancel", "Cancel")
	})
	sendButton := func(gtx layout.Context) layout.Dimensions {
		if toCard {
			return u.button(gtx, &c.send, "btn:composer-send", sendLabel, c.cardOnly && cardOnly.MCP)
		}
		return u.splitButton(gtx, &c.send, &c.sendArrow, &c.sendMenu, "btn:composer-send", lead, sendLabel, u.sendNowItems(gtx, wt, target, pick))
	}
	agentButtons := []layout.FlexChild{
		layout.Rigid(sendButton),
		hspace(theme.Pad),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.button(gtx, &c.batch, "btn:composer-batch", batchLabel, true)
		}),
	}
	if c.cardOnly && cardOnly.MCP {
		agentButtons = agentButtons[:1]
	}
	var rows []layout.FlexChild
	if pr {
		githubButtons := []layout.FlexChild{
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if ghBlocked {
					return u.disabledButton(gtx, "btn:composer-github", commentLabel, "The diff shows other commits than the pull request's latest: GitHub takes comments on its latest commit only. Show All Changes to comment")
				}
				return u.tipped(gtx, "tip:composer-github", "Posts to GitHub now", func(gtx layout.Context) layout.Dimensions {
					return u.busyButton(gtx, &c.github, "btn:composer-github", commentLabel, false, running && !c.runPending)
				})
			}),
			hspace(theme.Pad),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if ghBlocked {
					return u.disabledButton(gtx, "btn:composer-review", reviewLabel, "The diff shows other commits than the pull request's latest: GitHub takes comments on its latest commit only. Show All Changes to comment")
				}
				return u.tipped(gtx, "tip:composer-review", "Pending on GitHub: only you see it until you submit the review", func(gtx layout.Context) layout.Dimensions {
					return u.busyButton(gtx, &c.addToReview, "btn:composer-review", reviewLabel, false, running && c.runPending)
				})
			}),
		}
		rows = []layout.FlexChild{
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.actionGroup(gtx, "composer:group-agent", "Agent", false, agentButtons...)
			}),
			vspace(theme.PadSmall),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.actionGroup(gtx, "composer:group-github", "GitHub", true, githubButtons...)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !ghBlocked {
					return layout.Dimensions{}
				}
				return layout.Inset{Top: theme.PadSmall}.Layout(gtx, u.area("composer:github-blocked", u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Commenting on GitHub needs the range to end at the latest commit").Layout))
			}),
		}
	} else {
		rows = []layout.FlexChild{layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			children := []layout.FlexChild{
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					l := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, keys)
					l.MaxLines = 2
					return l.Layout(gtx)
				}),
				hspace(theme.Pad),
			}
			children = append(children, agentButtons...)
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
		})}
	}
	buttons := func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
	}
	inset := layout.Inset{Left: theme.DiffLineNoWidth + theme.DiffGutterWidth + theme.Pad, Right: theme.Pad * 3, Top: theme.PadSmall, Bottom: theme.PadSmall}
	if c.ctx.Kind == core.ContextCard {
		inset = layout.Inset{Top: theme.PadSmall, Bottom: theme.PadSmall}
	}
	field := func(ed *widget.Editor, id, hint string, mono bool, minH unit.Dp) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.Y = gtx.Dp(minH)
			gtx.Constraints.Max.Y = gtx.Dp(240)
			border := theme.BorderLight
			if gtx.Source.Focused(ed) {
				border = theme.Accent
			}
			return u.box(gtx, border, theme.Bg, func(gtx layout.Context) layout.Dimensions {
				return layout.UniformInset(theme.PadSmall+2).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					u.textField(ed, areaPane)
					es := u.editor(ed, hint)
					es.Font = theme.FontUI
					if mono {
						es.Font = theme.FontMono
					}
					es.TextSize = theme.TextSize
					es.Color = theme.Text
					es.HintColor = theme.TextFaint
					es.SelectionColor = theme.TextSelection
					return u.area(id, es.Layout)(gtx)
				})
			})
		}
	}
	defer u.keepNote(wt, c)
	return inset.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return u.box(gtx, theme.Accent, theme.Surface, func(gtx layout.Context) layout.Dimensions {
			return u.area("composer", func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return hbar(gtx, 30, theme.Surface, func(gtx layout.Context) layout.Dimensions {
							return layout.Inset{Left: theme.Pad + theme.PadSmall, Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
									layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
										l := u.label(theme.FontUIBold, theme.TextSize, theme.Text, title)
										l.MaxLines = 1
										return u.area("composer:title", l.Layout)(gtx)
									}),
									layout.Rigid(func(gtx layout.Context) layout.Dimensions {
										if !quotesText(c.ctx, c.quote) || pr {
											return layout.Dimensions{}
										}
										label := "Suggest Wording"
										if c.suggesting {
											label = "No Suggestion"
										}
										return layout.Inset{Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
											return u.link(gtx, &c.suggest, "btn:composer-suggest", label)
										})
									}),
									cancelButton,
									hspace(theme.PadSmall),
									layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Esc").Layout),
								)
							})
						})
					}),
					layout.Rigid(hline(theme.BorderLight)),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if c.ctx.Kind != core.ContextCard || !quotesText(c.ctx, c.quote) {
							return layout.Dimensions{}
						}
						return layout.Inset{Left: theme.Pad, Right: theme.Pad, Top: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return u.threadQuote(gtx, "composer:quote", c.quote)
						})
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.UniformInset(theme.Pad).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							note := field(&c.editor, "field:composer", "Leave a comment", false, 84)
							if c.suggesting {
								note = field(&c.editor, "field:composer", "Why, if it needs saying", false, 44)
							}
							if !pr {
								return note(gtx)
							}
							return u.writeOrPreview(gtx, "composer", &c.preview, c.editor.Text(), note)
						})
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if !c.suggesting {
							return layout.Dimensions{}
						}
						return layout.Inset{Left: theme.Pad, Right: theme.Pad, Bottom: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
								layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Suggested wording, in place of what is quoted").Layout),
								vspace(theme.PadSmall),
								layout.Rigid(field(&c.suggestion, "field:composer-suggestion", "The wording you suggest", true, 44)),
							)
						})
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if u.state.Settings.BatchIntroDone || c.cardOnly && cardOnly.MCP {
							return layout.Dimensions{}
						}
						return layout.Inset{Left: theme.Pad, Right: theme.Pad, Bottom: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							intro := "Add to Batch collects your comments across files. When you are done, Send Batch to Agent… sends them as one message, to an agent you pick then."
							switch {
							case c.cardOnly:
								intro = "Add to Batch keeps your notes on the card and its rows. Send " + u.cardCallee(cardOnly) + " them with the button under the proposal: it revises it."
							case toCard:
								intro = "Add to Batch collects your notes across files and steps. Send " + u.agentName(target.agent) + " the batch with the button under the proposal: it revises it."
							}
							return u.infoLine(gtx, "composer:intro", intro, &c.gotIt, "composer:intro-got-it")
						})
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if !pr {
							return layout.Dimensions{}
						}
						return layout.Inset{Left: theme.Pad, Right: theme.Pad, Bottom: theme.PadSmall}.Layout(gtx, u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, keys).Layout)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Left: theme.Pad, Right: theme.Pad, Bottom: theme.Pad}.Layout(gtx, buttons)
					}),
				)
			})(gtx)
		})
	})
}

func (u *UI) infoLine(gtx layout.Context, id, text string, gotIt *widget.Clickable, gotItID string) layout.Dimensions {
	return layout.Background{}.Layout(gtx,
		func(gtx layout.Context) layout.Dimensions {
			fillRoundRect(gtx, gtx.Constraints.Min, theme.Selected, gtx.Dp(theme.Radius))
			return layout.Dimensions{Size: gtx.Constraints.Min}
		},
		func(gtx layout.Context) layout.Dimensions {
			return layout.UniformInset(theme.Pad).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return smallIconColour(gtx, u.icons.info, theme.IconInline, theme.Accent)
					}),
					hspace(theme.Pad),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						l := u.label(theme.FontUI, theme.TextSizeSmall, theme.Text, text)
						l.MaxLines = 0
						return u.area(id, l.Layout)(gtx)
					}),
					hspace(theme.Pad),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.link(gtx, gotIt, gotItID, "Got it")
					}),
				)
			})
		},
	)
}

func (u *UI) splitButton(gtx layout.Context, main, arrow *widget.Clickable, m *menu, id string, lead layout.Widget, label string, items []menuItem) layout.Dimensions {
	m.area.Activation = pointer.ButtonPrimary
	half := func(c *widget.Clickable, id string, left bool, content layout.Widget) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			return u.ringed(gtx, c, buttonRadius(gtx), func(gtx layout.Context) layout.Dimensions {
				return c.Layout(gtx, labelled(id, func(gtx layout.Context) layout.Dimensions {
					return layout.Background{}.Layout(gtx,
						func(gtx layout.Context) layout.Dimensions {
							if held, over := u.held(c, id), c.Hovered(); held || over {
								r := buttonRadius(gtx)
								rr := clip.RRect{Rect: image.Rectangle{Max: gtx.Constraints.Min}}
								if left {
									rr.NW, rr.SW = r, r
								} else {
									rr.NE, rr.SE = r, r
								}
								paint.FillShape(gtx.Ops, stateFill(theme.Hover, theme.Hover, theme.Pressed, held, over), rr.Op(gtx.Ops))
							}
							return layout.Dimensions{Size: gtx.Constraints.Min}
						},
						content,
					)
				}))
			})
		}
	}
	return layout.Background{}.Layout(gtx,
		func(gtx layout.Context) layout.Dimensions {
			u.strokes.rrect(gtx, image.Rectangle{Max: gtx.Constraints.Min}, buttonRadius(gtx), 1, theme.BorderLight)
			return layout.Dimensions{Size: gtx.Constraints.Min}
		},
		func(gtx layout.Context) layout.Dimensions {
			in := buttonInset(buttonRegular)
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(half(main, id, true, func(gtx layout.Context) layout.Dimensions {
					return in.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(lead),
							hspace(theme.Pad),
							layout.Rigid(u.label(theme.FontUIMedium, theme.TextSize, theme.Text, label).Layout),
						)
					})
				})),
				layout.Rigid(vrule(theme.BorderLight, 26)),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return m.layout(u, gtx, half(arrow, id+"-menu", false, func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Left: theme.PadSmall, Right: theme.PadSmall, Top: in.Top, Bottom: in.Bottom}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return smallIcon(gtx, u.icons.dropdown, theme.IconInline)
						})
					}), items)
				}),
			)
		},
	)
}

func (u *UI) sendComposer(wt core.Worktree, target reviewTarget, mode core.SendMode) {
	c := &u.review.composer
	body := strings.TrimSpace(c.editor.Text())
	suggestion := ""
	if c.suggesting {
		suggestion = c.suggestion.Text()
	}
	if body == "" && strings.TrimSpace(suggestion) == "" {
		return
	}
	cmd := core.AddThread{WorktreeID: wt.ID, Context: c.ctx, Path: c.path, HunkID: c.hunkID, Start: c.start, End: c.end, Side: c.side, Quote: c.quote, Before: c.before, After: c.after, Body: body, Suggestion: suggestion, Mode: mode}
	if mode != core.AddToBatch {
		cmd.AgentID, cmd.NewAgent = target.agent, target.newAgent
		if target.newAgent {
			cmd.AgentID = ""
		}
		if c.agent == "" {
			u.pickTarget(wt.ID, target)
		}
	}
	u.sink.Push(cmd)
	u.forgetNote(wt.ID)
	u.closeComposer()
}

func (u *UI) sendComposerToGitHub(gtx layout.Context, wt core.Worktree, pending bool) {
	c := &u.review.composer
	body := strings.TrimSpace(c.editor.Text())
	if body == "" || c.ctx.Kind != core.ContextPR || c.run.running() || u.composerGitHubBlocked() {
		return
	}
	c.runPending = pending
	c.run.start(u, gtx, core.PRAction{WorktreeID: wt.ID, Number: c.ctx.PR, Kind: core.PRComment, Path: c.path, Line: c.end, StartLine: c.start, Side: c.side, Body: body, Pending: pending})
}

func (u *UI) pendingReview(wt core.ID, number int) bool {
	if u.pulls == nil {
		return false
	}
	d, ok := u.pulls.PRDetail(wt, number)
	return ok && d.PendingReview != ""
}

func (u *UI) threadStatus(wt core.Worktree, t core.Thread, now time.Time) (string, colour) {
	ag, hasAgent := u.state.Agent(t.AgentID)
	name := "the agent"
	if hasAgent {
		name = truncate(u.agentLabel(ag), 30)
	}
	switch {
	case t.InBatch():
		return "", theme.Batch
	case t.State == core.ThreadOutbox:
		switch {
		case hasAgent && !ag.Ready:
			return fmt.Sprintf("Waiting for %s to start", name), theme.TextDim
		case hasAgent && ag.Held():
			return "Waiting · " + u.activityText(ag, now) + " · nothing is typed over a prompt", theme.StatusColor(core.Working)
		case hasAgent && ag.Status == core.Working:
			return fmt.Sprintf("In outbox for %s · sends when its turn ends", name), theme.TextDim
		}
		return fmt.Sprintf("In outbox for %s", name), theme.TextDim
	case t.State == core.ThreadSent:
		return fmt.Sprintf("Sent to %s · %s", name, ago(now, t.Updated)), theme.TextDim
	case t.State == core.ThreadWorking:
		if hasAgent {
			return fmt.Sprintf("%s is working on it · %s", name, u.activityText(ag, now)), theme.StatusColor(core.Working)
		}
		return "Working on it", theme.StatusColor(core.Working)
	case t.State == core.ThreadDone:
		return fmt.Sprintf("%s finished its turn · %s", name, ago(now, t.Updated)), theme.StatusColor(core.Done)
	}
	return string(t.State), theme.TextDim
}

func (u *UI) layoutThread(gtx layout.Context, wt core.Worktree, t core.Thread, frame int) layout.Dimensions {
	return u.layoutThreadIn(gtx, wt, t, frame, true)
}

func (u *UI) layoutThreadIn(gtx layout.Context, wt core.Worktree, t core.Thread, frame int, inDiff bool) layout.Dimensions {
	w := u.review.widgets(t.ID, frame)
	id := string(t.ID)
	collapsed := w.folds.folded(t.Resolved)
	if w.fold.Clicked(gtx) {
		collapsed = w.folds.toggle()
	}
	if w.del.Clicked(gtx) {
		u.sink.Push(core.DeleteThread{WorktreeID: wt.ID, ThreadID: t.ID})
	}
	if w.move.Clicked(gtx) && t.InBatch() {
		u.review.moving = noteMoving{wt: wt.ID, thread: t.ID}
	}
	if w.edit.Clicked(gtx) && t.InBatch() {
		w.editing, w.folds.collapsed, collapsed = true, false, false
		setEditorText(&w.editor, lastOwnComment(t))
		gtx.Execute(key.FocusCmd{Tag: &w.editor})
	}
	if w.cancelEdit.Clicked(gtx) {
		w.editing = false
	}
	saved, _ := submitChord(gtx, &w.editor)
	if (w.save.Clicked(gtx) || saved && w.editing) && strings.TrimSpace(w.editor.Text()) != "" {
		u.sink.Push(core.EditThread{WorktreeID: wt.ID, ThreadID: t.ID, Body: w.editor.Text()})
		w.editing = false
	}
	if w.editing && !t.InBatch() {
		w.editing = false
	}
	if w.resolve.Clicked(gtx) {
		u.sink.Push(core.ResolveThread{WorktreeID: wt.ID, ThreadID: t.ID, Resolved: !t.Resolved})
	}
	if w.sendBatch.Clicked(gtx) {
		u.openBatchSheet(wt, u.targetFor(wt, t.Path))
	}
	ag, hasAgent := u.state.Agent(t.AgentID)
	if w.open.Clicked(gtx) && hasAgent {
		u.sink.Push(core.FocusAgent{ID: ag.ID})
	}
	if w.beside.Clicked(gtx) && hasAgent && inDiff {
		u.diff.showBeside(ag.PaneID)
	}
	if w.sendNow.Clicked(gtx) && hasAgent {
		u.sink.Push(core.SendOutboxNow{AgentID: ag.ID})
	}
	label := "Local"
	if t.Source == core.SourceGitHub {
		label = "GitHub"
	}
	lines := fmt.Sprintf("line %d", t.Start)
	if t.End > t.Start {
		lines = fmt.Sprintf("lines %d–%d", t.Start, t.End)
	}
	head := fmt.Sprintf("%s · %s", label, lines)
	if t.OnCard() {
		head = "Note on " + core.CardPlaceWords(t.Context)
	}
	if t.Resolved {
		head += " · resolved"
	}
	if t.Outdated {
		head += " · outdated"
	}
	status, statusColour := u.threadStatus(wt, t, gtx.Now)
	border := theme.BorderLight
	inBatch := t.InBatch()
	target := u.threadTarget(wt, t)
	_, toCard := u.state.WaitingCard(target.agent, wt.ID)
	if w.sendTo.Clicked(gtx) && inBatch {
		if !toCard {
			u.pickTarget(wt.ID, target)
		}
		u.sink.Push(core.SendThread{WorktreeID: wt.ID, ThreadID: t.ID, AgentID: target.agent, NewAgent: target.newAgent, Mode: u.sendMode()})
	}
	body := func(gtx layout.Context) layout.Dimensions {
		return u.area("thread:"+id, func(gtx layout.Context) layout.Dimensions {
			children := []layout.FlexChild{
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return hbar(gtx, 26, theme.SurfaceRaised, func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Left: theme.Pad, Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									ic := u.icons.expanded
									if collapsed {
										ic = u.icons.collapsed
									}
									return w.fold.Layout(gtx, labelled("thread-fold:"+id, func(gtx layout.Context) layout.Dimensions {
										return smallIcon(gtx, ic, theme.IconChevron)
									}))
								}),
								hspace(theme.PadSmall),
								layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, head).Layout),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									if !inBatch {
										return layout.Dimensions{}
									}
									return layout.Inset{Left: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
										return u.outlineTag(gtx, "thread-batched:"+id, "In batch", theme.Batch)
									})
								}),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									if !collapsed || status == "" {
										return layout.Dimensions{}
									}
									return layout.Inset{Left: theme.Pad}.Layout(gtx, u.label(theme.FontUI, theme.TextSizeSmall, statusColour, "· "+status).Layout)
								}),
								layout.Flexed(1, layout.Spacer{}.Layout),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									if !inBatch || w.editing {
										return layout.Dimensions{}
									}
									return layout.Inset{Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
										return u.link(gtx, &w.edit, "thread-edit:"+id, "Edit")
									})
								}),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									if !inBatch || w.editing || t.Source == core.SourceGitHub {
										return layout.Dimensions{}
									}
									label := "Move…"
									if m := u.review.moving; m.thread == t.ID {
										label = "Moving…"
									}
									return layout.Inset{Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
										return u.link(gtx, &w.move, "thread-move:"+id, label)
									})
								}),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return u.link(gtx, &w.del, "thread-delete:"+id, "Delete")
								}),
							)
						})
					})
				}),
			}
			if !collapsed && (t.Outdated || t.OnCard() && quotesText(t.Context, t.Quote)) && len(t.Quote) > 0 {
				children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.threadQuote(gtx, id, t.Quote)
				}), layout.Rigid(hline(theme.Border)))
			}
			if !collapsed {
				mine := lastOwnIndex(t)
				for i, c := range t.Comments {
					c := c
					if w.editing && i == mine {
						continue
					}
					children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.layoutComment(gtx, c, i > 0)
					}))
				}
				if w.editing {
					children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.threadEditor(gtx, w, id)
					}))
				}
				if t.Suggestion != "" {
					children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.threadSuggestion(gtx, id, t.Suggestion)
					}))
				}
				children = append(children,
					layout.Rigid(hline(theme.Border)),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return hbar(gtx, 26, theme.Surface, func(gtx layout.Context) layout.Dimensions {
							return layout.Inset{Left: theme.Pad, Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								actions := []layout.FlexChild{
									layout.Rigid(func(gtx layout.Context) layout.Dimensions {
										return u.threadIcon(gtx, t)
									}),
									hspace(theme.PadSmall),
									layout.Rigid(labelled("thread-status:"+id, u.label(theme.FontUI, theme.TextSizeSmall, statusColour, status).Layout)),
									layout.Flexed(1, layout.Spacer{}.Layout),
								}
								link := func(c *widget.Clickable, lid, text string) {
									actions = append(actions, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
										return u.link(gtx, c, lid, text)
									}), hspace(theme.Pad))
								}
								switch {
								case inBatch && toCard:
									actions = append(actions, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
										return u.link(gtx, &w.sendTo, "thread-send-to:"+id, "Send to "+u.agentName(target.agent)+" Now")
									}), hspace(theme.Pad))
								case inBatch:
									w.sendMenu.area.Activation = pointer.ButtonPrimary
									actions = append(actions,
										layout.Rigid(func(gtx layout.Context) layout.Dimensions {
											return u.link(gtx, &w.sendTo, "thread-send-to:"+id, u.sendLabel(target))
										}),
										hspace(theme.PadSmall),
										layout.Rigid(func(gtx layout.Context) layout.Dimensions {
											return w.sendMenu.layout(u, gtx, func(gtx layout.Context) layout.Dimensions {
												return u.link(gtx, &w.sendArrow, "thread-send-to-menu:"+id, "▾")
											}, u.sendNowItems(gtx, wt, target, u.chooseTarget(wt)))
										}),
										hspace(theme.Pad),
									)
									link(&w.sendBatch, "thread-send-batch:"+id, "Send Batch to Agent…")
								case t.State == core.ThreadOutbox && hasAgent:
									link(&w.sendNow, "thread-send-now:"+id, "Send Now")
								case t.State == core.ThreadDone:
									label := "Resolve"
									if t.Resolved {
										label = "Reopen"
									}
									link(&w.resolve, "thread-resolve:"+id, label)
								}
								if hasAgent && !inBatch {
									if inDiff {
										link(&w.beside, "thread-beside:"+id, "Show beside")
									}
									actions = append(actions, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
										return u.link(gtx, &w.open, "thread-open:"+id, "Open tab ↗")
									}))
								}
								return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, actions...)
							})
						})
					}),
				)
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
		})(gtx)
	}
	inset := layout.Inset{Left: theme.DiffLineNoWidth + theme.DiffGutterWidth + theme.Pad, Right: theme.Pad * 3, Top: theme.PadSmall, Bottom: theme.PadSmall}
	if t.OnCard() {
		inset = layout.Inset{Top: theme.PadSmall, Bottom: theme.PadSmall}
	}
	return inset.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		if !inBatch {
			return u.box(gtx, border, theme.Surface, body)
		}
		return layout.Background{}.Layout(gtx,
			func(gtx layout.Context) layout.Dimensions {
				fillRoundRect(gtx, gtx.Constraints.Min, theme.Surface, gtx.Dp(theme.Radius))
				dashedRect(gtx, gtx.Constraints.Min, theme.Batch)
				return layout.Dimensions{Size: gtx.Constraints.Min}
			},
			func(gtx layout.Context) layout.Dimensions {
				return layout.UniformInset(1).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					return body(gtx)
				})
			},
		)
	})
}

func (u *UI) threadSuggestion(gtx layout.Context, id, text string) layout.Dimensions {
	return layout.Inset{Left: theme.Pad, Right: theme.Pad, Bottom: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Suggested wording").Layout),
			vspace(theme.PadSmall),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Background{}.Layout(gtx,
					func(gtx layout.Context) layout.Dimensions {
						fillRoundRect(gtx, gtx.Constraints.Min, theme.DiffAddBg, gtx.Dp(theme.Radius))
						return layout.Dimensions{Size: gtx.Constraints.Min}
					},
					func(gtx layout.Context) layout.Dimensions {
						return layout.UniformInset(theme.PadSmall+2).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							gtx.Constraints.Min.X = gtx.Constraints.Max.X
							l := u.label(theme.FontMono, theme.TextSizeNote, theme.Text, text)
							l.MaxLines = 0
							return u.area("thread-suggestion:"+id, l.Layout)(gtx)
						})
					},
				)
			}),
		)
	})
}

const maxQuoteLines = 6

func (u *UI) threadQuote(gtx layout.Context, id string, quote []string) layout.Dimensions {
	text := strings.Join(quote[:min(len(quote), maxQuoteLines)], "\n")
	if len(quote) > maxQuoteLines {
		text += "\n…"
	}
	text = strings.ReplaceAll(text, "\t", "    ")
	return layout.Inset{Left: theme.Pad, Right: theme.Pad, Top: theme.PadSmall, Bottom: theme.PadSmall}.Layout(gtx, u.area("thread-quote:"+id, func(gtx layout.Context) layout.Dimensions {
		l := u.label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, text)
		l.MaxLines = maxQuoteLines + 1
		return l.Layout(gtx)
	}))
}

func textLine(text []string) func(no int) (string, bool) {
	return func(no int) (string, bool) {
		if no < 1 || no > len(text) {
			return "", false
		}
		return text[no-1], true
	}
}

func (v *diffPane) sideLine(side core.ThreadSide) func(no int) (string, bool) {
	return func(no int) (string, bool) {
		if q := quoteLines(v.diff, side, no, no); len(q) == 1 {
			return q[0], true
		}
		if side != core.SideOld && v.textOK {
			return textLine(v.text)(no)
		}
		return "", false
	}
}

func setEditorText(e *widget.Editor, text string) {
	e.SetText(text)
	n := e.Len()
	e.SetCaret(n, n)
}

func (u *UI) threadEditor(gtx layout.Context, w *threadWidgets, id string) layout.Dimensions {
	return layout.UniformInset(theme.Pad).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.Y = gtx.Dp(56)
				gtx.Constraints.Max.Y = gtx.Dp(160)
				return u.box(gtx, theme.Accent, theme.Bg, func(gtx layout.Context) layout.Dimensions {
					u.textField(&w.editor, areaPane)
					es := u.editor(&w.editor, "Comment")
					es.Font, es.TextSize, es.Color, es.HintColor, es.SelectionColor = theme.FontUI, theme.TextSize, theme.Text, theme.TextFaint, theme.TextSelection
					return u.area("field:thread-edit:"+id, es.Layout)(gtx)
				})
			}),
			vspace(theme.PadSmall),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, layout.Spacer{}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.button(gtx, &w.cancelEdit, "btn:thread-edit-cancel:"+id, "Cancel", false)
					}),
					hspace(theme.Pad),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.tipWith(gtx, "tip:thread-edit-save:"+id, "Save", submitHint, tipAbove, func(gtx layout.Context) layout.Dimensions {
							return u.button(gtx, &w.save, "btn:thread-edit-save:"+id, "Save", true)
						})
					}),
				)
			}),
		)
	})
}

func (u *UI) threadIcon(gtx layout.Context, t core.Thread) layout.Dimensions {
	size := theme.IconInline
	switch {
	case t.InBatch():
		return smallIconColour(gtx, u.icons.comment, size, theme.Batch)
	case t.State == core.ThreadOutbox:
		return smallIconColour(gtx, u.icons.history, size, theme.TextDim)
	case t.State == core.ThreadSent:
		return smallIconColour(gtx, u.icons.send, size, theme.Accent)
	case t.State == core.ThreadWorking:
		return u.dotSized(gtx, core.Working, false, theme.DotSmall)
	case t.State == core.ThreadDone:
		return smallIconColour(gtx, u.icons.checkOK, size, theme.StatusColor(core.Done))
	}
	return u.dotSized(gtx, core.Idle, true, theme.DotSmall)
}

func (u *UI) outlineTag(gtx layout.Context, id, text string, c color.NRGBA) layout.Dimensions {
	return labelledBox(id, func(gtx layout.Context) layout.Dimensions {
		return layout.Background{}.Layout(gtx,
			func(gtx layout.Context) layout.Dimensions {
				u.strokeRoundRect(gtx, gtx.Constraints.Min, c, gtx.Dp(3))
				return layout.Dimensions{Size: gtx.Constraints.Min}
			},
			func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 4, Right: 4, Top: 0, Bottom: 1}.Layout(gtx, u.label(theme.FontUI, theme.TextSizeSmall, c, text).Layout)
			},
		)
	})(gtx)
}

func (u *UI) justSent(gtx layout.Context, id string) layout.Dimensions {
	return u.outlineTag(gtx, id, "Just sent", theme.TextDim)
}

func dashedRect(gtx layout.Context, size image.Point, c color.NRGBA) {
	dash, gap := gtx.Dp(4), gtx.Dp(3)
	for x := 0; x < size.X; x += dash + gap {
		end := min(x+dash, size.X)
		fillRectAt(gtx, image.Rect(x, 0, end, 1), c)
		fillRectAt(gtx, image.Rect(x, size.Y-1, end, size.Y), c)
	}
	for y := 0; y < size.Y; y += dash + gap {
		end := min(y+dash, size.Y)
		fillRectAt(gtx, image.Rect(0, y, 1, end), c)
		fillRectAt(gtx, image.Rect(size.X-1, y, size.X, end), c)
	}
}

func lastOwnIndex(t core.Thread) int {
	for i := len(t.Comments) - 1; i >= 0; i-- {
		if t.Comments[i].Author == "you" {
			return i
		}
	}
	return -1
}

func lastOwnComment(t core.Thread) string {
	if i := lastOwnIndex(t); i >= 0 {
		return t.Comments[i].Body
	}
	return ""
}

func (u *UI) layoutComment(gtx layout.Context, c core.Comment, divided bool) layout.Dimensions {
	return u.layoutCommentWith(gtx, c, divided, "", "")
}

func (u *UI) layoutCommentWith(gtx layout.Context, c core.Comment, divided bool, pendingID, sentID string) layout.Dimensions {
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if !divided {
				return layout.Dimensions{}
			}
			return hline(theme.Border)(gtx)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: theme.Pad + theme.PadSmall, Right: theme.Pad, Top: theme.Pad, Bottom: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						when := ""
						if !c.At.IsZero() {
							when = ago(gtx.Now, c.At)
						}
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(u.label(theme.FontUIBold, theme.TextSize, theme.Text, c.Author).Layout),
							hspace(theme.PadSmall),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								if pendingID == "" {
									return layout.Dimensions{}
								}
								return layout.Inset{Right: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
									return u.outlineTag(gtx, pendingID, "Pending", theme.StatusColor(core.Working))
								})
							}),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								if sentID == "" {
									return layout.Dimensions{}
								}
								return layout.Inset{Right: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
									return u.justSent(gtx, sentID)
								})
							}),
							layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, when).Layout),
							layout.Flexed(1, layout.Spacer{}.Layout),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return u.selectToggle(gtx, commentMarkdownID(c))
							}),
						)
					}),
					vspace(theme.PadSmall),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						id := commentMarkdownID(c)
						wt, _ := u.state.ActiveWorktree()
						return u.markdown(gtx, id, c.Body, func(link string) { u.openLink(wt, link) })
					}),
				)
			})
		}),
	)
}

func (u *UI) openOutboxPopup() {
	u.popup = popupState{kind: popupOutbox}
}

func (u *UI) layoutOutboxPopup(gtx layout.Context) {
	p := &u.popup
	if !p.focused {
		p.focused = true
		gtx.Execute(key.FocusCmd{Tag: &p.tag})
	}
	for {
		ev, ok := gtx.Event(key.FocusFilter{Target: &p.tag}, key.Filter{Focus: &p.tag, Name: key.NameEscape})
		if !ok {
			break
		}
		if e, ok := ev.(key.Event); ok && e.State == key.Press && e.Name == key.NameEscape {
			u.escape()
			return
		}
	}
	type entry struct {
		ag   core.Agent
		item core.OutboxItem
	}
	var entries []entry
	for _, ag := range u.state.Agents {
		for _, it := range ag.Outbox {
			entries = append(entries, entry{ag, it})
		}
	}
	for len(p.clicks) < 2*len(entries)+1 {
		p.clicks = append(p.clicks, widget.Clickable{})
	}
	if p.clicks[0].Clicked(gtx) {
		for _, ag := range u.state.Agents {
			if len(ag.Outbox) > 0 {
				u.sink.Push(core.SendOutboxNow{AgentID: ag.ID})
			}
		}
		u.closePopup()
		return
	}
	for i, e := range entries {
		if p.clicks[1+2*i].Clicked(gtx) {
			u.sink.Push(core.SendOutboxNow{AgentID: e.ag.ID})
		}
		if p.clicks[2+2*i].Clicked(gtx) {
			u.sink.Push(core.RemoveOutboxItem{AgentID: e.ag.ID, ItemID: e.item.ID})
		}
	}
	inset := layout.Inset{Bottom: theme.StatusBarHeight + 6, Right: 120}
	u.overlayAt(gtx, layout.SE, inset, 560, "popup:outbox", func(gtx layout.Context) layout.Dimensions {
		defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
		event.Op(gtx.Ops, &p.tag)
		rows := []layout.FlexChild{
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return hbar(gtx, 34, theme.SurfaceRaised, func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: 12, Right: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(u.label(theme.FontUIBold, theme.TextSize, theme.Text, "Outbox").Layout),
							layout.Flexed(1, layout.Spacer{}.Layout),
							layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, plural(len(entries), "message", "messages")+" queued").Layout),
						)
					})
				})
			}),
		}
		if len(entries) == 0 {
			rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.UniformInset(12).Layout(gtx, u.dim("Nothing waits. Comments sent while an agent works land here.").Layout)
			}))
		}
		var last core.ID
		for i, e := range entries {
			i, e := i, e
			if e.ag.ID != last {
				last = e.ag.ID
				rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return hbar(gtx, 28, theme.Surface, func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Left: 12, Right: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							reason := "sends when its turn ends"
							switch {
							case !e.ag.Ready:
								reason = "sends when it has started"
							case e.ag.Held():
								reason = "held · " + u.activityText(e.ag, gtx.Now)
							}
							return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
								layout.Rigid(u.dotWidget(u.state.AgentStatus(&e.ag), false)),
								hspace(theme.PadSmall),
								layout.Rigid(u.label(theme.FontUIBold, theme.TextSize, theme.Text, truncate(u.agentLabel(e.ag), 36)).Layout),
								layout.Flexed(1, layout.Spacer{}.Layout),
								layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, reason).Layout),
							)
						})
					})
				}))
			}
			rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return hbar(gtx, 26, theme.Surface, func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: 28, Right: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						title := outboxItemTitle(u.state, e.item)
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(u.label(theme.FontUI, theme.TextSize, theme.Text, title).Layout),
							hspace(theme.Pad),
							layout.Flexed(1, u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, ago(gtx.Now, e.item.Created)).Layout),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return u.link(gtx, &p.clicks[1+2*i], "outbox-send-now:"+string(e.item.ID), "Send Now")
							}),
							hspace(theme.Pad),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return u.textButton(gtx, &p.clicks[2+2*i], "outbox-remove:"+string(e.item.ID), "×")
							}),
						)
					})
				})
			}))
		}
		if len(entries) > 0 {
			rows = append(rows, layout.Rigid(hline(theme.BorderLight)), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return hbar(gtx, 34, theme.Surface, func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: 12, Right: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Flexed(1, u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "× takes a message back into its worktree's batch.").Layout),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return u.button(gtx, &p.clicks[0], "btn:outbox-send-all", "Send all now", false)
							}),
						)
					})
				})
			}))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
	})
}

func outboxItemTitle(s *core.State, item core.OutboxItem) string {
	switch {
	case item.CardID != "":
		return "Answer to its approval card"
	case item.Late:
		return "Answer to its call · " + truncate(firstLineOf(strings.TrimPrefix(item.Text, "bento: ")), 60)
	case item.Note:
		return "Note from bento · " + truncate(firstLineOf(strings.TrimPrefix(item.Text, "bento: ")), 60)
	case item.Text != "":
		return "Prompt · " + truncate(firstLineOf(item.Text), 60)
	case len(item.ThreadIDs) == 1:
		if _, t, ok := s.Thread(item.ThreadIDs[0]); ok {
			return core.ThreadTitle(t)
		}
	}
	return fmt.Sprintf("Batch · %d comments", len(item.ThreadIDs))
}

const silentAfter = 30 * time.Second

func (u *UI) outboxText(ag core.Agent, now time.Time) string {
	n := len(ag.Outbox)
	one, many := core.OutboxNoun(ag.Outbox)
	text := fmt.Sprintf("%d %s wait for this turn to end", n, many)
	if n == 1 {
		text = "1 " + one + " waits for this turn to end"
	}
	kind := core.AgentKindOfName(ag.Name)
	switch {
	case !ag.Ready && !ag.StartedAt.IsZero() && now.Sub(ag.StartedAt) >= silentAfter:
		passOn := "BENTO_CLAUDE_SETTINGS to claude --settings"
		if kind == core.AgentCodex {
			passOn = "BENTO_CODEX_ARGS to codex"
		}
		text = fmt.Sprintf("%s has not reported in over 30 s: a wrapper must pass %s · Send Now types %s anyway",
			kind.Display(), passOn, plural(n, "message", "messages"))
	case !ag.Ready:
		them := "them"
		if n == 1 {
			them = "it"
		}
		text = fmt.Sprintf("%s for %s to report in · Send Now types %s if its prompt is showing", plural(n, one+" waits", many+" wait"), kind.Display(), them)
	case ag.Held():
		text = fmt.Sprintf("%s held · %s", plural(n, one, many), u.activityText(ag, now))
	case ag.Unsent:
		text = fmt.Sprintf("%s held while you type in its input · Send Now types it into your line", plural(n, one, many))
	case ag.OutboxHeld:
		text = fmt.Sprintf("%s held: you stopped its turn · after your next prompt's turn, or Send Now", plural(n, one, many))
	}
	return text
}

func quoteLines(d gitdiff.FileDiff, side core.ThreadSide, start, end int) []string {
	var out []string
	for _, h := range d.Hunks {
		for _, l := range h.Lines {
			no := l.NewNo
			if side == core.SideOld {
				no = l.OldNo
			}
			if no >= start && no <= end && (side == core.SideOld || l.Kind != gitdiff.Removed) && (side == core.SideNew || l.Kind != gitdiff.AddedLine) {
				out = append(out, l.Text)
			}
		}
	}
	return out
}

func commentMarkdownID(c core.Comment) string {
	return fmt.Sprintf("c:%s:%d:%d", c.Author, c.At.UnixNano(), len(c.Body))
}

func (u *UI) composerGitHubBlocked() bool {
	c := &u.review.composer
	s := u.diff.scope
	return c.ctx.Kind == core.ContextPR && !s.All() && c.ctx.Commit != "" && s.To != c.ctx.Commit
}
