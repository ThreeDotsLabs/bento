package shipview

import (
	"image"
	"strings"

	"gioui.org/layout"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/spacesettings"
	"github.com/ThreeDotsLabs/bento/internal/ui/asksheet"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type TeamDiff struct {
	head, base, sig      string
	next                 string
	fd                   gitdiff.FileDiff
	diffed               bool
	added, removed       int
	ownAdded, ownRemoved int
}

func (u *ShipView) teamDiffOf(card core.ApprovalCard, it core.ApprovalItem) *TeamDiff {
	t := it.Step.Team
	base := t.Head
	if card.TakesYours(it) {
		base = t.Disk
	}
	changes := card.TeamChanges(it)
	var sig strings.Builder
	for _, ch := range changes {
		sig.WriteString(ch.Key + "=" + ch.Value + "\n")
	}
	if u.TeamDiffs == nil {
		u.TeamDiffs = map[core.ID]*TeamDiff{}
	}
	d, ok := u.TeamDiffs[it.ID]
	if ok && d.head == t.Head && d.base == base && d.sig == sig.String() {
		return d
	}
	d = &TeamDiff{head: t.Head, base: base, sig: sig.String()}
	d.next = string(spacesettings.TeamTextAfter([]byte(base), changes))
	d.fd, d.diffed = gitdiff.DiffTexts(core.TeamFile, t.Head, d.next)
	d.added, d.removed = diffCounts(d.fd)
	if t.OwnEdits() {
		own, _ := gitdiff.DiffTexts(core.TeamFile, t.Head, t.Disk)
		d.ownAdded, d.ownRemoved = diffCounts(own)
	}
	u.TeamDiffs[it.ID] = d
	return d
}

func diffCounts(fd gitdiff.FileDiff) (added, removed int) {
	for _, h := range fd.Hunks {
		for _, l := range h.Lines {
			switch l.Kind {
			case gitdiff.AddedLine:
				added++
			case gitdiff.Removed:
				removed++
			}
		}
	}
	return added, removed
}

func teamCommitWhere(it core.ApprovalItem) string {
	t := it.Step.Team
	return "commit on " + kit.CmpOr(t.Branch, "its branch") + " in " + t.SpaceName + "'s main checkout · " + core.TeamFile + " only · nothing is pushed"
}

func teamCommitLine(it core.ApprovalItem) string {
	t := it.Step.Team
	line := "on " + kit.CmpOr(t.Branch, "its branch") + " in " + t.SpaceName + "'s main checkout · nothing is pushed"
	if len(it.Step.LeftOut) == 0 {
		return line
	}
	names := make([]string, 0, len(it.Step.LeftOut))
	for _, l := range it.Step.LeftOut {
		names = append(names, l.Path)
	}
	stay := " stay out"
	if len(names) == 1 {
		stay = " stays out"
	}
	return line + " · " + uiview.AndWords(names) + stay
}

func ownEditsWords(d *TeamDiff) string {
	return "Take in your own changes to " + core.TeamFile + " (+" + Thousands(d.ownAdded) + " −" + Thousands(d.ownRemoved) + ")"
}

func teamLeftOutWords(it core.ApprovalItem) string {
	if len(it.Step.LeftOut) == 0 {
		return ""
	}
	names := make([]string, 0, len(it.Step.LeftOut))
	for _, l := range it.Step.LeftOut {
		names = append(names, l.Path)
	}
	return "Left out: " + strings.Join(names, ", ") + ", changed in the main checkout: not in this commit"
}

func (u *ShipView) teamOwnWords(card core.ApprovalCard, it core.ApprovalItem, d *TeamDiff) (words, link string) {
	if !it.Step.Team.OwnEdits() || len(card.TeamChanges(it)) == 0 {
		return "", ""
	}
	n := "+" + Thousands(d.ownAdded) + " −" + Thousands(d.ownRemoved)
	if it.Param(core.ParamYours) == "true" {
		return "Your own changes in " + core.TeamFile + " (" + n + ") go in this commit", "Leave Them Out"
	}
	return "Your own changes in " + core.TeamFile + " (" + n + ") stay uncommitted", "Take Them In"
}

func (u *ShipView) toggleTeamYours(card core.ApprovalCard, it core.ApprovalItem) {
	v := "true"
	if it.Param(core.ParamYours) == "true" {
		v = ""
	}
	u.Sink().Push(core.EditApprovalItem{CardID: card.ID, ItemID: it.ID, Key: core.ParamYours, Value: v})
}

func StepOf(card core.ApprovalCard, it core.ApprovalItem) int {
	for i, o := range card.Items {
		if o.ID == it.ID {
			return i + 1
		}
	}
	return 0
}

func (u *ShipView) TeamCommitOnCard(gtx layout.Context, card core.ApprovalCard, it core.ApprovalItem, large bool) layout.Dimensions {
	r := u.RowOf(card, it, large)
	u.RowInput(gtx, card, it, r)
	w := &r.Team
	id := "card:" + string(card.Caller) + ":row:" + string(it.ID)
	x := &uiview.RowView{Card: card, It: it, R: r, Id: id, Wide: large}
	if w.Review.Clicked(gtx) {
		u.reviewTeamCommit(card, it)
	}
	proposed, yours := it.Proposed[core.ParamMessage]
	if w.UseIt.Clicked(gtx) && yours && card.Open() {
		u.Sink().Push(core.EditApprovalItem{CardID: card.ID, ItemID: it.ID, Key: core.ParamMessage, Value: proposed})
	}
	if w.Yours.Clicked(gtx) && card.Open() {
		u.toggleTeamYours(card, it)
	}
	d := u.teamDiffOf(card, it)
	ink := theme.Text
	if it.Off {
		ink = theme.TextFaint
	}
	head := func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return r.Tick.Layout(gtx, kit.Labelled(x.SecID("tick", ""), func(gtx layout.Context) layout.Dimensions {
					return layout.UniformInset(1).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return u.CheckFace(gtx, u.Icons().Tick, !it.Off, r.Tick.Hovered(), false)
					})
				}))
			}),
			kit.Hspace(8),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.StepNumber(gtx, StepOf(card, it), theme.TextDim) }),
			kit.Hspace(8),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						l := u.Label(theme.FontUIBold, theme.TextSize, ink, uiview.FirstLineOf(it.CommitMessage()))
						l.MaxLines = 1
						return u.Area(id+":title", l.Layout)(gtx)
					}),
					layout.Rigid(u.Area(x.SecID("diff", ""), func(gtx layout.Context) layout.Dimensions {
						return u.diffStat(gtx, "1 file", d.added, d.removed)
					})),
				)
			}),
		)
	}
	var body []layout.FlexChild
	body = append(body, layout.Rigid(u.Area(x.SecID("files", ""), func(gtx layout.Context) layout.Dimensions {
		lines := []layout.FlexChild{layout.Rigid(u.Area(id+":where", u.NoteColour(teamCommitWhere(it), theme.TextDim)))}
		if left := teamLeftOutWords(it); left != "" {
			lines = append(lines, kit.Vspace(2), layout.Rigid(u.Area(id+":left-out", u.NoteColour(left, theme.TextDim))))
		}
		if words, link := u.teamOwnWords(card, it, d); words != "" {
			lines = append(lines, kit.Vspace(2), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
					layout.Flexed(1, u.Area(id+":yours", u.NoteColour(words, uiview.SourceInk(spacesettings.You)))),
					kit.Hspace(8),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if !card.Open() {
							return layout.Dimensions{}
						}
						return u.LinkSized(gtx, &w.Yours, id+":take-yours", link, theme.TextSizeSmall)
					}),
				)
			}))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, lines...)
	})))
	body = append(body, kit.Vspace(6), layout.Rigid(u.Area(x.SecID("message", ""), func(gtx layout.Context) layout.Dimensions {
		ed, editable := u.FieldOf(card, it, r, core.ParamMessage, true)
		parts := []layout.FlexChild{layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.shipFieldIn(gtx, id+":message", ed, editable, true, 96, uiview.AreaConcierge)
		})}
		if yours && card.Open() {
			parts = append(parts, kit.Vspace(3), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.teamYoursLine(gtx, id, proposed, &w.UseIt, true)
			}))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, parts...)
	})))
	if card.Open() && it.Problem != "" {
		body = append(body, kit.Vspace(3), layout.Rigid(u.Area(id+":problem", u.NoteColour(uiview.UpperFirst(it.Problem), theme.Danger))))
	}
	body = append(body, kit.Vspace(6), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		parts := []layout.FlexChild{layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.LinkSized(gtx, &w.Review, id+":review-files", "Review Files…", theme.TextSizeSmall)
		})}
		if u.SuggestShown(card, it) {
			parts = append(parts, kit.Hspace(14), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.LinkSized(gtx, &r.Suggest, id+":suggest", "Suggest a Change…", theme.TextSizeSmall)
			}))
		}
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, parts...)
	}))
	return layout.Inset{Left: 12, Right: 12, Top: 6, Bottom: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(head),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 49, Top: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx, body...)
				})
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if sug := u.RowSuggestion(card, it, r, id, large, 49); sug != nil {
					return sug(gtx)
				}
				return layout.Dimensions{}
			}),
		)
	})
}

