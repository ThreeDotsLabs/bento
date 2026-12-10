package shipview

import (
	"fmt"
	"image"
	"strconv"
	"strings"

	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type issueWidgets struct {
	comment         widget.Editor
	preview         uiview.WritePreview
	post            widget.Clickable
	close           kit.ActionClick
	closeMenu       menus.Menu
	run, closeRun   uiview.ActionRun
	dupOn           bool
	dup             widget.Editor
	dupGo, dupLeave widget.Clickable
	dupFocus        bool
	closingDup      int

	editOn             bool
	title              widget.Editor
	save, cancel       widget.Clickable
	edit               kit.ActionClick
	editRun            uiview.ActionRun
	focus              bool
	bodyOn             bool
	body               widget.Editor
	bodyPreview        uiview.WritePreview
	bodyEdit, bodySave widget.Clickable
	bodyCancel         widget.Clickable
	bodyRun            uiview.ActionRun
	bodyFocus          bool
	gears              [3]widget.Clickable
}

func (v *GitHubPageView) issueOf(ref string) *issueWidgets {
	if v.issues == nil {
		v.issues = map[string]*issueWidgets{}
	}
	w, ok := v.issues[ref]
	if !ok {
		w = &issueWidgets{}
		w.title.SingleLine, w.title.Submit = true, true
		w.dup.SingleLine, w.dup.Submit = true, true
		w.closeMenu.Area.Activation = pointer.ButtonPrimary
		v.issues[ref] = w
	}
	return w
}

func issueAct(u *ShipView, wt core.Worktree, p core.Pane, d forge.IssueDetail, kind core.IssueActionKind) core.IssueAction {
	act := core.IssueAction{Repo: repoRefOf(p.Link), Number: d.Number, Kind: kind, Link: p.Link}
	for _, sp := range u.State().Spaces {
		for _, w := range sp.Worktrees {
			if w.ID == wt.ID {
				act.SpaceID = sp.ID
			}
		}
	}
	return act
}

func (v *GitHubPageView) handleIssue(u *ShipView, gtx layout.Context, wt core.Worktree, p core.Pane, d forge.IssueDetail) {
	w := v.issueOf(p.Link)
	open := d.State != "CLOSED"
	if u.PendingIssueEdit == p.Link {
		u.PendingIssueEdit = ""
		w.startEdit(d)
	}
	if u.PendingIssueDuplicate == p.Link {
		u.PendingIssueDuplicate = ""
		w.dupOn, w.dupFocus = open, open
	}
	if _, done, ok := w.run.Poll(u.RunHost(), gtx); done && ok {
		w.comment.SetText("")
	}
	if _, done, ok := w.closeRun.Poll(u.RunHost(), gtx); done && ok {
		w.comment.SetText("")
		w.dupOn = false
		w.dup.SetText("")
	}
	if _, done, ok := w.editRun.Poll(u.RunHost(), gtx); done && ok {
		w.editOn = false
	}
	if _, done, ok := w.bodyRun.Poll(u.RunHost(), gtx); done && ok {
		w.bodyOn = false
	}
	text := strings.TrimSpace(w.comment.Text())
	posted := w.post.Clicked(gtx)
	if sent, _ := uiview.SubmitChord(gtx, &w.comment); sent {
		posted = true
	}
	if posted && text != "" && !w.run.Running() {
		act := issueAct(u, wt, p, d, core.IssueComment)
		act.Comment = text
		w.run.Start(u.RunHost(), gtx, act)
	}
	if w.close.Clicked(gtx) && !w.closeRun.Running() {
		if open {
			u.ShareClick(keymap.IssueClose)
			v.closeIssue(u, gtx, wt, p, d, core.IssueReasonCompleted, 0)
		} else {
			u.ShareClick(keymap.IssueReopen)
			w.closeRun.Start(u.RunHost(), gtx, issueAct(u, wt, p, d, core.IssueReopen))
		}
	}
	dupGo := w.dupGo.Clicked(gtx)
	for {
		ev, ok := w.dup.Update(gtx)
		if !ok {
			break
		}
		if _, ok := ev.(widget.SubmitEvent); ok {
			dupGo = true
		}
	}
	if w.dupLeave.Clicked(gtx) || w.dupOn && escaped(gtx, &w.dup) {
		w.dupOn = false
	}
	if dupGo && w.dupOn && dupWhy(w, d) == "" {
		n, _ := strconv.Atoi(strings.TrimPrefix(strings.TrimSpace(w.dup.Text()), "#"))
		v.closeIssue(u, gtx, wt, p, d, core.IssueReasonDuplicate, n)
	}

	if w.edit.Clicked(gtx) {
		u.ShareClick(keymap.IssueEdit)
		w.startEdit(d)
	}
	if w.cancel.Clicked(gtx) || w.editOn && escaped(gtx, &w.title) {
		w.editOn = false
	}
	saved := w.save.Clicked(gtx)
	if w.editOn {
		for {
			ev, ok := w.title.Update(gtx)
			if !ok {
				break
			}
			if _, ok := ev.(widget.SubmitEvent); ok {
				saved = true
			}
		}
	}
	if saved && w.editOn && !w.editRun.Running() {
		t := strings.TrimSpace(w.title.Text())
		switch {
		case t == "":
		case t == d.Title:
			w.editOn = false
		default:
			act := issueAct(u, wt, p, d, core.IssueEdit)
			act.Title = &t
			w.editRun.Start(u.RunHost(), gtx, act)
		}
	}
	w.title.ReadOnly = w.editRun.Running()

	if w.bodyEdit.Clicked(gtx) {
		w.bodyOn, w.bodyFocus = true, true
		w.body.SetText(d.Body)
	}
	if w.bodyCancel.Clicked(gtx) || w.bodyOn && escaped(gtx, &w.body) {
		w.bodyOn = false
	}
	bodySaved := w.bodySave.Clicked(gtx)
	if sent, _ := uiview.SubmitChord(gtx, &w.body); sent {
		bodySaved = true
	}
	if bodySaved && w.bodyOn && !w.bodyRun.Running() {
		if b := w.body.Text(); strings.TrimSpace(b) == strings.TrimSpace(d.Body) {
			w.bodyOn = false
		} else {
			act := issueAct(u, wt, p, d, core.IssueEdit)
			act.Body = &b
			w.bodyRun.Start(u.RunHost(), gtx, act)
		}
	}
	w.body.ReadOnly = w.bodyRun.Running()

	for i, field := range []core.IssueActionKind{core.IssueAssignees, core.IssueLabels, core.IssueMilestone} {
		if w.gears[i].Clicked(gtx) {
			u.OpenPicker(issuePickerSpec(u, wt, p, d, field))
		}
	}
}

func issuePickerSpec(u *ShipView, wt core.Worktree, p core.Pane, d forge.IssueDetail, field core.IssueActionKind) uiview.PickerSpec {
	act := issueAct(u, wt, p, d, field)
	spec := uiview.PickerSpec{Field: field, Repo: act.Repo, Number: d.Number, SpaceID: act.SpaceID, Link: p.Link}
	switch field {
	case core.IssueAssignees:
		spec.Has = d.Assignees
	case core.IssueLabels:
		spec.Has = d.Labels
	case core.IssueMilestone:
		if d.Milestone != "" {
			spec.Has = []string{d.Milestone}
		}
	}
	return spec
}

func (v *GitHubPageView) closeIssue(u *ShipView, gtx layout.Context, wt core.Worktree, p core.Pane, d forge.IssueDetail, reason string, dup int) {
	w := v.issueOf(p.Link)
	if w.closeRun.Running() {
		return
	}
	act := issueAct(u, wt, p, d, core.IssueClose)
	act.Reason, act.DuplicateOf = reason, dup
	act.Comment = strings.TrimSpace(w.comment.Text())
	w.closeRun.Start(u.RunHost(), gtx, act)
	w.closingDup = dup
}

func dupWhy(w *issueWidgets, d forge.IssueDetail) string {
	t := strings.TrimPrefix(strings.TrimSpace(w.dup.Text()), "#")
	n, err := strconv.Atoi(t)
	switch {
	case t == "":
		return "Type the number of the issue it duplicates"
	case err != nil || n <= 0:
		return "The issue's number, as 12 or #12"
	case n == d.Number:
		return fmt.Sprintf("#%d can't be a duplicate of itself", n)
	}
	return ""
}

func (w *issueWidgets) startEdit(d forge.IssueDetail) {
	w.editOn, w.focus = true, true
	w.title.SetText(d.Title)
	w.title.SetCaret(w.title.Len(), w.title.Len())
}

func (v *GitHubPageView) issueTitleFields(u *ShipView, gtx layout.Context, w *issueWidgets) layout.Dimensions {
	if w.focus {
		w.focus = false
		gtx.Execute(key.FocusCmd{Tag: &w.title})
	}
	empty := strings.TrimSpace(w.title.Text()) == ""
	var load kit.Load
	if w.editRun.Running() {
		load = kit.Load{What: "GitHub is saving the issue's title", Op: "issue/edit", Since: w.editRun.Since()}
	}
	return u.UnderLoad(gtx, "issue-edit-wait", load, layout.Inset{}, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return u.Box(gtx, theme.Accent, theme.Bg, func(gtx layout.Context) layout.Dimensions {
							u.TextField(&w.title, uiview.AreaPane)
							es := u.Editor(&w.title, "Title")
							es.Font, es.TextSize, es.Color, es.HintColor, es.SelectionColor = theme.FontUIBold, theme.TextSizeTitle, theme.Text, theme.TextFaint, theme.TextSelection
							return u.Area("field:issue-edit-title", es.Layout)(gtx)
						})
					}),
					kit.Hspace(theme.Pad),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.TipWith(gtx, "tip:issue-edit-cancel", "Cancel", "Esc", kit.TipBelow, func(gtx layout.Context) layout.Dimensions {
							return u.Button(gtx, &w.cancel, "btn:issue-edit-cancel", "Cancel", false)
						})
					}),
					kit.Hspace(theme.PadSmall),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if empty && !w.editRun.Running() {
							return u.DisabledButton(gtx, "btn:issue-edit-save", "Save", "The title can't be empty")
						}
						return u.TipWith(gtx, "tip:issue-edit-save", "Save", keymap.KeyWord(key.NameReturn), kit.TipBelow, func(gtx layout.Context) layout.Dimensions {
							return u.BusyButton(gtx, &w.save, "btn:issue-edit-save", "Save", true, w.editRun.Running())
						})
					}),
				)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !w.editRun.Refused {
					return layout.Dimensions{}
				}
				return layout.Inset{Top: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.Refusal(gtx, "issue-edit", &w.editRun)
				})
			}),
		)
	})
}

