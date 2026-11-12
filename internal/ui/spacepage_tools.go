package ui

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
	"github.com/ThreeDotsLabs/bento/internal/repocheck"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/catalog"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/tools"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type toolsState struct {
	search     widget.Editor
	jobs       map[string]toolJob
	pkgJob     []string
	failed     map[string]string
	pkgFailed  string
	typedAt    map[string]time.Time
	added      map[core.ID][]string
	panel      *toolsPanel
	pkgRowsOf  *core.FrozenPackages
	pkgRows    []*frozenRow
	frozen     frozenRows
	frozenOpen *widget.Clickable
	pkgIDsOf   []string
	pkgIDs     []pkgControls
}

type pkgControls struct {
	name, removeID, sourceID string
	remove, source           *widget.Clickable
}

func (u *UI) packageControls(list []string) []pkgControls {
	st := &u.settings.win.sp.tools
	if len(list) == len(st.pkgIDsOf) && (len(list) == 0 || &list[0] == &st.pkgIDsOf[0]) {
		return st.pkgIDs
	}
	w := &u.settings.win.sp
	st.pkgIDsOf, st.pkgIDs = list, make([]pkgControls, len(list))
	for i, name := range list {
		c := pkgControls{name: name, removeID: "btn:package-remove:" + name, sourceID: "btn:package-source:" + name}
		c.remove, c.source = w.click(c.removeID), w.click(c.sourceID)
		st.pkgIDs[i] = c
	}
	return st.pkgIDs
}

type toolJob struct {
	name, backend, spec, title string
	changed                    bool
}

func (u *UI) toolsOn() bool { return u.beta(core.BetaTools) && u.toolsSrc != nil }

func (u *UI) toolsInit(p *spacePage) {
	st := &u.settings.win.sp.tools
	if st.jobs == nil {
		st.jobs, st.failed, st.typedAt, st.added = map[string]toolJob{}, map[string]string{}, map[string]time.Time{}, map[core.ID][]string{}
	}
	if st.panel != nil && st.panel.space != p.sp.ID {
		st.panel = nil
	}
}

func (u *UI) toolsJobs(gtx layout.Context, p *spacePage) {
	f := &p.d.sandbox
	st := &u.settings.win.sp.tools
	src := u.toolsSrc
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
		f.sb.Toolchains = withTool(f.sb.Toolchains, name, j.spec)
		ft := res.Frozen
		f.sb.Frozen = withFrozen(f.sb.Frozen, name, &ft)
		what := j.title + " " + j.spec + " added"
		if j.changed {
			what = j.title + " " + j.spec
		}
		words := what + ", frozen at " + ft.Version + " with " + filesWord(len(ft.Files))
		u.settings.win.nextWhat = words + ", for " + whoOf(p.d.saveFor.project)
		st.added[p.sp.ID] = append(st.added[p.sp.ID], j.title+" "+ft.Version+" "+map[bool]string{true: "changed", false: "added"}[j.changed])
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
			f.sb.Packages = slices.Clone(names)
			f.sb.FrozenPackages = res.Frozen
			what := added + " added to " + p.sp.Name + "'s Debian packages, frozen at " + snapshotDay(res.Frozen.Snapshot)
			if len(res.Changed) > 0 {
				what += "; with the newer snapshot " + strings.Join(res.Changed, ", ")
			}
			u.settings.win.nextWhat = what + ", for " + whoOf(p.d.saveFor.project)
			st.added[p.sp.ID] = append(st.added[p.sp.ID], added+" added")
		}
	}
	if waiting {
		u.wakeAt(gtx.Now.Add(200 * time.Millisecond))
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
	return name
}

