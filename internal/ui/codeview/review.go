package codeview

import (
	"cmp"
	"fmt"
	"image"
	"image/color"
	"slices"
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
	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type ComposerState struct {
	Open              bool
	Ctx               core.ThreadContext
	Path              string
	HunkID            string
	Start             int
	End               int
	Side              core.ThreadSide
	Quote             []string
	Before, After     []string
	Anchor            int
	Pane              core.ID
	Seg               string
	Editor            widget.Editor
	Focused           bool
	Card              core.ID
	Agent             core.ID
	CardOnly, Editing bool
	SendBack          bool
	Suggestion        widget.Editor
	Suggesting        bool
	suggest           widget.Clickable
	Kept              string

	cancel, batch, send, sendArrow widget.Clickable
	github, addToReview, gotIt     widget.Clickable
	sendMenu                       menus.Menu
	run                            uiview.ActionRun
	runPending                     bool
	preview                        uiview.WritePreview
}

type ReviewState struct {
	Composer    ComposerState
	SendBackTag int
	Now         bool
	threads     map[core.ID]*threadWidgets
	Batch       uiview.BatchWidgets
	discarded   map[int]discardedDraft
	discardSeq  int
	Kept        uiview.GithubDrafts
	Moving      NoteMoving
	Restored    map[string]bool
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

type threadWidgets struct {
	fold, del, edit, open, beside, sendNow, resolve, sendArrow, sendBatch widget.Clickable
	sendTo                                                                widget.Clickable
	move                                                                  widget.Clickable
	save, cancelEdit                                                      widget.Clickable
	sendMenu                                                              menus.Menu
	editor                                                                widget.Editor
	editing                                                               bool
	folds                                                                 uiview.ThreadFold
	seen                                                                  int
}

func (r *ReviewState) widgets(id core.ID, frame int) *threadWidgets {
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

func (v *DiffPane) openComposer(u *CodeView, wt core.Worktree, path, hunkID string, start, end int, side core.ThreadSide, quote []string, anchor int) {
	c, ok := u.PlaceComposer(ComposerState{Ctx: v.threadContext(u, wt), Path: path, HunkID: hunkID, Start: start, End: end, Side: side, Quote: quote, Anchor: anchor, Seg: v.Seg})
	if !ok {
		return
	}
	c.Before, c.After = linesAround(v.sideLine(side), start, end)
}

func (u *CodeView) PlaceComposer(next ComposerState) (*ComposerState, bool) {
	c := &u.ReviewRef().Composer
	if c.Open && c.run.Running() {
		return c, false
	}
	if u.ReviewRef().Moving.Thread != "" {
		u.RepointNote(next)
		return c, false
	}
	text := ""
	if c.Open {
		text = c.Editor.Text()
	}
	*c = next
	c.Open = true
	c.Editor.Submit = false
	if strings.TrimSpace(text) != "" {
		kit.SetEditorText(&c.Editor, text)
	}
	return c, true
}

func (u *CodeView) discardComposer(wt core.Worktree) {
	c := &u.ReviewRef().Composer
	u.ForgetNote(wt.ID)
	if text := c.Editor.Text(); c.Open && (strings.TrimSpace(text) != "" || c.Suggesting && strings.TrimSpace(c.Suggestion.Text()) != "") {
		r := u.ReviewRef()
		if r.discarded == nil {
			r.discarded = map[int]discardedDraft{}
		}
		r.discardSeq++
		delete(r.discarded, r.discardSeq-keptDrafts)
		d := discardedDraft{
			wt: wt.ID, ctx: c.Ctx, path: c.Path, hunkID: c.HunkID, start: c.Start, end: c.End, side: c.Side,
			quote: c.Quote, before: c.Before, after: c.After, anchor: c.Anchor, pane: c.Pane, seg: c.Seg, text: text,
			card: c.Card, agent: c.Agent,
		}
		if c.Suggesting {
			d.suggestion = c.Suggestion.Text()
		}
		r.discarded[r.discardSeq] = d
		u.offerDraft(r.discardSeq, cmp.Or(strings.TrimSpace(text), d.suggestion))
	}
	u.CloseComposer()
}

func (u *CodeView) offerDraft(n int, text string) {
	first, _, _ := strings.Cut(strings.TrimSpace(text), "\n")
	u.Sink().Push(core.AddNotice{Notice: core.Notice{
		Title: "Draft discarded", Body: "“" + TruncateRunes(first, 60) + "”", Info: true,
		Until:   u.Now().Add(draftRestoreFor),
		Actions: []core.NoticeAction{{Label: "Restore", Cmd: core.RestoreDraft{Draft: n}}},
	}})
}

func (u *CodeView) RestoreDraft(n int) {
	d, ok := u.ReviewRef().discarded[n]
	if !ok {
		return
	}
	wt, found := u.WorktreeByID(d.wt)
	if !found {
		return
	}
	if c := &u.ReviewRef().Composer; c.Open && c.run.Running() {
		u.offerDraft(n, d.text)
		return
	}
	delete(u.ReviewRef().discarded, n)
	u.discardComposer(wt)
	c, ok := u.PlaceComposer(ComposerState{Ctx: d.ctx, Path: d.path, HunkID: d.hunkID, Start: d.start, End: d.end, Side: d.side, Quote: d.quote, Anchor: d.anchor, Pane: d.pane, Seg: d.seg, Card: d.card, Agent: d.agent})
	if !ok {
		return
	}
	c.Before, c.After = d.before, d.after
	kit.SetEditorText(&c.Editor, d.text)
	if d.suggestion != "" {
		c.Suggesting = true
		kit.SetEditorText(&c.Suggestion, d.suggestion)
	}
	tab, _ := u.State().ActiveTab()
	switch {
	case d.pane != "":
		if len(tab.Panes) == 0 || tab.Active().ID != d.pane {
			u.Sink().Push(core.OpenFile{WorktreeID: wt.ID, Path: d.path, Line: d.start})
		}
	case tab.Kind() == core.PaneDiff && u.DiffRef().Path == d.path && u.DiffRef().contextKey().Same(d.ctx):
	case d.ctx.Kind == core.ContextPR:
		u.Sink().Push(core.SelectPRFile{WorktreeID: wt.ID, Path: d.path, Open: true})
	case d.ctx.Kind == core.ContextBranch:
		u.Sink().Push(core.SelectBranchFile{WorktreeID: wt.ID, Path: d.path, Open: true})
	case d.ctx.Kind == core.ContextChanges:
		u.Sink().Push(core.SelectChange{WorktreeID: wt.ID, Path: d.path, Open: true})
	}
}

func (u *CodeView) TargetFor(wt core.Worktree, path string) uiview.ReviewTarget {
	if t, ok := u.pickedTarget(wt.ID); ok {
		return t
	}
	if path != "" {
		if ag, ok := u.State().LastEditor(wt.ID, path); ok && !u.AgentExited(ag) {
			return uiview.ReviewTarget{Agent: ag.ID}
		}
	}
	return u.newestTarget(wt.ID)
}

func (u *CodeView) pickedTarget(wt core.ID) (uiview.ReviewTarget, bool) {
	t, ok := u.State().PickedSendTarget(wt, u.AgentExited)
	return uiview.TargetOf(t), ok
}

func (u *CodeView) newestTarget(wt core.ID) uiview.ReviewTarget {
	return uiview.TargetOf(u.State().NewestSendTarget(wt, u.AgentExited))
}

func (u *CodeView) AgentExited(ag core.Agent) bool {
	if u.Shells() == nil {
		return false
	}
	t := u.Shells()(ag.PaneID)
	if t == nil {
		return false
	}
	_, exited := t.ExitCode()
	return exited
}

func (u *CodeView) PickTarget(wt core.ID, t uiview.ReviewTarget) {
	u.Sink().Push(core.PickSendTarget{WorktreeID: wt, Target: t.Core()})
}

func (u *CodeView) defaultAgent(wt core.Worktree, path string) (core.ID, bool) {
	t := u.TargetFor(wt, path)
	return t.Agent, t.NewAgent
}

func (u *CodeView) SendMode() core.SendMode {
	if u.ReviewRef().Now {
		return core.SendNow
	}
	return core.SendWhenDone
}

func (u *CodeView) CloseComposer() { u.ReviewRef().Composer = ComposerState{} }

func (u *CodeView) ActivityText(ag core.Agent, now time.Time) string {
	if scan, ok := u.State().AgentScan(ag); ok && ag.Status == core.Working {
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
		return fmt.Sprintf("%s · %s", ag.Activity, uiview.Since(now, ag.ActivityAt))
	case ag.Status == core.Working:
		return "Thinking"
	case ag.Status == core.Done:
		return "done"
	case ag.Status == core.Interrupted:
		return "interrupted" + ag.InterruptedBy()
	}
	if !ag.ActivityAt.IsZero() {
		return "idle " + uiview.Since(now, ag.ActivityAt)
	}
	return "idle"
}

func (u *CodeView) AgoLive(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	d := u.Now().Sub(t)
	if d < time.Minute {
		u.WakeAt(t.Add((d/time.Second + 1) * time.Second))
	} else if d < time.Hour {
		u.WakeAt(t.Add((d/time.Minute + 1) * time.Minute))
	}
	return uiview.Ago(u.Now(), t)
}

func (u *CodeView) AgentLabel(ag core.Agent) string {
	if tab, ok := u.TabOf(&ag); ok && tab.Title != "" && !uiview.IsNumber(tab.Title) {
		return tab.Title
	}
	return ag.Name
}

func (u *CodeView) TargetLabel(t uiview.ReviewTarget, n int) string {
	if t.NewAgent {
		return "New Agent"
	}
	if ag, ok := u.State().Agent(t.Agent); ok {
		return uiview.Truncate(u.AgentLabel(ag), n)
	}
	return "Agent"
}

func (u *CodeView) SendLabel(t uiview.ReviewTarget) string {
	who := "Send to " + u.TargetLabel(t, 22)
	ag, ok := u.State().Agent(t.Agent)
	if t.NewAgent || !ok {
		return who
	}
	switch {
	case !ag.Ready:
		return who + " · once it has started"
	case ag.Held():
		return who + " · after its prompt"
	case ag.Status == core.Working && u.ReviewRef().Now:
		return who + " · now"
	case ag.Status == core.Working:
		return who + " · when its turn ends"
	}
	return who
}

func (u *CodeView) TargetLead(t uiview.ReviewTarget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		if t.NewAgent {
			return kit.SmallIconColour(gtx, u.Icons().Add, theme.IconInline, theme.Accent)
		}
		ag, _ := u.State().Agent(t.Agent)
		return u.DotSized(gtx, u.State().AgentStatus(&ag), false, theme.DotSmall)
	}
}

func (u *CodeView) ChooseTarget(wt core.Worktree) func(id core.ID, newAgent bool) {
	return func(id core.ID, newAgent bool) {
		u.PickTarget(wt.ID, uiview.ReviewTarget{Agent: id, NewAgent: newAgent})
	}
}

func (u *CodeView) AgentItems(gtx layout.Context, wt core.Worktree, current uiview.ReviewTarget, pick func(id core.ID, newAgent bool)) []menus.MenuItem {
	var items []menus.MenuItem
	for _, ag := range u.newestAgents(wt.ID) {
		items = append(items, u.AgentItem(gtx, ag, current, pick))
	}
	items = append(items, menus.MenuItem{Id: "agent-new", Radio: true, Ticked: current.NewAgent, Label: u.SendToNewAgentLabel(wt), Action: func() { pick("", true) }})
	return items
}

func (u *CodeView) newestAgents(wt core.ID) []core.Agent {
	var ags []core.Agent
	for i := len(u.State().Agents) - 1; i >= 0; i-- {
		if ag := u.State().Agents[i]; ag.WorktreeID == wt {
			ags = append(ags, ag)
		}
	}
	return ags
}

func (u *CodeView) AgentItem(gtx layout.Context, ag core.Agent, current uiview.ReviewTarget, pick func(id core.ID, newAgent bool)) menus.MenuItem {
	id := ag.ID
	item := menus.MenuItem{Id: "agent-" + string(ag.ID), Radio: true, Ticked: !current.NewAgent && current.Agent == id, Dot: true, Status: u.State().AgentStatus(&ag), Label: uiview.Truncate(u.AgentLabel(ag), 28), Hint: u.ActivityText(ag, gtx.Now), Action: func() { pick(id, false) }}
	if u.AgentExited(ag) {
		item.Hint, item.Disabled, item.Action = "exited", true, nil
	}
	return item
}

func (u *CodeView) SendNowItems(gtx layout.Context, wt core.Worktree, current uiview.ReviewTarget, pick func(id core.ID, newAgent bool)) []menus.MenuItem {
	items := []menus.MenuItem{{Id: "send-to-head", Label: "Send to · agents in " + wt.DisplayName(), Disabled: true}}
	items = append(items, u.AgentItems(gtx, wt, current, pick)...)
	return append(items,
		menus.Separator(),
		menus.MenuItem{Id: "when-head", Label: "When", Disabled: true},
		menus.MenuItem{Id: "send-when-done", Radio: true, Ticked: !u.ReviewRef().Now, Label: "When its turn ends", Hint: "default while it works", Action: func() { u.ReviewRef().Now = false }},
		menus.MenuItem{Id: "send-now", Radio: true, Ticked: u.ReviewRef().Now, Label: "Now", Hint: "the agent queues it", Action: func() { u.ReviewRef().Now = true }},
	)
}

func (u *CodeView) LayoutComposer(gtx layout.Context, wt core.Worktree) layout.Dimensions {
	c := &u.ReviewRef().Composer
	if !c.Focused {
		c.Focused = true
		gtx.Execute(key.FocusCmd{Tag: &c.Editor})
	}
	pr := c.Ctx.Kind == core.ContextPR
	var target uiview.ReviewTarget
	toCard := c.CardOnly
	cardOnly, _ := u.State().Card(c.Card)
	if !c.CardOnly {
		target, toCard = u.NoteFor(wt, c)
	}
	for {
		ev, ok := gtx.Event(
			key.Filter{Focus: &c.Editor, Name: key.NameReturn, Required: keymap.Shortcut(), Optional: key.ModShift | key.ModAlt},
			key.Filter{Focus: &c.Editor, Name: key.NameEscape},
			key.Filter{Focus: &c.Suggestion, Name: key.NameReturn, Required: keymap.Shortcut(), Optional: key.ModShift | key.ModAlt},
			key.Filter{Focus: &c.Suggestion, Name: key.NameEscape},
		)
		if !ok {
			break
		}
		e, ok := ev.(key.Event)
		if !ok || e.State != key.Press {
			continue
		}
		switch {
		case c.run.Running():
		case e.Name == key.NameEscape:
			u.discardComposer(wt)
			return layout.Dimensions{}
		case e.Modifiers.Contain(key.ModShift):
			if pr {
				u.sendComposerToGitHub(gtx, wt, true)
			}
		case c.CardOnly:
			u.SendCardNote(c, e.Modifiers.Contain(key.ModAlt))
			return layout.Dimensions{}
		case c.SendBack && e.Modifiers.Contain(key.ModAlt):
			u.SendBackNow(wt)
			return layout.Dimensions{}
		case e.Modifiers.Contain(key.ModAlt):
			u.SendComposer(wt, target, u.SendMode())
			return layout.Dimensions{}
		default:
			u.SendComposer(wt, uiview.ReviewTarget{}, core.AddToBatch)
			return layout.Dimensions{}
		}
	}
	running, done, ok := c.run.Poll(u.RunHost(), gtx)
	if done && ok {
		u.ForgetNote(wt.ID)
		u.CloseComposer()
		return layout.Dimensions{}
	}
	cancel, batch, send := c.cancel.Clicked(gtx), c.batch.Clicked(gtx), c.send.Clicked(gtx)
	github, review := c.github.Clicked(gtx), c.addToReview.Clicked(gtx)
	switch {
	case running:
	case cancel:
		u.discardComposer(wt)
		return layout.Dimensions{}
	case c.CardOnly && (batch || send):
		u.SendCardNote(c, send)
		return layout.Dimensions{}
	case c.SendBack && send:
		u.SendBackNow(wt)
		return layout.Dimensions{}
	case batch:
		u.SendComposer(wt, uiview.ReviewTarget{}, core.AddToBatch)
		return layout.Dimensions{}
	case send:
		u.SendComposer(wt, target, u.SendMode())
		return layout.Dimensions{}
	case github:
		u.sendComposerToGitHub(gtx, wt, false)
	case review:
		u.sendComposerToGitHub(gtx, wt, true)
	}
	if c.suggest.Clicked(gtx) {
		c.Suggesting = !c.Suggesting
		if c.Suggesting {
			if c.Suggestion.Text() == "" {
				kit.SetEditorText(&c.Suggestion, uiview.SuggestionFrom(c.Quote))
			}
			gtx.Execute(key.FocusCmd{Tag: &c.Suggestion})
		} else {
			gtx.Execute(key.FocusCmd{Tag: &c.Editor})
		}
	}
	running = c.run.Running()
	c.Editor.ReadOnly = running
	if c.gotIt.Clicked(gtx) {
		u.Sink().Push(core.DismissHint{Hint: core.HintBatchIntro})
	}
	title := ""
	sendLabel := ""
	n := 0
	if c.CardOnly {
		callee := u.CardCallee(cardOnly)
		title = "Note for " + callee + " · " + NoteOnWords(c.Ctx, c.Path, c.Start, c.End)
		sendLabel, n = "Send to "+callee+" Now", cardOnly.Suggestions()
		if cardOnly.MCP {
			title, sendLabel = "Note for "+callee+" · the call", uiview.SendLabelOf(0, callee)
		}
	} else {
		title = u.NoteTitle(wt, c, toCard)
		sendLabel = u.SendLabel(target)
		if toCard {
			sendLabel = "Send to " + u.AgentName(target.Agent) + " Now"
		}
		n = u.State().BatchCount(wt.ID)
	}
	batchLabel := "Add to Batch"
	if n > 0 {
		batchLabel = "Add to Batch · " + kit.Plural(n, "note", "notes")
	}
	if c.SendBack && !c.CardOnly {
		callee := u.CardCallee(cardOnly)
		title = "Note for " + callee + " · the whole card"
		sendLabel = "Send to " + callee + " Now"
		if n > 0 {
			batchLabel = "Add to the " + kit.Plural(n, "Comment", "Comments")
			sendLabel = "Send All " + uiview.Itoa(n+1) + " to " + callee
		}
	}
	pending := pr && u.pendingReview(wt.ID, c.Ctx.PR)
	ghBlocked := u.composerGitHubBlocked()
	words := uiview.WordsOf(u.Pulls(), wt.ID)
	site := words.Site
	blockedWhy := "The diff shows other commits than the " + words.PR + "'s latest: " + site + " takes comments on its latest commit only. Show All Changes to comment"
	commentLabel, reviewLabel := "Comment", "Start a review"
	if pending {
		commentLabel, reviewLabel = "Add single comment", "Add review comment"
	}
	keys := keymap.Spell("⌘↩ add to the batch · ⌥⌘↩ send to the agent")
	switch {
	case c.CardOnly && cardOnly.MCP:
		keys = keymap.Spell("⌘↩ sends the call back to ") + u.CardCallee(cardOnly) + " with your note: nothing runs"
	case c.CardOnly:
		keys = keymap.Spell("⌘↩ add to the card's notes · ⌥⌘↩ send to ") + u.CardCallee(cardOnly) + " now"
	case c.SendBack:
		keys = keymap.Spell("⌘↩ joins your comments · ⌥⌘↩ sends all now: the card goes back to ") + u.CardCallee(cardOnly) + ", nothing runs"
	case toCard:
		keys = keymap.Spell("⌘↩ add to the batch · ⌥⌘↩ send to ") + u.AgentName(target.Agent) + " now"
	}
	if pr {
		keys += keymap.Spell(" · ⇧⌘↩ ") + strings.ToLower(reviewLabel)
	}
	pick := u.ChooseTarget(wt)
	lead := u.TargetLead(target)
	cancelButton := layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return u.Link(gtx, &c.cancel, "btn:composer-cancel", "Cancel")
	})
	sendButton := func(gtx layout.Context) layout.Dimensions {
		if toCard {
			return u.Button(gtx, &c.send, "btn:composer-send", sendLabel, c.CardOnly && cardOnly.MCP)
		}
		c.sendMenu.Width = uiview.SendMenuWidth
		return u.SplitButton(gtx, &c.send, &c.sendArrow, &c.sendMenu, "btn:composer-send", lead, sendLabel, u.SendNowItems(gtx, wt, target, pick))
	}
	agentButtons := []layout.FlexChild{
		layout.Rigid(sendButton),
		kit.Hspace(theme.Pad),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.Button(gtx, &c.batch, "btn:composer-batch", batchLabel, true)
		}),
	}
	if c.CardOnly && cardOnly.MCP {
		agentButtons = agentButtons[:1]
	}
	var rows []layout.FlexChild
	if pr {
		githubButtons := []layout.FlexChild{
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if ghBlocked {
					return u.DisabledButton(gtx, "btn:composer-github", commentLabel, blockedWhy)
				}
				return u.Tipped(gtx, "tip:composer-github", "Posts to "+site+" now", func(gtx layout.Context) layout.Dimensions {
					return u.BusyButton(gtx, &c.github, "btn:composer-github", commentLabel, false, running && !c.runPending)
				})
			}),
			kit.Hspace(theme.Pad),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if ghBlocked {
					return u.DisabledButton(gtx, "btn:composer-review", reviewLabel, blockedWhy)
				}
				return u.Tipped(gtx, "tip:composer-review", "Only you see it until you submit the review", func(gtx layout.Context) layout.Dimensions {
					return u.BusyButton(gtx, &c.addToReview, "btn:composer-review", reviewLabel, false, running && c.runPending)
				})
			}),
		}
		rows = []layout.FlexChild{
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.ActionGroup(gtx, "composer:group-agent", "Agent", "", agentButtons...)
			}),
			kit.Vspace(theme.PadSmall),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				var load kit.Load
				if running {
					load = kit.Load{What: site + " is posting the comment on " + words.Ref(c.Ctx.PR), Op: "pr/review-comment", Since: c.run.Since()}
					if c.runPending {
						load.What = site + " is adding the comment to your pending review of " + words.Ref(c.Ctx.PR)
					}
				}
				return u.UnderLoad(gtx, "composer-github-wait", load, layout.Inset{}, func(gtx layout.Context) layout.Dimensions {
					return u.ActionGroup(gtx, "composer:group-github", site, site, githubButtons...)
				})
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !ghBlocked {
					return layout.Dimensions{}
				}
				return layout.Inset{Top: theme.PadSmall}.Layout(gtx, u.Area("composer:github-blocked", u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Commenting on "+site+" needs the range to end at the latest commit").Layout))
			}),
		}
	} else {
		rows = []layout.FlexChild{layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			children := []layout.FlexChild{
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, keys)
					l.MaxLines = 2
					return l.Layout(gtx)
				}),
				kit.Hspace(theme.Pad),
			}
			children = append(children, agentButtons...)
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
		})}
	}
	buttons := func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
	}
	inset := layout.Inset{Left: theme.DiffLineNoWidth + theme.DiffGutterWidth + theme.Pad, Right: theme.Pad * 3, Top: theme.PadSmall, Bottom: theme.PadSmall}
	if c.Ctx.Kind == core.ContextCard {
		inset = layout.Inset{Top: theme.PadSmall, Bottom: theme.PadSmall}
	}
	field := func(ed *widget.Editor, id, hint string, holds kit.FieldText, minH unit.Dp) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.Y = gtx.Dp(minH)
			gtx.Constraints.Max.Y = gtx.Dp(240)
			border := theme.BorderLight
			if gtx.Source.Focused(ed) {
				border = theme.Accent
			}
			return u.Box(gtx, border, theme.Bg, func(gtx layout.Context) layout.Dimensions {
				return layout.UniformInset(theme.PadSmall+2).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					u.TextField(ed, uiview.AreaPane)
					es := u.Editor(ed, hint)
					es.TextSize = theme.TextSize
					es.Color = theme.Text
					es.HintColor = theme.TextFaint
					es.SelectionColor = theme.TextSelection
					return u.Area(id, u.FieldEditor(es, holds))(gtx)
				})
			})
		}
	}
	defer u.KeepNote(wt, c)
	return inset.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return u.Box(gtx, theme.Accent, theme.Surface, func(gtx layout.Context) layout.Dimensions {
			return u.Area("composer", func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return kit.Hbar(gtx, 30, theme.Surface, func(gtx layout.Context) layout.Dimensions {
							return layout.Inset{Left: theme.Pad + theme.PadSmall, Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
									layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
										l := u.Label(theme.FontUIBold, theme.TextSize, theme.Text, title)
										l.MaxLines = 1
										return u.Area("composer:title", l.Layout)(gtx)
									}),
									layout.Rigid(func(gtx layout.Context) layout.Dimensions {
										if !quotesText(c.Ctx, c.Quote) || pr {
											return layout.Dimensions{}
										}
										label := "Suggest Wording"
										if c.Suggesting {
											label = "No Suggestion"
										}
										return layout.Inset{Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
											return u.Link(gtx, &c.suggest, "btn:composer-suggest", label)
										})
									}),
									cancelButton,
									kit.Hspace(theme.PadSmall),
									layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Esc").Layout),
								)
							})
						})
					}),
					layout.Rigid(kit.Hline(theme.BorderLight)),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if c.Ctx.Kind != core.ContextCard || !quotesText(c.Ctx, c.Quote) {
							return layout.Dimensions{}
						}
						return layout.Inset{Left: theme.Pad, Right: theme.Pad, Top: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return u.threadQuote(gtx, "composer:quote", c.Quote)
						})
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.UniformInset(theme.Pad).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							note := field(&c.Editor, "field:composer", "Leave a comment", kit.FieldWords, 84)
							if c.Suggesting {
								note = field(&c.Editor, "field:composer", "Why, if it needs saying", kit.FieldWords, 44)
							}
							if !pr {
								return note(gtx)
							}
							u.GithubPaste(gtx, &c.Editor, &c.preview)
							return u.WriteOrPreview(gtx, "composer", &c.preview, c.Editor.Text(), note, func(link string) { u.OpenLink(wt, link) })
						})
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if !c.Suggesting {
							return layout.Dimensions{}
						}
						return layout.Inset{Left: theme.Pad, Right: theme.Pad, Bottom: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
								layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Suggested wording, in place of what is quoted").Layout),
								kit.Vspace(theme.PadSmall),
								layout.Rigid(field(&c.Suggestion, "field:composer-suggestion", "The wording you suggest", kit.FieldCodeAsked, 44)),
							)
						})
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if u.State().Settings.BatchIntroDone || c.CardOnly && cardOnly.MCP {
							return layout.Dimensions{}
						}
						return layout.Inset{Left: theme.Pad, Right: theme.Pad, Bottom: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							intro := "Batch comments across files and send them to an agent together."
							switch {
							case c.CardOnly:
								intro = "Batch notes on this proposal and send them to " + u.CardCallee(cardOnly) + " to revise it."
							case toCard:
								intro = "Batch notes across files and steps, then send them to " + u.AgentName(target.Agent) + " to revise the proposal."
							}
							return u.infoLine(gtx, "composer:intro", intro, &c.gotIt, "composer:intro-got-it")
						})
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if !pr {
							return layout.Dimensions{}
						}
						return layout.Inset{Left: theme.Pad, Right: theme.Pad, Bottom: theme.PadSmall}.Layout(gtx, u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, keys).Layout)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Left: theme.Pad, Right: theme.Pad, Bottom: theme.Pad}.Layout(gtx, buttons)
					}),
				)
			})(gtx)
		})
	})
}

