package ui

import (
	"fmt"
	"image"
	"image/color"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const partFeedback = "Share Feedback"

const feedbackID = "feedback"

const (
	feedbackPad      unit.Dp = 14
	feedbackTextMin  unit.Dp = 92
	feedbackTextMost unit.Dp = 220
	feedbackBoxMost  unit.Dp = 180
	feedbackRowName  unit.Dp = 124
)

const feedbackCountFrom = core.FeedbackTitleMax - 40

func (u *UI) layoutFeedback(gtx layout.Context) {
	v := &u.fb
	if r := u.state.FeedbackReview; r != nil && v.reviewing != r {
		v.reviewing = r
		u.openFeedbackReview(*r)
	}
	if !v.open {
		return
	}
	_, ok := u.part(gtx, partFeedback, func(gtx layout.Context) layout.Dimensions {
		u.drawFeedback(gtx)
		return layout.Dimensions{}
	})
	if ok || !v.open {
		return
	}
	r := v.frame.drawn
	if r.Empty() {
		r = v.frame.place(gtx, gtx.Constraints.Max, gtx.Dp(feedbackWidth), gtx.Dp(320))
	}
	r.Max.Y = max(r.Max.Y, r.Min.Y+gtx.Dp(300))
	defer op.Offset(r.Min).Push(gtx.Ops).Pop()
	g := gtx
	g.Constraints = layout.Exact(r.Size())
	u.Surface(g, gtx.Dp(theme.Radius), func(gtx layout.Context) layout.Dimensions {
		return u.layoutCrashCard(gtx, partFeedback, &u.parts[partFeedback].card)
	})
}

func (u *UI) drawFeedback(gtx layout.Context) {
	v := &u.fb
	v.frame.input(gtx)
	u.loadFeedback(gtx)
	u.feedbackPresses(gtx)
	if !v.open {
		return
	}
	u.feedbackTick(gtx)
	room := gtx.Constraints.Max
	m := gtx.Dp(feedbackMargin)
	w := min(gtx.Dp(feedbackWidth), room.X-2*m)
	w = max(w, min(gtx.Dp(feedbackMinWidth), room.X-2*m), 1)
	g := gtx
	g.Constraints = layout.Constraints{Min: image.Pt(w, 0), Max: image.Pt(w, room.Y)}
	head, headH := record(g, u.feedbackHead)
	posted := u.state.FeedbackRun.Posted != nil
	var foot op.CallOp
	footH := 0
	if !posted {
		foot, footH = record(g, u.feedbackFoot)
	}
	bg := g
	bg.Constraints.Max.Y = max(room.Y-2*m-headH-footH, gtx.Dp(80))
	body, bodyH := record(bg, func(gtx layout.Context) layout.Dimensions {
		if posted {
			return u.feedbackThanks(gtx)
		}
		return u.feedbackBody(gtx)
	})
	rect := v.frame.place(gtx, room, w, headH+bodyH+footH)
	v.frame.drawn = rect
	defer op.Offset(rect.Min).Push(gtx.Ops).Pop()
	sg := gtx
	sg.Constraints = layout.Exact(rect.Size())
	content := func(gtx layout.Context) layout.Dimensions {
		size := gtx.Constraints.Max
		defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
		for {
			if _, ok := gtx.Event(pointer.Filter{Target: &v.stopper, Kinds: pointer.Press | pointer.Scroll, ScrollY: pointer.ScrollRange{Min: -1 << 20, Max: 1 << 20}}); !ok {
				break
			}
		}
		event.Op(gtx.Ops, &v.stopper)
		v.frame.headArea(gtx, image.Pt(size.X, headH))
		put := func(c op.CallOp, y int) {
			at := op.Offset(image.Pt(0, y)).Push(gtx.Ops)
			c.Add(gtx.Ops)
			at.Pop()
		}
		put(body, headH+1)
		if u.state.FeedbackRun.Posting {
			dim := theme.Popup
			dim.A = 0x80
			kit.FillRectAt(gtx, image.Rect(0, headH+1, size.X, headH+1+bodyH), dim)
		}
		if !posted {
			put(foot, size.Y-footH)
		}
		kit.FillRectAt(gtx, image.Rect(0, headH, size.X, headH+1), theme.BorderLight)
		put(head, 0)
		for {
			ev, ok := gtx.Event(pointer.Filter{Target: &v.touch, Kinds: pointer.Press})
			if !ok {
				break
			}
			if e, ok := ev.(pointer.Event); ok && e.Kind == pointer.Press {
				u.focusArea = uiview.AreaFeedback
			}
		}
		pass := pointer.PassOp{}.Push(gtx.Ops)
		event.Op(gtx.Ops, &v.touch)
		pass.Pop()
		return layout.Dimensions{Size: size}
	}
	u.Surface(sg, gtx.Dp(theme.Radius), kit.LabelledBox(feedbackID, func(gtx layout.Context) layout.Dimensions {
		if u.focusArea != uiview.AreaFeedback {
			return content(gtx)
		}
		return u.TabScoped(gtx, feedbackID, content)
	}))
}

func (u *UI) feedbackPresses(gtx layout.Context) {
	v := &u.fb
	b := &v.btn
	run := u.state.FeedbackRun
	if b.close.Clicked(gtx) || b.done.Clicked(gtx) {
		u.closeFeedback()
		return
	}
	if b.discard.Clicked(gtx) || b.discardLine.Clicked(gtx) {
		u.discardFeedback()
		return
	}
	if b.another.Clicked(gtx) {
		u.writeAnother()
		return
	}
	if b.post.Clicked(gtx) || b.again.Clicked(gtx) {
		u.postFeedback()
	}
	if b.cont.Clicked(gtx) {
		u.continueOnGitHub()
	}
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
			return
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
	case !u.feedbackSignedIn():
		u.continueOnGitHub()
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
	posted := u.state.FeedbackRun.Posted != nil
	sub := core.FeedbackRepo
	if d := u.state.Feedback; d != nil && (v.waited || d.By != "") {
		sub = d.FromWhen(gtx.Now)
	}
	if posted {
		sub = ""
	}
	return layout.Inset{Left: feedbackPad, Right: 8, Top: 8, Bottom: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return kit.SmallIconColour(gtx, u.icons.Megaphone, 18, theme.Text)
			}),
			kit.Hspace(8),
			layout.Rigid(kit.LabelledBox(feedbackID+":title", u.Label(theme.FontUIBold, theme.TextSizeTitle, theme.Text, "Share Feedback").Layout)),
			kit.Hspace(8),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, sub)
				l.MaxLines, l.Truncator = 1, "…"
				return kit.LabelledBox(feedbackID+":from", l.Layout)(gtx)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if posted {
					return layout.Dimensions{}
				}
				v.more.Area.Activation = pointer.ButtonPrimary
				v.more.Area.AbsolutePosition = true
				return v.more.LayoutLazy(&u.Menus, gtx, func(gtx layout.Context) layout.Dimensions {
					return u.TipWith(gtx, feedbackID+":more", "More", "", kit.TipBelowEnd, func(gtx layout.Context) layout.Dimensions {
						return u.IconButton(gtx, &v.btn.more, feedbackID+":more", u.icons.More, false, 24)
					})
				}, u.feedbackMoreMenu)
			}),
			kit.Hspace(2),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.TipWith(gtx, feedbackID+":close", "Close", "Esc", kit.TipBelowEnd, func(gtx layout.Context) layout.Dimensions {
					return u.IconButton(gtx, &v.btn.close, feedbackID+":close", u.icons.Close, false, 24)
				})
			}),
		)
	})
}

