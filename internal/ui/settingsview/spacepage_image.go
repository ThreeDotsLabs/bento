package settingsview

import (
	"maps"
	"slices"
	"strings"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/said"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/image"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/tools"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type imagePageState struct {
	seen     map[string]string
	bad      map[string]string
	space    core.ID
	pkg      widget.Editor
	pkgBad   string
	added    []uiview.SetRow
	addedMac bool
	logOut   uiview.OutputState
	notFound string
}

func baseWords(from string) string {
	switch from {
	case "debian:trixie-slim":
		return "Debian 13 slim"
	}
	return from
}

func (u *SettingsView) ImagePage(gtx layout.Context, p *SpacePage) {
	f := p.D.Sandbox()
	sb := f.Sb
	mac := sb.Type == core.SandboxMac
	own := sb.Image.Dockerfile != ""
	var ts tools.State
	var im sandbox.SpaceImage
	if u.Sandbox() != nil && p.Sp.ID != "" && p.Sp.ID != core.DraftSpaceID {
		ts, im = u.Sandbox().SpaceTools(p.Sp.ID), u.Sandbox().SpaceImage(p.Sp.ID)
	}
	if im.Base == "" {
		im.Base, im.Tag = image.Tag(), image.Tag()
	}
	where := ""
	switch {
	case mac:
		where = "The Mac sandbox has no image: agents run on macOS, with the same tools as in Docker, from this Mac's store."
	case !sb.On():
		where = "No sandbox: agents use your Mac's own tools. Settings here apply when " + p.Sp.Name + " runs in a sandbox."
	case own:
		where = "Agents run in " + sb.Type.Name() + " from your Dockerfile, " + sb.Image.Dockerfile + ", built on this Mac."
	}
	if where != "" {
		p.Text("image:where", where)
	}
	u.Settings.Win.Sp.image.notFound = ""
	if imageBroken(im) {
		u.Settings.Win.Sp.image.notFound = kit.CmpOr(packageNotFound(im.Last.Err), packageNotFound(im.Last.Log))
	}
	u.imageFailed(gtx, p, im, mac, own)
	base := func() {
		p.Heading("image-base", "What agents start from", "")
		u.imageBase(gtx, p, im, mac, own)
	}
	if u.toolsOn() {
		u.toolsInit(p)
		u.toolsJobs(gtx, p)
		u.toolsBars(gtx, p, ts)
		u.imageLanguages(gtx, p, ts)
		u.toolSuggestions(gtx, p)
		base()
		u.betaTools(gtx, p, ts, mac, own)
		u.betaPackages(gtx, p, mac, own)
		p.NewGroup()
		u.frozenSection(gtx, p)
	} else {
		u.imageLanguages(gtx, p, ts)
		base()
		u.imageTools(gtx, p, ts, mac)
		u.imagePackages(gtx, p, mac, own)
		p.NewGroup()
	}
	u.imageAdded(gtx, p, mac)
	u.imageOwn(gtx, p, mac)
}

func (u *SettingsView) foldRow(gtx layout.Context, p *SpacePage, id, title, sum string, ink kit.Colour, right layout.Widget, keys ...string) bool {
	w := &u.Settings.Win.Sp
	btn := "btn:fold:" + id
	open := w.Toggle(gtx, btn)
	c := w.Click(btn)
	chevron := u.Icons().Collapsed
	if open {
		chevron = u.Icons().Expanded
	}
	p.InGroup(func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return u.Ringed(gtx, c, gtx.Dp(theme.Radius), func(gtx layout.Context) layout.Dimensions {
					return c.Layout(gtx, kit.LabelledBox(btn, inGroupRow(func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return kit.SmallIconColour(gtx, chevron, 14, theme.TextDim)
							}),
							kit.Hspace(8),
							layout.Rigid(u.Label(theme.FontUI, theme.TextSize, theme.Text, title).Layout),
							kit.Hspace(12),
							layout.Flexed(1, u.Area("fold:"+id+":says", u.NoteColour(sum, ink))),
						)
					})))
				})
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if right == nil {
					return layout.Dimensions{}
				}
				return layout.Inset{Right: lookRowPadX}.Layout(gtx, right)
			}),
		)
	}, keys...)
	return open
}

