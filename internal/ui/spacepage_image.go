package ui

import (
	"slices"
	"strings"

	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/image"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/tools"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type imagePageState struct {
	seen   map[string]string
	bad    map[string]string
	pkg    widget.Editor
	pkgBad string
}

func baseWords(from string) string {
	switch from {
	case "debian:trixie-slim":
		return "Debian 13 slim"
	}
	return from
}

func (u *UI) imagePage(gtx layout.Context, p *spacePage) {
	f := &p.d.sandbox
	sb := f.sb
	mac := sb.Type == core.SandboxMac
	own := sb.Image.Dockerfile != ""
	var ts tools.State
	var im sandbox.SpaceImage
	if u.sandbox != nil && p.sp.ID != "" && p.sp.ID != core.DraftSpaceID {
		ts, im = u.sandbox.SpaceTools(p.sp.ID), u.sandbox.SpaceImage(p.sp.ID)
	}
	if im.Base == "" {
		im.Base, im.Tag = image.Tag(), image.Tag()
	}
	where := "On your Mac: no sandbox, so agents use your Mac's own tools. What's set here is for when " + p.sp.Name + " runs in a sandbox."
	switch {
	case mac:
		where = "In the Mac sandbox · no image: agents run on macOS. The tools are the same exact versions as in Docker, from this Mac's store."
	case sb.On() && own:
		where = "In " + sb.Type.Name() + " · your Dockerfile, " + sb.Image.Dockerfile + ", built on this Mac"
	case sb.On():
		where = "In " + sb.Type.Name() + " · " + im.Tag + " · " + baseWords(image.Base())
	}
	p.text("image:where", where)
	if u.toolsOn() {
		u.toolsInit(p)
		u.toolsJobs(gtx, p)
		u.toolsBars(gtx, p, ts)
		u.toolSuggestions(gtx, p)
		u.imageBase(gtx, p, im, mac, own)
		u.betaTools(gtx, p, ts, mac)
		u.betaPackages(gtx, p, mac, own)
		u.toolsSearch(gtx, p, mac, own)
		u.frozenSection(gtx, p)
	} else {
		u.imageBase(gtx, p, im, mac, own)
		u.imageTools(gtx, p, ts, mac)
		u.imagePackages(gtx, p, mac, own)
	}
	u.imageAdded(p, mac)
	u.imageOwn(gtx, p, mac)
}

func (u *UI) imageBase(gtx layout.Context, p *spacePage, im sandbox.SpaceImage, mac, own bool) {
	w := &u.settings.win.sp
	sub := "bento's image, built on this Mac, never pulled"
	switch {
	case mac:
		sub = "none in the Mac sandbox"
	case own:
		sub = "your Dockerfile replaces it: start it FROM bento's image"
	}
	p.heading("image-base", "Base", sub)
	grey := ""
	if mac {
		grey = "No image: agents run on macOS, with your Mac's system. It applies again in Docker or the Private VM."
	}
	whatOpen := w.toggle(gtx, "btn:image-floor") && !mac
	var floor layout.Widget
	if whatOpen {
		floor = u.rowBox(func(gtx layout.Context) layout.Dimensions {
			var rows []layout.FlexChild
			for i, part := range image.Floor() {
				if i > 0 {
					rows = append(rows, vspace(4))
				}
				rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							gtx.Constraints.Min.X = gtx.Dp(230)
							gtx.Constraints.Max.X = gtx.Dp(230)
							return u.label(theme.FontMono, theme.TextSizeSmall, theme.Text, part.Packages).Layout(gtx)
						}),
						hspace(10),
						layout.Flexed(1, u.noteColour(part.Why, theme.TextDim)),
					)
				}))
			}
			return layout.UniformInset(10).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
			})
		})
	}
	p.row(setRow{id: "image.base", label: baseWords(image.Base()), noTag: true, grey: grey, more: floor,
		help: "Debian's own packages for what every agent needs; no language: those are the tools below.",
		control: func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
				layout.Flexed(1, u.area("image-floor", u.plainValue("System basics only: git, curl, gcc, make, ripgrep, jq, sudo", mac))),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if mac {
						return layout.Dimensions{}
					}
					return layout.Inset{Left: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return u.foldLink(gtx, "btn:image-floor", "What's in it", whatOpen)
					})
				}),
			)
		}})

	showFile := w.toggle(gtx, "btn:image-dockerfile") && !mac
	showLog := w.toggle(gtx, "btn:image-log") && !mac
	rebuild := w.click("btn:image-rebuild")
	canRebuild := !mac && !own && p.sp.Sandbox.Type == core.SandboxDocker && im.Doing == "" && p.sp.ID != core.DraftSpaceID
	if rebuild.Clicked(gtx) && canRebuild && u.sandbox != nil && !u.heldInProposal() {
		u.sandbox.RebuildSpaceImage(p.sp.ID)
	}
	failed := im.Last.Err != "" && im.Last.Tag == im.Tag
	state, ink := "Built on this Mac the first time an agent needs it", theme.TextDim
	switch {
	case im.Doing != "":
		state, ink = im.Doing+"…", sbAmber()
	case failed:
		state, ink = "The last build failed: "+firstLineOf(im.Last.Err), sbRed()
	case im.Last.Tag == im.Tag && !im.Last.At.IsZero():
		state = "Built " + resolvedAgo(im.Last.At) + " in " + im.Last.Took.Round(1e9).String()
	case im.Good == im.Tag:
		state = "Built on this Mac; agents start from it"
	}
	var more []layout.FlexChild
	if failed {
		kept := "Running agents keep their image; a new agent's start waits for a build that works."
		if im.Good != "" && im.Good != im.Tag {
			kept = "Running agents keep " + im.Good + ", the image that built last; a new agent's start waits for a build that works."
		}
		more = append(more, vspace(4), layout.Rigid(u.area("image-kept", u.noteColour(kept, theme.TextDim))))
	}
	if showFile {
		text := image.Dockerfile()
		if len(p.d.sandbox.sb.Packages) > 0 && !own {
			text += "\n# The space's packages: a layer on it, " + image.PackagesTag(im.Base, p.d.sandbox.sb.Packages) + "\n" + image.PackagesDockerfile(im.Base, p.d.sandbox.sb.Packages)
		}
		more = append(more, vspace(8), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.codeBox(gtx, u.area("image-dockerfile-text", func(gtx layout.Context) layout.Dimensions {
				l := u.label(theme.FontMono, theme.TextSizeSmall, theme.Text, strings.TrimRight(text, "\n"))
				l.MaxLines = 0
				return l.Layout(gtx)
			}))
		}))
	}
	if showLog {
		log := im.Last.Log
		if log == "" {
			log = "No build of this space's image since bento started: the image there was built before."
		}
		lines := strings.Split(strings.TrimRight(log, "\n"), "\n")
		if len(lines) > 40 {
			lines = lines[len(lines)-40:]
		}
		more = append(more, vspace(8), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.codeBox(gtx, u.area("image-log-text", func(gtx layout.Context) layout.Dimensions {
				var rows []layout.FlexChild
				for _, l := range lines {
					ink := theme.TextDim
					if strings.HasPrefix(l, "E: ") || strings.Contains(l, "ERROR") || strings.Contains(l, "returned a non-zero code") {
						ink = sbRed()
					}
					rows = append(rows, layout.Rigid(u.label(theme.FontMono, theme.TextSizeSmall, ink, l).Layout))
				}
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
			}))
		}))
	}
	tag := im.Tag
	switch {
	case mac:
		tag, state, ink = "none", "Agents run on macOS here: there is no image to show, log or rebuild.", theme.TextFaint
		more = nil
	case own:
		tag = "your image"
	}
	p.row(setRow{id: "image.built", label: "Image", noTag: true, control: func(gtx layout.Context) layout.Dimensions {
		children := []layout.FlexChild{
			layout.Rigid(u.area("image-tag", u.dimMono(tag))),
			vspace(4),
			layout.Rigid(u.area("image-state", u.noteColour(state, ink))),
		}
		children = append(children, more...)
		children = append(children, vspace(8), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			button := func(id, label string, on, disabled bool) layout.FlexChild {
				return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Right: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						if disabled {
							return u.disabledSmallButton(gtx, id, label)
						}
						return u.smallButton(gtx, w.click(id), id, label, on)
					})
				})
			}
			fileWord, logWord := "Show Dockerfile", "Build Log"
			if showFile {
				fileWord = "Hide Dockerfile"
			}
			if showLog {
				logWord = "Hide Build Log"
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				button("btn:image-dockerfile", fileWord, false, mac || own),
				button("btn:image-log", logWord, false, mac),
				button("btn:image-rebuild", "Rebuild", false, !canRebuild),
			)
		}))
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	}, help: rebuildHelp(p.sp, mac, own)})
}