func (u *UI) feedbackMoreMenu() []menus.MenuItem {
	return []menus.MenuItem{
		{Id: "feedback-copy-report", Label: "Copy Report", Action: func() {
			u.pendingCopy = u.feedbackReport()
		}},
		u.feedbackIssuesItem(),
		{Id: "feedback-github-settings", Label: "Settings › GitHub…", Action: func() {
			u.OpenSettingsAt(uiview.PageGitHub)
		}},
	}
}

func (u *UI) feedbackIssuesItem() menus.MenuItem {
	login := u.feedbackLogin()
	if !u.feedbackSignedIn() || login == "" {
		return menus.MenuItem{Id: "feedback-issues", Label: core.FeedbackIssuesLabel(""), Disabled: true,
			Line: "Not signed in to GitHub: " + core.GitHubSignInLabel + " in Settings › GitHub"}
	}
	return menus.MenuItem{Id: "feedback-issues", Label: core.FeedbackIssuesLabel(login), Action: func() {
		u.sink.Push(core.OpenURL{URL: core.FeedbackIssuesURL(login)})
	}}
}

func (u *UI) feedbackBody(gtx layout.Context) layout.Dimensions {
	v := &u.fb
	return u.MaterialList(gtx, &v.body, 1, func(gtx layout.Context, _ int) layout.Dimensions {
		return layout.Inset{Left: feedbackPad, Right: feedbackPad, Top: 10, Bottom: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					title, body := u.feedbackIssue()
					preview := "### " + strings.TrimSpace(title) + "\n\n" + body
					if strings.TrimSpace(title) == "" {
						preview = body
					}
					return u.feedbackWriteOrPreview(gtx, preview)
				}),
				kit.Vspace(14),
				layout.Rigid(u.feedbackRows),
			)
		})
	})
}