func imageBroken(im sandbox.SpaceImage) bool {
	return im.Last.Err != "" && im.Last.Tag == im.Tag
}

func (u *SettingsView) imageFailed(gtx layout.Context, p *SpacePage, im sandbox.SpaceImage, mac, own bool) {
	if mac || !imageBroken(im) || im.Doing != "" {
		return
	}
	w := &u.Settings.Win.Sp
	title, raw := builtSaid(im.Last.Err)
	if why := w.image.logOut.Why(im.Last.Log); why != "" && !strings.Contains(raw, why) {
		raw = why
	}
	kept := "Running agents keep their image; new agents wait for a working build."
	if im.Good != "" && im.Good != im.Tag {
		kept = "Running agents keep the previous working image; new agents wait for a working build."
	}
	showLog := w.Toggle(gtx, "btn:image-log")
	word := "Build Log"
	if showLog {
		word = "Hide Build Log"
	}
	p.Add(overNotice(p), func(gtx layout.Context) layout.Dimensions {
		return u.NoticeView(gtx, kit.Notice{ID: "image-failed", TitleID: "image-state", TextID: "image-kept", Kind: kit.NoticeBad, Title: title, Text: kept, Raw: raw,
			Actions: Actions(u.smallButton(w.Click("btn:image-log"), "btn:image-log", word), u.imageRebuildButton(gtx, p, im, mac, own))})
	})
	if showLog {
		p.Add(8, u.imageLog(p, im))
	}
}

func packageNotFound(out string) string {
	_, after, ok := strings.Cut(out, "Unable to locate package ")
	if !ok {
		return ""
	}
	name, _, _ := strings.Cut(after, "\n")
	return strings.TrimSpace(name)
}

func builtSaid(err string) (sentence, line string) {
	words := builtWhy(err)
	if s, l, ok := strings.Cut(words, " docker said: "); ok {
		return strings.TrimSuffix(s, "."), l
	}
	return "The image didn't build", words
}

func (u *SettingsView) imageRebuildButton(gtx layout.Context, p *SpacePage, im sandbox.SpaceImage, mac, own bool) layout.Widget {
	c := u.Settings.Win.Sp.Click("btn:image-rebuild")
	can := !mac && !own && p.Sp.Sandbox.Type.Containers() && im.Doing == "" && p.Sp.ID != core.DraftSpaceID
	if c.Clicked(gtx) && can && u.Sandbox() != nil && !u.HeldInProposal() {
		u.Sandbox().RebuildSpaceImage(p.Sp.ID)
	}
	if can {
		return u.smallButton(c, "btn:image-rebuild", "Rebuild")
	}
	why := "Rebuild makes bento's image again, and there is none here."
	switch {
	case own:
		why = "The image is built again when your Dockerfile changes."
	case im.Doing != "":
		why = "The image is being built now."
	}
	return u.greyedRowButton("btn:image-rebuild", "Rebuild", why)
}

func (u *SettingsView) greyedRowButton(id, label, why string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return u.TipWith(gtx, "tip:"+id, why, "", kit.TipAbove, func(gtx layout.Context) layout.Dimensions {
			return u.GreyedStop(gtx, id, func(gtx layout.Context) layout.Dimensions { return u.disabledRowButton(gtx, id, label) })
		})
	}
}

func (u *SettingsView) imageLog(p *SpacePage, im sandbox.SpaceImage) layout.Widget {
	if im.Last.Log == "" {
		return u.Area("image-log-text", u.NoteColour("No build of this space's image since bento started; the existing image was built earlier.", theme.TextDim))
	}
	ended := im.Doing == ""
	o := uiview.Output{Text: im.Last.Log, Failed: ended && imageBroken(im), Ended: ended}
	if ended {
		o.Open = &core.OpenOutputTab{Name: "The build of " + p.Sp.Name + "'s image", Text: im.Last.Log}
	}
	return func(gtx layout.Context) layout.Dimensions {
		return u.outputBox(gtx, "image-log-text", o, &u.Settings.Win.Sp.image.logOut)
	}
}

