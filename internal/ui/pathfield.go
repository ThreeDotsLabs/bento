package ui

import (
	"image"
	"image/color"
	"io/fs"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/filepick"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/settingsview"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const pathRows = 8

type pathEntry struct {
	name string
	dir  bool
}

type pathAnswer struct {
	path string
	err  error
}

type picking struct {
	answer chan pathAnswer
	stop   chan struct{}
}

func (p *picking) waiting() bool { return p.answer != nil }

func (p *picking) start() (stop <-chan struct{}, done func(string, error)) {
	if p.stop != nil {
		close(p.stop)
	}
	ch, st := make(chan pathAnswer, 1), make(chan struct{})
	p.answer, p.stop = ch, st
	return st, func(path string, err error) { ch <- pathAnswer{path: path, err: err} }
}

func (p *picking) take() (pathAnswer, bool) {
	if p.answer == nil {
		return pathAnswer{}, false
	}
	select {
	case a := <-p.answer:
		p.answer, p.stop = nil, nil
		return a, true
	default:
		return pathAnswer{}, false
	}
}

func pickingWords(button string) string {
	return "Choosing in another window. Lost it? " + button + " opens it again."
}

type pathState struct {
	choose  widget.Clickable
	rows    [pathRows]widget.Clickable
	dismiss int
	open    bool
	sel     int
	last    string
	shown   []string
	lists   map[string][]pathEntry
	read    chan pathListed
	readDir string
	pick    picking
	opts    uiview.PathOpts
	drawn   uint64
}

func asTallAs(h int, w layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		if h <= 0 {
			return w(gtx)
		}
		return settingsview.InMiddle(gtx, h, w)
	}
}

type pathListed struct {
	dir     string
	entries []pathEntry
}

func (u *UI) SetPicker(p filepick.Picker) { u.picker = p }

func (u *UI) SetPathReads(run func(read func())) { u.pathReads = run }

func (u *UI) ReadBehind(read func()) {
	if u.pathReads == nil {
		read()
		return
	}
	u.pathReads(read)
}

func (u *UI) pathStateOf(ed *widget.Editor) *pathState {
	if u.pathFields == nil {
		u.pathFields = map[*widget.Editor]*pathState{}
	}
	st := u.pathFields[ed]
	if st == nil {
		st = &pathState{sel: -1, last: ed.Text()}
		u.pathFields[ed] = st
	}
	return st
}

func (u *UI) pathListOpen(ed *widget.Editor) bool {
	st := u.pathFields[ed]
	return st != nil && st.open && len(st.shown) > 0
}

func (u *UI) pickerWhy() string {
	if u.picker == nil {
		return "No file chooser in this window"
	}
	return u.picker.Why()
}

func (u *UI) PathRowField(id string, ed *widget.Editor, hint string, o uiview.PathOpts) layout.Widget {
	o.Row = true
	return u.PathAround(id, ed, o, u.RowField(id, ed, hint, kit.FieldCode))
}

func (u *UI) PathFieldLabelled(id, label string, ed *widget.Editor, hint string, o uiview.PathOpts) layout.Widget {
	field := u.PathAround(id, ed, o, u.Field(id, "", ed, hint, false))
	if label == "" {
		return field
	}
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, label).Layout),
			kit.Vspace(4),
			layout.Rigid(field),
		)
	}
}

func (u *UI) PathAround(id string, ed *widget.Editor, o uiview.PathOpts, field layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		st := u.pathStateOf(ed)
		u.pathUpdate(gtx, id, ed, st, o)
		var fieldSize image.Point
		row := func(gtx layout.Context) layout.Dimensions {
			return u.pathRow(gtx, id, st, o, field, &fieldSize)
		}
		var dims layout.Dimensions
		if note := u.pathNote(id, st, o); note == nil {
			dims = row(gtx)
		} else {
			dims = layout.Flex{Axis: layout.Vertical}.Layout(gtx, layout.Rigid(row), kit.Vspace(4), layout.Rigid(note))
		}
		if st.open && len(st.shown) > 0 {
			u.pathList(gtx, id, ed, st, fieldSize, o.Under)
		}
		return dims
	}
}