func (u *UI) feedbackWriteOrPreview(gtx layout.Context, text string) layout.Dimensions {
	wp := &u.fb.preview
	if wp.Tabs[0].Clicked(gtx) {
		wp.Preview = false
	}
	if wp.Tabs[1].Clicked(gtx) {
		wp.Preview = true
	}
	u.ChoicesIn(gtx, wp.Tabs[:], kit.ChosenOf(!wp.Preview, wp.Preview), kit.ArrowChooses)
	id := feedbackID + ":text"
	tab := func(i int, label string, on bool) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return wp.Tabs[i].Layout(gtx, kit.Labelled(id+":"+strings.ToLower(label), func(gtx layout.Context) layout.Dimensions {
				c, f := theme.TextDim, theme.FontUI
				if on {
					c, f = theme.Text, theme.FontUIMedium
				}
				dims := layout.Inset{Right: theme.Pad + theme.PadSmall, Bottom: 3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.RingedLine(gtx, &wp.Tabs[i], u.Label(f, theme.TextSizeSmall, c, label).Layout)
				})
				if on {
					kit.FillRectAt(gtx, image.Rect(0, dims.Size.Y-2, dims.Size.X-gtx.Dp(theme.Pad+theme.PadSmall), dims.Size.Y), theme.Accent)
				}
				return dims
			}))
		})
	}
	tabs, tabsH := record(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			tab(0, "Write", !wp.Preview),
			tab(1, "Preview", wp.Preview),
			layout.Flexed(1, layout.Spacer{}.Layout),
			layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Markdown").Layout),
		)
	})
	dims := layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, tabsH)}
		}),
		kit.Vspace(theme.PadSmall),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if !wp.Preview {
				return u.feedbackFields(gtx)
			}
			return u.Box(gtx, theme.BorderLight, theme.Bg, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return layout.UniformInset(theme.Pad).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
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

func (u *UI) feedbackFields(gtx layout.Context) layout.Dimensions {
	v := &u.fb
	u.TextField(&v.title, uiview.AreaFeedback)
	u.TextField(&v.text, uiview.AreaFeedback)
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.Box(gtx, u.fieldBorder(gtx, &v.title), theme.Bg, func(gtx layout.Context) layout.Dimensions {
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
							c = theme.CautionInk
						}
						return layout.Inset{Left: 8}.Layout(gtx, kit.LabelledBox(feedbackID+":title-count", u.Label(theme.FontUI, theme.TextSizeSmall, c, fmt.Sprintf("%d/%d", n, core.FeedbackTitleMax)).Layout))
					}),
				)
			})
		}),
		layout.Rigid(u.feedbackSimilar),
		kit.Vspace(8),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.Y = gtx.Dp(feedbackTextMin)
			gtx.Constraints.Max.Y = min(gtx.Constraints.Max.Y, gtx.Dp(feedbackTextMost))
			return u.Box(gtx, u.fieldBorder(gtx, &v.text), theme.Bg, func(gtx layout.Context) layout.Dimensions {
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
	for i, is := range found.Issues {
		if i >= len(v.similar) {
			break
		}
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.feedbackSimilarRow(gtx, &v.similar[i], i, is, gtx.Now)
		}))
	}
	dims := layout.Inset{Top: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.Y = v.similarH
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
	})
	v.similarH = max(v.similarH, dims.Size.Y-gtx.Dp(10))
	return dims
}