func imageState(im sandbox.SpaceImage, mac bool) (string, kit.Colour) {
	switch {
	case mac:
		return "Agents run on macOS here: there is no image to show, log or rebuild.", theme.TextDim
	case im.Doing != "":
		return im.Doing + "…", theme.TextDim
	case im.Last.Tag == im.Tag && !im.Last.At.IsZero():
		return "Built " + builtAgo(im.Last.At) + " in " + im.Last.Took.Round(1e9).String() + ".", theme.Text
	case im.Good == im.Tag:
		return "Built on this Mac; used by new agents.", theme.Text
	}
	return "Built on this Mac the first time an agent needs it.", theme.TextDim
}

func (u *SettingsView) imageBase(gtx layout.Context, p *SpacePage, im sandbox.SpaceImage, mac, own bool) {
	w := &u.Settings.Win.Sp
	failed := imageBroken(im) && im.Doing == ""
	state, ink := imageState(im, mac)
	sum, sumInk := baseWords(image.Base())+". "+state, theme.TextDim
	switch {
	case mac:
		sum = state
	case failed:
		state, ink = "Not built: why is at the top of the page.", theme.Danger
		sum, sumInk = state, ink
	}
	if !u.foldRow(gtx, p, "image-base", "Base and image", sum, sumInk, nil) {
		return
	}
	grey := ""
	if mac {
		grey = "No image: agents run on macOS. Applies again in Docker or the Private VM."
	}
	whatOpen := w.Toggle(gtx, "btn:image-floor") && !mac
	var floor layout.Widget
	if whatOpen {
		floor = u.rowBox(func(gtx layout.Context) layout.Dimensions {
			var rows []layout.FlexChild
			for i, part := range image.Floor() {
				if i > 0 {
					rows = append(rows, kit.Vspace(4))
				}
				rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							gtx.Constraints.Min.X = gtx.Dp(230)
							gtx.Constraints.Max.X = gtx.Dp(230)
							return u.Label(theme.FontMono, theme.TextSizeSmall, theme.Text, part.Packages).Layout(gtx)
						}),
						kit.Hspace(10),
						layout.Flexed(1, u.NoteColour(part.Why, theme.TextDim)),
					)
				}))
			}
			return layout.UniformInset(10).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
			})
		})
	}
	p.Row(uiview.SetRow{Id: "image.base", Label: baseWords(image.Base()), NoTag: true, Grey: grey, More: floor,
		Control: func(gtx layout.Context) layout.Dimensions {
			return flowOnLine(gtx, 10, 4,
				u.Area("image-floor", u.PlainValue("System basics: git, curl, gcc, make, ripgrep, jq, sudo", mac)),
				func(gtx layout.Context) layout.Dimensions {
					if mac {
						return layout.Dimensions{}
					}
					word := "What's in It"
					if whatOpen {
						word = "Hide"
					}
					return u.moreLink(gtx, w.Click("btn:image-floor"), "btn:image-floor", word)
				},
			)
		}})

	showFile := w.Toggle(gtx, "btn:image-dockerfile") && !mac
	showLog := !failed && w.Toggle(gtx, "btn:image-log") && !mac
	var more []layout.FlexChild
	if showFile {
		text := image.Dockerfile()
		if len(p.D.Sandbox().Sb.Packages) > 0 && !own {
			text += "\n# The space's packages: a layer on it, " + image.PackagesTag(im.Base, p.D.Sandbox().Sb.Packages) + "\n" + image.PackagesDockerfile(im.Base, p.D.Sandbox().Sb.Packages)
		}
		more = append(more, kit.Vspace(8), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.CodeBox(gtx, u.Area("image-dockerfile-text", func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontMono, theme.TextSizeSmall, theme.Text, strings.TrimRight(text, "\n"))
				l.MaxLines = 0
				return l.Layout(gtx)
			}))
		}))
	}
	if showLog {
		more = append(more, kit.Vspace(8), layout.Rigid(u.imageLog(p, im)))
	}
	tag := im.Tag
	switch {
	case mac:
		tag, more = "", nil
	case failed:
		state, ink = "Its last build failed.", theme.Text
	}
	if own && !mac {
		tag = "your image"
	}
	rebuild := u.imageRebuildButton(gtx, p, im, mac, own)
	var moreW layout.Widget
	if len(more) > 0 {
		moreW = func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, more...)
		}
	}
	p.Row(uiview.SetRow{Id: "image.built", Label: "Image", NoTag: true, More: moreW, GreyW: nil,
		Help: "",
		Control: func(gtx layout.Context) layout.Dimensions {
			button := func(id, label, why string) layout.Widget {
				if why != "" {
					return u.greyedRowButton(id, label, why)
				}
				return u.smallButton(w.Click(id), id, label)
			}
			noFile, noLog := "", ""
			switch {
			case mac:
				noFile, noLog = "There is no image in the Mac sandbox.", "There is no image in the Mac sandbox."
			case own:
				noFile = "The image is your own Dockerfile's."
			}
			fileWord, logWord := "Show Dockerfile", "Build Log"
			if showFile {
				fileWord = "Hide Dockerfile"
			}
			if showLog {
				logWord = "Hide Build Log"
			}
			var last layout.Widget
			if tag != "" {
				last = u.imageTag("image-tag", tag, theme.TextSizeSmall)
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.firstLineInMiddle(gtx, theme.FontUI, theme.TextSize, u.Area("setting-says:image.built",
						u.Area("image-state", u.Said(theme.TextSize, ink, state, "image-state-said", 0))))
				}),
				kit.Vspace(6),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if failed {
						return flowMiddle(gtx, 8, 6, button("btn:image-dockerfile", fileWord, noFile), last)
					}
					return flowMiddle(gtx, 8, 6, button("btn:image-dockerfile", fileWord, noFile), button("btn:image-log", logWord, noLog), rebuild, last)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if mac || im.Doing == "" {
						return layout.Dimensions{}
					}
					m := op.Record(gtx.Ops)
					d := u.WaitLine(gtx, "image-wait", im.Wait)
					call := m.Stop()
					if d.Size.Y == 0 {
						return layout.Dimensions{}
					}
					return layout.Inset{Top: 4}.Layout(gtx, func(layout.Context) layout.Dimensions {
						call.Add(gtx.Ops)
						return d
					})
				}),
			)
		}})
}