func (v *GitHubPageView) issueEditButton(u *ShipView, gtx layout.Context, w *issueWidgets) layout.Dimensions {
	return u.ActionTip(gtx, "tip:issue-edit", "Edit Title", keymap.IssueEdit, kit.TipBelow, func(gtx layout.Context) layout.Dimensions {
		return u.SmallButton(gtx, u.For(&w.edit, keymap.IssueEdit), "btn:issue-edit", "Edit", false)
	})
}

func (v *GitHubPageView) issueBody(u *ShipView, gtx layout.Context, d forge.IssueDetail, w *issueWidgets, open func(string)) layout.Dimensions {
	if w.bodyOn {
		if w.bodyFocus {
			w.bodyFocus = false
			gtx.Execute(key.FocusCmd{Tag: &w.body})
		}
		return u.BoxPadded(gtx, theme.Accent, theme.Surface, prCardPad, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return writeOrPreview(u, open, gtx, "issue-edit-body", &w.bodyPreview, w.body.Text(), func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.Y = gtx.Dp(120)
						gtx.Constraints.Max.Y = gtx.Dp(420)
						return u.Box(gtx, theme.BorderLight, theme.Bg, func(gtx layout.Context) layout.Dimensions {
							u.TextField(&w.body, uiview.AreaPane)
							es := u.Editor(&w.body, "Describe the issue")
							es.Font, es.TextSize, es.Color, es.HintColor, es.SelectionColor = theme.FontUI, theme.TextSize, theme.Text, theme.TextFaint, theme.TextSelection
							return u.Area("field:issue-edit-body", es.Layout)(gtx)
						})
					})
				}),
				kit.Vspace(theme.PadSmall),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions { return u.Refusal(gtx, "issue-edit-body", &w.bodyRun) }),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.TipWith(gtx, "tip:issue-edit-body-cancel", "Cancel", "Esc", kit.TipAbove, func(gtx layout.Context) layout.Dimensions {
								return u.Button(gtx, &w.bodyCancel, "btn:issue-edit-body-cancel", "Cancel", false)
							})
						}),
						kit.Hspace(theme.PadSmall),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.TipWith(gtx, "tip:issue-edit-body-save", "Save", uiview.SubmitHint(), kit.TipAbove, func(gtx layout.Context) layout.Dimensions {
								return u.BusyButton(gtx, &w.bodySave, "btn:issue-edit-body-save", "Save", true, w.bodyRun.Running())
							})
						}),
					)
				}),
			)
		})
	}
	body := strings.TrimSpace(d.Body)
	if body == "" {
		body = "No description provided."
	}
	edit := func(gtx layout.Context) layout.Dimensions {
		return u.SmallButton(gtx, &w.bodyEdit, "btn:issue-edit-body", "Edit", false)
	}
	var load kit.Load
	if w.bodyRun.Running() {
		load = kit.Load{What: "GitHub is saving the issue's description", Op: "issue/edit", Since: w.bodyRun.Since()}
	}
	return u.UnderLoad(gtx, "issue-edit-body-wait", load, layout.Inset{}, func(gtx layout.Context) layout.Dimensions {
		return prCardWith(u, gtx, fmt.Sprintf("gh-issue-body:%d", d.Number), d.Author, "opened this", body, issueWhen(gtx.Now, d.Created), "", open, edit)
	})
}

