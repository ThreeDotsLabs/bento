package shipview

import (
	"fmt"
	"strings"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type prEdit struct {
	on           bool
	title        widget.Editor
	base         kit.Combo
	save, cancel widget.Clickable
	edit         kit.ActionClick
	run          uiview.ActionRun
	focus        bool

	bodyOn                         bool
	body                           widget.Editor
	preview                        uiview.WritePreview
	bodyEdit, bodySave, bodyCancel widget.Clickable
	bodyRun                        uiview.ActionRun
	bodyFocus                      bool
}

func (v *PrTabView) EditOf(key core.PRKey) *prEdit {
	if v.Edits == nil {
		v.Edits = map[core.PRKey]*prEdit{}
	}
	e, ok := v.Edits[key]
	if !ok {
		e = &prEdit{}
		e.title.SingleLine, e.title.Submit = true, true
		v.Edits[key] = e
	}
	return e
}

func (e *prEdit) startHead(d forge.Detail, list forge.PRList) {
	e.on, e.focus = true, true
	e.title.SetText(d.PR.Title)
	e.title.SetCaret(e.title.Len(), e.title.Len())
	e.base.SetText(d.PR.BaseRef)
	e.base.Options = prBaseOptions(d, list)
}

func prBaseOptions(d forge.Detail, list forge.PRList) []string {
	seen := map[string]bool{d.PR.HeadRef: true, "": true}
	var out []string
	add := func(b string) {
		if !seen[b] {
			seen[b] = true
			out = append(out, b)
		}
	}
	add(d.PR.BaseRef)
	add(list.Info.DefaultBranch)
	for _, pr := range list.PRs {
		add(pr.HeadRef)
	}
	return out
}

func (e *prEdit) headChange(d forge.Detail) core.PRChange {
	var ch core.PRChange
	if t := strings.TrimSpace(e.title.Text()); t != "" && t != d.PR.Title {
		ch.Title = &t
	}
	if b := strings.TrimSpace(e.base.Ed.Text()); b != "" && b != d.PR.BaseRef {
		ch.Base = &b
	}
	return ch
}

func (e *prEdit) saveWhy(u *ShipView, wt core.Worktree, d forge.Detail) string {
	if strings.TrimSpace(e.title.Text()) == "" {
		return "The title can't be empty"
	}
	b := strings.TrimSpace(e.base.Ed.Text())
	switch {
	case b == "":
		return "Choose the branch it merges into"
	case b == d.PR.HeadRef:
		return fmt.Sprintf("%s is #%d's own branch: it can't merge into itself", b, d.PR.Number)
	case b != d.PR.BaseRef:
		if _, state := u.Pulls().BaseCompare(wt.ID, d.PR.Number, b); state == "reading" {
			return "Reading how " + b + " compares"
		} else if state != "" {
			return state
		}
	}
	return ""
}

func (v *PrTabView) handleEdit(u *ShipView, gtx layout.Context, wt core.Worktree, d forge.Detail, list forge.PRList) {
	key := u.State().PRKeyOf(wt.ID, d.PR.Number)
	e := v.EditOf(key)
	if u.PendingPREdit == key {
		u.PendingPREdit = core.PRKey{}
		if d.PR.Open() && closeAllowed(d, u.WordsOf(wt.ID)) == "" {
			e.startHead(d, list)
		}
	}
	if !d.PR.Open() {
		e.on, e.bodyOn = false, false
	}
	if _, done, ok := e.run.Poll(u.RunHost(), gtx); done && ok {
		e.on = false
	}
	if _, done, ok := e.bodyRun.Poll(u.RunHost(), gtx); done && ok {
		e.bodyOn = false
	}
	if e.edit.Clicked(gtx) && d.PR.Open() && closeAllowed(d, u.WordsOf(wt.ID)) == "" {
		u.ShareClick(keymap.PREdit)
		e.startHead(d, list)
	}
	if e.cancel.Clicked(gtx) {
		e.on = false
	}
	saved := e.save.Clicked(gtx)
	if e.on {
		e.base.Update(gtx)
		for {
			ev, ok := e.title.Update(gtx)
			if !ok {
				break
			}
			if _, ok := ev.(widget.SubmitEvent); ok {
				saved = true
			}
		}
		if escaped(gtx, &e.title) || escaped(gtx, &e.base.Ed) && !e.base.Open {
			e.on = false
		}
	}
	if saved && e.on && !e.run.Running() && e.saveWhy(u, wt, d) == "" {
		if ch := e.headChange(d); ch.Empty() {
			e.on = false
		} else {
			e.run.Start(u.RunHost(), gtx, core.PRAction{WorktreeID: wt.ID, Number: d.PR.Number, Kind: core.PREdit, Change: ch})
		}
	}
	e.title.ReadOnly = e.run.Running()

	if e.bodyEdit.Clicked(gtx) && d.PR.Open() && closeAllowed(d, u.WordsOf(wt.ID)) == "" {
		e.bodyOn, e.bodyFocus = true, true
		e.body.SetText(d.Body)
	}
	if e.bodyCancel.Clicked(gtx) || e.bodyOn && escaped(gtx, &e.body) {
		e.bodyOn = false
	}
	bodySaved := e.bodySave.Clicked(gtx)
	if sent, _ := uiview.SubmitChord(gtx, &e.body); sent {
		bodySaved = true
	}
	if bodySaved && e.bodyOn && !e.bodyRun.Running() {
		if b := e.body.Text(); strings.TrimSpace(b) == strings.TrimSpace(d.Body) {
			e.bodyOn = false
		} else {
			e.bodyRun.Start(u.RunHost(), gtx, core.PRAction{WorktreeID: wt.ID, Number: d.PR.Number, Kind: core.PREdit, Change: core.PRChange{Body: &b}})
		}
	}
	e.body.ReadOnly = e.bodyRun.Running()
}

func escaped(gtx layout.Context, tag event.Tag) bool {
	pressed := false
	for {
		ev, ok := gtx.Event(key.Filter{Focus: tag, Name: key.NameEscape})
		if !ok {
			return pressed
		}
		if e, ok := ev.(key.Event); ok && e.State == key.Press {
			pressed = true
		}
	}
}

func (v *PrTabView) editButton(u *ShipView, gtx layout.Context, wt core.Worktree, d forge.Detail) layout.Dimensions {
	if !d.PR.Open() {
		return layout.Dimensions{}
	}
	e := v.EditOf(u.State().PRKeyOf(wt.ID, d.PR.Number))
	if why := closeAllowed(d, u.WordsOf(wt.ID)); why != "" {
		return u.Tipped(gtx, "tip:pr-edit", strings.Replace(why, "close or reopen", "edit", 1), u.Area("btn:pr-edit:disabled", u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextFaint, "Edit").Layout))
	}
	return u.ActionTip(gtx, "tip:pr-edit", "Edit Title and Base", keymap.PREdit, kit.TipBelow, func(gtx layout.Context) layout.Dimensions {
		return u.SmallButton(gtx, u.For(&e.edit, keymap.PREdit), "btn:pr-edit", "Edit", false)
	})
}