func (u *SettingsView) disabledSmallButton(gtx layout.Context, id, label string) layout.Dimensions {
	return u.Area(id+":disabled", func(gtx layout.Context) layout.Dimensions {
		return layout.Background{}.Layout(gtx, u.DisabledButtonFace, func(gtx layout.Context) layout.Dimensions {
			return kit.ButtonInset(kit.ButtonSmall).Layout(gtx, u.Label(theme.FontUIMedium, kit.ButtonText(kit.ButtonSmall), theme.TextFaint, label).Layout)
		})
	})(gtx)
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

func (u *SettingsView) imageTools(gtx layout.Context, p *SpacePage, ts tools.State, mac bool) {
	f := p.D.Sandbox()
	p.Heading("image-tools", "Tools", "")
	for _, name := range toolchainNames(f.Sb.Toolchains) {
		u.toolRow(gtx, p, name, ts)
	}
	var free []tools.Tool
	for _, t := range tools.Catalogue {
		if _, ok := f.Sb.Toolchains[t.Name]; !ok {
			free = append(free, t)
		}
	}
	add := func(t tools.Tool) {
		spec := "latest"
		if t.LTS != tools.NoLTS {
			spec = "lts"
		}
		f.Sb.Toolchains = withTool(f.Sb.Toolchains, t.Name, spec)
		u.Settings.Win.nextWhat = t.Title + " " + spec + " added to " + p.Sp.Name + "'s tools, for " + whoOf(p.D.SaveFor().Project) + "."
	}
	p.Row(uiview.SetRow{Id: "tools.add", Keys: []string{"tools.*", "tool-updates.*"}, Label: "Add a tool", NoTag: true,
		Control: func(gtx layout.Context) layout.Dimensions {
			if len(free) == 0 {
				return u.PlainValue("Every tool of the catalogue is here", true)(gtx)
			}
			var names []string
			for _, t := range free {
				names = append(names, t.Title)
			}
			value := strings.Join(names, ", ")
			if len(names) > 4 {
				value = strings.Join(names[:4], ", ") + "…"
			}
			return u.PopUp(gtx, "btn:image-add-tool", value, "", func() []menus.MenuItem {
				out := make([]menus.MenuItem, len(free))
				for i, t := range free {
					out[i] = menus.MenuItem{Id: "btn:add-tool:" + t.Name, Label: t.Title, Line: t.About, Action: func() { add(t) }}
				}
				return out
			})
		}})
}

const toolSpecWidth = unit.Dp(96)

func (u *SettingsView) toolRow(gtx layout.Context, p *SpacePage, name string, ts tools.State) {
	f := p.D.Sandbox()
	w := &u.Settings.Win.Sp
	st := &w.image
	if st.seen == nil || st.space != p.Sp.ID {
		st.seen, st.bad, st.space = map[string]string{}, map[string]string{}, p.Sp.ID
	}
	t, known := tools.Find(name)
	title := name
	if known {
		title = t.Title
	}
	spec := f.Sb.Toolchains[name]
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
			st.bad[name] = uiview.Capitalise(err.Error()) + "."
		} else {
			delete(st.bad, name)
			f.Sb.Toolchains = withTool(f.Sb.Toolchains, name, typed)
			st.seen[name], spec = typed, typed
		}
	}
	e, locked := ts.Lock[name]
	locked = locked && e.Spec == spec && e.Version != ""
	parsed, _ := tools.ParseSpec(spec)
	var beside, problem string
	switch {
	case !known && f.Sb.Frozen[name].Version != "":
		beside = "→ " + f.Sb.Frozen[name].Version + ", frozen, checked at every start"
	case !known:
		problem = "Not in bento's catalogue: " + strings.Join(tools.Titles(), ", ")
	case st.bad[name] != "":
		problem = st.bad[name]
	case ts.Problems[name].Text != "" && !locked:
		problem = uiview.Capitalise(ts.Problems[name].Text)
	case locked && parsed.Kind == tools.Exact:
		beside = "→ " + e.Version + ", pinned"
	case locked:
		beside = "→ " + e.Version + ", " + parsed.Words()
	default:
		beside = parsed.Words() + ": resolved at the next agent's start"
	}
	pin, update, remove := w.Click("btn:tool-pin:"+name), w.Click("btn:tool-update:"+name), w.Click("btn:tool-remove:"+name)
	doPin := func() {
		if locked && parsed.Kind != tools.Exact {
			f.Sb.Toolchains = withTool(f.Sb.Toolchains, name, e.Version)
			u.Settings.Win.nextWhat = title + " pinned at " + e.Version + " for " + p.Sp.Name + ", for " + whoOf(p.D.SaveFor().Project) + "."
		}
	}
	doRemove := func() {
		f.Sb.Toolchains = withTool(f.Sb.Toolchains, name, "")
		delete(st.seen, name)
		delete(st.bad, name)
		u.Settings.Win.nextWhat = title + " taken out of " + p.Sp.Name + "'s tools, for " + whoOf(p.D.SaveFor().Project) + "."
	}
	if pin.Clicked(gtx) {
		doPin()
	}
	if update.Clicked(gtx) && locked && e.Newer != "" {
		f.Sb.Toolchains = withTool(f.Sb.Toolchains, name, e.Newer)
		u.Settings.Win.nextWhat = title + " " + e.Version + " → " + e.Newer + " for " + p.Sp.Name + ", for " + whoOf(p.D.SaveFor().Project) + "."
	}
	if remove.Clicked(gtx) {
		doRemove()
		return
	}
	extra := func() []menus.MenuItem {
		var out []menus.MenuItem
		if locked && parsed.Kind != tools.Exact {
			out = append(out, menus.MenuItem{Id: "btn:tool-pin:" + name, Label: "Pin " + e.Version, Line: "write the exact version agents get today", Action: doPin})
		}
		return append(out, menus.MenuItem{Id: "btn:tool-remove:" + name, Label: "Remove", Line: "take " + title + " out of " + p.Sp.Name + "'s tools", Action: doRemove})
	}
	newer := ""
	if locked && e.Newer != "" {
		newer = e.Newer
	}
	p.Row(uiview.SetRow{Key: "tools." + name, Id: "tools." + name, Label: title,
		Tag:     u.toolWord(p, "tools."+name, extra),
		More:    problemLine("tool-problem:"+name, problem, u),
		Control: u.toolControl(name, id, ed, beside, newer, update, false, "")})
}

