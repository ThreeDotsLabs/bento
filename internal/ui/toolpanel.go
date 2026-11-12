package ui

import (
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/catalog"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/provenance"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/tools"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type panelKind int

const (
	panelSource panelKind = iota
	panelPackage
	panelUpdate
	panelHeld
	panelOwn
	panelTeam
	panelAsk
)

type toolsPanel struct {
	kind     panelKind
	space    core.ID
	name     string
	ft       core.FrozenTool
	pkg      core.FrozenPackage
	snapshot string
	entry    tools.Entry
	held     tools.Held
	moved    tools.Moved
	ask      *toolAsk
	own      *ownSheet
	back     *toolsPanel
	read     *SourceRead
	list     widget.List
}

func (u *UI) openPanel(p *toolsPanel) {
	p.list.Axis = layout.Vertical
	u.settings.win.sp.tools.panel = p
}

func (u *UI) openSourcePanel(p *spacePage, name string, ft core.FrozenTool) {
	u.openPanel(&toolsPanel{kind: panelSource, space: p.sp.ID, name: name, ft: ft})
}

func (u *UI) openPackagePanel(p *spacePage, name, snapshot string, pk core.FrozenPackage) {
	u.openPanel(&toolsPanel{kind: panelPackage, space: p.sp.ID, name: name, snapshot: snapshot, pkg: pk})
}

func (u *UI) openUpdatePanel(p *spacePage, name string, e tools.Entry) {
	u.openPanel(&toolsPanel{kind: panelUpdate, space: p.sp.ID, name: name, ft: p.d.sandbox.sb.Frozen[name], entry: e})
}

func (u *UI) openHeldPanel(p *spacePage, h tools.Held) {
	var e tools.Entry
	if u.sandbox != nil {
		e = u.sandbox.SpaceTools(p.sp.ID).Lock[h.Tool]
	}
	u.openPanel(&toolsPanel{kind: panelHeld, space: p.sp.ID, name: h.Tool, ft: p.d.sandbox.sb.Frozen[h.Tool], entry: e, held: h})
}

func (u *UI) openMovedPanel(p *spacePage, m tools.Moved) {
	u.openPanel(&toolsPanel{kind: panelTeam, space: p.sp.ID, name: m.Tool, ft: p.d.sandbox.sb.Frozen[m.Tool], moved: m})
}

func (u *UI) closeToolsPanel() bool {
	st := &u.settings.win.sp.tools
	if st.panel == nil || u.dialog.kind != dialogSpaceSettings || u.dialog.spaceTab != spaceTabImage {
		return false
	}
	st.panel = st.panel.back
	return true
}

func (u *UI) toolsPanelView(gtx layout.Context, p *spacePage) layout.Dimensions {
	pn := u.settings.win.sp.tools.panel
	size := gtx.Constraints.Max
	paint.FillShape(gtx.Ops, theme.Overlay, clip.Rect{Max: size}.Op())
	u.area("tools-panel:scrim", func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{Size: size} })(gtx)
	return layout.N.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		w := min(gtx.Dp(760), size.X-gtx.Dp(24))
		gtx.Constraints.Min.X, gtx.Constraints.Max.X = w, w
		gtx.Constraints.Max.Y = size.Y - gtx.Dp(24)
		return layout.Inset{Top: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return u.surface(gtx, 6, func(gtx layout.Context) layout.Dimensions {
				switch pn.kind {
				case panelOwn:
					return u.ownSheetView(gtx, p, pn)
				case panelAsk:
					return u.toolAskPanel(gtx, p, pn)
				case panelUpdate, panelHeld, panelTeam:
					return u.comparePanel(gtx, p, pn)
				}
				return u.sourcePanel(gtx, p, pn)
			})
		})
	})
}