func (v *PrTabView) titleFields(u *ShipView, gtx layout.Context, wt core.Worktree, d forge.Detail, e *prEdit) layout.Dimensions {
	if e.focus {
		e.focus = false
		gtx.Execute(key.FocusCmd{Tag: &e.title})
	}
	label := "Save"
	if e.headChange(d).Base != nil {
		label = "Change Base"
	}
	why := e.saveWhy(u, wt, d)
	var load kit.Load
	if e.run.Running() {
		w := u.WordsOf(wt.ID)
		load = kit.Load{What: w.Site + " is saving " + w.Ref(d.PR.Number) + "'s title", Op: "pr/edit", Since: e.run.Since()}
	}
	return u.UnderLoad(gtx, "pr-edit-wait", load, layout.Inset{}, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return u.Box(gtx, theme.Accent, theme.Bg, func(gtx layout.Context) layout.Dimensions {
					u.TextField(&e.title, uiview.AreaPane)
					es := u.Editor(&e.title, "Title")
					es.Font, es.TextSize, es.Color, es.HintColor, es.SelectionColor = theme.FontUIBold, theme.TextSizeTitle, theme.Text, theme.TextFaint, theme.TextSelection
					return u.Area("field:pr-edit-title", es.Layout)(gtx)
				})
			}),
			kit.Hspace(theme.Pad),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.TipWith(gtx, "tip:pr-edit-cancel", "Cancel", "Esc", kit.TipBelow, func(gtx layout.Context) layout.Dimensions {
					return u.Button(gtx, &e.cancel, "btn:pr-edit-cancel", "Cancel", false)
				})
			}),
			kit.Hspace(theme.PadSmall),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if why != "" && !e.run.Running() {
					return u.DisabledButton(gtx, "btn:pr-edit-save", label, why)
				}
				return u.TipWith(gtx, "tip:pr-edit-save", label, keymap.KeyWord(key.NameReturn), kit.TipBelow, func(gtx layout.Context) layout.Dimensions {
					return u.BusyButton(gtx, &e.save, "btn:pr-edit-save", label, true, e.run.Running())
				})
			}),
		)
	})
}

