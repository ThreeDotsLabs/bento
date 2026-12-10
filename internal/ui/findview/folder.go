package findview

import (
	"fmt"
	"image"
	"image/color"
	"path"
	"slices"
	"strings"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/search/fuzzy"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

const folderListMost = 40

const folderRowsShown = 10

type folderPick struct {
	open             bool
	focused          bool
	ed               widget.Editor
	chip, clear, all widget.Clickable
	folders          []string
	wt               core.ID
	version          uint64
	shown            []string
	recent           int
	sel, first       int
	clicks           []widget.Clickable
	query            string
	queryWT          core.ID
	queryVersion     uint64
	queryRecents     int
}

func (p *folderPick) close() bool {
	was := p.open
	p.open = false
	return was
}

type recentFolders []string

func (r *recentFolders) note(folders []string) {
	for i := len(folders) - 1; i >= 0; i-- {
		f := folders[i]
		*r = append(recentFolders{f}, slices.DeleteFunc(*r, func(o string) bool { return o == f })...)
	}
	if len(*r) > 8 {
		*r = (*r)[:8]
	}
}

func folderWords(folders []string) string {
	switch len(folders) {
	case 0:
		return ""
	case 1:
		return folders[0]
	case 2:
		return folders[0] + ", " + folders[1]
	}
	return fmt.Sprintf("%s, %s and %s", folders[0], folders[1], kit.Plural(len(folders)-2, "more folder", "more folders"))
}

func (s *Search) folderTrouble() (missing, ignored []string, wt string) {
	if s.several() || len(s.folders) == 0 || len(s.run.Notes) == 0 {
		return nil, nil, ""
	}
	n := s.run.Notes[0]
	return n.Missing, n.Ignored, n.Name
}

func (u *FindView) folderInput(gtx layout.Context, s *Search) {
	p := &s.folder
	cleared := p.clear.Clicked(gtx)
	if cleared || p.all.Clicked(gtx) {
		s.folders = nil
		p.close()
	}
	if p.chip.Clicked(gtx) && !cleared {
		if p.open {
			p.close()
		} else {
			u.openFolderList(s)
		}
	}
}

func (u *FindView) folderChip(gtx layout.Context, s *Search) layout.Dimensions {
	p := &s.folder
	missing, ignored, wtName := s.folderTrouble()
	words := folderWords(s.folders)
	warn := ""
	switch {
	case len(s.folders) == 1 && len(missing) == 1:
		warn = "isn't in " + wtName
	case len(s.folders) == 1 && len(ignored) == 1:
		warn = "ignored by git, not searched"
	case len(missing)+len(ignored) > 0:
		warn = fmt.Sprintf("%d not searched", len(missing)+len(ignored))
	}
	on := len(s.folders) > 0
	dims := u.ChipBox(gtx, &p.chip, s.id+":folder", on, func(gtx layout.Context, ink color.NRGBA) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return kit.SmallIconColour(gtx, u.Icons().Folder, theme.IconInline, ink)
			}),
			kit.Hspace(theme.PadSmall),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !on {
					return u.Label(theme.FontUI, theme.TextSizeSmall, ink, "Folder…").Layout(gtx)
				}
				return u.Label(theme.FontUI, theme.TextSizeSmall, ink, words).Layout(gtx)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if warn == "" {
					return layout.Dimensions{}
				}
				return layout.Inset{Left: theme.PadSmall}.Layout(gtx, kit.LabelledBox(s.id+":folder-warn", u.Label(theme.FontUI, theme.TextSizeSmall, warnInk(), warn).Layout))
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !on {
					return layout.Dimensions{}
				}
				return layout.Inset{Left: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.Tipped(gtx, "tip:"+s.id+":folder-clear", "Search the whole worktree", func(gtx layout.Context) layout.Dimensions {
						return u.IconButton(gtx, &p.clear, s.id+":folder-clear", u.Icons().Close, false, 16)
					})
				})
			}),
		)
	})
	if p.open {
		list := op.Record(gtx.Ops)
		at := op.Offset(image.Pt(0, dims.Size.Y+gtx.Dp(4))).Push(gtx.Ops)
		u.folderList(gtx, s)
		at.Pop()
		kit.Defer(gtx, list.Stop())
	}
	return dims
}

