package settingsview

import (
	"image"
	"maps"
	"reflect"
	"slices"
	"strings"
	"time"

	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/catalog"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/provenance"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/tools"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type frozenRows struct {
	frozen, toolchains uintptr
	added              int
	space              core.ID
	rows               []*frozenRow
	reads              []SourceRead
	asking             []bool
	head               string
}

func mapID[M ~map[K]V, K comparable, V any](m M) uintptr {
	if m == nil {
		return 0
	}
	return uintptr(reflect.ValueOf(m).UnsafePointer())
}

func sameRead(a, b SourceRead) bool {
	return a.Pending == b.Pending && a.Err == b.Err && mapID(a.Sources) == mapID(b.Sources) && a.Recipe == b.Recipe
}

func readsSource(ft core.FrozenTool) bool {
	return ft.Own != nil || strings.HasPrefix(ft.Backend, "aqua:")
}

func (u *SettingsView) frozenSection(gtx layout.Context, p *SpacePage) {
	f := p.D.Sandbox()
	w := &u.Settings.Win.Sp
	sb := f.Sb
	open := w.Click("btn:frozen-open-editor")
	if open.Clicked(gtx) {
		u.OpenInBento(teamFilePath(p.Sp), 0)
		return
	}
	show := w.Click("btn:frozen-show-change")
	if show.Clicked(gtx) {
		u.showSpaceFileChange(p.Sp)
		return
	}
	uncommitted := !p.D.IsDraft() && u.teamUncommitted(p.Sp)
	p.HeadingWith("image-frozen", "Frozen in space.yml", func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !uncommitted {
					return layout.Dimensions{}
				}
				return layout.Inset{Right: 14}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.moreLink(gtx, show, "btn:frozen-show-change", "Show the Change")
				})
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.moreLink(gtx, open, "btn:frozen-open-editor", "Open space.yml")
			}),
		)
	})
	if len(sb.Frozen) == 0 && (sb.FrozenPackages == nil || len(sb.FrozenPackages.Packages) == 0) {
		p.InGroup(inGroupRow(u.Area("frozen-none", u.NoteColour("Nothing yet: what you add with Add a tool is frozen here.", theme.TextDim))), "frozen.*")
		return
	}
	fr := u.frozenToolRows(gtx, p.Sp.ID, sb)
	w.tools.frozenOpen = open
	if w.tools.frozenTop[0] == nil {
		w.tools.frozenTop = [2]layout.Widget{frozenPad(u.frozenTitle), frozenPad(u.frozenHead)}
	}
	p.InGroup(w.tools.frozenTop[0], "frozen.*")
	p.InGroup(w.tools.frozenTop[1])
	for _, r := range fr.rows {
		p.InGroup(r.w)
	}
	for _, r := range u.frozenPackageRows(p.Sp.ID, sb.FrozenPackages) {
		p.InGroup(r.w)
	}
}

func frozenPad(w layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: lookRowPadX, Right: lookRowPadX}.Layout(gtx, w)
	}
}

func (u *SettingsView) frozenTitle(gtx layout.Context) layout.Dimensions {
	st := &u.Settings.Win.Sp.tools
	return layout.Inset{Top: 8, Bottom: 2}.Layout(gtx, u.Area("frozen-head-line", func(gtx layout.Context) layout.Dimensions {
		l := u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, st.frozen.head)
		l.MaxLines = 1
		return l.Layout(gtx)
	}))
}

func (u *SettingsView) frozenToolRows(gtx layout.Context, spaceID core.ID, sb core.Sandbox) *frozenRows {
	st := &u.Settings.Win.Sp.tools
	fr := &st.frozen
	added := len(st.added[spaceID])
	if fr.space != spaceID || fr.frozen != mapID(sb.Frozen) || fr.toolchains != mapID(sb.Toolchains) || fr.added != added || fr.rows == nil {
		*fr = frozenRows{space: spaceID, frozen: mapID(sb.Frozen), toolchains: mapID(sb.Toolchains), added: added, rows: []*frozenRow{}}
		things, files := frozenSummary(sb)
		fr.head = thingsWord(things) + " · " + filesWord(files) + " · every start checks each file against its hash"
		for _, name := range frozenNames(sb) {
			ft := sb.Frozen[name]
			var sr SourceRead
			if readsSource(ft) {
				sr = u.ToolsSrc.ToolSource(name, ft)
			}
			fr.rows = append(fr.rows, u.frozenToolRow(spaceID, sb, name, ft, sr))
			fr.reads = append(fr.reads, sr)
			fr.asking = append(fr.asking, readsSource(ft) && sr.Pending)
		}
	}
	waiting := false
	for i, r := range fr.rows {
		if !fr.asking[i] {
			continue
		}
		ft := sb.Frozen[r.id]
		sr := u.ToolsSrc.ToolSource(r.id, ft)
		if !sameRead(sr, fr.reads[i]) {
			fr.rows[i], fr.reads[i] = u.frozenToolRow(spaceID, sb, r.id, ft, sr), sr
		}
		fr.asking[i] = sr.Pending
		waiting = waiting || sr.Pending
	}
	if waiting {
		u.WakeAt(gtx.Now.Add(200 * time.Millisecond))
	}
	return fr
}

