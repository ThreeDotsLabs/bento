package shipview

import (
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type proposalWidgets struct {
	pins   map[core.ID]*widget.Clickable
	more   widget.Clickable
	Review widget.Clickable
	push   widget.Clickable
}

func (u *ShipView) ConfigureCard(card core.ApprovalCard) bool {
	return card.Configures()
}

func (u *ShipView) proposalPins(card core.ApprovalCard) core.ProposalPins {
	if !card.Open() {
		return core.ProposalPins{}
	}
	if !card.Configures() && !card.Reaches() && !hasKind(card, core.KindPermission) {
		return core.ProposalPins{}
	}
	return u.State().ProposalPins(card)
}

func hasKind(card core.ApprovalCard, k core.ApprovalKind) bool {
	for _, it := range card.Items {
		if it.Kind == k {
			return true
		}
	}
	return false
}

func (u *ShipView) pinnedPart(gtx layout.Context, card core.ApprovalCard, pins core.ProposalPins, w *CardWidgets, list *widget.List, id string) layout.Dimensions {
	p := &w.Proposal
	if p.pins == nil {
		p.pins = map[core.ID]*widget.Clickable{}
	}
	scrollTo := func(item core.ID) {
		for i, it := range card.Items {
			if it.ID == item {
				list.Position.First, list.Position.Offset, list.Position.BeforeEnd = i, 0, true
				return
			}
		}
	}
	shown, more := pins.Shown()
	for _, l := range shown {
		if c, ok := p.pins[l.Item]; ok && c.Clicked(gtx) {
			scrollTo(l.Item)
		}
	}
	if p.more.Clicked(gtx) && more > 0 {
		scrollTo(pins.Loose[len(shown)].Item)
	}
	var lines []layout.FlexChild
	for i, g := range pins.Gets {
		g := g
		lines = append(lines, layout.Rigid(u.Area(id+":gets:"+strconv.Itoa(i), func(gtx layout.Context) layout.Dimensions {
			return u.getsLine(gtx, g)
		})))
	}
	for _, l := range shown {
		l := l
		c, ok := p.pins[l.Item]
		if !ok {
			c = &widget.Clickable{}
			p.pins[l.Item] = c
		}
		lines = append(lines, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return u.CautionBefore(gtx, id+":pin:"+string(l.Item), func(gtx layout.Context) layout.Dimensions {
							lb := u.Label(theme.FontUI, theme.TextSizeSmall, theme.Batch, u.pinText(gtx, l))
							lb.MaxLines = 2
							return u.Area(id+":pin:"+string(l.Item), lb.Layout)(gtx)
						})
					}),
					kit.Hspace(6),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.Link(gtx, c, id+":pin-go:"+string(l.Item), "↓")
					}),
				)
			})
		}))
	}
	if more > 0 {
		lines = append(lines, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.Link(gtx, &p.more, id+":pins-more", "and "+strconv.Itoa(more)+" more ↓")
			})
		}))
	}
	return layout.Background{}.Layout(gtx,
		func(gtx layout.Context) layout.Dimensions {
			kit.FillRect(gtx, gtx.Constraints.Min, theme.Bg)
			return layout.Dimensions{Size: gtx.Constraints.Min}
		},
		func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.Inset{Left: 12, Right: 12, Top: 6, Bottom: 7}.Layout(gtx, u.Area(id+":pins", func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, lines...)
			}))
		},
	)
}

func (u *ShipView) pinText(gtx layout.Context, l core.PinLine) string {
	return PinWords(l, func(text string) bool {
		return u.TextWidth(gtx, theme.FontUI, theme.TextSizeSmall, text) <= gtx.Constraints.Max.X
	})
}

func PinWords(l core.PinLine, fits func(string) bool) string {
	text := l.Where + ": " + l.What
	if l.Why != "" && fits(text+" · "+l.Why) {
		return text + " · " + l.Why
	}
	return text
}