func (u *FindView) openFolderList(s *Search) {
	p := &s.folder
	p.open, p.focused = true, false
	p.ed.SingleLine, p.ed.Submit = true, true
	kit.SetEditorText(&p.ed, "")
	p.sel, p.first, p.query, p.queryWT = 0, 0, "\x00", ""
}

func (u *FindView) syncFolders(s *Search) {
	p := &s.folder
	wt, ok := u.thisWorktree(s)
	if !ok || u.EditorSrc() == nil {
		return
	}
	paths, version, ok := u.EditorSrc().FileList(wt.ID)
	if !ok || (p.folders != nil && p.wt == wt.ID && p.version == version) {
		return
	}
	seen := map[string]bool{}
	dirs := []string{}
	for _, f := range paths {
		for d := path.Dir(f); d != "." && d != "/" && !seen[d]; d = path.Dir(d) {
			seen[d] = true
			dirs = append(dirs, d)
		}
	}
	slices.Sort(dirs)
	p.folders, p.wt, p.version = dirs, wt.ID, version
}

func (u *FindView) filterFolders(s *Search) {
	p := &s.folder
	q := strings.TrimSpace(p.ed.Text())
	recents := u.Find.recent
	if q == p.query && p.queryWT == p.wt && p.queryVersion == p.version && p.queryRecents == len(recents) {
		return
	}
	p.query, p.queryWT, p.queryVersion, p.queryRecents = q, p.wt, p.version, len(recents)
	has := map[string]bool{}
	for _, d := range p.folders {
		has[d] = true
	}
	var mine []string
	for _, r := range recents {
		if has[r] {
			mine = append(mine, r)
		}
	}
	var rest []string
	if q == "" {
		rest = p.folders[:min(len(p.folders), folderListMost)]
	} else {
		for _, r := range fuzzy.Match(q, p.folders, fuzzy.Options{Limit: folderListMost}) {
			rest = append(rest, p.folders[r.Index])
		}
		var kept []string
		for _, r := range fuzzy.Match(q, mine, fuzzy.Options{Limit: folderListMost}) {
			kept = append(kept, mine[r.Index])
		}
		mine = kept
	}
	p.shown = append(append(p.shown[:0], mine...), rest...)
	p.recent = len(mine)
	p.sel, p.first = 0, 0
	for len(p.clicks) < len(p.shown) {
		p.clicks = append(p.clicks, widget.Clickable{})
	}
}

func (u *FindView) pickFolder(s *Search, folder string) {
	wt, _ := u.thisWorktree(s)
	s.folders, s.folderWT = []string{folder}, wt.ID
	u.Find.recent.note(s.folders)
	s.folder.close()
	u.focusQuery(s)
}

func (u *FindView) focusQuery(s *Search) {
	if s.id == popupID {
		u.Find.focused = false
	} else {
		u.Find.Win.focusQuery = true
	}
}

