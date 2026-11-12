package ui

import (
	"fmt"
	"path"
	"strings"

	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type shipGenWidgets struct {
	regen, stop, keep, keepNo, keepYes widget.Clickable
	asking                             bool
}

func (st *shipState) gen(i int) *shipGenWidgets {
	if st.genW == nil {
		st.genW = map[int]*shipGenWidgets{}
	}
	w, ok := st.genW[i]
	if !ok {
		w = &shipGenWidgets{}
		st.genW[i] = w
	}
	return w
}

func regenWords(r core.RegenResult, ok bool) (string, bool) {
	switch {
	case !ok:
		return "", false
	case r.Running:
		return "regenerating…", false
	case r.Err != "":
		return "couldn't regenerate", true
	}
	if n := len(r.Changed()); n > 0 {
		return "Regenerated: " + plural(n, "file differs", "files differ"), true
	}
	return "Regenerated: every file the same", false
}

func regenSentence(command string, r core.RegenResult) string {
	if r.Err != "" {
		s := "Couldn't regenerate with " + command
		if r.Where != "" {
			s += " " + r.Where
		}
		return s + ": " + r.Err
	}
	var parts []string
	if len(r.Differ) > 0 {
		parts = append(parts, "makes "+fileList(r.Differ)+" otherwise")
	}
	if len(r.Missing) > 0 {
		parts = append(parts, "does not make "+fileList(r.Missing))
	}
	if len(r.Extra) > 0 {
		parts = append(parts, "makes "+fileList(r.Extra)+", which the ship lacks")
	}
	where := ""
	if r.Where != "" {
		where = " " + r.Where
	}
	if len(parts) == 0 {
		return "Regenerated" + where + ": " + plural(r.Same, "file is", "files are") + " as the ship has them"
	}
	read := ": read them"
	if len(r.Changed()) == 1 {
		read = ": read it"
	}
	return "Regenerated" + where + ": " + command + " " + strings.Join(parts, "; ") + read
}

func fileList(paths []string) string {
	names := make([]string, 0, 3)
	for _, p := range paths[:min(len(paths), 3)] {
		names = append(names, path.Base(p))
	}
	switch {
	case len(paths) > len(names):
		return strings.Join(names, ", ") + fmt.Sprintf(" and %d more", len(paths)-len(names))
	case len(names) > 1:
		return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
	}
	return names[0]
}

func labelWords(l core.GeneratedLabel) (string, bool) {
	confirmed, not := 0, 0
	for _, f := range l.Files {
		if f.Confirmed() {
			confirmed++
		} else {
			not++
		}
	}
	s := plural(len(l.Files), "file", "files")
	if confirmed > 0 {
		s += " · " + plural(confirmed, "has its generated header or mark", "have their generated header or mark")
	}
	if not > 0 {
		s += " · " + plural(not, "has no header: read it as written by hand", "have no header: read them as written by hand")
	}
	return s, not > 0
}

func (u *UI) shipGeneratedParts(c *shipCtx) []layout.Widget {
	labels := c.card.ShipGenerated()
	if len(labels) == 0 || !shipTabOpen(c.card) {
		return nil
	}
	var parts []layout.Widget
	for i, l := range labels {
		i, l := i, l
		parts = append(parts, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Bottom: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.shipGeneratedBlock(gtx, c, i, l)
			})
		})
	}
	return parts
}