func (u *SettingsView) frozenToolRow(spaceID core.ID, sb core.Sandbox, name string, ft core.FrozenTool, sr SourceRead) *frozenRow {
	w := &u.Settings.Win.Sp
	shown := name
	if tools.IsGo(name) {
		shown = tools.GoCommand(name)
	}
	r := &frozenRow{id: name, name: shown, from: frozenFrom(name, ft), written: ft.For, version: ft.Version, badges: proofBadges(name, ft, sr)}
	if _, ok := sb.Toolchains[name]; !ok {
		r.from += " · not under tools:"
	}
	if ft.GoMod != nil {
		r.chips = append(r.chips, hashChip{platform: "module", sum: ft.GoMod.Sum, agrees: "Go's checksum database lists this hash"})
	}
	for _, pl := range tools.Platforms {
		if fl, ok := ft.Files[string(pl)]; ok {
			r.chips = append(r.chips, hashChip{platform: string(pl), sum: fl.Checksum, agrees: agreeWords(sr, pl)})
		}
	}
	r.new = slices.ContainsFunc(w.tools.added[spaceID], func(s string) bool { return strings.HasPrefix(s, toolTitle(name)+" ") })
	r.open = func() { u.openPanel(&toolsPanel{kind: panelSource, space: spaceID, name: name, ft: ft}) }
	r.make(u, w.Click("btn:frozen-source:"+name))
	return r
}

func (u *SettingsView) frozenPackageRows(spaceID core.ID, fp *core.FrozenPackages) []*frozenRow {
	st := &u.Settings.Win.Sp.tools
	if fp == nil {
		return nil
	}
	if st.pkgRowsOf == fp {
		return st.pkgRows
	}
	w := &u.Settings.Win.Sp
	st.pkgRowsOf, st.pkgRows = fp, nil
	for _, name := range slices.Sorted(maps.Keys(fp.Packages)) {
		pk := fp.Packages[name]
		r := &frozenRow{id: "pkg:" + name, name: name, from: "Debian 13 · " + snapshotDay(fp.Snapshot), version: pk.Version, badges: []badge{{text: "Debian signature", good: true}}}
		for _, arch := range slices.Sorted(maps.Keys(pk.SHA256)) {
			r.chips = append(r.chips, hashChip{platform: arch, sum: pk.SHA256[arch], agrees: "Debian's signed index lists this hash"})
		}
		r.open = func() {
			u.openPanel(&toolsPanel{kind: panelPackage, space: spaceID, name: name, snapshot: fp.Snapshot, pkg: fp.Packages[name]})
		}
		r.make(u, w.Click("btn:frozen-source:pkg:"+name))
		st.pkgRows = append(st.pkgRows, r)
	}
	return st.pkgRows
}

func frozenNames(sb core.Sandbox) []string {
	return toolchainNames(func() map[string]string {
		m := map[string]string{}
		for n := range sb.Frozen {
			m[n] = ""
		}
		return m
	}())
}

func frozenFrom(name string, ft core.FrozenTool) string {
	switch {
	case ft.GoMod != nil:
		return "Go modules · " + ft.GoMod.Module
	case ft.Own != nil && strings.HasPrefix(ft.Own.Source, "github:"):
		repo := strings.TrimPrefix(ft.Own.Source, "github:")
		owner, _, _ := strings.Cut(repo, "/")
		return "GitHub release · " + owner
	case ft.Own != nil:
		return "a file's address · " + hostOfURL(firstURL(ft))
	}
	if _, ok := tools.Find(name); ok {
		return "bento's pick"
	}
	_, rest, _ := strings.Cut(ft.Backend, ":")
	owner, _, _ := strings.Cut(rest, "/")
	if owner == "" {
		return "mise registry"
	}
	return "mise registry · " + owner
}

