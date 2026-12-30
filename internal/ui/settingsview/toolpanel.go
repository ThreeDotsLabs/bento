package settingsview

import (
	"image"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/provenance"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/tools"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
	"github.com/ThreeDotsLabs/bento/internal/ui/asksheet"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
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

func (u *SettingsView) openPanel(p *toolsPanel) {
	p.list.Axis = layout.Vertical
	u.Settings.Win.Sp.tools.panel = p
}

func (u *SettingsView) openSourcePanel(p *SpacePage, name string, ft core.FrozenTool) {
	u.openPanel(&toolsPanel{kind: panelSource, space: p.Sp.ID, name: name, ft: ft})
}

func (u *SettingsView) openPackagePanel(p *SpacePage, name, snapshot string, pk core.FrozenPackage) {
	u.openPanel(&toolsPanel{kind: panelPackage, space: p.Sp.ID, name: name, snapshot: snapshot, pkg: pk})
}

func (u *SettingsView) openUpdatePanel(p *SpacePage, name string, e tools.Entry) {
	u.openPanel(&toolsPanel{kind: panelUpdate, space: p.Sp.ID, name: name, ft: p.D.Sandbox().Sb.Frozen[name], entry: e})
}

func (u *SettingsView) openHeldPanel(p *SpacePage, h tools.Held) {
	var e tools.Entry
	if u.Sandbox() != nil {
		e = u.Sandbox().SpaceTools(p.Sp.ID).Lock[h.Tool]
	}
	u.openPanel(&toolsPanel{kind: panelHeld, space: p.Sp.ID, name: h.Tool, ft: p.D.Sandbox().Sb.Frozen[h.Tool], entry: e, held: h})
}

func (u *SettingsView) openMovedPanel(p *SpacePage, m tools.Moved) {
	u.openPanel(&toolsPanel{kind: panelTeam, space: p.Sp.ID, name: m.Tool, ft: p.D.Sandbox().Sb.Frozen[m.Tool], moved: m})
}

func (u *SettingsView) CloseToolsPanel() bool {
	st := &u.Settings.Win.Sp.tools
	if st.panel == nil || u.ShownDialog().Kind() != uiview.DialogSpaceSettings || u.ShownDialog().SpaceTab() != uiview.SpaceTabImage {
		return false
	}
	st.panel = st.panel.back
	return true
}

func (u *SettingsView) toolsPanelView(gtx layout.Context, p *SpacePage) layout.Dimensions {
	pn := u.Settings.Win.Sp.tools.panel
	size := gtx.Constraints.Max
	paint.FillShape(gtx.Ops, theme.Overlay, clip.Rect{Max: size}.Op())
	u.Area("tools-panel:scrim", func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{Size: size} })(gtx)
	if pn.kind == panelUpdate || pn.kind == panelHeld || pn.kind == panelTeam {
		return layout.N.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = min(gtx.Dp(asksheet.MaxWidth), size.X-gtx.Dp(24))
			gtx.Constraints.Max.Y = size.Y - gtx.Dp(24)
			return layout.Inset{Top: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.comparePanel(gtx, p, pn)
			})
		})
	}
	return layout.N.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		w := min(gtx.Dp(760), size.X-gtx.Dp(24))
		gtx.Constraints.Min.X, gtx.Constraints.Max.X = w, w
		gtx.Constraints.Max.Y = size.Y - gtx.Dp(24)
		return layout.Inset{Top: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return u.Surface(gtx, 6, func(gtx layout.Context) layout.Dimensions {
				switch pn.kind {
				case panelOwn:
					return u.ownSheetView(gtx, p, pn)
				case panelAsk:
					return u.toolAskPanel(gtx, p, pn)
				}
				return u.sourcePanel(gtx, p, pn)
			})
		})
	})
}