func (u *CodeView) infoLine(gtx layout.Context, id, text string, gotIt *widget.Clickable, gotItID string) layout.Dimensions {
	return layout.Background{}.Layout(gtx,
		func(gtx layout.Context) layout.Dimensions {
			kit.NoticeFace(gtx, gtx.Constraints.Min, theme.Accent)
			return layout.Dimensions{Size: gtx.Constraints.Min}
		},
		func(gtx layout.Context) layout.Dimensions {
			return layout.UniformInset(theme.Pad).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return kit.SmallIconColour(gtx, u.Icons().Info, theme.IconInline, theme.Accent)
					}),
					kit.Hspace(theme.Pad),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.Text, text)
						l.MaxLines = 0
						return u.Area(id, l.Layout)(gtx)
					}),
					kit.Hspace(theme.Pad),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.Link(gtx, gotIt, gotItID, "Got it")
					}),
				)
			})
		},
	)
}

func (u *CodeView) SplitButton(gtx layout.Context, main, arrow *widget.Clickable, m *menus.Menu, id string, lead layout.Widget, label string, items []menus.MenuItem) layout.Dimensions {
	return u.SplitChordButton(gtx, main, arrow, m, id, lead, label, "", items)
}

func (u *CodeView) SplitChordButton(gtx layout.Context, main, arrow *widget.Clickable, m *menus.Menu, id string, lead layout.Widget, label, hint string, items []menus.MenuItem) layout.Dimensions {
	return u.SplitWith(gtx, uiview.Split{Main: main, Arrow: arrow, Menu: m, ID: id, Lead: lead, Label: label, Hint: hint, Items: items})
}

