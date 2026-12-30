package ui

import (
	"fmt"
	"image"
	"image/color"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/filepick"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/codeview"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const partFeedback = "Share Feedback"

const feedbackID = "feedback"

const (
	feedbackPad        unit.Dp = kit.TabEdge
	feedbackMost       unit.Dp = 1180
	feedbackTwoColumns unit.Dp = 720
	feedbackRail       unit.Dp = 290
	feedbackRailWide   unit.Dp = 460
	feedbackRailFrom   unit.Dp = 1000
	feedbackGap        unit.Dp = 26
	feedbackTextMin    unit.Dp = 130
	feedbackBoxMost    unit.Dp = 220
	feedbackPicture    unit.Dp = 128
	feedbackNarrow     unit.Dp = 520
)

const feedbackCountFrom = core.FeedbackTitleMax - 40

func (u *UI) layoutFeedback(gtx layout.Context) layout.Dimensions {
	size := gtx.Constraints.Max
	gtx.Constraints.Min = size
	_, ok := u.part(gtx, partFeedback, func(gtx layout.Context) layout.Dimensions {
		return kit.LabelledBox(feedbackID, u.drawFeedback)(gtx)
	})
	if !ok {
		u.layoutCrashCard(gtx, partFeedback, &u.parts[partFeedback].card)
	}
	return layout.Dimensions{Size: size}
}

func (u *UI) drawFeedback(gtx layout.Context) layout.Dimensions {
	v := &u.fb
	if !v.opened {
		u.openFeedbackWith(core.FeedbackPlace{}, u.feedbackFacts(), false)
		u.fbWindow = false
	}
	u.loadFeedback(gtx)
	if u.feedbackPresses(gtx) {
		return layout.Dimensions{Size: gtx.Constraints.Max}
	}
	posted, signedIn := u.state.FeedbackRun.Posted != nil, u.feedbackSignedIn()
	if signedIn && !v.signedIn && u.feedbackSrc != nil {
		u.feedbackSrc.ReadFeedbackUploads()
		v.focus = true
	}
	v.signedIn = signedIn
	kit.Fill(gtx, theme.Bg)
	gtx = kit.OnPane(gtx)
	form := signedIn && !posted
	u.focusFeedback(gtx, form)
	switch {
	case posted:
		return u.feedbackPage(gtx, u.feedbackThanks)
	case !signedIn:
		return u.feedbackPage(gtx, u.feedbackSignedOut)
	}
	u.feedbackTick(gtx)
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Flexed(1, u.feedbackForm),
		layout.Rigid(u.feedbackFoot),
	)
}

func (u *UI) feedbackPage(gtx layout.Context, w layout.Widget) layout.Dimensions {
	return u.MaterialList(gtx, &u.fb.body, 1, func(gtx layout.Context, _ int) layout.Dimensions {
		gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(feedbackNarrow)+2*gtx.Dp(feedbackPad))
		return layout.Inset{Left: feedbackPad, Right: feedbackPad, Top: kit.TabTop, Bottom: kit.TabFoot}.Layout(gtx, w)
	})
}

func (u *UI) feedbackForm(gtx layout.Context) layout.Dimensions {
	v := &u.fb
	room := gtx.Constraints.Max
	return u.MaterialList(gtx, &v.body, 1, func(gtx layout.Context, _ int) layout.Dimensions {
		m := op.Record(gtx.Ops)
		g := gtx
		pad := gtx.Dp(feedbackPad)
		w := max(min(room.X, gtx.Dp(feedbackMost))-2*pad, 1)
		g.Constraints = layout.Constraints{Min: image.Pt(w, 0), Max: image.Pt(w, 1<<20)}
		two := w >= gtx.Dp(feedbackTwoColumns)
		text := max(room.Y-v.rest, gtx.Dp(feedbackTextMin))
		var left int
		dims := layout.Flex{Axis: layout.Vertical}.Layout(g,
			layout.Rigid(u.feedbackHead),
			kit.Vspace(12),
			layout.Rigid(u.feedbackPublic),
			kit.Vspace(16),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				write := func(gtx layout.Context) layout.Dimensions {
					d := u.feedbackWriting(gtx, text)
					left = d.Size.Y
					return d
				}
				if !two {
					d := layout.Flex{Axis: layout.Vertical}.Layout(gtx, layout.Rigid(write), kit.Vspace(18), layout.Rigid(u.feedbackRows))
					left = d.Size.Y
					return d
				}
				rail := feedbackRail
				if w >= gtx.Dp(feedbackRailFrom) && v.linesOpen() {
					rail = feedbackRailWide
				}
				return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
					layout.Flexed(1, write),
					kit.Hspace(feedbackGap),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X, gtx.Constraints.Max.X = gtx.Dp(rail), gtx.Dp(rail)
						return u.feedbackRows(gtx)
					}),
				)
			}),
		)
		call := m.Stop()
		top := gtx.Dp(kit.TabTop)
		rest := gtx.Dp(kit.TabTop+12+16+14) + v.headH + left - text
		if rest != v.rest {
			v.rest = rest
			u.WakeAt(gtx.Now)
		}
		defer op.Offset(image.Pt(pad, top)).Push(gtx.Ops).Pop()
		call.Add(gtx.Ops)
		return layout.Dimensions{Size: image.Pt(room.X, dims.Size.Y+top+gtx.Dp(14))}
	})
}

