package ui

import (
	"cmp"
	"image"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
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
	case hasUndo(n), n.Info && !n.Asks, n.Line != core.NoticeLineByInfo:
		return lookLine
	}
	return lookSheet
}

func undoOf(n core.Notice) int {
	for i, a := range n.Actions {
		if isUndo(a.Label) && a.Line == "" {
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
	r.FeedbackAbout = u.noticeFeedbackAbout(n)
	if p := n.Progress; p != nil && !p.Running && !p.Started.IsZero() && n.Kind != core.PushKind {
		r.Took = func(gtx layout.Context) layout.Dimensions { return u.noticeTotal(gtx, n, b) }
	}
	if rows, _ := listOf(n); len(rows) > 0 {
		r.Rows = rows
		r.Close = func(gtx layout.Context) layout.Dimensions {
			if b.RunCloseY > 0 {
				return noticeXRoom(gtx)
			}
			return u.noticeX(gtx, b, id)
		}
	}
	switch n.Line {
	case core.NoticeLineFailed:
		r.Mark = asksheet.ResultWarn
	case core.NoticeLinePlain:
		r.Mark = asksheet.ResultNone
	case core.NoticeLineWaiting:
		r.Mark = asksheet.ResultWaiting
	}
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
		if a.Off != "" {
			r.Dots = append(r.Dots, asksheet.Item{ID: a.Label, Label: a.Label, Line: a.Off, Off: true})
			continue
		}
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
	u.noticeLineKeys(gtx, n, b, &r)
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
	if n.Kind == core.MarkdownSmartNoticeKind || n.Kind == core.LangServerNoticeKind && len(n.Actions) == 0 {
		return "Editor Settings…"
	}
	if _, ok := u.noticeSpace(n); !ok {
		return ""
	}
	switch n.Kind {
	case core.TeamNoticeKind, core.FilesWaitNoticeKind:
		return "Show…"
	case core.ReviewNoticeKind:
		return "Edit Pattern…"
	}
	if u.fileWaitsFor(n) {
		return core.WayReview
	}
	return "Space Settings…"
}

func (u *UI) fileWaitsFor(n core.Notice) bool {
	sp, ok := u.noticeSpace(n)
	return ok && n.Kind == core.CreateKind && u.state.StartStops(sp.ID) != nil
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
	_, words := listOf(n)
	return strings.ReplaceAll(words, "\n", " ")
}

func listOf(n core.Notice) (rows []string, words string) {
	body, _ := noticeFoot(n)
	if n.BodyList <= 0 {
		return nil, body
	}
	lines := strings.Split(body, "\n")
	k := min(n.BodyList, len(lines))
	return lines[:k], strings.Join(lines[k:], "\n")
}

func (u *UI) noticeX(gtx layout.Context, b *shipview.NoticeButtons, id string) layout.Dimensions {
	return layout.Inset{Left: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return u.IconButton(gtx, &b.Close, "notice-close:"+id, u.icons.Close, false, noticeXSize)
	})
}

func closeLine(n core.Notice) string {
	if !slices.ContainsFunc(n.Actions, func(a core.NoticeAction) bool {
		_, ok := a.Cmd.(core.ExpireParked)
		return ok
	}) {
		return ""
	}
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
	if a.Cmd == nil || a.Off != "" {
		return
	}
	if ask, ok := a.Cmd.(core.ConciergeType); ok {
		u.AskSuggested(n.Suggestion, ask)
		if u.SetUpWhy() == "" {
			u.sink.Push(core.DismissNotice{ID: n.ID})
		}
		return
	}
	u.suggestionActed(n, a)
	if hide, ok := a.Cmd.(core.SetNoticeHidden); ok {
		hide.ID = n.ID
		u.sink.Push(hide)
		return
	}
	if ask, ok := a.Cmd.(core.AskUpdateRemEnvNow); ok {
		u.AskUpdateRemEnvNow(ask.ID, n.ID)
		return
	}
	if _, ok := a.Cmd.(core.AskUpdateHelperNow); ok {
		u.AskUpdateHelperNow()
		return
	}
	if ask, ok := a.Cmd.(core.AskForceRolling); ok {
		u.AskForceRolling(ask.Place, ask.PaneID)
		return
	}
	if retry, ok := a.Cmd.(core.RetryRollingStarts); ok {
		u.sink.Push(retry)
		return
	}
	if run, ok := a.Cmd.(core.RunKeyAction); ok {
		u.sink.Push(core.DismissNotice{ID: n.ID})
		u.RunKeyAction(keymap.Action(run.Action))
		return
	}
	if ls, ok := a.Cmd.(core.LangServerAction); ok {
		u.sink.Push(core.DismissNotice{ID: n.ID})
		if u.LangSrc == nil {
			return
		}
		switch ls.Op {
		case core.LangServerInstall:
			u.LangSrc.InstallServer(ls.LangID)
		case core.LangServerRestart:
			u.LangSrc.RestartServer(ls.WorktreeID, ls.Path)
		case core.LangServerFix:
			u.LangSrc.GetRuntime(ls.WorktreeID, ls.Path)
		case core.LangServerShowLog:
			u.ShowServerLog(ls.WorktreeID, u.LangSrc.LangStatus(ls.WorktreeID, ls.Path))
		}
		return
	}
	if ask, ok := a.Cmd.(core.AskForcePush); ok {
		u.AskForcePush(ask, core.DismissNotice{ID: n.ID})
		return
	}
	if ask, ok := a.Cmd.(core.AskMergeWithAgent); ok {
		if sp, wt, ok := u.spaceWorktree(ask.WorktreeID); ok {
			f, _ := u.FreshnessOf(wt.ID)
			u.fixConflictsSheet(sp, wt, core.UpdateRef(f), ask.Rebase, ask.Ref)
		}
		return
	}
	if show, ok := a.Cmd.(core.FocusAgent); ok && n.Told != "" && show.ID == n.Told {
		u.RunCommand(a.Cmd)
		return
	}
	if ask, ok := a.Cmd.(core.AskFixConflicts); ok {
		u.askFixConflicts(n, ask)
		return
	}
	if _, ok := a.Cmd.(core.AskRemove); ok {
		u.sink.Push(a.Cmd)
		return
	}
	if signsIn(a.Cmd) {
		u.RunCommand(a.Cmd)
		return
	}
	u.sink.Push(core.DismissNotice{ID: n.ID})
	u.RunCommand(a.Cmd)
}

func besideAndPrimary(n core.Notice) bool {
	beside, other := false, false
	for _, act := range n.Actions {
		switch {
		case act.Beside:
			beside = true
		case !act.InDots && !act.Quiet && !act.Variant && act.Off == "":
			other = true
		}
	}
	return beside && other && !n.NoNotNow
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

func (u *UI) actionKey(act core.NoticeAction) string {
	if act.Key == "" {
		return ""
	}
	return u.Hint(keymap.Action(act.Key))
}

func (u *UI) sheetOf(n core.Notice, b *shipview.NoticeButtons) (a asksheet.Ask, yes, no int) {
	id := string(n.ID)
	a = asksheet.Ask{ID: "notice:" + id, Title: n.Title, Reason: n.Reason, By: n.ReasonBy, ReasonMono: n.ReasonBy != "", Close: true, Concierge: n.Kind == core.SuggestionKind, Who: noticeWho(n)}
	a.FeedbackAbout = u.noticeFeedbackAbout(n)
	body, foot := noticeFoot(n)
	if a.Reason == "" {
		a.Fact = strings.TrimSpace(body + "\n" + foot)
	}
	switch {
	case a.Reason != "":
		if a.ReasonMono {
			a.Words = u.noticeSaid(n, a.ID+":reason", a.By, a.Reason)
		} else {
			a.Words = u.noticeWords(n, a.ID+":reason", "“"+a.Reason+"”", a.Reason, theme.FontUI, theme.TextSize)
		}
		why := ""
		if a.ReasonMono {
			a.Title, why = splitFailure(n.Title)
		}
		if more := strings.TrimSpace(why + "\n" + strings.TrimSpace(body+"\n"+foot)); more != "" {
			a.Words = u.withBodyLine(a.Words, a.ID+":body", more)
		}
	case n.Kind == core.SuggestionKind:
		a.Words = u.suggestionWords(n, b, a.ID+":reason")
		if n.Caption != "" {
			a.Caption = u.suggestionCaption(n, b, a.ID+":caption")
		}
	case a.Fact != "":
		a.Words = u.noticeWords(n, a.ID+":reason", a.Fact, a.Fact, theme.FontUI, theme.TextSize)
	}
	if n.Ends != "" {
		a.Words = u.withEndsLine(a.Words, a.ID+":ends", n.Ends)
	}
	if !n.WasDue.IsZero() {
		a.Words = u.withDueLine(a.Words, a.ID+":due", core.WasDueWords(n.WasDue, u.now))
	}
	if w, st, ok := u.state.ToldAgent(n); ok {
		a.Words = u.withToldLine(a.Words, a.ID+":told", st, w.Told(st == core.Working))
	}
	for i, r := range n.Rows {
		a.Rows = append(a.Rows, asksheet.Row{ID: "r" + itoa(i), Kind: r.Kind, KindLost: r.Lost, Value: r.Value, Mono: r.Mono})
	}
	if rollingKeeps(n) {
		a.Words = u.rollingHead(n, a.ID)
		a.Rows = append(a.Rows, u.rollingRows(n, a.ID)...)
	}
	a.Body = u.failedBody(n, b, a.Rows)
	yes, no = -1, -1
	for i, act := range n.Actions {
		switch {
		case act.InDots || act.Quiet || act.Variant || act.Off != "" || act.Beside:
		case yes < 0 && !act.Plain:
			yes = i
		case no < 0 && act.Plain:
			no = i
		}
	}
	if yes < 0 && rollingKeeps(n) {
		yes = rollingYes(n)
	}
	even := false
	if yes < 0 && no >= 0 && n.Retry == nil && n.Told == "" && n.Actions[no].Line != "" {
		for i, act := range n.Actions {
			if i > no && act.Plain && act.Line != "" && !act.InDots && act.Off == "" {
				yes, even = i, true
				break
			}
		}
	}
	if yes < 0 && no >= 0 && n.Retry == nil && n.Told == "" {
		yes, no = no, -1
	}
	switch {
	case yes >= 0:
		act := n.Actions[yes]
		a.Yes = asksheet.Button{Label: act.Label, Kind: kit.ButtonPrimary, Count: act.Count, Off: act.Off, Chord: u.actionKey(act)}
		a.Lead = act.Lead
		if even {
			a.Yes.Kind = kit.ButtonPlain
		}
		if act.Danger {
			a.Yes.Kind = kit.ButtonDanger
		}
	case n.Retry != nil:
		a.Yes = asksheet.Button{Label: "Retry", Kind: kit.ButtonPrimary}
	case n.Open != nil && n.Kind != core.SuggestionKind:
		a.Yes = asksheet.Button{Label: openLabel(n), Kind: kit.ButtonPrimary}
	case core.OpensOverview(n.Kind) && u.settingsLabel(n) != "":
		a.Yes = asksheet.Button{Label: u.settingsLabel(n), Kind: kit.ButtonPrimary}
	}
	if comesBack(n, yes) {
		a.No = asksheet.Button{Label: "Not Now"}
		if n.Remind != nil {
			a.No.Label = core.NotNowLabel
		}
	}
	if no >= 0 {
		a.No = asksheet.Button{Label: n.Actions[no].Label, Chord: u.actionKey(n.Actions[no])}
	}
	if retryBeside(n, yes, no) {
		a.No = asksheet.Button{Label: "Try Again"}
	}
	if n.Remind != nil {
		a.Later, a.LaterItems = remindButton()
	}
	if rollingKeeps(n) {
		a.LaterOnNo, a.LaterItems = true, hideRemindItems()
	}
	if why := u.offerOff(n); why != "" && yes >= 0 {
		a.Yes.Off = why
		if a.Other.Label != "" {
			a.Other.Off = why
		}
	}
	for i, act := range n.Actions {
		switch {
		case i == yes || i == no:
		case act.Beside && !act.InDots && a.Other.Label == "":
			a.Other = asksheet.Button{Label: act.Label, Off: act.Off, OffUnder: act.Off != ""}
		case act.Off != "":
			a.Dots = append(a.Dots, asksheet.Item{ID: act.Label, Label: act.Label, Line: act.Off, Off: true})
		case act.Variant && yes >= 0:
			a.More = append(a.More, asksheet.Item{ID: act.Label, Label: act.Label})
		default:
			a.Dots = append(a.Dots, asksheet.Item{ID: act.Label, Label: act.Label, Danger: act.Danger})
		}
	}
	for _, act := range n.Actions {
		if act.Line != "" || act.Beside && !act.InDots && act.Off != "" {
			u := asksheet.Under{Label: act.Label, Line: act.Line}
			if act.Beside {
				u.Off = act.Off
			}
			a.Under = append(a.Under, u)
		}
	}
	if len(a.More) > 0 {
		a.More = append([]asksheet.Item{{ID: n.Actions[yes].Label, Label: n.Actions[yes].Label}}, a.More...)
	}
	if n.Retry != nil && yes >= 0 && !retryBeside(n, yes, no) {
		a.Dots = append(a.Dots, asksheet.Item{ID: "retry", Label: "Retry"})
	}
	if n.Open != nil && (yes >= 0 || n.Retry != nil) && n.Kind != core.SuggestionKind {
		label := n.OpenLabel
		if label == "" {
			label = "Open"
		}
		a.Dots = append(a.Dots, asksheet.Item{ID: "open", Label: label})
	}
	if label := u.settingsLabel(n); label != "" && a.Yes.Label != label {
		a.Dots = append(a.Dots, asksheet.Item{ID: "settings", Label: label})
	}
	if p := n.Progress; p != nil && p.Output != "" {
		label := "Show Output"
		if b.OutputShown(n) {
			label = "Hide Output"
		}
		a.Dots = append(a.Dots, asksheet.Item{ID: "output", Label: label})
		if noticeOutputOf(n).Open != nil {
			a.Dots = append(a.Dots, asksheet.Item{ID: "open-output", Label: "Open Output in a Tab"})
		}
	}
	if (no >= 0 && n.Actions[no].Label != "Not Now" || retryBeside(n, yes, no)) && comesBack(n, yes) {
		a.Dots = append(a.Dots, asksheet.Item{ID: "not-now", Label: "Not Now"})
	}
	if a.No.Label == "" && a.Other.Label == "" && a.Later.Label == "" && !comesBack(n, yes) {
		a.News = asksheet.NewsSaid
		if failedNotice(n) {
			a.News = asksheet.NewsFailed
		}
		if a.Yes.Kind == kit.ButtonPrimary {
			a.Yes.Kind = kit.ButtonPlain
		}
	}
	a.Failed = a.News == asksheet.NoNews && (secondRemoval(n) || !comesBack(n, yes)) && failedNotice(n)
	return a, yes, no
}

func failedNotice(n core.Notice) bool {
	if n.Retry != nil || n.Failure != nil || n.ReasonBy != "" || n.Line == core.NoticeLineFailed ||
		n.Kind == core.CreateKind || n.Progress != nil && n.Progress.Failed() {
		return true
	}
	title := strings.ToLower(n.Title)
	return slices.ContainsFunc([]string{"didn't", "couldn't", "could not", "can't", "refused", "failed"}, func(w string) bool { return strings.Contains(title, w) })
}

func (u *UI) failedBody(n core.Notice, b *shipview.NoticeButtons, rows []asksheet.Row) layout.Widget {
	p := n.Progress
	if p == nil {
		return nil
	}
	steps := p.Steps
	if !p.Failed() || n.Kind == core.PushKind || len(steps) == 1 && strings.Contains(n.Title, steps[0].Name) {
		steps = nil
	}
	shown := len(rows) == 0 && p.Output != "" && b.OutputShown(n)
	if len(steps) == 0 && !shown {
		return nil
	}
	return func(gtx layout.Context) layout.Dimensions {
		children := make([]layout.FlexChild, 0, len(steps)+2)
		for i, s := range steps {
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.failedStep(gtx, "notice:"+string(n.ID)+":row:step"+itoa(i), s)
			}))
		}
		if len(steps) > 0 && shown {
			children = append(children, kit.Vspace(theme.Pad))
		}
		if shown {
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.OutputBox(gtx, "notice-output-text:"+string(n.ID), noticeOutputOf(n), &b.Out)
			}))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	}
}

