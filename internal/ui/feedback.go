package ui

import (
	"cmp"
	"image"
	"runtime"
	"slices"
	"strings"
	"time"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/analytics"
	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/settingsview"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type feedbackView struct {
	opened           bool
	bare             bool
	focus            bool
	leaveSettings    bool
	signedIn         bool
	pictures         []core.PostedFile
	problem          string
	picked           picking
	titlePaste       uiview.WritePreview
	rest             int
	headH            int
	facts            core.FeedbackFacts
	place            core.FeedbackPlace
	loaded, waited   bool
	title, text      widget.Editor
	preview          uiview.WritePreview
	rows, offered    []core.FeedbackRow
	rowUI, offeredUI []feedbackRowUI
	pushed           core.SetFeedbackDraft
	changed          time.Time
	dirty            bool
	typed            time.Time
	lastTitle        string
	searched         core.FeedbackSearched
	more             menus.Menu
	btn              feedbackButtons
	similar          [3]widget.Clickable
	moreSimilar      widget.Clickable
	reviewing        *core.FeedbackToReview
	drafted          *core.FeedbackToReview
	similarH         int
	continued        bool
	clipboarded      bool
	presses          int
	pressShown       time.Time
	caretIn          int
	seen             core.SetFeedbackDraft
	sinceOpened      time.Time
	posting          time.Time
	body             widget.List
}

const (
	caretNone = iota
	caretTitle
	caretText
)

type feedbackRowUI struct {
	tick, fold widget.Clickable
	open       bool
	box        widget.Editor
}

type feedbackButtons struct {
	more, close, choose, write, openIssue, window, discard, discardLine, post, signIn, cont, again, copyReport, notSecret widget.Clickable
	another, copyLink, openBento, openGitHub, done                                                                        widget.Clickable
}

const feedbackPressShows = 600 * time.Millisecond

func (u *UI) SetFeedbackSource(s uiview.FeedbackSource) { u.feedbackSrc = s }

func (u *UI) FeedbackOpen() bool {
	if tab, ok := u.state.ActiveTab(); ok {
		return tab.Kind() == core.PaneFeedback
	}
	return u.feedbackBare()
}

func (u *UI) feedbackBare() bool {
	_, ok := u.state.ActiveWorktree()
	return u.fb.bare && !ok
}

func (u *UI) OpenShareFeedback(place core.FeedbackPlace, facts func(*core.FeedbackFacts)) {
	f := u.feedbackFacts()
	if facts != nil {
		facts(&f)
	}
	u.openFeedbackWith(place, f, false)
}

func (u *UI) openFeedbackWith(place core.FeedbackPlace, f core.FeedbackFacts, fresh bool) {
	u.openFeedbackDrafted(place, f, fresh, nil)
}

func (u *UI) openFeedbackDrafted(place core.FeedbackPlace, f core.FeedbackFacts, fresh bool, drafted *core.FeedbackToReview) {
	v := &u.fb
	inFront := u.FeedbackOpen()
	if !fresh {
		u.pushFeedbackDraft()
	}
	waited := u.state.FeedbackWaits() && !fresh
	if inFront && v.loaded && !fresh {
		waited = v.waited
	}
	_, inWorktree := u.state.ActiveWorktree()
	*v = feedbackView{opened: true, bare: !inWorktree, facts: f, place: place, waited: waited, sinceOpened: u.now, reviewing: v.reviewing, drafted: drafted,
		signedIn: u.feedbackSignedIn(), leaveSettings: settingsview.SettingsWindow(u.dialog.kind) && !u.dialog.isDraft()}
	if v.signedIn && !inFront {
		u.fbWindow = true
	}
	v.title.SingleLine, v.title.Submit = true, true
	v.title.MaxLen = core.FeedbackTitleMax
	v.body.Axis = layout.Vertical
	u.sink.Push(core.OpenFeedback{Facts: f, Place: place, Fresh: fresh, Drafted: v.drafted})
	u.CountUse(func(c *reportpb.Usage) { c.App.Feedback.Opened++ })
	if u.feedbackSrc != nil {
		u.feedbackSrc.FeedbackOpened()
	}
	u.focusArea = uiview.AreaPane
	u.WakeAt(u.now)
}

