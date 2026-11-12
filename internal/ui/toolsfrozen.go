package ui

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
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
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

func (u *UI) frozenSection(gtx layout.Context, p *spacePage) {
	f := &p.d.sandbox
	w := &u.settings.win.sp
	sb := f.sb
	open := w.click("btn:frozen-open-editor")
	if open.Clicked(gtx) {
		u.openInBento(teamFilePath(p.sp), 0)
		return
	}
	show := w.click("btn:frozen-show-change")
	if show.Clicked(gtx) {
		u.showSpaceFileChange(p.sp)
		return
	}
	if len(sb.Frozen) == 0 && (sb.FrozenPackages == nil || len(sb.FrozenPackages.Packages) == 0) {
		p.heading("image-frozen", "Frozen in space.yml", "nothing yet: what you add from the search is frozen here")
		return
	}
	if !p.d.isDraft() && u.teamUncommitted(p.sp) {
		what := w.tools.added[p.sp.ID]
		text := "Not in a commit yet: " + spacefile.SharedName + " changed · it goes with your next commit"
		if len(what) > 0 {
			text = "Not in a commit yet: " + strings.Join(what, ", ") + " · it goes with your next commit"
		}
		p.add(14, u.toolsBar("frozen-bar", text, sbAmber(), func(gtx layout.Context) layout.Dimensions {
			return u.link(gtx, show, "btn:frozen-show-change", "Show the Change")
		}))
	}
	fr := u.frozenToolRows(gtx, p.sp.ID, sb)
	w.tools.frozenOpen = open
	p.add(22, u.frozenTitle, "frozen.*")
	p.add(8, u.frozenHead)
	for _, r := range fr.rows {
		p.add(0, r.w)
	}
	for _, r := range u.frozenPackageRows(p.sp.ID, sb.FrozenPackages) {
		p.add(0, r.w)
	}
}

func (u *UI) frozenTitle(gtx layout.Context) layout.Dimensions {
	st := &u.settings.win.sp.tools
	return areaWith(gtx, u.tag("space-section:image-frozen"), "space-section:image-frozen", func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
			layout.Rigid(u.label(theme.FontUIBold, theme.TextSize, theme.Text, "Frozen in space.yml").Layout),
			hspace(10),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				l := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, st.frozen.head)
				l.MaxLines = 1
				return l.Layout(gtx)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.quietLink(gtx, st.frozenOpen, "btn:frozen-open-editor", "Open space.yml in the Editor")
			}),
		)
	})
}

func (u *UI) frozenToolRows(gtx layout.Context, spaceID core.ID, sb core.Sandbox) *frozenRows {
	st := &u.settings.win.sp.tools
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
				sr = u.toolsSrc.ToolSource(name, ft)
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
		ft := sb.Frozen[r.name]
		sr := u.toolsSrc.ToolSource(r.name, ft)
		if !sameRead(sr, fr.reads[i]) {
			fr.rows[i], fr.reads[i] = u.frozenToolRow(spaceID, sb, r.name, ft, sr), sr
		}
		fr.asking[i] = sr.Pending
		waiting = waiting || sr.Pending
	}
	if waiting {
		u.wakeAt(gtx.Now.Add(200 * time.Millisecond))
	}
	return fr
}

func (u *UI) frozenToolRow(spaceID core.ID, sb core.Sandbox, name string, ft core.FrozenTool, sr SourceRead) *frozenRow {
	w := &u.settings.win.sp
	r := &frozenRow{u: u, id: name, name: name, from: frozenFrom(name, ft), written: ft.For, version: ft.Version, badges: proofBadges(name, ft, sr)}
	if _, ok := sb.Toolchains[name]; !ok {
		r.from += " · not under tools:"
	}
	for _, pl := range tools.Platforms {
		if fl, ok := ft.Files[string(pl)]; ok {
			r.chips = append(r.chips, hashChip{platform: string(pl), sum: fl.Checksum, agrees: agreeWords(sr, pl)})
		}
	}
	r.new = slices.ContainsFunc(w.tools.added[spaceID], func(s string) bool { return strings.HasPrefix(s, toolTitle(name)+" ") })
	r.open = func() { u.openPanel(&toolsPanel{kind: panelSource, space: spaceID, name: name, ft: ft}) }
	r.make(w.click("btn:frozen-source:" + name))
	return r
}