func (u *UI) feedbackSimilarRow(gtx layout.Context, c *widget.Clickable, i int, is forge.IssueSummary, now time.Time) layout.Dimensions {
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
				layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, fmt.Sprintf("#%d", is.Number)).Layout),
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
	return comments + " · " + agoWords(now.Sub(at), at)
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
	v := &u.fb
	children := []layout.FlexChild{
		layout.Rigid(kit.LabelledBox(feedbackID+":sent", u.Label(theme.FontUIMedium, theme.TextSizeNote, theme.TextDim, "Included").Layout)),
		kit.Vspace(4),
	}
	release := v.facts.Release
	began := ""
	if d := u.state.Feedback; d != nil {
		began = d.Version
	}
	shown := core.FeedbackRowsNow(v.rows, began, release)
	for i := range v.rows {
		if i >= len(v.rowUI) {
			break
		}
		r, ui := shown[i], &v.rowUI[i]
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.feedbackRow(gtx, fmt.Sprintf("%s:row:%s", feedbackID, r.Kind), r, ui)
		}))
	}
	if len(v.offered) > 0 {
		children = append(children, kit.Vspace(8), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
				layout.Rigid(kit.LabelledBox(feedbackID+":offered", u.Label(theme.FontUIMedium, theme.TextSizeNote, theme.TextDim, "From where you are now").Layout)),
				layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, " · not added until you tick it").Layout),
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
	}
	children = append(children, kit.Vspace(8), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Never sent: space, repo, branch or file names, prompts, terminals, or code.")
		l.MaxLines = 0
		return kit.LabelledBox(feedbackID+":never", l.Layout)(gtx)
	}))
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (u *UI) feedbackRow(gtx layout.Context, id string, r core.FeedbackRow, ui *feedbackRowUI) layout.Dimensions {
	words := func(gtx layout.Context) layout.Dimensions {
		l := u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, r.Words)
		l.MaxLines, l.Truncator = 1, "…"
		return kit.LabelledBox(id+":words", l.Layout)(gtx)
	}
	fold := func(gtx layout.Context) layout.Dimensions {
		if !r.Long() {
			return layout.Dimensions{}
		}
		word := fmt.Sprintf("%d lines ›", r.LineCount())
		if r.LineCount() == 1 {
			word = "1 line ›"
		}
		if ui.open {
			word = "Hide"
		}
		return layout.Inset{Left: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return u.LinkSized(gtx, &ui.fold, id+":fold", word, theme.TextSizeNote)
		})
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 3, Bottom: 3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						ic := u.icons.Unchecked
						c := theme.TextDim
						if r.Ticked {
							ic, c = u.icons.Checked, theme.Accent
						}
						return u.Ringed(gtx, &ui.tick, kit.ButtonRadius(gtx), func(gtx layout.Context) layout.Dimensions {
							return ui.tick.Layout(gtx, kit.LabelledBox(id+":tick", func(gtx layout.Context) layout.Dimensions {
								return kit.SmallIconColour(gtx, ic, 16, c)
							}))
						})
					}),
					kit.Hspace(8),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X = gtx.Dp(feedbackRowName)
						gtx.Constraints.Max.X = gtx.Constraints.Min.X
						l := u.Label(theme.FontUIMedium, theme.TextSizeNote, theme.Text, r.Name)
						l.MaxLines, l.Truncator = 1, "…"
						return kit.LabelledBox(id, l.Layout)(gtx)
					}),
					layout.Flexed(1, words),
					layout.Rigid(fold),
				)
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if !ui.open || !r.Long() {
				return layout.Dimensions{}
			}
			u.TextField(&ui.box, uiview.AreaFeedback)
			gtx.Constraints.Max.Y = min(gtx.Constraints.Max.Y, gtx.Dp(feedbackBoxMost))
			return layout.Inset{Left: 24, Top: 2, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.Box(gtx, u.fieldBorder(gtx, &ui.box), theme.CodeBox, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					es := u.Editor(&ui.box, "")
					es.Font, es.TextSize, es.Color, es.SelectionColor = theme.FontMono, theme.TextSizeSmall, theme.Text, theme.TextSelection
					return u.Area(id+":box", es.Layout)(gtx)
				})
			})
		}),
	)
}