func (v *GitHubPageView) issueCommentBox(u *ShipView, gtx layout.Context, wt core.Worktree, p core.Pane, d forge.IssueDetail) layout.Dimensions {
	w := v.issueOf(p.Link)
	open := d.State != "CLOSED"
	closeLabel := func() string {
		switch {
		case !open:
			return "Reopen Issue"
		case strings.TrimSpace(w.comment.Text()) != "":
			return "Close with Comment"
		}
		return "Close Issue"
	}
	postLabel := "Comment"
	if w.run.Refused {
		postLabel = "Try Again"
	}
	var load kit.Load
	switch {
	case w.run.Running():
		load = kit.Load{What: "GitHub is posting the comment", Op: "issue/comment", Since: w.run.Since()}
	case w.closeRun.Running() && open && w.closingDup > 0:
		load = kit.Load{What: fmt.Sprintf("GitHub is closing #%d as a duplicate of #%d", d.Number, w.closingDup), Op: "issue/close", Since: w.closeRun.Since()}
	case w.closeRun.Running() && open:
		load = kit.Load{What: "GitHub is closing the issue", Op: "issue/close", Since: w.closeRun.Since()}
	case w.closeRun.Running():
		load = kit.Load{What: "GitHub is reopening the issue", Op: "issue/reopen", Since: w.closeRun.Since()}
	}
	return u.UnderLoad(gtx, "issue-actions-wait", load, layout.Inset{Bottom: theme.Pad}, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: theme.Pad, Bottom: theme.Pad * 3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return writeOrPreview(u, u.LinksIn(wt), gtx, "issue-comment", &w.preview, w.comment.Text(), func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.Y = gtx.Dp(84)
						gtx.Constraints.Max.Y = gtx.Dp(240)
						field := func(gtx layout.Context) layout.Dimensions {
							u.TextField(&w.comment, uiview.AreaPane)
							es := u.Editor(&w.comment, "Leave a comment on the issue")
							es.Font, es.TextSize, es.Color, es.HintColor, es.SelectionColor = theme.FontUI, theme.TextSize, theme.Text, theme.TextFaint, theme.TextSelection
							return u.Area("field:issue-comment", es.Layout)(gtx)
						}
						return u.AreaWell(gtx, theme.BorderLight, field)
					})
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if !w.dupOn {
						return layout.Dimensions{}
					}
					return layout.Inset{Top: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return v.dupRow(u, gtx, w, d) })
				}),
				kit.Vspace(theme.PadSmall),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							if w.closeRun.Refused {
								return u.Refusal(gtx, "issue-close", &w.closeRun)
							}
							return u.Refusal(gtx, "issue-comment", &w.run)
						}),
						kit.Hspace(theme.Pad),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							key := keymap.IssueClose
							if !open {
								key = keymap.IssueReopen
							}
							label := closeLabel()
							rec := op.Record(gtx.Ops)
							bd := u.ButtonTip(gtx, "tip:issue-close", label, &w.close, key, kit.TipAbove, func(gtx layout.Context) layout.Dimensions {
								return u.BusyButton(gtx, &w.close.Clickable, "btn:issue-close", label, false, w.closeRun.Running())
							})
							button := rec.Stop()
							button.Add(gtx.Ops)
							if !open {
								return bd
							}
							items := closeIssueItems(func(reason string) {
								act := issueAct(u, wt, p, d, core.IssueClose)
								act.Reason, act.Comment = reason, strings.TrimSpace(w.comment.Text())
								w.closeRun.StartAt(u.RunHost(), gtx.Now, act)
								w.closingDup = 0
							}, func() { w.dupOn, w.dupFocus = true, true })
							gap := gtx.Dp(2)
							off := op.Offset(image.Pt(bd.Size.X+gap, 0)).Push(gtx.Ops)
							ad := u.Tipped(gtx, "tip:issue-close-menu", "Close as Completed, Not Planned or a Duplicate of…", func(gtx layout.Context) layout.Dimensions {
								return w.closeMenu.Layout(u.MenusOf(), gtx, u.Area("btn:issue-close-menu", func(gtx layout.Context) layout.Dimensions {
									size := image.Pt(gtx.Dp(28), bd.Size.Y)
									kit.PlainFace(gtx, size, false, false)
									ic := gtx.Dp(14)
									at := op.Offset(image.Pt((size.X-ic)/2, (size.Y-ic)/2)).Push(gtx.Ops)
									kit.SmallIconColour(gtx, u.Icons().Expanded, 14, theme.TextDim)
									at.Pop()
									return layout.Dimensions{Size: size}
								}), items)
							})
							off.Pop()
							return layout.Dimensions{Size: image.Pt(bd.Size.X+gap+ad.Size.X, max(bd.Size.Y, ad.Size.Y)), Baseline: bd.Baseline}
						}),
						kit.Hspace(theme.Pad),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if strings.TrimSpace(w.comment.Text()) == "" && !w.run.Running() {
								return u.DisabledButton(gtx, "btn:issue-comment", postLabel, "Write the comment first")
							}
							return u.TipWith(gtx, "tip:issue-comment", postLabel, uiview.SubmitHint(), kit.TipAbove, func(gtx layout.Context) layout.Dimensions {
								return u.BusyButton(gtx, &w.post, "btn:issue-comment", postLabel, true, w.run.Running())
							})
						}),
					)
				}),
			)
		})
	})
}