func (u *UI) frozenPackageRows(spaceID core.ID, fp *core.FrozenPackages) []*frozenRow {
	st := &u.settings.win.sp.tools
	if fp == nil {
		return nil
	}
	if st.pkgRowsOf == fp {
		return st.pkgRows
	}
	w := &u.settings.win.sp
	st.pkgRowsOf, st.pkgRows = fp, nil
	for _, name := range slices.Sorted(maps.Keys(fp.Packages)) {
		pk := fp.Packages[name]
		r := &frozenRow{u: u, id: "pkg:" + name, name: name, from: "Debian 13 · " + snapshotDay(fp.Snapshot), version: pk.Version, badges: []badge{{text: "Debian signature", good: true}}}
		for _, arch := range slices.Sorted(maps.Keys(pk.SHA256)) {
			r.chips = append(r.chips, hashChip{platform: arch, sum: pk.SHA256[arch], agrees: "Debian's signed index lists this hash"})
		}
		r.open = func() {
			u.openPanel(&toolsPanel{kind: panelPackage, space: spaceID, name: name, snapshot: fp.Snapshot, pkg: fp.Packages[name]})
		}
		r.make(w.click("btn:frozen-source:pkg:" + name))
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
	u       *UI
	face    layout.Widget
}

func (b *badge) view(gtx layout.Context) layout.Dimensions {
	ink := sbGreen()
	if !b.good {
		ink = sbAmber()
	}
	return b.u.toolBadge(gtx, b.id, b.text, ink)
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
	u                                                    *UI
	id, name, from                                       string
	written, version                                     string
	chips                                                []hashChip
	badges                                               []badge
	source                                               *widget.Clickable
	new                                                  bool
	open                                                 func()
	rowID, versionID, versionTip, newID, sourceID, arrow string
	cells                                                [5]layout.Widget
	body, w, versionText, versionLabelW                  layout.Widget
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

func (r *frozenRow) make(source *widget.Clickable) {
	w := &r.u.settings.win.sp
	r.source = source
	r.rowID, r.versionID, r.versionTip, r.newID, r.sourceID = "frozen-row:"+r.id, "frozen-version:"+r.id, "tooltip:frozen-version:"+r.id, "frozen-new:"+r.id, "btn:frozen-source:"+r.id
	if r.written != "" && r.written != r.version {
		r.arrow = r.written + " → "
	}
	for i := range r.badges {
		b := &r.badges[i]
		b.id = "frozen-badge:" + r.id + ":" + b.text
		b.tip = "tooltip:frozen-badge:" + r.id + ":" + b.text
		b.u = r.u
		b.face = b.view
	}
	for i := range r.chips {
		c := &r.chips[i]
		c.row, c.short = r, chipHash(c.sum)
		c.id = "frozen-chip:" + r.id + ":" + c.platform
		c.copyID = "btn:frozen-copy:" + r.id + ":" + c.platform
		c.tipID = "tooltip:" + c.id
		c.copy = w.click(c.copyID)
		c.face, c.faceIn, c.tipBody, c.draw = c.faceView, c.faceBody, c.tipView, c.view
	}
	r.cells = [5]layout.Widget{r.nameCell, r.versionCell, r.chipsCell, r.badgesCell, r.sourceCell}
	r.body, r.w, r.versionText, r.versionLabelW = r.bodyView, r.view, r.versionTextView, r.versionLabel
}

func (r *frozenRow) view(gtx layout.Context) layout.Dimensions {
	if r.source.Clicked(gtx) && r.open != nil {
		r.open()
	}
	return areaWith(gtx, r.u.tag(r.rowID), r.rowID, r.body)
}

func (r *frozenRow) bodyView(gtx layout.Context) layout.Dimensions {
	pad := gtx.Dp(8)
	trans := op.Offset(image.Pt(0, pad)).Push(gtx.Ops)
	dims := frozenCells(gtx, &r.cells)
	trans.Pop()
	h := dims.Size.Y + 2*pad
	trans = op.Offset(image.Pt(0, h)).Push(gtx.Ops)
	line := hline(theme.Border)(gtx)
	trans.Pop()
	return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, h+line.Size.Y)}
}

func (r *frozenRow) nameCell(gtx layout.Context) layout.Dimensions {
	u := r.u
	gtx.Constraints.Min.Y = 0
	a := u.label(theme.FontUIMedium, theme.TextSize, theme.Text, r.name).Layout(gtx)
	trans := op.Offset(image.Pt(0, a.Size.Y)).Push(gtx.Ops)
	l := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, r.from)
	l.MaxLines = 2
	b := l.Layout(gtx)
	trans.Pop()
	return layout.Dimensions{Size: image.Pt(max(a.Size.X, b.Size.X), a.Size.Y+b.Size.Y)}
}

func (r *frozenRow) versionCell(gtx layout.Context) layout.Dimensions {
	u := r.u
	gtx.Constraints.Min = image.Point{}
	x := 0
	var h int
	if r.arrow != "" {
		d := u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, r.arrow).Layout(gtx)
		x, h = d.Size.X, d.Size.Y
	}
	room := gtx.Constraints.Max.X - x
	if r.new {
		room -= gtx.Dp(44)
	}
	if r.versionAt != gtx.Metric.PxPerDp {
		r.versionW, r.versionAt = u.textWidth(gtx, theme.FontUIMedium, theme.TextSizeNote, r.version), gtx.Metric.PxPerDp
	}
	trans := op.Offset(image.Pt(x, 0)).Push(gtx.Ops)
	vg := gtx
	vg.Constraints.Max.X = max(room, 0)
	var d layout.Dimensions
	if r.versionW > room {
		t := u.tip(r.versionTip)
		d = u.hoverArea(vg, t, r.versionLabelW)
		if t.showing(gtx.Now) {
			u.tooltipBox(vg, r.versionTip, d.Size, tipBelow, 340, r.versionWhole)
		}
	} else {
		d = r.versionLabelW(vg)
	}
	trans.Pop()
	x += d.Size.X
	h = max(h, d.Size.Y)
	if r.new {
		trans := op.Offset(image.Pt(x+gtx.Dp(4), 0)).Push(gtx.Ops)
		b := u.toolBadge(gtx, r.newID, "new", sbGreen())
		trans.Pop()
		x += gtx.Dp(4) + b.Size.X
		h = max(h, b.Size.Y)
	}
	return layout.Dimensions{Size: image.Pt(x, h)}
}

