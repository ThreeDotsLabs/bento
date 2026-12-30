package ui

import (
	"cmp"
	"image"
	"slices"
	"strings"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/said"
	"github.com/ThreeDotsLabs/bento/internal/ui/asksheet"
	"github.com/ThreeDotsLabs/bento/internal/ui/codeview"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/shipview"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
	"github.com/ThreeDotsLabs/bento/internal/ui/windowview"
)

func timed(n core.Notice) bool {
	if n.Until.IsZero() || n.Progress != nil && n.Progress.Running {
		return false
	}
	return len(n.Actions) > 0 || n.Open != nil
}

func hidesItself(n core.Notice) bool {
	return !n.Until.IsZero() && (n.Progress == nil || !n.Progress.Running)
}

func wayBack(n core.Notice) (string, bool) {
	for _, a := range n.Actions {
		if a.Line != "" {
			continue
		}
		if strings.HasPrefix(a.Label, "Undo") || a.Label == "Move Back" || a.Label == "Restore" || strings.HasPrefix(a.Label, "Go Back to ") {
			return a.Label, true
		}
	}
	return "", false
}

func (u *UI) noticeButtons(id core.ID) *shipview.NoticeButtons {
	if u.notices == nil {
		u.notices = map[core.ID]*shipview.NoticeButtons{}
	}
	b, ok := u.notices[id]
	if !ok {
		b = &shipview.NoticeButtons{}
		if i := slices.IndexFunc(u.state.Notices, func(n core.Notice) bool { return n.ID == id }); i >= 0 {
			b.AboutSettings = u.answersSettings(u.state.Notices[i])
			_, up := u.shipCardInFront()
			b.AnswersCard = up && u.answers(u.state.Notices[i], u.HandsAt())
		}
		u.notices[id] = b
	}
	return b
}

func (u *UI) answersSettings(n core.Notice) bool {
	return u.SettingsOpen() && u.answers(n, u.Settings.Win.HandsAt)
}

const (
	settingsAnswerFor = 2 * time.Second
	settingsFailFor   = time.Minute
)

var elsewhereKinds = []string{
	core.CreateKind, core.RollingNoticeKind, core.RemEnvUpdateKind, core.RemEnvUpdateOfferKind,
	core.PushKind, core.UpdateKind, core.FetchKind, core.MoveKind, core.RemoveKind, core.CloseNoticeKind,
	core.DeleteNoticeKind, core.RestartNoticeKind, core.StartsUnansweredKind, core.HelperSilentKind,
	core.HelperUpdateKind, core.RemEnvMainLeftKind, core.RemEnvChoreKind, core.LauncherWarningKind,
}

func (u *UI) waitsBehind(gtx layout.Context, b *shipview.NoticeButtons, members []core.Notice) bool {
	ship, shipping := u.shipCardInFront()
	switch {
	case u.SettingsOpen():
		if b.AboutSettings {
			return false
		}
	case shipping:
		if slices.ContainsFunc(members, func(n core.Notice) bool { return n.Kind == core.SuggestionKind || !u.cardHolds(ship, b, n) }) {
			return false
		}
	case members[0].Suggestion != "" && u.suggestionYields():
	case u.dialog.kind == uiview.DialogNone && u.popup.task == nil:
		return false
	case slices.ContainsFunc(members, func(n core.Notice) bool { return !n.Info || n.Progress != nil }):
		return false
	}
	if !b.Hovered {
		b.Hovered = true
		for _, m := range members {
			if hidesItself(m) {
				u.sink.Push(core.HoverNotice{ID: m.ID, Hover: true, At: gtx.Now})
			}
		}
	}
	return true
}

func (u *UI) noticeSpace(n core.Notice) (core.Space, bool) {
	if n.SpacePath == "" {
		return core.Space{}, false
	}
	for _, sp := range u.state.Spaces {
		if sp.Path == n.SpacePath {
			return sp, true
		}
	}
	return core.Space{}, false
}

func (u *UI) overBalloon(gtx layout.Context, b *shipview.NoticeButtons, w layout.Widget) layout.Dimensions {
	dims := b.Over.Layout(gtx, w)
	for _, p := range b.Over.History() {
		if p.Start.After(u.handsAt) {
			u.handsAt = p.Start
		}
	}
	return dims
}