func (u *SettingsView) imagePackages(gtx layout.Context, p *SpacePage, mac, own bool) {
	f := p.D.Sandbox()
	w := &u.Settings.Win.Sp
	st := &w.image
	grey := ""
	switch {
	case mac:
		grey = "The Mac sandbox runs on macOS: apt packages have no place there. They apply again in Docker or the Private VM."
	case own:
		grey = "Your Dockerfile installs what its image needs: packages are a layer on bento's image only."
	}
	p.Heading("image-packages", "Debian packages", "")
	for _, name := range f.Sb.Packages {
		if w.Click("btn:package-remove:"+name).Clicked(gtx) && grey == "" {
			f.Sb.Packages = slices.DeleteFunc(slices.Clone(f.Sb.Packages), func(x string) bool { return x == name })
			if len(f.Sb.Packages) == 0 {
				f.Sb.Packages = nil
			}
			u.Settings.Win.nextWhat = name + " taken out of " + p.Sp.Name + "'s packages, for " + whoOf(p.D.SaveFor().Project) + "."
		}
	}
	st.pkg.SingleLine, st.pkg.Submit = true, true
	addClick := w.Click("btn:package-add")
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
			if !slices.Contains(f.Sb.Packages, name) && !slices.Contains(added, name) {
				added = append(added, name)
			}
		}
		if st.pkgBad == "" && len(added) > 0 {
			f.Sb.Packages = append(slices.Clone(f.Sb.Packages), added...)
			st.pkg.SetText("")
			u.Settings.Win.nextWhat = strings.Join(added, ", ") + " added to " + p.Sp.Name + "'s packages, for " + whoOf(p.D.SaveFor().Project) + "."
		}
	}
	var more layout.Widget
	if st.pkgBad != "" && grey == "" {
		more = u.Area("package-bad", u.NoteColour(st.pkgBad, theme.Danger))
	}
	p.Row(uiview.SetRow{Key: "packages", Label: "Packages", Grey: grey, More: more, Control: func(gtx layout.Context) layout.Dimensions {
		var items []layout.Widget
		for _, name := range f.Sb.Packages {
			items = append(items, func(gtx layout.Context) layout.Dimensions {
				if grey != "" {
					gtx = gtx.Disabled()
				}
				return u.packageChip(gtx, w.Click("btn:package-remove:"+name), "btn:package-remove:"+name, name)
			})
		}
		if grey == "" {
			items = append(items, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X, gtx.Constraints.Max.X = gtx.Dp(160), gtx.Dp(160)
						return u.plainField(gtx, "field:package-add", &st.pkg, "libpq-dev", true)
					}),
					kit.Hspace(6),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.rowButton(gtx, addClick, "btn:package-add", "Add")
					}),
				)
			})
		} else if len(items) == 0 {
			items = append(items, u.PlainValue("None", true))
		}
		return flowOnLine(gtx, 6, 6, items...)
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