func (v *feedbackView) linesOpen() bool {
	open := func(r feedbackRowUI) bool { return r.open }
	return slices.ContainsFunc(v.rowUI, open) || slices.ContainsFunc(v.offeredUI, open)
}

func (u *UI) feedbackPublic(gtx layout.Context) layout.Dimensions {
	bold, rest := core.FeedbackPublicWords(u.feedbackLogin())
	d := kit.Group(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: 11, Bottom: 11, Left: 14, Right: 14}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Right: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return kit.SmallIconColour(gtx, kit.NamedIcon("globe"), 18, theme.TextDim)
					})
				}),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(u.feedbackSentence("public", bold, rest)),
						kit.Vspace(2),
						layout.Rigid(u.Area(feedbackID+":never", u.NoteColour(u.feedbackNever(), theme.TextDim))),
					)
				}),
				kit.Hspace(16),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.LinkSized(gtx, &u.fb.btn.write, feedbackID+":write-on-github", "Write It on GitHub ↗", theme.TextSizeNote)
				}),
			)
		})
	})
	u.fb.headH += d.Size.Y
	return d
}

func (u *UI) feedbackNever() string {
	if draft := u.feedbackNow(); u.feedbackSignedIn() && len(draft.Files()) > 0 {
		return "bento adds no names, prompts, terminals or code. A picture shows whatever is in it."
	}
	return "Never sent: space, repo, branch or file names, prompts, terminals, or code."
}

func (u *UI) feedbackSentence(id, bold, rest string) layout.Widget {
	title, text := feedbackTitled(bold, rest)
	return kit.LabelledBox(feedbackID+":line-"+id, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontUIBold, theme.TextSize, theme.Text, title)
				l.MaxLines, l.LineHeightScale = 0, theme.Leading
				return l.Layout(gtx)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if text == "" {
					return layout.Dimensions{}
				}
				return layout.Inset{Top: 1}.Layout(gtx, u.NoteColour(text, theme.Text))
			}),
		)
	})
}

func feedbackTitled(bold, rest string) (title, text string) {
	if strings.HasPrefix(rest, ",") {
		return bold + rest, ""
	}
	rest = strings.TrimSpace(rest)
	if word, _, _ := strings.Cut(rest, " "); strings.ContainsAny(word, "-0123456789…") {
		return strings.TrimSuffix(bold, ":"), rest
	}
	return strings.TrimSuffix(bold, ":"), uiview.UpperFirst(rest)
}

func (u *UI) feedbackPresses(gtx layout.Context) (ended bool) {
	v := &u.fb
	b := &v.btn
	run := u.state.FeedbackRun
	if b.close.Clicked(gtx) || b.done.Clicked(gtx) {
		u.closeFeedback()
		return true
	}
	if b.discard.Clicked(gtx) || b.discardLine.Clicked(gtx) {
		u.discardFeedback()
		return true
	}
	if b.another.Clicked(gtx) {
		u.writeAnother()
		return true
	}
	if b.post.Clicked(gtx) || b.again.Clicked(gtx) {
		u.postFeedback()
	}
	if cont, write := b.cont.Clicked(gtx), b.write.Clicked(gtx); cont || write {
		u.continueOnGitHub()
	}
	if b.openIssue.Clicked(gtx) {
		u.openFeedbackIssue()
	}
	if b.window.Clicked(gtx) {
		if d := u.state.Feedback; d != nil {
			u.sink.Push(core.TickFeedbackWindow{On: !d.Window.Ticked})
		}
	}
	u.feedbackPicked(gtx)
	if b.signIn.Clicked(gtx) {
		u.StartLogin()
	}
	if b.copyReport.Clicked(gtx) {
		u.pendingCopy = u.feedbackReport()
		u.WakeAt(gtx.Now)
	}
	if b.notSecret.Clicked(gtx) && run.Secret != nil {
		u.sink.Push(core.FeedbackNotASecret{Fingerprint: run.Secret.Fingerprint})
	}
	if p := run.Posted; p != nil {
		if b.copyLink.Clicked(gtx) {
			u.pendingCopy = p.URL
			u.WakeAt(gtx.Now)
		}
		if b.openBento.Clicked(gtx) {
			u.OpenLinkInBento(p.URL)
			u.closeFeedback()
			return true
		}
		if b.openGitHub.Clicked(gtx) {
			u.sink.Push(core.OpenURL{URL: p.URL})
		}
	}
	if u.feedbackSrc != nil {
		found, _, _ := u.feedbackSrc.SimilarIssues()
		for i := range v.similar {
			if v.similar[i].Clicked(gtx) && i < len(found.Issues) {
				u.OpenLinkInBento(found.Issues[i].URL)
			}
		}
		if v.moreSimilar.Clicked(gtx) {
			u.sink.Push(core.OpenURL{URL: feedbackSearchURL(v.searched.Title)})
		}
	}
	u.feedbackRowPresses(gtx, v.rows, v.rowUI)
	u.feedbackRowPresses(gtx, v.offered, v.offeredUI)
	if !u.feedbackSignedIn() {
		return false
	}
	u.GithubPasteTo(gtx, &v.title, &v.titlePaste, u.addFeedbackPicture)
	u.GithubPasteTo(gtx, &v.text, &v.preview, u.addFeedbackPicture)
	for _, p := range []*string{&v.titlePaste.Problem, &v.preview.Problem} {
		if *p != "" {
			v.problem, *p = *p, ""
		}
	}
	for {
		ev, ok := v.title.Update(gtx)
		if !ok {
			break
		}
		if _, ok := ev.(widget.SubmitEvent); ok {
			gtx.Execute(key.FocusCmd{Tag: &v.text})
		}
	}
	sent, _ := uiview.SubmitChord(gtx, &v.title)
	if s, _ := uiview.SubmitChord(gtx, &v.text); s || sent {
		u.feedbackPrimary()
	}
	return false
}

