package ui

import (
	"image"
	"strings"

	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/spacesettings"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type teamCommitWidgets struct {
	review, useIt, yours, openOutput widget.Clickable
}

type teamDiff struct {
	head, base, sig      string
	next                 string
	fd                   gitdiff.FileDiff
	diffed               bool
	added, removed       int
	ownAdded, ownRemoved int
}

func (u *UI) teamDiffOf(card core.ApprovalCard, it core.ApprovalItem) *teamDiff {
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
	if u.teamDiffs == nil {
		u.teamDiffs = map[core.ID]*teamDiff{}
	}
	d, ok := u.teamDiffs[it.ID]
	if ok && d.head == t.Head && d.base == base && d.sig == sig.String() {
		return d
	}
	d = &teamDiff{head: t.Head, base: base, sig: sig.String()}
	d.next = string(spacesettings.TeamTextAfter([]byte(base), changes))
	d.fd, d.diffed = gitdiff.DiffTexts(core.TeamFile, t.Head, d.next)
	d.added, d.removed = diffCounts(d.fd)
	if t.OwnEdits() {
		own, _ := gitdiff.DiffTexts(core.TeamFile, t.Head, t.Disk)
		d.ownAdded, d.ownRemoved = diffCounts(own)
	}
	u.teamDiffs[it.ID] = d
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
	return "commit on " + cmpOr(t.Branch, "its branch") + " in " + t.SpaceName + "'s main checkout · " + core.TeamFile + " only · nothing is pushed"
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

func (u *UI) teamOwnWords(card core.ApprovalCard, it core.ApprovalItem, d *teamDiff) (words, link string) {
	if !it.Step.Team.OwnEdits() || len(card.TeamChanges(it)) == 0 {
		return "", ""
	}
	n := "+" + itoa(d.ownAdded) + " −" + itoa(d.ownRemoved)
	if it.Param(core.ParamYours) == "true" {
		return "Your own changes in " + core.TeamFile + " (" + n + ") go in this commit", "Leave Them Out"
	}
	return "Your own changes in " + core.TeamFile + " (" + n + ") stay uncommitted", "Take Them In"
}

func (u *UI) toggleTeamYours(card core.ApprovalCard, it core.ApprovalItem) {
	v := "true"
	if it.Param(core.ParamYours) == "true" {
		v = ""
	}
	u.sink.Push(core.EditApprovalItem{CardID: card.ID, ItemID: it.ID, Key: core.ParamYours, Value: v})
}

func stepOf(card core.ApprovalCard, it core.ApprovalItem) int {
	for i, o := range card.Items {
		if o.ID == it.ID {
			return i + 1
		}
	}
	return 0
}

func (u *UI) teamCommitOnCard(gtx layout.Context, card core.ApprovalCard, it core.ApprovalItem, large bool) layout.Dimensions {
	r := u.rowOf(card, it, large)
	u.rowInput(gtx, card, it, r)
	w := &r.team
	id := "card:" + string(card.Caller) + ":row:" + string(it.ID)
	x := &rowView{card: card, it: it, r: r, id: id, wide: large}
	if w.review.Clicked(gtx) {
		u.reviewTeamCommit(card, it)
	}
	proposed, yours := it.Proposed[core.ParamMessage]
	if w.useIt.Clicked(gtx) && yours && card.Open() {
		u.sink.Push(core.EditApprovalItem{CardID: card.ID, ItemID: it.ID, Key: core.ParamMessage, Value: proposed})
	}
	if w.yours.Clicked(gtx) && card.Open() {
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
				ic, c := u.icons.checked, theme.Accent
				if it.Off {
					ic, c = u.icons.unchecked, theme.TextFaint
				}
				return r.tick.Layout(gtx, labelled(x.secID("tick", ""), func(gtx layout.Context) layout.Dimensions {
					return smallIconColour(gtx, ic, 16, c)
				}))
			}),
			hspace(8),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.stepNumber(gtx, stepOf(card, it), theme.TextDim) }),
			hspace(8),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						l := u.label(theme.FontUIBold, theme.TextSize, ink, firstLineOf(it.CommitMessage()))
						l.MaxLines = 1
						return u.area(id+":title", l.Layout)(gtx)
					}),
					layout.Rigid(u.area(x.secID("diff", ""), func(gtx layout.Context) layout.Dimensions {
						return u.diffStat(gtx, "1 file", d.added, d.removed)
					})),
				)
			}),
		)
	}
	var body []layout.FlexChild
	body = append(body, layout.Rigid(u.area(x.secID("files", ""), func(gtx layout.Context) layout.Dimensions {
		lines := []layout.FlexChild{layout.Rigid(u.area(id+":where", u.noteColour(teamCommitWhere(it), theme.TextDim)))}
		if left := teamLeftOutWords(it); left != "" {
			lines = append(lines, vspace(2), layout.Rigid(u.area(id+":left-out", u.noteColour(left, theme.TextDim))))
		}
		if words, link := u.teamOwnWords(card, it, d); words != "" {
			lines = append(lines, vspace(2), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
					layout.Flexed(1, u.area(id+":yours", u.noteColour(words, sourceInk(spacesettings.You)))),
					hspace(8),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if !card.Open() {
							return layout.Dimensions{}
						}
						return u.linkSized(gtx, &w.yours, id+":take-yours", link, theme.TextSizeSmall)
					}),
				)
			}))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, lines...)
	})))
	body = append(body, vspace(6), layout.Rigid(u.area(x.secID("message", ""), func(gtx layout.Context) layout.Dimensions {
		ed, editable := u.fieldOf(card, it, r, core.ParamMessage, true)
		parts := []layout.FlexChild{layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.shipFieldIn(gtx, id+":message", ed, editable, true, 96, areaConcierge)
		})}
		if yours && card.Open() {
			parts = append(parts, vspace(3), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.teamYoursLine(gtx, id, proposed, &w.useIt, true)
			}))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, parts...)
	})))
	if card.Open() && it.Problem != "" {
		body = append(body, vspace(3), layout.Rigid(u.area(id+":problem", u.noteColour(upperFirst(it.Problem), theme.Danger))))
	}
	body = append(body, vspace(6), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		parts := []layout.FlexChild{layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.linkSized(gtx, &w.review, id+":review-files", "Review Files…", theme.TextSizeSmall)
		})}
		if u.suggestShown(card, it) {
			parts = append(parts, hspace(14), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.linkSized(gtx, &r.suggest, id+":suggest", "Suggest a Change…", theme.TextSizeSmall)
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
				if sug := u.rowSuggestion(card, it, r, id, large, 49); sug != nil {
					return sug(gtx)
				}
				return layout.Dimensions{}
			}),
		)
	})
}