func (u *UI) pathNote(id string, st *pathState, o uiview.PathOpts) layout.Widget {
	words, area := "", ""
	if o.Waiting != nil {
		if st.pick.waiting() {
			words = pickingWords("Choose…")
		}
		o.Waiting(words)
	}
	switch {
	case st.pick.waiting() && o.Waiting != nil:
		return nil
	case st.pick.waiting():
		words, area = pickingWords("Choose…"), "path-picking:"+id
	case u.picker != nil && u.picker.Why() != "":
		words, area = u.picker.Why(), "path-why:"+id
	default:
		return nil
	}
	return u.Area(area, u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, words).Layout)
}

func (u *UI) pathRow(gtx layout.Context, id string, st *pathState, o uiview.PathOpts, field layout.Widget, fieldSize *image.Point) layout.Dimensions {
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			d := field(gtx)
			*fieldSize = d.Size
			return d
		}),
		kit.Hspace(6),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			h := 0
			if o.Row {
				h = gtx.Dp(settingsview.LookLine) - 2*gtx.Dp(kit.ButtonSmallPadY)
			}
			if why := u.pickerWhy(); why != "" {
				face := u.Area("path-choose:"+id+":disabled", func(gtx layout.Context) layout.Dimensions {
					return layout.Background{}.Layout(gtx, disabledFace(u), func(gtx layout.Context) layout.Dimensions {
						return kit.ButtonInset(kit.ButtonSmall).Layout(gtx, asTallAs(h, u.Label(theme.FontUIMedium, kit.ButtonText(kit.ButtonSmall), kit.GreyedInk(), "Choose…").Layout))
					})
				})
				return u.Tipped(gtx, "tooltip:path-choose:"+id, why, func(gtx layout.Context) layout.Dimensions {
					return u.GreyedStop(gtx, "path-choose:"+id, face)
				})
			}
			content := u.ChordContent("Choose…", keymap.Spell("⌘O"), kit.ButtonPlain, kit.ButtonSmall)
			return u.ButtonWith(gtx, &st.choose, "path-choose:"+id, kit.ButtonPlain, kit.ButtonSmall, func(ink color.NRGBA) layout.Widget {
				return asTallAs(h, content(ink))
			})
		}),
	)
}

func (u *UI) pathUpdate(gtx layout.Context, id string, ed *widget.Editor, st *pathState, o uiview.PathOpts) {
	if st.pick.waiting() {
		if a, ok := st.pick.take(); !ok {
			u.WakeAt(u.now.Add(100 * time.Millisecond))
		} else {
			switch {
			case a.err != nil:
				chooseEnded(o, uiview.ChooseFailed)
				u.notifyRefused("Choose… didn't open: " + a.err.Error())
			case a.path == "":
				chooseEnded(o, uiview.ChooseCancelled)
			default:
				chooseEnded(o, uiview.ChoosePicked)
				p := uiview.TildeUI(u.Home(), a.path)
				if o.Take != nil {
					p = o.Take(ed.Text(), p)
				}
				u.pathSet(ed, st, p)
				gtx.Execute(key.FocusCmd{Tag: ed})
			}
		}
	}
	st.opts, st.drawn = o, u.frameN
	focused := gtx.Source.Focused(ed)
	if st.choose.Clicked(gtx) {
		u.pathChoose(ed, st, o)
	}
	for i := range st.rows {
		if i < len(st.shown) && st.rows[i].Clicked(gtx) {
			u.pathSet(ed, st, st.shown[i])
			st.open = false
			gtx.Execute(key.FocusCmd{Tag: ed})
		}
	}
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &st.dismiss, Kinds: pointer.Press})
		if !ok {
			break
		}
		if e, ok := ev.(pointer.Event); ok && e.Kind == pointer.Press {
			st.open = false
		}
	}
	if t := ed.Text(); t != st.last {
		st.last, st.open, st.sel = t, focused, -1
	}
	if !focused && !st.pick.waiting() {
		st.open = false
	}
	st.shown = nil
	if !st.open || o.Lines {
		return
	}
	dirText, _, ok := splitPathText(ed.Text())
	if !ok {
		return
	}
	dir := pathDirOf(u.Home(), dirText)
	u.pathRead(st, dir)
	if entries, ok := st.lists[dir]; ok {
		st.shown = pathMatches(ed.Text(), entries, o)
		if st.sel >= len(st.shown) {
			st.sel = -1
		}
	}
}