func (u *UI) feedbackFoot(gtx layout.Context) layout.Dimensions {
	v := &u.fb
	run := u.state.FeedbackRun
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
		line(u.feedbackLine("clipboard", u.icons.Copies, theme.TextDim, "Body copied to clipboard:", " too long for a link — paste it into the issue."))
	}
	if why := u.feedbackSrc; why != nil && u.state.FeedbackWaits() {
		if unsaved := why.StateUnsaved(); unsaved != "" {
			line(u.feedbackLine("unsaved", u.icons.Info, theme.CautionInk, "This draft isn't saved:", " bento couldn't write its state ("+unsaved+"). Copy Report, in ⋯, takes it."))
		}
	}
	line(u.feedbackMainLine)
	return layout.Inset{Left: feedbackPad, Right: feedbackPad, Top: 10, Bottom: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		kit.FillRectAt(gtx, image.Rect(-gtx.Dp(feedbackPad), -gtx.Dp(10), gtx.Constraints.Max.X+gtx.Dp(feedbackPad), -gtx.Dp(10)+1), theme.BorderLight)
		_ = run
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			append(lines, kit.Vspace(10), layout.Rigid(u.feedbackButtons))...,
		)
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

func (u *UI) feedbackMainLine(gtx layout.Context) layout.Dimensions {
	run := u.state.FeedbackRun
	login := u.feedbackLogin()
	if login == "" {
		login = "your GitHub account"
	}
	switch {
	case run.Failed != nil:
		w := u.feedbackLine("failed", u.icons.Close, theme.Danger, run.Failed.Bold, run.Failed.Rest)
		if run.Failed.Said == "" {
			return w(gtx)
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(w),
			kit.Vspace(4),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 22}.Layout(gtx, kit.LabelledBox(feedbackID+":said", u.SaidBy("GitHub", u.SaidLine(run.Failed.Said, 4).Layout)))
			}),
		)
	case run.Secret != nil:
		bold, rest := run.Secret.Words()
		return u.feedbackLine("secret", u.icons.Info, theme.CautionInk, bold, rest)(gtx)
	}
	if bold, rest := core.FeedbackTooLong(u.feedbackIssue()); bold != "" {
		return u.feedbackLine("too-long", u.icons.Close, theme.Danger, bold, rest)(gtx)
	}
	if !u.feedbackSignedIn() {
		return u.feedbackLine("signed-out", u.icons.Page, theme.TextDim, "Not signed in.",
			" Opens a pre-filled issue on GitHub in your browser.")(gtx)
	}
	vis := core.FeedbackUnread
	if u.feedbackSrc != nil {
		vis = u.feedbackSrc.FeedbackVisibility()
	}
	bold, rest := feedbackWhoReads(vis, login)
	ic := u.icons.Page
	if vis == core.FeedbackPrivate {
		ic = u.icons.Lock
	}
	return u.feedbackLine("who-reads", ic, theme.TextDim, bold, rest)(gtx)
}

func feedbackWhoReads(vis core.FeedbackVisibility, login string) (bold, rest string) {
	switch vis {
	case core.FeedbackPublic:
		return "Public on GitHub.", " Posted as " + login + "."
	case core.FeedbackPrivate:
		return "Private repo.", " Visible to " + core.FeedbackRepo + " members, posted as " + login + "."
	}
	return "Posted as " + login + " on " + core.FeedbackRepo + ".", ""
}

func (u *UI) feedbackLine(id string, ic *widget.Icon, ink color.NRGBA, bold, rest string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return kit.LabelledBox(feedbackID+":line-"+id, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Top: 1, Right: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return kit.SmallIconColour(gtx, ic, 16, ink)
					})
				}),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					var ws []layout.Widget
					for _, w := range strings.Fields(bold) {
						ws = append(ws, u.Label(theme.FontUIBold, theme.TextSizeNote, theme.Text, w).Layout)
					}
					for _, w := range strings.Fields(rest) {
						ws = append(ws, u.Label(theme.FontUI, theme.TextSizeNote, theme.Text, w).Layout)
					}
					if strings.HasPrefix(rest, ",") && len(ws) > 0 {
						n := len(strings.Fields(bold))
						last, comma := ws[n-1], ws[n]
						ws = append(append(ws[:n-1:n-1], func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx, layout.Rigid(last), layout.Rigid(comma))
						}), ws[n+1:]...)
					}
					return uiview.FlowRow(gtx, 3.5, 2, ws...)
				}),
			)
		})(gtx)
	}
}

