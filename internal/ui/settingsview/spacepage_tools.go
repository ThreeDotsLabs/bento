package settingsview

import (
	"maps"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/oswords"
	"github.com/ThreeDotsLabs/bento/internal/repocheck"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/catalog"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/tools"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type toolsState struct {
	search     widget.Editor
	jobs       map[string]toolJob
	pkgJob     []string
	pkgJobAt   time.Time
	failed     map[string]string
	pkgFailed  string
	typedAt    map[string]time.Time
	added      map[core.ID][]string
	panel      *toolsPanel
	pkgRowsOf  *core.FrozenPackages
	pkgRows    []*frozenRow
	frozen     frozenRows
	frozenOpen *widget.Clickable
	frozenTop  layout.Widget
	pkgIDsOf   []string
	pkgIDs     []pkgControls
}

type pkgControls struct {
	name, removeID, sourceID string
	remove, source           *widget.Clickable
	chip                     string
}

func (u *SettingsView) packageControls(list []string) []pkgControls {
	st := &u.Settings.Win.Sp.tools
	if len(list) == len(st.pkgIDsOf) && (len(list) == 0 || &list[0] == &st.pkgIDsOf[0]) {
		return st.pkgIDs
	}
	w := &u.Settings.Win.Sp
	st.pkgIDsOf, st.pkgIDs = list, make([]pkgControls, len(list))
	for i, name := range list {
		c := pkgControls{name: name, removeID: "btn:package-remove:" + name, sourceID: "btn:package-source:" + name, chip: name + "  ×"}
		c.remove, c.source = w.Click(c.removeID), w.Click(c.sourceID)
		st.pkgIDs[i] = c
	}
	return st.pkgIDs
}

type toolJob struct {
	name, backend, spec, title string
	changed                    bool
	at                         time.Time
}

func (u *SettingsView) toolsOn() bool { return u.ToolsSrc != nil }

func (u *SettingsView) toolsInit(p *SpacePage) {
	st := &u.Settings.Win.Sp.tools
	if st.jobs == nil {
		st.jobs, st.failed, st.typedAt, st.added = map[string]toolJob{}, map[string]string{}, map[string]time.Time{}, map[core.ID][]string{}
	}
	if st.panel != nil && st.panel.space != p.Sp.ID {
		st.panel = nil
	}
}

func (u *SettingsView) toolsJobs(gtx layout.Context, p *SpacePage) {
	f := p.D.Sandbox()
	st := &u.Settings.Win.Sp.tools
	src := u.ToolsSrc
	waiting := false
	for _, name := range slices.Sorted(maps.Keys(st.jobs)) {
		j := st.jobs[name]
		res := src.ResolveTool(j.name, j.backend, j.spec)
		if res.Pending {
			waiting = true
			continue
		}
		delete(st.jobs, name)
		if res.Err != "" {
			st.failed[name] = res.Err
			continue
		}
		delete(st.failed, name)
		f.Sb.Toolchains = withTool(f.Sb.Toolchains, name, j.spec)
		ft := res.Frozen
		f.Sb.Frozen = withFrozen(f.Sb.Frozen, name, &ft)
		what := j.title + " " + j.spec + " added"
		if j.changed {
			what = j.title + " " + j.spec
		}
		words := what + ", frozen at " + ft.Version + " with " + filesWord(len(ft.Files))
		if ft.GoMod != nil {
			words = what + ", frozen at " + ft.Version + " with its module's sums"
		}
		u.Settings.Win.nextWhat = words + ", for " + whoOf(p.D.SaveFor().Project)
		st.added[p.Sp.ID] = append(st.added[p.Sp.ID], j.title+" "+ft.Version+" "+map[bool]string{true: "changed", false: "added"}[j.changed])
	}
	if names := st.pkgJob; names != nil {
		res := src.FreezePackages(names)
		switch {
		case res.Pending:
			waiting = true
		case res.Err != "":
			st.pkgFailed, st.pkgJob = res.Err, nil
		default:
			st.pkgFailed, st.pkgJob = "", nil
			added := names[len(names)-1]
			f.Sb.Packages = slices.Clone(names)
			f.Sb.FrozenPackages = res.Frozen
			what := added + " added to " + p.Sp.Name + "'s Debian packages, frozen at " + snapshotDay(res.Frozen.Snapshot)
			if len(res.Changed) > 0 {
				what += "; with the newer snapshot " + strings.Join(res.Changed, ", ")
			}
			u.Settings.Win.nextWhat = what + ", for " + whoOf(p.D.SaveFor().Project)
			st.added[p.Sp.ID] = append(st.added[p.Sp.ID], added+" added")
		}
	}
	if waiting {
		u.WakeAt(gtx.Now.Add(200 * time.Millisecond))
	}
}

func withFrozen(m map[string]core.FrozenTool, name string, ft *core.FrozenTool) map[string]core.FrozenTool {
	out := map[string]core.FrozenTool{}
	maps.Copy(out, m)
	if ft == nil {
		delete(out, name)
	} else {
		out[name] = *ft
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func filesWord(n int) string {
	if n == 1 {
		return "1 file"
	}
	return strconv.Itoa(n) + " files"
}

func snapshotDay(s string) string {
	if snap, err := catalog.ParseSnapshot(s); err == nil {
		return snap.Day()
	}
	return s
}

func toolTitle(name string) string {
	if t, ok := tools.Find(name); ok {
		return t.Title
	}
	if tools.IsGo(name) {
		return tools.GoCommand(name)
	}
	return name
}

func (u *SettingsView) toolsBars(gtx layout.Context, p *SpacePage, ts tools.State) {
	w := &u.Settings.Win.Sp
	for _, h := range ts.Held {
		id := "tools-held:" + h.Tool
		look := w.Click("btn:tools-held-look:" + h.Tool)
		if look.Clicked(gtx) {
			u.openHeldPanel(p, h)
		}
		n := kit.Notice{ID: id, Kind: kit.NoticeWaits, Caution: true, Title: toolTitle(h.Tool) + " " + h.To + " lowers trust",
			Text:    uiview.UpperFirst(h.Why) + ". Your agents keep " + h.From + " until you answer.",
			Actions: u.smallButton(look, "btn:tools-held-look:"+h.Tool, "Look at It")}
		p.Add(overNotice(p), func(gtx layout.Context) layout.Dimensions { return u.NoticeView(gtx, n) })
	}
	for _, m := range ts.Moved {
		id := "tools-moved:" + m.Tool
		look := w.Click("btn:tools-moved-look:" + m.Tool)
		if look.Clicked(gtx) {
			u.openMovedPanel(p, m)
		}
		by := ""
		if m.By != "" {
			by = " (" + m.By + ")"
		}
		n := kit.Notice{ID: id, Kind: kit.NoticeWaits, Title: "From the team: " + toolTitle(m.Tool) + " " + m.Was.Version + " → " + m.To,
			Text:    "By a commit" + by + ". Same releaser and host: new agents get " + m.To + ".",
			Actions: u.smallButton(look, "btn:tools-moved-look:"+m.Tool, "Look at It")}
		p.Add(overNotice(p), func(gtx layout.Context) layout.Dimensions { return u.NoticeView(gtx, n) })
	}
}

func (u *SettingsView) toolsSearch(gtx layout.Context, p *SpacePage, mac, own bool) {
	w := &u.Settings.Win.Sp
	st := &w.tools
	f := p.D.Sandbox()
	st.search.SingleLine = true
	for {
		if _, ok := st.search.Update(gtx); !ok {
			break
		}
	}
	ownBtn := w.Click("btn:own-tool")
	if ownBtn.Clicked(gtx) {
		u.openOwnSheet(p, "", "")
	}
	q := strings.TrimSpace(st.search.Text())
	var res ToolSearch
	if q != "" {
		res = u.ToolsSrc.SearchTools(q)
		if res.Pending {
			u.WakeAt(gtx.Now.Add(150 * time.Millisecond))
		}
	}
	for _, g := range res.Groups {
		for _, r := range g.Results {
			if w.Click("btn:tools-add:"+r.Name).Clicked(gtx) && r.Greyed == "" {
				u.addFromSearch(p, r, mac, own)
			}
			if w.Click("btn:tools-add-own:" + r.Name).Clicked(gtx) {
				u.openOwnSheet(p, r.Name, ownRepoOf(r.Backend))
			}
		}
	}
	var results layout.Widget
	if q != "" {
		results = u.rowBox(func(gtx layout.Context) layout.Dimensions {
			return layout.UniformInset(10).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.toolResults(gtx, p, res, mac, own, f.Sb)
			})
		})
	}
	row := LookRow{ID: "tools.search", Label: "Add a tool", More: results, Control: func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X, gtx.Constraints.Max.X = gtx.Dp(260), gtx.Dp(260)
				return u.plainField(gtx, "field:tools-search", &st.search, "task, chromium, postgresql-client", false)
			}),
			kit.Hspace(8),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.rowButton(gtx, ownBtn, "btn:own-tool", "Add Your Own Tool…")
			}),
		)
	}}
	p.InGroup(func(gtx layout.Context) layout.Dimensions { return u.LookRowView(gtx, row) }, "tools.search", "tool-updates.*")
}