func agreeWords(sr SourceRead, p tools.Platform) string {
	s, ok := sr.Sources[p]
	if !ok || sr.Pending {
		return ""
	}
	var parts []string
	for _, a := range s.Hash.Agrees {
		mark := "✓"
		if !a.Matches {
			mark = "✗"
		}
		parts = append(parts, a.Who+" "+mark)
	}
	return strings.Join(parts, " · ")
}

func proofBadges(name string, ft core.FrozenTool, sr SourceRead) []badge {
	var out []badge
	seen := map[string]bool{}
	add := func(b badge) {
		if !seen[b.text] {
			seen[b.text] = true
			out = append(out, b)
		}
	}
	if !sr.Pending && sr.Err == "" {
		for _, p := range tools.Platforms {
			s, ok := sr.Sources[p]
			if !ok {
				continue
			}
			for _, pr := range s.Proofs {
				if b := proofBadge(pr, s); b.text != "" {
					add(b)
				}
			}
			break
		}
		if sr.Recipe != nil && sr.Recipe.Level.OnePress() {
			add(badge{text: recipeWord(sr.Recipe.Level), good: true})
		}
		if len(out) > 0 {
			return out
		}
	}
	switch {
	case ft.GoMod != nil:
		add(badge{text: "Go's checksum database", good: true})
	case ft.Own != nil:
		add(badge{text: "your hash only"})
	case strings.HasPrefix(ft.Backend, "aqua:"):
		add(badge{text: "aqua's recipe", good: true})
	default:
		if t, ok := tools.Find(name); ok && t.Checked != "" {
			add(badge{text: "its installer's checksums", good: true})
		} else {
			add(badge{text: "author's checksums", good: true})
		}
	}
	return out
}

type badge struct {
	text    string
	good    bool
	why     string
	id, tip string
	face    layout.Widget
}

func (b *badge) view(u *SettingsView, gtx layout.Context) layout.Dimensions {
	ink := theme.TextDim
	if !b.good {
		ink = uiview.SbAmber()
	}
	return u.toolBadge(gtx, b.id, b.text, ink)
}

const signedUnchecked = "signed build (not checked by bento)"

func proofBadge(pr provenance.Proof, s provenance.Source) badge {
	switch pr.Kind {
	case provenance.ProofNPMProvenance, provenance.ProofGitHubAttestation:
		if pr.Verified {
			return badge{text: "signed build (SLSA)", good: true, why: provenance.Says(pr.Kind, true) + ": its signature, the workflow that built it and the transparency log's entry"}
		}
		why := provenance.Says(pr.Kind, false) + " (not checked by bento)"
		if s.Build != nil {
			why = s.Build.SaysWhy()
			if s.Build.NotChecked == "" {
				why += " (not checked by bento)"
			}
		}
		return badge{text: signedUnchecked, why: why + ": the build's signature is its source's word, not bento's check"}
	case provenance.ProofGitHubRelease:
		return badge{text: "immutable release", good: true}
	case provenance.ProofChecksumFile:
		return badge{text: "author's checksums", good: true}
	case provenance.ProofGitHubDigest:
		return badge{text: "GitHub digest", good: true}
	case provenance.ProofDebianIndex:
		return badge{text: "Debian signature", good: true}
	case provenance.ProofNone:
		return badge{text: "your hash only"}
	}
	return badge{}
}

func recipeWord(l catalog.Proof) string {
	if l == catalog.ProofSignature {
		return "author's signature"
	}
	return "author's checksums"
}

type frozenRow struct {
	id, name, from                                       string
	written, version                                     string
	chips                                                []hashChip
	badges                                               []badge
	source                                               *widget.Clickable
	new                                                  bool
	open                                                 func()
	rowID, versionID, versionTip, newID, sourceID, arrow string
	cells                                                [5]layout.Widget
	body, w, versionText, versionLabelW, versionWholeW   layout.Widget
	versionW                                             int
	versionAt                                            float32
}

type hashChip struct {
	platform, sum, agrees       string
	short, id, copyID, tipID    string
	copy                        *widget.Clickable
	row                         *frozenRow
	face, faceIn, tipBody, draw layout.Widget
}