func (u *UI) feedbackFacts() core.FeedbackFacts {
	f := core.FeedbackFacts{Release: u.crash.Release, Commit: u.crash.Commit, System: u.crash.System, Arch: cmp.Or(u.crash.Arch, runtime.GOARCH),
		Mac: cmp.Or(u.state.LocalOS, runtime.GOOS) == "darwin", Home: u.state.MacHome, Names: u.state.PrivateNames()}
	if tab, ok := u.state.ActiveTab(); ok {
		for i := range tab.Panes {
			f.Screen.Tab = append(f.Screen.Tab, tab.Panes[i].Kind)
		}
		f.Agent = u.state.FeedbackAgentOf(tab.Active().ID)
	}
	for id := uiview.TwSpaces; id < uiview.TwCount; id++ {
		if u.docks.shown(id) {
			f.Screen.Windows = append(f.Screen.Windows, toolWindows[id].title)
		}
	}
	if u.dialog != nil && u.dialog.kind != uiview.DialogNone {
		name := dialogNames[u.dialog.kind]
		if u.dialog.kind == uiview.DialogSettings {
			name += " › " + settingsPageName(u.Settings.Page)
		}
		f.Screen.Dialog = name
	}
	return f
}

func (u *UI) TakeFeedbackWindow() bool {
	take := u.fbWindow
	u.fbWindow = false
	return take
}

func (u *UI) tickFeedback() {
	v := &u.fb
	if v.leaveSettings {
		v.leaveSettings = false
		if settingsview.SettingsWindow(u.dialog.kind) {
			u.CloseDialog()
		}
	}
	if r := u.state.FeedbackReview; r != nil && v.reviewing != r {
		v.reviewing = r
		u.openFeedbackReview(*r)
	}
	if !u.FeedbackOpen() {
		u.pushFeedbackDraft()
	}
}

func (u *UI) closeFeedback() {
	v := &u.fb
	if u.state.FeedbackRun.Posted != nil {
		u.sink.Push(core.FeedbackDone{})
	} else {
		u.pushFeedbackDraft()
		u.sink.Push(core.CloseFeedback{})
	}
	*v = feedbackView{reviewing: v.reviewing}
	u.leaveField = true
}

func (u *UI) feedbackEscape() bool {
	if !u.feedbackBare() {
		return false
	}
	u.closeFeedback()
	return true
}

func (u *UI) feedbackDraftNow() core.SetFeedbackDraft {
	v := &u.fb
	d := core.SetFeedbackDraft{Title: v.title.Text(), Text: v.text.Text(), Rows: slices.Clone(v.rows), Offered: slices.Clone(v.offered), Pictures: slices.Clone(v.pictures), Caret: v.pushed.Caret}
	switch v.caretIn {
	case caretTitle:
		at, _ := v.title.Selection()
		d.Caret = core.FeedbackCaret{At: at}
	case caretText:
		at, _ := v.text.Selection()
		d.Caret = core.FeedbackCaret{InText: true, At: at}
	}
	return d
}

func (u *UI) pushFeedbackDraft() {
	v := &u.fb
	if !v.loaded || u.state.Feedback == nil {
		return
	}
	d := u.feedbackDraftNow()
	if feedbackSame(d, v.pushed) {
		v.dirty = false
		return
	}
	v.pushed, v.dirty = d, false
	u.sink.Push(d)
}

func feedbackSame(a, b core.SetFeedbackDraft) bool {
	return a.Title == b.Title && a.Text == b.Text && a.Caret == b.Caret && slices.Equal(a.Rows, b.Rows) && slices.Equal(a.Offered, b.Offered) && slices.Equal(a.Pictures, b.Pictures)
}