func (u *UI) feedbackPrimary() {
	run := u.state.FeedbackRun
	switch {
	case run.Failed != nil && run.Failed.Why == core.FeedbackSignInRefused:
		u.StartLogin()
	case run.Failed != nil && run.Failed.Why == core.FeedbackCantOpen:
		u.continueOnGitHub()
	case run.Failed != nil && run.Failed.Why == core.FeedbackNoAccess:
		u.pendingCopy = u.feedbackReport()
	case u.feedbackInBrowser():
		if u.feedbackPostWhy() == "" {
			u.continueOnGitHub()
		}
	default:
		u.postFeedback()
	}
}

func (u *UI) feedbackRowPresses(gtx layout.Context, rows []core.FeedbackRow, ui []feedbackRowUI) {
	for i := range rows {
		if i >= len(ui) {
			break
		}
		r := &ui[i]
		if r.tick.Clicked(gtx) {
			rows[i].Ticked = !rows[i].Ticked
		}
		if r.fold.Clicked(gtx) {
			r.open = !r.open
			if r.open && r.box.Text() != rows[i].Lines {
				r.box.SetText(rows[i].Lines)
			}
		}
		for {
			ev, ok := r.box.Update(gtx)
			if !ok {
				break
			}
			if _, ok := ev.(widget.ChangeEvent); ok && r.box.Text() != rows[i].Lines {
				rows[i].Lines, rows[i].Edited = r.box.Text(), true
			}
		}
	}
}

func feedbackSearchURL(title string) string {
	expr := forge.IssueSearchQuery(title)
	q := "is:issue is:open in:title"
	if expr != "" {
		q += " " + expr
	}
	return "https://github.com/" + core.FeedbackRepo + "/issues?q=" + url.QueryEscape(q)
}

func (u *UI) feedbackHead(gtx layout.Context) layout.Dimensions {
	v := &u.fb
	sub := "An issue on " + core.FeedbackRepo + "."
	if d := u.state.Feedback; d != nil && (v.waited || d.By != "") {
		sub = uiview.UpperFirst(d.FromWhen(gtx.Now)) + "."
	}
	d := kit.LabelledBox(feedbackID+":from", func(gtx layout.Context) layout.Dimensions {
		return u.TabHeadView(gtx, kit.TabHead{ID: feedbackID, Title: core.FeedbackTabTitle, Lead: sub, Actions: func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return v.more.MoreButton(&u.Menus, gtx, &v.btn.more, feedbackID+":more", kit.ButtonRegular, u.feedbackMoreMenu)
				}),
				layout.Rigid(u.feedbackClose),
			)
		}})
	})(gtx)
	v.headH = d.Size.Y
	return d
}

func (u *UI) feedbackClose(gtx layout.Context) layout.Dimensions {
	if !u.feedbackBare() {
		return layout.Dimensions{}
	}
	return u.TipWith(gtx, feedbackID+":close", "Close", "Esc", kit.TipBelowEnd, func(gtx layout.Context) layout.Dimensions {
		return u.IconButton(gtx, &u.fb.btn.close, feedbackID+":close", u.icons.Close, false, 24)
	})
}

func (u *UI) feedbackMoreMenu() []menus.MenuItem {
	return []menus.MenuItem{
		{Id: "feedback-copy-report", Label: "Copy Report", Action: func() {
			u.pendingCopy = u.feedbackReport()
		}},
		{Id: "feedback-write-on-github", Label: "Write It on GitHub ↗", Of: keymap.WriteFeedbackOnGitHub, Action: u.continueOnGitHub},
		u.feedbackIssuesItem(),
		{Id: "feedback-github-settings", Label: "Settings › GitHub…", Action: func() {
			u.OpenSettingsAt(uiview.PageGitHub)
		}},
	}
}

func (u *UI) feedbackIssuesItem() menus.MenuItem {
	login := u.feedbackLogin()
	why := ""
	if login == "" {
		why = "not signed in to GitHub"
	}
	return menus.MenuItem{Id: "feedback-issues", Label: core.FeedbackIssuesLabel(login), Action: func() {
		u.sink.Push(core.OpenURL{URL: core.FeedbackIssuesURL(login)})
	}}.Unless(why)
}

func (u *UI) feedbackWriting(gtx layout.Context, text int) layout.Dimensions {
	title, body, files := u.feedbackPosted()
	preview := "### " + strings.TrimSpace(title) + "\n\n" + body
	if strings.TrimSpace(title) == "" {
		preview = body
	}
	names, byName := make([]string, len(files)), map[string]string{}
	for i, f := range files {
		names[i], byName[f.Name] = f.Name, f.Path
	}
	defer u.WithPostFiles(feedbackID+":text:preview", codeview.PostFiles{Paths: names, Draw: func(gtx layout.Context, name string) layout.Dimensions {
		d, _ := u.PostFile(gtx, codeview.PostFileView{ID: feedbackID + ":previewed:" + name, Path: byName[name], Name: name})
		return d
	}})()
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.feedbackWriteOrPreview(gtx, preview, text) }),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if u.fb.preview.Preview {
				return layout.Dimensions{}
			}
			return u.feedbackPictures(gtx)
		}),
	)
}