func (r *frozenRow) make(u *SettingsView, source *widget.Clickable) {
	w := &u.Settings.Win.Sp
	r.source = source
	r.rowID, r.versionID, r.versionTip, r.newID, r.sourceID = "frozen-row:"+r.id, "frozen-version:"+r.id, "tooltip:frozen-version:"+r.id, "frozen-new:"+r.id, "btn:frozen-source:"+r.id
	if r.written != "" && r.written != r.version {
		r.arrow = r.written + " → "
	}
	for i := range r.badges {
		b := &r.badges[i]
		b.id = "frozen-badge:" + r.id + ":" + b.text
		b.tip = "tooltip:frozen-badge:" + r.id + ":" + b.text
		b.face = func(gtx layout.Context) layout.Dimensions { return b.view(u, gtx) }
	}
	for i := range r.chips {
		c := &r.chips[i]
		c.row, c.short = r, chipHash(c.sum)
		c.id = "frozen-chip:" + r.id + ":" + c.platform
		c.copyID = "btn:frozen-copy:" + r.id + ":" + c.platform
		c.tipID = "tooltip:" + c.id
		c.copy = w.Click(c.copyID)
		c.face = func(gtx layout.Context) layout.Dimensions { return c.faceView(u, gtx) }
		c.faceIn = func(gtx layout.Context) layout.Dimensions { return c.faceBody(u, gtx) }
		c.tipBody = func(gtx layout.Context) layout.Dimensions { return c.tipView(u, gtx) }
		c.draw = func(gtx layout.Context) layout.Dimensions { return c.view(u, gtx) }
	}
	r.cells = [5]layout.Widget{
		func(gtx layout.Context) layout.Dimensions { return r.nameCell(u, gtx) },
		func(gtx layout.Context) layout.Dimensions { return r.versionCell(u, gtx) },
		r.chipsCell,
		func(gtx layout.Context) layout.Dimensions { return r.badgesCell(u, gtx) },
		func(gtx layout.Context) layout.Dimensions { return r.sourceCell(u, gtx) },
	}
	r.body = r.bodyView
	r.w = func(gtx layout.Context) layout.Dimensions { return r.view(u, gtx) }
	r.versionText = func(gtx layout.Context) layout.Dimensions { return r.versionTextView(u, gtx) }
	r.versionLabelW = func(gtx layout.Context) layout.Dimensions { return r.versionLabel(u, gtx) }
	r.versionWholeW = func(gtx layout.Context) layout.Dimensions { return r.versionWhole(u, gtx) }
}

func (r *frozenRow) view(u *SettingsView, gtx layout.Context) layout.Dimensions {
	if r.source.Clicked(gtx) && r.open != nil {
		r.open()
	}
	return kit.AreaWith(gtx, u.Tag(r.rowID), r.rowID, r.body)
}

func (r *frozenRow) bodyView(gtx layout.Context) layout.Dimensions {
	pad, side := gtx.Dp(8), gtx.Dp(lookRowPadX)
	in := gtx
	in.Constraints.Max.X = max(gtx.Constraints.Max.X-2*side, 0)
	in.Constraints.Min.X = min(in.Constraints.Min.X, in.Constraints.Max.X)
	trans := op.Offset(image.Pt(side, pad)).Push(gtx.Ops)
	dims := frozenCells(in, &r.cells)
	trans.Pop()
	return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, dims.Size.Y+2*pad)}
}

func (r *frozenRow) nameCell(u *SettingsView, gtx layout.Context) layout.Dimensions {
	gtx.Constraints.Min.Y = 0
	a := u.Label(theme.FontUIMedium, theme.TextSize, theme.Text, r.name).Layout(gtx)
	trans := op.Offset(image.Pt(0, a.Size.Y)).Push(gtx.Ops)
	l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, r.from)
	l.MaxLines = 2
	b := l.Layout(gtx)
	trans.Pop()
	return layout.Dimensions{Size: image.Pt(max(a.Size.X, b.Size.X), a.Size.Y+b.Size.Y)}
}