func (u *UI) loadFeedback(gtx layout.Context) {
	v := &u.fb
	d := u.state.Feedback
	if v.loaded || d == nil {
		return
	}
	v.loaded = true
	v.title.SetText(d.Title)
	v.text.SetText(d.Text)
	v.lastTitle = strings.TrimSpace(d.Title)
	v.rows, v.offered, v.pictures = slices.Clone(d.Rows), slices.Clone(d.Offered), slices.Clone(d.Pictures)
	v.rowUI, v.offeredUI = make([]feedbackRowUI, len(v.rows)), make([]feedbackRowUI, len(v.offered))
	v.preview.Preview = d.By != ""
	v.pushed = core.SetFeedbackDraft{Title: d.Title, Text: d.Text, Caret: d.Caret, Rows: slices.Clone(d.Rows), Offered: slices.Clone(d.Offered), Pictures: slices.Clone(d.Pictures)}
	v.seen = v.pushed
	ed := &v.title
	if d.Caret.InText {
		ed = &v.text
	}
	at := min(d.Caret.At, ed.Len())
	if d.Title == "" && d.Text == "" {
		ed, at = &v.title, 0
	}
	ed.SetCaret(at, at)
	v.caretIn = caretTitle
	if ed == &v.text {
		v.caretIn = caretText
	}
	v.focus = true
}

func (u *UI) focusFeedback(gtx layout.Context, form bool) {
	v := &u.fb
	if !v.focus {
		return
	}
	v.focus = false
	switch {
	case !form || v.preview.Preview:
		gtx.Execute(key.FocusCmd{Tag: &u.rootTag})
	case v.caretIn == caretText:
		gtx.Execute(key.FocusCmd{Tag: &v.text})
	default:
		gtx.Execute(key.FocusCmd{Tag: &v.title})
	}
}

func (u *UI) feedbackTick(gtx layout.Context) {
	v := &u.fb
	if !v.loaded {
		return
	}
	now := gtx.Now
	switch {
	case gtx.Source.Focused(&v.title):
		v.caretIn = caretTitle
	case gtx.Source.Focused(&v.text):
		v.caretIn = caretText
	}
	d := u.feedbackDraftNow()
	if !feedbackSame(d, v.seen) {
		v.seen, v.changed = d, now
	}
	v.dirty = !feedbackSame(d, v.pushed)
	if v.dirty {
		if at := v.changed.Add(core.FeedbackSaveAfter); !now.Before(at) {
			u.pushFeedbackDraft()
		} else {
			u.WakeAt(at)
		}
	}
	title := strings.TrimSpace(v.title.Text())
	if title != v.lastTitle {
		v.lastTitle, v.typed = title, now
	}
	if !u.feedbackSignedIn() || u.feedbackSrc == nil {
		return
	}
	due, wake := core.FeedbackSearchDue(now, v.typed, title, v.searched)
	switch {
	case due:
		v.searched = core.FeedbackSearched{Title: title, At: now}
		u.feedbackSrc.SearchFeedback(title)
	case !wake.IsZero():
		u.WakeAt(wake)
	}
}

func (u *UI) feedbackSignedIn() bool {
	return u.pulls != nil && u.pulls.GitHubAuth().LoggedIn
}

func (u *UI) feedbackLogin() string {
	if u.pulls == nil {
		return ""
	}
	return u.pulls.GitHubAuth().Login
}

func (u *UI) feedbackNow() core.FeedbackDraft {
	v := &u.fb
	d := u.feedbackDraftNow()
	draft := core.FeedbackDraft{Title: d.Title, Text: d.Text, Rows: d.Rows, Offered: d.Offered, Pictures: d.Pictures, Version: v.facts.Release}
	if s := u.state.Feedback; s != nil {
		draft.Place, draft.Version, draft.Window = s.Place, s.Version, s.Window
	}
	return draft
}

func (u *UI) feedbackIssue() (title, body string) {
	draft := u.feedbackNow()
	return core.FeedbackIssue(&draft, u.fb.facts.Release)
}

func (u *UI) feedbackPosted() (title, body string, files []core.PostedFile) {
	draft := u.feedbackNow()
	files = draft.Files()
	draft.Text = core.FeedbackTextWith(draft.Text, files)
	title, body = core.FeedbackIssue(&draft, u.fb.facts.Release)
	return title, body, files
}