func (u *UI) layoutNotices(gtx layout.Context) {
	for id := range u.notices {
		if !u.hasNotice(id) {
			delete(u.notices, id)
		}
	}
	u.noticesHeight = 0
	u.TipsOff = u.TipsOff[:0]
	u.remEnvGroups.now = core.RemEnvUpdateGroups(u.state.Notices)
	u.remEnvGroups.forget(u.hasNotice)
	waiting := 0
	defer func() {
		if waiting != u.balloonsWaiting {
			u.balloonsWaiting = waiting
			gtx.Execute(op.InvalidateCmd{})
		}
	}()
	if len(u.state.Notices) == 0 || u.Quiet {
		return
	}
	for _, n := range u.state.Notices {
		if u.sheetBackHolds(n.ID) {
			continue
		}
		n = u.rollingAsShown(u.state.NoticeAsShown(n))
		b := u.noticeButtons(n.ID)
		if b.Close.Clicked(gtx) {
			if n.Kind == core.RollingNoticeKind || n.Remind != nil {
				u.noticeNotNow(n)
			} else if n.Progress != nil && n.Progress.Running {
				u.sink.Push(core.SetNoticeHidden{ID: n.ID, Hidden: true})
			} else {
				u.sink.Push(core.DismissNotice{ID: n.ID})
			}
		}
		if b.Retry.Clicked(gtx) && n.Retry != nil {
			u.sink.Push(core.DismissNotice{ID: n.ID})
			u.sink.Push(n.Retry)
		}
		if b.Settings.Clicked(gtx) {
			if n.Kind == core.MarkdownSmartNoticeKind {
				u.sink.Push(core.DismissNotice{ID: n.ID})
				u.OpenSettingsOn(uiview.PageEditor, "md-keys")
			}
			if sp, ok := u.noticeSpace(n); ok {
				u.sink.Push(core.DismissNotice{ID: n.ID})
				switch n.Kind {
				case core.ReviewNoticeKind:
					u.OpenSpaceSettingsOn(sp, uiview.SpaceTabReview)
				case core.TeamNoticeKind, core.FilesWaitNoticeKind:
					u.OpenSpaceSettingsOn(sp, uiview.SpaceTabOverview)
				default:
					if u.fileWaitsFor(n) {
						u.OpenSpaceSettingsOn(sp, uiview.SpaceTabOverview)
						break
					}
					u.OpenSpaceSettings(sp)
				}
			}
		}
		opened := b.Open.Clicked(gtx)
		if opened && n.Kind == core.SuggestionKind {
			u.RunCommand(n.Open)
		} else if opened && n.Open != nil {
			u.sink.Push(core.DismissNotice{ID: n.ID})
			if rt, ok := n.Open.(core.RevealThread); ok {
				if wt, t, ok := u.state.Thread(rt.ThreadID); ok {
					u.revealThread(wt, t)
				}
			} else {
				u.RunCommand(n.Open)
			}
			if n.Kind == core.ReviewNoticeKind {
				u.forgetSpaceConfig()
			}
		}
		if b.Output.Clicked(gtx) {
			shown := !b.OutputShown(n)
			b.OutputOpen = &shown
		}
		if b.Cancel.Clicked(gtx) && n.Progress != nil && n.Progress.Cancel != nil {
			u.sink.Push(n.Progress.Cancel)
		}
		if b.Quiet.Clicked(gtx) {
			if a, ok := quietAction(n, gtx.Now); ok && a.Cmd != nil {
				u.RunCommand(a.Cmd)
			}
		}
		guarded := b.Guarded(&u.ShipView, gtx, n)
		for i, a := range n.Actions {
			if b.Action(i).Clicked(gtx) && a.Cmd != nil && !guarded {
				if n.Kind == core.RollingNoticeKind {
					u.noticeAction(n, a)
					continue
				}
				if ask, ok := a.Cmd.(core.AskForcePush); ok {
					u.AskForcePush(ask, core.DismissNotice{ID: n.ID})
					continue
				}
				if signsIn(a.Cmd) {
					u.RunCommand(a.Cmd)
					continue
				}
				u.sink.Push(core.DismissNotice{ID: n.ID})
				u.RunCommand(a.Cmd)
			}
		}
	}
	size := gtx.Constraints.Max
	base := size.Y - gtx.Dp(theme.StatusBarHeight) - gtx.Dp(windowview.NoticeEdge)
	if u.OverviewOpen() {
		base -= gtx.Dp(windowview.OvHintH)
	}
	if u.rowTop > 0 {
		row := u.rowTop - gtx.Dp(windowview.NoticeEdge)
		if u.OverviewOpen() {
			row -= gtx.Dp(windowview.OvHintH)
		}
		base = min(base, row)
	}
	keepOff := u.footAsks
	if sw := &u.Settings.Win; u.SettingsOpen() && !sw.ShownAt.Empty() {
		foot := sw.ShownAt
		foot.Min.Y = foot.Max.Y - sw.FootH
		keepOff = append(keepOff[:len(keepOff):len(keepOff)], foot)
	}
	bottom := base
	top := gtx.Dp(theme.TitleBarHeight) + gtx.Dp(windowview.NoticeEdge)
	if u.noticeMore.Clicked(gtx) {
		u.OpenHistory()
	}
	over := op.Record(gtx.Ops)
	defer func() { kit.Defer(gtx, over.Stop()) }()
	stacked, folded, lastW := 0, 0, gtx.Dp(windowview.NoticeWidth)
	keyed, keyedShown := u.balloonKeys.on, false
	if !u.cornerHas(keyed) {
		keyed = ""
	}
	for i := len(u.state.Notices) - 1; i >= 0; i-- {
		n := u.rollingAsShown(u.state.NoticeAsShown(u.state.Notices[i]))
		if n.Hidden || n.MoveOf != "" || u.scriptAskAtTabFoot(n) || u.atOnceInColumn(n) || u.creationInFront(n) || u.sheetBackHolds(n.ID) {
			continue
		}
		group, grouped := u.remEnvGroupOf(n.ID)
		if grouped {
			if n.ID != group.Newest(u.state.Notices) {
				continue
			}
			n = u.remEnvGroupAnchor(group)
		}
		b := u.noticeButtons(n.ID)
		members := []core.Notice{n}
		if grouped {
			members = group.Notices
		}
		if u.waitsBehind(gtx, b, members) {
			if n.Suggestion == "" || u.SettingsOpen() {
				waiting++
			}
			continue
		}
		if card, _, ok := u.state.NoticeRow(n); ok && u.cardOnScreen(card.ID) {
			if (n.Progress == nil || !n.Progress.Running) && !b.Dropped {
				b.Dropped = true
				u.sink.Push(core.DismissNotice{ID: n.ID})
			}
			continue
		}
		if n.Kind == core.AccountKeyNotice {
			u.pingsDrawn = append(u.pingsDrawn, n.ID)
		}
		suggestion := n.Kind == core.SuggestionKind
		if suggestion {
			up, placeUnknown := u.AskCardsUp()
			b.Cornered = b.Cornered || up || u.topBar
			if placeUnknown {
				continue
			}
			if u.bubbleGivesWay(b) {
				continue
			}
			if u.ConciergeOpen() {
				if !b.Dropped {
					b.Dropped = true
					u.UnfoldSuggestions()
					u.sink.Push(core.DismissNotice{ID: n.ID})
				}
				continue
			}
			if u.suggestionAway(n) {
				continue
			}
			if u.bubbleWaits(n, gtx.Now) {
				continue
			}
		}
		if anchor, right, ok := u.bubbleAnchor(gtx, n); ok && !b.Cornered {
			u.conciergeBubble(gtx, n, b, anchor, right, top, base)
			continue
		}
		isKeyed := keyed == noticeStopID(n.ID)
		if stacked == pingsShown || stacked == pingsShown-1 && keyed != "" && !keyedShown && !isKeyed {
			folded++
			continue
		}
		stacked++
		keyedShown = keyedShown || isKeyed
		w := noticeLookWidth(gtx, n, u.noticeWidth(gtx, n, b))
		if grouped {
			w = max(w, gtx.Dp(windowview.NoticeGroupWidth))
		}
		w = min(w, max(size.X-2*gtx.Dp(windowview.NoticeEdge), 0))
		cgtx := gtx
		cgtx.Constraints = layout.Constraints{Min: image.Pt(w, 0), Max: image.Pt(w, noticeRoom(gtx, bottom, top))}
		draw := func() (layout.Dimensions, op.CallOp) {
			m := op.Record(gtx.Ops)
			dims := u.overBalloon(cgtx, b, func(gtx layout.Context) layout.Dimensions {
				if grouped {
					return asksheet.Frame(&u.Kit, gtx, u.sheetArea("notice:"+string(n.ID), func(gtx layout.Context) layout.Dimensions {
						return u.remEnvGroupSheet(gtx, group, n, b)
					}))
				}
				return u.noticeLookDraw(gtx, n)
			})
			return dims, m.Stop()
		}
		u.noticeBoxMax = size.Y / 2
		dims, call := draw()
		if room := bottom - top; b.WordsOpen && dims.Size.Y > room {
			u.noticeBoxMax = max(b.WordsBoxH-(dims.Size.Y-room), gtx.Dp(windowview.NoticeWordsMinH))
			dims, call = draw()
		}
		if over := b.Over.Hovered() || b.WordsOpen || isKeyed; over != b.Hovered && (hidesItself(n) || grouped) {
			b.Hovered = over
			members := []core.Notice{n}
			if grouped {
				members = group.Notices
			}
			for _, m := range members {
				if hidesItself(m) {
					u.sink.Push(core.HoverNotice{ID: m.ID, Hover: over, At: gtx.Now})
				}
			}
		}
		under := bottom
		if n.Progress != nil && n.Progress.Running {
			b.RunH = dims.Size.Y
		}
		height := max(dims.Size.Y, b.RunH)
		bottom -= height
		x := size.X - w - gtx.Dp(windowview.NoticeEdge)
		keepOff := keepOff
		if suggestion {
			keepOff = append(keepOff[:len(keepOff):len(keepOff)], u.askCards...)
		}
		for range keepOff {
			lifted := false
			for _, a := range keepOff {
				if image.Rect(x, bottom, x+w, bottom+height).Overlaps(a) {
					bottom, lifted = a.Min.Y-gtx.Dp(windowview.NoticeGap)-height, true
				}
			}
			if !lifted {
				break
			}
		}
		if suggestion && bottom < top {
			bottom = under
			stacked--
			u.balloonKeys.cur, u.balloonKeys.look = balloonStop{}, balloonLook{}
			continue
		}
		if bottom < top {
			foot := bottom + height
			cgtx.Constraints.Max.Y = noticeRoom(gtx, foot, top)
			dims, call = draw()
			bottom = foot - max(dims.Size.Y, min(b.RunH, foot-top))
		}
		p, _ := u.Progress(gtx, &b.Arr)
		slide := 0
		if !u.reduceMotion {
			slide = int((1 - p) * float32(gtx.Dp(windowview.NoticeSlide)))
		}
		u.TipsOff = append(u.TipsOff, image.Rect(x, bottom, x+w, bottom+dims.Size.Y))
		st := op.Offset(image.Pt(x+slide, bottom)).Push(gtx.Ops)
		fade := paint.PushOpacity(gtx.Ops, p)
		call.Add(gtx.Ops)
		fade.Pop()
		stop := u.balloonKeys.cur
		stop.rank = noticeRank(stacked)
		u.balloonStop(stop)
		u.balloonRing(gtx, u.balloonKeys.look, stop.btns, stop.id, dims.Size)
		u.balloonKeys.cur, u.balloonKeys.look = balloonStop{}, balloonLook{}
		if stacked == 1 {
			dy := 0
			if lookOf(n) == lookSheet {
				dy = gtx.Dp(asksheet.PadTop-asksheet.CornerLift) - gtx.Dp(1)
			}
			kst := op.Offset(image.Pt(0, dy)).Push(gtx.Ops)
			u.HeldKey(gtx, "notice:"+string(n.ID), u.balloonChordAction(), image.Pt(dims.Size.X-gtx.Dp(noticeKeyInset), dims.Size.Y-dy), kit.KeyOnTopRight)
			kst.Pop()
		}
		st.Pop()
		bottom -= gtx.Dp(windowview.NoticeGap)
		lastW = w
	}
	if folded > 0 {
		cgtx := gtx
		cgtx.Constraints = layout.Constraints{Min: image.Pt(lastW, 0), Max: image.Pt(lastW, size.Y)}
		m := op.Record(gtx.Ops)
		dims := u.moreInNotifications(cgtx, &u.noticeMore, "notices:more", folded)
		call := m.Stop()
		bottom -= dims.Size.Y
		st := op.Offset(image.Pt(size.X-lastW-gtx.Dp(windowview.NoticeEdge), bottom)).Push(gtx.Ops)
		call.Add(gtx.Ops)
		more := []balloonBtn{{id: "more", word: "Open Notifications", whole: true, press: u.noticeMore.Click}}
		u.balloonStop(balloonStop{id: "notices:more", rank: balloonRankMore, btns: more, main: "more"})
		u.balloonRing(gtx, u.balloonLookOf(gtx, "notices:more", time.Time{}, more), more, "notices:more", dims.Size)
		st.Pop()
		bottom -= gtx.Dp(windowview.NoticeGap)
	}
	u.noticesHeight = base - bottom - gtx.Dp(windowview.NoticeGap)
}