func (u *ShipView) getsLine(gtx layout.Context, g core.GetsLine) layout.Dimensions {
	parts := []layout.FlexChild{layout.Rigid(u.Label(theme.FontUIBold, theme.TextSizeSmall, theme.Text, g.Head).Layout)}
	say := func(text string, ink kit.Colour) {
		parts = append(parts, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontUI, theme.TextSizeSmall, ink, text)
			l.MaxLines = 2
			return l.Layout(gtx)
		}))
	}
	var words []string
	if len(g.Gains) > 0 {
		words = append(words, "+ "+strings.Join(g.Gains, "; "))
	}
	if len(g.Losses) > 0 {
		words = append(words, "− "+strings.Join(g.Losses, ", "))
	}
	text := strings.Join(words, " · ")
	ink := theme.Batch
	if len(g.Gains) == 0 {
		ink = theme.PROpen
	}
	if g.Note != "" {
		if text != "" {
			text += " · "
		}
		text += g.Note
		if len(words) == 0 {
			ink = theme.Batch
		}
	}
	parts = append(parts, kit.Hspace(6))
	say(text, ink)
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx, parts...)
}

func (u *ShipView) ProposalDone(card core.ApprovalCard) bool {
	if card.State != core.CardDone || !u.ConfigureCard(card) {
		return false
	}
	if _, _, stopped := card.StoppedAt(); stopped {
		return false
	}
	_, failed, _ := card.Counts()
	return failed == 0
}

func (u *ShipView) ProposalDoneWords(card core.ApprovalCard, now time.Time) string {
	settings, spaces := 0, 0
	for _, it := range card.Items {
		switch {
		case it.Result != core.ResultDone:
		case it.Kind == core.KindChangeSetting:
			settings++
		case core.ProposesSpace(it):
			spaces++
		}
	}
	var parts []string
	if spaces > 0 {
		parts = append(parts, "added "+kit.Plural(spaces, "space", "spaces"))
	}
	if settings > 0 {
		parts = append(parts, "changed "+kit.Plural(settings, "setting", "settings"))
	}
	words := uiview.UpperFirst(strings.Join(parts, " and "))
	if words == "" {
		words = "Done"
	}
	if it, ok := teamCommitDone(card); ok {
		words += " · " + teamCommitDoneWords(it)
	}
	if card.Undone {
		return "Undone: " + kit.LowerFirst(words) + ", each back as it was · History has both"
	}
	if card.ProposalUndoable(now) {
		return words + " · Undo for " + uiview.ForWords(core.ProposalUndoFor)
	}
	return words
}

func (u *ShipView) ProposalUndoWake(card core.ApprovalCard, now time.Time) {
	if now.Before(card.Until) {
		u.WakeAt(card.Until)
	}
}

func configureTitle(card core.ApprovalCard, name string) (string, bool) {
	settings, spaces, adds, changes := 0, 0, 0, 0
	for _, it := range card.Items {
		switch {
		case it.ByUser:
		case it.Kind == core.KindChangeSetting && macAccountRow(it):
			if ch, _ := core.SettingChangeOf(it); ch.Old == "" {
				adds++
			} else {
				changes++
			}
		case it.Kind == core.KindChangeSetting:
			settings++
		case core.ProposesSpace(it):
			spaces++
		default:
			return "", false
		}
	}
	var parts []string
	if spaces > 0 {
		parts = append(parts, "add "+kit.Plural(spaces, "space", "spaces"))
	}
	if adds > 0 {
		parts = append(parts, "add "+kit.Plural(adds, "account", "accounts"))
	}
	if changes > 0 {
		parts = append(parts, "change "+kit.Plural(changes, "account", "accounts"))
	}
	if settings > 0 {
		parts = append(parts, "change "+kit.Plural(settings, "setting", "settings"))
	}
	if len(parts) == 0 {
		return addedTitle(card, name, ""), true
	}
	return addedTitle(card, name, name+" wants to "+strings.Join(parts, " and ")), true
}