func (u *UI) failedStep(gtx layout.Context, id string, s core.ProgressStep) layout.Dimensions {
	mark, state, ink := kit.StepSkipped, "skipped", theme.TextDim
	switch s.State {
	case core.StepDone:
		mark, state, ink = kit.StepDone, "ran", theme.Text
	case core.StepFailed:
		mark, state, ink = kit.StepFailed, "failed", theme.Text
	}
	return u.Area(id, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: 3, Bottom: 3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(kit.LabelledBox(id+":mark:"+state, func(gtx layout.Context) layout.Dimensions { return kit.DrawStepMark(gtx, mark, kit.StepMarkSize) })),
				kit.Hspace(theme.Pad),
				layout.Rigid(u.Label(theme.FontUI, theme.TextSize, ink, s.Name).Layout),
				kit.Hspace(theme.Pad),
				layout.Flexed(1, u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, s.Sub).Layout),
			)
		})
	})(gtx)
}

func noticeWho(n core.Notice) string {
	switch by := strings.ToLower(n.ReasonBy); by {
	case "":
	case "gpg", "ssh":
		return "git"
	default:
		return by
	}
	if n.Kind == core.PushKind {
		return "git"
	}
	for _, w := range strings.FieldsFunc(strings.ToLower(n.Title), func(r rune) bool { return !unicode.IsLetter(r) }) {
		switch w {
		case "push", "pushed", "pull", "fetch", "commit", "commits", "rebase", "branch":
			return "git"
		case "docker", "container", "image":
			return "docker"
		case "github":
			return w
		}
		if core.AgentKind(w).BuiltIn() {
			return w
		}
	}
	return ""
}