func (u *SettingsView) imageAdded(gtx layout.Context, p *SpacePage, mac bool) {
	type added struct{ id, label, where, help string }
	rows := []added{
		{"claude", "Claude Code", "/opt/bento/claude", "This Mac's version, for Linux, verified by SHA-256; Codex is at /opt/bento/codex."},
		{"helper", "bento-agent", "/opt/bento/bin", "Fetches the command line, secrets, and home config at start; forwards agent hooks."},
		{"tools", "The tools", tools.StoreDir, "Tool store above, read-only, on PATH after bento's directories."},
		{"home", "Home config", "~/.claude, read-only", "Per Sandbox › Home config; skills per Skills from your home folder."},
		{"worktree", "The worktree", "its own path", "Writable; .bento inside it is read-only."},
	}
	if mac {
		rows = []added{
			{"claude", "Claude Code", "your Mac's claude", "As it is on your Mac: no copy, no download."},
			{"tools", "The tools", "~/Library/Caches/bento/tools", "Tool store above, read-only to the agent, on PATH before your Mac's own tools."},
			{"home", "Home config", "~/.claude", "Per Sandbox › Home config; skills per Skills from your home folder."},
			{"worktree", "The worktree", "its own folder", "Writable; .bento inside it is read-only."},
		}
	}
	st := &u.Settings.Win.Sp.image
	if st.added == nil || st.addedMac != mac {
		st.added, st.addedMac = make([]uiview.SetRow, len(rows)), mac
		for i, r := range rows {
			st.added[i] = uiview.SetRow{Id: "image.added." + r.id, Label: r.label, NoTag: true, Help: r.help, Control: u.Area("image-added:"+r.id, func(gtx layout.Context) layout.Dimensions {
				if !strings.ContainsAny(r.where, "/~") {
					return layout.Inset{Top: 2}.Layout(gtx, u.Label(theme.FontUI, theme.TextSize, theme.Text, r.where).Layout)
				}
				where, access, _ := strings.Cut(r.where, ", ")
				if access != "" {
					access = ", " + access
				}
				return layout.Inset{Top: 2}.Layout(gtx, kit.OneLine(u.Label(theme.FontMono, theme.TextSizeMono, theme.Text, where), u.Label(theme.FontUI, theme.TextSize, theme.Text, access)))
			})}
		}
	}
	if !u.foldRow(gtx, p, "image-added", "Added when an agent starts", kit.Plural(len(rows), "thing", "things")+" of bento's, nothing to set.", theme.TextDim, nil) {
		return
	}
	for _, r := range st.added {
		p.Row(r)
	}
}