func (u *UI) teamYoursLine(gtx layout.Context, id, proposed string, useIt *widget.Clickable, tag bool) layout.Dimensions {
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if !tag {
				return layout.Dimensions{}
			}
			return layout.Inset{Right: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.cardTag(gtx, "Yours", sourceInk(spacesettings.You))
			})
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			l := u.label(theme.FontUI, theme.TextSizeSmall, sourceInk(spacesettings.You), "the Concierge wrote "+firstLineOf(proposed))
			l.MaxLines = 1
			return u.area(id+":message-yours", l.Layout)(gtx)
		}),
		hspace(8),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.link(gtx, useIt, id+":message-use-it", "Use It")
		}),
	)
}

func (u *UI) diffStat(gtx layout.Context, what string, added, removed int) layout.Dimensions {
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
		layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, what).Layout),
		hspace(6),
		layout.Rigid(u.label(theme.FontMono, theme.TextSizeSmall, theme.PROpen, "+"+itoa(added)).Layout),
		hspace(4),
		layout.Rigid(u.label(theme.FontMono, theme.TextSizeSmall, theme.Danger, "−"+itoa(removed)).Layout),
	)
}

func (u *UI) reviewTeamCommit(card core.ApprovalCard, it core.ApprovalItem) {
	u.reviewInSettings(card)
	if _, ok := u.shownProposal(); !ok {
		return
	}
	for _, p := range u.proposalPages(card) {
		if p.commit == it.ID {
			u.withProposal(func() { u.showProposalPage(p) })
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
	return "committed as " + sha + " on " + cmpOr(it.Step.Team.Branch, "its branch") + " · not pushed"
}

func (u *UI) teamOutputLink(gtx layout.Context, it core.ApprovalItem, r *approvalRow, id, output string) layout.Dimensions {
	if r.team.openOutput.Clicked(gtx) {
		u.sink.Push(core.OpenOutputTab{WorktreeID: it.Step.Worktree, Name: "Commit in " + it.Step.Team.SpaceName, Text: output})
	}
	return u.linkSized(gtx, &r.team.openOutput, id+":open-output", "Open Output in a Tab", theme.TextSizeSmall)
}

const teamCommitPageFiles = 230

const teamDiffSplitMin = 560

func teamDiffSplits(gtx layout.Context, width int) bool {
	return width >= gtx.Dp(teamDiffSplitMin)
}

func (u *UI) proposalCommitPage(gtx layout.Context, card core.ApprovalCard, it core.ApprovalItem) layout.Dimensions {
	pv := &u.settings.win.proposal
	if pv.commitMsg == nil {
		pv.commitMsg = &widget.Editor{}
	}
	if pv.commitYours.Clicked(gtx) && card.Open() {
		u.toggleTeamYours(card, it)
	}
	proposed, yours := it.Proposed[core.ParamMessage]
	if pv.commitUseIt.Clicked(gtx) && yours {
		u.sink.Push(core.EditApprovalItem{CardID: card.ID, ItemID: it.ID, Key: core.ParamMessage, Value: proposed})
	}
	u.syncCommitMessage(card, it)
	d := u.teamDiffOf(card, it)
	size := gtx.Constraints.Max
	gtx.Constraints = layout.Exact(size)
	fillRect(gtx, size, theme.Bg)
	filesW := min(gtx.Dp(teamCommitPageFiles), size.X*2/5)
	return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints = layout.Exact(image.Pt(filesW, size.Y))
			fillRect(gtx, gtx.Constraints.Max, theme.Surface)
			return u.area("proposal-commit:files", func(gtx layout.Context) layout.Dimensions {
				return u.commitPageFiles(gtx, card, it, d)
			})(gtx)
		}),
		layout.Rigid(vline(theme.BorderLight)),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return u.commitPageDiff(gtx, card, it, d, yours, proposed)
		}),
	)
}