func (u *UI) toolsBars(gtx layout.Context, p *spacePage, ts tools.State) {
	f := &p.d.sandbox
	w := &u.settings.win.sp
	for _, h := range ts.Held {
		id := "tools-held:" + h.Tool
		look := w.click("btn:tools-held-look:" + h.Tool)
		if look.Clicked(gtx) {
			u.openHeldPanel(p, h)
		}
		text := "Trust lowered, waiting for you: " + toolTitle(h.Tool) + " " + h.From + " → " + h.To + ": " + h.Why + ". Your agents keep " + h.From + " until you look."
		p.add(10, u.toolsBar(id, text, sbRed(), func(gtx layout.Context) layout.Dimensions {
			return u.smallButton(gtx, look, "btn:tools-held-look:"+h.Tool, "Look at It", true)
		}))
	}
	for _, m := range ts.Moved {
		id := "tools-moved:" + m.Tool
		look := w.click("btn:tools-moved-look:" + m.Tool)
		if look.Clicked(gtx) {
			u.openMovedPanel(p, m)
		}
		by := ""
		if m.By != "" {
			by = " (" + m.By + ")"
		}
		text := "From the team: " + toolTitle(m.Tool) + " " + m.Was.Version + " → " + m.To + ", by a commit" + by + ". Same releaser and host: new agents get " + m.To + "."
		p.add(10, u.toolsBar(id, text, theme.TextDim, func(gtx layout.Context) layout.Dimensions {
			return u.smallButton(gtx, look, "btn:tools-moved-look:"+m.Tool, "Look at It", false)
		}))
	}
	var unfrozen []string
	for _, name := range toolchainNames(f.sb.Toolchains) {
		e, locked := ts.Lock[name]
		ft, frozen := f.sb.Frozen[name]
		if locked && e.Version != "" && e.Spec == f.sb.Toolchains[name] && (!frozen || ft.For != e.Spec) {
			unfrozen = append(unfrozen, toolTitle(name)+" "+e.Version)
		}
	}
	if len(unfrozen) > 0 && !p.d.isDraft() {
		write := w.click("btn:tools-write-frozen")
		if write.Clicked(gtx) {
			u.toolsSrc.WriteFrozen(p.sp.ID)
			u.settings.win.nextWhat = "This Mac's files of " + strings.Join(unfrozen, ", ") + " written to " + spacefile.SharedName
		}
		text := "Hashes aren't in space.yml yet: " + strings.Join(unfrozen, ", ") + " come from this Mac's lock; teammates may get other files until they're written. Starts work as before meanwhile."
		p.add(10, u.toolsBar("tools-unfrozen", text, sbAmber(), func(gtx layout.Context) layout.Dimensions {
			return u.nowButton(gtx, write, "btn:tools-write-frozen", "Write Them")
		}))
	}
}

func (u *UI) toolsBar(id, text string, ink colour, action layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return u.area(id, func(gtx layout.Context) layout.Dimensions {
			return u.box(gtx, ink, theme.Popup, func(gtx layout.Context) layout.Dimensions {
				return layout.UniformInset(10).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							l := u.label(theme.FontUI, theme.TextSizeNote, theme.Text, text)
							l.MaxLines = 0
							return l.Layout(gtx)
						}),
						hspace(12),
						layout.Rigid(action),
					)
				})
			})
		})(gtx)
	}
}

func (u *UI) toolsSearch(gtx layout.Context, p *spacePage, mac, own bool) {
	w := &u.settings.win.sp
	st := &w.tools
	f := &p.d.sandbox
	st.search.SingleLine = true
	for {
		if _, ok := st.search.Update(gtx); !ok {
			break
		}
	}
	ownBtn := w.click("btn:own-tool")
	if ownBtn.Clicked(gtx) {
		u.openOwnSheet(p, "", "")
	}
	q := strings.TrimSpace(st.search.Text())
	var res ToolSearch
	if q != "" {
		res = u.toolsSrc.SearchTools(q)
		if res.Pending {
			u.wakeAt(gtx.Now.Add(150 * time.Millisecond))
		}
	}
	for _, g := range res.Groups {
		for _, r := range g.Results {
			if w.click("btn:tools-add:"+r.Name).Clicked(gtx) && r.Greyed == "" {
				u.addFromSearch(p, r, mac, own)
			}
			if w.click("btn:tools-add-own:" + r.Name).Clicked(gtx) {
				u.openOwnSheet(p, r.Name, ownRepoOf(r.Backend))
			}
		}
	}
	p.add(14, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return u.githubField(gtx, "field:tools-search", &st.search, "Add a tool or a package: task, chromium, postgresql-client")
			}),
			hspace(10),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.button(gtx, ownBtn, "btn:own-tool", "Add Your Own Tool…", false)
			}),
		)
	}, "tools.search")
	if q == "" {
		return
	}
	p.add(6, u.rowBox(func(gtx layout.Context) layout.Dimensions {
		return layout.UniformInset(10).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return u.toolResults(gtx, p, res, mac, own, f.sb)
		})
	}))
}