func (v *GitHubPageView) dupRow(u *ShipView, gtx layout.Context, w *issueWidgets, d forge.IssueDetail) layout.Dimensions {
	if w.dupFocus {
		w.dupFocus = false
		gtx.Execute(key.FocusCmd{Tag: &w.dup})
	}
	why := dupWhy(w, d)
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, fmt.Sprintf("Close #%d as a duplicate of #", d.Number)).Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X, gtx.Constraints.Max.X = gtx.Dp(90), gtx.Dp(90)
			return u.Box(gtx, theme.Accent, theme.Bg, func(gtx layout.Context) layout.Dimensions {
				u.TextField(&w.dup, uiview.AreaPane)
				es := u.Editor(&w.dup, "12")
				es.Font, es.TextSize, es.Color, es.HintColor, es.SelectionColor = theme.FontUI, theme.TextSize, theme.Text, theme.TextFaint, theme.TextSelection
				return u.Area("field:issue-duplicate-of", es.Layout)(gtx)
			})
		}),
		layout.Flexed(1, layout.Spacer{}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.Button(gtx, &w.dupLeave, "btn:issue-duplicate-cancel", "Cancel", false)
		}),
		kit.Hspace(theme.PadSmall),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if why != "" {
				return u.DisabledButton(gtx, "btn:issue-duplicate-close", "Close as Duplicate", why)
			}
			return u.BusyButton(gtx, &w.dupGo, "btn:issue-duplicate-close", "Close as Duplicate", false, w.closeRun.Running())
		}),
	)
}