func (u *UI) feedbackPictures(gtx layout.Context) layout.Dimensions {
	v := &u.fb
	remove := ""
	var ws []layout.Widget
	for _, f := range v.pictures {
		ws = append(ws, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(feedbackPicture))
			d, x := u.PostFile(gtx, codeview.PostFileView{ID: feedbackID + ":picture:" + f.Name, Path: f.Path, Name: f.Name, Removable: true})
			if x {
				remove = f.Name
			}
			return d
		})
	}
	why := "Not in this build"
	if u.picker != nil {
		why = u.picker.Why()
	}
	ws = append(ws,
		u.Area(feedbackID+":paste-hint", u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, keymap.Spell("Paste a screenshot with ⌘V, or")).Layout),
		func(gtx layout.Context) layout.Dimensions {
			if why != "" {
				return u.DisabledButton(gtx, feedbackID+":choose", "Choose File…", why)
			}
			return u.Button(gtx, &v.btn.choose, feedbackID+":choose", "Choose File…", false)
		})
	rows := []layout.FlexChild{
		kit.Vspace(10),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return uiview.FlowRowMiddle(gtx, 10, 8, ws...) }),
	}
	switch {
	case v.picked.waiting():
		rows = append(rows, kit.Vspace(6), layout.Rigid(u.Area(feedbackID+":choosing", u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, pickingWords("Choose File…")).Layout)))
	case u.picker != nil && why != "":
		rows = append(rows, kit.Vspace(6), layout.Rigid(u.Area(feedbackID+":choose-why", u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, why).Layout)))
	}
	if v.problem != "" {
		rows = append(rows, kit.Vspace(6), layout.Rigid(u.Area(feedbackID+":picture-problem", u.Label(theme.FontUI, theme.TextSizeNote, theme.Danger, v.problem).Layout)))
	}
	if !u.feedbackNowWaits() {
		rows = append(rows, kit.Vspace(8), layout.Rigid(u.Area(feedbackID+":agents", u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "An agent can draft it for you. Only you can post.").Layout)))
	}
	dims := layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
	if remove != "" {
		v.pictures = slices.DeleteFunc(slices.Clone(v.pictures), func(f core.PostedFile) bool { return f.Name == remove })
		v.problem = ""
		u.WakeAt(gtx.Now)
	}
	return dims
}

func (u *UI) addFeedbackPicture(path string, _ bool) {
	if u.feedbackSrc == nil {
		return
	}
	u.feedbackSrc.CheckFeedbackPicture(path, func(problem string) {
		v := &u.fb
		v.problem = problem
		if problem == "" {
			v.pictures = append(slices.Clone(v.pictures), core.PostedFile{Name: core.FeedbackPictureName(path, v.pictures), Path: path})
		}
		u.WakeAt(u.now)
	})
}

func (u *UI) feedbackPicked(gtx layout.Context) {
	v := &u.fb
	if v.btn.choose.Clicked(gtx) && u.picker != nil {
		stop, done := v.picked.start()
		u.picker.Pick(filepick.Request{Kind: filepick.File, Title: "A screenshot for your feedback", Button: "Add", Stop: stop}, done)
	}
	if !v.picked.waiting() {
		return
	}
	got, ok := v.picked.take()
	if !ok {
		u.WakeAt(gtx.Now.Add(100 * time.Millisecond))
		return
	}
	switch {
	case got.err != nil:
		v.problem = "The file panel didn't open: " + got.err.Error() + "."
	case got.path != "":
		u.addFeedbackPicture(got.path, false)
	}
}

func (u *UI) feedbackWriteOrPreview(gtx layout.Context, text string, height int) layout.Dimensions {
	wp := &u.fb.preview
	if wp.Tabs[0].Clicked(gtx) {
		wp.Preview = false
	}
	if wp.Tabs[1].Clicked(gtx) {
		wp.Preview = true
	}
	id := feedbackID + ":text"
	tabs, tabsH := record(gtx, func(gtx layout.Context) layout.Dimensions {
		on := 0
		if wp.Preview {
			on = 1
		}
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.SegmentedBar(gtx, id, []*widget.Clickable{&wp.Tabs[0], &wp.Tabs[1]}, []string{"Write", "Preview"}, []string{"write", "preview"}, on)
			}),
			layout.Flexed(1, layout.Spacer{}.Layout),
			layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "Markdown works here.").Layout),
		)
	})
	dims := layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, tabsH)}
		}),
		kit.Vspace(theme.Pad),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if !wp.Preview {
				return u.feedbackFields(gtx, height)
			}
			gtx.Constraints.Min.Y = height
			return u.Box(gtx, theme.BorderLight, theme.Bg, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return layout.Inset{}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					if strings.TrimSpace(text) == "" {
						return u.Label(theme.FontUI, theme.TextSize, theme.TextDim, "Nothing to preview").Layout(gtx)
					}
					return u.GithubPreview(gtx, uiview.NotePlace{}, id+":preview", text, func(link string) { u.sink.Push(core.OpenURL{URL: link}) })
				})
			})
		}),
	)
	tabs.Add(gtx.Ops)
	return dims
}