func (u *UI) panelFrame(gtx layout.Context, pn *toolsPanel, id, title string, body []layout.Widget, foot string, buttons ...layout.Widget) layout.Dimensions {
	return u.area("tools-panel:"+id, func(gtx layout.Context) layout.Dimensions {
		maxY := gtx.Constraints.Max.Y
		head := func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 16, Right: 16, Top: 12, Bottom: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
					layout.Flexed(1, u.area("tools-panel-title", u.label(theme.FontUIBold, theme.TextSizeTitle, theme.Text, title).Layout)),
					layout.Rigid(u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "Esc").Layout),
				)
			})
		}
		footW := func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 16, Right: 16, Top: 10, Bottom: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				var bs []layout.FlexChild
				for _, b := range buttons {
					bs = append(bs, hspace(8), layout.Rigid(b))
				}
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, append([]layout.FlexChild{
					layout.Flexed(1, u.area("tools-panel-foot", func(gtx layout.Context) layout.Dimensions {
						l := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, foot)
						l.MaxLines = 2
						return l.Layout(gtx)
					})),
				}, bs...)...)
			})
		}
		m := gtxRecord(gtx, footW)
		hm := gtxRecord(gtx, head)
		bodyMax := maxY - m.Size.Y - hm.Size.Y - 2
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(head),
			layout.Rigid(hline(theme.Border)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Max.Y = max(bodyMax, gtx.Dp(80))
				gtx.Constraints.Min.Y = 0
				return u.materialList(gtx, &pn.list, len(body), func(gtx layout.Context, i int) layout.Dimensions {
					return layout.Inset{Left: 16, Right: 16, Top: 6, Bottom: 4}.Layout(gtx, body[i])
				})
			}),
			layout.Rigid(hline(theme.Border)),
			layout.Rigid(footW),
		)
	})(gtx)
}

func gtxRecord(gtx layout.Context, w layout.Widget) layout.Dimensions {
	m := op.Record(gtx.Ops)
	dims := w(gtx)
	m.Stop()
	return dims
}

func (u *UI) panelRow(id, name string, lines ...layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return u.area("tools-row:"+id, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					w := gtx.Dp(130)
					gtx.Constraints.Min.X, gtx.Constraints.Max.X = w, w
					l := u.label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, name)
					l.MaxLines = 2
					return layout.Inset{Top: 1, Right: 10}.Layout(gtx, l.Layout)
				}),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					var ch []layout.FlexChild
					for i, l := range lines {
						if i > 0 {
							ch = append(ch, vspace(2))
						}
						ch = append(ch, layout.Rigid(l))
					}
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx, ch...)
				}),
			)
		})(gtx)
	}
}

func (u *UI) says(text string, ink colour) layout.Widget { return u.noteColour(text, ink) }

func (u *UI) monoLines(text string, ink colour) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		l := u.label(theme.FontMono, theme.TextSizeSmall, ink, text)
		l.MaxLines = 0
		return l.Layout(gtx)
	}
}

func sourceTitle(name, version string) string {
	if version == "" {
		return "Where " + name + " comes from"
	}
	return "Where " + name + " " + version + " comes from"
}