func (u *CodeView) SplitWith(gtx layout.Context, s uiview.Split) layout.Dimensions {
	s.Menu.Area.Activation = pointer.ButtonPrimary
	kind := kit.ButtonPlain
	if s.Primary {
		kind = kit.ButtonPrimary
		u.PrimaryIDs = append(u.PrimaryIDs, s.ID)
	}
	ink := kit.ButtonInk(kind)
	id := s.ID
	if s.Busy {
		id += ":busy"
	}
	half := func(c *widget.Clickable, id string, left bool, content layout.Widget) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			return u.Ringed(gtx, c, kit.ButtonRadius(gtx), func(gtx layout.Context) layout.Dimensions {
				return c.Layout(gtx, kit.Labelled(id, func(gtx layout.Context) layout.Dimensions {
					return layout.Background{}.Layout(gtx,
						func(gtx layout.Context) layout.Dimensions {
							held, over := u.Held(c, id), c.Hovered()
							if !held && !over || s.Busy && left {
								return layout.Dimensions{Size: gtx.Constraints.Min}
							}
							r := kit.ControlCorner(gtx, gtx.Constraints.Min.Y)
							rr := clip.RRect{Rect: image.Rectangle{Max: gtx.Constraints.Min}}
							if left {
								rr.NW, rr.SW = r, r
							} else {
								rr.NE, rr.SE = r, r
							}
							fill := theme.Text
							fill.A = 0x0a
							if held {
								fill.A = 0x14
							}
							if s.Primary {
								fill = kit.StateFill(theme.Accent, theme.AccentHover, theme.AccentPressed, held, over)
							}
							paint.FillShape(gtx.Ops, fill, rr.Op(gtx.Ops))
							return layout.Dimensions{Size: gtx.Constraints.Min}
						},
						content,
					)
				}))
			})
		}
	}
	in := kit.ButtonInset(kit.ButtonRegular)
	label := func(gtx layout.Context) layout.Dimensions {
		words, chord := ink, theme.TextDim
		if s.Primary {
			chord = ink
		}
		lead, space, in := s.Lead, theme.Pad, in
		if s.Busy {
			if !s.Primary {
				words = theme.TextDim
			}
			lead, space = u.Spinner(words), 6
			in.Left -= theme.PadSmall
		}
		return in.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			var parts [4]layout.FlexChild
			row := parts[:0]
			if lead != nil {
				row = append(row, layout.Rigid(lead), kit.Hspace(space))
			}
			row = append(row, layout.Rigid(u.Label(theme.FontUIMedium, theme.TextSize, words, s.Label).Layout))
			if s.Hint != "" {
				row = append(row, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: uiview.ButtonHintGap}.Layout(gtx, u.Label(theme.FontUI, theme.TextSize, chord, s.Hint).Layout)
				}))
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, row...)
		})
	}
	main := half(s.Main, id, true, label)
	if tip := s.Tip; tip != nil {
		press := main
		main = func(gtx layout.Context) layout.Dimensions { return tip(gtx, press) }
	}
	return layout.Background{}.Layout(gtx,
		func(gtx layout.Context) layout.Dimensions {
			size := gtx.Constraints.Min
			if s.Primary {
				kit.PrimaryFace(gtx, size)
			} else {
				kit.PlainFace(gtx, size, false, false)
			}
			return layout.Dimensions{Size: size}
		},
		func(gtx layout.Context) layout.Dimensions {
			line := ink
			line.A = 0x24
			switch {
			case s.Primary:
				line.A = 0x46
			case theme.Current() == theme.Light:
				line.A = 0x3c
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(main),
				layout.Rigid(uiview.Vrule(line, 18)),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return s.Menu.Layout(u.MenusOf(), gtx, half(s.Arrow, s.ID+"-menu", false, func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Left: 6, Right: 6, Top: in.Top, Bottom: in.Bottom}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							arrow := theme.TextDim
							if s.Primary {
								arrow = ink
							}
							return kit.SmallIconColour(gtx, u.Icons().Dropdown, theme.IconInline, arrow)
						})
					}), s.Items)
				}),
			)
		},
	)
}