func (u *UI) disabledSmallButton(gtx layout.Context, id, label string) layout.Dimensions {
	return u.area(id+":disabled", func(gtx layout.Context) layout.Dimensions {
		return layout.Background{}.Layout(gtx, disabledFace(u), func(gtx layout.Context) layout.Dimensions {
			return buttonInset(buttonSmall).Layout(gtx, u.label(theme.FontUIMedium, buttonText(buttonSmall), theme.TextFaint, label).Layout)
		})
	})(gtx)
}

func rebuildHelp(sp core.Space, mac, own bool) string {
	switch {
	case mac:
		return ""
	case own:
		return "Your Dockerfile is built at an agent's start when it or its folder changed."
	case sp.Sandbox.Type == core.SandboxVM:
		return "The Private VM builds its own copy at its next start; Rebuild works in Docker."
	}
	return "Rebuild builds it again from nothing (a newer Debian, the packages again). Running agents keep theirs; new agents get the new one."
}

func toolchainNames(m map[string]string) []string {
	var out []string
	for _, t := range tools.Catalogue {
		if _, ok := m[t.Name]; ok {
			out = append(out, t.Name)
		}
	}
	var rest []string
	for n := range m {
		if _, ok := tools.Find(n); !ok {
			rest = append(rest, n)
		}
	}
	slices.Sort(rest)
	return append(out, rest...)
}