func ownRepoOf(backend string) string {
	_, rest, ok := strings.Cut(backend, ":")
	if !ok || strings.Count(rest, "/") != 1 {
		return ""
	}
	return rest
}

func (u *UI) toolResults(gtx layout.Context, p *spacePage, res ToolSearch, mac, own bool, sb core.Sandbox) layout.Dimensions {
	w := &u.settings.win.sp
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
			rows = append(rows, vspace(10))
		}
		rows = append(rows, layout.Rigid(u.area("tools-group:"+groupID(g.Source), func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
				layout.Flexed(1, u.label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, heading).Layout),
				layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, who).Layout),
			)
		})))
		if g.Note != "" {
			rows = append(rows, vspace(4), layout.Rigid(u.noteColour(g.Note, theme.TextDim)))
		}
		for _, r := range g.Results {
			shown++
			rows = append(rows, vspace(6), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.searchResult(gtx, p, r, mac, own, sb)
			}))
		}
		if g.More > 0 {
			rows = append(rows, vspace(4), layout.Rigid(u.noteColour(strconv.Itoa(g.More)+" more match: type more of the name", theme.TextDim)))
		}
	}
	if res.Err != "" {
		rows = append(rows, layout.Rigid(u.area("tools-search-err", u.noteColour("The search didn't answer: "+res.Err, sbRed()))))
	}
	if st.pkgFailed != "" {
		rows = append(rows, vspace(6), layout.Rigid(u.area("tools-package-failed", u.noteColour(st.pkgFailed, sbRed()))))
	}
	if shown == 0 && res.Err == "" {
		text := "Nothing in bento's picks, mise's registry or Debian 13 is called " + res.Query + "."
		if res.Pending || res.Query == "" {
			text = "Searching…"
		}
		rows = append(rows, layout.Rigid(u.area("tools-search-none", u.noteColour(text, theme.TextDim))))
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

func (u *UI) searchResult(gtx layout.Context, p *spacePage, r catalog.Result, mac, own bool, sb core.Sandbox) layout.Dimensions {
	w := &u.settings.win.sp
	st := &w.tools
	f := &p.d.sandbox
	about := r.About
	if r.Trap != "" {
		about += " · " + r.Trap
	}
	if len(r.Checks) > 0 && r.Greyed == "" {
		about += " · " + strings.Join(r.Checks, ", ")
	}
	_, inTools := f.sb.Toolchains[r.Name]
	have := inTools && r.Source != catalog.FromDebian || r.Source == catalog.FromDebian && slices.Contains(f.sb.Packages, r.Name)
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
	return u.area("tools-result:"+r.Name, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				children := []layout.FlexChild{
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
							layout.Rigid(u.label(theme.FontUIBold, theme.TextSize, nameInk, r.Name).Layout),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								if r.Backend == "" {
									return layout.Dimensions{}
								}
								return layout.Inset{Left: 8}.Layout(gtx, u.label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, r.Backend).Layout)
							}),
						)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						l := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, about)
						l.MaxLines = 2
						return u.area("tools-about:"+r.Name, l.Layout)(gtx)
					}),
				}
				if greyed != "" {
					children = append(children, layout.Rigid(u.area("tools-greyed:"+r.Name, u.noteColour(greyedWords(r, greyed), sbAmber()))))
				}
				if why := st.failed[r.Name]; why != "" {
					children = append(children, layout.Rigid(u.area("tools-failed:"+r.Name, u.noteColour("Couldn't add it: "+why, sbRed()))))
				}
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
			}),
			hspace(10),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				switch {
				case have:
					return u.area("tools-have:"+r.Name, u.label(theme.FontUIMedium, theme.TextSizeSmall, sbGreen(), "Added").Layout)(gtx)
				case busy:
					return u.area("tools-adding:"+r.Name, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(u.loader(theme.TextDim, loaderSmall)),
							hspace(6),
							layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Freezing…").Layout),
						)
					})(gtx)
				case greyed != "" && r.Source == catalog.FromDebian:
					return u.disabledSmallButton(gtx, "btn:tools-add:"+r.Name, "Add")
				case greyed != "":
					return u.smallButton(gtx, w.click("btn:tools-add-own:"+r.Name), "btn:tools-add-own:"+r.Name, "Add as Your Own…", false)
				}
				return u.smallButton(gtx, w.click("btn:tools-add:"+r.Name), "btn:tools-add:"+r.Name, "Add", false)
			}),
		)
	})(gtx)
}