func ownRepoOf(backend string) string {
	_, rest, ok := strings.Cut(backend, ":")
	if !ok || strings.Count(rest, "/") != 1 {
		return ""
	}
	return rest
}

func (u *SettingsView) toolResults(gtx layout.Context, p *SpacePage, res ToolSearch, mac, own bool, sb core.Sandbox) layout.Dimensions {
	w := &u.Settings.Win.Sp
	st := &w.tools
	var rows []layout.FlexChild
	shown := 0
	for _, g := range res.Groups {
		if len(g.Results) == 0 && g.Note == "" {
			continue
		}
		heading, who := g.Source.Title(), "who checks the file"
		if g.Source == catalog.FromDebian {
			who = "signed by Debian"
		}
		if g.Source == catalog.FromPicks {
			who = "checked by bento's lock"
		}
		if len(rows) > 0 {
			rows = append(rows, kit.Vspace(10))
		}
		rows = append(rows, layout.Rigid(u.Area("tools-group:"+groupID(g.Source), func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
				layout.Flexed(1, u.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, heading).Layout),
				layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, who).Layout),
			)
		})))
		if g.Note != "" {
			rows = append(rows, kit.Vspace(4), layout.Rigid(u.NoteColour(g.Note, theme.TextDim)))
		}
		for _, r := range g.Results {
			shown++
			rows = append(rows, kit.Vspace(6), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.searchResult(gtx, p, r, mac, own, sb)
			}))
		}
		if g.More > 0 {
			rows = append(rows, kit.Vspace(4), layout.Rigid(u.NoteColour(strconv.Itoa(g.More)+" more match: type more of the name", theme.TextDim)))
		}
	}
	if res.Err != "" {
		rows = append(rows, layout.Rigid(u.Area("tools-search-err", u.NoteColour("The search didn't answer: "+res.Err, theme.Text))))
	}
	if st.pkgFailed != "" {
		rows = append(rows, kit.Vspace(6), layout.Rigid(u.Area("tools-package-failed", u.NoteColour(st.pkgFailed, theme.Text))))
	}
	if shown == 0 && res.Err == "" {
		text := "Nothing in bento's picks, mise's registry or Debian 13 is called " + res.Query + "."
		if res.Pending || res.Query == "" {
			text = "Searching…"
		}
		rows = append(rows, layout.Rigid(u.Area("tools-search-none", u.NoteColour(text, theme.TextDim))))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
}