func (u *CodeView) SendComposer(wt core.Worktree, target uiview.ReviewTarget, mode core.SendMode) {
	c := &u.ReviewRef().Composer
	body := strings.TrimSpace(c.Editor.Text())
	suggestion := ""
	if c.Suggesting {
		suggestion = c.Suggestion.Text()
	}
	if body == "" && strings.TrimSpace(suggestion) == "" {
		return
	}
	cmd := core.AddThread{WorktreeID: wt.ID, Context: c.Ctx, Path: c.Path, HunkID: c.HunkID, Start: c.Start, End: c.End, Side: c.Side, Quote: c.Quote, Before: c.Before, After: c.After, Body: body, Suggestion: suggestion, Mode: mode}
	if mode != core.AddToBatch {
		cmd.AgentID, cmd.NewAgent = target.Agent, target.NewAgent
		if target.NewAgent {
			cmd.AgentID = ""
		}
	}
	u.Sink().Push(cmd)
	if mode != core.AddToBatch && c.Agent == "" {
		u.PickTarget(wt.ID, target)
	}
	u.ForgetNote(wt.ID)
	u.CloseComposer()
}

func (u *CodeView) sendComposerToGitHub(gtx layout.Context, wt core.Worktree, pending bool) {
	c := &u.ReviewRef().Composer
	body := strings.TrimSpace(c.Editor.Text())
	if body == "" || c.Ctx.Kind != core.ContextPR || c.run.Running() || u.composerGitHubBlocked() {
		return
	}
	c.runPending = pending
	c.run.Start(u.RunHost(), gtx, core.PRAction{WorktreeID: wt.ID, Number: c.Ctx.PR, Kind: core.PRComment, Path: c.Path, Line: c.End, StartLine: c.Start, Side: c.Side, Body: body, Pending: pending, Files: c.preview.FilesIn(body)})
}

