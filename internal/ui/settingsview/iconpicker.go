package settingsview

import (
	"cmp"
	"image"
	"image/color"
	"strconv"
	"strings"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/phosphor"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
	"github.com/ThreeDotsLabs/bento/internal/spaceicon"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const (
	pickerWidth      = 560
	pickerCell       = unit.Dp(40)
	pickerGlyph      = unit.Dp(22)
	pickerListHeight = unit.Dp(300)
)

type IconPicker struct {
	space   core.ID
	teamOff string
	ed      widget.Editor
	list    widget.List

	built     string
	builtCols int
	rows      []pickRow
	flat      []string
	cellRow   []int
	sel       int
	focused   bool

	clicks     map[string]*widget.Clickable
	auto       widget.Clickable
	letters    widget.Clickable
	files      [2]widget.Clickable
	colours    [11]widget.Clickable
	closeBtn   widget.Clickable
	hoverIcon  string
	hoverWhich string
}

type pickRowKind int

const (
	pickChoices pickRowKind = iota
	pickHeader
	pickGrid
	pickNone
)

type pickRow struct {
	kind   pickRowKind
	title  string
	icons  []string
	first  int
	header int
}

func (u *SettingsView) OpenIconPicker(sp core.Space, teamOff string) {
	p := &IconPicker{space: sp.ID, teamOff: teamOff, sel: -1, clicks: map[string]*widget.Clickable{}}
	p.ed.SingleLine = true
	p.list.Axis = layout.Vertical
	u.Settings.IconPick = p
}

func (u *SettingsView) pickerTeam(p *IconPicker) bool {
	return u.ShownDialog().SaveFor().Project && p.teamOff == ""
}

func (u *SettingsView) CloseIconPicker() bool {
	if u.Settings.IconPick == nil {
		return false
	}
	u.Settings.IconPick = nil
	return true
}

func (u *SettingsView) pickerSpace() (core.Space, bool) {
	p := u.Settings.IconPick
	if p == nil {
		return core.Space{}, false
	}
	spaces := u.State().Spaces
	for i := range spaces {
		if spaces[i].ID == p.space {
			return spaces[i], true
		}
	}
	return core.Space{}, false
}

func (p *IconPicker) build(name string, names []string, cols int) {
	q := strings.TrimSpace(p.ed.Text())
	if q == p.built && cols == p.builtCols && p.rows != nil {
		return
	}
	p.built, p.builtCols = q, cols
	p.rows, p.flat, p.cellRow, p.sel = nil, nil, nil, -1
	header := -1
	grid := func(icons []string) {
		for i := 0; i < len(icons); i += cols {
			p.rows = append(p.rows, pickRow{kind: pickGrid, icons: icons[i:min(i+cols, len(icons))], first: len(p.flat), header: header})
			for range icons[i:min(i+cols, len(icons))] {
				p.cellRow = append(p.cellRow, len(p.rows)-1)
			}
			p.flat = append(p.flat, icons[i:min(i+cols, len(icons))]...)
		}
	}
	head := func(title string) {
		p.rows = append(p.rows, pickRow{kind: pickHeader, title: title, header: len(p.rows)})
		header = len(p.rows) - 1
	}
	if q != "" {
		found := spaceicon.Search(q)
		if len(found) == 0 {
			p.rows = append(p.rows, pickRow{kind: pickNone, title: "No icon matches “" + q + "”", header: -1})
			if icons, from := spaceicon.Suggest(name, names); len(icons) > 0 {
				head("Suggested for " + strings.Join(from, ", "))
				grid(icons)
			}
			return
		}
		head(plural(len(found), "icon", "icons"))
		grid(found)
		return
	}
	p.rows = append(p.rows, pickRow{kind: pickChoices, header: -1})
	if icons, from := spaceicon.Suggest(name, names); len(icons) > 0 {
		head("Suggested for " + strings.Join(from, ", "))
		grid(icons)
	}
	for _, c := range phosphor.Categories {
		var icons []string
		for _, ic := range phosphor.ByCategory(c) {
			icons = append(icons, ic.Name)
		}
		head(strings.ToUpper(c[:1]) + c[1:])
		grid(icons)
	}
}

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return strconv.Itoa(n) + " " + many
}