func groupID(s catalog.Source) string {
	switch s {
	case catalog.FromPicks:
		return "picks"
	case catalog.FromRegistry:
		return "registry"
	}
	return "debian"
}

func (u *SettingsView) searchResult(gtx layout.Context, p *SpacePage, r catalog.Result, mac, own bool, sb core.Sandbox) layout.Dimensions {
	w := &u.Settings.Win.Sp
	st := &w.tools
	f := p.D.Sandbox()
	about := r.About
	if r.Trap != "" {
		about += " · " + r.Trap
	}
	if len(r.Checks) > 0 && r.Greyed == "" {
		about += " · " + strings.Join(r.Checks, ", ")
	}
	_, inTools := f.Sb.Toolchains[r.Name]
	have := inTools && r.Source != catalog.FromDebian || r.Source == catalog.FromDebian && slices.Contains(f.Sb.Packages, r.Name)
	_, busy := st.jobs[r.Name]
	busy = busy || r.Source == catalog.FromDebian && len(st.pkgJob) > 0 && st.pkgJob[len(st.pkgJob)-1] == r.Name
	greyed := r.Greyed
	if r.Source == catalog.FromDebian && greyed == "" {
		switch {
		case mac:
			greyed = "The Mac sandbox runs on macOS: Debian's packages have no place there. They apply again in Docker or the Private VM."
		case own:
			greyed = "Your Dockerfile installs what its image needs: packages are a layer on bento's image only."
		}
	}
	nameInk := theme.Text
	if greyed != "" {
		nameInk = theme.TextDim
	}
	return u.Area("tools-result:"+r.Name, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				children := []layout.FlexChild{
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
							layout.Rigid(u.Label(theme.FontUIBold, theme.TextSize, nameInk, resultTitle(r)).Layout),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								sub := r.Backend
								if r.Title != "" {
									sub = r.Name
								}
								if sub == "" {
									return layout.Dimensions{}
								}
								return layout.Inset{Left: 8}.Layout(gtx, u.Label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, sub).Layout)
							}),
						)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, about)
						l.MaxLines = 2
						return u.Area("tools-about:"+r.Name, l.Layout)(gtx)
					}),
				}
				if greyed != "" {
					children = append(children, layout.Rigid(u.Area("tools-greyed:"+r.Name, u.NoteColour(greyedWords(r, greyed), theme.TextDim))))
				}
				if why := st.failed[r.Name]; why != "" {
					children = append(children, layout.Rigid(u.Area("tools-failed:"+r.Name, u.NoteColour("Couldn't add it: "+why, theme.Text))))
				}
				if busy {
					load := kit.Load{What: "bento is freezing " + r.Name + ": its version and each platform's file and hash", Op: "tools/freeze", Since: st.jobs[r.Name].at}
					if r.Source == catalog.FromDebian {
						load = kit.Load{What: "Debian's snapshot archive is freezing " + r.Name + " with the others", Op: "tools/freeze-packages", Since: st.pkgJobAt}
					}
					children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.LoadLine(gtx, "tools-adding-wait:"+r.Name, load) }))
				}
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
			}),
			kit.Hspace(10),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				switch {
				case have:
					return u.Area("tools-have:"+r.Name, u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "Added").Layout)(gtx)
				case busy:
					return u.Area("tools-adding:"+r.Name, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(u.Loader(theme.TextDim, uiview.LoaderSmall)),
							kit.Hspace(6),
							layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Freezing…").Layout),
						)
					})(gtx)
				case greyed != "" && r.Source == catalog.FromDebian:
					return u.disabledSmallButton(gtx, "btn:tools-add:"+r.Name, "Add")
				case greyed != "":
					return u.SmallButton(gtx, w.Click("btn:tools-add-own:"+r.Name), "btn:tools-add-own:"+r.Name, "Add as Your Own…", false)
				}
				return u.SmallButton(gtx, w.Click("btn:tools-add:"+r.Name), "btn:tools-add:"+r.Name, addLabel(r, f.Sb), false)
			}),
		)
	})(gtx)
}

func resultTitle(r catalog.Result) string {
	if r.Title != "" {
		return r.Title
	}
	return r.Name
}

func broughtWith(r catalog.Result, sb core.Sandbox) []string {
	var out []string
	for _, n := range r.Needs {
		if _, has := sb.Toolchains[n]; !has {
			out = append(out, n)
		}
	}
	return out
}

func addLabel(r catalog.Result, sb core.Sandbox) string {
	var titles []string
	for _, n := range broughtWith(r, sb) {
		titles = append(titles, toolTitle(n))
	}
	if len(titles) == 0 {
		return "Add"
	}
	return "Add with " + strings.Join(titles, " and ")
}

func greyedWords(r catalog.Result, why string) string {
	if r.Source == catalog.FromDebian {
		return why
	}
	if r.Source == catalog.FromGo {
		if why == catalog.PrivateGo {
			return uiview.Capitalise(why) + " · add its releases with Add Your Own Tool…"
		}
		return uiview.Capitalise(why)
	}
	if r.Proof == catalog.ProofNone {
		return "No checksum from its author: only a hash mise recorded. Add it as your own tool and bento checks it another way. (" + why + ")"
	}
	return uiview.Capitalise(why) + ". Add it as your own tool to freeze the file you check."
}