func greyedWords(r catalog.Result, why string) string {
	if r.Source == catalog.FromDebian {
		return why
	}
	if r.Proof == catalog.ProofNone {
		return "No checksum from its author: only a hash mise recorded. Add it as your own tool and bento checks it another way. (" + why + ")"
	}
	return capitalise(why) + ". Add it as your own tool to freeze the file you check."
}

func (u *UI) addSuggestion(p *spacePage, x repocheck.Finding) {
	st := &u.settings.win.sp.tools
	f := &p.d.sandbox
	switch x.Fix.Kind {
	case repocheck.FixFreeze:
		spec := x.Fix.Spec
		if spec == "" {
			spec = "latest"
		}
		delete(st.failed, x.Fix.Tool)
		st.jobs[x.Fix.Tool] = toolJob{name: x.Fix.Tool, backend: x.Fix.Backend, spec: spec, title: toolTitle(x.Fix.Tool)}
	case repocheck.FixAddPackage:
		if !slices.Contains(f.sb.Packages, x.Fix.Tool) {
			base := f.sb.Packages
			if len(st.pkgJob) > 0 {
				base = st.pkgJob
			}
			st.pkgFailed, st.pkgJob = "", append(slices.Clone(base), x.Fix.Tool)
		}
	case repocheck.FixOwnTool:
		if p.d.spaceTab != spaceTabImage {
			u.showSpacePage(p.sp, spaceTabImage)
		}
		u.openOwnSheet(p, x.Fix.Tool, ownRepoOf(x.Fix.Backend))
	}
}

func (u *UI) toolSuggestions(gtx layout.Context, p *spacePage) {
	f := &p.d.sandbox
	files, ok := u.repoFilesOf(p.sp)
	if !ok || !f.sb.On() {
		return
	}
	repo := u.state.SpaceRepo(p.sp.ID)
	dismissed := u.live().Sandboxing.DismissedIn(repo)
	var found []repocheck.Finding
	for _, x := range repocheck.Quiet(repocheck.Check(files, f.sb), dismissed) {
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
	all := u.settings.win.sp.click("btn:tools-add-all")
	if all.Clicked(gtx) {
		for _, x := range onePress {
			u.addSuggestion(p, x)
		}
	}
	p.heading("tools-suggested", "Suggested from "+p.sp.Name+"'s files", "from files git tracks: what its scripts and docs run")
	for _, x := range found {
		p.add(0, func(gtx layout.Context) layout.Dimensions { return u.repoFindingRow(gtx, p, repo, x) })
	}
	if len(onePress) > 1 {
		p.add(6, func(gtx layout.Context) layout.Dimensions {
			return layout.E.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.button(gtx, all, "btn:tools-add-all", "Add All "+strconv.Itoa(len(onePress)), true)
			})
		})
	}
}

func (u *UI) addFromSearch(p *spacePage, r catalog.Result, mac, own bool) {
	st := &u.settings.win.sp.tools
	f := &p.d.sandbox
	if r.Source == catalog.FromDebian {
		if mac || own || slices.Contains(f.sb.Packages, r.Name) {
			return
		}
		st.pkgFailed = ""
		st.pkgJob = append(slices.Clone(f.sb.Packages), r.Name)
		return
	}
	spec := "latest"
	if t, ok := tools.Find(r.Name); ok && t.LTS != tools.NoLTS {
		spec = "lts"
	}
	backend := r.Backend
	if r.Source == catalog.FromPicks {
		backend = ""
	}
	delete(st.failed, r.Name)
	st.jobs[r.Name] = toolJob{name: r.Name, backend: backend, spec: spec, title: toolTitle(r.Name)}
}