func (u *UI) feedbackFields(gtx layout.Context, height int) layout.Dimensions {
	v := &u.fb
	u.TextField(&v.title, uiview.AreaPane)
	u.TextField(&v.text, uiview.AreaPane)
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.Box(gtx, u.fieldBorder(gtx, &v.title), kit.WellFill(gtx), func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						es := u.Editor(&v.title, "Title")
						es.Font, es.TextSize, es.Color, es.HintColor, es.SelectionColor = theme.FontUI, theme.TextSize, theme.Text, theme.TextFaint, theme.TextSelection
						return u.Area(feedbackID+":field-title", es.Layout)(gtx)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						n := utf8.RuneCountInString(v.title.Text())
						if n < feedbackCountFrom {
							return layout.Dimensions{}
						}
						c := theme.TextDim
						if n >= core.FeedbackTitleMax {
							c = uiview.SbAmber()
						}
						return layout.Inset{Left: 8}.Layout(gtx, kit.LabelledBox(feedbackID+":title-count", u.Label(theme.FontUI, theme.TextSizeSmall, c, fmt.Sprintf("%d/%d", n, core.FeedbackTitleMax)).Layout))
					}),
				)
			})
		}),
		layout.Rigid(u.feedbackSimilar),
		kit.Vspace(8),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.Y, gtx.Constraints.Max.Y = height, height
			return u.Box(gtx, u.fieldBorder(gtx, &v.text), kit.WellFill(gtx), func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				es := u.Editor(&v.text, "What went wrong, what's confusing, or what you wish bento did")
				es.Font, es.TextSize, es.Color, es.HintColor, es.SelectionColor = theme.FontUI, theme.TextSize, theme.Text, theme.TextFaint, theme.TextSelection
				return u.Area(feedbackID+":field-text", es.Layout)(gtx)
			})
		}),
	)
}

func (u *UI) fieldBorder(gtx layout.Context, ed *widget.Editor) color.NRGBA {
	if gtx.Source.Focused(ed) {
		return theme.Accent
	}
	return theme.BorderLight
}

func (u *UI) feedbackSimilar(gtx layout.Context) layout.Dimensions {
	v := &u.fb
	if u.feedbackSrc == nil || !u.feedbackSignedIn() {
		return layout.Dimensions{}
	}
	found, searching, shown := u.feedbackSrc.SimilarIssues()
	if !shown {
		return layout.Dimensions{}
	}
	rows := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(kit.LabelledBox(feedbackID+":similar", u.Label(theme.FontUIMedium, theme.TextSizeNote, theme.TextDim, "Similar issues").Layout)),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if !searching {
						return layout.Dimensions{}
					}
					return layout.Inset{Left: 8}.Layout(gtx, kit.LabelledBox(feedbackID+":similar-searching", u.Loader(theme.TextDim, uiview.LoaderSmall)))
				}),
				layout.Flexed(1, layout.Spacer{}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					more := found.Total - len(found.Issues)
					if more <= 0 {
						return layout.Dimensions{}
					}
					return u.Link(gtx, &v.moreSimilar, feedbackID+":similar-more", fmt.Sprintf("%d more on GitHub ↗", more))
				}),
			)
		}),
	}
	if len(found.Issues) == 0 {
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 4}.Layout(gtx, kit.LabelledBox(feedbackID+":similar-none", u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "Nothing similar now.").Layout))
		}))
	}
	number := 0
	for _, is := range found.Issues {
		number = max(number, u.TextWidth(gtx, theme.FontUI, theme.TextSizeNote, fmt.Sprintf("#%d", is.Number)))
	}
	for i, is := range found.Issues {
		if i >= len(v.similar) {
			break
		}
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.feedbackSimilarRow(gtx, &v.similar[i], number, is, gtx.Now)
		}))
	}
	dims := layout.Inset{Top: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.Y = v.similarH
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
	})
	v.similarH = max(v.similarH, dims.Size.Y-gtx.Dp(10))
	return dims
}

func (u *UI) feedbackSimilarRow(gtx layout.Context, c *widget.Clickable, number int, is forge.IssueSummary, now time.Time) layout.Dimensions {
	id := fmt.Sprintf("%s:similar:%d", feedbackID, is.Number)
	return c.Layout(gtx, kit.LabelledBox(id, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: 3, Bottom: 3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			title := theme.Text
			if c.Hovered() {
				title = theme.Accent
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					d := gtx.Dp(8)
					kit.FillRoundRect(gtx, image.Pt(d, d), theme.PROpen, d/2)
					return layout.Dimensions{Size: image.Pt(d, d)}
				}),
				kit.Hspace(8),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = number
					return u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, fmt.Sprintf("#%d", is.Number)).Layout(gtx)
				}),
				kit.Hspace(6),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					l := u.Label(theme.FontUI, theme.TextSizeNote, title, is.Title)
					l.MaxLines, l.Truncator = 1, "…"
					return l.Layout(gtx)
				}),
				kit.Hspace(8),
				layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, similarFacts(is, now)).Layout),
			)
		})
	}))
}

func similarFacts(is forge.IssueSummary, now time.Time) string {
	comments := fmt.Sprintf("%d comments", is.Comments)
	if is.Comments == 1 {
		comments = "1 comment"
	}
	at := is.Updated
	if at.IsZero() {
		at = is.Created
	}
	if at.IsZero() {
		return comments
	}
	return comments + ", " + agoWords(now.Sub(at), at)
}