func (u *SettingsView) addSuggestion(p *SpacePage, x repocheck.Finding) {
	st := &u.Settings.Win.Sp.tools
	f := p.D.Sandbox()
	switch x.Fix.Kind {
	case repocheck.FixFreeze:
		spec := x.Fix.Spec
		if spec == "" {
			spec = "latest"
		}
		delete(st.failed, x.Fix.Tool)
		st.jobs[x.Fix.Tool] = toolJob{name: x.Fix.Tool, backend: x.Fix.Backend, spec: spec, title: toolTitle(x.Fix.Tool), at: u.Now()}
	case repocheck.FixAddPackage:
		if !slices.Contains(f.Sb.Packages, x.Fix.Tool) {
			base := f.Sb.Packages
			if len(st.pkgJob) > 0 {
				base = st.pkgJob
			}
			if len(st.pkgJob) == 0 {
				st.pkgJobAt = u.Now()
			}
			st.pkgFailed, st.pkgJob = "", append(slices.Clone(base), x.Fix.Tool)
		}
	case repocheck.FixOwnTool:
		if p.D.SpaceTab() != uiview.SpaceTabImage {
			u.ShowSpacePage(p.Sp, uiview.SpaceTabImage)
		}
		u.openOwnSheet(p, x.Fix.Tool, ownRepoOf(x.Fix.Backend))
	}
}

func (u *SettingsView) toolSuggestions(gtx layout.Context, p *SpacePage) {
	f := p.D.Sandbox()
	files, ok := u.repoFilesOf(p.Sp)
	if !ok || !f.Sb.On() {
		return
	}
	repo := u.State().SpaceRepo(p.Sp.ID)
	dismissed := u.Live().Sandboxing.DismissedIn(repo)
	var found []repocheck.Finding
	quiet := repocheck.Quiet(repocheck.Check(files.For(u.repoAgentOf(p)), f.Sb), dismissed)
	inLanguages := map[string]bool{}
	for _, l := range repocheck.LanguagesOf(files, f.Sb, quiet) {
		for _, x := range l.Missing {
			inLanguages[x.ID] = true
		}
	}
	for _, x := range quiet {
		if inLanguages[x.ID] {
			continue
		}
		switch x.Fix.Kind {
		case repocheck.FixFreeze, repocheck.FixAddPackage, repocheck.FixOwnTool:
			if !x.OK {
				found = append(found, x)
			}
		}
	}
	if len(found) == 0 {
		return
	}
	var onePress []repocheck.Finding
	for _, x := range found {
		if x.Fix.Kind != repocheck.FixOwnTool {
			onePress = append(onePress, x)
		}
	}
	all := u.Settings.Win.Sp.Click("btn:tools-add-all")
	if all.Clicked(gtx) {
		for _, x := range onePress {
			u.addSuggestion(p, x)
		}
	}
	p.HeadingWith("tools-suggested", "Suggested from "+p.Sp.Name+"'s files", func(gtx layout.Context) layout.Dimensions {
		if len(onePress) < 2 {
			return layout.Dimensions{}
		}
		return u.SmallButton(gtx, all, "btn:tools-add-all", "Add All "+strconv.Itoa(len(onePress)), false)
	})
	for _, x := range found {
		p.InGroup(inGroupRow(func(gtx layout.Context) layout.Dimensions { return u.repoFindingRow(gtx, p, repo, x) }))
	}
}

func (u *SettingsView) addFromSearch(p *SpacePage, r catalog.Result, mac, own bool) {
	st := &u.Settings.Win.Sp.tools
	f := p.D.Sandbox()
	if r.Source == catalog.FromDebian {
		if mac || own || slices.Contains(f.Sb.Packages, r.Name) {
			return
		}
		st.pkgFailed, st.pkgJobAt = "", u.Now()
		st.pkgJob = append(slices.Clone(f.Sb.Packages), r.Name)
		return
	}
	spec := "latest"
	if t, ok := tools.Find(r.Name); ok && t.LTS != tools.NoLTS {
		spec = "lts"
	}
	if r.Spec != "" {
		spec = r.Spec
	}
	backend := r.Backend
	if r.Source == catalog.FromPicks && r.Title == "" {
		backend = ""
	}
	delete(st.failed, r.Name)
	st.jobs[r.Name] = toolJob{name: r.Name, backend: backend, spec: spec, title: resultTitle(r), at: u.Now()}
	for _, n := range broughtWith(r, f.Sb) {
		if _, busy := st.jobs[n]; busy {
			continue
		}
		need := "latest"
		if t, ok := tools.Find(n); ok && t.LTS != tools.NoLTS {
			need = "lts"
		}
		delete(st.failed, n)
		st.jobs[n] = toolJob{name: n, spec: need, title: toolTitle(n), at: u.Now()}
	}
}

func (u *SettingsView) betaTools(gtx layout.Context, p *SpacePage, ts tools.State, mac, own bool) {
	f := p.D.Sandbox()
	names := toolchainNames(f.Sb.Toolchains)
	allFrozen := len(names) > 0
	for _, name := range names {
		if _, ok := f.Sb.Frozen[name]; !ok {
			allFrozen = false
		}
	}
	p.HeadingWith("image-tools", "Tools", func(gtx layout.Context) layout.Dimensions {
		if !allFrozen {
			return layout.Dimensions{}
		}
		return u.Area("tools-frozen", u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "Frozen: every agent gets these exact files.").Layout)(gtx)
	})
	for _, name := range names {
		u.betaToolRow(gtx, p, name, ts, allFrozen)
	}
	u.toolsSearch(gtx, p, mac, own)
}