func (u *UI) betaTools(gtx layout.Context, p *spacePage, ts tools.State, mac bool) {
	f := &p.d.sandbox
	sub := "bento's picks and mise's registry · mise · " + tools.StoreDir + ", read-only, shared by every space"
	if mac {
		sub = "bento's picks and mise's registry · ~/Library/Caches/bento/tools · the same files as in Docker"
	}
	p.heading("image-tools", "Tools", sub)
	names := toolchainNames(f.sb.Toolchains)
	if len(names) == 0 {
		p.text("tools-none", "No tools yet: search for one above, or add your own.")
	}
	for _, name := range names {
		u.betaToolRow(gtx, p, name, ts)
	}
}

func (u *UI) betaToolRow(gtx layout.Context, p *spacePage, name string, ts tools.State) {
	f := &p.d.sandbox
	w := &u.settings.win.sp
	st := &w.image
	tst := &w.tools
	if st.seen == nil {
		st.seen, st.bad = map[string]string{}, map[string]string{}
	}
	ft, frozen := f.sb.Frozen[name]
	ownTool := frozen && ft.Own != nil
	title := toolTitle(name)
	spec := f.sb.Toolchains[name]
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
	if was, ok := tst.typedAt[name+"\x00"+typed]; !ok {
		tst.typedAt = map[string]time.Time{name + "\x00" + typed: gtx.Now}
	} else if typed != spec && gtx.Now.Sub(was) < 700*time.Millisecond {
		u.wakeAt(was.Add(700 * time.Millisecond))
	}
	switch {
	case typed == spec:
		delete(st.bad, name)
	case typed == "":
		st.bad[name] = "Write a version, or Remove."
	default:
		if _, err := tools.ParseSpec(typed); err != nil {
			st.bad[name] = capitalise(err.Error()) + "."
		} else {
			delete(st.bad, name)
			if j, ok := tst.jobs[name]; (!ok || j.spec != typed) && !ownTool && gtx.Now.Sub(tst.typedAt[name+"\x00"+typed]) >= 700*time.Millisecond {
				tst.jobs[name] = toolJob{name: name, backend: backend, spec: typed, title: title, changed: true}
			}
		}
	}
	shownSpec := spec
	if st.bad[name] == "" && typed != "" {
		shownSpec = typed
	}
	var listed VersionsRead
	if !ownTool {
		listed = u.toolsSrc.ToolVersions(name, backend)
		if listed.Pending {
			u.wakeAt(gtx.Now.Add(300 * time.Millisecond))
		}
	}
	t, known := tools.Find(name)
	if !known {
		t = tools.RegistryTool(name)
	}
	reading := tools.Explain(t, shownSpec, listed.Listed)
	remove, source := w.click("btn:tool-remove:"+name), w.click("btn:tool-source:"+name)
	update, use := w.click("btn:tool-update:"+name), w.click("btn:tool-use:"+name)
	for _, c := range reading.Chips {
		if w.click("btn:tool-chip:" + name + ":" + c.Spec).Clicked(gtx) {
			ed.SetText(c.Spec)
			tst.typedAt = map[string]time.Time{name + "\x00" + c.Spec: gtx.Now.Add(-time.Second)}
			tst.jobs[name] = toolJob{name: name, backend: backend, spec: c.Spec, title: title, changed: true}
		}
	}
	if use.Clicked(gtx) && reading.Use != "" {
		ed.SetText(reading.Use)
		tst.jobs[name] = toolJob{name: name, backend: backend, spec: reading.Use, title: title, changed: true}
	}
	if source.Clicked(gtx) && frozen {
		u.openSourcePanel(p, name, ft)
	}
	e, locked := ts.Lock[name]
	if update.Clicked(gtx) && locked && e.Newer != "" {
		if frozen && ft.Own != nil && !strings.HasPrefix(ft.Own.Source, "github:") {
			u.openPanel(&toolsPanel{kind: panelOwn, space: p.sp.ID, own: ownSheetAt(p.sp.ID, name, ft, e.Newer)})
		} else {
			u.openUpdatePanel(p, name, e)
		}
	}
	if remove.Clicked(gtx) {
		f.sb.Toolchains = withTool(f.sb.Toolchains, name, "")
		f.sb.Frozen = withFrozen(f.sb.Frozen, name, nil)
		delete(st.seen, name)
		delete(st.bad, name)
		delete(tst.jobs, name)
		u.settings.win.nextWhat = title + " taken out of " + p.sp.Name + "'s tools and its frozen files, for " + whoOf(p.d.saveFor.project)
		return
	}
	_, resolving := tst.jobs[name]
	focused := gtx.Source.Focused(ed)
	p.row(setRow{key: "tools." + name, id: "tools." + name, label: title, control: func(gtx layout.Context) layout.Dimensions {
		var children []layout.FlexChild
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X, gtx.Constraints.Max.X = gtx.Dp(toolSpecWidth), gtx.Dp(toolSpecWidth)
					if ownTool {
						return u.area("field:"+id+":own", u.dimMono(spec))(gtx)
					}
					return u.githubField(gtx, "field:"+id, ed, "latest")
				}),
				hspace(10),
				layout.Flexed(1, u.area("tool-today:"+name, func(gtx layout.Context) layout.Dimensions {
					text, ink := todayWords(st.bad[name], tst.failed[name], resolving, frozen, ft, reading, typed != spec)
					l := u.label(theme.FontUI, theme.TextSize, ink, text)
					l.MaxLines = 2
					return l.Layout(gtx)
				})),
			)
		}))
		line, lineInk := reading.Line, theme.TextDim
		if reading.Missing != "" {
			line, lineInk = reading.Missing, sbRed()
		}
		if ownTool {
			line, lineInk = ownWords(ft), theme.TextDim
			reading.Use, reading.Note = "", ""
		}
		if line != "" && st.bad[name] == "" {
			children = append(children, vspace(4), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
					layout.Flexed(1, u.area("tool-line:"+name, u.noteColour(line, lineInk))),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if reading.Use == "" {
							return layout.Dimensions{}
						}
						return layout.Inset{Left: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return u.link(gtx, use, "btn:tool-use:"+name, "Use "+reading.Use)
						})
					}),
				)
			}))
		}
		if reading.Note != "" && st.bad[name] == "" {
			children = append(children, vspace(2), layout.Rigid(u.area("tool-note:"+name, u.noteColour(reading.Note, theme.TextDim))))
		}
		if focused && len(reading.Chips) > 0 {
			children = append(children, vspace(8), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				var chips []layout.FlexChild
				for _, c := range reading.Chips {
					cid := "btn:tool-chip:" + name + ":" + c.Spec
					chips = append(chips, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Right: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return u.smallButton(gtx, w.click(cid), cid, c.Label, c.Spec == shownSpec)
						})
					}))
				}
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, chips...)
			}))
		}
		children = append(children, vspace(6), layout.Rigid(u.area("tool-source-line:"+name, func(gtx layout.Context) layout.Dimensions {
			l := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, toolSourceLine(name, frozen, ft))
			l.MaxLines = 2
			return l.Layout(gtx)
		})))
		children = append(children, vspace(4), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			var links []layout.FlexChild
			add := func(c *widget.Clickable, id, text string) {
				if len(links) > 0 {
					links = append(links, hspace(14))
				}
				links = append(links, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.quietLink(gtx, c, id, text) }))
			}
			if frozen {
				add(source, "btn:tool-source:"+name, "Source ›")
			}
			if locked && e.Newer != "" {
				if len(links) > 0 {
					links = append(links, hspace(14))
				}
				links = append(links, layout.Rigid(u.area("tool-newer:"+name, u.noteColour(e.Newer+" available", sbAmber()))), hspace(8))
				links = append(links, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.quietLink(gtx, update, "btn:tool-update:"+name, "Show What Changed")
				}))
			}
			add(remove, "btn:tool-remove:"+name, "Remove")
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx, links...)
		}))
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	}})
}