func (u *ShipView) teamYoursLine(gtx layout.Context, id, proposed string, useIt *widget.Clickable, tag bool) layout.Dimensions {
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if !tag {
				return layout.Dimensions{}
			}
			return layout.Inset{Right: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.CardTag(gtx, "Yours", uiview.SourceInk(spacesettings.You))
			})
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "the Concierge wrote "+uiview.FirstLineOf(proposed))
			l.MaxLines = 1
			return u.Area(id+":message-yours", l.Layout)(gtx)
		}),
		kit.Hspace(8),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.Link(gtx, useIt, id+":message-use-it", "Use It")
		}),
	)
}

func (u *ShipView) diffStat(gtx layout.Context, what string, added, removed int) layout.Dimensions {
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
		layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, what).Layout),
		kit.Hspace(6),
		layout.Rigid(u.Label(theme.FontMono, theme.TextSizeSmall, theme.PROpen, "+"+Thousands(added)).Layout),
		kit.Hspace(4),
		layout.Rigid(u.Label(theme.FontMono, theme.TextSizeSmall, theme.Danger, "−"+Thousands(removed)).Layout),
	)
}

func (u *ShipView) reviewTeamCommit(card core.ApprovalCard, it core.ApprovalItem) {
	u.ReviewInSettings(card)
	if _, ok := u.ShownProposal(); !ok {
		return
	}
	for _, p := range u.ProposalPages(card) {
		if p.Commit == it.ID {
			u.WithProposal(func() { u.showProposalPage(p) })
			return
		}
	}
}