func withTool(m map[string]string, name, spec string) map[string]string {
	out := map[string]string{}
	for k, v := range m {
		out[k] = v
	}
	if spec == "" {
		delete(out, name)
	} else {
		out[name] = spec
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func (u *UI) imageTools(gtx layout.Context, p *spacePage, ts tools.State, mac bool) {
	f := &p.d.sandbox
	w := &u.settings.win.sp
	sub := "from bento's catalogue · mise · " + tools.StoreDir + ", read-only, shared by every space"
	if mac {
		sub = "from bento's catalogue · mise · ~/Library/Caches/bento/tools · the same exact versions as in Docker"
	}
	p.heading("image-tools", "Tools", sub)
	for _, name := range toolchainNames(f.sb.Toolchains) {
		u.toolRow(gtx, p, name, ts)
	}
	open := w.toggle(gtx, "btn:image-add-tool")
	var more layout.Widget
	if open {
		var free []tools.Tool
		for _, t := range tools.Catalogue {
			if _, ok := f.sb.Toolchains[t.Name]; !ok {
				free = append(free, t)
			}
		}
		for _, t := range free {
			if w.click("btn:add-tool:" + t.Name).Clicked(gtx) {
				spec := "latest"
				if t.LTS != tools.NoLTS {
					spec = "lts"
				}
				f.sb.Toolchains = withTool(f.sb.Toolchains, t.Name, spec)
				w.open["btn:image-add-tool"] = false
				u.settings.win.nextWhat = t.Title + " " + spec + " added to " + p.sp.Name + "'s tools, for " + whoOf(p.d.saveFor.project)
			}
		}
		more = u.rowBox(func(gtx layout.Context) layout.Dimensions {
			return layout.UniformInset(10).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				var rows []layout.FlexChild
				for i, t := range free {
					if i > 0 {
						rows = append(rows, vspace(2))
					}
					rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								gtx.Constraints.Min.X = gtx.Dp(110)
								return u.link(gtx, w.click("btn:add-tool:"+t.Name), "btn:add-tool:"+t.Name, t.Title)
							}),
							hspace(10),
							layout.Flexed(1, u.noteColour(t.About, theme.TextDim)),
						)
					}))
				}
				if len(free) == 0 {
					rows = append(rows, layout.Rigid(u.noteColour("Every tool of the catalogue is here.", theme.TextDim)))
				}
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
			})
		})
	}
	p.row(setRow{id: "tools.add", keys: []string{"tools.*"}, label: "Add a tool", noTag: true, more: more,
		help: "bento turns a version like 24 into an exact one, the same for Linux and the Mac, and keeps it in its lock; it checks once a day and new agents get a newer one. A version's first use is a step of the agent's start. No version is read from the project's files.",
		control: func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
				layout.Flexed(1, u.area("tools-catalogue", u.plainValue(strings.Join(tools.Titles(), ", "), true))),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return u.foldLink(gtx, "btn:image-add-tool", "Add", open)
					})
				}),
			)
		}})
}