func (u *FindView) folderList(gtx layout.Context, s *Search) {
	p := &s.folder
	u.syncFolders(s)
	if !p.focused {
		p.focused = true
		gtx.Execute(key.FocusCmd{Tag: &p.ed})
	}
	u.TextField(&p.ed, u.FocusArea())
	for {
		ev, ok := gtx.Event(
			key.Filter{Focus: &p.ed, Name: key.NameUpArrow},
			key.Filter{Focus: &p.ed, Name: key.NameDownArrow},
			key.Filter{Focus: &p.ed, Name: key.NameReturn},
			key.Filter{Focus: &p.ed, Name: key.NameEscape},
		)
		if !ok {
			break
		}
		e, ok := ev.(key.Event)
		if !ok || e.State != key.Press {
			continue
		}
		switch e.Name {
		case key.NameEscape:
			if u.CancelFindDrag() {
				continue
			}
			p.close()
			u.focusQuery(s)
			return
		case key.NameUpArrow:
			p.sel = max(p.sel-1, 0)
		case key.NameDownArrow:
			p.sel = min(p.sel+1, max(len(p.shown)-1, 0))
		case key.NameReturn:
			if p.sel < len(p.shown) {
				u.pickFolder(s, p.shown[p.sel])
				return
			}
		}
	}
	for {
		ev, ok := p.ed.Update(gtx)
		if !ok {
			break
		}
		if _, ok := ev.(widget.SubmitEvent); ok && p.sel < len(p.shown) {
			u.pickFolder(s, p.shown[p.sel])
			return
		}
	}
	u.filterFolders(s)
	for i := range p.shown {
		if p.clicks[i].Clicked(gtx) {
			u.pickFolder(s, p.shown[i])
			return
		}
	}
	p.first = kit.ScrollToShow(p.first, p.sel, folderRowsShown, len(p.shown))
	wtName := ""
	if _, wt, ok := u.worktreeOf(p.wt); ok {
		wtName = wt.DisplayName()
	}
	g := gtx
	g.Constraints = layout.Constraints{Min: image.Pt(gtx.Dp(320), 0), Max: image.Pt(gtx.Dp(360), gtx.Dp(420))}
	u.Surface(g, gtx.Dp(theme.Radius), u.Area(s.id+":folder-list", func(gtx layout.Context) layout.Dimensions {
		rows := []layout.FlexChild{
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: theme.Pad, Right: theme.Pad, Top: 6, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return kit.SmallIconColour(gtx, u.Icons().Folder, theme.IconInline, theme.TextDim)
						}),
						kit.Hspace(theme.PadSmall),
						layout.Flexed(1, u.Area("field:"+s.id+"-folder", func(gtx layout.Context) layout.Dimensions {
							es := u.Editor(&p.ed, "Type a folder's name")
							es.Font = theme.FontMono
							return es.Layout(gtx)
						})),
					)
				})
			}),
			layout.Rigid(kit.Hline(theme.BorderLight)),
		}
		if len(p.shown) == 0 {
			rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: theme.Pad, Top: 6, Bottom: 8}.Layout(gtx, u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "No folder of "+wtName+" matches").Layout)
			}))
		}
		header := func(words string) layout.FlexChild {
			return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: theme.Pad, Top: 4, Bottom: 2}.Layout(gtx, u.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, words).Layout)
			})
		}
		for i := p.first; i < min(p.first+folderRowsShown, len(p.shown)); i++ {
			switch {
			case i == 0 && p.recent > 0:
				rows = append(rows, header("Recent"))
			case i == p.recent || i == p.first && i > p.recent:
				rows = append(rows, header("Folders of "+wtName))
			}
			rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.ClickRow(gtx, &p.clicks[i], s.id+":folder-pick:"+p.shown[i], i == p.sel, theme.MenuRowHeight, func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: theme.Pad, Right: theme.Pad}.Layout(gtx, u.Label(theme.FontMono, theme.TextSizeSmall, theme.Text, p.shown[i]).Layout)
				})
			}))
		}
		rows = append(rows, kit.Vspace(4))
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
	}))
}

func (u *FindView) FindCloseLists() bool {
	w := &u.Find.Window
	if w.folder.close() {
		u.focusQuery(w)
		return true
	}
	return w.Mask.CloseCombo()
}

func (s *Search) emptyFolderWords() (words string, all bool, wtName string) {
	if len(s.folders) == 0 || s.searching() || !s.searched() {
		return "", false, ""
	}
	missing, ignored, name := s.folderTrouble()
	if s.several() {
		var said []string
		for _, n := range s.run.Notes {
			if len(n.Missing)+len(n.Ignored) < len(s.folders) {
				return "", false, ""
			}
			if len(n.Missing) > 0 {
				said = append(said, fmt.Sprintf("%s has no %s", n.Name, folderWords(n.Missing)))
			}
			if len(n.Ignored) > 0 {
				said = append(said, fmt.Sprintf("%s ignores %s", n.Name, folderWords(n.Ignored)))
			}
		}
		return "Nothing searched: " + strings.Join(said, "; ") + ".", false, ""
	}
	switch {
	case len(missing) == len(s.folders):
		return fmt.Sprintf("Nothing searched: %s isn't in %s.", folderWords(missing), name), true, name
	case len(ignored) == len(s.folders):
		return fmt.Sprintf("Nothing searched: %s is ignored by git.", folderWords(ignored)), false, name
	}
	return fmt.Sprintf("Nothing in %s.", folderWords(s.folders)), true, name
}

func warnInk() color.NRGBA { return theme.StatusColor(core.Working) }