const noticeKeyInset unit.Dp = 40

func (u *UI) creationInFront(n core.Notice) bool {
	if n.Kind != core.CreateKind {
		return false
	}
	if f, _, ok := u.state.CreationInFront(); ok && f.Notice == n.ID {
		return !u.OverviewOpen()
	}
	var made core.ID
	switch open := n.Open.(type) {
	case core.OpenWorktree:
		made = open.ID
	case core.FocusAgent:
		ag, _ := u.state.Agent(open.ID)
		made = ag.WorktreeID
	}
	if !n.Creating() || made == "" || made != u.state.ActiveWorktreeID {
		return false
	}
	starts, shown := false, u.state.ShownTab()
	for i := range u.state.Agents {
		ag := &u.state.Agents[i]
		if ag.WorktreeID != made || n.Progress.Agent != "" && ag.ID != n.Progress.Agent {
			continue
		}
		starts = true
		if ag.TabID == shown {
			return true
		}
	}
	return !starts
}

func (u *UI) hasNotice(id core.ID) bool {
	for _, n := range u.state.Notices {
		if n.ID == id {
			return true
		}
	}
	return false
}

var noticePad = layout.Inset{Top: 12, Bottom: 12, Left: 14, Right: 8}

const noticeXSize unit.Dp = 22

