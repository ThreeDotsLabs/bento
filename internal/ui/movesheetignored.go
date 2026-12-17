package ui

import (
	"slices"
	"strings"

	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const moveIgnoredModeRow = "move-ignored-mode"

func (u *UI) moveIgnoredBlock(spec *uiview.ConfirmSpec, ms moveSheet, f core.MoveFacts, space core.Space, from core.Worktree, remEnv core.ID, to, agent string) movedIgnored {
	if len(f.Ignored) == 0 {
		return moveIgnoredRows(spec, f, remEnv, to, u.state.PlaceName(from.RemEnv))
	}
	choice := u.state.IgnoredChoiceOf(space.ID, remEnv)
	mode := choice.Mode
	if ms.modeSet {
		mode = ms.ignoredMode
	}
	var keep core.Place
	if from.RemEnv != remEnv {
		keep = u.state.PlaceIn(remEnv)
	}
	segs, ids := make([]string, len(core.IgnoredModes)), make([]string, len(core.IgnoredModes))
	on := 0
	for i, md := range core.IgnoredModes {
		segs[i], ids[i] = md.Label(), "ignored-"+md.Label()
		if md == mode {
			on = i
		}
	}
	spec.Rows = append(spec.Rows, uiview.ConfirmRow{Id: moveIgnoredModeRow, Kind: "Ignored", Name: "Files git ignores", Prose: true,
		What: "bento remembers this choice for " + space.Name + "'s moves to " + to, Segments: segs, SegmentIDs: ids, Segment: on})
	spec.OnSegment = func(row, seg string) {
		if row != moveIgnoredModeRow {
			return
		}
		for _, md := range core.IgnoredModes {
			if "ignored-"+md.Label() == seg {
				u.pickIgnoredMode(md)
			}
		}
	}
	var m movedIgnored
	switch mode {
	case core.IgnoredAll:
		m = ignoredRowsChose(spec, f, remEnv, to, u.state.PlaceName(from.RemEnv), 0, "move-ignored:", choice, keep)
		m.Folded = nil
		var n int
		var size int64
		for _, ig := range f.Ignored {
			if !slices.Contains(m.keysStay, ig.Path) {
				n++
				size += ig.Size
			}
		}
		what := "all go, the big ones too"
		if keep.TakesNoKeys() {
			if keys := append(slices.Clone(m.keysStay), keysInside(f, m)...); len(keys) > 0 {
				what = "all go but " + kit.Plural(len(keys), "file", "files") + " with keys or tokens"
			}
		}
		spec.Rows = append(spec.Rows, uiview.ConfirmRow{Id: "move-ignored-all", Kind: goesKind(n > 0), KindAccent: n > 0, Prose: true,
			Name: kit.Plural(n, "file git ignores", "files git ignores") + " · " + sizeWords(size), What: what})
	case core.IgnoredNone:
		m = ignoredRowsChose(spec, f, remEnv, to, u.state.PlaceName(from.RemEnv), moveIgnoredShown, "move-ignored:", choice, keep)
		m.Folded = nil
		stays := u.state.PlaceName(from.RemEnv)
		for i := range spec.Rows {
			if r := &spec.Rows[i]; r.Tick && strings.HasPrefix(r.Id, "move-ignored:") && r.Greyed == "" {
				var size string
				for _, w := range m.words {
					if w.id == r.Id {
						size = w.size
					}
				}
				r.On, r.Greyed, r.Warn, r.Kind = false, ignoredNoneWhy(stays, size), false, goesKind(false)
			}
		}
		spec.Rows = append(spec.Rows, uiview.ConfirmRow{Id: "move-ignored-none", Kind: goesKind(false), Prose: true,
			Name: kit.Plural(len(f.Ignored), "file git ignores stays", "files git ignores stay") + " in the folder on " + u.state.PlaceName(from.RemEnv)})
	default:
		m = ignoredRowsChose(spec, f, remEnv, to, u.state.PlaceName(from.RemEnv), moveIgnoredShown, "move-ignored:", choice, keep)
		m.foldedLine(spec, f)
	}
	m.mode, m.listed = mode, true
	m.choice.Place = remEnv
	inside := keysInside(f, m)
	if keep.TakesNoKeys() {
		m.keysLeft = append(slices.Clone(m.keysStay), inside...)
	}
	if keep.TakesNoKeys() && agent != "" && mode != core.IgnoredNone {
		spec.FootLine = core.KeysStayFoot(agent, to, u.state.PlaceName(from.RemEnv), append(slices.Clone(m.keysStay), inside...))
	}
	return m
}

func keysInside(f core.MoveFacts, m movedIgnored) []string {
	var out []string
	for _, p := range f.Secrets {
		if !slices.Contains(m.Rowed, p) {
			out = append(out, p)
		}
	}
	return out
}

func (m movedIgnored) remember(t sheetTicks, on []bool) *core.IgnoredChoice {
	if !m.listed {
		return nil
	}
	c := m.chosen(t, on)
	if c.Mode == m.choice.Mode && sameSet(c.Off, m.choice.Off) && sameSet(c.On, m.choice.On) {
		return nil
	}
	return &c
}

func (m movedIgnored) picked() *core.IgnoredMode {
	if !m.listed {
		return nil
	}
	mode := m.mode
	return &mode
}

func sameSet(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for _, p := range a {
		if !slices.Contains(b, p) {
			return false
		}
	}
	return true
}

func (m movedIgnored) chosen(t sheetTicks, on []bool) core.IgnoredChoice {
	c := core.IgnoredChoice{Place: m.choice.Place, Mode: m.mode}
	if m.mode != core.IgnoredChoose {
		return c
	}
	for _, p := range m.choice.Off {
		if !slices.Contains(m.order, p) {
			c.Off = append(c.Off, p)
		}
	}
	for _, p := range m.choice.On {
		if !slices.Contains(m.order, p) {
			c.On = append(c.On, p)
		}
	}
	for _, p := range m.Rowed {
		if slices.Contains(m.keysStay, p) {
			if slices.Contains(m.choice.Off, p) {
				c.Off = append(c.Off, p)
			}
			continue
		}
		ticked := t.on(on, m.prefix+p)
		switch {
		case ticked && m.over[p]:
			c.On = append(c.On, p)
		case !ticked && !m.over[p]:
			c.Off = append(c.Off, p)
		}
	}
	return c
}

func (u *UI) pickIgnoredMode(mode core.IgnoredMode) {
	d := u.dialog
	if d == nil || d.kind != uiview.DialogConfirm || d.moving == nil {
		return
	}
	d.noteAsideTouch()
	aside, _ := asideOf(d.confirm.Rows, d.ticks, true)
	was := map[string]bool{}
	i := 0
	for _, r := range d.confirm.Rows {
		if r.Tick {
			if i < len(d.ticks) && r.Greyed == "" {
				was[r.Id] = d.ticks[i].Value
			}
			i++
		}
	}
	d.moving.ignoredMode, d.moving.modeSet = mode, true
	spec, ms := u.moveSpec(*d.moving)
	d.confirm, d.moving = spec, &ms
	d.ticks = nil
	d.confirmTicks(spec)
	i = 0
	for _, r := range spec.Rows {
		if r.Tick {
			if v, ok := was[r.Id]; ok && r.Greyed == "" && r.Id != "move-remove" {
				d.ticks[i].Value = v
			}
			if r.Id == "move-remove" && r.Greyed == "" {
				if ms.asideTouched {
					d.ticks[i].Value = aside && r.On
				}
				d.moving.asideSet = d.ticks[i].Value
			}
			i++
		}
	}
}

func asideOf(rows []uiview.ConfirmRow, ticks []widget.Bool, ticked bool) (on, ok bool) {
	i := 0
	for _, r := range rows {
		if !r.Tick {
			continue
		}
		if r.Id == "move-remove" && r.Greyed == "" {
			if !ticked {
				return r.On, true
			}
			if i < len(ticks) {
				return ticks[i].Value, true
			}
			return false, false
		}
		i++
	}
	return false, false
}

func (d *dialogState) noteAsideTouch() {
	if d.moving == nil || d.moving.asideTouched {
		return
	}
	if v, ok := asideOf(d.confirm.Rows, d.ticks, true); ok && v != d.moving.asideSet {
		d.moving.asideTouched = true
	}
}

func (m movedIgnored) stays(t sheetTicks, on []bool) []string {
	taken := m.paths(t, on)
	var out []string
	for _, p := range m.order {
		if !slices.Contains(taken, p) && !slices.Contains(m.keysStay, p) {
			out = append(out, p)
		}
	}
	return out
}

func restOn(rows []uiview.ConfirmRow) []bool {
	var on []bool
	for _, r := range rows {
		if r.Tick {
			on = append(on, r.On && r.Greyed == "")
		}
	}
	return on
}

func (m movedIgnored) asideTick(row *uiview.ConfirmRow, rows []uiview.ConfirmRow, from, to string) func(t sheetTicks) func(on []bool) map[string]uiview.RowWords {
	if row.Greyed != "" {
		return nil
	}
	if len(m.keysLeft) > 0 {
		row.On, row.Greyed = false, core.KeysKeepFolderWhy(from, to, m.keysLeft)
		return nil
	}
	if len(m.order) == 0 {
		return nil
	}
	if s := m.stays(ticksOf(rows), restOn(rows)); len(s) > 0 {
		row.On, row.What = false, core.AsideWithWords(s, from)
	}
	id, name := row.Id, row.Name
	return func(t sheetTicks) func(on []bool) map[string]uiview.RowWords {
		return func(on []bool) map[string]uiview.RowWords {
			return map[string]uiview.RowWords{id: {Name: name, What: core.AsideWithWords(m.stays(t, on), from)}}
		}
	}
}

func ignoredNoneWhy(from, size string) string {
	why := "Stays in the folder on " + from + ": None is picked"
	if size == "" {
		return why
	}
	return why + " · " + size
}