func teamCommitDone(card core.ApprovalCard) (core.ApprovalItem, bool) {
	it, ok := card.TeamCommitRow()
	return it, ok && it.Result == core.ResultDone && it.Out["commit"] != ""
}

func teamCommitDoneWords(it core.ApprovalItem) string {
	sha := it.Out["commit"]
	if len(sha) > 7 {
		sha = sha[:7]
	}
	return "committed as " + sha + " on " + kit.CmpOr(it.Step.Team.Branch, "its branch") + " · not pushed"
}

func (u *ShipView) RowOutputLink(gtx layout.Context, it core.ApprovalItem, r *uiview.ApprovalRow, id, output string) layout.Dimensions {
	if r.Team.OpenOutput.Clicked(gtx) {
		open := core.OpenOutputTab{Name: it.Title, Text: output}
		if it.TeamCommit() {
			open.WorktreeID, open.Name = it.Step.Worktree, "Commit in "+it.Step.Team.SpaceName
		}
		u.Sink().Push(open)
	}
	return u.LinkSized(gtx, &r.Team.OpenOutput, id+":open-output", "Open Output in a Tab", theme.TextSizeSmall)
}

const teamCommitPageFiles = 230

const teamDiffSplitMin = 560

func TeamDiffSplits(gtx layout.Context, width int) bool {
	return width >= gtx.Dp(teamDiffSplitMin)
}