const toolSpecWidth = unit.Dp(104)

func (u *UI) toolRow(gtx layout.Context, p *spacePage, name string, ts tools.State) {
	f := &p.d.sandbox
	w := &u.settings.win.sp
	st := &w.image
	if st.seen == nil {
		st.seen, st.bad = map[string]string{}, map[string]string{}
	}
	t, known := tools.Find(name)
	title := name
	if known {
		title = t.Title
	}
	spec := f.sb.Toolchains[name]
	id := "tool-spec:" + name
	ed := w.editor("field:" + id)
	if seen, ok := st.seen[name]; !ok || seen != spec {
		ed.SetText(spec)
		st.seen[name] = spec
	}
	switch typed := strings.TrimSpace(ed.Text()); {
	case typed == spec:
		delete(st.bad, name)
	case typed == "":
		st.bad[name] = "Write a version, or Remove."
	default:
		if _, err := tools.ParseSpec(typed); err != nil {
			st.bad[name] = capitalise(err.Error()) + "."
		} else {
			delete(st.bad, name)
			f.sb.Toolchains = withTool(f.sb.Toolchains, name, typed)
			st.seen[name], spec = typed, typed
		}
	}
	e, locked := ts.Lock[name]
	locked = locked && e.Spec == spec && e.Version != ""
	parsed, _ := tools.ParseSpec(spec)
	var line string
	ink := theme.TextDim
	switch {
	case !known && f.sb.Frozen[name].Version != "":
		line, ink = "→ "+f.sb.Frozen[name].Version+", added with Tools catalogue (Beta); frozen, checked at every start", theme.Text
	case !known:
		line, ink = "Not in bento's catalogue: "+strings.Join(tools.Titles(), ", "), sbRed()
	case st.bad[name] != "":
		line, ink = st.bad[name], sbRed()
	case ts.Problems[name] != "" && !locked:
		line, ink = capitalise(ts.Problems[name]), sbRed()
	case locked && parsed.Kind == tools.Exact:
		line, ink = "→ "+e.Version+", pinned", theme.Text
	case locked:
		line, ink = "→ "+e.Version+", "+parsed.Words(), theme.Text
	default:
		line = parsed.Words() + ": resolved at the next agent's start"
	}
	pin, update, remove := w.click("btn:tool-pin:"+name), w.click("btn:tool-update:"+name), w.click("btn:tool-remove:"+name)
	if pin.Clicked(gtx) && locked && parsed.Kind != tools.Exact {
		f.sb.Toolchains = withTool(f.sb.Toolchains, name, e.Version)
		u.settings.win.nextWhat = title + " pinned at " + e.Version + " for " + p.sp.Name + ", for " + whoOf(p.d.saveFor.project)
	}
	if update.Clicked(gtx) && locked && e.Newer != "" {
		f.sb.Toolchains = withTool(f.sb.Toolchains, name, e.Newer)
		u.settings.win.nextWhat = title + " " + e.Version + " → " + e.Newer + " for " + p.sp.Name + ", for " + whoOf(p.d.saveFor.project)
	}
	if remove.Clicked(gtx) {
		f.sb.Toolchains = withTool(f.sb.Toolchains, name, "")
		delete(st.seen, name)
		delete(st.bad, name)
		u.settings.win.nextWhat = title + " taken out of " + p.sp.Name + "'s tools, for " + whoOf(p.d.saveFor.project)
		return
	}
	help := t.About
	if t.Checked != "" {
		help += " · " + t.Checked
	}
	p.row(setRow{key: "tools." + name, id: "tools." + name, label: title, help: help, control: func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X, gtx.Constraints.Max.X = gtx.Dp(toolSpecWidth), gtx.Dp(toolSpecWidth)
						return u.githubField(gtx, "field:"+id, ed, "latest")
					}),
					hspace(10),
					layout.Flexed(1, u.area("tool-version:"+name, func(gtx layout.Context) layout.Dimensions {
						l := u.label(theme.FontUI, theme.TextSize, ink, line)
						l.MaxLines = 2
						return l.Layout(gtx)
					})),
				)
			}),
			vspace(4),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				var links []layout.FlexChild
				add := func(c *widget.Clickable, id, text string) {
					if len(links) > 0 {
						links = append(links, hspace(14))
					}
					links = append(links, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.quietLink(gtx, c, id, text) }))
				}
				if locked && e.Newer != "" {
					links = append(links, layout.Rigid(u.area("tool-newer:"+name, u.noteColour(e.Newer+" available", sbAmber()))), hspace(8))
					add(update, "btn:tool-update:"+name, "Update to "+e.Newer)
				}
				if locked && parsed.Kind != tools.Exact {
					add(pin, "btn:tool-pin:"+name, "Pin "+e.Version)
				}
				add(remove, "btn:tool-remove:"+name, "Remove")
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx, links...)
			}),
		)
	}})
}