func (u *UI) notice(gtx layout.Context, n core.Notice) layout.Dimensions {
	b := u.noticeButtons(n.ID)
	u.noticeBalloonKeys(gtx, n, b)
	_, hasSpace := u.noticeSpace(n)
	indent := unit.Dp(22)
	running := n.Progress != nil && n.Progress.Running
	steps := showsSteps(n)
	return noticePad.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				head := layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						switch {
						case running:
							return kit.LabelledBox("notice-spinner:"+string(n.ID), u.operationMark(n, uiview.LoaderRegular))(gtx)
						case n.Kind == core.InterruptedNoticeKind:
							return u.DotSized(gtx, core.Interrupted, false, theme.Dot)
						case n.Kind == core.TypedNoticeKind && len(n.Actions) > 0:
							return kit.SmallIconColour(gtx, u.icons.Bolt, theme.IconInline, theme.Accent)
						case n.Info:
							return u.DotSized(gtx, core.Done, false, theme.Dot)
						}
						return u.FailMark(gtx, gtx.Dp(14))
					}),
					kit.Hspace(8),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						l := u.Label(theme.FontUIBold, theme.TextSize, theme.Text, n.Title)
						l.MaxLines = 2
						if n.Kind == core.AtOnceNoticeKind {
							l.MaxLines = 3
						}
						return l.Layout(gtx)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.noticeTotal(gtx, n, b)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.IconButton(gtx, &b.Close, "notice-close:"+string(n.ID), u.icons.Close, false, noticeXSize)
					}),
				)
				if running {
					b.RunCloseY = gtx.Dp(noticePad.Top) + (head.Size.Y-gtx.Dp(noticeXSize))/2
				}
				return head
			}),
			kit.Vspace(2),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if n.Code == "" {
					return layout.Dimensions{}
				}
				return layout.Inset{Left: indent, Right: 6, Top: 2, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.CodeBox(gtx, kit.LabelledBox("notice-code:"+string(n.ID), func(gtx layout.Context) layout.Dimensions {
						l := u.Label(theme.FontMono, theme.TextSizeNote, theme.Text, n.Code)
						l.MaxLines = 8
						return l.Layout(gtx)
					}))
				})
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				body, _ := noticeFoot(n)
				switch {
				case running && steps && n.Progress.BodyWhileRunning:
					body = n.Body
				case running && steps:
					body = ""
				case running:
					body = n.Progress.Line
				case timed(n):
					if back, ok := wayBack(n); ok {
						if body != "" {
							body += " · "
						}
						body += back + " for " + uiview.ForWords(b.TimeFor(n, gtx.Now))
					}
				}
				if body == "" {
					return layout.Dimensions{}
				}
				return layout.Inset{Left: indent, Right: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					if n.OpenInBody && n.Open != nil && !running {
						return kit.LabelledBox("notice-body:"+string(n.ID), func(gtx layout.Context) layout.Dimensions {
							return u.LinkedText(gtx, "notice-text:"+string(n.ID), body, n.OpenLabel, &b.Open, "notice-open:"+string(n.ID), theme.TextSizeNote, theme.TextDim)
						})(gtx)
					}
					if !running || n.Progress.BodyWhileRunning {
						return u.noticeWords(n, "notice-body:"+string(n.ID), body, cmp.Or(n.Body, body), theme.FontUI, theme.TextSizeNote)(gtx)
					}
					l := u.Label(theme.Digits(theme.FontUI), theme.TextSizeNote, theme.TextDim, body)
					l.MaxLines = 1
					return kit.LabelledBox("notice-body:"+string(n.ID), l.Layout)(gtx)
				})
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				switch {
				case steps:
					return layout.Inset{Left: indent - 20, Right: 6, Top: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return u.noticeSteps(gtx, n, b)
					})
				case running:
					return layout.Inset{Left: indent, Right: 6, Top: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return u.noticeBar(gtx, n.Progress.Percent)
					})
				}
				return layout.Dimensions{}
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if n.Progress == nil || !b.OutputShown(n) || n.Progress.Output == "" {
					return layout.Dimensions{}
				}
				return layout.Inset{Left: indent, Right: 6, Top: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.noticeOutput(gtx, n)
				})
			}),
			kit.Vspace(8),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: indent}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					if n.ActionsFirst {
						gtx.Constraints.Max.X = max(gtx.Constraints.Max.X-u.noticeCancelSlot(gtx), 0)
						gtx.Constraints.Min.X = min(gtx.Constraints.Min.X, gtx.Constraints.Max.X)
					}
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if !steps {
								return layout.Dimensions{}
							}
							return roomOf(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "▸ Show output").Layout)(gtx)
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if !running || n.Kind != core.CreateKind {
								return layout.Dimensions{}
							}
							return layout.Dimensions{Size: image.Pt(0, gtx.Dp(theme.ControlSheetH))}
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							w := u.noticeFeedbackAbout(n)
							if w == nil {
								return layout.Dimensions{}
							}
							return layout.Inset{Right: 10}.Layout(gtx, w)
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if n.Progress == nil || n.Progress.Output == "" {
								return layout.Dimensions{}
							}
							label := "▸ Show output"
							if b.OutputShown(n) {
								label = "▾ Hide output"
							}
							return layout.Inset{Right: 14}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								return u.keyedLink(gtx, "output", label, func(gtx layout.Context) layout.Dimensions {
									return u.Link(gtx, &b.Output, "notice-output:"+string(n.ID), label)
								})
							})
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if n.Retry == nil {
								return layout.Dimensions{}
							}
							return layout.Inset{Right: 14}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								return u.keyedLink(gtx, "retry", "Retry", func(gtx layout.Context) layout.Dimensions {
									return u.Link(gtx, &b.Retry, "notice-retry:"+string(n.ID), "Retry")
								})
							})
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if !hasSpace || n.Kind == core.ReviewNoticeKind {
								return layout.Dimensions{}
							}
							if core.OpensOverview(n.Kind) {
								return u.keyedLink(gtx, "settings", "Show…", func(gtx layout.Context) layout.Dimensions {
									return u.Link(gtx, &b.Settings, "notice-settings:"+string(n.ID), "Show…")
								})
							}
							return u.keyedLink(gtx, "settings", "Space Settings…", func(gtx layout.Context) layout.Dimensions {
								return u.Link(gtx, &b.Settings, "notice-settings:"+string(n.ID), "Space Settings…")
							})
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if n.Kind != core.MarkdownSmartNoticeKind {
								return layout.Dimensions{}
							}
							return u.keyedLink(gtx, "settings", "Editor Settings…", func(gtx layout.Context) layout.Dimensions {
								return u.Link(gtx, &b.Settings, "notice-settings:"+string(n.ID), "Editor Settings…")
							})
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if n.Open == nil || n.OpenInBody {
								return layout.Dimensions{}
							}
							label := n.OpenLabel
							if label == "" {
								label = "Open"
							}
							return layout.Inset{Right: 14}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								return u.keyedLink(gtx, "open", label, func(gtx layout.Context) layout.Dimensions {
									return u.Link(gtx, &b.Open, "notice-open:"+string(n.ID), label)
								})
							})
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if !hasSpace || n.Kind != core.ReviewNoticeKind {
								return layout.Dimensions{}
							}
							return u.keyedLink(gtx, "settings", "Edit Pattern…", func(gtx layout.Context) layout.Dimensions {
								return u.Link(gtx, &b.Settings, "notice-settings:"+string(n.ID), "Edit Pattern…")
							})
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if !n.ActionsFirst {
								return layout.Dimensions{}
							}
							return u.noticeActions(gtx, n, b)
						}),
						layout.Flexed(1, layout.Spacer{}.Layout),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if !running || n.Progress.Cancel == nil {
								return layout.Dimensions{}
							}
							label := cmp.Or(n.Progress.CancelLabel, "Cancel")
							return layout.Inset{Right: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								return u.keyedLink(gtx, "cancel", label, func(gtx layout.Context) layout.Dimensions {
									return u.Link(gtx, &b.Cancel, "notice-cancel:"+string(n.ID), label)
								})
							})
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if n.ActionsFirst {
								return layout.Dimensions{}
							}
							return u.noticeActions(gtx, n, b)
						}),
					)
				})
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.noticeFootLine(gtx, n, indent)
			}),
		)
	})
}