func (u *SettingsView) panelFrame(gtx layout.Context, pn *toolsPanel, id, title string, body []layout.Widget, foot string, buttons ...layout.Widget) layout.Dimensions {
	return u.Area("tools-panel:"+id, func(gtx layout.Context) layout.Dimensions {
		maxY := gtx.Constraints.Max.Y
		head := func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 16, Right: 16, Top: 12, Bottom: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.Area("tools-panel-title", u.Label(theme.FontUIBold, theme.TextSizeTitle, theme.Text, title).Layout)(gtx)
			})
		}
		footW := func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 16, Right: 16, Top: 10, Bottom: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				var bs []layout.FlexChild
				for _, b := range buttons {
					bs = append(bs, kit.Hspace(8), layout.Rigid(b))
				}
				row := func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min = image.Point{}
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, bs...)
				}
				if room := gtx.Constraints.Max.X - gtxRecord(gtx, row).Size.X; foot != "" && room < gtx.Dp(260) {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(u.Area("tools-panel-foot", u.NoteColour(foot, theme.TextDim))),
						kit.Vspace(10),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							gtx.Constraints.Min.X = gtx.Constraints.Max.X
							return layout.E.Layout(gtx, row)
						}),
					)
				}
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, append([]layout.FlexChild{
					layout.Flexed(1, u.Area("tools-panel-foot", u.NoteColour(foot, theme.TextDim))),
				}, bs...)...)
			})
		}
		m := gtxRecord(gtx, footW)
		hm := gtxRecord(gtx, head)
		bodyMax := maxY - m.Size.Y - hm.Size.Y - 2
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(head),
			layout.Rigid(kit.Hline(theme.Border)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Max.Y = max(bodyMax, gtx.Dp(80))
				gtx.Constraints.Min.Y = 0
				return u.MaterialList(gtx, &pn.list, len(body), func(gtx layout.Context, i int) layout.Dimensions {
					return layout.Inset{Left: 16, Right: 16, Top: 6, Bottom: 4}.Layout(gtx, body[i])
				})
			}),
			layout.Rigid(kit.Hline(theme.Border)),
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

func (u *SettingsView) panelRow(id, name string, lines ...layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return u.Area("tools-row:"+id, func(gtx layout.Context) layout.Dimensions {
			const col unit.Dp = 130
			first := 0
			if len(lines) > 0 {
				g := gtx
				g.Constraints.Min = image.Point{}
				g.Constraints.Max.X = 1 << 15
				first = gtxRecord(g, lines[0]).Size.Y
				if first > gtx.Dp(LookLine)+gtx.Dp(4) || id == "sha256" {
					first = 0
				}
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					w := gtx.Dp(col)
					gtx.Constraints.Min.X, gtx.Constraints.Max.X = w, w
					l := u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, name)
					l.MaxLines = 2
					return InMiddle(gtx, first, func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Right: 10}.Layout(gtx, l.Layout)
					})
				}),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					var ch []layout.FlexChild
					for i, l := range lines {
						if i > 0 {
							ch = append(ch, kit.Vspace(2))
						}
						ch = append(ch, layout.Rigid(l))
					}
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx, ch...)
				}),
			)
		})(gtx)
	}
}

func (u *SettingsView) says(text string, ink kit.Colour) layout.Widget {
	return u.NoteColour(text, ink)
}

func (u *SettingsView) monoLines(text string, ink kit.Colour) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		l := u.Label(theme.FontMono, theme.TextSizeNote, ink, text)
		l.MaxLines = 0
		return l.Layout(gtx)
	}
}

func sourceTitle(name, version string) string {
	if tools.IsGo(name) {
		name = tools.GoCommand(name)
	}
	if version == "" {
		return "Where " + name + " comes from"
	}
	return "Where " + name + " " + version + " comes from"
}