func (v *GitHubPageView) issueGear(u *ShipView, w *issueWidgets) func(section string) layout.Widget {
	return func(section string) layout.Widget {
		i := map[string]int{"Assignees": 0, "Labels": 1, "Milestone": 2}
		n, ok := i[section]
		if !ok {
			return nil
		}
		return sideGear(u, &w.gears[n], section)
	}
}

func sideGear(u *ShipView, c *widget.Clickable, section string) layout.Widget {
	id := "side-gear:" + strings.ToLower(section)
	return func(gtx layout.Context) layout.Dimensions {
		return u.Tipped(gtx, id, "Change "+section, func(gtx layout.Context) layout.Dimensions {
			return u.IconButton(gtx, c, id, u.Icons().Settings, false, 14)
		})
	}
}

func issueStateWords(d forge.IssueDetail) (pill, reason string) {
	if d.State != "CLOSED" {
		return "Open", ""
	}
	switch d.StateReason {
	case "NOT_PLANNED":
		return "Closed", "not planned"
	case "DUPLICATE":
		return "Closed", "a duplicate"
	case "COMPLETED":
		return "Closed", "completed"
	}
	return "Closed", ""
}

func (u *ShipView) IssueInFront() (core.Worktree, core.Pane, forge.IssueDetail, bool) {
	wt, ok := u.State().ActiveWorktree()
	if !ok || u.GitHubPages == nil {
		return core.Worktree{}, core.Pane{}, forge.IssueDetail{}, false
	}
	tab, ok := u.State().ActiveTab()
	if !ok || len(tab.Panes) == 0 || tab.Active().Kind != core.PaneGitHub || tab.Active().PR > 0 {
		return core.Worktree{}, core.Pane{}, forge.IssueDetail{}, false
	}
	p := tab.Active()
	page, ok := u.GitHubPages.GitHubPage(p.Link, false)
	if !ok || page.Issue == nil {
		return core.Worktree{}, core.Pane{}, forge.IssueDetail{}, false
	}
	return wt, p, *page.Issue, true
}