func (r *frozenRow) versionCell(u *SettingsView, gtx layout.Context) layout.Dimensions {
	gtx.Constraints.Min = image.Point{}
	x := 0
	var h int
	if r.arrow != "" {
		d := u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, r.arrow).Layout(gtx)
		x, h = d.Size.X, d.Size.Y
	}
	room := gtx.Constraints.Max.X - x
	if r.new {
		room -= gtx.Dp(44)
	}
	if r.versionAt != gtx.Metric.PxPerDp {
		r.versionW, r.versionAt = u.TextWidth(gtx, theme.FontUIMedium, theme.TextSizeNote, r.version), gtx.Metric.PxPerDp
	}
	trans := op.Offset(image.Pt(x, 0)).Push(gtx.Ops)
	vg := gtx
	vg.Constraints.Max.X = max(room, 0)
	var d layout.Dimensions
	if r.versionW > room {
		t := u.Tip(r.versionTip)
		d = u.HoverArea(vg, t, r.versionLabelW)
		if t.Showing(gtx.Now) {
			u.TooltipBox(vg, r.versionTip, d.Size, kit.TipBelow, 340, r.versionWholeW)
		}
	} else {
		d = r.versionLabelW(vg)
	}
	trans.Pop()
	x += d.Size.X
	h = max(h, d.Size.Y)
	if r.new {
		trans := op.Offset(image.Pt(x+gtx.Dp(4), 0)).Push(gtx.Ops)
		b := u.toolBadge(gtx, r.newID, "new", uiview.SbGreen())
		trans.Pop()
		x += gtx.Dp(4) + b.Size.X
		h = max(h, b.Size.Y)
	}
	return layout.Dimensions{Size: image.Pt(x, h)}
}

func (r *frozenRow) versionLabel(u *SettingsView, gtx layout.Context) layout.Dimensions {
	return kit.AreaWith(gtx, u.Tag(r.versionID), r.versionID, r.versionText)
}

func (r *frozenRow) versionTextView(u *SettingsView, gtx layout.Context) layout.Dimensions {
	l := u.Label(theme.FontUIMedium, theme.TextSizeNote, theme.Text, r.version)
	l.Truncator = "…"
	return l.Layout(gtx)
}

func (r *frozenRow) versionWhole(u *SettingsView, gtx layout.Context) layout.Dimensions {
	l := u.Label(theme.FontMono, theme.TextSizeSmall, theme.Text, r.version)
	l.MaxLines = 0
	return l.Layout(gtx)
}

func (r *frozenRow) chipsCell(gtx layout.Context) layout.Dimensions {
	gtx.Constraints.Min = image.Point{}
	y, wd := 0, 0
	for i := range r.chips {
		if i > 0 {
			y += gtx.Dp(4)
		}
		trans := op.Offset(image.Pt(0, y)).Push(gtx.Ops)
		d := r.chips[i].draw(gtx)
		trans.Pop()
		y += d.Size.Y
		wd = max(wd, d.Size.X)
	}
	return layout.Dimensions{Size: image.Pt(wd, y)}
}

func (r *frozenRow) badgesCell(u *SettingsView, gtx layout.Context) layout.Dimensions {
	gtx.Constraints.Min = image.Point{}
	y, wd := 0, 0
	for i := range r.badges {
		b := &r.badges[i]
		if i > 0 {
			y += gtx.Dp(4)
		}
		trans := op.Offset(image.Pt(0, y)).Push(gtx.Ops)
		var d layout.Dimensions
		if b.why == "" {
			d = b.face(gtx)
		} else {
			t := u.Tip(b.tip)
			d = u.HoverArea(gtx, t, b.face)
			if t.Showing(gtx.Now) {
				l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.Text, b.why)
				l.MaxLines = 0
				u.TooltipBox(gtx, b.tip, d.Size, kit.TipBelowEnd, 360, l.Layout)
			}
		}
		trans.Pop()
		y += d.Size.Y
		wd = max(wd, d.Size.X)
	}
	return layout.Dimensions{Size: image.Pt(wd, y)}
}

func (r *frozenRow) sourceCell(u *SettingsView, gtx layout.Context) layout.Dimensions {
	return u.QuietLink(gtx, r.source, r.sourceID, "Source ›")
}

var frozenCols = [...]float32{0.20, 0.19, 0.24, 0.29, 0.08}

func frozenCells(gtx layout.Context, cells *[5]layout.Widget) layout.Dimensions {
	total := gtx.Constraints.Max.X
	x, h := 0, 0
	pad := gtx.Dp(8)
	for i, c := range cells {
		wd := int(float32(total) * frozenCols[i])
		cg := gtx
		cg.Constraints.Min.X, cg.Constraints.Max.X = 0, max(wd-pad, 0)
		trans := op.Offset(image.Pt(x, 0)).Push(gtx.Ops)
		d := c(cg)
		trans.Pop()
		h = max(h, d.Size.Y)
		x += wd
	}
	return layout.Dimensions{Size: image.Pt(total, h)}
}