func (u *UI) syncCommitMessage(card core.ApprovalCard, it core.ApprovalItem) {
	pv := &u.settings.win.proposal
	ed := pv.commitMsg
	v := it.CommitMessage()
	if pv.commitOf != it.ID || v != pv.commitSeen {
		pv.commitOf, pv.commitSeen, pv.commitSent = it.ID, v, v
		if ed.Text() != v {
			ed.SetText(v)
		}
	}
	ed.ReadOnly = !card.Open()
	if text := ed.Text(); card.Open() && text != v && text != pv.commitSent {
		pv.commitSent = text
		u.sink.Push(core.EditApprovalItem{CardID: card.ID, ItemID: it.ID, Key: core.ParamMessage, Value: text})
	}
}

func (u *UI) commitPageFiles(gtx layout.Context, card core.ApprovalCard, it core.ApprovalItem, d *teamDiff) layout.Dimensions {
	pv := &u.settings.win.proposal
	t := it.Step.Team
	line := func(id, text string, ink colour, maxLines int) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			l := u.label(theme.FontUI, theme.TextSizeSmall, ink, text)
			l.MaxLines = maxLines
			return u.area(id, l.Layout)(gtx)
		})
	}
	group := func(text string) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 14, Bottom: 4}.Layout(gtx, u.label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, text).Layout)
		})
	}
	children := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.stepNumber(gtx, stepOf(card, it), theme.TextDim) }),
				hspace(8),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					l := u.label(theme.FontUIBold, theme.TextSizeNote, theme.Text, firstLineOf(it.CommitMessage()))
					l.MaxLines = 2
					return u.area("proposal-commit:title", l.Layout)(gtx)
				}),
			)
		}),
		vspace(4),
		layout.Rigid(u.area("proposal-commit:stat", func(gtx layout.Context) layout.Dimensions {
			return u.diffStat(gtx, "1 file", d.added, d.removed)
		})),
		vspace(2),
		line("proposal-commit:where", "on "+cmpOr(t.Branch, "its branch")+" in "+t.SpaceName+"'s main checkout · not pushed", theme.TextDim, 2),
		group("In this commit"),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return smallIconColour(gtx, u.icons.checked, 15, theme.Accent)
				}),
				hspace(6),
				layout.Flexed(1, u.area("proposal-commit:file", u.label(theme.FontMono, theme.TextSizeSmall, theme.Text, core.TeamFile).Layout)),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.diffStat(gtx, "", d.added, d.removed) }),
			)
		}),
	}
	if words, link := u.teamOwnWords(card, it, d); words != "" {
		children = append(children, vspace(6), line("proposal-commit:yours", words, sourceInk(spacesettings.You), 3),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !card.Open() {
					return layout.Dimensions{}
				}
				return layout.Inset{Top: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.linkSized(gtx, &pv.commitYours, "btn:proposal-commit-yours", link, theme.TextSizeSmall)
				})
			}))
	}
	if len(it.Step.LeftOut) > 0 {
		children = append(children, group("Left out"))
		for i, l := range it.Step.LeftOut {
			children = append(children, line("proposal-commit:left-out:"+itoa(i), l.Path+", changed in the main checkout: not in this commit", theme.TextDim, 2), vspace(2))
		}
	}
	return layout.Inset{Left: 16, Right: 12, Top: 14, Bottom: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})
}