func (r *frozenRow) versionLabel(gtx layout.Context) layout.Dimensions {
	return areaWith(gtx, r.u.tag(r.versionID), r.versionID, r.versionText)
}

func (r *frozenRow) versionTextView(gtx layout.Context) layout.Dimensions {
	l := r.u.label(theme.FontUIMedium, theme.TextSizeNote, theme.Text, r.version)
	l.Truncator = "…"
	return l.Layout(gtx)
}

func (r *frozenRow) versionWhole(gtx layout.Context) layout.Dimensions {
	l := r.u.label(theme.FontMono, theme.TextSizeSmall, theme.Text, r.version)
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

func (r *frozenRow) badgesCell(gtx layout.Context) layout.Dimensions {
	u := r.u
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
			t := u.tip(b.tip)
			d = u.hoverArea(gtx, t, b.face)
			if t.showing(gtx.Now) {
				l := u.label(theme.FontUI, theme.TextSizeSmall, theme.Text, b.why)
				l.MaxLines = 0
				u.tooltipBox(gtx, b.tip, d.Size, tipBelowEnd, 360, l.Layout)
			}
		}
		trans.Pop()
		y += d.Size.Y
		wd = max(wd, d.Size.X)
	}
	return layout.Dimensions{Size: image.Pt(wd, y)}
}

func (r *frozenRow) sourceCell(gtx layout.Context) layout.Dimensions {
	return r.u.quietLink(gtx, r.source, r.sourceID, "Source ›")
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

func (u *UI) frozenHead(gtx layout.Context) layout.Dimensions {
	head := func(s string) layout.Widget {
		return u.label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, s).Layout
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return frozenCells(gtx, &[5]layout.Widget{head("Name"), head("Version"), head("Files · sha256"), head("Checked by"), head("")})
			})
		}),
		layout.Rigid(hline(theme.Border)),
	)
}

func (u *UI) toolBadge(gtx layout.Context, id, text string, ink colour) layout.Dimensions {
	m := op.Record(gtx.Ops)
	l := u.label(theme.FontUIMedium, theme.TextSizeSmall, ink, text)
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
	u.strokeRoundRect(gtx, size, ink, gtx.Dp(9))
	call.Add(gtx.Ops)
	return layout.Dimensions{Size: size, Baseline: d.Baseline + pt}
}

func (c *hashChip) view(gtx layout.Context) layout.Dimensions {
	u := c.row.u
	t := u.tip(c.id)
	if c.copy.Clicked(gtx) {
		copyText(gtx, fullHash(c.sum))
		u.settings.win.nextWhat = c.platform + "'s sha256 of " + c.row.id + " copied"
	}
	dims := u.hoverArea(gtx, t, c.face)
	if t.showing(gtx.Now) {
		u.stickyTooltipBox(gtx, t, c.tipID, dims.Size, tipBelow, 420, c.tipBody)
	}
	return dims
}

func (c *hashChip) faceView(gtx layout.Context) layout.Dimensions {
	return areaWith(gtx, c.row.u.tag(c.id), c.id, c.faceIn)
}

func (c *hashChip) faceBody(gtx layout.Context) layout.Dimensions {
	u := c.row.u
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
			ink  colour
		}{{c.platform, true, theme.TextDim}, {c.short, true, theme.Text}, {"✓", false, sbGreen()}} {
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
			d := u.label(face, theme.TextSizeSmall, part.ink, part.text).Layout(in)
			trans.Pop()
			x += d.Size.X
			h, base = max(h, d.Size.Y), max(base, d.Baseline)
		}
		call := m.Stop()
		size := image.Pt(x+pl, h+2*pt)
		u.strokeRoundRect(gtx, size, theme.BorderLight, gtx.Dp(4))
		call.Add(gtx.Ops)
		return layout.Dimensions{Size: size, Baseline: base + pt}
	}
}

func (c *hashChip) tipView(gtx layout.Context) layout.Dimensions {
	u := c.row.u
	agrees := c.agrees
	if agrees == "" {
		agrees = "Frozen in space.yml: every start checks the file against it"
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			l := u.label(theme.FontMono, theme.TextSizeSmall, theme.Text, c.platform+" "+fullHash(c.sum))
			l.MaxLines = 0
			return l.Layout(gtx)
		}),
		vspace(4),
		layout.Rigid(u.noteColour(agrees, theme.TextDim)),
		vspace(6),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.link(gtx, c.copy, c.copyID, "Copy")
		}),
	)
}