func (u *UI) feedbackInBrowser() bool {
	draft := u.feedbackNow()
	return len(draft.Files()) > 0 && (u.feedbackSrc == nil || !u.feedbackSrc.FeedbackUploads())
}

func (u *UI) feedbackReport() string {
	title, body := u.feedbackIssue()
	return title + "\n\n" + body
}

func (u *UI) postFeedback() {
	v := &u.fb
	if u.state.FeedbackRun.Posting {
		v.presses++
		v.pressShown = u.now
		u.WakeAt(u.now.Add(feedbackPressShows))
		u.sink.Push(core.PostFeedback{Release: v.facts.Release})
		return
	}
	if u.feedbackPostWhy() != "" {
		return
	}
	u.pushFeedbackDraft()
	v.posting = u.now
	u.sink.Push(core.PostFeedback{Release: v.facts.Release})
}

func (u *UI) feedbackPostWhy() string {
	v := &u.fb
	if strings.TrimSpace(v.title.Text()) == "" {
		return "Write a title first"
	}
	if u.state.FeedbackRun.Secret != nil {
		return "Edit the key out, or press Not a Secret"
	}
	if u.feedbackTooLong() {
		return "GitHub takes no more in one issue"
	}
	if u.feedbackPictureBad() {
		return "Take out the picture that can't go"
	}
	return ""
}

func (u *UI) feedbackPictureBad() bool {
	if u.pulls == nil {
		return false
	}
	draft := u.feedbackNow()
	return slices.ContainsFunc(draft.Files(), func(f core.PostedFile) bool {
		pic, ok := u.pulls.AttachmentPicture("", f.Path)
		return ok && pic.Err != ""
	})
}

func (u *UI) continueOnGitHub() {
	v := &u.fb
	u.pushFeedbackDraft()
	title, body := u.feedbackIssue()
	u.openFeedbackLink(title, body)
	draft := u.feedbackNow()
	if files := draft.Files(); len(files) > 0 {
		paths := make([]string, len(files))
		for i, f := range files {
			paths[i] = f.Path
		}
		u.sink.Push(core.ShowInFinder{Paths: paths})
	}
	v.continued = true
	u.WakeAt(u.now)
}

func (u *UI) openFeedbackLink(title, body string) {
	link := core.FeedbackLinkOf(title, body)
	u.fb.clipboarded = link.Clipboard != ""
	if link.Clipboard != "" {
		u.pendingCopy = link.Clipboard
	}
	u.sink.Push(core.OpenURL{URL: link.URL})
}

func (u *UI) writeFeedbackOnGitHub() {
	u.pushFeedbackDraft()
	switch d := u.state.Feedback; {
	case u.fb.loaded && u.feedbackNowWaits():
		u.continueOnGitHub()
	case d.Waits():
		u.openFeedbackLink(core.FeedbackIssue(d, u.feedbackFacts().Release))
	default:
		u.openFeedbackLink("", "")
	}
}

func (u *UI) feedbackNowWaits() bool {
	d := u.feedbackNow()
	return d.Waits()
}

func (u *UI) discardFeedback() {
	u.pushFeedbackDraft()
	u.sink.Push(core.DiscardFeedback{})
	u.fb = feedbackView{reviewing: u.fb.reviewing}
	u.leaveField = true
}

func (u *UI) writeAnother() {
	place, facts := u.fb.place, u.fb.facts
	u.openFeedbackWith(place, facts, true)
}

func (u *UI) feedbackFrom() core.FeedbackFrom {
	switch u.actionHow {
	case analytics.FindAction:
		return core.FeedbackFromSearch
	case analytics.Menu:
		return core.FeedbackFromHelp
	case analytics.Click:
		return core.FeedbackFromIcon
	}
	return core.FeedbackFromKey
}

const feedbackWord = "Feedback"

const feedbackWordMin unit.Dp = 900

