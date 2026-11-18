package shipview

import (
	"slices"
	"strconv"

	"gioui.org/layout"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *ShipView) PrSendItemsSection(gtx layout.Context, x *uiview.RowView) layout.Dimensions {
	items := core.PRSendItemsOf(x.It)
	off := core.PRSendOffOf(x.It)
	editable := x.Card.Open() && slices.Contains(x.It.Editable, core.ParamPRSendOff)
	children := make([]layout.FlexChild, 0, len(items))
	for _, item := range items {
		on := !slices.Contains(off, item.Key)
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.prSendRowTick(gtx, x, item, on, off, editable)
		}))
	}
	if draft := u.prSendDraftWords(x.It); draft != "" {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.MergeLineRow(gtx, x.SecID("items", "draft"), uiview.WarnLine("draft", "Draft", draft))
			})
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (u *ShipView) prSendRowTick(gtx layout.Context, x *uiview.RowView, item core.PRSendItem, on bool, off []string, editable bool) layout.Dimensions {
	id := x.SecID("items", item.Key)
	ic, ink, state := u.Th.Theme.Icon.CheckBoxUnchecked, theme.TextDim, "off"
	if on {
		ic, ink, state = u.Th.Theme.Icon.CheckBoxChecked, theme.Accent, "on"
	}
	name := theme.Text
	if !on {
		name = theme.TextDim
	}
	head := kit.LabelledBox(id+":"+state, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: 1, Bottom: 1}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(uiview.SbIcon(ic, ink, 16)),
				kit.Hspace(6),
				layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, name, item.Label).Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if item.Note == "" {
						return layout.Dimensions{}
					}
					return layout.Inset{Left: theme.PadSmall}.Layout(gtx, u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, item.Note).Layout)
				}),
			)
		})
	})
	if x.R == nil || !editable {
		return u.Area(id, head)(gtx)
	}
	b := prSendTickOf(x.R, item.Key)
	if b.Update(gtx) {
		next := slices.DeleteFunc(slices.Clone(off), func(k string) bool { return k == item.Key })
		if !b.Value {
			next = append(next, item.Key)
		}
		u.Sink().Push(core.EditApprovalItem{CardID: x.Card.ID, ItemID: x.It.ID, Key: core.ParamPRSendOff, Value: core.PRSendOffParam(next)})
	}
	b.Value = on
	return u.Area(id, func(gtx layout.Context) layout.Dimensions { return b.Layout(gtx, head) })(gtx)
}

func prSendTickOf(r *uiview.ApprovalRow, key string) *widget.Bool {
	if r.Bools == nil {
		r.Bools = map[string]*widget.Bool{}
	}
	b, ok := r.Bools["pr-send:"+key]
	if !ok {
		b = &widget.Bool{}
		r.Bools["pr-send:"+key] = b
	}
	return b
}

func (u *ShipView) prSendDraftWords(it core.ApprovalItem) string {
	ps, ok := u.PrSends()[core.ID(it.Param(core.ParamPRSendWorktree))]
	if !ok || !ps.Open || ps.From.One || strconv.Itoa(ps.From.Number) != it.Param(core.ParamPRSendNumber) {
		return ""
	}
	where := "#" + it.Param(core.ParamPRSendNumber) + "'s tab"
	if ag, ok := u.State().Agent(ps.Bar); ok {
		where = ag.Name + "'s tab"
	}
	return "you have a draft open in " + where + "; it is not touched"
}

func (u *ShipView) PrSendLands(it core.ApprovalItem, ag core.Agent) string {
	if it.Param(core.ParamPRSendWhen) == "now" && ag.Status == core.Working && ag.Ready && !ag.Held() {
		return "now, during its turn"
	}
	return u.LandsWords(ag)
}

func IsPRSendRow(_ *ShipView, _ core.ApprovalCard, it core.ApprovalItem) bool {
	return core.IsPRSend(it)
}