func (u *SettingsView) betaToolRow(gtx layout.Context, p *SpacePage, name string, ts tools.State, allFrozen bool) {
	f := p.D.Sandbox()
	w := &u.Settings.Win.Sp
	st := &w.image
	tst := &w.tools
	if st.seen == nil {
		st.seen, st.bad = map[string]string{}, map[string]string{}
	}
	ft, frozen := f.Sb.Frozen[name]
	ownTool := frozen && ft.Own != nil
	title := toolTitle(name)
	spec := f.Sb.Toolchains[name]
	id := "tool-spec:" + name
	ed := w.editor("field:" + id)
	if seen, ok := st.seen[name]; !ok || seen != spec {
		ed.SetText(spec)
		st.seen[name] = spec
	}
	backend := ""
	if frozen {
		backend = ft.Backend
	} else if e, ok := ts.Lock[name]; ok {
		backend = e.Backend
	}
	if _, pick := tools.Find(name); pick {
		backend = ""
	}
	typed := strings.TrimSpace(ed.Text())
	if typed != spec {
		if was, ok := tst.typedAt[name+"\x00"+typed]; !ok {
			tst.typedAt = map[string]time.Time{name + "\x00" + typed: gtx.Now}
		} else if gtx.Now.Sub(was) < 700*time.Millisecond {
			u.WakeAt(was.Add(700 * time.Millisecond))
		}
	}
	switch {
	case typed == spec:
		delete(st.bad, name)
	case typed == "":
		st.bad[name] = "Write a version, or Remove."
	default:
		if _, err := tools.ParseSpec(typed); err != nil {
			st.bad[name] = uiview.Capitalise(err.Error()) + "."
		} else {
			delete(st.bad, name)
			if j, ok := tst.jobs[name]; (!ok || j.spec != typed) && !ownTool && gtx.Now.Sub(tst.typedAt[name+"\x00"+typed]) >= 700*time.Millisecond {
				tst.jobs[name] = toolJob{name: name, backend: backend, spec: typed, title: title, changed: true, at: u.Now()}
			}
		}
	}
	shownSpec := spec
	if st.bad[name] == "" && typed != "" {
		shownSpec = typed
	}
	var listed VersionsRead
	if !ownTool {
		listed = u.ToolsSrc.ToolVersions(name, backend)
		if listed.Pending {
			u.WakeAt(gtx.Now.Add(300 * time.Millisecond))
		}
	}
	t, known := tools.Find(name)
	if !known {
		t = tools.RegistryTool(name)
	}
	reading := tools.Explain(t, shownSpec, listed.Listed)
	remove, source := w.Click("btn:tool-remove:"+name), w.Click("btn:tool-source:"+name)
	update, use := w.Click("btn:tool-update:"+name), w.Click("btn:tool-use:"+name)
	for _, c := range reading.Chips {
		if w.Click("btn:tool-chip:" + name + ":" + c.Spec).Clicked(gtx) {
			ed.SetText(c.Spec)
			tst.typedAt = map[string]time.Time{name + "\x00" + c.Spec: gtx.Now.Add(-time.Second)}
			tst.jobs[name] = toolJob{name: name, backend: backend, spec: c.Spec, title: title, changed: true, at: u.Now()}
		}
	}
	if use.Clicked(gtx) && reading.Use != "" {
		ed.SetText(reading.Use)
		tst.jobs[name] = toolJob{name: name, backend: backend, spec: reading.Use, title: title, changed: true, at: u.Now()}
	}
	if source.Clicked(gtx) && frozen {
		u.openSourcePanel(p, name, ft)
	}
	e, locked := ts.Lock[name]
	if update.Clicked(gtx) && locked && e.Newer != "" {
		if frozen && ft.Own != nil && !strings.HasPrefix(ft.Own.Source, "github:") {
			u.openPanel(&toolsPanel{kind: panelOwn, space: p.Sp.ID, own: ownSheetAt(p.Sp.ID, name, ft, e.Newer)})
		} else {
			u.openUpdatePanel(p, name, e)
		}
	}
	if remove.Clicked(gtx) {
		f.Sb.Toolchains = withTool(f.Sb.Toolchains, name, "")
		f.Sb.Frozen = withFrozen(f.Sb.Frozen, name, nil)
		delete(st.seen, name)
		delete(st.bad, name)
		delete(tst.jobs, name)
		u.Settings.Win.nextWhat = title + " taken out of " + p.Sp.Name + "'s tools and its frozen files, for " + whoOf(p.D.SaveFor().Project)
		return
	}
	_, resolving := tst.jobs[name]
	typing := typed != spec
	held := heldFrom(ts, name)
	stop, stopped := ts.Stops[name]
	stopped = stopped && !typing && !resolving
	var stopFix *core.StopFix
	if stopped {
		for i, fx := range stop.Fixes {
			if fx.Kind == core.FixFreeze || fx.Kind == core.FixSet && fx.Value != "" {
				stopFix = &stop.Fixes[i]
				break
			}
		}
	}
	fixStop := w.Click("btn:tool-stop-fix:" + name)
	if stopFix != nil && fixStop.Clicked(gtx) {
		fixed := strings.TrimPrefix(stopFix.Key, "tools.")
		tst.jobs[fixed] = toolJob{name: fixed, backend: stopFix.Backend, spec: stopFix.Value, title: toolTitle(fixed), changed: fixed == name, at: u.Now()}
	}
	if f.Sb.ToolUpdates[name] != "" && locked && e.Spec == spec && e.Version != "" && frozen && e.Version != ft.Version {
		frozen, reading.Today = false, e.Version
	}
	more := func(gtx layout.Context) layout.Dimensions {
		text, ink := todayWords(st.bad[name], tst.failed[name], held, resolving, frozen, allFrozen, ft, reading, typing)
		problem := ink != theme.TextDim && ink != theme.Text
		var children []layout.FlexChild
		line := ""
		lineInk := theme.TextDim
		switch {
		case problem:
			line, lineInk = text, theme.Danger
		case stopped:
			line, lineInk = stop.Title+": agents of "+p.Sp.Name+" can't start", theme.Danger
		case f.Sb.ToolUpdates[name] != "":
			line, lineInk = toolUpdatesLine(title, f.Sb.ToolUpdates[name]), uiview.SbAmber()
		case ownTool:
			line = lowerAfterYour(ownWords(ft))
		case reading.Missing != "":
			line, lineInk = reading.Missing, theme.Text
		default:
			line = reading.Line
		}
		if line != "" {
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
					layout.Rigid(u.Area("tool-line:"+name, u.NoteColour(line, lineInk))),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if problem || !stopped || stopFix == nil {
							return layout.Dimensions{}
						}
						return layout.Inset{Left: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return u.moreLink(gtx, fixStop, "btn:tool-stop-fix:"+name, stopFix.Label)
						})
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if problem || stopped || ownTool || reading.Use == "" {
							return layout.Dimensions{}
						}
						return layout.Inset{Left: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return u.moreLink(gtx, use, "btn:tool-use:"+name, "Use "+reading.Use)
						})
					}),
				)
			}))
		}
		if gtx.Source.Focused(ed) && len(reading.Chips) > 0 {
			if len(children) > 0 {
				children = append(children, kit.Vspace(6))
			}
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				var cs []layout.FlexChild
				for _, c := range reading.Chips {
					cid := "btn:tool-chip:" + name + ":" + c.Spec
					cs = append(cs, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Right: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return u.SmallButton(gtx, w.Click(cid), cid, c.Label, false)
						})
					}))
				}
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, cs...)
			}))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	}
	newer := ""
	if locked && e.Newer != "" {
		newer = e.Newer
	}
	here := !frozen && locked && e.Version != "" && e.Spec == spec && !p.D.IsDraft()
	key := "tools." + name
	p.Row(uiview.SetRow{Key: key, Id: key, Label: title, More: more,
		Tag: u.betaToolWord(p, key, name, title, frozen, here, ft),
		Control: func(gtx layout.Context) layout.Dimensions {
			text, ink := todayWords(st.bad[name], tst.failed[name], held, resolving, frozen, allFrozen, ft, reading, typing)
			if ink != theme.TextDim && ink != theme.Text || stopped {
				text = ""
			}
			return u.toolControlToday(gtx, name, id, ed, text, newer, update, ownTool, spec)
		}})
}