func (u *SettingsView) IconPickerInput(gtx layout.Context) {
	p := u.Settings.IconPick
	if p == nil {
		return
	}
	sp, ok := u.pickerSpace()
	if !ok {
		u.Settings.IconPick = nil
		return
	}
	if !p.focused {
		gtx.Execute(key.FocusCmd{Tag: &p.ed})
		p.focused = true
	}
	filters := []event.Filter{
		key.Filter{Focus: &p.ed, Name: key.NameDownArrow},
		key.Filter{Focus: &p.ed, Name: key.NameUpArrow},
		key.Filter{Focus: &p.ed, Name: key.NameReturn},
		key.Filter{Focus: &p.ed, Name: key.NameEnter},
	}
	if p.sel >= 0 {
		filters = append(filters, key.Filter{Focus: &p.ed, Name: key.NameLeftArrow}, key.Filter{Focus: &p.ed, Name: key.NameRightArrow})
	}
	for {
		ev, ok := gtx.Event(filters...)
		if !ok {
			break
		}
		e, ok := ev.(key.Event)
		if !ok || e.State != key.Press || len(p.flat) == 0 {
			continue
		}
		cols := max(1, p.builtCols)
		switch e.Name {
		case key.NameDownArrow:
			if p.sel < 0 {
				p.sel = 0
			} else {
				p.sel = min(len(p.flat)-1, p.sel+cols)
			}
		case key.NameUpArrow:
			p.sel = max(0, p.sel-cols)
		case key.NameLeftArrow:
			p.sel = max(0, p.sel-1)
		case key.NameRightArrow:
			p.sel = min(len(p.flat)-1, p.sel+1)
		default:
			at := p.sel
			if at < 0 {
				at = 0
			}
			u.pickIcon(sp, p.flat[at])
			continue
		}
		p.list.ScrollTo(max(0, p.cellRow[p.sel]-1))
	}
	for {
		if _, ok := p.ed.Update(gtx); !ok {
			break
		}
	}
}

func (u *SettingsView) pickIcon(sp core.Space, value string) {
	u.pickLook(sp, core.LookIcon, value)
}

func (u *SettingsView) pickLook(sp core.Space, k core.LookKey, value string) {
	p := u.Settings.IconPick
	team := u.pickerTeam(p)
	if value == spaceicon.Auto && team {
		value = ""
	}
	u.Sink().Push(core.SetSpaceLook{SpaceID: sp.ID, Key: k, Value: value, Mine: !team, Project: team})
}

func (u *SettingsView) LayoutIconPicker(gtx layout.Context) {
	p := u.Settings.IconPick
	if p == nil {
		return
	}
	sp, ok := u.pickerSpace()
	if !ok {
		u.Settings.IconPick = nil
		return
	}
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: u.Tag("iconpick:scrim"), Kinds: pointer.Press})
		if !ok {
			break
		}
		if e, ok := ev.(pointer.Event); ok && e.Kind == pointer.Press {
			u.Settings.IconPick = nil
			return
		}
	}
	if at := u.Settings.Win.ShownAt; !at.Empty() {
		defer op.Offset(at.Min).Push(gtx.Ops).Pop()
		gtx.Constraints = layout.Exact(at.Size())
		m := op.Record(gtx.Ops)
		kit.FillRoundRectAt(gtx, image.Rectangle{Max: at.Size()}, theme.Overlay, gtx.Dp(6))
		kit.Defer(gtx, m.Stop())
	}
	u.Overlay(gtx, layout.Center, 0, pickerWidth, "iconpick", func(gtx layout.Context) layout.Dimensions {
		return u.iconPickerBody(gtx, p, sp)
	})
}