func (v *PrTabView) basePicker(u *ShipView, gtx layout.Context, e *prEdit) layout.Dimensions {
	gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(240))
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	e.base.HintWords = true
	return u.ComboBox("pr-edit-base", &e.base, "Base branch")(gtx)
}

func (v *PrTabView) baseLine(u *ShipView, gtx layout.Context, wt core.Worktree, d forge.Detail, e *prEdit) layout.Dimensions {
	b := strings.TrimSpace(e.base.Ed.Text())
	refusal := u.Refusal
	if e.run.Refused {
		return layout.Inset{Top: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return refusal(gtx, "pr-edit", &e.run)
		})
	}
	if b == "" || b == d.PR.BaseRef || b == d.PR.HeadRef {
		return layout.Dimensions{}
	}
	text, colour := "", theme.TextDim
	switch got, state := u.Pulls().BaseCompare(wt.ID, d.PR.Number, b); state {
	case "":
		text = fmt.Sprintf("%s → %s: %s would be in this pull request (now %d)", d.PR.BaseRef, b, kit.Plural(got.Ahead, "commit", "commits"), len(d.Commits))
		if got.Ahead > len(d.Commits) {
			colour = theme.Caution
		}
	case "reading":
		text = "Reading how " + b + " compares…"
	default:
		text, colour = state, theme.Danger
	}
	return layout.Inset{Top: theme.PadSmall}.Layout(gtx, u.Area("pr-edit-base-line", u.Label(theme.FontUI, theme.TextSizeSmall, colour, text).Layout))
}

func (v *PrTabView) bodyEditButton(u *ShipView, gtx layout.Context, wt core.Worktree, d forge.Detail) layout.Dimensions {
	if !d.PR.Open() {
		return layout.Dimensions{}
	}
	e := v.EditOf(u.State().PRKeyOf(wt.ID, d.PR.Number))
	if why := closeAllowed(d, u.WordsOf(wt.ID)); why != "" {
		return u.Tipped(gtx, "tip:pr-edit-body", strings.Replace(why, "close or reopen", "edit", 1), u.Area("btn:pr-edit-body:disabled", u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextFaint, "Edit").Layout))
	}
	return u.SmallButton(gtx, &e.bodyEdit, "btn:pr-edit-body", "Edit", false)
}

func (v *PrTabView) bodyEditor(u *ShipView, gtx layout.Context, e *prEdit, open func(link string)) layout.Dimensions {
	if e.bodyFocus {
		e.bodyFocus = false
		gtx.Execute(key.FocusCmd{Tag: &e.body})
	}
	var load kit.Load
	if e.bodyRun.Running() {
		load = kit.Load{What: "the code host is saving the description", Op: "pr/edit", Since: e.bodyRun.Since()}
	}
	return u.UnderLoad(gtx, "pr-edit-body-wait", load, layout.Inset{}, func(gtx layout.Context) layout.Dimensions {
		return u.BoxPadded(gtx, theme.Accent, theme.Surface, prCardPad, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					u.GithubPaste(gtx, &e.body, &e.preview)
					return writeOrPreview(u, open, gtx, "pr-edit-body", &e.preview, e.body.Text(), func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.Y = gtx.Dp(120)
						gtx.Constraints.Max.Y = gtx.Dp(420)
						return u.Box(gtx, theme.BorderLight, theme.Bg, func(gtx layout.Context) layout.Dimensions {
							u.TextField(&e.body, uiview.AreaPane)
							es := u.Editor(&e.body, "Describe the pull request")
							es.Font, es.TextSize, es.Color, es.HintColor, es.SelectionColor = theme.FontUI, theme.TextSize, theme.Text, theme.TextFaint, theme.TextSelection
							return u.Area("field:pr-edit-body", es.Layout)(gtx)
						})
					})
				}),
				kit.Vspace(theme.PadSmall),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							return u.Refusal(gtx, "pr-edit-body", &e.bodyRun)
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.TipWith(gtx, "tip:pr-edit-body-cancel", "Cancel", "Esc", kit.TipAbove, func(gtx layout.Context) layout.Dimensions {
								return u.Button(gtx, &e.bodyCancel, "btn:pr-edit-body-cancel", "Cancel", false)
							})
						}),
						kit.Hspace(theme.PadSmall),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.TipWith(gtx, "tip:pr-edit-body-save", "Save", uiview.SubmitHint(), kit.TipAbove, func(gtx layout.Context) layout.Dimensions {
								return u.BusyButton(gtx, &e.bodySave, "btn:pr-edit-body-save", "Save", true, e.bodyRun.Running())
							})
						}),
					)
				}),
			)
		})
	})
}