func (u *UI) sourcePanel(gtx layout.Context, p *spacePage, pn *toolsPanel) layout.Dimensions {
	w := &u.settings.win.sp
	var sr SourceRead
	version := pn.ft.Version
	switch {
	case pn.read != nil:
		sr = *pn.read
	case pn.kind == panelPackage:
		sr = u.toolsSrc.PackageSource(pn.name, pn.snapshot, pn.pkg)
		version = ""
	default:
		sr = u.toolsSrc.ToolSource(pn.name, pn.ft)
	}
	if sr.Pending {
		u.wakeAt(gtx.Now.Add(200 * time.Millisecond))
	}
	closeB, copyB, runB, pinB := w.click("btn:source-close"), w.click("btn:source-copy"), w.click("btn:source-run"), w.click("btn:source-pin")
	askB := w.click("btn:source-ask")
	first := firstSource(sr)
	agent := u.askAgentWord(p.sp)
	canAsk := first != nil && first.Build != nil && first.Build.Commit != "" && strings.HasPrefix(first.Build.Repository, "https://github.com/")
	if askB.Clicked(gtx) && canAsk {
		u.openToolAsk(p, pn, askReadLabel(agent, first.Build.Commit), readCommitTask(pn.name, version, *first.Build))
		return layout.Dimensions{}
	}
	if closeB.Clicked(gtx) {
		u.closeToolsPanel()
		return layout.Dimensions{}
	}
	if copyB.Clicked(gtx) {
		copyText(gtx, hashesText(pn, sr))
		u.settings.win.nextWhat = "The hashes of " + pn.name + " copied"
	}
	if runB.Clicked(gtx) && first != nil && first.Build != nil && first.Build.RunURL != "" {
		u.sink.Push(core.OpenURL{URL: first.Build.RunURL})
	}
	if pinB.Clicked(gtx) && first != nil && first.Pin != nil && pn.kind == panelSource {
		u.pinFrozenAddress(p, pn, *first.Pin)
	}
	var body []layout.Widget
	switch {
	case sr.Pending && first == nil:
		body = append(body, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(u.loader(theme.TextDim, loaderRegular)),
				hspace(8),
				layout.Rigid(u.area("source-reading", u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "Reading where it comes from: the release, its build, its download…").Layout)),
			)
		})
	case sr.Err != "" && first == nil:
		body = append(body, u.area("source-err", u.says("Couldn't read where it comes from: "+sr.Err, sbRed())))
	}
	if first != nil {
		body = append(body, u.sourceRows(pn, sr, *first, pinB)...)
	}
	if pn.kind == panelSource && pn.read == nil {
		body = append(body, u.panelRow("written", "Written to", u.says(writtenWords(pn), theme.Text)))
	}
	buttons := []layout.Widget{func(gtx layout.Context) layout.Dimensions {
		return u.button(gtx, copyB, "btn:source-copy", "Copy the Hashes", false)
	}}
	if first != nil && first.Build != nil && first.Build.RunURL != "" {
		buttons = append(buttons, func(gtx layout.Context) layout.Dimensions {
			return u.button(gtx, runB, "btn:source-run", "Open the Run ↗", false)
		})
	}
	if canAsk {
		buttons = append(buttons, func(gtx layout.Context) layout.Dimensions {
			return u.button(gtx, askB, "btn:source-ask", askReadLabel(agent, first.Build.Commit), false)
		})
	}
	buttons = append(buttons, func(gtx layout.Context) layout.Dimensions {
		return u.button(gtx, closeB, "btn:source-close", "Close", true)
	})
	return u.panelFrame(gtx, pn, "source", sourceTitle(pn.name, version), body, "Everything here is read again at each start; a file that changed stops the start.", buttons...)
}

func firstSource(sr SourceRead) *provenance.Source {
	for _, p := range tools.Platforms {
		if s, ok := sr.Sources[p]; ok {
			return &s
		}
	}
	for _, k := range slices.Sorted(maps.Keys(sr.Sources)) {
		s := sr.Sources[k]
		return &s
	}
	return nil
}

func hashesText(pn *toolsPanel, sr SourceRead) string {
	var lines []string
	if pn.kind == panelPackage {
		for _, a := range slices.Sorted(maps.Keys(pn.pkg.SHA256)) {
			lines = append(lines, a+" "+pn.pkg.SHA256[a])
		}
		return strings.Join(lines, "\n")
	}
	files := pn.ft.Files
	if pn.read != nil && pn.back != nil && pn.back.own != nil {
		files = pn.back.own.read.Frozen.Files
	}
	for _, p := range tools.Platforms {
		if f, ok := files[string(p)]; ok {
			lines = append(lines, string(p)+" "+fullHash(f.Checksum))
		}
	}
	return strings.Join(lines, "\n")
}

func writtenWords(pn *toolsPanel) string {
	n := len(pn.ft.Files)
	return spacefile.Project.Rel() + ": " + pn.name + ": " + pn.ft.For + ", resolved " + pn.ft.Version + ", with " + hashesWord(n)
}

func hashesWord(n int) string {
	switch n {
	case 1:
		return "its hash"
	case 2:
		return "both hashes"
	}
	return strconv.Itoa(n) + " hashes"
}