func (u *UI) feedbackButton(gtx layout.Context, c *kit.ActionClick, word bool) layout.Dimensions {
	waits := u.state.FeedbackWaits()
	tip := "Share Feedback"
	if waits {
		tip = "Share Feedback · a draft waits"
	}
	dims := u.ButtonTip(gtx, "btn:share-feedback", tip, c, keymap.ShareFeedback, kit.TipBelowEnd, func(gtx layout.Context) layout.Dimensions {
		if word {
			return u.WordIconButton(gtx, &c.Clickable, "btn:share-feedback", u.icons.Feedback, feedbackWord, u.FeedbackOpen(), 28)
		}
		return u.IconButton(gtx, &c.Clickable, "btn:share-feedback", u.icons.Feedback, u.FeedbackOpen(), 28)
	})
	if waits {
		d := gtx.Dp(7)
		at := image.Pt(min(dims.Size.X, gtx.Dp(28))-d-gtx.Dp(3), gtx.Dp(3))
		kit.FillRoundRectAt(gtx, image.Rectangle{Min: at, Max: at.Add(image.Pt(d, d))}, theme.Accent, d/2)
		kit.LabelledBox("btn:share-feedback:dot", func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{Size: image.Pt(1, 1)} })(gtx)
	}
	return dims
}

func (u *UI) toggleShareFeedback() {
	if !u.FeedbackOpen() {
		u.OpenShareFeedback(core.FeedbackPlace{From: core.FeedbackFromIcon}, nil)
		return
	}
	if u.feedbackBare() {
		u.closeFeedback()
		return
	}
	u.pushFeedbackDraft()
	if _, ok := u.state.NavNext(-1); ok {
		u.NavGo(core.NavigateBack{})
		return
	}
	if tab, ok := u.state.ActiveTab(); ok {
		u.CloseTab(tab)
	}
}

func (u *UI) feedbackIconMenu() []menus.MenuItem {
	return []menus.MenuItem{
		{Id: "share-feedback-hide", Label: "Hide", Action: func() {
			u.sink.Push(core.SetFeedbackIcon{Off: true, ByHand: true})
		}},
		{Id: "share-feedback-open", Label: "Share Feedback…", Of: keymap.ShareFeedback, Action: func() {
			u.OpenShareFeedback(core.FeedbackPlace{From: core.FeedbackFromIcon}, nil)
		}},
	}
}

const feedbackAboutWords = "Share Feedback About This…"

func (u *UI) FeedbackAbout(gtx layout.Context, id string, fl core.FeedbackFailure) layout.Dimensions {
	if !fl.Kind.Bentos() {
		return layout.Dimensions{}
	}
	if u.fbAbout == nil {
		u.fbAbout = map[string]*widget.Clickable{}
	}
	c := u.fbAbout[id]
	if c == nil {
		c = &widget.Clickable{}
		u.fbAbout[id] = c
	}
	if c.Clicked(gtx) {
		u.openFeedbackAbout(fl)
	}
	label := "feedback-about:" + id
	return u.TipWith(gtx, label, feedbackAboutWords, "", kit.TipAbove, func(gtx layout.Context) layout.Dimensions {
		return u.IconButton(gtx, c, label, u.icons.Feedback, false, 28)
	})
}

func (u *UI) FeedbackAboutDo(fl core.FeedbackFailure) func() {
	if !fl.Kind.Bentos() {
		return nil
	}
	return func() { u.openFeedbackAbout(fl) }
}

func (u *UI) openFeedbackAbout(fl core.FeedbackFailure) {
	u.OpenShareFeedback(core.FeedbackPlace{From: core.FeedbackFromFailure, Failure: fl.Kind}, func(f *core.FeedbackFacts) { f.WithFailure(fl) })
}

func (u *UI) OpenShareFeedbackFromHelp() {
	u.CountAction(keymap.ShareFeedback, analytics.Menu)
	u.OpenShareFeedback(core.FeedbackPlace{From: core.FeedbackFromHelp}, nil)
}

func (u *UI) openFeedbackReview(r core.FeedbackToReview) {
	f := u.feedbackFacts()
	if r.Pane != "" {
		f.Agent = u.state.FeedbackAgentOf(r.Pane)
	}
	u.openFeedbackDrafted(core.FeedbackPlace{From: core.FeedbackFromAgent, Agent: r.Agent}, f, false, &r)
}