var offers = map[string]bool{
	core.SuggestionKind: true, core.StarAskKind: true, core.RollingNoticeKind: true,
	core.RemEnvUpdateOfferKind: true, core.HelperUpdateKind: true, core.SignedOutKind: true,
	core.TeamNoticeKind: true, core.FilesWaitNoticeKind: true, core.RestartNoticeKind: true,
	core.InterruptedNoticeKind: true, core.RemEnvMainLeftKind: true,
}

func comesBack(n core.Notice, yes int) bool {
	switch {
	case n.NoNotNow:
		return false
	case n.Remind != nil, offers[n.Kind], secondRemoval(n):
		return true
	}
	return yes >= 0 && !failedNotice(n)
}

func secondRemoval(n core.Notice) bool {
	return slices.ContainsFunc(n.Actions, func(a core.NoticeAction) bool {
		_, terminal := a.Cmd.(core.RemoveInTerminal)
		return terminal && a.Beside
	})
}

func (u *UI) noticeSheet(gtx layout.Context, n core.Notice, b *shipview.NoticeButtons) layout.Dimensions {
	if rollingKeeps(n) {
		u.rollingRowPresses(gtx, n)
	}
	a, yes, no := u.sheetOf(n, b)
	u.noticeSheetKeys(gtx, n, b, &a)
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
		case n.Open != nil:
			u.noticeOpen(n)
		case core.OpensOverview(n.Kind):
			u.noticeDots(n, b, "settings")
		}
	case asksheet.PressNo:
		switch {
		case retryBeside(n, yes, no):
			u.sink.Push(core.DismissNotice{ID: n.ID})
			u.sink.Push(n.Retry)
		case no >= 0:
			u.noticeAction(n, n.Actions[no])
		default:
			u.noticeNotNow(n)
		}
	case asksheet.PressOther:
		if i := besideOf(n); i >= 0 && n.Actions[i].Off == "" {
			u.noticeAction(n, n.Actions[i])
		}
	case asksheet.PressClose:
		u.noticeNotNow(n)
	case asksheet.PressLater:
		u.remindLater(n, press.ID)
	case asksheet.PressMore, asksheet.PressDots:
		u.noticeDots(n, b, press.ID)
	}
	return dims
}