func (u *SettingsView) betaToolWord(p *SpacePage, key, name, title string, frozen, here bool, ft core.FrozenTool) layout.Widget {
	return u.toolWord(p, key, func() []menus.MenuItem {
		f := p.D.Sandbox()
		w := &u.Settings.Win.Sp
		var out []menus.MenuItem
		switch {
		case frozen:
			out = append(out, menus.MenuItem{Id: "btn:tool-source:" + name, Label: "Source…", Line: toolSourceLine(name, frozen, ft), Action: func() { u.openSourcePanel(p, name, ft) }})
		case here:
			out = append(out, menus.MenuItem{Id: "btn:tool-write-frozen:" + name, Label: "Write to space.yml", Line: "Shares these frozen files with teammates on your next commit.", Action: func() {
				u.ToolsSrc.WriteFrozen(p.Sp.ID, name)
				u.Settings.Win.nextWhat = "This Mac's files of " + title + " written to " + spacefile.SharedName
			}})
		default:
			out = append(out, menus.MenuItem{Id: "tool-source-line:" + name, Label: toolSourceLine(name, frozen, ft), Disabled: true})
		}
		out = append(out, u.toolUpdateItems(p, name, title, f.Sb.Toolchains[name], f.Sb.ToolUpdates[name], frozen && ft.Own != nil)...)
		return append(out, menus.MenuItem{Id: "btn:tool-remove:" + name, Label: "Remove", Line: "Removes " + title + " and its frozen files from " + p.Sp.Name, Action: func() {
			f.Sb.Toolchains = withTool(f.Sb.Toolchains, name, "")
			f.Sb.Frozen = withFrozen(f.Sb.Frozen, name, nil)
			delete(w.image.seen, name)
			delete(w.image.bad, name)
			delete(w.tools.jobs, name)
			u.Settings.Win.nextWhat = title + " taken out of " + p.Sp.Name + "'s tools and its frozen files, for " + whoOf(p.D.SaveFor().Project) + "."
		}})
	})
}

func todayWords(bad, failed, held string, resolving, frozen, allFrozen bool, ft core.FrozenTool, r tools.Reading, typing bool) (string, kit.Colour) {
	switch {
	case bad != "":
		return bad, SbRed()
	case resolving:
		return "Resolving and freezing…", theme.TextDim
	case failed != "":
		return "Couldn't freeze it: " + failed, SbRed()
	case typing && r.Today != "":
		return "→ " + r.Today + ", waiting to freeze", theme.TextDim
	case held != "":
		return "→ " + held + " until you answer", theme.Text
	case frozen && ft.Version == ft.For && allFrozen:
		return "", theme.Text
	case frozen && ft.Version == ft.For:
		return "Frozen", theme.TextDim
	case frozen && allFrozen:
		return "→ " + ft.Version, theme.Text
	case frozen:
		return "→ " + ft.Version + ", frozen", theme.Text
	case r.Today != "":
		return "→ " + r.Today + " today, frozen on this Mac", theme.Text
	}
	return "Resolved at the next agent's start", theme.TextDim
}