func (u *SettingsView) iconPickerBody(gtx layout.Context, p *IconPicker, sp core.Space) layout.Dimensions {
	if p.closeBtn.Clicked(gtx) {
		u.Settings.IconPick = nil
	}
	for i := range p.files {
		if p.files[i].Clicked(gtx) {
			if team := i == 1; !team || p.teamOff == "" {
				u.setChangeFor(u.ShownDialog(), team)
			}
		}
	}
	if p.auto.Clicked(gtx) {
		u.pickIcon(sp, spaceicon.Auto)
	}
	if p.letters.Clicked(gtx) {
		u.pickIcon(sp, spaceicon.Letters)
	}
	for i := range p.colours {
		if p.colours[i].Clicked(gtx) {
			v := spaceicon.Auto
			if i > 0 {
				v = kit.SpaceTileColourNames[i-1]
			}
			u.pickLook(sp, core.LookColour, v)
		}
	}
	names := u.SpaceNamesNoted()
	inner := gtx.Constraints.Max.X - 2*gtx.Dp(16)
	p.build(sp.Name, names, max(1, inner/gtx.Dp(pickerCell)))
	p.hoverIcon = ""

	return layout.UniformInset(16).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.pickerHead(gtx, p, sp) }),
			kit.Vspace(12),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.pickerSearch(gtx, p) }),
			kit.Vspace(8),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.pickerList(gtx, p, sp, names) }),
			kit.Vspace(8),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.pickerStatus(gtx, p, sp, names) }),
			kit.Vspace(12),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.pickerColours(gtx, p, sp) }),
		)
	})
}

func (u *SettingsView) pickerHead(gtx layout.Context, p *IconPicker, sp core.Space) layout.Dimensions {
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.Area("iconpick:tile", func(gtx layout.Context) layout.Dimensions { return u.SpaceTileAt(gtx, sp.Name, 32) })(gtx)
		}),
		kit.Hspace(10),
		layout.Flexed(1, u.Area("iconpick:name", u.Label(theme.FontUIBold, theme.TextSizeTitle, theme.Text, "Icon of "+sp.Name).Layout)),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			on := 0
			if u.pickerTeam(p) {
				on = 1
			}
			return u.SegmentedOff(gtx, kit.ButtonSmall, "iconpick-file", []*widget.Clickable{&p.files[0], &p.files[1]}, []string{"Only me", "The team"}, []string{"mine", "team"}, []string{"", p.teamOff}, on)
		}),
		kit.Hspace(8),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.IconButton(gtx, &p.closeBtn, "btn:iconpick-close", u.Icons().Close, false, 18)
		}),
	)
}

func (u *SettingsView) pickerSearch(gtx layout.Context, p *IconPicker) layout.Dimensions {
	h := gtx.Dp(28)
	gtx.Constraints.Min.Y, gtx.Constraints.Max.Y = h, h
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	size := image.Pt(gtx.Constraints.Max.X, h)
	kit.RimFace(gtx, image.Rectangle{Max: size}, h/2, kit.RaisedFill())
	if gtx.Source.Focused(&p.ed) {
		u.Strokes.Rrect(gtx, image.Rectangle{Max: size}, h/2, float32(gtx.Dp(1))*1.5, theme.Accent)
	}
	return layout.Inset{Left: 10, Right: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.W.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.Y = 0
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return uiview.SmallIcon(gtx, u.Icons().Search, theme.IconInline)
				}),
				kit.Hspace(6),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					es := u.Editor(&p.ed, "Search "+thousands(phosphor.Len())+" icons")
					es.Font = theme.FontUI
					es.TextSize = theme.TextSize
					es.Color = theme.Text
					es.HintColor = theme.TextFaint
					es.SelectionColor = theme.TextSelection
					return u.Area("field:iconpick-search", es.Layout)(gtx)
				}),
			)
		})
	})
}

