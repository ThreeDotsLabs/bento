package shipview

import (
	"fmt"
	"path"
	"strings"

	"gioui.org/layout"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/asksheet"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type shipGenWidgets struct {
	regen, stop, keep, keepNo, keepYes widget.Clickable
	asking                             bool
	keepSheet                          asksheet.Sheet
	out                                uiview.OutputState
}

func (st *ShipState) gen(i int) *shipGenWidgets {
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
		return "Regenerated: " + kit.Plural(n, "file differs", "files differ"), true
	}
	return "Regenerated: every file the same", false
}

func regenSentence(command string, r core.RegenResult) string {
	if r.Err != "" {
		s := "Couldn't regenerate with " + command
		if r.Where != "" {
			s += " " + r.Where
		}
		return s + ". " + r.Err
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
		return "Regenerated" + where + ": " + kit.Plural(r.Same, "file is", "files are") + " as the ship has them"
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
	s := kit.Plural(len(l.Files), "file", "files")
	if confirmed > 0 {
		s += " · " + kit.Plural(confirmed, "has its generated header or mark", "have their generated header or mark")
	}
	if not > 0 {
		s += " · " + kit.Plural(not, "has no header: read it as written by hand", "have no header: read them as written by hand")
	}
	return s, not > 0
}

func (u *ShipView) shipGeneratedParts(c *ShipCtx) []layout.Widget {
	labels := c.Card.ShipGenerated()
	if len(labels) == 0 || !uiview.ShipTabOpen(c.Card) {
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

func (u *ShipView) shipGeneratedBlock(gtx layout.Context, c *ShipCtx, i int, l core.GeneratedLabel) layout.Dimensions {
	w := c.St.gen(i)
	run, ran := u.State().RegenOf(c.Card, i)
	sp := u.SpaceOfWorktree(c.Wt.ID)
	id := fmt.Sprintf("ship:generated:%d", i)
	if w.regen.Clicked(gtx) && !run.Running {
		u.Sink().Push(core.Regenerate{CardID: c.Card.ID, Label: i})
	}
	if w.stop.Clicked(gtx) && run.Running {
		u.Sink().Push(core.CancelRegenerate{CardID: c.Card.ID, Label: i})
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
			lb := u.Label(theme.FontUIMedium, theme.TextSizeNote, theme.Text, s)
			lb.MaxLines = 2
			return u.Area(id, lb.Layout)(gtx)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			lb := u.Label(theme.FontUI, theme.TextSizeSmall, ink, found)
			lb.MaxLines = 2
			return u.Area(id+":found", lb.Layout)(gtx)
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
			return layout.Inset{Top: 2}.Layout(gtx, u.Area(id+":regen", u.Said(theme.TextSizeSmall, ink, sentence, id+":regen-said", 3)))
		}))
		if run.Err != "" && run.Output != "" {
			o := uiview.Output{Text: run.Output, Failed: true, Ended: true,
				Open: &core.OpenOutputTab{Name: "Regenerate with " + l.Command, Text: run.Output}}
			rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.OutputBox(gtx, id+":output", o, &w.out)
				})
			}))
		}
	}
	if w.asking {
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.keepRuleAsk(gtx, w, id, sp, l)
			})
		}))
	} else {
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if run.Running {
							doing := "Running " + l.Command + " in a copy of the worktree…"
							if run.Asking {
								doing = "Waits for your answer in the balloon: " + l.Command + " runs on your Mac"
							}
							return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
								layout.Rigid(u.Loader(theme.TextDim, uiview.LoaderSmall)),
								kit.Hspace(theme.PadSmall),
								layout.Rigid(u.Area(id+":running", u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, doing).Layout)),
								kit.Hspace(theme.Pad),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return u.LinkSized(gtx, &w.stop, id+":stop", "Stop", theme.TextSizeSmall)
								}),
							)
						}
						return u.LinkSized(gtx, &w.regen, id+":regenerate", "Regenerate and Compare", theme.TextSizeSmall)
					}),
					kit.Hspace(theme.Pad),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.LinkSized(gtx, &w.keep, id+":keep", "Keep as a Rule for "+sp.Name+"…", theme.TextSizeSmall)
					}),
				)
			})
		}))
	}
	if run.Running && !run.Asking && !w.asking {
		load := kit.Load{What: "bento is running " + l.Command + " in a copy of the worktree", Op: "generated/" + l.Command}
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.LoadLine(gtx, id+":wait", load)
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
}

func (u *ShipView) keepRuleAsk(gtx layout.Context, w *shipGenWidgets, id string, sp core.Space, l core.GeneratedLabel) layout.Dimensions {
	a := asksheet.Ask{
		ID:    id + ":keep-sheet",
		Title: "Keep " + uiview.JoinAnd(l.Paths) + " as generated in " + sp.Name + "?",
		Rows: []asksheet.Row{
			{ID: "folds", Kind: "Folds", Value: "what they match under No review needed, in every ship of " + sp.Name + " (" + uiview.Itoa(len(l.Files)) + " here)",
				Sub: "Nothing is hidden: a folded file opens with a click."},
			{ID: "written", Kind: "Written", Value: ".bento/space.local.yml", Mono: true, Aside: "for you only",
				Sub: "until you remove it in " + sp.Name + "'s Space Settings › Review"},
		},
		No:  asksheet.Button{ID: id + ":keep-cancel", Label: "Cancel", Click: &w.keepNo},
		Yes: asksheet.Button{ID: id + ":keep-yes", Label: "Keep as Rule", Kind: kit.ButtonPrimary, Click: &w.keepYes},
	}
	return u.Area(id+":keep-ask", func(gtx layout.Context) layout.Dimensions {
		d, _ := w.keepSheet.Layout(u.MenusOf(), gtx, &a)
		return d
	})(gtx)
}

func (u *ShipView) keepGeneratedRule(sp core.Space, l core.GeneratedLabel) {
	var add, undo []core.EditSpaceReview
	for _, p := range l.Paths {
		add = append(add, core.EditSpaceReview{SpaceID: sp.ID, Op: core.ReviewAddPattern, Glob: p, Is: "generated"})
		undo = append(undo, core.EditSpaceReview{SpaceID: sp.ID, Op: core.ReviewRemovePattern, Glob: p})
	}
	u.Sink().Push(core.EditSpaceReviews{SpaceID: sp.ID, Edits: add, Done: &core.Notice{
		Title:     strings.Join(l.Paths, ", ") + " is generated in " + sp.Name,
		Body:      "Every ship of " + sp.Name + " folds these files under No review needed, only for you.",
		Info:      true,
		Open:      core.EditSpaceReviews{SpaceID: sp.ID, Edits: undo},
		OpenLabel: "Undo",
	}})
}

func calleeOfCtx(c *ShipCtx) string {
	if c.Callee != "" {
		return c.Callee
	}
	return calleeOf(c.Card)
}