func (u *UI) pathKeys(gtx layout.Context) {
	for ed, st := range u.pathFields {
		if st.drawn+1 < u.frameN && !st.pick.waiting() {
			delete(u.pathFields, ed)
			continue
		}
		if !gtx.Source.Focused(ed) {
			continue
		}
		filters := []event.Filter{key.Filter{Focus: ed, Name: "O", Required: key.ModShortcut}}
		if st.open && len(st.shown) > 0 {
			filters = append(filters,
				key.Filter{Focus: ed, Name: key.NameDownArrow},
				key.Filter{Focus: ed, Name: key.NameUpArrow},
				key.Filter{Focus: ed, Name: key.NameTab},
				key.Filter{Focus: ed, Name: key.NameEscape})
			if st.sel >= 0 {
				filters = append(filters, key.Filter{Focus: ed, Name: key.NameReturn})
			}
		}
		for {
			ev, ok := gtx.Event(filters...)
			if !ok {
				break
			}
			e, ok := ev.(key.Event)
			if !ok || e.State != key.Press {
				continue
			}
			n := len(st.shown)
			switch {
			case e.Name == "O":
				if u.pickerWhy() == "" {
					u.pathChoose(ed, st, st.opts)
				}
			case n == 0:
			case e.Name == key.NameDownArrow:
				st.sel = (st.sel + 1) % n
			case e.Name == key.NameUpArrow:
				st.sel = (max(st.sel, 0) - 1 + n) % n
			case e.Name == key.NameTab || e.Name == key.NameReturn:
				u.pathSet(ed, st, st.shown[max(st.sel, 0)])
				st.open = e.Name == key.NameTab
			case e.Name == key.NameEscape:
				st.open = false
			}
		}
	}
}

func (u *UI) pathSet(ed *widget.Editor, st *pathState, text string) {
	ed.SetText(text)
	n := len([]rune(text))
	ed.SetCaret(n, n)
	st.last, st.sel = text, -1
}

func (u *UI) pathRead(st *pathState, dir string) {
	if st.read != nil {
		select {
		case l := <-st.read:
			if st.lists == nil {
				st.lists = map[string][]pathEntry{}
			}
			st.lists[l.dir] = l.entries
			st.read = nil
		default:
			return
		}
	}
	if _, ok := st.lists[dir]; ok || u.fsys == nil {
		return
	}
	ch := make(chan pathListed, 1)
	fsys := u.fsys
	read := func() { ch <- pathListed{dir: dir, entries: listPathDir(fsys, dir)} }
	st.read, st.readDir = ch, dir
	u.ReadBehind(read)
	select {
	case l := <-ch:
		if st.lists == nil {
			st.lists = map[string][]pathEntry{}
		}
		st.lists[l.dir] = l.entries
		st.read = nil
	default:
	}
}

type pathFS interface {
	ReadDir(name string) ([]fs.DirEntry, error)
	Stat(name string) (fs.FileInfo, error)
}

func listPathDir(fsys pathFS, dir string) []pathEntry {
	des, err := fsys.ReadDir(dir)
	if err != nil {
		return []pathEntry{}
	}
	out := make([]pathEntry, 0, len(des))
	for _, de := range des {
		isDir := de.IsDir()
		if !isDir && de.Type()&fs.ModeSymlink != 0 {
			if fi, err := fsys.Stat(filepath.Join(dir, de.Name())); err == nil {
				isDir = fi.IsDir()
			}
		}
		out = append(out, pathEntry{name: de.Name(), dir: isDir})
	}
	return out
}

func splitPathText(text string) (dirText, name string, ok bool) {
	if !strings.HasPrefix(text, "/") && !strings.HasPrefix(text, "~/") {
		return "", "", false
	}
	i := strings.LastIndex(text, "/")
	return text[:i+1], text[i+1:], true
}

func pathDirOf(home, dirText string) string {
	d := uiview.ExpandHomeUI(home, strings.TrimSuffix(dirText, "/"))
	if d == "" || d == "~" {
		d = uiview.ExpandHomeUI(home, "~")
	}
	if dirText == "/" {
		d = "/"
	}
	return d
}