func (u *UI) noticeActions(gtx layout.Context, n core.Notice, b *shipview.NoticeButtons) layout.Dimensions {
	if len(n.Actions) == 0 {
		return layout.Dimensions{}
	}
	children := make([]layout.FlexChild, 0, 2*len(n.Actions))
	var under []layout.FlexChild
	for i, a := range n.Actions {
		if a.Quiet && n.Kind == core.ScriptAskKind {
			id := "notice-action:" + string(n.ID) + ":" + a.Label
			under = append(under, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.keyedLink(gtx, "action:"+itoa(i), a.Label, func(gtx layout.Context) layout.Dimensions { return u.Link(gtx, b.Action(i), id, a.Label) })
			}))
			continue
		}
		if i > 0 {
			children = append(children, kit.Hspace(6))
		}
		id := "notice-action:" + string(n.ID) + ":" + a.Label
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			bid := "action:" + itoa(i)
			switch {
			case a.Danger:
				return u.keyedButton(gtx, b.Action(i), bid, id, a.Label, kit.ButtonDanger)
			case a.Quiet:
				return layout.Inset{Left: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.keyedLink(gtx, bid, a.Label, func(gtx layout.Context) layout.Dimensions { return u.Link(gtx, b.Action(i), id, a.Label) })
				})
			case a.Plain:
				return u.keyedButton(gtx, b.Action(i), bid, id, a.Label, kit.ButtonPlain)
			}
			return u.keyedButton(gtx, b.Action(i), bid, id, a.Label, kit.ButtonPrimary)
		}))
	}
	row := func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
	}
	if len(under) > 0 {
		return layout.Inset{Right: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical, Alignment: layout.End}.Layout(gtx,
				layout.Rigid(row),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Top: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal}.Layout(gtx, under...)
					})
				}),
			)
		})
	}
	return layout.Inset{Right: 6}.Layout(gtx, row)
}