func (u *UI) sourceRows(pn *toolsPanel, sr SourceRead, s provenance.Source, pinB *widget.Clickable) []layout.Widget {
	var rows []layout.Widget
	warn := func(k provenance.WarningKind) string {
		for _, w := range s.Warnings {
			if w.Kind == k {
				return w.Words
			}
		}
		return ""
	}
	if s.Debian != nil {
		d := s.Debian
		rows = append(rows,
			u.panelRow("made", "Made by", u.says(d.Maintainer, theme.Text)),
			u.panelRow("version", "Version", u.says(d.Version+" · from "+d.Suite+suiteWords(d.Suite), theme.Text)),
		)
	} else if s.Owner != nil || s.Repo != nil {
		var lines []layout.Widget
		if o := s.Owner; o != nil {
			text := "github.com/" + o.Login
			ink := theme.Text
			if o.Verified {
				text += " · ✓ verified organization: " + o.Domain
			} else if o.Organization {
				text += " · an organization, not verified"
			} else {
				text += " · a person's account"
			}
			if !o.Since.IsZero() {
				text += " · since " + o.Since.Format("2006-01-02")
			}
			lines = append(lines, u.says(text, ink))
		}
		if r := s.Repo; r != nil {
			text := "repository " + r.FullName
			if r.License != "" {
				text += " · " + r.License
			}
			if !r.Since.IsZero() {
				text += " · since " + r.Since.Format("2006-01-02")
			}
			text += " · " + commaInt(r.Stars) + " stars"
			lines = append(lines, u.says(text, theme.TextDim))
		}
		rows = append(rows, u.panelRow("made", "Made by", lines...))
	}
	if s.Debian == nil {
		var lines []layout.Widget
		if b := s.Build; b != nil {
			text := "commit " + shortCommit(b.Commit)
			if b.CommitTitle != "" {
				text += " “" + b.CommitTitle + "”"
			}
			if b.CommitAuthor != "" {
				text += " · " + b.CommitAuthor
			}
			if !b.CommitDate.IsZero() {
				text += " · " + b.CommitDate.Format("2006-01-02")
			}
			if b.CommitSigned {
				text += " · signed"
			}
			lines = append(lines, u.says(text, theme.Text))
			how := "by " + b.Workflow
			if b.Ref != "" {
				how += " on " + strings.TrimPrefix(b.Ref, "refs/heads/")
			}
			if b.RunURL != "" {
				how += ", " + b.RunURL
			}
			if b.Verified {
				how += " · from the build's provenance, its signature checked by bento"
			} else {
				how += " · " + b.SaysWhy() + " from the build's provenance"
			}
			lines = append(lines, u.says(how, theme.TextDim))
			if t := warn(provenance.WarnTagElsewhere); t != "" {
				lines = append(lines, u.area("source-tag-warning", u.says(t, sbAmber())))
			}
		} else {
			text := warn(provenance.WarnNoProvenance)
			if text == "" {
				text = "not known: nothing says which commit or workflow built this file"
			}
			lines = append(lines, u.area("source-no-build", u.says(text, sbAmber())))
		}
		rows = append(rows, u.panelRow("built", "Built from", lines...))
	}
	if r := sr.Recipe; r != nil {
		rows = append(rows, u.panelRow("recipe", "Recipe", u.says("aqua-registry "+r.URL+": "+strings.Join(r.Checks, ", "), theme.Text)))
	}
	if rel := s.Release; rel != nil {
		text := rel.Published.Format("2006-01-02 15:04") + " by " + rel.Author
		lines := []layout.Widget{u.says(text, theme.Text)}
		if t := warn(provenance.WarnNotImmutable); t != "" {
			lines = append(lines, u.area("source-not-immutable", u.says(t, sbAmber())))
		} else if rel.Immutable {
			lines = append(lines, u.says("immutable: GitHub keeps the author from replacing its files", sbGreen()))
		}
		rows = append(rows, u.panelRow("released", "Released", lines...))
	}
	if d := s.Download; d != nil {
		lines := []layout.Widget{u.monoLines(trimScheme(d.URL), theme.Text)}
		if len(d.Hops) > 0 {
			lines = append(lines, u.says("→ redirected to "+hostOfURL(d.Final)+". bento follows redirects only to the host's own file storage; any other host stops the download.", theme.TextDim))
		}
		if s.Pin != nil {
			lines = append(lines, u.area("source-branch", u.says(s.Pin.Branch+" moves: tomorrow this address can serve another file.", sbAmber())),
				func(gtx layout.Context) layout.Dimensions {
					return u.link(gtx, pinB, "btn:source-pin", "Pin the Address to Commit "+shortCommit(s.Pin.Commit))
				})
		}
		size := ""
		if s.Debian != nil {
			size = " · " + commaInt(int(s.Debian.Size)) + " bytes"
			lines = append(lines, u.says(size[3:], theme.TextDim))
		}
		rows = append(rows, u.panelRow("download", "Downloaded from", lines...))
	}
	if fl := s.File; fl != nil {
		rows = append(rows, u.panelRow("file", "The file", u.says(fileWords(*fl), theme.Text)))
		if fl.Script != nil {
			rows = append(rows, u.panelRow("text", "Text", func(gtx layout.Context) layout.Dimensions {
				return u.codeBox(gtx, u.monoLines(strings.TrimRight(fl.Script.Text, "\n"), theme.Text))
			}))
		}
	}
	if t := warn(provenance.WarnScriptFetches); t != "" {
		rows = append(rows, u.panelRow("fetches", "Fetches when it runs", u.area("source-fetches", u.says(t, sbAmber()))))
	}
	rows = append(rows, u.panelRow("sha256", "sha256", u.hashRows(pn, sr)...))
	return rows
}