func (u *CodeView) pendingReview(wt core.ID, number int) bool {
	if u.Pulls() == nil {
		return false
	}
	d, ok := u.Pulls().PRDetail(wt, number)
	return ok && d.PendingReview != ""
}

func (u *CodeView) threadStatus(wt core.Worktree, t core.Thread, now time.Time) (string, kit.Colour) {
	ag, hasAgent := u.State().Agent(t.AgentID)
	name := "the agent"
	if hasAgent {
		name = uiview.Truncate(u.AgentLabel(ag), 30)
	}
	switch {
	case t.InBatch():
		return "", theme.Batch
	case t.State == core.ThreadOutbox:
		if i := slices.IndexFunc(ag.Outbox, func(it core.OutboxItem) bool { return slices.Contains(it.ThreadIDs, t.ID) }); hasAgent && i >= 0 {
			return fmt.Sprintf("In outbox for %s · %s", name, u.outboxReason(ag, ag.Outbox[i], now)), theme.TextDim
		}
		return fmt.Sprintf("In outbox for %s", name), theme.TextDim
	case t.State == core.ThreadSent:
		return fmt.Sprintf("Sent to %s · %s", name, uiview.Ago(now, t.Updated)), theme.TextDim
	case t.State == core.ThreadWorking:
		if hasAgent {
			return fmt.Sprintf("%s is working on it · %s", name, u.ActivityText(ag, now)), theme.StatusColor(core.Working)
		}
		return "Working on it", theme.StatusColor(core.Working)
	case t.State == core.ThreadDone:
		return fmt.Sprintf("%s finished its turn · %s", name, uiview.Ago(now, t.Updated)), theme.StatusColor(core.Done)
	}
	return string(t.State), theme.TextDim
}

func (u *CodeView) layoutThread(gtx layout.Context, wt core.Worktree, t core.Thread, frame int) layout.Dimensions {
	return u.LayoutThreadIn(gtx, wt, t, frame, true)
}