func (u *UI) noticeCancelSlot(gtx layout.Context) int {
	gtx.Constraints = layout.Constraints{Max: image.Pt(1<<20, gtx.Constraints.Max.Y)}
	rec := op.Record(gtx.Ops)
	dims := u.Label(theme.FontUI, theme.TextSizeSmall, theme.Accent, "Cancel").Layout(gtx)
	rec.Stop()
	return dims.Size.X + gtx.Dp(6)
}

func (u *UI) noticeBar(gtx layout.Context, percent int) layout.Dimensions {
	size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(3))
	kit.FillRect(gtx, size, theme.Surface)
	if percent > 0 {
		kit.FillRect(gtx, image.Pt(size.X*min(percent, 100)/100, size.Y), theme.Accent)
	}
	return kit.LabelledBox("notice-bar", func(layout.Context) layout.Dimensions { return layout.Dimensions{Size: size} })(gtx)
}

func (u *UI) noticeOutput(gtx layout.Context, n core.Notice) layout.Dimensions {
	return u.OutputBox(gtx, "notice-output-text:"+string(n.ID), noticeOutputOf(n), &u.noticeButtons(n.ID).Out)
}

func noticeRoom(gtx layout.Context, foot, top int) int {
	return max(foot-top, gtx.Dp(windowview.NoticeWordsMinH))
}