func (u *ShipView) ProposalCommitPage(gtx layout.Context, card core.ApprovalCard, it core.ApprovalItem) layout.Dimensions {
	pv := u.ShipProposalWin()
	if pv.CommitMsg == nil {
		pv.CommitMsg = &widget.Editor{}
	}
	if pv.CommitYours.Clicked(gtx) && card.Open() {
		u.toggleTeamYours(card, it)
	}
	proposed, yours := it.Proposed[core.ParamMessage]
	if pv.CommitUseIt.Clicked(gtx) && yours {
		u.Sink().Push(core.EditApprovalItem{CardID: card.ID, ItemID: it.ID, Key: core.ParamMessage, Value: proposed})
	}
	u.syncCommitMessage(card, it)
	d := u.teamDiffOf(card, it)
	size := gtx.Constraints.Max
	gtx.Constraints = layout.Exact(size)
	kit.FillRect(gtx, size, theme.Bg)
	filesW := min(gtx.Dp(teamCommitPageFiles), size.X*2/5)
	return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints = layout.Exact(image.Pt(filesW, size.Y))
			kit.FillRect(gtx, gtx.Constraints.Max, kit.PaneColumnFill())
			return u.Area("proposal-commit:files", func(gtx layout.Context) layout.Dimensions {
				return u.commitPageFiles(gtx, card, it, d)
			})(gtx)
		}),
		layout.Rigid(uiview.Vline(theme.BorderLight)),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return u.commitPageDiff(gtx, card, it, d, yours, proposed)
		}),
	)
}

func (u *ShipView) syncCommitMessage(card core.ApprovalCard, it core.ApprovalItem) {
	pv := u.ShipProposalWin()
	ed := pv.CommitMsg
	v := it.CommitMessage()
	if pv.CommitOf != it.ID || v != pv.CommitSeen {
		pv.CommitOf, pv.CommitSeen, pv.CommitSent = it.ID, v, v
		if ed.Text() != v {
			ed.SetText(v)
		}
	}
	ed.ReadOnly = !card.Open()
	if text := ed.Text(); card.Open() && text != v && text != pv.CommitSent {
		pv.CommitSent = text
		u.Sink().Push(core.EditApprovalItem{CardID: card.ID, ItemID: it.ID, Key: core.ParamMessage, Value: text})
	}
}