func (u *CodeView) LayoutThreadIn(gtx layout.Context, wt core.Worktree, t core.Thread, frame int, inDiff bool) layout.Dimensions {
	w := u.ReviewRef().widgets(t.ID, frame)
	id := string(t.ID)
	collapsed := w.folds.Folded(t.Resolved)
	if w.fold.Clicked(gtx) {
		collapsed = w.folds.Toggle()
	}
	if w.del.Clicked(gtx) {
		u.Sink().Push(core.DeleteThread{WorktreeID: wt.ID, ThreadID: t.ID})
	}
	if w.move.Clicked(gtx) && t.InBatch() {
		u.ReviewRef().Moving = NoteMoving{Wt: wt.ID, Thread: t.ID}
	}
	if w.edit.Clicked(gtx) && t.InBatch() {
		w.editing, w.folds.Collapsed, collapsed = true, false, false
		kit.SetEditorText(&w.editor, LastOwnComment(t))
		gtx.Execute(key.FocusCmd{Tag: &w.editor})
	}
	if w.cancelEdit.Clicked(gtx) {
		w.editing = false
	}
	saved, _ := uiview.SubmitChord(gtx, &w.editor)
	if (w.save.Clicked(gtx) || saved && w.editing) && strings.TrimSpace(w.editor.Text()) != "" {
		u.Sink().Push(core.EditThread{WorktreeID: wt.ID, ThreadID: t.ID, Body: w.editor.Text()})
		w.editing = false
	}
	if w.editing && !t.InBatch() {
		w.editing = false
	}
	if w.resolve.Clicked(gtx) {
		u.Sink().Push(core.ResolveThread{WorktreeID: wt.ID, ThreadID: t.ID, Resolved: !t.Resolved})
	}
	if w.sendBatch.Clicked(gtx) {
		u.OpenBatchSheet(wt, u.TargetFor(wt, t.Path))
	}
	ag, hasAgent := u.State().Agent(t.AgentID)
	if w.open.Clicked(gtx) && hasAgent {
		u.Sink().Push(core.FocusAgent{ID: ag.ID})
	}
	if w.beside.Clicked(gtx) && hasAgent && inDiff {
		u.CountUse(func(c *reportpb.Usage) { c.Diffs.AgentBeside++ })
		u.DiffRef().showBeside(ag.PaneID)
	}
	if w.sendNow.Clicked(gtx) && hasAgent {
		u.Sink().Push(core.SendOutboxNow{AgentID: ag.ID})
	}
	label := "Local"
	if t.Source == core.SourceGitHub {
		label = uiview.WordsOf(u.Pulls(), wt.ID).Site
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
	target := u.ThreadTarget(wt, t)
	_, toCard := u.State().WaitingCard(target.Agent, wt.ID)
	if w.sendTo.Clicked(gtx) && inBatch {
		u.Sink().Push(core.SendThread{WorktreeID: wt.ID, ThreadID: t.ID, AgentID: target.Agent, NewAgent: target.NewAgent, Mode: u.SendMode()})
		if !toCard {
			u.PickTarget(wt.ID, target)
		}
	}
	body := func(gtx layout.Context) layout.Dimensions {
		return u.Area("thread:"+id, func(gtx layout.Context) layout.Dimensions {
			children := []layout.FlexChild{
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return kit.Hbar(gtx, 26, theme.SurfaceRaised, func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Left: theme.Pad, Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									ic := u.Icons().Expanded
									if collapsed {
										ic = u.Icons().Collapsed
									}
									return w.fold.Layout(gtx, kit.Labelled("thread-fold:"+id, func(gtx layout.Context) layout.Dimensions {
										return uiview.SmallIcon(gtx, ic, theme.IconChevron)
									}))
								}),
								kit.Hspace(theme.PadSmall),
								layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, head).Layout),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									if !inBatch {
										return layout.Dimensions{}
									}
									return layout.Inset{Left: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
										return u.OutlineTag(gtx, "thread-batched:"+id, "In batch", theme.Batch)
									})
								}),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									if !collapsed || status == "" {
										return layout.Dimensions{}
									}
									return layout.Inset{Left: theme.Pad}.Layout(gtx, u.Label(theme.FontUI, theme.TextSizeSmall, statusColour, "· "+status).Layout)
								}),
								layout.Flexed(1, layout.Spacer{}.Layout),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									if !inBatch || w.editing {
										return layout.Dimensions{}
									}
									return layout.Inset{Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
										return u.Link(gtx, &w.edit, "thread-edit:"+id, "Edit")
									})
								}),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									if !inBatch || w.editing || t.Source == core.SourceGitHub {
										return layout.Dimensions{}
									}
									label := "Move…"
									if m := u.ReviewRef().Moving; m.Thread == t.ID {
										label = "Moving…"
									}
									return layout.Inset{Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
										return u.Link(gtx, &w.move, "thread-move:"+id, label)
									})
								}),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return u.Link(gtx, &w.del, "thread-delete:"+id, "Delete")
								}),
							)
						})
					})
				}),
			}
			if !collapsed && (t.Outdated || t.OnCard() && quotesText(t.Context, t.Quote)) && len(t.Quote) > 0 {
				children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.threadQuote(gtx, id, t.Quote)
				}), layout.Rigid(kit.Hline(theme.Border)))
			}
			if !collapsed {
				mine := LastOwnIndex(t)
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
					layout.Rigid(kit.Hline(theme.Border)),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return kit.Hbar(gtx, 26, theme.Surface, func(gtx layout.Context) layout.Dimensions {
							return layout.Inset{Left: theme.Pad, Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								actions := []layout.FlexChild{
									layout.Rigid(func(gtx layout.Context) layout.Dimensions {
										return u.threadIcon(gtx, t)
									}),
									kit.Hspace(theme.PadSmall),
									layout.Rigid(kit.Labelled("thread-status:"+id, u.Label(theme.FontUI, theme.TextSizeSmall, statusColour, status).Layout)),
									layout.Flexed(1, layout.Spacer{}.Layout),
								}
								link := func(c *widget.Clickable, lid, text string) {
									actions = append(actions, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
										return u.Link(gtx, c, lid, text)
									}), kit.Hspace(theme.Pad))
								}
								switch {
								case inBatch && toCard:
									actions = append(actions, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
										return u.Link(gtx, &w.sendTo, "thread-send-to:"+id, "Send to "+u.AgentName(target.Agent)+" Now")
									}), kit.Hspace(theme.Pad))
								case inBatch:
									w.sendMenu.Area.Activation = pointer.ButtonPrimary
									w.sendMenu.Width = uiview.SendMenuWidth
									actions = append(actions,
										layout.Rigid(func(gtx layout.Context) layout.Dimensions {
											return u.Link(gtx, &w.sendTo, "thread-send-to:"+id, u.SendLabel(target))
										}),
										kit.Hspace(theme.PadSmall),
										layout.Rigid(func(gtx layout.Context) layout.Dimensions {
											return w.sendMenu.Layout(u.MenusOf(), gtx, func(gtx layout.Context) layout.Dimensions {
												c, cid := &w.sendArrow, "thread-send-to-menu:"+id
												dims := c.Layout(gtx, kit.LabelledBox(cid, func(gtx layout.Context) layout.Dimensions {
													ink := kit.StateFill(theme.Accent, theme.Accent, theme.AccentPressed, u.Held(c, cid), c.Hovered())
													return kit.SmallIconColour(gtx, u.Icons().Dropdown, 12, ink)
												}))
												u.RingLine(gtx, c, dims.Size)
												return dims
											}, u.SendNowItems(gtx, wt, target, u.ChooseTarget(wt)))
										}),
										kit.Hspace(theme.Pad),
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
										return u.Link(gtx, &w.open, "thread-open:"+id, "Open tab ↗")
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
			return u.Box(gtx, border, theme.Surface, body)
		}
		return layout.Background{}.Layout(gtx,
			func(gtx layout.Context) layout.Dimensions {
				kit.FillRoundRect(gtx, gtx.Constraints.Min, theme.Surface, gtx.Dp(theme.Radius))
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

func (u *CodeView) threadSuggestion(gtx layout.Context, id, text string) layout.Dimensions {
	return layout.Inset{Left: theme.Pad, Right: theme.Pad, Bottom: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Suggested wording").Layout),
			kit.Vspace(theme.PadSmall),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Background{}.Layout(gtx,
					func(gtx layout.Context) layout.Dimensions {
						kit.FillRoundRect(gtx, gtx.Constraints.Min, theme.DiffAddBg, gtx.Dp(theme.Radius))
						return layout.Dimensions{Size: gtx.Constraints.Min}
					},
					func(gtx layout.Context) layout.Dimensions {
						return layout.UniformInset(theme.PadSmall+2).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							gtx.Constraints.Min.X = gtx.Constraints.Max.X
							l := u.Label(theme.FontMono, theme.TextSizeNote, theme.Text, text)
							l.MaxLines = 0
							return u.Area("thread-suggestion:"+id, l.Layout)(gtx)
						})
					},
				)
			}),
		)
	})
}

const maxQuoteLines = 6

func (u *CodeView) threadQuote(gtx layout.Context, id string, quote []string) layout.Dimensions {
	text := strings.Join(quote[:min(len(quote), maxQuoteLines)], "\n")
	if len(quote) > maxQuoteLines {
		text += "\n…"
	}
	text = strings.ReplaceAll(text, "\t", "    ")
	return layout.Inset{Left: theme.Pad, Right: theme.Pad, Top: theme.PadSmall, Bottom: theme.PadSmall}.Layout(gtx, u.Area("thread-quote:"+id, func(gtx layout.Context) layout.Dimensions {
		l := u.Label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, text)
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

func (v *DiffPane) sideLine(side core.ThreadSide) func(no int) (string, bool) {
	return func(no int) (string, bool) {
		if q := uiview.QuoteLines(v.Diff, side, no, no); len(q) == 1 {
			return q[0], true
		}
		if side != core.SideOld && v.TextOK {
			return textLine(v.Text)(no)
		}
		return "", false
	}
}

func (u *CodeView) threadEditor(gtx layout.Context, w *threadWidgets, id string) layout.Dimensions {
	return layout.UniformInset(theme.Pad).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.Y = gtx.Dp(56)
				gtx.Constraints.Max.Y = gtx.Dp(160)
				return u.Box(gtx, theme.Accent, theme.Bg, func(gtx layout.Context) layout.Dimensions {
					u.TextField(&w.editor, uiview.AreaPane)
					es := u.Editor(&w.editor, "Comment")
					es.Font, es.TextSize, es.Color, es.HintColor, es.SelectionColor = theme.FontUI, theme.TextSize, theme.Text, theme.TextFaint, theme.TextSelection
					return u.Area("field:thread-edit:"+id, es.Layout)(gtx)
				})
			}),
			kit.Vspace(theme.PadSmall),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, layout.Spacer{}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.Button(gtx, &w.cancelEdit, "btn:thread-edit-cancel:"+id, "Cancel", false)
					}),
					kit.Hspace(theme.Pad),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.TipWith(gtx, "tip:thread-edit-save:"+id, "Save", uiview.SubmitHint(), kit.TipAbove, func(gtx layout.Context) layout.Dimensions {
							return u.Button(gtx, &w.save, "btn:thread-edit-save:"+id, "Save", true)
						})
					}),
				)
			}),
		)
	})
}

func (u *CodeView) threadIcon(gtx layout.Context, t core.Thread) layout.Dimensions {
	size := theme.IconInline
	switch {
	case t.InBatch():
		return kit.SmallIconColour(gtx, u.Icons().Comment, size, theme.Batch)
	case t.State == core.ThreadOutbox:
		return kit.SmallIconColour(gtx, u.Icons().History, size, theme.TextDim)
	case t.State == core.ThreadSent:
		return kit.SmallIconColour(gtx, u.Icons().Send, size, theme.Accent)
	case t.State == core.ThreadWorking:
		return u.DotSized(gtx, core.Working, false, theme.DotSmall)
	case t.State == core.ThreadDone:
		return kit.SmallIconColour(gtx, u.Icons().CheckOK, size, theme.StatusColor(core.Done))
	}
	return u.DotSized(gtx, core.Idle, true, theme.DotSmall)
}