func addedTitle(card core.ApprovalCard, name, head string) string {
	added := 0
	for _, it := range card.Items {
		if it.ByUser {
			added++
		}
	}
	switch {
	case added == 0:
		return head
	case head == "":
		return name + "'s proposal · " + kit.Plural(added, "setting", "settings") + " you added"
	case strings.HasSuffix(head, "setting") || strings.HasSuffix(head, "settings"):
		return head + " · " + strconv.Itoa(added) + " you added"
	}
	return head + " · " + kit.Plural(added, "setting", "settings") + " you added"
}

func (u *ShipView) UseOnCard(gtx layout.Context, card core.ApprovalCard, it core.ApprovalItem, large bool) layout.Dimensions {
	if !core.ProposesSpace(it) {
		return u.ApprovalRow(gtx, card, it, large)
	}
	return u.proposedSpaceOnCard(gtx, card, it, large)
}

func (u *ShipView) proposedSpaceOnCard(gtx layout.Context, card core.ApprovalCard, it core.ApprovalItem, large bool) layout.Dimensions {
	r := u.RowOf(card, it, large)
	u.RowInput(gtx, card, it, r)
	id := "card:" + string(card.Caller) + ":row:" + string(it.ID)
	x := &uiview.RowView{Card: card, It: it, R: r, Id: id, Wide: large}
	pick, _ := core.ParseUsePick(it.Param(core.UseParamPick))
	folder := uiview.TildeUI(u.Home(), kit.CmpOr(it.Param(core.UseParamPath), pick.Folder))
	title := "Add " + folder + " as a space"
	source, waits := "", ""
	if pick.Clone {
		title = "Clone " + it.Param(core.UseParamRepo) + " as a space"
		source = "cloned into " + folder + " on Approve, not before"
		waits = core.CloneWaitsWords
	} else if f, ok := it.NewSpaceFactsOf(filepath.Clean(uiview.ExpandHomeUI(u.Home(), pick.Folder))); ok {
		waits = f.WaitsWords()
		source = core.FolderLine
		if f.Create {
			title = "Create " + folder + " and add it as a space"
			source = core.FolderCreatedLine
		}
		if f.Inside != "" && !f.Git {
			source = core.InsideRepoLine(uiview.TildeUI(u.Home(), f.Inside))
			if f.Create {
				source += " It " + core.FolderCreatedLine
			}
		}
		if f.Git {
			source = "Git repository"
			if f.Branch != "" {
				source += " · branch " + f.Branch
			}
		}
	}
	name := it.Param(core.UseParamName)
	ink := theme.Text
	if it.Off {
		ink = theme.TextFaint
	}
	runs, _ := core.SandboxOfRuns(it.Param(core.UseParamRuns))
	var preset sandbox.Preset
	for _, p := range sandbox.Presets {
		if p.Type == runs {
			preset = p
		}
	}
	line := func(lid, key, text string, c kit.Colour) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X = gtx.Dp(64)
						return u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, key).Layout(gtx)
					}),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						words := u.Area(id+":"+lid, u.NoteColour(text, c))
						if lid == "loosens" {
							return u.CautionBefore(gtx, id+":"+lid, words)
						}
						return words(gtx)
					}),
				)
			})
		})
	}
	var body []layout.FlexChild
	srcLines := []layout.FlexChild{line("name", "Name", name, theme.Text)}
	if source != "" {
		srcLines = append(srcLines, line("folder", "Folder", source, theme.TextDim))
	}
	if waits != "" {
		srcLines = append(srcLines, line("file", "space.yml", waits, uiview.SbAmber()))
	}
	body = append(body, layout.Rigid(u.Area(x.SecID("source", ""), func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, srcLines...)
	})))
	runLines := []layout.FlexChild{line("runs", "Runs", preset.Name()+" · "+preset.What, theme.Text)}
	switch {
	case runs == core.SandboxNone:
		runLines = append(runLines, line("loosens", "", uiview.LoosensWord+"agents in "+name+" run as you: they can read your whole home folder, your keys included", theme.Batch))
	case len(preset.Blocks) > 0:
		runLines = append(runLines, line("blocks", "", "blocks "+strings.Join(preset.Blocks, ", "), theme.TextDim))
	}
	body = append(body, layout.Rigid(u.Area(x.SecID("runs", ""), func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, runLines...)
	})))
	body = append(body, layout.Rigid(u.Area(x.SecID("borrows", ""), func(gtx layout.Context) layout.Dimensions {
		var ls []layout.FlexChild
		for _, l := range u.UseBorrows(it) {
			l := l
			ls = append(ls, line("borrows", "Borrows", l.Text, theme.TextDim))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, ls...)
	})))
	body = append(body, line("account", "Account", kit.CmpOr(it.Param(core.UseParamAccount), "bento's default"), theme.Text))
	for _, ch := range core.NewSpaceSettings(it) {
		ch := ch
		body = append(body, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				values := []layout.FlexChild{
					layout.Rigid(u.Struck(kit.CmpOr(ch.OldLabel, "not set"), theme.TextDim)),
					layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "  →  ").Layout),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						l := u.Label(theme.FontUIBold, theme.TextSizeSmall, theme.Text, uiview.ListWords(kit.CmpOr(ch.ValueLabel, ch.Value)))
						l.MaxLines = 2
						return l.Layout(gtx)
					}),
				}
				lines := []layout.FlexChild{
					layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.Text, ch.Label).Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx, values...)
					}),
				}
				if ch.WidensNewSpace() {
					lines = append(lines, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.CautionBefore(gtx, id+":setting:"+ch.Key, u.NoteColour(uiview.LoosensLine(ch), theme.Batch))
					}))
				}
				if ch.Why != "" {
					lines = append(lines, layout.Rigid(u.NoteColour("why: "+ch.Why, theme.TextDim)))
				}
				return u.Area(id+":setting:"+ch.Key, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							gtx.Constraints.Min.X = gtx.Dp(64)
							return u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Setting").Layout(gtx)
						}),
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Vertical}.Layout(gtx, lines...)
						}),
					)
				})(gtx)
			})
		}))
	}
	if why := it.Param(core.UseParamWhy); why != "" {
		body = append(body, kit.Vspace(2), layout.Rigid(u.Area(id+":why", u.NoteColour("why: "+why, theme.TextDim))))
	}
	if u.SuggestShown(card, it) {
		body = append(body, kit.Vspace(6), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.LinkSized(gtx, &r.Suggest, id+":suggest", "Suggest a Change…", theme.TextSizeSmall)
		}))
	}
	return layout.Inset{Left: 12, Right: 12, Top: 6, Bottom: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.TickBox(&r.Tick, id+":tick", !it.Off, kit.WordsElsewhere()).Layout(gtx)
					}),
					kit.Hspace(8),
					layout.Rigid(kit.TickPress(&r.Tick, func(gtx layout.Context) layout.Dimensions {
						return kit.SmallIconColour(gtx, u.Icons().Folder, 15, theme.TextDim)
					})),
					kit.Hspace(8),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						l := u.Label(theme.FontUIMedium, theme.TextSize, ink, title)
						l.MaxLines = 2
						return kit.TickPress(&r.Tick, u.Area(id+":title", l.Layout))(gtx)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.CardTag(gtx, "new", theme.Accent)
					}),
				)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 46, Top: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx, body...)
				})
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if sug := u.RowSuggestion(card, it, r, id, large, 46); sug != nil {
					return sug(gtx)
				}
				return layout.Dimensions{}
			}),
		)
	})
}

func macAccountRow(it core.ApprovalItem) bool {
	ch, ok := core.SettingChangeOf(it)
	return ok && strings.HasPrefix(ch.Key, core.MacAccountKeyPrefix)
}