func (u *ShipView) commitPageFiles(gtx layout.Context, card core.ApprovalCard, it core.ApprovalItem, d *TeamDiff) layout.Dimensions {
	pv := u.ShipProposalWin()
	t := it.Step.Team
	line := func(id, text string, ink kit.Colour, maxLines int) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontUI, theme.TextSizeSmall, ink, text)
			l.MaxLines = maxLines
			return u.Area(id, l.Layout)(gtx)
		})
	}
	group := func(text string) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 14, Bottom: 4}.Layout(gtx, u.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, text).Layout)
		})
	}
	children := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.StepNumber(gtx, StepOf(card, it), theme.TextDim) }),
				kit.Hspace(8),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					l := u.Label(theme.FontUIBold, theme.TextSizeNote, theme.Text, uiview.FirstLineOf(it.CommitMessage()))
					l.MaxLines = 2
					return u.Area("proposal-commit:title", l.Layout)(gtx)
				}),
			)
		}),
		kit.Vspace(4),
		layout.Rigid(u.Area("proposal-commit:stat", func(gtx layout.Context) layout.Dimensions {
			return u.diffStat(gtx, "1 file", d.added, d.removed)
		})),
		kit.Vspace(2),
		line("proposal-commit:where", "on "+kit.CmpOr(t.Branch, "its branch")+" in "+t.SpaceName+"'s main checkout · not pushed", theme.TextDim, 2),
		group("In this commit"),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.UniformInset(0.5).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return u.CheckFace(gtx, u.Icons().Tick, true, false, true)
					})
				}),
				kit.Hspace(6),
				layout.Flexed(1, u.Area("proposal-commit:file", u.Label(theme.FontMono, theme.TextSizeSmall, theme.Text, core.TeamFile).Layout)),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.diffStat(gtx, "", d.added, d.removed) }),
			)
		}),
	}
	if words, link := u.teamOwnWords(card, it, d); words != "" {
		children = append(children, kit.Vspace(6), line("proposal-commit:yours", words, theme.TextDim, 3),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !card.Open() {
					return layout.Dimensions{}
				}
				return layout.Inset{Top: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.LinkSized(gtx, &pv.CommitYours, "btn:proposal-commit-yours", link, theme.TextSizeSmall)
				})
			}))
	}
	if len(it.Step.LeftOut) > 0 {
		children = append(children, group("Left out"))
		for i, l := range it.Step.LeftOut {
			children = append(children, line("proposal-commit:left-out:"+uiview.Itoa(i), l.Path+", changed in the main checkout: not in this commit", theme.TextDim, 2), kit.Vspace(2))
		}
	}
	return layout.Inset{Left: 16, Right: 12, Top: 14, Bottom: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})
}

func (u *ShipView) commitPageDiff(gtx layout.Context, card core.ApprovalCard, it core.ApprovalItem, d *TeamDiff, yours bool, proposed string) layout.Dimensions {
	pv := u.ShipProposalWin()
	n := len(d.fd.Hunks)
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 14, Right: 14, Top: 9, Bottom: 9}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
					layout.Rigid(u.Label(theme.FontMono, theme.TextSizeSmall, theme.Text, core.TeamFile).Layout),
					kit.Hspace(8),
					layout.Rigid(u.Area("proposal-commit:differences", u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "· "+kit.Plural(n, "difference", "differences")).Layout)),
				)
			})
		}),
		layout.Rigid(kit.Hline(theme.BorderLight)),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 14, Right: 14, Top: 10, Bottom: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				if !d.diffed {
					return u.Area("proposal-commit:diff", u.NoteColour("the two texts are too far apart to compare here", theme.TextDim))(gtx)
				}
				return u.ShipCardDiff(gtx, "proposal-commit:diff", core.TeamFile, d.fd, d.next, TeamDiffSplits(gtx, gtx.Constraints.Max.X))
			})
		}),
		layout.Rigid(kit.Hline(theme.BorderLight)),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 14, Right: 14, Top: 10, Bottom: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				parts := []layout.FlexChild{
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(u.Label(theme.FontUIMedium, theme.TextSizeNote, theme.Text, "Message").Layout),
							layout.Flexed(1, layout.Spacer{}.Layout),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return u.ProposalTag(gtx, "proposal-commit:tag", yours)
							}),
						)
					}),
					kit.Vspace(6),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.shipField(gtx, "proposal-commit:message", pv.CommitMsg, card.Open(), true, 110)
					}),
				}
				if yours {
					parts = append(parts, kit.Vspace(4), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.teamYoursLine(gtx, "proposal-commit", proposed, &pv.CommitUseIt, false)
					}))
				} else {
					parts = append(parts, kit.Vspace(4), layout.Rigid(u.Area("proposal-commit:message-note", u.NoteColour("the commit's own field, as on a ship's commit step · Yours once you change it", theme.TextDim))))
				}
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, parts...)
			})
		}),
	)
}