func heldFrom(ts tools.State, name string) string {
	for _, h := range ts.Held {
		if h.Tool == name {
			return h.From
		}
	}
	return ""
}

func ownWords(ft core.FrozenTool) string {
	o := ft.Own
	from := o.Source
	if repo, ok := strings.CutPrefix(from, "github:"); ok {
		from = "GitHub release " + repo
	} else {
		from = "a file's address · " + hostOfURL(firstURL(ft))
	}
	words := "Your own tool · " + from
	if o.BinPath != "" {
		words += " · " + o.BinPath + " on PATH"
	}
	if o.AlsoAt != "" {
		words += " · also at " + o.AlsoAt
	}
	return words
}

func firstURL(ft core.FrozenTool) string {
	for _, p := range tools.Platforms {
		if f, ok := ft.Files[string(p)]; ok {
			return f.URL
		}
	}
	return ""
}

func hostOfURL(raw string) string {
	rest := raw
	if i := strings.Index(rest, "://"); i >= 0 {
		rest = rest[i+3:]
	}
	if i := strings.IndexAny(rest, "/?#"); i >= 0 {
		rest = rest[:i]
	}
	return rest
}

func toolSourceLine(name string, frozen bool, ft core.FrozenTool) string {
	from := "bento's pick"
	if _, pick := tools.Find(name); !pick {
		from = "mise's registry"
		if ft.Backend != "" && ft.Own == nil {
			from += " · " + ft.Backend
		}
	}
	if frozen && ft.Own != nil {
		from = "your own tool"
	}
	if !frozen || len(ft.Files) == 0 {
		return from + " · no hashes in space.yml yet"
	}
	return from + " · sha256 for " + platformsWord(len(ft.Files)) + " in space.yml"
}

func platformsWord(n int) string {
	if n == 1 {
		return "1 platform"
	}
	return strconv.Itoa(n) + " platforms"
}

func (u *SettingsView) betaPackages(gtx layout.Context, p *SpacePage, mac, own bool) {
	f := p.D.Sandbox()
	w := &u.Settings.Win.Sp
	st := &w.tools
	grey := ""
	switch {
	case mac:
		grey = "The Mac sandbox runs on macOS: apt packages have no place there. They apply again in Docker or the Private VM."
	case own:
		grey = "Your Dockerfile installs what its image needs: packages are a layer on bento's image only."
	}
	p.Heading("image-packages", "Debian packages", "")
	fp := f.Sb.FrozenPackages
	controls := u.packageControls(f.Sb.Packages)
	press := func(gtx layout.Context, c pkgControls) {
		name := c.name
		if c.remove.Clicked(gtx) && grey == "" {
			f.Sb.Packages = slices.DeleteFunc(slices.Clone(f.Sb.Packages), func(x string) bool { return x == name })
			if len(f.Sb.Packages) == 0 {
				f.Sb.Packages = nil
			}
			f.Sb.FrozenPackages = withoutPackage(f.Sb.FrozenPackages, name, f.Sb.Packages)
			u.Settings.Win.nextWhat = name + " taken out of " + p.Sp.Name + "'s packages, for " + whoOf(p.D.SaveFor().Project) + "."
		}
		if c.source.Clicked(gtx) && fp != nil {
			if pk, ok := fp.Packages[name]; ok {
				u.openPackagePanel(p, name, fp.Snapshot, pk)
			}
		}
	}
	line := ""
	switch {
	case grey != "":
	case len(st.pkgJob) > 0:
		line = "Freezing " + st.pkgJob[len(st.pkgJob)-1] + " with the others at Debian's archive of today…"
	case fp != nil && len(f.Sb.Packages) > 0:
		line = "Frozen at Debian's archive of " + snapshotDay(fp.Snapshot) + ": every build gets these exact files."
	case len(f.Sb.Packages) > 0:
		line = "Not frozen yet: built from today's archive."
	}
	extra := func() []menus.MenuItem {
		var out []menus.MenuItem
		if fp == nil {
			return nil
		}
		for _, c := range controls {
			pk, ok := fp.Packages[c.name]
			if !ok {
				continue
			}
			name := c.name
			out = append(out, menus.MenuItem{Id: c.sourceID, Label: "Source of " + name + "…", Line: pk.Version, Action: func() { u.openPackagePanel(p, name, fp.Snapshot, pk) }})
		}
		return out
	}
	p.Row(uiview.SetRow{Key: "packages", Keys: []string{"frozen-packages"}, Label: "Packages", Grey: grey, Help: line,
		Tag: u.toolWord(p, "packages", extra),
		Control: func(gtx layout.Context) layout.Dimensions {
			var load kit.Load
			if grey == "" && len(st.pkgJob) > 0 {
				load = kit.Load{What: "Debian's snapshot archive is freezing " + st.pkgJob[len(st.pkgJob)-1] + " with the others", Op: "tools/freeze-packages", Since: st.pkgJobAt}
			}
			return u.UnderLoad(gtx, "packages-freezing-wait", load, layout.Inset{}, func(gtx layout.Context) layout.Dimensions {
				if len(f.Sb.Packages) == 0 {
					return u.PlainValue("None: add one with Add a tool", true)(gtx)
				}
				for _, c := range controls {
					press(gtx, c)
				}
				if grey != "" {
					gtx = gtx.Disabled()
				}
				return u.packageChips(gtx, controls)
			})
		}})
}