func rollingYes(n core.Notice) int {
	for i := len(n.Actions) - 1; i >= 0; i-- {
		if act := n.Actions[i]; !act.Plain && !act.Beside {
			return i
		}
	}
	return -1
}

func retryBeside(n core.Notice, yes, no int) bool {
	return n.RetryBeside && n.Retry != nil && yes >= 0 && no < 0
}

func besideOf(n core.Notice) int {
	for i, act := range n.Actions {
		if act.Beside && !act.InDots {
			return i
		}
	}
	return -1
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
	case "open-output":
		if open := noticeOutputOf(n).Open; open != nil {
			u.sink.Push(*open)
		}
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
	if n.Kind == core.LangServerNoticeKind {
		u.sink.Push(core.DismissNotice{ID: n.ID})
		u.OpenSettingsOn(uiview.PageEditor, "servers")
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
	case core.TeamNoticeKind, core.FilesWaitNoticeKind:
		u.OpenSpaceSettingsOn(sp, uiview.SpaceTabOverview)
	default:
		if u.fileWaitsFor(n) {
			u.OpenSpaceSettingsOn(sp, uiview.SpaceTabOverview)
			return
		}
		u.OpenSpaceSettings(sp)
	}
}

func (u *UI) noticeNotNow(n core.Notice) {
	if n.Kind == core.StarAskKind {
		u.CountUse(func(c *reportpb.Usage) { c.StarAsk.Later++ })
	}
	if n.Kind == core.RollingNoticeKind {
		u.closeRolling(n)
		return
	}
	if n.Remind != nil {
		u.sink.Push(core.RemindLater{Of: *n.Remind, When: core.RemindTomorrow, NoticeID: n.ID})
		return
	}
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
		if b.RunCloseY > 0 {
			return u.noticeFolded(gtx, n, b)
		}
		if rows, _ := listOf(n); len(rows) > 0 {
			return asksheet.ResultFrame(&u.Kit, gtx, u.Area("notice:"+string(n.ID), func(gtx layout.Context) layout.Dimensions {
				return u.noticeLine(gtx, n, b)
			}))
		}
		return asksheet.ResultFrame(&u.Kit, gtx, u.Area("notice:"+string(n.ID), func(gtx layout.Context) layout.Dimensions {
			xgtx := gtx
			xgtx.Constraints.Min = image.Point{}
			m := op.Record(gtx.Ops)
			x := u.noticeX(xgtx, b, string(n.ID))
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
		return asksheet.Frame(&u.Kit, gtx, u.sheetArea("notice:"+string(n.ID), func(gtx layout.Context) layout.Dimensions {
			return u.noticeSheet(gtx, n, b)
		}))
	}
	return u.Surface(gtx, gtx.Dp(theme.RadiusWindow), u.Area("notice:"+string(n.ID), func(gtx layout.Context) layout.Dimensions {
		return u.notice(gtx, n)
	}))
}

func (u *UI) noticeFolded(gtx layout.Context, n core.Notice, b *shipview.NoticeButtons) layout.Dimensions {
	return u.Surface(gtx, gtx.Dp(theme.RadiusWindow), u.Area("notice:"+string(n.ID), func(gtx layout.Context) layout.Dimensions {
		dims := asksheet.ResultPad(gtx, func(gtx layout.Context) layout.Dimensions {
			if rows, _ := listOf(n); len(rows) > 0 {
				return u.noticeLine(gtx, n, b)
			}
			room := noticeXRoom(gtx).Size
			gtx.Constraints.Max.X = max(gtx.Constraints.Max.X-room.X, 0)
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			line := u.noticeLine(gtx, n, b)
			return layout.Dimensions{Size: image.Pt(line.Size.X+room.X, max(line.Size.Y, room.Y))}
		})
		xgtx := gtx
		xgtx.Constraints.Min = image.Point{}
		defer op.Offset(image.Pt(dims.Size.X-gtx.Dp(noticePad.Right)-gtx.Dp(noticeXSize), b.RunCloseY)).Push(gtx.Ops).Pop()
		u.IconButton(xgtx, &b.Close, "notice-close:"+string(n.ID), u.icons.Close, false, noticeXSize)
		return dims
	}))
}

func noticeXRoom(gtx layout.Context) layout.Dimensions {
	return layout.Dimensions{Size: image.Pt(gtx.Dp(6)+gtx.Dp(noticeXSize), gtx.Dp(noticeXSize))}
}

const shortLine = unit.Dp(48)

func noticeLookWidth(gtx layout.Context, n core.Notice, own int) int {
	if n.Kind == core.RemEnvUpdateOfferKind || n.Kind == core.HelperUpdateKind {
		return max(own, gtx.Dp(windowview.NoticeUpdateWidth))
	}
	if besideAndPrimary(n) {
		return max(own, gtx.Dp(windowview.NoticeWideWidth))
	}
	if rollingKeeps(n) {
		return max(own, gtx.Dp(windowview.NoticeWidestWidth))
	}
	switch lookOf(n) {
	case lookBalloon:
		return own
	case lookLine:
		if n.BodyList > 0 {
			return gtx.Dp(windowview.NoticeWideWidth)
		}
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
	n = u.state.NoticeAsShown(n)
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
		case a.Other.Label:
			if label != "" {
				return []string{id + ":other"}
			}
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
		for _, it := range a.LaterItems {
			if it.Label == label {
				return []string{id + ":later", "menu:" + it.ID}
			}
		}
		return nil
	}
	return []string{"notice-action:" + string(n.ID) + ":" + label}
}

func splitFailure(title string) (what, why string) {
	what, why, ok := strings.Cut(title, ": ")
	if !ok || strings.TrimSpace(why) == "" {
		return title, ""
	}
	if !strings.HasPrefix(why, "origin ") {
		why = uiview.UpperFirst(why)
	}
	if !strings.HasSuffix(why, ".") {
		why += "."
	}
	return what, why
}

func (u *UI) withBodyLine(words layout.Widget, id, body string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontUI, theme.TextSize, theme.TextDim, body)
				l.MaxLines, l.LineHeightScale = 0, theme.Leading
				return u.Area(id, l.Layout)(gtx)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 6}.Layout(gtx, words)
			}))
	}
}

