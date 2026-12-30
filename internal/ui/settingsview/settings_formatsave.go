package settingsview

import (
	"slices"
	"strconv"
	"strings"

	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/appsettings"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/lang"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type LangOrderSource interface {
	SpaceLanguages(wt core.ID) (order []string, ok bool)
	LangRan() []string
}

func (u *SettingsView) SetLangOrder(s LangOrderSource) { u.langOrder = s }

type formatSaveState struct {
	open  bool
	fold  widget.Clickable
	order []formatLang
}

type formatLang struct {
	l      lang.Language
	spaces []string
}

func (u *SettingsView) formatOrder() []formatLang {
	fs := &u.Settings.format
	if fs.open && fs.order != nil {
		return fs.order
	}
	groups := lang.ServerGroups()
	byName := map[string]string{}
	for _, l := range lang.All() {
		if l.Server != nil {
			byName[l.Name] = lang.ServerGroup(l)
		}
	}
	inSpaces := map[string][]string{}
	if src := u.langOrder; src != nil {
		spaces := u.State().Spaces
		for i := range spaces {
			sp := &spaces[i]
			if len(sp.Worktrees) == 0 {
				continue
			}
			names, _ := src.SpaceLanguages(sp.Worktrees[0].ID)
			seen := map[string]bool{}
			for _, n := range names {
				if g, ok := byName[n]; ok && !seen[g] {
					seen[g] = true
					inSpaces[g] = append(inSpaces[g], sp.Name)
				}
			}
		}
	}
	var ran []string
	if u.langOrder != nil {
		ran = u.langOrder.LangRan()
	}
	rank := func(l lang.Language) (int, int) {
		id := lang.ServerGroup(l)
		if n := len(inSpaces[id]); n > 0 {
			return 0, -n
		}
		if slices.Contains(ran, id) {
			return 1, 0
		}
		return 2, 0
	}
	out := make([]formatLang, 0, len(groups))
	for _, l := range groups {
		out = append(out, formatLang{l: l, spaces: inSpaces[lang.ServerGroup(l)]})
	}
	slices.SortStableFunc(out, func(a, b formatLang) int {
		ga, na := rank(a.l)
		gb, nb := rank(b.l)
		if ga != gb {
			return ga - gb
		}
		return na - nb
	})
	if fs.open {
		fs.order = out
	}
	return out
}

func (u *SettingsView) formatSaveRows(b *PageRows, f *uiview.EditorSettingsForm) {
	fs := &u.Settings.format
	if j := &u.Settings.jump; j.pending && j.page == b.Page && strings.HasPrefix(j.entry, "settings:editor-format-") {
		fs.open = true
	}
	order := u.formatOrder()
	var on []string
	for _, fl := range order {
		if v := f.FormatOnSave[fl.l.ID]; v != nil && v.Value {
			on = append(on, lang.GroupName(fl.l))
		}
	}
	says := "Off"
	if len(on) > 0 {
		says = strings.Join(on, ", ")
	}
	open := fs.open
	toggle := func(gtx layout.Context) layout.Dimensions {
		if fs.fold.Clicked(gtx) {
			fs.open = !fs.open
			if !fs.open {
				fs.order = nil
			}
		}
		ic := u.Icons().Collapsed
		if open {
			ic = u.Icons().Expanded
		}
		fold := func(gtx layout.Context) layout.Dimensions {
			return u.Ringed(gtx, &fs.fold, gtx.Dp(theme.Radius), func(gtx layout.Context) layout.Dimensions {
				return fs.fold.Layout(gtx, u.Area("settings:editor-format-fold", func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions { return uiview.SmallIcon(gtx, ic, theme.IconChevron) }),
						kit.Hspace(4),
						layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, theme.Accent, "Choose Languages ("+strconv.Itoa(len(order))+")").Layout))
				}))
			})
		}
		return stacked(4, u.NoteColour(keymap.Spell("When you press ⌘S, close or leave the file, and before Commit and Push."), theme.TextDim), fold)(gtx)
	}
	b.Row(LookRow{ID: "settings:editor-format", Label: "Format on save", Says: says, LineW: toggle},
		"Formats a file with its language server's formatter when it is saved; not while you pause typing.")
	for _, fl := range order {
		id := "settings:editor-format-" + fl.l.ID
		label := appsettings.FormatRowLabel(fl.l)
		if !open {
			b.Found(id, label, appsettings.FormatRowHelp(fl.l))
			continue
		}
		v := f.FormatOnSave[fl.l.ID]
		if v == nil {
			continue
		}
		formatter, said := lang.FormatterOf(fl.l.Server)
		row := LookRow{ID: id, Label: lang.GroupName(fl.l), Named: label, Indent: true}
		switch {
		case said && formatter == "":
			row.Grey = lang.TitleOf(fl.l.Server) + " doesn't format " + lang.GroupName(fl.l) + " files."
		default:
			row.Line = strings.TrimPrefix(formatter+", through ", ", through ") + lang.TitleOf(fl.l.Server) + "."
			if len(fl.spaces) > 0 {
				row.Line += " Used in " + strings.Join(fl.spaces, ", ") + "."
			}
			row.Line = strings.TrimSpace(row.Line + " " + lang.FormatterNoteOf(fl.l.Server))
			row.Control = u.boolSwitch(id, v)
		}
		b.Row(u.macRow("editor.format_on_save."+fl.l.ID, row), appsettings.FormatRowHelp(fl.l))
	}
}
