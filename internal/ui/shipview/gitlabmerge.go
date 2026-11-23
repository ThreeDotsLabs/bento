package shipview

import (
	"strings"

	"gioui.org/layout"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type projectMerge struct {
	method                       string
	squash, encouraged, required bool
}

func projectMergeOf(allowed []string, def string) projectMerge {
	var p projectMerge
	for _, m := range allowed {
		switch m {
		case forge.MethodSquash:
			p.squash = true
		case forge.MethodMerge, forge.MethodRebase:
			if p.method == "" {
				p.method = m
			}
		}
	}
	p.required = p.squash && p.method == ""
	p.encouraged = p.squash && !p.required && def == forge.MethodSquash
	return p
}

func projectMergeOfInfo(info forge.RepoInfo) projectMerge {
	return projectMergeOf(allowedMethods(info), info.DefaultMergeMethod)
}

func (p projectMerge) words() string {
	switch p.method {
	case forge.MethodRebase:
		return "fast-forward, as the project merges"
	case forge.MethodMerge:
		return "merge commit, as the project merges"
	}
	return "squashed, as the project merges"
}

func (p projectMerge) methodOf(squash bool) string {
	if squash && p.squash || p.method == "" {
		return forge.MethodSquash
	}
	return p.method
}

func methodWordsOn(h forge.HostView, method string) string {
	if picks, _ := h.Can(forge.CanPickMethod); picks {
		return strings.ToLower(methodLabel(method))
	}
	switch method {
	case forge.MethodMerge:
		return "merge commit"
	case forge.MethodRebase:
		return "fast-forward"
	}
	return "squash commits"
}

func (p projectMerge) squashNote() string {
	switch {
	case p.required:
		return "the project requires it"
	case p.encouraged:
		return "the project encourages it"
	}
	return ""
}

func (u *ShipView) picksMethod(wt core.ID) bool {
	ok, _ := u.HostOf(wt).Can(forge.CanPickMethod)
	return ok
}

func (u *ShipView) squashBox(gtx layout.Context, id string, p projectMerge, method string, open bool, b *widget.Bool, pick func(string)) layout.Dimensions {
	if !p.squash {
		return layout.Dimensions{}
	}
	on := method == forge.MethodSquash
	if open && !p.required && b.Update(gtx) {
		on = b.Value
		pick(p.methodOf(on))
	}
	b.Value = on
	box := func(gtx layout.Context) layout.Dimensions {
		if !open || p.required {
			return u.CheckboxGreyed(id, on, "Squash commits")(gtx)
		}
		state := "off"
		if on {
			state = "on"
		}
		return kit.LabelledBox(id+":"+state, u.Checkbox(id, b, "Squash commits"))(gtx)
	}
	note := p.squashNote()
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(box),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if note == "" {
				return layout.Dimensions{}
			}
			return layout.Inset{Left: theme.PadSmall}.Layout(gtx, u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "· "+note).Layout)
		}),
	)
}

func deleteSourceWords(on bool) string {
	if on {
		return "Delete source branch: on, as the project is set"
	}
	return "Delete source branch: off, as the project is set"
}

func (u *ShipView) projectMergeLines(gtx layout.Context, id string, h forge.HostView, p projectMerge, deleteSource bool, method string, open bool, b *widget.Bool, pick func(string)) []layout.FlexChild {
	_, why := h.Can(forge.CanPickMethod)
	var rows []layout.FlexChild
	if p.squash {
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.squashBox(gtx, id+":squash", p, method, open, b, pick)
		}))
	}
	rows = append(rows,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 2}.Layout(gtx, u.Area(id+":delete-source", u.Label(theme.FontUI, theme.TextSize, theme.TextDim, deleteSourceWords(deleteSource)).Layout))
		}),
	)
	if why != "" {
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, uiview.WhySaid(why)+".")
			l.MaxLines = 2
			return layout.Inset{Top: 2}.Layout(gtx, u.Area(id+":method-why", l.Layout))
		}))
	}
	return rows
}