func (u *UI) feedbackButtons(gtx layout.Context) layout.Dimensions {
	v := &u.fb
	b := &v.btn
	run := u.state.FeedbackRun
	draft := strings.TrimSpace(v.title.Text()) != "" || strings.TrimSpace(v.text.Text()) != ""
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
	case !u.feedbackSignedIn():
		right = append(right, btn(&b.signIn, "sign-in", core.GitHubSignInLabel, false), gap)
		if strings.TrimSpace(v.title.Text()) == "" {
			right = append(right, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.DisabledButton(gtx, feedbackID+":continue", "Continue on GitHub ↗", "Write a title first")
			}))
		} else {
			right = append(right, keyed(&b.cont, "continue", "Continue on GitHub ↗"))
		}
	default:
		if run.Secret != nil {
			right = append(right, btn(&b.notSecret, "not-secret", "Not a Secret", false), gap)
		}
		if why := u.feedbackPostWhy(); why != "" {
			right = append(right, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.DisabledButton(gtx, feedbackID+":post", "Post to GitHub", why)
			}))
		} else {
			right = append(right, keyed(&b.post, "post", "Post to GitHub"))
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
	v := &u.fb
	b := &v.btn
	p := u.state.FeedbackRun.Posted
	return layout.Inset{Left: feedbackPad, Right: feedbackPad, Top: 14, Bottom: 14}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return kit.SmallIconColour(gtx, u.icons.Tick, 20, theme.PROpen)
					}),
					kit.Hspace(8),
					layout.Rigid(kit.LabelledBox(feedbackID+":thanks", u.Label(theme.FontUIBold, theme.TextSizeStopLine, theme.Text, "Thank you.").Layout)),
				)
			}),
			kit.Vspace(6),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 28}.Layout(gtx, u.feedbackLineWords("posted", fmt.Sprintf("#%d on %s:", p.Number, core.FeedbackRepo), "“"+p.Title+"”"))
			}),
			kit.Vspace(6),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 28}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.LinkSized(gtx, &b.openGitHub, feedbackID+":open", "Open on GitHub ↗", theme.TextSizeNote)
						}),
						kit.Hspace(8),
						layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, theme.TextFaint, "·").Layout),
						kit.Hspace(8),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.LinkSized(gtx, &b.copyLink, feedbackID+":copy-link", "Copy Link", theme.TextSizeNote)
						}),
					)
				})
			}),
			kit.Vspace(16),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.Button(gtx, &b.another, feedbackID+":another", "Write Another", false)
					}),
					layout.Flexed(1, layout.Spacer{}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.Button(gtx, &b.openBento, feedbackID+":open-bento", fmt.Sprintf("Open #%d in bento", p.Number), false)
					}),
					kit.Hspace(theme.Pad),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.Button(gtx, &b.done, feedbackID+":done", "Done", true)
					}),
				)
			}),
		)
	})
}

func (u *UI) feedbackLineWords(id, lead, rest string) layout.Widget {
	return kit.LabelledBox(feedbackID+":line-"+id, func(gtx layout.Context) layout.Dimensions {
		var ws []layout.Widget
		for _, w := range strings.Fields(lead) {
			ws = append(ws, u.Label(theme.FontUI, theme.TextSize, theme.Text, w).Layout)
		}
		for _, w := range strings.Fields(rest) {
			ws = append(ws, u.Label(theme.FontUI, theme.TextSize, theme.Text, w).Layout)
		}
		return uiview.FlowRow(gtx, 4, 2, ws...)
	})
}

func record(gtx layout.Context, w layout.Widget) (op.CallOp, int) {
	m := op.Record(gtx.Ops)
	d := w(gtx)
	return m.Stop(), d.Size.Y
}

func (u *UI) feedbackTooLong() bool {
	bold, _ := core.FeedbackTooLong(u.feedbackIssue())
	return bold != ""
}