func todayWords(bad, failed string, resolving, frozen bool, ft core.FrozenTool, r tools.Reading, typing bool) (string, colour) {
	switch {
	case bad != "":
		return bad, sbRed()
	case resolving:
		return "Resolving and freezing…", theme.TextDim
	case failed != "":
		return "Couldn't freeze it: " + failed, sbRed()
	case typing && r.Today != "":
		return "→ " + r.Today + " today · waiting to freeze", theme.TextDim
	case frozen:
		return "→ " + ft.Version + " today, frozen", theme.Text
	case r.Today != "":
		return "→ " + r.Today + " today · not frozen yet", theme.TextDim
	}
	return "Resolved at the next agent's start", theme.TextDim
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

func (u *UI) betaPackages(gtx layout.Context, p *spacePage, mac, own bool) {
	f := &p.d.sandbox
	w := &u.settings.win.sp
	st := &w.tools
	sub := "Debian 13 · apt, signed by Debian · a layer on bento's image, built when an agent starts"
	grey := ""
	switch {
	case mac:
		sub = "Linux only: not used in the Mac sandbox"
		grey = "The Mac sandbox runs on macOS: apt packages have no place there. They apply again in Docker or the Private VM."
	case own:
		grey = "Your Dockerfile installs what its image needs: packages are a layer on bento's image only."
	}
	p.heading("image-packages", "Debian packages", sub)
	fp := f.sb.FrozenPackages
	controls := u.packageControls(f.sb.Packages)
	press := func(gtx layout.Context, c pkgControls) {
		name := c.name
		if c.remove.Clicked(gtx) && grey == "" {
			f.sb.Packages = slices.DeleteFunc(slices.Clone(f.sb.Packages), func(x string) bool { return x == name })
			if len(f.sb.Packages) == 0 {
				f.sb.Packages = nil
			}
			f.sb.FrozenPackages = withoutPackage(f.sb.FrozenPackages, name, f.sb.Packages)
			u.settings.win.nextWhat = name + " taken out of " + p.sp.Name + "'s packages, for " + whoOf(p.d.saveFor.project)
		}
		if c.source.Clicked(gtx) && fp != nil {
			if pk, ok := fp.Packages[name]; ok {
				u.openPackagePanel(p, name, fp.Snapshot, pk)
			}
		}
	}
	help := "Installed as root when the image is built, never on your Mac. Add one with the search above."
	switch {
	case grey != "":
		help = ""
	case fp != nil && len(f.sb.Packages) > 0:
		help = "Frozen at Debian's archive of " + snapshotDay(fp.Snapshot) + " (snapshot.debian.org): every build gets these exact files. " + help
	case len(f.sb.Packages) > 0:
		help = "Not frozen yet: built from today's archive. Adding a package with the search freezes them all at its date. " + help
	}
	p.row(setRow{key: "packages", keys: []string{"frozen-packages"}, label: "Packages", grey: grey, help: help, control: func(gtx layout.Context) layout.Dimensions {
		if len(f.sb.Packages) == 0 {
			return u.plainValue("None", true)(gtx)
		}
		var rows []layout.FlexChild
		for _, c := range controls {
			name := c.name
			press(gtx, c)
			rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Bottom: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					if grey != "" {
						gtx = gtx.Disabled()
					}
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.chip(gtx, c.remove, c.removeID, name+"  ×", false)
						}),
						hspace(10),
						layout.Flexed(1, u.area("package-version:"+name, func(gtx layout.Context) layout.Dimensions {
							words := "today's archive"
							if fp != nil {
								if pk, ok := fp.Packages[name]; ok {
									words = pk.Version
								}
							}
							return u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, words).Layout(gtx)
						})),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if fp == nil {
								return layout.Dimensions{}
							}
							if _, ok := fp.Packages[name]; !ok {
								return layout.Dimensions{}
							}
							return u.quietLink(gtx, c.source, c.sourceID, "Source ›")
						}),
					)
				})
			}))
		}
		if len(st.pkgJob) > 0 {
			rows = append(rows, layout.Rigid(u.area("packages-freezing", u.noteColour("Freezing "+st.pkgJob[len(st.pkgJob)-1]+" with the others at Debian's archive of today…", theme.TextDim))))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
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

func (u *UI) showSpaceFileChange(sp core.Space) {
	if wt, ok := spaceMainCheckout(sp); ok && u.changes != nil {
		if ch, read := u.changes.Changes(wt.ID); read {
			for _, fl := range ch.Files {
				if fl.Path == spacefile.Project.Rel() {
					u.closeDialog()
					if settingsWindow(u.dialog.kind) {
						return
					}
					u.sink.Push(core.SelectChange{WorktreeID: wt.ID, Path: fl.Path, Open: true})
					return
				}
			}
		}
	}
	u.openInBento(teamFilePath(sp), 0)
}