func (u *SettingsView) sourcePanel(gtx layout.Context, p *SpacePage, pn *toolsPanel) layout.Dimensions {
	w := &u.Settings.Win.Sp
	var sr SourceRead
	version := pn.ft.Version
	switch {
	case pn.read != nil:
		sr = *pn.read
	case pn.kind == panelPackage:
		sr = u.ToolsSrc.PackageSource(pn.name, pn.snapshot, pn.pkg)
		version = ""
	case pn.ft.GoMod != nil:
	default:
		sr = u.ToolsSrc.ToolSource(pn.name, pn.ft)
	}
	if sr.Pending {
		u.WakeAt(gtx.Now.Add(200 * time.Millisecond))
	}
	closeB, copyB, runB, pinB := w.Click("btn:source-close"), w.Click("btn:source-copy"), w.Click("btn:source-run"), w.Click("btn:source-pin")
	askB := w.Click("btn:source-ask")
	first := firstSource(sr)
	agent := u.askAgentWord(p.Sp)
	canAsk := first != nil && first.Build != nil && first.Build.Commit != "" && strings.HasPrefix(first.Build.Repository, "https://github.com/")
	if askB.Clicked(gtx) && canAsk {
		u.openToolAsk(p, pn, askReadLabel(agent, first.Build.Commit), readCommitTask(pn.name, version, *first.Build))
		return layout.Dimensions{}
	}
	if closeB.Clicked(gtx) {
		u.CloseToolsPanel()
		return layout.Dimensions{}
	}
	if copyB.Clicked(gtx) {
		uiview.CopyText(gtx, hashesText(pn, sr))
		u.Settings.Win.nextWhat = "The hashes of " + toolTitleOrName(pn) + " copied"
	}
	if runB.Clicked(gtx) && first != nil && first.Build != nil && first.Build.RunURL != "" {
		u.Sink().Push(core.OpenURL{URL: first.Build.RunURL})
	}
	if pinB.Clicked(gtx) && first != nil && first.Pin != nil && pn.kind == panelSource {
		u.pinFrozenAddress(p, pn, *first.Pin)
	}
	var body []layout.Widget
	switch {
	case sr.Pending && first == nil:
		load := kit.Load{What: "bento is reading where " + pn.name + " comes from: its release, its build and its download", Op: "tools/source"}
		if pn.kind == panelPackage {
			load = kit.Load{What: "bento is reading where " + pn.name + " comes from in Debian's snapshot archive", Op: "tools/package-source"}
		}
		body = append(body, func(gtx layout.Context) layout.Dimensions {
			return u.UnderLoad(gtx, "source-reading-wait", load, layout.Inset{}, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(u.Loader(theme.TextDim, uiview.LoaderRegular)),
					kit.Hspace(8),
					layout.Rigid(u.Area("source-reading", u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "Reading where it comes from: the release, its build, its download…").Layout)),
				)
			})
		})
	case sr.Err != "" && first == nil:
		body = append(body, u.Area("source-err", u.says("Couldn't read where it comes from: "+sr.Err, SbRed())))
	}
	if first != nil {
		body = append(body, u.sourceRows(pn, sr, *first, pinB)...)
	}
	if gm := pn.ft.GoMod; gm != nil && pn.kind == panelSource {
		body = append(body,
			u.panelRow("module", "Module", u.says(gm.Module+" "+pn.ft.Version+" from proxy.golang.org", theme.Text)),
			u.panelRow("checked", "Checked by", u.says(goSumWords(gm), theme.Text)),
			u.panelRow("built", "Built", u.says(goBuiltWords(gm), theme.Text)),
		)
	}
	if pn.kind == panelSource && pn.read == nil {
		body = append(body, u.panelRow("written", "Written to", u.says(writtenWords(pn), theme.Text)))
	}
	buttons := []layout.Widget{func(gtx layout.Context) layout.Dimensions {
		return u.Button(gtx, copyB, "btn:source-copy", "Copy the Hashes", false)
	}}
	if first != nil && first.Build != nil && first.Build.RunURL != "" {
		buttons = append(buttons, func(gtx layout.Context) layout.Dimensions {
			return u.Button(gtx, runB, "btn:source-run", "Open the Run ↗", false)
		})
	}
	if canAsk {
		buttons = append(buttons, func(gtx layout.Context) layout.Dimensions {
			return u.Button(gtx, askB, "btn:source-ask", askReadLabel(agent, first.Build.Commit), false)
		})
	}
	buttons = append(buttons, func(gtx layout.Context) layout.Dimensions {
		return u.Button(gtx, closeB, "btn:source-close", "Close", false)
	})
	return u.panelFrame(gtx, pn, "source", sourceTitle(pn.name, version), body, "Each start reads all of this again. A file that changed stops it.", buttons...)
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
	if gm := pn.ft.GoMod; gm != nil {
		v := "v" + strings.TrimPrefix(pn.ft.Version, "v")
		return gm.Module + " " + v + " " + gm.Sum + "\n" + gm.Module + " " + v + "/go.mod " + gm.ModSum + "\n" + gm.GoSum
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
	if pn.ft.GoMod != nil {
		return spacefile.Project.Rel() + ": " + pn.name + ": " + pn.ft.For + ", resolved " + pn.ft.Version + ", with its module's sums"
	}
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

func (u *SettingsView) sourceRows(pn *toolsPanel, sr SourceRead, s provenance.Source, pinB *widget.Clickable) []layout.Widget {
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
				text += " · verified organization: " + o.Domain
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
				lines = append(lines, u.Area("source-tag-warning", u.says(t, uiview.SbAmber())))
			}
		} else {
			text := warn(provenance.WarnNoProvenance)
			if text == "" {
				text = "not known: nothing says which commit or workflow built this file"
			}
			lines = append(lines, u.Area("source-no-build", u.says(text, uiview.SbAmber())))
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
			lines = append(lines, u.Area("source-not-immutable", u.says(t, uiview.SbAmber())))
		} else if rel.Immutable {
			lines = append(lines, u.says("immutable: GitHub keeps the author from replacing its files", uiview.SbGreen()))
		}
		rows = append(rows, u.panelRow("released", "Released", lines...))
	}
	if d := s.Download; d != nil {
		lines := []layout.Widget{u.monoLines(trimScheme(d.URL), theme.Text)}
		if len(d.Hops) > 0 {
			lines = append(lines, u.says("→ redirected to "+hostOfURL(d.Final)+". bento follows redirects only to the host's own file storage; any other host stops the download.", theme.TextDim))
		}
		if s.Pin != nil {
			lines = append(lines, u.Area("source-branch", u.says(s.Pin.Branch+" moves: tomorrow this address can serve another file.", uiview.SbAmber())),
				func(gtx layout.Context) layout.Dimensions {
					return u.Link(gtx, pinB, "btn:source-pin", "Pin the Address to Commit "+shortCommit(s.Pin.Commit))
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
				return u.CodeBox(gtx, u.monoLines(strings.TrimRight(fl.Script.Text, "\n"), theme.Text))
			}))
		}
	}
	if t := warn(provenance.WarnScriptFetches); t != "" {
		rows = append(rows, u.panelRow("fetches", "Fetches when it runs", u.Area("source-fetches", u.says(t, uiview.SbAmber()))))
	}
	rows = append(rows, u.panelRow("sha256", "sha256", u.hashRows(pn, sr)...))
	return rows
}