func (u *CodeView) OutlineTag(gtx layout.Context, id, text string, c color.NRGBA) layout.Dimensions {
	return kit.LabelledBox(id, func(gtx layout.Context) layout.Dimensions {
		return layout.Background{}.Layout(gtx,
			func(gtx layout.Context) layout.Dimensions {
				kit.TagFace(gtx, gtx.Constraints.Min, c)
				return layout.Dimensions{Size: gtx.Constraints.Min}
			},
			func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 4, Right: 4, Top: 0, Bottom: 1}.Layout(gtx, u.Label(theme.FontUI, theme.TextSizeSmall, c, text).Layout)
			},
		)
	})(gtx)
}

func (u *CodeView) JustSent(gtx layout.Context, id string) layout.Dimensions {
	return u.OutlineTag(gtx, id, "Just sent", theme.TextDim)
}

func dashedRect(gtx layout.Context, size image.Point, c color.NRGBA) {
	dash, gap := gtx.Dp(4), gtx.Dp(3)
	for x := 0; x < size.X; x += dash + gap {
		end := min(x+dash, size.X)
		kit.FillRectAt(gtx, image.Rect(x, 0, end, 1), c)
		kit.FillRectAt(gtx, image.Rect(x, size.Y-1, end, size.Y), c)
	}
	for y := 0; y < size.Y; y += dash + gap {
		end := min(y+dash, size.Y)
		kit.FillRectAt(gtx, image.Rect(0, y, 1, end), c)
		kit.FillRectAt(gtx, image.Rect(size.X-1, y, size.X, end), c)
	}
}

func LastOwnIndex(t core.Thread) int {
	for i := len(t.Comments) - 1; i >= 0; i-- {
		if t.Comments[i].Author == "you" {
			return i
		}
	}
	return -1
}

func LastOwnComment(t core.Thread) string {
	if i := LastOwnIndex(t); i >= 0 {
		return t.Comments[i].Body
	}
	return ""
}

func (u *CodeView) layoutComment(gtx layout.Context, c core.Comment, divided bool) layout.Dimensions {
	return u.layoutCommentWith(gtx, c, divided, "", "")
}

func (u *CodeView) layoutCommentWith(gtx layout.Context, c core.Comment, divided bool, pendingID, sentID string) layout.Dimensions {
	return u.LayoutCommentAs(gtx, c, divided, pendingID, sentID, 0)
}

func (u *CodeView) LayoutCommentAs(gtx layout.Context, c core.Comment, divided bool, pendingID, sentID string, avatar unit.Dp) layout.Dimensions {
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if !divided {
				return layout.Dimensions{}
			}
			return kit.Hline(theme.Border)(gtx)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: theme.Pad + theme.PadSmall, Right: theme.Pad, Top: theme.Pad, Bottom: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						when := ""
						if !c.At.IsZero() {
							when = uiview.Ago(gtx.Now, c.At)
						}
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								name := u.Label(theme.FontUIBold, theme.TextSize, theme.Text, c.Author).Layout
								if avatar == 0 {
									return name(gtx)
								}
								return u.Byline(gtx, c.Author, avatar, name)
							}),
							kit.Hspace(theme.PadSmall),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								if pendingID == "" {
									return layout.Dimensions{}
								}
								return layout.Inset{Right: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
									return u.OutlineTag(gtx, pendingID, "Pending", theme.StatusColor(core.Working))
								})
							}),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								if sentID == "" {
									return layout.Dimensions{}
								}
								return layout.Inset{Right: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
									return u.JustSent(gtx, sentID)
								})
							}),
							layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, when).Layout),
						)
					}),
					kit.Vspace(theme.PadSmall),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						id := commentMarkdownID(c)
						wt, _ := u.State().ActiveWorktree()
						return u.Markdown(gtx, id, c.Body, func(link string) { u.OpenLink(wt, link) })
					}),
				)
			})
		}),
	)
}

func (u *CodeView) OpenOutboxPopup() {
	u.SetPopupList(uiview.PopupList{Kind: uiview.PopupOutbox})
}

func (u *CodeView) LayoutOutboxPopup(gtx layout.Context) {
	p := u.PopupList()
	if !p.Focused {
		p.Focused = true
		gtx.Execute(key.FocusCmd{Tag: &p.Tag})
	}
	for {
		ev, ok := gtx.Event(key.FocusFilter{Target: &p.Tag}, key.Filter{Focus: &p.Tag, Name: key.NameEscape})
		if !ok {
			break
		}
		if e, ok := ev.(key.Event); ok && e.State == key.Press && e.Name == key.NameEscape {
			u.Escape()
			return
		}
	}
	type entry struct {
		ag   core.Agent
		item core.OutboxItem
	}
	var entries []entry
	for _, ag := range u.State().Agents {
		for _, it := range ag.Outbox {
			entries = append(entries, entry{ag, it})
		}
	}
	listed := make([]core.OutboxItem, len(entries))
	for i, e := range entries {
		listed[i] = e.item
	}
	for len(p.Clicks) < 2*len(entries)+1 {
		p.Clicks = append(p.Clicks, widget.Clickable{})
	}
	waits, all, kept := map[core.ID]string{}, "", 0
	for _, e := range entries {
		if _, seen := waits[e.ag.ID]; !seen {
			waits[e.ag.ID] = u.SendNowWhy(e.ag, "")
		}
		if e.item.Kept() {
			kept++
		}
	}
	count := kit.Plural(len(entries), "message", "messages") + " queued"
	switch {
	case kept == len(entries) && kept > 0:
		count = kit.Plural(kept, "message", "messages") + " kept"
	case kept > 0:
		count = fmt.Sprintf("%d kept · %d queued", kept, len(entries)-kept)
	}
	if len(entries) > 0 && !slices.ContainsFunc(entries, func(e entry) bool { return waits[e.ag.ID] == "" }) {
		all = waits[entries[0].ag.ID]
	}
	if p.Clicks[0].Clicked(gtx) && all == "" {
		for _, ag := range u.State().Agents {
			if why, has := waits[ag.ID]; has && why == "" {
				u.Sink().Push(core.SendOutboxNow{AgentID: ag.ID, All: true})
			}
		}
		u.ClosePopup()
		return
	}
	for i, e := range entries {
		if p.Clicks[1+2*i].Clicked(gtx) && u.SendNowWhy(e.ag, e.item.ID) == "" {
			u.Sink().Push(core.SendOutboxNow{AgentID: e.ag.ID, Item: e.item.ID})
		}
		if p.Clicks[2+2*i].Clicked(gtx) {
			u.Sink().Push(core.RemoveOutboxItem{AgentID: e.ag.ID, ItemID: e.item.ID})
		}
	}
	inset := layout.Inset{Bottom: theme.StatusBarHeight + 6, Right: 120}
	u.OverlayAt(gtx, layout.SE, inset, 560, "popup:outbox", func(gtx layout.Context) layout.Dimensions {
		defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
		event.Op(gtx.Ops, &p.Tag)
		rows := []layout.FlexChild{
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return kit.Hbar(gtx, 40, theme.Popup, func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: kit.ListSide, Right: kit.ListSide}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(u.Label(theme.FontUIBold, theme.TextSizeTitle, theme.Text, "Outbox").Layout),
							layout.Flexed(1, layout.Spacer{}.Layout),
							layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, count).Layout),
						)
					})
				})
			}),
		}
		if len(entries) == 0 {
			rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.ListEmpty(gtx, "outbox-empty", "Outbox is empty. Comments sent while an agent works queue here.", "")
			}))
		}
		var last core.ID
		for i, e := range entries {
			i, e := i, e
			if e.ag.ID != last {
				last = e.ag.ID
				rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return kit.Hbar(gtx, 28, theme.Popup, func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Left: kit.ListSide, Right: kit.ListSide}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
								layout.Rigid(u.DotWidget(u.State().AgentStatus(&e.ag), false)),
								kit.Hspace(theme.PadSmall),
								layout.Rigid(u.Label(theme.FontUIBold, theme.TextSize, theme.Text, uiview.Truncate(u.AgentLabel(e.ag), 36)).Layout),
								layout.Flexed(1, layout.Spacer{}.Layout),
								layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, u.outboxReason(e.ag, e.item, gtx.Now)).Layout),
							)
						})
					})
				}))
				if u.State().SilentStart(&e.ag, gtx.Now) {
					rows = append(rows, u.silentRow(e.ag))
				}
			}
			rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return kit.Hbar(gtx, theme.MenuRowHeight, theme.Popup, func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: kit.ListSide + 16, Right: kit.ListSide}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						title := outboxItemTitle(u.State(), e.item)
						ago := uiview.Ago(gtx.Now, e.item.Created)
						if why := u.outboxReason(e.ag, e.item, gtx.Now); why != u.outboxReason(e.ag, e.ag.Outbox[0], gtx.Now) {
							if ago != "" {
								ago += " · "
							}
							ago += why
						}
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(u.Label(theme.FontUI, theme.TextSize, theme.Text, title).Layout),
							kit.Hspace(theme.Pad),
							layout.Flexed(1, u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, ago).Layout),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								if u.SendNowWhy(e.ag, e.item.ID) != "" {
									l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextFaint, "Send Now")
									return kit.LabelledBox("outbox-send-now:"+string(e.item.ID)+":disabled", l.Layout)(gtx)
								}
								return u.Link(gtx, &p.Clicks[1+2*i], "outbox-send-now:"+string(e.item.ID), "Send Now")
							}),
							kit.Hspace(theme.Pad),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return u.Link(gtx, &p.Clicks[2+2*i], "outbox-remove:"+string(e.item.ID), e.item.RemoveLabel())
							}),
						)
					})
				})
			}))
		}
		if len(entries) > 0 {
			rows = append(rows, layout.Rigid(kit.Hline(theme.BorderLight)), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return kit.Hbar(gtx, 48, theme.Popup, func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: kit.ListSide, Right: kit.ListSide}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Flexed(1, u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, core.OutboxRemoveSays(listed)).Layout),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								if all != "" {
									return u.DisabledButton(gtx, "btn:outbox-send-all", "Send All Now", all)
								}
								return u.Button(gtx, &p.Clicks[0], "btn:outbox-send-all", "Send All Now", false)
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
		return "Answer to its call · " + uiview.Truncate(uiview.FirstLineOf(strings.TrimPrefix(item.Text, "bento: ")), 60)
	case item.Note:
		return "Note from bento · " + uiview.Truncate(uiview.FirstLineOf(strings.TrimPrefix(item.Text, "bento: ")), 60)
	case item.Text != "":
		return "Prompt · " + uiview.Truncate(uiview.FirstLineOf(item.Text), 60)
	case len(item.ThreadIDs) == 1:
		if _, t, ok := s.Thread(item.ThreadIDs[0]); ok {
			return core.ThreadTitle(t)
		}
	}
	return fmt.Sprintf("Batch · %d comments", len(item.ThreadIDs))
}