func (u *UI) imagePackages(gtx layout.Context, p *spacePage, mac, own bool) {
	f := &p.d.sandbox
	w := &u.settings.win.sp
	st := &w.image
	sub := "apt names · a layer on bento's image, tagged by hash · Linux only"
	grey := ""
	switch {
	case mac:
		sub = "Linux only: not used in the Mac sandbox"
		grey = "The Mac sandbox runs on macOS: apt packages have no place there. They apply again in Docker or the Private VM."
	case own:
		grey = "Your Dockerfile installs what its image needs: packages are a layer on bento's image only."
	}
	p.heading("image-packages", "Packages", sub)
	for _, name := range f.sb.Packages {
		if w.click("btn:package-remove:"+name).Clicked(gtx) && grey == "" {
			f.sb.Packages = slices.DeleteFunc(slices.Clone(f.sb.Packages), func(x string) bool { return x == name })
			if len(f.sb.Packages) == 0 {
				f.sb.Packages = nil
			}
			u.settings.win.nextWhat = name + " taken out of " + p.sp.Name + "'s packages, for " + whoOf(p.d.saveFor.project)
		}
	}
	st.pkg.SingleLine, st.pkg.Submit = true, true
	addClick := w.click("btn:package-add")
	submitted := false
	for {
		ev, ok := st.pkg.Update(gtx)
		if !ok {
			break
		}
		if _, ok := ev.(widget.SubmitEvent); ok {
			submitted = true
		}
	}
	if (submitted || addClick.Clicked(gtx)) && grey == "" {
		var added []string
		st.pkgBad = ""
		for _, name := range strings.Fields(st.pkg.Text()) {
			if !packageName(name) {
				st.pkgBad = "“" + name + "” isn't an apt package's name: lower case letters, digits and + . -"
				break
			}
			if !slices.Contains(f.sb.Packages, name) && !slices.Contains(added, name) {
				added = append(added, name)
			}
		}
		if st.pkgBad == "" && len(added) > 0 {
			f.sb.Packages = append(slices.Clone(f.sb.Packages), added...)
			st.pkg.SetText("")
			u.settings.win.nextWhat = strings.Join(added, ", ") + " added to " + p.sp.Name + "'s packages, for " + whoOf(p.d.saveFor.project)
		}
	}
	help := "Installed as root when the image is built, never on your Mac. What an agent installs itself with sudo goes with its container (Sandbox › Root)."
	if grey != "" {
		help = ""
	}
	p.row(setRow{key: "packages", label: "Packages", grey: grey, help: help, control: func(gtx layout.Context) layout.Dimensions {
		var pills []layout.FlexChild
		for _, name := range f.sb.Packages {
			pills = append(pills, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Right: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					if grey != "" {
						gtx = gtx.Disabled()
					}
					return u.chip(gtx, w.click("btn:package-remove:"+name), "btn:package-remove:"+name, name+"  ×", false)
				})
			}))
		}
		children := []layout.FlexChild{}
		if len(pills) > 0 {
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, pills...)
			}), vspace(6))
		}
		if grey == "" {
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X, gtx.Constraints.Max.X = gtx.Dp(240), gtx.Dp(240)
						return u.githubField(gtx, "field:package-add", &st.pkg, "an apt name: libpq-dev")
					}),
					hspace(8),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.smallButton(gtx, addClick, "btn:package-add", "Add", false)
					}),
				)
			}))
			if st.pkgBad != "" {
				children = append(children, vspace(4), layout.Rigid(u.area("package-bad", u.noteColour(st.pkgBad, sbRed()))))
			}
		} else if len(pills) == 0 {
			children = append(children, layout.Rigid(u.plainValue("None", true)))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	}})
}