func noticeOutputOf(n core.Notice) uiview.Output {
	p := n.Progress
	o := uiview.Output{Text: p.Output, Ended: !p.Running}
	o.Failed = o.Ended && !n.Info
	if !o.Ended || slices.ContainsFunc(n.Actions, func(a core.NoticeAction) bool { _, ok := a.Cmd.(core.OpenOutputTab); return ok }) {
		return o
	}
	open := core.OpenOutputTab{WorktreeID: n.WorktreeID, Name: n.Title, Text: p.Output}
	o.Open = &open
	return o
}

func (u *UI) OutputBox(gtx layout.Context, label string, o uiview.Output, st *uiview.OutputState) layout.Dimensions {
	why, text := uiview.OutputShown(st, o)
	if st.Copy.Clicked(gtx) && o.Ended {
		u.pendingCopy, st.CopiedAt = said.Scrub(o.Text), gtx.Now
		u.WakeAt(gtx.Now)
	}
	if st.Open.Clicked(gtx) && o.Ended && o.Open != nil {
		u.sink.Push(*o.Open)
	}
	copied := !st.CopiedAt.IsZero() && gtx.Now.Sub(st.CopiedAt) < copiedFor
	if copied {
		u.WakeAt(st.CopiedAt.Add(copiedFor))
	}
	term := kit.Term{ID: label + ":block", Cmd: o.Cmd, CopyID: label + ":copy", Copied: copied, Lines: func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if why == "" {
					return layout.Dimensions{}
				}
				l := u.TermLabel(why)
				l.Color = theme.Danger
				return kit.LabelledBox(label+":why", l.Layout)(gtx)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if text == "" {
					return layout.Dimensions{}
				}
				u.TextField(&st.Sel, u.focusArea)
				if st.Sel.Text() != text {
					st.Sel.SetText(text)
				}
				st.Sel.LineHeightScale = theme.Leading
				return kit.LabelledBox(label, func(gtx layout.Context) layout.Dimensions {
					return st.Sel.Layout(gtx, u.Th.Shaper, theme.FontMono, theme.TextSizeNote, codeview.ColourMaterial(gtx, theme.TextDim), codeview.ColourMaterial(gtx, theme.TextSelection))
				})(gtx)
			}),
		)
	}}
	if o.Ended {
		term.Copy = &st.Copy
	}
	box := func(gtx layout.Context) layout.Dimensions {
		return u.outputRing(gtx, st, func(gtx layout.Context) layout.Dimensions { return u.TermBlock(gtx, term) })
	}
	if !o.Ended || o.Open == nil {
		return box(gtx)
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(box),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = 0
				return u.LinkSized(gtx, &st.Open, label+":open-output", "Open Output in a Tab", theme.TextSizeSmall)
			})
		}),
	)
}