func agoWords(d time.Duration, at time.Time) string {
	switch days := int(d.Hours() / 24); {
	case days <= 0:
		return "today"
	case days == 1:
		return "yesterday"
	case days < 14:
		return fmt.Sprintf("%d days ago", days)
	}
	return at.Format("Jan 2")
}

func (u *UI) feedbackRows(gtx layout.Context) layout.Dimensions {
	head := "Included"
	if !u.feedbackSignedIn() {
		head = "Included in the new issue"
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(kit.LabelledBox(feedbackID+":sent", u.Label(theme.FontUIBold, theme.TextSize, theme.Text, head).Layout)),
		kit.Vspace(kit.TabSectionFoot),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return kit.Group(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 8, Bottom: 8, Left: 14, Right: 14}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx, u.feedbackRowList()...)
				})
			})
		}),
	)
}

func (u *UI) feedbackRowList() []layout.FlexChild {
	v := &u.fb
	var children []layout.FlexChild
	began := ""
	if d := u.state.Feedback; d != nil {
		began = d.Version
	}
	shown := core.FeedbackRowsNow(v.rows, began, v.facts.Release)
	for i := range v.rows {
		if i >= len(v.rowUI) {
			break
		}
		r, ui := shown[i], &v.rowUI[i]
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.feedbackRow(gtx, fmt.Sprintf("%s:row:%s", feedbackID, r.Kind), r, ui)
		}))
	}
	if d := u.state.Feedback; d != nil && d.Window.Path != "" && u.feedbackSignedIn() {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.feedbackWindowRow(gtx, d.Window) }))
	}
	if len(v.offered) == 0 {
		return children
	}
	children = append(children, kit.Vspace(8), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return uiview.FlowRow(gtx, 4, 0,
			kit.LabelledBox(feedbackID+":offered", u.Label(theme.FontUIMedium, theme.TextSizeNote, theme.TextDim, "From where you are now").Layout),
			u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "(not added until you tick it)").Layout,
		)
	}))
	for i := range v.offered {
		if i >= len(v.offeredUI) {
			break
		}
		r, ui := v.offered[i], &v.offeredUI[i]
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.feedbackRow(gtx, fmt.Sprintf("%s:offered:%s", feedbackID, r.Kind), r, ui)
		}))
	}
	return children
}

const feedbackRowIn unit.Dp = 24

func (u *UI) feedbackWords(id string, size unit.Sp, words string) layout.Widget {
	l := u.Label(theme.FontUI, size, theme.TextDim, words)
	l.MaxLines, l.LineHeightScale = 0, theme.Leading
	return kit.LabelledBox(id, l.Layout)
}

func (u *UI) feedbackTicked(gtx layout.Context, c *widget.Clickable, id, name string, on bool, under ...layout.Widget) layout.Dimensions {
	children := []layout.FlexChild{layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return u.TickBox(c, id+":tick", on, kit.Words(kit.LabelledBox(id, u.Label(theme.FontUI, theme.TextSize, theme.Text, name).Layout))).Layout(gtx)
	})}
	for _, w := range under {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: feedbackRowIn}.Layout(gtx, w)
		}))
	}
	return layout.Inset{Top: 4, Bottom: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})
}

func (u *UI) feedbackWindowRow(gtx layout.Context, w core.FeedbackWindow) layout.Dimensions {
	id := feedbackID + ":window"
	return u.feedbackTicked(gtx, &u.fb.btn.window, id, "bento as it was at "+w.At.In(gtx.Now.Location()).Format("15:04"), w.Ticked,
		u.feedbackWords(id+":words", theme.TextSizeNote, "A picture of this window. It shows names and code."),
		func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(feedbackPicture)*3/2)
				d, _ := u.PostFile(gtx, codeview.PostFileView{ID: id + ":picture", Path: w.Path, Name: core.FeedbackWindowFile})
				return d
			})
		})
}

func (u *UI) feedbackRow(gtx layout.Context, id string, r core.FeedbackRow, ui *feedbackRowUI) layout.Dimensions {
	var under []layout.Widget
	if r.Words != "" {
		under = append(under, u.feedbackWords(id+":words", theme.TextSizeNote, r.Words))
	}
	if r.Long() {
		under = append(under, func(gtx layout.Context) layout.Dimensions {
			word := fmt.Sprintf("%d lines ›", r.LineCount())
			if r.LineCount() == 1 {
				word = "1 line ›"
			}
			if ui.open {
				word = "Hide"
			}
			return u.LinkSized(gtx, &ui.fold, id+":fold", word, theme.TextSizeNote)
		})
	}
	if ui.open && r.Long() {
		under = append(under, func(gtx layout.Context) layout.Dimensions {
			u.TextField(&ui.box, uiview.AreaPane)
			gtx.Constraints.Max.Y = min(gtx.Constraints.Max.Y, gtx.Dp(feedbackBoxMost))
			return layout.Inset{Top: 2, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.Box(gtx, u.fieldBorder(gtx, &ui.box), theme.Bg, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					es := u.Editor(&ui.box, "")
					es.Font, es.TextSize, es.Color, es.SelectionColor = theme.FontMono, theme.TextSizeNote, theme.Text, theme.TextSelection
					es.LineHeightScale = theme.Leading
					return u.Area(id+":box", es.Layout)(gtx)
				})
			})
		})
	}
	return u.feedbackTicked(gtx, &ui.tick, id, r.Name, r.Ticked, under...)
}