func thousands(n int) string {
	s := strconv.Itoa(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

func (u *SettingsView) pickerList(gtx layout.Context, p *IconPicker, sp core.Space, names []string) layout.Dimensions {
	h := gtx.Dp(pickerListHeight)
	gtx.Constraints.Min.Y, gtx.Constraints.Max.Y = h, h
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	dims := u.OverlayList(gtx, &p.list, len(p.rows), func(gtx layout.Context, i int) layout.Dimensions {
		return u.pickerRow(gtx, p, sp, names, i)
	})
	if f := p.list.Position.First; f < len(p.rows) {
		next := f+1 < len(p.rows) && p.rows[f+1].kind == pickHeader
		if hd := p.rows[f].header; hd >= 0 && !next && (hd != f || p.list.Position.Offset > 0) {
			macro := op.Record(gtx.Ops)
			hg := gtx
			hg.Constraints.Min.Y = 0
			d := u.pickerHeader(hg, p.rows[hd].title)
			call := macro.Stop()
			paint.FillShape(gtx.Ops, theme.Popup, clip.Rect{Max: image.Pt(gtx.Constraints.Max.X, d.Size.Y)}.Op())
			call.Add(gtx.Ops)
		}
	}
	return dims
}

func (u *SettingsView) pickerHeader(gtx layout.Context, title string) layout.Dimensions {
	return layout.Inset{Top: 8, Bottom: 4}.Layout(gtx, u.Area("iconpick-header:"+title, u.Label(theme.FontUIBold, theme.TextSizeSmall, theme.TextDim, title).Layout))
}

func (u *SettingsView) pickerRow(gtx layout.Context, p *IconPicker, sp core.Space, names []string, i int) layout.Dimensions {
	r := p.rows[i]
	switch r.kind {
	case pickChoices:
		return u.pickerChoices(gtx, p, sp, names)
	case pickHeader:
		return u.pickerHeader(gtx, r.title)
	case pickNone:
		return layout.Inset{Top: 24, Bottom: 24}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.N.Layout(gtx, u.Area("iconpick:none", u.Label(theme.FontUI, theme.TextSize, theme.TextDim, r.title).Layout))
		})
	}
	children := make([]layout.FlexChild, len(r.icons))
	for k, name := range r.icons {
		at := r.first + k
		children[k] = layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.pickerCell(gtx, p, sp, name, at)
		})
	}
	return layout.Flex{Axis: layout.Horizontal}.Layout(gtx, children...)
}

func (u *SettingsView) pickerCell(gtx layout.Context, p *IconPicker, sp core.Space, name string, at int) layout.Dimensions {
	c := p.clicks[name]
	if c == nil {
		c = &widget.Clickable{}
		p.clicks[name] = c
	}
	if c.Clicked(gtx) {
		p.sel = at
		u.pickIcon(sp, name)
	}
	side := gtx.Dp(pickerCell)
	sz := image.Pt(side, side)
	gtx.Constraints = layout.Exact(sz)
	return c.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		r := image.Rectangle{Max: sz}.Inset(gtx.Dp(2))
		rad := gtx.Dp(6)
		switch {
		case at == p.sel:
			kit.FillRoundRectAt(gtx, r, theme.Selected, rad)
		case c.Hovered():
			kit.FillRoundRectAt(gtx, r, theme.Hover, rad)
		}
		if c.Hovered() {
			p.hoverIcon = name
		}
		if sp.Icon == name {
			u.Strokes.Rrect(gtx, r, rad, float32(gtx.Dp(1))*1.5, theme.Accent)
		}
		ic := kit.SpaceGlyph(name)
		if ic == nil {
			return layout.Dimensions{Size: sz}
		}
		g := gtx.Dp(pickerGlyph)
		off := op.Offset(image.Pt((side-g)/2, (side-g)/2)).Push(gtx.Ops)
		igtx := gtx
		igtx.Constraints = layout.Exact(image.Pt(g, g))
		u.Area("iconpick-icon:"+name, func(gtx layout.Context) layout.Dimensions {
			return kit.DrawIcon(gtx, ic, theme.Text)
		})(igtx)
		off.Pop()
		return layout.Dimensions{Size: sz}
	})
}