func (u *SettingsView) hashRows(pn *toolsPanel, sr SourceRead) []layout.Widget {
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
	out := []layout.Widget{u.Area("source-hashes", u.monoLines(strings.Join(lines, "\n"), theme.Text))}
	var agrees []layout.Widget
	if s := firstSource(sr); s != nil {
		for _, a := range s.Hash.Agrees {
			mark, ink := kit.StepDone, uiview.SbGreen()
			if !a.Matches {
				mark, ink = kit.StepFailed, SbRed()
			}
			agrees = append(agrees, func(gtx layout.Context) layout.Dimensions {
				return u.StepBefore(gtx, "source-agrees:"+a.Who, mark, u.says(a.Who, ink))
			})
		}
	}
	if len(agrees) == 0 {
		agrees = append(agrees, u.says("frozen by you: nothing else says what this file should be", uiview.SbGreen()))
	}
	out = append(out, u.Area("source-agrees", func(gtx layout.Context) layout.Dimensions {
		return uiview.FlowRowMiddle(gtx, 14, 4, agrees...)
	}))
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

func (u *SettingsView) pinFrozenAddress(p *SpacePage, pn *toolsPanel, pin provenance.Pin) {
	f := p.D.Sandbox()
	ft, ok := f.Sb.Frozen[pn.name]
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
	f.Sb.Frozen = withFrozen(f.Sb.Frozen, pn.name, &next)
	pn.ft = next
	u.Settings.Win.nextWhat = pn.name + "'s address pinned to commit " + shortCommit(pin.Commit) + ", for " + whoOf(p.D.SaveFor().Project)
}

func (u *SettingsView) comparePanel(gtx layout.Context, p *SpacePage, pn *toolsPanel) layout.Dimensions {
	w := &u.Settings.Win.Sp
	f := p.D.Sandbox()
	oldFT, newFT := pn.entry.Frozen(), pn.ft
	from, to := pn.entry.Version, pn.ft.Version
	if pn.kind == panelTeam {
		oldFT, from = pn.moved.Was, pn.moved.Was.Version
	}
	var res ToolResolve
	here := pn.kind == panelUpdate && len(pn.ft.Files) == 0
	if pn.kind == panelUpdate {
		from, to = pn.ft.Version, pn.entry.Newer
		oldFT = pn.ft
		if here {
			from, oldFT = pn.entry.Version, pn.entry.Frozen()
		}
		res = u.ToolsSrc.ResolveTool(pn.name, pn.ft.Backend, to)
		if _, pick := tools.Find(pn.name); pick {
			res = u.ToolsSrc.ResolveTool(pn.name, "", to)
		}
		newFT = res.Frozen
	}
	var oldSR, newSR SourceRead
	if len(oldFT.Files) > 0 {
		oldSR = u.ToolsSrc.ToolSource(pn.name, oldFT)
	}
	if len(newFT.Files) > 0 {
		newSR = u.ToolsSrc.ToolSource(pn.name, newFT)
	}
	if res.Pending || oldSR.Pending || newSR.Pending {
		u.WakeAt(gtx.Now.Add(200 * time.Millisecond))
	}
	keep, take := w.Click("btn:compare-keep"), w.Click("btn:compare-take")
	if keep.Clicked(gtx) {
		if pn.kind == panelHeld || pn.kind == panelTeam {
			u.ToolsSrc.KeepForMe(p.Sp.ID, pn.name, oldFT)
			u.Settings.Win.nextWhat = toolTitle(pn.name) + " " + from + " kept for you in " + spacefile.LocalName + ": your agents keep it, the team's file says " + to
		}
		u.CloseToolsPanel()
		return layout.Dimensions{}
	}
	taken := take.Clicked(gtx)
	for {
		ev, ok := gtx.Event(key.Filter{Name: key.NameReturn, Required: keymap.Shortcut()}, key.Filter{Focus: &u.Settings.Find.Ed, Name: key.NameReturn, Required: keymap.Shortcut()})
		if !ok {
			break
		}
		if e, isKey := ev.(key.Event); isKey && e.State == key.Press && !e.Repeat {
			taken = true
		}
	}
	if taken {
		switch {
		case pn.kind == panelUpdate && len(newFT.Files) > 0:
			spec := f.Sb.Toolchains[pn.name]
			if s, err := tools.ParseSpec(spec); err != nil || s.Kind == tools.Exact {
				spec = to
			}
			nf := newFT
			nf.For = spec
			if here && spec == f.Sb.Toolchains[pn.name] {
				u.ToolsSrc.UpdateHere(p.Sp.ID, pn.name, nf)
				u.Settings.Win.nextWhat = toolTitle(pn.name) + " " + from + " → " + to + " on this Mac: new agents get it"
				u.CloseToolsPanel()
				return layout.Dimensions{}
			}
			f.Sb.Toolchains = withTool(f.Sb.Toolchains, pn.name, spec)
			f.Sb.Frozen = withFrozen(f.Sb.Frozen, pn.name, &nf)
			u.Settings.Win.nextWhat = toolTitle(pn.name) + " " + from + " → " + to + ", its new hashes in space.yml, for " + whoOf(p.D.SaveFor().Project)
			u.CloseToolsPanel()
			return layout.Dimensions{}
		case pn.kind == panelTeam:
			u.ToolsSrc.TeamMovedOK(p.Sp.ID, pn.name)
			u.CloseToolsPanel()
			return layout.Dimensions{}
		case pn.kind == panelHeld:
			if a, ok := u.ToolsSrc.(interface{ AcceptHeld(core.ID, string) }); ok {
				a.AcceptHeld(p.Sp.ID, pn.name)
			}
			u.Settings.Win.nextWhat = toolTitle(pn.name) + " " + to + " taken on this Mac: new agents get it"
			u.CloseToolsPanel()
			return layout.Dimensions{}
		}
	}
	title := "Update " + pn.name + " " + from + " → " + to
	where := "bento's daily check found a newer release. Nothing changes until you press Update."
	foot := "Update writes " + to + " and its new hashes to space.yml"
	if here {
		foot = "Update gives new agents on this Mac " + to + "; space.yml stays as it is"
	}
	if pn.kind == panelUpdate && pn.entry.Rebuilt {
		title = "Update " + pn.name + " " + to + ", rebuilt"
		where = "The same version, built again: new files. Nothing changes until you press Update."
	}
	keepWord, takeWord := "Not Now", "Update to "+to
	if pn.kind == panelHeld {
		title = pn.name + " " + from + " → " + to + " lowers trust: " + pn.held.Why
		where = "space.yml asks for " + to + ". Your agents keep " + from + " until you answer."
		foot = "Don't Allow keeps " + from + " for you, in " + spacefile.LocalName + "; Take " + to + " gives new agents on this Mac the team's files"
		keepWord, takeWord = "Don't Allow", "Take "+to
	}
	if pn.kind == panelTeam {
		title = "From the team: " + pn.name + " " + from + " → " + to
		by := ""
		if pn.moved.By != "" {
			by = " (" + pn.moved.By + ")"
		}
		where = "A commit of the team's" + by + " changed space.yml: new agents get " + to + ". The same releaser and host, so it went through by itself."
		foot = "Don't Allow keeps " + from + " for you, in " + spacefile.LocalName + ", only yours"
		keepWord, takeWord = "Don't Allow", "OK"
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
	builtWords := func(s *provenance.Source, ft core.FrozenTool) string {
		if s == nil || s.Build == nil {
			return ""
		}
		words := "built from " + cell(s, ft, "built") + " · " + cell(s, ft, "workflow")
		if w := same("workflow", "same workflow"); w != "" {
			words += " · " + w
		}
		return words
	}
	a := asksheet.Ask{ID: "compare", TitleID: "tools-panel-title", Title: title, Caution: pn.kind == panelHeld, Fact: where,
		No:  asksheet.Button{ID: "btn:compare-keep", Label: keepWord, Click: keep},
		Yes: asksheet.Button{ID: "btn:compare-take", Label: takeWord, Chord: keymap.Spell("⌘↩"), Kind: kit.ButtonPrimary, Click: take},
		Rows: []asksheet.Row{
			{ID: "from", Kind: "From", Value: to + " · " + cell(newS, newFT, "released"), Aside: same("released", "same releaser"), Sub: builtWords(newS, newFT)},
			{ID: "proof", Kind: "Proof", Value: cell(newS, newFT, "checked"), Aside: same("checked", "same proof")},
			{ID: "was", Kind: "Was", Value: from + " · " + cell(oldS, oldFT, "released"), Sub: cell(oldS, oldFT, "checked")},
		},
	}
	notesURL := ""
	if pn.kind != panelHeld && !(pn.kind == panelUpdate && pn.entry.Rebuilt) {
		notesURL = tools.NotesURL(pn.name, to, newFT)
	}
	notes := u.Settings.Win.Sp.Click("compare:row:changes:aside")
	if notes.Clicked(gtx) && notesURL != "" {
		u.Sink().Push(core.OpenURL{URL: notesURL})
	}
	if notesURL != "" {
		a.Rows = append(a.Rows, asksheet.Row{ID: "changes", Kind: "Changes", Value: toolTitle(pn.name) + " " + to, Aside: "release notes ↗", AsideClick: notes})
	}
	for _, pl := range tools.Platforms {
		fa, okA := oldFT.Files[string(pl)]
		fb, okB := newFT.Files[string(pl)]
		if !okA && !okB {
			continue
		}
		at, bt := "none", "none"
		if okA {
			at = ellipsisHash(fa.Checksum)
		}
		if okB {
			bt = ellipsisHash(fb.Checksum)
		}
		if pn.kind == panelHeld && okA && okB && hostOfURL(fa.URL) != hostOfURL(fb.URL) {
			at, bt = hostOfURL(fa.URL)+" · "+at, hostOfURL(fb.URL)+" · "+bt
		}
		a.Rows = append(a.Rows, asksheet.Row{ID: "file:" + string(pl), Kind: string(pl), KindMono: true, Value: bt, Mono: true, Sub: "was " + at})
	}
	if res.Err != "" {
		a.Rows = append(a.Rows, asksheet.Row{ID: "err", Kind: "Couldn't read", Value: to + ": " + res.Err})
	}
	agent := u.askAgentWord(p.Sp)
	var askLabel, askTask string
	if pn.kind == panelHeld {
		askLabel, askTask = askCompareLabel(agent), compareBuildsTask(pn.name, from, to, pn.held.Why, oldFT, newFT)
	}
	cmpURL := ""
	if oldS != nil && newS != nil && oldS.Build != nil && newS.Build != nil && oldS.Repo != nil && oldS.Build.Commit != newS.Build.Commit {
		repo := oldS.Repo.FullName
		ca, cb := oldS.Build.Commit, newS.Build.Commit
		cmpURL = "https://github.com/" + repo + "/compare/" + ca + "..." + cb
		cr := u.ToolsSrc.CompareCommits(repo, ca, cb)
		if cr.Pending {
			u.WakeAt(gtx.Now.Add(200 * time.Millisecond))
		}
		between := ""
		switch {
		case cr.Pending:
			between = "reading the commits…"
		case cr.Err != "":
			between = "GitHub's compare didn't read: " + cr.Err
		default:
			between = kit.Plural(cr.Commits, "commit", "commits")
			if len(cr.Authors) > 0 {
				by := cr.Authors
				if len(by) > 3 {
					by = append(slices.Clone(by[:3]), "and "+strconv.Itoa(len(cr.Authors)-3)+" more")
				}
				between += " by " + strings.Join(by, ", ")
			}
			between += " · " + kit.Plural(cr.Files, "file", "files") + ", +" + commaInt(cr.Additions) + " −" + commaInt(cr.Deletions)
		}
		if pn.kind != panelHeld {
			askLabel = askReviewLabel(agent, cr.Commits)
			askTask = reviewCommitsTask(pn.name, from, to, repo, shortCommit(ca), shortCommit(cb), cr.Commits)
		}
		a.Rows = append(a.Rows, asksheet.Row{ID: "between", Kind: "Between", Value: between})
	}
	a.Rows = append(a.Rows, asksheet.Row{ID: "writes", Kind: "Then", Value: foot})
	if askTask != "" {
		a.Dots = append(a.Dots, asksheet.Item{ID: "compare-ask", Label: askLabel})
	}
	if cmpURL != "" {
		a.Dots = append(a.Dots, asksheet.Item{ID: "compare-open", Label: "Open the Comparison ↗"})
	}
	var press asksheet.Press
	dims := u.Area("tools-panel:compare", func(gtx layout.Context) layout.Dimensions {
		d, pr := u.AskSheet(gtx, &a)
		press = pr
		return d
	})(gtx)
	switch {
	case press.Kind == asksheet.PressDots && press.ID == "compare-ask" && askTask != "":
		u.openToolAsk(p, pn, askLabel, askTask)
	case press.Kind == asksheet.PressDots && press.ID == "compare-open":
		u.Sink().Push(core.OpenURL{URL: cmpURL})
	}
	return dims
}

func badgeTexts(bs []badge) []string {
	out := make([]string, len(bs))
	for i, b := range bs {
		out[i] = b.text
	}
	return out
}

func lastPart(s string) string { return s[strings.LastIndex(s, "/")+1:] }

func goSumWords(gm *core.FrozenGoMod) string {
	n := 0
	for _, l := range strings.Split(gm.GoSum, "\n") {
		if strings.TrimSpace(l) != "" {
			n++
		}
	}
	if n == 0 {
		return "Go's checksum database, sum.golang.org: its module's hash"
	}
	return "Go's checksum database, sum.golang.org: its module's hash and " + uiview.Itoa(n) + " lines of its go.sum"
}

func goBuiltWords(gm *core.FrozenGoMod) string {
	w := "with this space's Go, where each start needs it, held to these sums"
	if gm.Go != "" {
		w += "; its module needs Go " + gm.Go + " or newer"
	}
	return w
}

func toolTitleOrName(pn *toolsPanel) string {
	if tools.IsGo(pn.name) {
		return tools.GoCommand(pn.name)
	}
	return pn.name
}