func (u *SettingsView) frozenHead(gtx layout.Context) layout.Dimensions {
	head := func(s string) layout.Widget {
		return u.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, s).Layout
	}
	return layout.Inset{Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return frozenCells(gtx, &[5]layout.Widget{head("Name"), head("Version"), head("Files · sha256"), head("Checked by"), head("")})
	})
}

func (u *SettingsView) toolBadge(gtx layout.Context, id, text string, ink kit.Colour) layout.Dimensions {
	m := op.Record(gtx.Ops)
	l := u.Label(theme.FontUIMedium, theme.TextSizeSmall, ink, text)
	in := gtx
	pl, pt := gtx.Dp(7), gtx.Dp(1)
	in.Constraints.Min = image.Point{}
	in.Constraints.Max.X = max(gtx.Constraints.Max.X-2*pl, 0)
	trans := op.Offset(image.Pt(pl, pt)).Push(gtx.Ops)
	d := l.Layout(in)
	trans.Pop()
	call := m.Stop()
	size := image.Pt(d.Size.X+2*pl, d.Size.Y+2*pt)
	m2 := gtx.Dp(2)
	defer clip.Rect{Min: image.Pt(-m2, -m2), Max: size.Add(image.Pt(m2, m2))}.Push(gtx.Ops).Pop()
	semantic.LabelOp(id).Add(gtx.Ops)
	kit.TagFace(gtx, size, ink)
	call.Add(gtx.Ops)
	return layout.Dimensions{Size: size, Baseline: d.Baseline + pt}
}

func (c *hashChip) view(u *SettingsView, gtx layout.Context) layout.Dimensions {
	t := u.Tip(c.id)
	if c.copy.Clicked(gtx) {
		uiview.CopyText(gtx, fullHash(c.sum))
		u.Settings.Win.nextWhat = c.platform + "'s sha256 of " + c.row.id + " copied"
	}
	dims := u.HoverArea(gtx, t, c.face)
	if t.Showing(gtx.Now) {
		u.StickyTooltipBox(gtx, t, c.tipID, dims.Size, kit.TipBelow, 420, c.tipBody)
	}
	return dims
}

func (c *hashChip) faceView(u *SettingsView, gtx layout.Context) layout.Dimensions {
	return kit.AreaWith(gtx, u.Tag(c.id), c.id, c.faceIn)
}

func (c *hashChip) faceBody(u *SettingsView, gtx layout.Context) layout.Dimensions {
	{
		m := op.Record(gtx.Ops)
		in := gtx
		in.Constraints.Min = image.Point{}
		pl, pt := gtx.Dp(6), gtx.Dp(2)
		x := pl
		var h, base int
		for i, part := range [3]struct {
			text string
			mono bool
			ink  kit.Colour
		}{{c.platform, true, theme.TextDim}, {c.short, true, theme.Text}, {"✓", false, uiview.SbGreen()}} {
			face := theme.FontMono
			if !part.mono {
				face = theme.FontUI
			}
			switch i {
			case 1:
				x += gtx.Dp(6)
			case 2:
				x += gtx.Dp(4)
			}
			trans := op.Offset(image.Pt(x, pt)).Push(gtx.Ops)
			d := u.Label(face, theme.TextSizeSmall, part.ink, part.text).Layout(in)
			trans.Pop()
			x += d.Size.X
			h, base = max(h, d.Size.Y), max(base, d.Baseline)
		}
		call := m.Stop()
		size := image.Pt(x+pl, h+2*pt)
		kit.TagFace(gtx, size, theme.TextDim)
		call.Add(gtx.Ops)
		return layout.Dimensions{Size: size, Baseline: base + pt}
	}
}

func (c *hashChip) tipView(u *SettingsView, gtx layout.Context) layout.Dimensions {
	agrees := c.agrees
	if agrees == "" {
		agrees = "Frozen in space.yml: every start checks the file against it"
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontMono, theme.TextSizeSmall, theme.Text, c.platform+" "+fullHash(c.sum))
			l.MaxLines = 0
			return l.Layout(gtx)
		}),
		kit.Vspace(4),
		layout.Rigid(u.NoteColour(agrees, theme.TextDim)),
		kit.Vspace(6),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.Link(gtx, c.copy, c.copyID, "Copy")
		}),
	)
}