func (u *UI) withEndsLine(words layout.Widget, id, ends string) layout.Widget {
	line := func(gtx layout.Context) layout.Dimensions {
		l := u.Label(theme.FontUI, theme.TextSize, theme.Batch, ends)
		l.MaxLines, l.LineHeightScale = 0, theme.Leading
		return u.Area(id, l.Layout)(gtx)
	}
	if words == nil {
		return line
	}
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(words),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 4}.Layout(gtx, line)
			}))
	}
}

func (u *UI) withToldLine(words layout.Widget, id string, st core.Status, line string) layout.Widget {
	told := func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Top: 5, Right: 8}.Layout(gtx, u.DotWidget(st, false))
				}),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					l := u.Label(theme.FontUI, theme.TextSize, theme.Text, line)
					l.MaxLines, l.LineHeightScale = 0, theme.Leading
					return u.Area(id, l.Layout)(gtx)
				}),
			)
		})
	}
	if words == nil {
		return told
	}
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, layout.Rigid(words), layout.Rigid(told))
	}
}

func signsIn(cmd core.Command) bool {
	switch cmd.(type) {
	case core.SignInAgain, core.SignInPlan, core.SignInForStart:
		return true
	}
	return false
}

func (u *UI) noticeFeedbackAbout(n core.Notice) layout.Widget {
	if n.Failure == nil || !n.Failure.Kind.Bentos() {
		return nil
	}
	fl := *n.Failure
	return func(gtx layout.Context) layout.Dimensions { return u.FeedbackAbout(gtx, "notice:"+string(n.ID), fl) }
}

func (u *UI) sheetArea(id string, w layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		hang := image.Pt(gtx.Dp(12), 0)
		st := op.Offset(image.Pt(-hang.X, 0)).Push(gtx.Ops)
		dims := u.Area(id, func(gtx layout.Context) layout.Dimensions {
			in := op.Offset(hang).Push(gtx.Ops)
			d := w(gtx)
			in.Pop()
			d.Size = d.Size.Add(hang)
			return d
		})(gtx)
		st.Pop()
		dims.Size = dims.Size.Sub(hang)
		return dims
	}
}