func (u *UI) hashRows(pn *toolsPanel, sr SourceRead) []layout.Widget {
	var lines []string
	if pn.kind == panelPackage {
		for _, a := range slices.Sorted(maps.Keys(pn.pkg.SHA256)) {
			lines = append(lines, padRight(a, 12)+pn.pkg.SHA256[a])
		}
	} else {
		files := pn.ft.Files
		if pn.read != nil && pn.back != nil && pn.back.own != nil {
			files = pn.back.own.read.Frozen.Files
		}
		for _, p := range tools.Platforms {
			if f, ok := files[string(p)]; ok {
				lines = append(lines, padRight(string(p), 12)+fullHash(f.Checksum))
			}
		}
	}
	out := []layout.Widget{u.area("source-hashes", u.monoLines(strings.Join(lines, "\n"), theme.Text))}
	var agrees []string
	if s := firstSource(sr); s != nil {
		for _, a := range s.Hash.Agrees {
			mark := "✓ "
			if !a.Matches {
				mark = "✗ "
			}
			agrees = append(agrees, mark+a.Who)
		}
	}
	if len(agrees) == 0 {
		agrees = append(agrees, "frozen by you: nothing else says what this file should be")
	}
	out = append(out, u.area("source-agrees", u.says(strings.Join(agrees, " · "), sbGreen())))
	return out
}

func padRight(s string, n int) string {
	for len(s) < n {
		s += " "
	}
	return s
}

func suiteWords(suite string) string {
	switch {
	case strings.HasSuffix(suite, "-security"):
		return ", Debian's security updates"
	case strings.HasSuffix(suite, "-updates"):
		return ", Debian's stable updates"
	}
	return ""
}

func fileWords(f provenance.File) string {
	var what string
	switch f.Type {
	case provenance.FileELF:
		what = "ELF, " + f.Arch
		if f.Linking != "" {
			what += ", " + f.Linking + "ally linked"
		}
	case provenance.FileMachO:
		what = "Mach-O, " + f.Arch
	case provenance.FileScript:
		what = "a script"
		if f.Script != nil && f.Script.Shebang != "" {
			what += ", " + f.Script.Shebang
		}
	case provenance.FileArchive:
		what = "an archive, " + f.Format
	default:
		what = "a file"
	}
	return what + " · " + commaInt(int(f.Size)) + " bytes"
}