func (u *UI) feedbackFoot(gtx layout.Context) layout.Dimensions {
	v := &u.fb
	var lines []layout.FlexChild
	line := func(w layout.Widget) {
		if len(lines) > 0 {
			lines = append(lines, kit.Vspace(6))
		}
		lines = append(lines, layout.Rigid(w))
	}
	if v.continued {
		line(u.feedbackAfterContinue)
	}
	if v.clipboarded {
		line(u.feedbackClipboard)
	}
	if why := u.feedbackSrc; why != nil && u.state.FeedbackWaits() {
		if unsaved := why.StateUnsaved(); unsaved != "" {
			line(u.feedbackNotice("unsaved", "This draft isn't saved:", " bento couldn't write its state ("+unsaved+"). Copy Report, in ⋯, takes it.", "", nil))
		}
	}
	if main := u.feedbackMainLine(); main != nil {
		line(main)
	}
	if len(lines) > 0 {
		lines = append(lines, kit.Vspace(10))
	}
	return layout.Inset{Left: feedbackPad, Right: feedbackPad, Top: 10, Bottom: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		kit.FillRectAt(gtx, image.Rect(-gtx.Dp(feedbackPad), -gtx.Dp(10), gtx.Constraints.Max.X+gtx.Dp(feedbackPad), -gtx.Dp(10)+1), theme.BorderLight)
		gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(feedbackMost-2*feedbackPad))
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, append(lines, layout.Rigid(u.feedbackButtons))...)
	})
}

func (u *UI) feedbackNotice(id, bold, rest, said string, actions layout.Widget) layout.Widget {
	title, text := feedbackTitled(bold, rest)
	return kit.LabelledBox(feedbackID+":line-"+id, func(gtx layout.Context) layout.Dimensions {
		return u.NoticeView(gtx, kit.Notice{ID: feedbackID + ":notice-" + id, Kind: kit.NoticeBad, Title: title, Text: text, Raw: said, Actions: actions})
	})
}

func (u *UI) feedbackAfterContinue(gtx layout.Context) layout.Dimensions {
	v := &u.fb
	return kit.LabelledBox(feedbackID+":line-continued", func(gtx layout.Context) layout.Dimensions {
		return uiview.FlowRow(gtx, 4, 2,
			u.Label(theme.FontUI, theme.TextSizeNote, theme.Text, "Posted on GitHub?").Layout,
			func(gtx layout.Context) layout.Dimensions {
				return u.LinkSized(gtx, &v.btn.discardLine, feedbackID+":line-discard", "Discard Draft.", theme.TextSizeNote)
			},
		)
	})(gtx)
}

func (u *UI) feedbackClipboard(gtx layout.Context) layout.Dimensions {
	return u.feedbackLine("clipboard", u.icons.Copies, theme.TextDim, "The text is on your clipboard:", " it's too long for a link. Paste it into the issue.")(gtx)
}

func (u *UI) feedbackMainLine() layout.Widget {
	run := u.state.FeedbackRun
	switch {
	case run.Failed != nil:
		said := ""
		if run.Failed.Said != "" {
			said = "GitHub said: " + run.Failed.Said
		}
		return u.feedbackNotice("failed", run.Failed.Bold, run.Failed.Rest, said, nil)
	case run.Secret != nil:
		bold, rest := run.Secret.Words()
		return u.feedbackNotice("secret", bold, rest, "", func(gtx layout.Context) layout.Dimensions {
			return u.Button(gtx, &u.fb.btn.notSecret, feedbackID+":not-secret", "Not a Secret", false)
		})
	}
	title, body, files := u.feedbackPosted()
	if bold, rest := core.FeedbackTooLong(title, body); bold != "" {
		return u.feedbackNotice("too-long", bold, rest, "", nil)
	}
	if !u.feedbackInBrowser() {
		return nil
	}
	if len(files) == 1 {
		return u.feedbackLine("browser", u.icons.Page, theme.TextDim, "GitHub takes this picture in your browser.", " bento opens the report filled in and shows you the file, to drag in.")
	}
	return u.feedbackLine("browser", u.icons.Page, theme.TextDim, "GitHub takes these pictures in your browser.", " bento opens the report filled in and shows you the files, to drag in.")
}

func (u *UI) feedbackLine(id string, ic *widget.Icon, ink color.NRGBA, bold, rest string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 1, Right: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return kit.SmallIconColour(gtx, ic, 16, ink)
				})
			}),
			layout.Flexed(1, u.feedbackSentence(id, bold, rest)),
		)
	}
}

const feedbackPostLabel = "Post Publicly"