func (u *UI) commitPageDiff(gtx layout.Context, card core.ApprovalCard, it core.ApprovalItem, d *teamDiff, yours bool, proposed string) layout.Dimensions {
	pv := &u.settings.win.proposal
	n := len(d.fd.Hunks)
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 14, Right: 14, Top: 9, Bottom: 9}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
					layout.Rigid(u.label(theme.FontMono, theme.TextSizeSmall, theme.Text, core.TeamFile).Layout),
					hspace(8),
					layout.Rigid(u.area("proposal-commit:differences", u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "· "+plural(n, "difference", "differences")).Layout)),
				)
			})
		}),
		layout.Rigid(hline(theme.BorderLight)),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 14, Right: 14, Top: 10, Bottom: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				if !d.diffed {
					return u.area("proposal-commit:diff", u.noteColour("the two texts are too far apart to compare here", theme.TextDim))(gtx)
				}
				cd := u.cardDiffOf("proposal-commit:diff")
				cd.split = teamDiffSplits(gtx, gtx.Constraints.Max.X)
				return cd.layout(u, gtx, "proposal-commit:diff", core.TeamFile, d.fd, d.next)
			})
		}),
		layout.Rigid(hline(theme.BorderLight)),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 14, Right: 14, Top: 10, Bottom: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				parts := []layout.FlexChild{
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(u.label(theme.FontUIMedium, theme.TextSizeNote, theme.Text, "Message").Layout),
							layout.Flexed(1, layout.Spacer{}.Layout),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return u.proposalTag(gtx, "proposal-commit:tag", yours)
							}),
						)
					}),
					vspace(6),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.shipField(gtx, "proposal-commit:message", pv.commitMsg, card.Open(), true, 110)
					}),
				}
				if yours {
					parts = append(parts, vspace(4), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.teamYoursLine(gtx, "proposal-commit", proposed, &pv.commitUseIt, false)
					}))
				} else {
					parts = append(parts, vspace(4), layout.Rigid(u.area("proposal-commit:message-note", u.noteColour("the commit's own field, as on a ship's commit step · Yours once you change it", theme.TextDim))))
				}
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, parts...)
			})
		}),
	)
}

func (u *UI) teamPushLink(gtx layout.Context, card core.ApprovalCard, w *cardWidgets, id string) layout.Dimensions {
	if !u.proposalDone(card) {
		return layout.Dimensions{}
	}
	it, ok := teamCommitDone(card)
	if !ok {
		return layout.Dimensions{}
	}
	if w.proposal.push.Clicked(gtx) {
		u.sink.Push(core.RequestPush{WorktreeID: it.Step.Worktree})
	}
	return layout.Inset{Left: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return u.link(gtx, &w.proposal.push, id+":push", "Push…")
	})
}