func (u *ShipView) IssueKey(kind core.IssueActionKind) {
	name := map[core.IssueActionKind]string{core.IssueClose: "Close Issue", core.IssueReopen: "Reopen Issue", core.IssueEdit: "Edit Issue"}[kind]
	wt, p, d, ok := u.IssueInFront()
	why := ""
	switch {
	case !ok:
		why = "No issue in front: open one from the Pull Requests panel's Issues, or from its link"
	case kind == core.IssueClose && d.State == "CLOSED":
		why = fmt.Sprintf("#%d is closed already", d.Number)
	case kind == core.IssueReopen && d.State != "CLOSED":
		why = fmt.Sprintf("#%d is open", d.Number)
	}
	if why != "" {
		u.Sink().Push(core.AddNotice{Notice: core.Notice{Title: name, Body: why}})
		return
	}
	w := u.GitHub.issueOf(p.Link)
	switch kind {
	case core.IssueEdit:
		w.startEdit(d)
	case core.IssueClose:
		act := issueAct(u, wt, p, d, core.IssueClose)
		act.Reason, act.Comment = core.IssueReasonCompleted, strings.TrimSpace(w.comment.Text())
		w.closeRun.StartAt(u.RunHost(), u.Now(), act)
		w.closingDup = 0
	case core.IssueReopen:
		w.closeRun.StartAt(u.RunHost(), u.Now(), issueAct(u, wt, p, d, core.IssueReopen))
	}
}

func writeOrPreview(u *ShipView, open func(link string), gtx layout.Context, id string, wp *uiview.WritePreview, text string, field layout.Widget) layout.Dimensions {
	return u.WriteOrPreview(gtx, id, wp, text, field, open)
}