func (u *UI) feedbackButtons(gtx layout.Context) layout.Dimensions {
	v := &u.fb
	b := &v.btn
	run := u.state.FeedbackRun
	draft := u.feedbackNowWaits()
	var left, right []layout.FlexChild
	gap := kit.Hspace(theme.Pad)
	btn := func(c *widget.Clickable, id, label string, primary bool) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.Button(gtx, c, feedbackID+":"+id, label, primary)
		})
	}
	keyed := func(c *widget.Clickable, id, label string) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.ButtonWith(gtx, c, feedbackID+":"+id, kit.ButtonPrimary, kit.ButtonRegular, func(ink color.NRGBA) layout.Widget {
				return func(gtx layout.Context) layout.Dimensions {
					faint := ink
					faint.A = 0xb0
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
						layout.Rigid(u.Label(theme.FontUIMedium, theme.TextSize, ink, label).Layout),
						kit.Hspace(6),
						layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, faint, uiview.SubmitHint()).Layout),
					)
				}
			})
		})
	}
	if draft && !run.Posting {
		left = append(left, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.ButtonWith(gtx, &b.discard, feedbackID+":discard", kit.ButtonPlain, kit.ButtonRegular, func(ink color.NRGBA) layout.Widget {
				return func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions { return kit.SmallIconColour(gtx, u.icons.Trash, 15, ink) }),
						kit.Hspace(5),
						layout.Rigid(u.Label(theme.FontUIMedium, theme.TextSize, ink, "Discard Draft").Layout),
					)
				}
			})
		}))
	}
	switch {
	case run.Posting:
		right = append(right, layout.Rigid(u.feedbackPosting))
	case run.Failed != nil:
		switch run.Failed.Why {
		case core.FeedbackSignInRefused:
			right = append(right, btn(&b.cont, "continue", "Continue on GitHub ↗", false), gap, btn(&b.signIn, "sign-in", core.GitHubSignInLabel, true))
		case core.FeedbackCantOpen:
			right = append(right, keyed(&b.cont, "continue", "Continue on GitHub ↗"))
		case core.FeedbackNoAccess:
			right = append(right, btn(&b.copyReport, "copy-report", "Copy Report", true))
		default:
			right = append(right, btn(&b.cont, "continue", "Continue on GitHub ↗", false), gap, keyed(&b.again, "try-again", "Try Again"))
		}
	case u.feedbackInBrowser():
		if why := u.feedbackPostWhy(); why != "" {
			right = append(right, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.DisabledButton(gtx, feedbackID+":continue", "Continue on GitHub ↗", why)
			}))
		} else {
			right = append(right, keyed(&b.cont, "continue", "Continue on GitHub ↗"))
		}
	default:
		if why := u.feedbackPostWhy(); why != "" {
			right = append(right, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.DisabledButton(gtx, feedbackID+":post", feedbackPostLabel, why)
			}))
		} else {
			right = append(right, keyed(&b.post, "post", feedbackPostLabel))
		}
	}
	row := append(left, layout.Flexed(1, layout.Spacer{}.Layout))
	row = append(row, right...)
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, row...)
}

func (u *UI) feedbackPosting(gtx layout.Context) layout.Dimensions {
	v := &u.fb
	words := "Posting…"
	if w := u.ShortLoad(gtx, feedbackID+":posting", kit.Load{What: "GitHub is opening the issue on " + core.FeedbackRepo, Op: "post feedback", Place: "GitHub", Since: v.posting}); w != "" {
		words = "Posting… " + w
	}
	pressed := !v.pressShown.IsZero() && gtx.Now.Sub(v.pressShown) < feedbackPressShows
	return u.ButtonWith(gtx, &v.btn.post, feedbackID+":posting", kit.ButtonPrimary, kit.ButtonRegular, func(ink color.NRGBA) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			if pressed {
				ink.A = 0x90
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(u.Loader(ink, uiview.LoaderRegular)),
				kit.Hspace(6),
				layout.Rigid(u.Label(theme.FontUIMedium, theme.TextSize, ink, words).Layout),
			)
		}
	})
}

func (u *UI) feedbackThanks(gtx layout.Context) layout.Dimensions {
	b := &u.fb.btn
	p := u.state.FeedbackRun.Posted
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(kit.LabelledBox(feedbackID+":thanks", func(gtx layout.Context) layout.Dimensions {
			return kit.LabelBox(gtx, feedbackID+":line-posted", func(gtx layout.Context) layout.Dimensions {
				return u.TabHeadView(gtx, kit.TabHead{ID: feedbackID, Title: "Thank you.", Lead: fmt.Sprintf("Posted as #%d on %s: “%s”.", p.Number, core.FeedbackRepo, p.Title)})
			})
		})),
		kit.Vspace(10),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.LinkSized(gtx, &b.openGitHub, feedbackID+":open", "Open on GitHub ↗", theme.TextSize)
				}),
				kit.Hspace(16),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.SmallButton(gtx, &b.copyLink, feedbackID+":copy-link", "Copy Link", false)
				}),
			)
		}),
		kit.Vspace(18),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.Button(gtx, &b.openBento, feedbackID+":open-bento", fmt.Sprintf("Open #%d in bento", p.Number), false)
				}),
				kit.Hspace(theme.Pad),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.Button(gtx, &b.another, feedbackID+":another", "Write Another", false)
				}),
				kit.Hspace(theme.Pad),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.Button(gtx, &b.done, feedbackID+":done", "Done", false)
				}),
			)
		}),
	)
}

func record(gtx layout.Context, w layout.Widget) (op.CallOp, int) {
	m := op.Record(gtx.Ops)
	d := w(gtx)
	return m.Stop(), d.Size.Y
}

func (u *UI) feedbackTooLong() bool {
	title, body, _ := u.feedbackPosted()
	bold, _ := core.FeedbackTooLong(title, body)
	return bold != ""
}