func (u *SettingsView) pickerChoices(gtx layout.Context, p *IconPicker, sp core.Space, names []string) layout.Dimensions {
	guess, word := spaceicon.GuessFrom(sp.Name, names)
	autoWords := "Automatic: letters, no word of the name is sure"
	if guess != "" {
		autoWords = "Automatic: " + iconWords(guess) + ", from “" + word + "”"
	}
	choice := func(c *widget.Clickable, id string, look kit.SpaceLook, words string, on bool) layout.FlexChild {
		return layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return u.ClickRow(gtx, c, "iconpick:"+id, on, 36, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if col, ok := kit.SpaceTileColourNamed(sp.Colour); ok {
							look.Colour, look.HasColour = col, true
						}
						return u.SpaceTileLook(gtx, sp.Name, 22, look)
					}),
					kit.Hspace(8),
					layout.Flexed(1, u.Label(theme.FontUI, theme.TextSize, theme.Text, words).Layout),
				)
			})
		})
	}
	icon := sp.Icon
	return layout.Inset{Bottom: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
			choice(&p.auto, "auto", kit.SpaceLook{Icon: guess}, autoWords, icon == "" || icon == spaceicon.Auto),
			kit.Hspace(8),
			choice(&p.letters, "letters", kit.SpaceLook{}, "Letters", icon == spaceicon.Letters),
		)
	})
}

func (u *SettingsView) pickerStatus(gtx layout.Context, p *IconPicker, sp core.Space, names []string) layout.Dimensions {
	name := p.hoverIcon
	if name == "" && p.sel >= 0 && p.sel < len(p.flat) {
		name = p.flat[p.sel]
	}
	file, whose := spacefile.Project.Rel(), "for the team"
	if !u.pickerTeam(p) {
		file, whose = spacefile.Mine.Rel(), "for only you"
	}
	line := ""
	switch {
	case name != "":
		line = uiview.UpperFirst(iconWords(name)) + ", " + whose + ", in " + file + "."
		for _, other := range names {
			if other != sp.Name && u.SpaceLookOf(other).Icon == name {
				also := " Also " + other + "'s"
				if c := u.SpaceTileColourOf(other); c == u.SpaceTileColourOf(sp.Name) {
					also += ", in the same " + cmp.Or(kit.SpaceTileColourName(c), "colour")
				}
				line += also + "."
				break
			}
		}
	case p.teamOff != "":
		line = p.teamOff
	default:
		line = "A pick is " + whose + ", in " + file + "."
	}
	return u.Area("iconpick:status", u.NoteColour(line, theme.TextDim))(gtx)
}

const (
	colourDisc unit.Dp = 22
	colourSlot unit.Dp = 32
)

func (u *SettingsView) pickerColours(gtx layout.Context, p *IconPicker, sp core.Space) layout.Dimensions {
	auto := u.SpaceTileAutoColour(sp.Name)
	autoTip := "Automatic, from the name"
	if n := kit.SpaceTileColourName(auto); n != "" {
		autoTip = "Automatic, from the name: " + n
	}
	set := sp.Colour
	if _, ok := kit.SpaceTileColourNamed(set); !ok {
		set = ""
	}
	disc := func(c *widget.Clickable, id, swatch, tip string, col color.NRGBA, on bool) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			slot, side := gtx.Dp(colourSlot), gtx.Dp(colourDisc)
			size := image.Pt(slot, slot)
			gtx.Constraints = layout.Exact(size)
			u.TextTip(gtx, id, tip, func(gtx layout.Context) layout.Dimensions {
				return c.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					in := (slot - side) / 2
					r := image.Rect(in, in, in+side, in+side)
					kit.FillEllipse(gtx, r, col)
					if on || c.Hovered() {
						ring := theme.TextDim
						if on {
							ring = theme.Accent
						}
						u.Strokes.Rrect(gtx, r.Inset(-gtx.Dp(3)), side, float32(gtx.Dp(2)), ring)
					}
					return u.Area(swatch, func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{Size: size} })(gtx)
				})
			})
			return layout.Dimensions{Size: size}
		})
	}
	children := []layout.FlexChild{
		layout.Rigid(u.Label(theme.FontUIMedium, theme.TextSize, theme.Text, "Colour").Layout),
		kit.Hspace(12),
		disc(&p.colours[0], "iconpick-colour:auto", "iconpick-colour:auto-swatch", autoTip, auto, set == ""),
		kit.Hspace(4),
		layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "Automatic").Layout),
		kit.Hspace(16),
	}
	for i, n := range kit.SpaceTileColourNames {
		col, _ := kit.SpaceTileColourNamed(n)
		children = append(children, disc(&p.colours[i+1], "iconpick-colour:"+n, "iconpick-colour-swatch:"+n, uiview.UpperFirst(n), col, set == n))
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
}