func (u *SettingsView) imageOwn(gtx layout.Context, p *SpacePage, mac bool) {
	f := p.D.Sandbox()
	w := &u.Settings.Win.Sp
	p.Heading("image-own", "Your own image", "")
	grey := ""
	if mac {
		grey = "The Mac sandbox has no image: your Dockerfile applies in Docker or the Private VM."
	}
	id := "sandbox-option:" + string(sandbox.OptImage)
	open := w.Toggle(gtx, id) && grey == ""
	value, word := "None: bento's image", "Use a Dockerfile…"
	if f.Sb.Image.Dockerfile != "" {
		value, word = f.Sb.Image.Dockerfile+", built from the main checkout", "Change…"
	}
	if open {
		word = "Hide"
	}
	p.Row(uiview.SetRow{Key: "sandbox.image.dockerfile", Keys: listRowKeys[sandbox.OptImage][1:], Id: "sandbox.image", Label: "Dockerfile", Grey: grey,
		Control: func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(u.Area("sandbox-effect:image", u.PlainValue(value, f.Sb.Image.Dockerfile == ""))),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if grey != "" {
						return layout.Dimensions{}
					}
					return layout.Inset{Left: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return u.rowButton(gtx, w.Click(id), id, word)
					})
				}),
			)
		}})
	if open {
		p.InGroup(inGroupRow(func(gtx layout.Context) layout.Dimensions { return u.inlineList(gtx, f, sandbox.OptImage) }))
	}
}

func (u *SettingsView) toolHeld(space core.ID) (title, typed, why string) {
	st := &u.Settings.Win.Sp.image
	if st.space != space {
		return "", "", ""
	}
	for _, name := range slices.Sorted(maps.Keys(st.bad)) {
		title = name
		if t, ok := tools.Find(name); ok {
			title = t.Title
		}
		return title, strings.TrimSpace(u.Settings.Win.Sp.editor("field:tool-spec:" + name).Text()), st.bad[name]
	}
	return "", "", ""
}

func builtWhy(err string) string {
	if !strings.Contains(err, "\n") {
		return err
	}
	return "The last build failed. docker said: " + said.Why(err)
}