func (u *UI) outputRing(gtx layout.Context, st *uiview.OutputState, box layout.Widget) layout.Dimensions {
	pressed := false
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &st.Press, Kinds: pointer.Press})
		if !ok {
			break
		}
		if e, ok := ev.(pointer.Event); ok && e.Kind == pointer.Press {
			pressed = true
		}
	}
	focused := gtx.Focused(&st.Sel)
	st.Pressed = pressed || focused && st.Pressed
	dims := box(gtx)
	area := clip.Rect{Max: dims.Size}.Push(gtx.Ops)
	pass := pointer.PassOp{}.Push(gtx.Ops)
	event.Op(gtx.Ops, &st.Press)
	pass.Pop()
	area.Pop()
	if focused && !st.Pressed {
		u.Ring(gtx, &st.Sel, image.Rectangle{Max: dims.Size}, gtx.Dp(theme.AreaCorner))
	}
	return dims
}

func (u *UI) noticeSelectedText(gtx layout.Context) string {
	for _, b := range u.notices {
		if gtx.Source.Focused(&b.Out.Sel) {
			return b.Out.Sel.SelectedText()
		}
	}
	for _, b := range u.notices {
		if gtx.Source.Focused(&b.WordsSel) {
			return b.WordsSel.SelectedText()
		}
	}
	if sel := &u.Commit.Run.Btns.Out.Sel; gtx.Source.Focused(sel) {
		return sel.SelectedText()
	}
	return ""
}

func (u *UI) scriptAskAtTabFoot(n core.Notice) bool {
	if n.Kind != core.ScriptAskKind {
		return false
	}
	for _, a := range u.state.ScriptAsks {
		if a.Notice == n.ID {
			return u.ScriptAskShown(a.ID)
		}
	}
	return false
}