func iconRowWords(sp core.Space, team, guess, word string) string {
	say := func(v string) string {
		switch v {
		case "", spaceicon.Auto:
			if guess == "" {
				return "automatic, its letters"
			}
			return "automatic, " + iconWords(guess) + " from “" + word + "”"
		case spaceicon.Letters:
			return "letters"
		}
		return iconWords(v)
	}
	words := uiview.UpperFirst(say(sp.Icon))
	if !sp.IconMine {
		return words
	}
	words += ", only for you"
	if t := say(team); t != say(sp.Icon) {
		words += ". The team's: " + t
	}
	return words
}

func iconWords(name string) string { return strings.ReplaceAll(name, "-", " ") }

func (u *SettingsView) iconRow(gtx layout.Context, p *SpacePage) {
	sp := p.Sp
	w := &u.Settings.Win.Sp
	change := w.Click("btn:space-icon-change")
	if change.Clicked(gtx) {
		teamOff := ""
		if pr := p.S.Problem; pr != nil && pr.Path == spacefile.Project.Rel() {
			teamOff = spacefile.Project.Rel() + " has an error: a pick goes to " + spacefile.Mine.Rel()
		}
		u.OpenIconPicker(sp, teamOff)
	}
	var line layout.Widget
	if v := sp.Icon; v != "" && v != spaceicon.Auto && v != spaceicon.Letters {
		if _, ok := phosphor.Lookup(v); !ok {
			file := spacefile.Project.Rel()
			if sp.IconMine {
				file = spacefile.Mine.Rel()
			}
			fix := w.Click("btn:space-icon-fix")
			meant := spaceicon.Closest(v)
			if meant != "" && fix.Clicked(gtx) {
				u.Sink().Push(core.SetSpaceLook{SpaceID: sp.ID, Key: core.LookIcon, Value: meant, Mine: sp.IconMine, Project: !sp.IconMine})
			}
			say := "No icon “" + v + "” in " + file + "."
			if meant == "" {
				say += " The tile shows its letters."
			} else {
				say += " Did you mean"
			}
			ink := theme.StatusColor(core.Working)
			line = func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
					layout.Rigid(u.Area("space-icon:unknown", u.NoteColour(say, ink))),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if meant == "" {
							return layout.Dimensions{}
						}
						return layout.Inset{Left: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return u.Link(gtx, fix, "link:space-icon-fix", meant)
						})
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if meant == "" {
							return layout.Dimensions{}
						}
						return u.NoteColour("?", ink)(gtx)
					}),
				)
			}
		}
	}
	guess, word := spaceicon.GuessFrom(sp.Name, u.SpaceNamesNoted())
	words := iconRowWords(sp, p.S.File.Project.Icon, guess, word)
	top := p.lookGroup()
	p.Row(uiview.SetRow{Key: "icon", Keys: []string{"colour"}, Label: "Icon", LineW: line, NoTag: true, Control: func(gtx layout.Context) layout.Dimensions {
		return flowOnLine(gtx, 8, 4,
			u.Area("space-icon:tile", func(gtx layout.Context) layout.Dimensions { return u.SpaceTileAt(gtx, sp.Name, 18) }),
			u.Area("space-icon:words", u.Label(theme.FontUI, theme.TextSize, theme.Text, words).Layout),
			u.smallButton(change, "btn:space-icon-change", "Change…"),
		)
	}})
	p.Items[len(p.Items)-1].Top = top
}