func packageName(s string) bool {
	if s == "" || !(s[0] >= 'a' && s[0] <= 'z' || s[0] >= '0' && s[0] <= '9') {
		return false
	}
	for _, r := range s {
		if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '+' || r == '.' || r == '-') {
			return false
		}
	}
	return true
}

func (u *UI) imageAdded(p *spacePage, mac bool) {
	sub := "not in the image: mounted read-only from your Mac"
	if mac {
		sub = "from your Mac, as it is"
	}
	p.heading("image-added", "Added when an agent starts", sub)
	type added struct{ id, label, where, help string }
	rows := []added{
		{"claude", "Claude Code", "/opt/bento/claude", "Your Mac's version, for Linux, from downloads.claude.ai, its SHA-256 checked. Codex the same way, at /opt/bento/codex."},
		{"helper", "bento-agent", "/opt/bento/bin", "bento's helper: fetches the command line, secrets and your home config once at start, and posts the agent's hooks."},
		{"tools", "The tools", tools.StoreDir, "The store above, read-only: on PATH after bento's own folders."},
		{"home", "Your home config", "~/.claude, read-only", "CLAUDE.md, skills, agents, commands and plugins; settings as a safe subset (Sandbox › Home config)."},
		{"worktree", "The worktree", "its own path", "Writable; .bento inside it is read-only. Caches per space (Sandbox › Caches)."},
	}
	if mac {
		rows = []added{
			{"claude", "Claude Code", "your Mac's claude", "As it is on your Mac: no copy, no download."},
			{"tools", "The tools", "~/Library/Caches/bento/tools", "The store above, read-only to the agent, on PATH before your Mac's own."},
			{"home", "Your home config", "~/.claude", "As the Sandbox page's Home config says."},
			{"worktree", "The worktree", "its own folder", "Writable; .bento inside it is read-only."},
		}
	}
	for _, r := range rows {
		p.row(setRow{id: "image.added." + r.id, label: r.label, noTag: true, help: r.help, control: u.area("image-added:"+r.id, u.dimMono(r.where))})
	}
}

func (u *UI) imageOwn(gtx layout.Context, p *spacePage, mac bool) {
	f := &p.d.sandbox
	w := &u.settings.win.sp
	p.heading("image-own", "Your own image", "a Dockerfile of the repository, built on this Mac")
	grey := ""
	if mac {
		grey = "The Mac sandbox has no image: your Dockerfile applies in Docker or the Private VM."
	}
	id := "sandbox-option:" + string(sandbox.OptImage)
	open := w.toggle(gtx, id) && grey == ""
	var more layout.Widget
	if open {
		more = u.rowBox(func(gtx layout.Context) layout.Dimensions { return u.inlineList(gtx, f, sandbox.OptImage) })
	}
	value, word := "None: bento's image", "Use a Dockerfile…"
	if f.sb.Image.Dockerfile != "" {
		value, word = f.sb.Image.Dockerfile+", built from the main checkout", "Change"
	}
	p.row(setRow{key: "sandbox.image.dockerfile", keys: listRowKeys[sandbox.OptImage][1:], id: "sandbox.image", label: "Dockerfile", grey: grey, more: more,
		help: "Start it FROM bento's image to keep claude, bento-agent, the tools and the agent user working. bento asks before its first build and when it changes.",
		control: func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
				layout.Flexed(1, u.area("sandbox-effect:image", u.plainValue(value, f.sb.Image.Dockerfile == ""))),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if grey != "" {
						return layout.Dimensions{}
					}
					return layout.Inset{Left: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return u.foldLink(gtx, id, word, open)
					})
				}),
			)
		}})
}

func (u *UI) toolsWrong() string {
	st := &u.settings.win.sp.image
	for name, why := range st.bad {
		title := name
		if t, ok := tools.Find(name); ok {
			title = t.Title
		}
		return title + ": " + why
	}
	return ""
}
