package ui

import (
	"slices"
	"strconv"
	"strings"

	"gioui.org/io/event"
	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type runWorkflowForm struct {
	wt       core.Worktree
	workflow kit.Combo
	branch   kit.Combo
	shownFor string
	inputs   []forge.WorkflowInput
	text     map[string]*widget.Editor
	bools    map[string]*widget.Bool
	choices  map[string]*kit.Combo
	run      uiview.ActionRun
}

func (u *UI) OpenRunWorkflow(wt core.Worktree, workflow, ref string) {
	for _, sp := range u.state.Spaces {
		if sp.NoGit && slices.ContainsFunc(sp.Worktrees, func(w core.Worktree) bool { return w.ID == wt.ID }) {
			u.sayNoGit(sp)
			return
		}
	}
	f := &runWorkflowForm{wt: wt}
	for _, c := range []*kit.Combo{&f.workflow, &f.branch} {
		c.Ed.SingleLine, c.Ed.Submit = true, true
	}
	if ref == "" {
		ref = wt.Branch
	}
	f.branch.SetText(ref)
	f.workflow.SetText(workflow)
	u.dialog = &dialogState{kind: uiview.DialogRunWorkflow, target: wt.ID, rw: f}
}

func (u *UI) runWorkflowRef(f *runWorkflowForm) string {
	if ref := strings.TrimSpace(f.branch.Ed.Text()); ref != "" {
		return ref
	}
	return u.runWorkflowDefault(f)
}

func (u *UI) runWorkflowDefault(f *runWorkflowForm) string {
	if u.pulls == nil {
		return ""
	}
	list, _ := u.pulls.PullRequests(f.wt.ID)
	return list.Info.DefaultBranch
}

func (u *UI) runWorkflowRepo(f *runWorkflowForm) string {
	if u.pulls != nil {
		if list, ok := u.pulls.PullRequests(f.wt.ID); ok && list.Repo.Owner != "" {
			return list.Repo.String()
		}
	}
	return "the repository"
}

func (u *UI) runWorkflowFlows(f *runWorkflowForm) ([]forge.Workflow, string) {
	if u.pulls == nil {
		return nil, "not signed in to " + u.WordsOf(f.wt.ID).Site
	}
	return u.pulls.DispatchWorkflows(f.wt.ID, u.runWorkflowRef(f))
}

func pickedWorkflow(flows []forge.Workflow, text string) (forge.Workflow, bool) {
	text = strings.TrimSpace(text)
	for _, w := range flows {
		if strings.EqualFold(w.Name, text) || strings.EqualFold(w.File(), text) || strings.EqualFold(w.Path, text) {
			return w, true
		}
	}
	return forge.Workflow{}, false
}

func (u *UI) updateRunWorkflow(gtx layout.Context, d *dialogState) {
	f := d.rw
	if _, done, ok := f.run.Poll(u, gtx); done && ok {
		u.CloseDialog()
		return
	}
	submit := false
	for _, c := range []*kit.Combo{&f.workflow, &f.branch} {
		if c.Update(gtx) {
			submit = true
		}
	}
	for _, c := range f.choices {
		if c.Update(gtx) {
			submit = true
		}
	}
	for _, ed := range f.text {
		for {
			ev, ok := ed.Update(gtx)
			if !ok {
				break
			}
			if _, ok := ev.(widget.SubmitEvent); ok {
				submit = true
			}
		}
	}
	flows, _ := u.runWorkflowFlows(f)
	names := make([]string, len(flows))
	for i, w := range flows {
		names[i] = w.Name
	}
	f.workflow.Options = names
	f.branch.Options = slices.Compact(slices.DeleteFunc([]string{f.wt.Branch, u.runWorkflowDefault(f)}, func(s string) bool { return s == "" }))
	if strings.TrimSpace(f.workflow.Ed.Text()) == "" && len(flows) > 0 {
		f.workflow.SetText(flows[0].Name)
	}
	if w, ok := pickedWorkflow(flows, f.workflow.Ed.Text()); ok {
		f.makeInputs(w, u.runWorkflowRef(f))
	}
	if submit {
		u.submitDialog()
	}
}

func (f *runWorkflowForm) makeInputs(w forge.Workflow, ref string) {
	key := w.Path + "@" + ref
	if f.shownFor == key {
		return
	}
	f.shownFor, f.inputs = key, w.Inputs
	f.text, f.bools, f.choices = map[string]*widget.Editor{}, map[string]*widget.Bool{}, map[string]*kit.Combo{}
	for _, in := range w.Inputs {
		switch in.Type {
		case "boolean":
			f.bools[in.Name] = &widget.Bool{Value: in.Default == "true"}
		case "choice":
			c := &kit.Combo{Options: in.Options}
			c.Ed.SingleLine, c.Ed.Submit = true, true
			c.SetText(in.Default)
			f.choices[in.Name] = c
		default:
			ed := &widget.Editor{SingleLine: true, Submit: true}
			ed.SetText(in.Default)
			f.text[in.Name] = ed
		}
	}
}

func (f *runWorkflowForm) values(w forge.Workflow) map[string]string {
	out := map[string]string{}
	for _, in := range w.Inputs {
		switch {
		case f.bools[in.Name] != nil:
			out[in.Name] = strconv.FormatBool(f.bools[in.Name].Value)
		case f.choices[in.Name] != nil:
			out[in.Name] = strings.TrimSpace(f.choices[in.Name].Ed.Text())
		case f.text[in.Name] != nil:
			if v := strings.TrimSpace(f.text[in.Name].Text()); v != "" || in.Required {
				out[in.Name] = v
			}
		}
	}
	return out
}

func (u *UI) runWorkflowWhy(f *runWorkflowForm) string {
	ref := u.runWorkflowRef(f)
	repo := u.runWorkflowRepo(f)
	if ref == "" {
		return "type the branch it runs on"
	}
	flows, state := u.runWorkflowFlows(f)
	switch {
	case state == "reading":
		return "reading " + repo + "'s workflows on " + ref
	case state != "":
		return state
	case len(flows) == 0:
		return "no workflow in " + repo + " can be run by hand on " + ref + " (workflow_dispatch)"
	}
	w, ok := pickedWorkflow(flows, f.workflow.Ed.Text())
	if !ok {
		return strings.TrimSpace(f.workflow.Ed.Text()) + " can't be run by hand on " + ref + ": " + u.WordsOf(f.wt.ID).Site + " runs the file on " + ref + ", and it has no workflow_dispatch there"
	}
	vals := f.values(w)
	for _, in := range w.Inputs {
		v := vals[in.Name]
		switch {
		case in.Required && v == "":
			return in.Name + " is required"
		case in.Type == "number" && v != "":
			if _, err := strconv.ParseFloat(v, 64); err != nil {
				return in.Name + " is a number"
			}
		case in.Type == "choice" && v != "" && !slices.Contains(in.Options, v):
			return in.Name + " is one of " + strings.Join(in.Options, ", ")
		}
	}
	return ""
}

func (u *UI) submitRunWorkflow() bool {
	d := u.dialog
	f := d.rw
	if f.run.Active || u.runWorkflowWhy(f) != "" {
		return false
	}
	flows, _ := u.runWorkflowFlows(f)
	w, _ := pickedWorkflow(flows, f.workflow.Ed.Text())
	act := core.CIAction{WorktreeID: f.wt.ID, Kind: core.CIRunWorkflow, Workflow: w.File(), Ref: u.runWorkflowRef(f), Name: w.Name}
	if vals := f.values(w); len(vals) > 0 {
		act.Inputs = vals
	}
	f.run.StartAt(u, u.now, act)
	return false
}

func (f *runWorkflowForm) targets() []event.Tag {
	out := []event.Tag{&f.workflow.Ed, &f.branch.Ed}
	for _, in := range f.inputs {
		switch {
		case f.text[in.Name] != nil:
			out = append(out, f.text[in.Name])
		case f.choices[in.Name] != nil:
			out = append(out, &f.choices[in.Name].Ed)
		case f.bools[in.Name] != nil:
			out = append(out, f.bools[in.Name])
		}
	}
	return out
}

func (u *UI) runWorkflowBody(gtx layout.Context) layout.Dimensions {
	d := u.dialog
	f := d.rw
	ref := u.runWorkflowRef(f)
	flows, state := u.runWorkflowFlows(f)
	w, picked := pickedWorkflow(flows, f.workflow.Ed.Text())
	say := func(id, text string, ink kit.Colour) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontUI, theme.TextSizeSmall, ink, text)
			l.MaxLines = 0
			return layout.Inset{Top: 6}.Layout(gtx, kit.LabelledBox(id, l.Layout))
		})
	}
	children := []layout.FlexChild{
		layout.Rigid(u.ComboField("run-workflow-name", "Workflow", &f.workflow, "deploy")),
		kit.Vspace(10),
		layout.Rigid(u.ComboField("run-workflow-branch", "Branch", &f.branch, u.runWorkflowDefault(f))),
	}
	switch {
	case state == "reading":
		children = append(children, say("run-workflow:reading", "Reading "+u.runWorkflowRepo(f)+"'s workflows on "+ref+"…", theme.TextDim))
	case state != "":
		children = append(children, say("run-workflow:error", uiview.UpperFirst(state)+".", theme.Danger))
	case len(flows) == 0:
		children = append(children, say("run-workflow:none", "No workflow in "+u.runWorkflowRepo(f)+" can be run by hand on "+ref+": none has workflow_dispatch there.", theme.TextDim))
	case !picked:
		children = append(children, say("run-workflow:not-here", strings.TrimSpace(f.workflow.Ed.Text())+" can't be run by hand on "+ref+": "+u.WordsOf(f.wt.ID).Site+" runs the file on "+ref+", and it has no workflow_dispatch there.", theme.CheckPending))
	}
	if picked {
		if len(w.Inputs) > 0 {
			children = append(children, kit.Vspace(14), layout.Rigid(u.Label(theme.FontUIBold, theme.TextSizeNote, theme.TextDim, "Inputs, as "+w.File()+" on "+ref+" declares them").Layout))
		}
		for _, in := range w.Inputs {
			label := in.Name
			if in.Required {
				label += " (required)"
			}
			children = append(children, kit.Vspace(8))
			switch {
			case f.bools[in.Name] != nil:
				text := in.Name
				if in.Description != "" {
					text += ": " + in.Description
				}
				children = append(children, layout.Rigid(u.Checkbox("checkbox:input-"+in.Name, f.bools[in.Name], text)))
			case f.choices[in.Name] != nil:
				children = append(children, layout.Rigid(u.ComboField("input-"+in.Name, label, f.choices[in.Name], in.Description)))
			case f.text[in.Name] != nil:
				children = append(children, layout.Rigid(u.Field("field:input-"+in.Name, label, f.text[in.Name], in.Description, false)))
			}
		}
		children = append(children, say("run-workflow:note", "Runs on "+u.WordsOf(f.wt.ID).Site+" as you, the file as it is on "+ref+". Nothing on this Mac changes.", theme.TextDim))
	}
	children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return u.Refusal(gtx, "run-workflow", &f.run) })
	}))
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}