func pathMatches(text string, entries []pathEntry, o uiview.PathOpts) []string {
	dirText, typed, ok := splitPathText(text)
	if !ok {
		return nil
	}
	low := strings.ToLower(typed)
	var dirs, files []string
	for _, e := range entries {
		if !e.dir && o.Kind == filepick.Folder {
			continue
		}
		if strings.HasPrefix(e.name, ".") && !strings.HasPrefix(typed, ".") && !o.Hidden {
			continue
		}
		if !strings.HasPrefix(strings.ToLower(e.name), low) {
			continue
		}
		if e.dir {
			dirs = append(dirs, e.name)
		} else {
			files = append(files, e.name)
		}
	}
	sort.Strings(dirs)
	sort.Strings(files)
	out := make([]string, 0, len(dirs)+len(files))
	for _, d := range dirs {
		out = append(out, dirText+d+"/")
	}
	for _, f := range files {
		out = append(out, dirText+f)
	}
	if len(out) == 1 && (out[0] == text || out[0] == text+"/") {
		return nil
	}
	if len(out) > pathRows {
		out = out[:pathRows]
	}
	return out
}

func (u *UI) pathChoose(ed *widget.Editor, st *pathState, o uiview.PathOpts) {
	if u.picker == nil {
		return
	}
	st.open = false
	stop, done := st.pick.start()
	home, text, fsys, picker := u.Home(), strings.TrimSpace(ed.Text()), u.fsys, u.picker
	req := filepick.Request{Kind: o.Kind, Title: o.Title, Button: o.Button, Hidden: o.Hidden, Stop: stop}
	open := func() {
		req.Start = nearestFolder(fsys, home, text)
		picker.Pick(req, done)
	}
	chooseEnded(o, uiview.ChooseOpened)
	if u.pathReads == nil {
		open()
	} else {
		u.pathReads(open)
	}
	u.WakeAt(u.now.Add(100 * time.Millisecond))
}

func chooseEnded(o uiview.PathOpts, end uiview.ChooseEnd) {
	if o.Counted != nil {
		o.Counted(end)
	}
}

func nearestFolder(fsys pathFS, home, text string) string {
	if fsys == nil {
		return home
	}
	if !strings.HasPrefix(text, "/") && !strings.HasPrefix(text, "~") {
		return home
	}
	p := filepath.Clean(uiview.ExpandHomeUI(home, text))
	for {
		if fi, err := fsys.Stat(p); err == nil && fi.IsDir() {
			return p
		}
		up := filepath.Dir(p)
		if up == p {
			return home
		}
		p = up
	}
}

func (u *UI) pathList(gtx layout.Context, id string, ed *widget.Editor, st *pathState, field image.Point, under int) {
	m := op.Record(gtx.Ops)
	far := 1 << 20
	area := clip.Rect{Min: image.Pt(-far, -far), Max: image.Pt(far, far)}.Push(gtx.Ops)
	pass := pointer.PassOp{}.Push(gtx.Ops)
	event.Op(gtx.Ops, &st.dismiss)
	pass.Pop()
	area.Pop()
	op.Defer(gtx.Ops, m.Stop())

	m = op.Record(gtx.Ops)
	op.Offset(image.Pt(0, field.Y+under+gtx.Dp(2))).Add(gtx.Ops)
	rowH := gtx.Dp(theme.MenuRowHeight)
	gtx.Constraints.Min = image.Point{}
	gtx.Constraints.Max = image.Pt(field.X, len(st.shown)*rowH+2*gtx.Dp(theme.PadSmall))
	gtx.Constraints.Min.X = field.X
	u.Surface(gtx, surfaceList(), u.Area("path-list:"+id, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: theme.PadSmall, Bottom: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			children := make([]layout.FlexChild, len(st.shown))
			for i, s := range st.shown {
				children[i] = layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.ClickRow(gtx, &st.rows[i], "path-list:"+id+":"+s, i == st.sel, theme.MenuRowHeight, func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Left: 8, Right: 8}.Layout(gtx, u.Label(theme.FontMono, theme.TextSizeMono, theme.Text, s).Layout)
					})
				})
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
		})
	}))
	op.Defer(gtx.Ops, m.Stop())
}