func (u *UI) shipGeneratedBlock(gtx layout.Context, c *shipCtx, i int, l core.GeneratedLabel) layout.Dimensions {
	w := c.st.gen(i)
	run, ran := u.state.RegenOf(c.card, i)
	sp := u.spaceOfWorktree(c.wt.ID)
	id := fmt.Sprintf("ship:generated:%d", i)
	if w.regen.Clicked(gtx) && !run.Running {
		u.sink.Push(core.Regenerate{CardID: c.card.ID, Label: i})
	}
	if w.stop.Clicked(gtx) && run.Running {
		u.sink.Push(core.CancelRegenerate{CardID: c.card.ID, Label: i})
	}
	if w.keep.Clicked(gtx) {
		w.asking = true
	}
	if w.keepNo.Clicked(gtx) {
		w.asking = false
	}
	if w.keepYes.Clicked(gtx) && w.asking {
		w.asking = false
		u.keepGeneratedRule(sp, l)
	}
	found, warn := labelWords(l)
	ink := theme.TextDim
	if warn {
		ink = theme.Batch
	}
	rows := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			s := calleeOfCtx(c) + " generated " + strings.Join(l.Paths, ", ") + " with " + l.Command
			lb := u.label(theme.FontUIMedium, theme.TextSizeNote, theme.Text, s)
			lb.MaxLines = 2
			return u.area(id, lb.Layout)(gtx)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			lb := u.label(theme.FontUI, theme.TextSizeSmall, ink, found)
			lb.MaxLines = 2
			return u.area(id+":found", lb.Layout)(gtx)
		}),
	}
	if ran && !run.Running {
		sentence := regenSentence(l.Command, run)
		_, differs := regenWords(run, true)
		ink := theme.TextDim
		if differs {
			ink = theme.Batch
		}
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			lb := u.label(theme.FontUI, theme.TextSizeSmall, ink, sentence)
			lb.MaxLines = 3
			return layout.Inset{Top: 2}.Layout(gtx, u.area(id+":regen", lb.Layout))
		}))
		if run.Err != "" && run.Output != "" {
			rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				lb := u.label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, run.Output)
				lb.MaxLines = 4
				return layout.Inset{Top: 2}.Layout(gtx, u.area(id+":output", lb.Layout))
			}))
		}
	}
	if w.asking {
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.keepRuleAsk(gtx, c, w, id, sp, l)
			})
		}))
	} else {
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if run.Running {
							return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
								layout.Rigid(u.loader(theme.TextDim, loaderSmall)),
								hspace(theme.PadSmall),
								layout.Rigid(u.area(id+":running", u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Running "+l.Command+" in a copy of the worktree…").Layout)),
								hspace(theme.Pad),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return u.linkSized(gtx, &w.stop, id+":stop", "Stop", theme.TextSizeSmall)
								}),
							)
						}
						return u.linkSized(gtx, &w.regen, id+":regenerate", "Regenerate and Compare", theme.TextSizeSmall)
					}),
					hspace(theme.Pad),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.linkSized(gtx, &w.keep, id+":keep", "Keep as a Rule for "+sp.Name+"…", theme.TextSizeSmall)
					}),
				)
			})
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
}

func (u *UI) keepRuleAsk(gtx layout.Context, c *shipCtx, w *shipGenWidgets, id string, sp core.Space, l core.GeneratedLabel) layout.Dimensions {
	question := "Keep " + joinAnd(l.Paths) + " as generated in " + sp.Name + "? Every ship of " + sp.Name +
		" then folds the files they match under No review needed, " + itoa(len(l.Files)) + " here. For you only, until you remove it in " +
		sp.Name + "'s Space Settings › Review (written to .bento/space.local.yml). Nothing is hidden: a folded file opens with a click."
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			lb := u.label(theme.FontUI, theme.TextSizeSmall, theme.Text, question)
			lb.MaxLines = 8
			return u.area(id+":keep-ask", lb.Layout)(gtx)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.button(gtx, &w.keepNo, id+":keep-cancel", "Cancel", false)
					}),
					hspace(theme.PadSmall),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.button(gtx, &w.keepYes, id+":keep-yes", "Keep as Rule", false)
					}),
				)
			})
		}),
	)
}

func (u *UI) keepGeneratedRule(sp core.Space, l core.GeneratedLabel) {
	var add, undo []core.EditSpaceReview
	for _, p := range l.Paths {
		add = append(add, core.EditSpaceReview{SpaceID: sp.ID, Op: core.ReviewAddPattern, Glob: p, Is: "generated"})
		undo = append(undo, core.EditSpaceReview{SpaceID: sp.ID, Op: core.ReviewRemovePattern, Glob: p})
	}
	u.sink.Push(core.EditSpaceReviews{SpaceID: sp.ID, Edits: add, Done: &core.Notice{
		Title:     strings.Join(l.Paths, ", ") + " is generated in " + sp.Name,
		Body:      "Every ship of " + sp.Name + " folds these files under No review needed, only for you.",
		Info:      true,
		Open:      core.EditSpaceReviews{SpaceID: sp.ID, Edits: undo},
		OpenLabel: "Undo",
	}})
}

func calleeOfCtx(c *shipCtx) string {
	if c.callee != "" {
		return c.callee
	}
	return calleeOf(c.card)
}

func joinAnd(items []string) string {
	switch len(items) {
	case 0:
		return ""
	case 1:
		return items[0]
	}
	return strings.Join(items[:len(items)-1], ", ") + " and " + items[len(items)-1]
}