func (u *ShipView) teamPushLink(gtx layout.Context, card core.ApprovalCard, w *CardWidgets, id string) layout.Dimensions {
	if !u.ProposalDone(card) {
		return layout.Dimensions{}
	}
	it, ok := teamCommitDone(card)
	if !ok {
		return layout.Dimensions{}
	}
	if w.Proposal.push.Clicked(gtx) {
		u.Sink().Push(core.RequestPush{WorktreeID: it.Step.Worktree})
	}
	return layout.Inset{Left: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return u.Link(gtx, &w.Proposal.push, id+":push", "Push…")
	})
}

func (u *ShipView) LookTeamCommit(gtx layout.Context, card core.ApprovalCard, it core.ApprovalItem, large bool) layout.Dimensions {
	cw := u.CardWidgets(card.ID)
	r := u.RowOf(card, it, large)
	u.RowInput(gtx, card, it, r)
	w := &r.Team
	prefix := "card:" + string(card.Caller)
	id := prefix + ":row:" + string(it.ID)
	r.View = uiview.RowView{Card: card, It: it, R: r, Id: id, Wide: large}
	x := &r.View
	if w.Review.Clicked(gtx) {
		u.reviewTeamCommit(card, it)
	}
	proposed, yours := it.Proposed[core.ParamMessage]
	if w.UseIt.Clicked(gtx) && yours && card.Open() {
		u.Sink().Push(core.EditApprovalItem{CardID: card.ID, ItemID: it.ID, Key: core.ParamMessage, Value: proposed})
	}
	d := u.teamDiffOf(card, it)
	own, _ := u.teamOwnWords(card, it, d)
	if own != "" {
		if w.Own.Update(gtx) && card.Open() {
			u.toggleTeamYours(card, it)
		} else {
			w.Own.Value = it.Param(core.ParamYours) == "true"
		}
	}
	r.Look = asksheet.Row{ID: string(it.ID), Kind: "Commit", Value: uiview.FirstLineOf(it.CommitMessage()), Mono: true, Faint: it.Off,
		Aside: "1 file ›", AsideClick: &w.Review, Sub: teamCommitLine(it), Facts: r.Look.Facts[:0]}
	row := &r.Look
	if cw.LookTicks {
		row.Check = asksheet.Check{Click: &r.Tick, On: !it.Off}
	}
	if yours {
		row.Aside = "yours · 1 file ›"
	}
	if card.Open() && it.Problem != "" {
		row.Facts = append(row.Facts, asksheet.Fact{ID: "problem", Kind: "Can't yet", Value: uiview.UpperFirst(it.Problem), Lost: true})
	}
	if card.Open() {
		value := row.Value
		row.Field = func(gtx layout.Context) layout.Dimensions {
			return u.ClickToEdit(gtx, card, it, r, core.ParamMessage, id+":message", true, func(gtx layout.Context) layout.Dimensions {
				ink := theme.Text
				if it.Off {
					ink = theme.TextFaint
				}
				l := u.Label(theme.FontMono, theme.TextSizeMono, ink, value)
				l.MaxLines = 0
				return u.Area(id+":value", l.Layout)(gtx)
			})
		}
	}
	var below []layout.FlexChild
	if own != "" {
		below = append(below, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return asksheet.TickLine(u.MenusOf(), gtx, &w.Own, id+":take-yours", ownEditsWords(d), it.Off || !card.Open())
		}))
	}
	if yours && card.Open() {
		below = append(below, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.teamYoursLine(gtx, id, proposed, &w.UseIt, false)
		}))
	}
	if len(below) > 0 {
		row.Below = func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, below...)
		}
	}
	return u.Area(x.SecID("files", ""), func(gtx layout.Context) layout.Dimensions {
		return asksheet.DrawRow(u.MenusOf(), gtx, prefix, row, cw.LookTicks, cw.LookKindW)
	})(gtx)
}