func withoutPackage(fp *core.FrozenPackages, name string, left []string) *core.FrozenPackages {
	if fp == nil || len(left) == 0 {
		return nil
	}
	out := &core.FrozenPackages{Snapshot: fp.Snapshot, Packages: map[string]core.FrozenPackage{}}
	for k, v := range fp.Packages {
		if k != name {
			out.Packages[k] = v
		}
	}
	return out
}

func teamFilePath(sp core.Space) string {
	return filepath.Join(sp.Path, spacefile.Project.Rel())
}

func frozenSummary(sb core.Sandbox) (things, files int) {
	for _, ft := range sb.Frozen {
		things++
		files += len(ft.Files)
	}
	if sb.FrozenPackages != nil {
		for _, pk := range sb.FrozenPackages.Packages {
			things++
			files += len(pk.SHA256)
		}
	}
	return things, files
}

func thingsWord(n int) string {
	if n == 1 {
		return "1 tool or package"
	}
	return strconv.Itoa(n) + " tools and packages"
}

func chipHash(sum string) string {
	sum = strings.TrimPrefix(sum, "sha256:")
	if len(sum) > 8 {
		return sum[:8]
	}
	return sum
}

func fullHash(sum string) string { return strings.TrimPrefix(sum, "sha256:") }

func ellipsisHash(sum string) string {
	sum = fullHash(sum)
	if len(sum) < 20 {
		return sum
	}
	return sum[:8] + "…" + sum[len(sum)-6:]
}

func (u *SettingsView) showSpaceFileChange(sp core.Space) {
	if wt, ok := spaceMainCheckout(sp); ok && u.Changes() != nil {
		if ch, read := u.Changes().Changes(wt.ID); read {
			for _, fl := range ch.Files {
				if fl.Path == spacefile.Project.Rel() {
					u.CloseDialog()
					if SettingsWindow(u.ShownDialog().Kind()) {
						return
					}
					u.Sink().Push(core.SelectChange{WorktreeID: wt.ID, Path: fl.Path, Open: true})
					return
				}
			}
		}
	}
	u.OpenInBento(teamFilePath(sp), 0)
}

func toolUpdatesLine(title, mode string) string {
	when := "3 days after each comes out"
	if mode == core.ToolUpdatesAtOnce {
		when = "the day each comes out"
	}
	return "Updates by itself: bento installs new releases of " + title + " without asking, " + when
}

func (u *SettingsView) toolUpdateItems(p *SpacePage, name, title, spec, mode string, own bool) []menus.MenuItem {
	team := p.D.SaveFor().Project
	key := "tool-updates." + name
	why := ""
	parsed, _ := tools.ParseSpec(spec)
	_, pick := tools.Find(name)
	switch {
	case parsed.Kind == tools.Exact:
		why = "its version is " + spec + " exactly: write latest or " + tools.LineOf(name, spec) + " to let it move"
	case own:
		why = "its files come from a source of your own: Update on its row takes a newer one"
	}
	set := func(m string) func() {
		return func() {
			if m == "" {
				u.Sink().Push(core.RemoveSpaceSetting{SpaceID: p.Sp.ID, Key: key, Team: team})
				u.Settings.Win.nextWhat = title + " asks before each update again, for " + whoOf(team)
				return
			}
			if pick || tools.IsNpm(name) {
				f := p.D.Sandbox()
				f.Sb.Frozen = withFrozen(f.Sb.Frozen, name, nil)
			}
			u.Sink().Push(core.WriteSpaceSetting{SpaceID: p.Sp.ID, Key: key, Text: m, Team: team})
			u.Settings.Win.nextWhat = title + " updates by itself in " + p.Sp.Name + ", for " + whoOf(team)
		}
	}
	scope := "Every agent of " + p.Sp.Name + ", from its next start, until you choose Ask Before Each Update here. "
	items := []menus.MenuItem{
		{Id: "btn:tool-updates-ask:" + name, Label: "Ask Before Each Update", Radio: true, Ticked: mode == "",
			Line: "Offers newer releases 3 days after release; frozen files stay in space.yml.", Action: set("")},
		{Id: "btn:tool-updates-wait:" + name, Label: "Update by Itself, 3 Days After a Release", Radio: true, Ticked: mode == core.ToolUpdatesAfterWait, Caution: true,
			Line: scope + oswords.Say("Only uses releases from its current source; each Mac keeps its own hashes, and updates appear in Settings › History."), Action: set(core.ToolUpdatesAfterWait)},
		{Id: "btn:tool-updates-now:" + name, Label: "Update by Itself, at Once", Radio: true, Ticked: mode == core.ToolUpdatesAtOnce, Caution: true,
			Line: scope + "Updates the same day a release comes out (earlier exposure to bad releases).", Action: set(core.ToolUpdatesAtOnce)},
	}
	if why != "" {
		for i := 1; i < len(items); i++ {
			items[i].Disabled, items[i].Line = true, why
		}
	}
	return items
}

func (u *SettingsView) OpenSpaceToolSearch(spaceID core.ID, query string) {
	sp, ok := u.State().Space(spaceID)
	if !ok {
		return
	}
	u.OpenSpaceSettingsOn(sp, uiview.SpaceTabImage)
	if d := u.ShownDialog(); d.Kind() != uiview.DialogSpaceSettings || d.Target() != spaceID {
		return
	}
	u.Settings.Win.Sp.tools.search.SetText(query)
}