const SilentDocs = "/docs/start/first-agent/"

func (u *CodeView) silentRow(ag core.Agent) layout.FlexChild {
	p := u.PopupList()
	if p.Why == nil {
		p.Why = map[core.ID]*[2]widget.Clickable{}
	}
	if p.Why[ag.ID] == nil {
		p.Why[ag.ID] = &[2]widget.Clickable{}
	}
	clicks := p.Why[ag.ID]
	off := u.hookCheckOff(ag)
	return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		if clicks[0].Clicked(gtx) && off == "" {
			u.Sink().Push(core.CheckHooks{AgentID: ag.ID})
		}
		if clicks[1].Clicked(gtx) {
			u.Sink().Push(core.OpenDocs{Path: SilentDocs})
		}
		text := u.silentText(ag, core.AgentKindOfName(ag.Name))
		if why := ag.HookCheck.Err; ag.HookCheck.Done && why != "" {
			text += ": " + why
		}
		return layout.Inset{Left: kit.ListSide + 16, Right: kit.ListSide, Top: 4, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.Text, text)
					l.MaxLines = 0
					return kit.LabelledBox("outbox-why:"+string(ag.ID), l.Layout)(gtx)
				}),
				layout.Rigid(layout.Spacer{Height: 4}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if off != "" {
								l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextFaint, "Check · "+off)
								l.MaxLines = 1
								return kit.LabelledBox("outbox-check:off:"+string(ag.ID), l.Layout)(gtx)
							}
							return u.Link(gtx, &clicks[0], "outbox-check:"+string(ag.ID), "Check")
						}),
						kit.Hspace(theme.Pad),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.Link(gtx, &clicks[1], "outbox-docs:"+string(ag.ID), "When an agent needs you ›")
						}),
					)
				}),
			)
		})
	})
}

func (u *CodeView) hookCheckOff(ag core.Agent) string {
	pl, _ := u.State().PlaceOfPane(ag.PaneID)
	switch {
	case core.AgentKindOfName(ag.Name) == core.AgentOpencode:
		return "OpenCode reports through bento's controller, with no hook to check"
	case ag.HookCheck.Running:
		return "A check is under way"
	}
	return pl.HookCheckWhy()
}

func (u *CodeView) silentText(ag core.Agent, kind core.AgentKind) string {
	who := kind.Display()
	wrapped := false
	if _, _, p, ok := u.State().Pane(ag.PaneID); ok {
		wrapped = p.Wrapped
	}
	check := ag.HookCheck
	switch {
	case kind == core.AgentOpencode:
		return who + " has not reported in over 30 s"
	case check.Running:
		return "Checking whether " + who + "'s hooks reach bento…"
	case check.Done && check.Err != "":
		return who + "'s hooks don't reach bento"
	}
	why := "none of its hooks reached bento"
	switch {
	case wrapped && kind == core.AgentCodex:
		why = "a wrapper must pass BENTO_CODEX_ARGS to codex"
	case wrapped:
		why = "a wrapper must pass BENTO_CLAUDE_SETTINGS to claude --settings"
	case check.Done && kind == core.AgentCodex:
		why = "it may not trust them yet (/hooks in Codex)"
	case check.Done:
		why = "its settings may turn hooks off (disableAllHooks)"
	}
	if !check.Done {
		return who + " has not reported in over 30 s: " + why
	}
	ran := "sent"
	if kind == core.AgentCodex {
		ran = "ran"
	}
	return who + "'s hooks reach bento, yet it " + ran + " none: " + why
}

func (u *CodeView) SendNowWhy(ag core.Agent, item core.ID) string {
	if !uiview.TakesPrompts(u.Pulls(), ag.PaneID) {
		return core.TakesNoPromptWords(ag.Name)
	}
	if at, clock := u.State().SendNowAgain(&ag, item, u.Now()); clock {
		u.WakeAt(at)
	}
	return u.State().SendNowWaits(&ag, item, u.Now())
}

func (u *CodeView) OutboxSays(ag core.Agent, now time.Time) core.OutboxSaid {
	return u.State().OutboxSays(&ag, u.outboxAt(ag, now))
}

func (u *CodeView) AskSays(ag core.Agent) string {
	return u.State().AskSays(&ag, u.outboxAt(ag, u.Now()))
}

func (u *CodeView) AskSentence(ag core.Agent) string {
	return u.State().AskSentence(&ag, u.outboxAt(ag, u.Now()))
}

func (u *CodeView) outboxReason(ag core.Agent, it core.OutboxItem, now time.Time) string {
	return u.State().OutboxItemSays(&ag, it, u.outboxAt(ag, now))
}

func (u *CodeView) outboxAt(ag core.Agent, now time.Time) core.OutboxAt {
	return core.OutboxAt{Now: now, NoWay: !uiview.TakesPrompts(u.Pulls(), ag.PaneID), Ended: u.AgentExited(ag)}
}

func commentMarkdownID(c core.Comment) string {
	return fmt.Sprintf("c:%s:%d:%d", c.Author, c.At.UnixNano(), len(c.Body))
}

func (u *CodeView) composerGitHubBlocked() bool {
	c := &u.ReviewRef().Composer
	s := u.DiffRef().scope
	return c.Ctx.Kind == core.ContextPR && !s.All() && c.Ctx.Commit != "" && s.To != c.Ctx.Commit
}