func commaInt(n int) string {
	s := strconv.Itoa(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

func shortCommit(c string) string {
	if len(c) > 8 {
		return c[:8]
	}
	return c
}

func trimScheme(u string) string {
	return strings.TrimPrefix(strings.TrimPrefix(u, "https://"), "http://")
}

func (u *UI) pinFrozenAddress(p *spacePage, pn *toolsPanel, pin provenance.Pin) {
	f := &p.d.sandbox
	ft, ok := f.sb.Frozen[pn.name]
	if !ok {
		return
	}
	next := ft
	next.Files = map[string]core.FrozenFile{}
	for k, fl := range ft.Files {
		if strings.Contains(fl.URL, "/"+pin.Branch+"/") {
			fl.URL = strings.Replace(fl.URL, "/"+pin.Branch+"/", "/"+pin.Commit+"/", 1)
		}
		next.Files[k] = fl
	}
	f.sb.Frozen = withFrozen(f.sb.Frozen, pn.name, &next)
	pn.ft = next
	u.settings.win.nextWhat = pn.name + "'s address pinned to commit " + shortCommit(pin.Commit) + ", for " + whoOf(p.d.saveFor.project)
}

func (u *UI) comparePanel(gtx layout.Context, p *spacePage, pn *toolsPanel) layout.Dimensions {
	w := &u.settings.win.sp
	f := &p.d.sandbox
	oldFT, newFT := pn.entry.Frozen(), pn.ft
	from, to := pn.entry.Version, pn.ft.Version
	if pn.kind == panelTeam {
		oldFT, from = pn.moved.Was, pn.moved.Was.Version
	}
	var res ToolResolve
	if pn.kind == panelUpdate {
		from, to = pn.ft.Version, pn.entry.Newer
		oldFT = pn.ft
		res = u.toolsSrc.ResolveTool(pn.name, pn.ft.Backend, to)
		if _, pick := tools.Find(pn.name); pick {
			res = u.toolsSrc.ResolveTool(pn.name, "", to)
		}
		newFT = res.Frozen
	}
	var oldSR, newSR SourceRead
	if len(oldFT.Files) > 0 {
		oldSR = u.toolsSrc.ToolSource(pn.name, oldFT)
	}
	if len(newFT.Files) > 0 {
		newSR = u.toolsSrc.ToolSource(pn.name, newFT)
	}
	if res.Pending || oldSR.Pending || newSR.Pending {
		u.wakeAt(gtx.Now.Add(200 * time.Millisecond))
	}
	keep, take := w.click("btn:compare-keep"), w.click("btn:compare-take")
	if keep.Clicked(gtx) {
		if pn.kind == panelHeld || pn.kind == panelTeam {
			u.toolsSrc.KeepForMe(p.sp.ID, pn.name, oldFT)
			u.settings.win.nextWhat = toolTitle(pn.name) + " " + from + " kept for you in " + spacefile.LocalName + ": your agents keep it, the team's file says " + to
		}
		u.closeToolsPanel()
		return layout.Dimensions{}
	}
	if take.Clicked(gtx) {
		switch {
		case pn.kind == panelUpdate && len(newFT.Files) > 0:
			f.sb.Toolchains = withTool(f.sb.Toolchains, pn.name, to)
			nf := newFT
			nf.For = to
			f.sb.Frozen = withFrozen(f.sb.Frozen, pn.name, &nf)
			u.settings.win.nextWhat = toolTitle(pn.name) + " " + from + " → " + to + ", its new hashes in space.yml, for " + whoOf(p.d.saveFor.project)
			u.closeToolsPanel()
			return layout.Dimensions{}
		case pn.kind == panelTeam:
			u.toolsSrc.TeamMovedOK(p.sp.ID, pn.name)
			u.closeToolsPanel()
			return layout.Dimensions{}
		case pn.kind == panelHeld:
			if a, ok := u.toolsSrc.(interface{ AcceptHeld(core.ID, string) }); ok {
				a.AcceptHeld(p.sp.ID, pn.name)
			}
			u.settings.win.nextWhat = toolTitle(pn.name) + " " + to + " taken on this Mac: new agents get it"
			u.closeToolsPanel()
			return layout.Dimensions{}
		}
	}
	title := "Update " + pn.name + " " + from + " → " + to
	where := "bento's daily check found a newer release. Nothing changes until you press Update."
	foot := "Update writes " + to + " and its new hashes to space.yml"
	keepWord, takeWord := "Keep "+from, "Update to "+to
	if pn.kind == panelHeld {
		title = "Trust lowered: " + pn.name + " " + from + " → " + to
		where = "space.yml asks for " + to + ", and " + pn.held.Why + ". Your agents keep " + from + " until you take it."
		foot = "Keep for Me writes " + pn.name + " " + from + " to " + spacefile.LocalName + ", only yours; Take " + to + " gives new agents on this Mac the team's files"
		keepWord, takeWord = "Keep "+from+" for Me", "Take "+to
	}
	if pn.kind == panelTeam {
		title = "From the team: " + pn.name + " " + from + " → " + to
		by := ""
		if pn.moved.By != "" {
			by = " (" + pn.moved.By + ")"
		}
		where = "A commit of the team's" + by + " changed space.yml: new agents get " + to + ". The same releaser and host, so it went through by itself."
		foot = "Keep for Me writes " + pn.name + " " + from + " to " + spacefile.LocalName + ", only yours"
		keepWord, takeWord = "Keep "+from+" for Me", "OK"
	}
	oldS, newS := firstSource(oldSR), firstSource(newSR)
	cell := func(s *provenance.Source, ft core.FrozenTool, what string) string {
		if s == nil {
			if what == "checked" {
				return strings.Join(badgeTexts(proofBadges(pn.name, ft, SourceRead{Pending: true})), ", ")
			}
			return "…"
		}
		switch what {
		case "released":
			if s.Release != nil {
				return s.Release.Published.Format("2006-01-02 15:04") + " · " + s.Release.Author
			}
			if s.Download != nil {
				return hostOfURL(s.Download.URL)
			}
		case "built":
			if s.Build != nil {
				t := shortCommit(s.Build.Commit) + " " + s.Build.CommitTitle
				if s.Build.CommitAuthor != "" {
					t += " · " + s.Build.CommitAuthor
				}
				return t
			}
			return "not known"
		case "workflow":
			if s.Build != nil {
				return lastPart(s.Build.Workflow) + " · " + lastPart(s.Build.RunURL)
			}
			return "none"
		case "checked":
			return strings.Join(badgeTexts(proofBadges(pn.name, ft, SourceRead{Sources: map[tools.Platform]provenance.Source{tools.LinuxArm64: *s}})), ", ")
		}
		return ""
	}
	same := func(what, word string) string {
		if oldS == nil || newS == nil {
			return ""
		}
		if cell(oldS, oldFT, what) == "" || what == "released" && (oldS.Release == nil || newS.Release == nil || oldS.Release.Author != newS.Release.Author) {
			return ""
		}
		if what == "workflow" && (oldS.Build == nil || newS.Build == nil || oldS.Build.Workflow != newS.Build.Workflow) {
			return ""
		}
		if what == "checked" && cell(oldS, oldFT, what) != cell(newS, newFT, what) {
			return ""
		}
		return word
	}
	body := []layout.Widget{u.area("compare-where", u.says(where, theme.TextDim))}
	row := func(id, name, a, b, sameWord string, head bool) layout.Widget {
		return u.area("compare-row:"+id, func(gtx layout.Context) layout.Dimensions {
			col := func(text string, ink colour, face font.Font) layout.Widget {
				return func(gtx layout.Context) layout.Dimensions {
					l := u.label(face, theme.TextSizeSmall, ink, text)
					l.MaxLines = 2
					return l.Layout(gtx)
				}
			}
			bInk, face := theme.Text, theme.FontUI
			if head {
				face = theme.FontUIMedium
			} else if a != b && sameWord == "" {
				bInk = sbAmber()
			}
			if sameWord != "" {
				b += " · " + sameWord
			}
			return compareCells(gtx, col(name, theme.TextDim, theme.FontUIMedium), col(a, theme.Text, face), col(b, bInk, face))
		})
	}
	body = append(body,
		row("head", "", from+" · "+map[bool]string{true: "before", false: "now"}[pn.kind == panelTeam], to+" · "+map[bool]string{true: "newest", false: "the team's"}[pn.kind == panelUpdate], "", true),
		row("released", "Released", cell(oldS, oldFT, "released"), cell(newS, newFT, "released"), same("released", "same releaser"), false),
		row("built", "Built from", cell(oldS, oldFT, "built"), cell(newS, newFT, "built"), "", false),
		row("workflow", "Workflow", cell(oldS, oldFT, "workflow"), cell(newS, newFT, "workflow"), same("workflow", "same workflow"), false),
		row("checked", "Checked by", cell(oldS, oldFT, "checked"), cell(newS, newFT, "checked"), same("checked", "same proof"), false),
	)
	for _, pl := range tools.Platforms {
		a, okA := oldFT.Files[string(pl)]
		b, okB := newFT.Files[string(pl)]
		if !okA && !okB {
			continue
		}
		at, bt := "none", "none"
		if okA {
			at = ellipsisHash(a.Checksum)
		}
		if okB {
			bt = ellipsisHash(b.Checksum)
		}
		if pn.kind == panelHeld && okA && okB && hostOfURL(a.URL) != hostOfURL(b.URL) {
			at, bt = hostOfURL(a.URL)+" · "+at, hostOfURL(b.URL)+" · "+bt
		}
		body = append(body, row("file:"+string(pl), string(pl), at, bt, "", false))
	}
	if res.Err != "" {
		body = append(body, u.area("compare-err", u.says("Couldn't read "+to+": "+res.Err, sbRed())))
	}
	agent := u.askAgentWord(p.sp)
	askB := w.click("btn:compare-ask")
	var askLabel, askTask string
	if pn.kind == panelHeld {
		askLabel, askTask = askCompareLabel(agent), compareBuildsTask(pn.name, from, to, pn.held.Why, oldFT, newFT)
	}
	if oldS != nil && newS != nil && oldS.Build != nil && newS.Build != nil && oldS.Repo != nil && oldS.Build.Commit != newS.Build.Commit {
		repo := oldS.Repo.FullName
		a, b := oldS.Build.Commit, newS.Build.Commit
		cmp := "https://github.com/" + repo + "/compare/" + a + "..." + b
		cr := u.toolsSrc.CompareCommits(repo, a, b)
		if cr.Pending {
			u.wakeAt(gtx.Now.Add(200 * time.Millisecond))
		}
		open := w.click("btn:compare-open")
		if open.Clicked(gtx) {
			u.sink.Push(core.OpenURL{URL: cmp})
		}
		between := ""
		switch {
		case cr.Pending:
			between = "reading the commits…"
		case cr.Err != "":
			between = "GitHub's compare didn't read: " + cr.Err
		default:
			between = plural(cr.Commits, "commit", "commits")
			if len(cr.Authors) > 0 {
				by := cr.Authors
				if len(by) > 3 {
					by = append(slices.Clone(by[:3]), "and "+strconv.Itoa(len(cr.Authors)-3)+" more")
				}
				between += " by " + strings.Join(by, ", ")
			}
			between += " · " + plural(cr.Files, "file", "files") + ", +" + commaInt(cr.Additions) + " −" + commaInt(cr.Deletions)
		}
		if pn.kind != panelHeld {
			askLabel = askReviewLabel(agent, cr.Commits)
			askTask = reviewCommitsTask(pn.name, from, to, repo, shortCommit(a), shortCommit(b), cr.Commits)
		}
		body = append(body, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
				layout.Rigid(u.label(theme.FontUIMedium, theme.TextSizeSmall, theme.Text, "Between them: ").Layout),
				layout.Flexed(1, u.area("compare-between", u.says(between, theme.TextDim))),
				hspace(8),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.link(gtx, open, "btn:compare-open", "Open the Comparison ↗")
				}),
			)
		})
	}
	if askB.Clicked(gtx) && askTask != "" {
		u.openToolAsk(p, pn, askLabel, askTask)
		return layout.Dimensions{}
	}
	buttons := []layout.Widget{func(gtx layout.Context) layout.Dimensions {
		return u.button(gtx, keep, "btn:compare-keep", keepWord, false)
	}}
	if askTask != "" {
		buttons = append(buttons, func(gtx layout.Context) layout.Dimensions {
			return u.button(gtx, askB, "btn:compare-ask", askLabel, false)
		})
	}
	return u.panelFrame(gtx, pn, "compare", title, body, foot, append(buttons,
		func(gtx layout.Context) layout.Dimensions {
			return u.button(gtx, take, "btn:compare-take", takeWord, true)
		},
	)...)
}

func badgeTexts(bs []badge) []string {
	out := make([]string, len(bs))
	for i, b := range bs {
		out[i] = b.text
	}
	return out
}

func lastPart(s string) string { return s[strings.LastIndex(s, "/")+1:] }

func compareCells(gtx layout.Context, name, a, b layout.Widget) layout.Dimensions {
	total := gtx.Constraints.Max.X
	nameW := gtx.Dp(110)
	side := (total - nameW) / 2
	cell := func(wd int, w layout.Widget) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X, gtx.Constraints.Max.X = 0, wd
			dims := layout.Inset{Right: 10, Bottom: 4}.Layout(gtx, w)
			dims.Size.X = wd
			return dims
		})
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx, cell(nameW, name), cell(side, a), cell(side, b))
}

var _ = catalog.FromPicks
var _ unit.Dp
