package settingsview

import (
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/provenance"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/tools"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type ownSheet struct {
	tab                           int
	step                          int
	repo, addr, name, alsoAt, bin widget.Editor
	tag                           string
	pick                          map[tools.Platform]string
	changing                      tools.Platform
	tags                          bool
	binPath                       string
	picked                        bool
	renamed                       bool
	req                           *OwnFilesRequest
	read                          OwnFilesRead
	newer                         int
	listURL, listRe, listPath     widget.Editor
	listTyped                     time.Time
	listSeeded                    bool
	signIn                        ownSignIn
	newSecret                     *core.Secret
}

func (u *SettingsView) openOwnSheet(p *SpacePage, name, repo string) {
	o := &ownSheet{pick: map[tools.Platform]string{}}
	for _, e := range []*widget.Editor{&o.repo, &o.addr, &o.name, &o.alsoAt, &o.bin, &o.listURL, &o.listRe, &o.listPath} {
		e.SingleLine = true
	}
	o.repo.SetText(repo)
	o.name.SetText(name)
	u.openPanel(&toolsPanel{kind: panelOwn, space: p.Sp.ID, own: o})
}

var ownTabs = []string{"GitHub release", "A file's address", "Go module"}

func (u *SettingsView) ownSheetView(gtx layout.Context, p *SpacePage, pn *toolsPanel) layout.Dimensions {
	o := pn.own
	w := &u.Settings.Win.Sp
	mac := p.D.Sandbox().Sb.Type == core.SandboxMac
	for i := range ownTabs {
		if w.Click("btn:own-tab:"+strconv.Itoa(i)).Clicked(gtx) && i != 2 && i != o.tab {
			o.tab, o.step, o.req, o.read = i, 0, nil, OwnFilesRead{}
		}
	}
	cancel, back := w.Click("btn:own-cancel"), w.Click("btn:own-back")
	if cancel.Clicked(gtx) {
		u.CloseToolsPanel()
		return layout.Dimensions{}
	}
	if back.Clicked(gtx) && o.step > 0 {
		o.step--
		if o.step < 2 {
			o.req, o.read = nil, OwnFilesRead{}
		}
	}
	title := "Add your own tool to " + p.Sp.Name
	if mac {
		title = "Add your own tool · runs on your Mac"
	}
	tabs := u.panelRow("source", "Source", func(gtx layout.Context) layout.Dimensions {
		btns := make([]*widget.Clickable, len(ownTabs))
		ids := make([]string, len(ownTabs))
		for i := range ownTabs {
			btns[i], ids[i] = w.Click("btn:own-tab:"+strconv.Itoa(i)), strconv.Itoa(i)
		}
		return u.segmentedTipsWin(gtx, "btn:own-tab", btns, ownTabs, ids, []string{"", "", "Go modules aren't supported yet; add from a GitHub release or a file address"}, o.tab)
	})
	body := []layout.Widget{tabs}
	var foot string
	var buttons []layout.Widget
	if o.tab == 0 {
		body, foot, buttons = u.ownRelease(gtx, p, pn, body, mac)
	} else {
		body, foot, buttons = u.ownAddress(gtx, p, pn, body, mac)
	}
	if o.step > 0 {
		buttons = append([]layout.Widget{func(gtx layout.Context) layout.Dimensions { return u.Button(gtx, back, "btn:own-back", "Back", false) }}, buttons...)
	} else {
		buttons = append([]layout.Widget{func(gtx layout.Context) layout.Dimensions {
			return u.Button(gtx, cancel, "btn:own-cancel", "Cancel", false)
		}}, buttons...)
	}
	return u.panelFrame(gtx, pn, "own", title, body, foot, buttons...)
}

func repoOf(s string) (string, bool) {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(strings.TrimPrefix(s, "https://"), "http://")
	s = strings.TrimPrefix(s, "github.com/")
	s = strings.TrimSuffix(strings.TrimSuffix(s, "/"), ".git")
	parts := strings.Split(s, "/")
	if len(parts) < 2 || parts[0] == "" || parts[1] == "" {
		return "", false
	}
	return parts[0] + "/" + parts[1], true
}

func (u *SettingsView) ownRelease(gtx layout.Context, p *SpacePage, pn *toolsPanel, body []layout.Widget, mac bool) ([]layout.Widget, string, []layout.Widget) {
	o := pn.own
	w := &u.Settings.Win.Sp
	for {
		if _, ok := o.repo.Update(gtx); !ok {
			break
		}
	}
	repo, ok := repoOf(o.repo.Text())
	var rr OwnReleaseRead
	if ok {
		rr = u.ToolsSrc.OwnRelease(repo, o.tag)
		if rr.Pending {
			u.WakeAt(gtx.Now.Add(200 * time.Millisecond))
		}
	}
	if o.name.Text() == "" && ok {
		o.name.SetText(repo[strings.Index(repo, "/")+1:])
	}
	files := map[tools.Platform]OwnAsset{}
	for _, pl := range tools.Platforms {
		name := o.pick[pl]
		if name == "" {
			name = rr.Matched.Files[pl]
		}
		if i := slices.IndexFunc(rr.Assets, func(a OwnAsset) bool { return a.Name == name }); i >= 0 {
			files[pl] = rr.Assets[i]
		}
	}
	linux := filesFor(files, mac)
	for _, pl := range tools.Platforms {
		if w.Click("btn:own-change:" + string(pl)).Clicked(gtx) {
			if o.changing == pl {
				o.changing = ""
			} else {
				o.changing = pl
			}
		}
		for _, a := range rr.Assets {
			if w.Click("btn:own-asset:" + string(pl) + ":" + a.Name).Clicked(gtx) {
				o.pick[pl], o.changing = a.Name, ""
			}
		}
	}
	for _, t := range rr.Tags {
		if w.Click("btn:own-tag:" + t).Clicked(gtx) {
			o.tag, o.tags, o.pick = t, false, map[tools.Platform]string{}
		}
	}
	if w.Click("btn:own-tags").Clicked(gtx) {
		o.tags = !o.tags
	}
	signIn := w.Click("btn:own-sign-in")
	if signIn.Clicked(gtx) {
		u.GoToAppPage(uiview.PageGitHub)
	}
	download := w.Click("btn:own-download")
	canDownload := ok && !rr.Pending && rr.Err == "" && len(linux) > 0
	if download.Clicked(gtx) && canDownload {
		urls := map[tools.Platform]string{}
		for pl, a := range linux {
			urls[pl] = a.URL
		}
		version := strings.TrimPrefix(rr.Tag, "v")
		o.req = &OwnFilesRequest{Space: p.Sp.ID, Name: strings.TrimSpace(o.name.Text()), Version: version, URLs: urls, Own: core.OwnTool{Source: "github:" + repo}}
		if rr.Private {
			o.req.Own.SignIn = core.SignInGitHub
		}
		o.step = 2
	}
	if o.step < 2 {
		body = append(body, u.panelRow("repo", "Repository", func(gtx layout.Context) layout.Dimensions {
			return u.githubField(gtx, "field:own-repo", &o.repo, "owner/repository, or its github.com address")
		}))
		switch {
		case !ok:
		case rr.Pending && rr.Repo == "":
			body = append(body, u.panelRow("found", "Found", u.loadingLine("own-reading", "Reading "+repo+"'s releases…")),
				func(gtx layout.Context) layout.Dimensions {
					return u.LoadLine(gtx, "own-reading-wait", kit.Load{What: "GitHub is listing " + repo + "'s releases", Op: "tools/own/releases"})
				})
		case rr.Status == 403:
			body = append(body, u.Area("own-limit", u.says("GitHub answered 403: 60 lookups an hour without signing in, used up until "+rr.ResetsAt+".", SbRed())))
			return body, "Signing in with the space's GitHub account gives 5,000 lookups an hour.", []layout.Widget{func(gtx layout.Context) layout.Dimensions {
				return u.Button(gtx, signIn, "btn:own-sign-in", "Sign In with GitHub…", true)
			}}
		case rr.Status == 404 || rr.Status == 401:
			body = append(body, u.Area("own-not-found", u.says("Repository "+repo+" wasn't found, or it's private and the space's GitHub account can't read it.", SbRed())))
		case rr.Err != "":
			body = append(body, u.Area("own-err", u.says("Couldn't read "+repo+": "+rr.Err, SbRed())))
		default:
			body = append(body, u.panelRow("found", "Found", u.says(rr.Repo, theme.Text)))
			switch {
			case rr.Private:
				body = append(body, u.panelRow("signed-in", "Signed in", u.says("as "+rr.Login+", the space's GitHub account", theme.Text),
					u.Area("own-sign-in-allows", u.says("Used by bento only to read "+repo+"'s releases and download files when installing "+o.name.Text()+" for "+p.Sp.Name+". Agents never receive this sign-in. Applies until you remove "+o.name.Text()+" here or sign out in Settings › GitHub.", theme.TextDim))))
			case rr.Login != "":
				body = append(body, u.panelRow("asked", "Asked as", u.says("the space's GitHub account ("+rr.Login+"): 5,000 lookups an hour instead of 60", theme.TextDim)))
			default:
				body = append(body, u.panelRow("asked", "Asked as", u.says("no account: 60 lookups an hour; signing in with GitHub gives 5,000", theme.TextDim)))
			}
			body = append(body, u.panelRow("version", "Version", func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
					layout.Rigid(u.Area("own-tag", u.Label(theme.FontMono, theme.TextSizeNote, theme.Text, rr.Tag).Layout)),
					kit.Hspace(8),
					layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, rr.Published+" · "+strconv.Itoa(rr.Count)+" releases, sorted by bento itself").Layout),
					kit.Hspace(8),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.Link(gtx, w.Click("btn:own-tags"), "btn:own-tags", "Change")
					}),
				)
			}))
			if o.tags {
				body = append(body, u.choiceList("own-tags", rr.Tags, func(t string) string { return "btn:own-tag:" + t }, func(t string) string { return t }))
			}
			body = append(body, u.panelRow("files", "Files", u.ownFileLines(o, rr, files, mac)...))
			if o.changing != "" {
				names := make([]string, len(rr.Assets))
				for i, a := range rr.Assets {
					names[i] = a.Name
				}
				body = append(body, u.choiceList("own-assets", names, func(n string) string { return "btn:own-asset:" + string(o.changing) + ":" + n }, func(n string) string {
					return n + " · " + sizeWords(assetSize(rr.Assets, n))
				}))
			}
			body = append(body, u.panelRow("name", "Name", func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(260))
				gtx.Constraints.Min.X = min(gtx.Constraints.Min.X, gtx.Constraints.Max.X)
				return u.githubField(gtx, "field:own-name", &o.name, "the tool's name under tools:")
			}))
		}
		word := "Download and Check"
		foot := ""
		if missing := missingLinux(linux, mac); len(missing) > 0 && len(linux) > 0 {
			var have []string
			for _, pl := range tools.Platforms {
				if _, ok := linux[pl]; ok {
					have = append(have, string(pl))
				}
			}
			word = "Freeze for " + strings.Join(have, " and ") + " Only"
			foot = "Frozen for " + strings.Join(have, ", ") + " only: agents on " + strings.Join(missing, ", ") + " (an Intel Mac's Docker, a VM on x64) start without it and say why."
		}
		return body, foot, []layout.Widget{func(gtx layout.Context) layout.Dimensions {
			if !canDownload {
				why := "No Linux file found at this address yet: Docker and VM agents need one"
				switch {
				case !ok:
					why = "Type the tool's repository first, owner/name or its address"
				case rr.Pending:
					why = "Reading the repository's releases first"
				case rr.Err != "":
					why = "The address doesn't read: " + rr.Err
				}
				return u.DisabledButton(gtx, "btn:own-download", word, why)
			}
			return u.Button(gtx, download, "btn:own-download", word, true)
		}}
	}
	return u.ownChecked(gtx, p, pn, body, mac)
}

func filesFor(files map[tools.Platform]OwnAsset, mac bool) map[tools.Platform]OwnAsset {
	out := map[tools.Platform]OwnAsset{}
	for pl, a := range files {
		if mac == (pl == tools.MacArm64) || !mac && pl != tools.MacArm64 {
			out[pl] = a
		}
	}
	return out
}

func missingLinux(files map[tools.Platform]OwnAsset, mac bool) []string {
	var out []string
	for _, pl := range tools.Platforms {
		if mac != (pl == tools.MacArm64) {
			continue
		}
		if _, ok := files[pl]; !ok {
			out = append(out, string(pl))
		}
	}
	return out
}

func assetSize(as []OwnAsset, name string) int64 {
	for _, a := range as {
		if a.Name == name {
			return a.Size
		}
	}
	return 0
}

func sizeWords(n int64) string {
	switch {
	case n >= 1<<30:
		return strconv.FormatFloat(float64(n)/1e9, 'f', 1, 64) + " GB"
	case n >= 1e6:
		return strconv.FormatFloat(float64(n)/1e6, 'f', 1, 64) + " MB"
	case n >= 1e3:
		return strconv.FormatFloat(float64(n)/1e3, 'f', 0, 64) + " kB"
	}
	return strconv.FormatInt(n, 10) + " bytes"
}

func (u *SettingsView) ownFileLines(o *ownSheet, rr OwnReleaseRead, files map[tools.Platform]OwnAsset, mac bool) []layout.Widget {
	w := &u.Settings.Win.Sp
	var out []layout.Widget
	for _, pl := range tools.Platforms {
		if mac != (pl == tools.MacArm64) {
			continue
		}
		a, ok := files[pl]
		out = append(out, u.Area("own-file:"+string(pl), func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Dp(96)
					return u.Label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, string(pl)).Layout(gtx)
				}),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					if !ok {
						return u.Label(theme.FontUI, theme.TextSizeSmall, SbRed(), "no file in "+rr.Tag+" for "+string(pl)).Layout(gtx)
					}
					return kit.OneLine(u.Label(theme.FontMono, theme.TextSizeSmall, theme.Text, a.Name),
						u.Label(theme.FontUI, theme.TextSizeSmall, theme.Text, " · "+sizeWords(a.Size)))(gtx)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					word := "Change"
					if !ok {
						word = "Pick a File"
					}
					return u.Link(gtx, w.Click("btn:own-change:"+string(pl)), "btn:own-change:"+string(pl), word)
				}),
			)
		}))
	}
	why := rr.Matched.Why
	if len(rr.Matched.LeftOut) > 0 {
		left := rr.Matched.LeftOut
		if len(left) > 6 {
			left = append(slices.Clone(left[:6]), "…")
		}
		if why != "" {
			why += "; "
		}
		why += "left out: " + strings.Join(left, ", ")
	}
	if why != "" {
		out = append(out, u.Area("own-picked", u.says(why, theme.TextDim)))
	}
	return out
}

func (u *SettingsView) choiceList(id string, items []string, idOf, words func(string) string) layout.Widget {
	w := &u.Settings.Win.Sp
	return func(gtx layout.Context) layout.Dimensions {
		return u.Area(id, func(gtx layout.Context) layout.Dimensions {
			return InWell(gtx, wellAlone, func(gtx layout.Context) layout.Dimensions {
				var rows []layout.FlexChild
				for i, it := range items {
					if i == 12 {
						rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return layout.UniformInset(8).Layout(gtx, u.says(strconv.Itoa(len(items)-12)+" more", theme.TextDim))
						}))
						break
					}
					rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.ClickRow(gtx, w.Click(idOf(it)), idOf(it), false, LookLine, func(gtx layout.Context) layout.Dimensions {
							return layout.Inset{Left: 8, Right: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								l := u.Label(theme.FontMono, theme.TextSizeNote, theme.Text, words(it))
								l.MaxLines = 1
								return l.Layout(gtx)
							})
						})
					}))
				}
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
			})
		})(gtx)
	}
}

func (u *SettingsView) loadingLine(id, text string) layout.Widget {
	return u.Area(id, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(u.Loader(theme.TextDim, uiview.LoaderSmall)),
			kit.Hspace(8),
			layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, text).Layout),
		)
	})
}

func (u *SettingsView) ownAddress(gtx layout.Context, p *SpacePage, pn *toolsPanel, body []layout.Widget, mac bool) ([]layout.Widget, string, []layout.Widget) {
	o := pn.own
	w := &u.Settings.Win.Sp
	for {
		if _, ok := o.addr.Update(gtx); !ok {
			break
		}
	}
	addr := strings.TrimSpace(o.addr.Text())
	var ar OwnAddressRead
	if strings.HasPrefix(addr, "https://") {
		ar = u.ToolsSrc.OwnAddress(addr)
		if ar.Pending {
			u.WakeAt(gtx.Now.Add(200 * time.Millisecond))
		}
	}
	if o.name.Text() == "" && ar.Found {
		o.name.SetText(nameFromAddress(addr))
	}
	use := w.Click("btn:own-use-pattern")
	look := w.Click("btn:own-look-inside")
	urls := map[tools.Platform]string{}
	for pl, c := range ar.Platforms {
		if c.Found && mac == (pl == tools.MacArm64) {
			urls[pl] = c.URL
		}
	}
	if !ar.Found && addr != "" && ar.Status == 0 && !ar.Pending && ar.Err == "" {
		urls[tools.LinuxArm64] = addr
	}
	if use.Clicked(gtx) && len(urls) > 0 {
		o.step = 1
	}
	version := ar.Pattern.Version
	list := u.ownListRead(gtx, o)
	listOK := o.newer == 0 || list.Err == "" && !list.Pending && len(list.Listed) > 0
	if look.Clicked(gtx) && len(urls) > 0 && listOK {
		src := ar.Pattern.Text
		if src == "" {
			src = addr
		}
		o.req = &OwnFilesRequest{Space: p.Sp.ID, Name: strings.TrimSpace(o.name.Text()), Version: version, URLs: urls, Own: core.OwnTool{Source: src}}
		if o.newer > 0 {
			o.req.Own.VersionList = strings.TrimSpace(o.listURL.Text())
			if o.newer == 1 {
				o.req.Own.VersionRegex = strings.TrimSpace(o.listRe.Text())
			} else {
				o.req.Own.VersionJSONPath = strings.TrimSpace(o.listPath.Text())
			}
		}
		o.step = 2
	}
	switch o.step {
	case 0:
		body = append(body, u.panelRow("address", "Address", func(gtx layout.Context) layout.Dimensions {
			return u.githubField(gtx, "field:own-address", &o.addr, "https://… the address of one platform's file")
		}))
		switch {
		case addr == "":
		case ar.Pending:
			body = append(body, u.panelRow("found", "Found in it", u.loadingLine("own-reading", "Reading the address and asking for the other platforms' files…")))
		case ar.Status == 401 || ar.Status == 403:
			pl := tools.LinuxArm64
			v := ""
			if pt, ok := tools.FindPattern(addr); ok {
				pl, v = pt.Platform, pt.Version
			}
			if o.name.Text() == "" {
				o.name.SetText(nameFromAddress(addr))
			}
			return u.ownSignInRows(gtx, p, o, addr, ar.Status, v, map[tools.Platform]string{pl: addr}, body)
		case ar.Err != "":
			body = append(body, u.Area("own-err", u.says("Couldn't read the address: "+ar.Err, SbRed())))
		case !ar.Found:
			body = append(body, u.panelRow("found", "Found in it", u.says("no version and platform in this address: it is taken as it is, for "+string(tools.LinuxArm64)+" only", theme.TextDim)))
		default:
			body = append(body,
				u.panelRow("found", "Found in it", u.says("version "+ar.Pattern.Version+" · platform "+string(ar.Pattern.Platform)+" · "+ar.Format, theme.Text)),
				u.panelRow("pattern", "Pattern", u.monoLines(ar.Pattern.Text, theme.Text)),
				u.panelRow("platforms", "Per platform", u.candidateLines(ar, mac)...),
			)
		}
		if addr != "" && !ar.Pending {
			body = append(body, u.panelRow("name", "Name", func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(260))
				gtx.Constraints.Min.X = min(gtx.Constraints.Min.X, gtx.Constraints.Max.X)
				return u.githubField(gtx, "field:own-name", &o.name, "the tool's name under tools:")
			}))
		}
		return body, "", []layout.Widget{func(gtx layout.Context) layout.Dimensions {
			if len(urls) == 0 || strings.TrimSpace(o.name.Text()) == "" {
				why := "Name the tool first: it is its key under tools:"
				if len(urls) == 0 {
					why = "The pattern gives no file to download yet"
				}
				return u.DisabledButton(gtx, "btn:own-use-pattern", "Use This Pattern", why)
			}
			return u.Button(gtx, use, "btn:own-use-pattern", "Use This Pattern", true)
		}}
	case 1:
		v := version
		if v == "" {
			v = "the address's file"
		}
		if !o.listSeeded {
			o.listSeeded = true
			o.listURL.SetText(addr[:strings.LastIndex(addr, "/")+1])
			o.listRe.SetText(listPattern(ar.Pattern.Text))
		}
		modes := []string{"none", "listing", "json"}
		btns := []*widget.Clickable{w.Click("btn:own-newer:none"), w.Click("btn:own-newer:listing"), w.Click("btn:own-newer:json")}
		for i, b := range btns {
			if b.Clicked(gtx) && o.newer != i {
				o.newer, o.listTyped = i, time.Time{}
			}
		}
		help := "With none, " + v + " stays until you change it, and no \"available\" line shows."
		switch o.newer {
		case 1:
			help = "Reads a listing page using a pattern whose first capture group is the version. bento sorts results and skips pre-releases."
		case 2:
			help = "Reads a JSON address at a path such as .releases[].version or .tags[]. bento sorts results and skips pre-releases."
		}
		body = append(body,
			u.panelRow("version", "Version", u.monoLines(v, theme.Text)),
			u.panelRow("newer", "Newer versions from", func(gtx layout.Context) layout.Dimensions {
				return u.segmentedTipsWin(gtx, "btn:own-newer", btns, []string{"none", "a listing page", "a JSON address"}, modes, []string{"", "", ""}, o.newer)
			}, u.Area("own-newer-help", u.says(help, theme.TextDim))),
		)
		if o.newer > 0 {
			field := func(id string, ed *widget.Editor, hint string) layout.Widget {
				return func(gtx layout.Context) layout.Dimensions {
					return u.githubField(gtx, id, ed, hint)
				}
			}
			body = append(body, u.panelRow("list-url", "Address", field("field:own-list-url", &o.listURL, "https://… a page that lists the versions")))
			if o.newer == 1 {
				body = append(body, u.panelRow("list-re", "Pattern", field("field:own-list-re", &o.listRe, `tool-(\d+\.\d+\.\d+)-linux`)))
			} else {
				body = append(body, u.panelRow("list-path", "JSON path", field("field:own-list-path", &o.listPath, ".releases[].version")))
			}
			body = append(body, u.panelRow("list-found", "Found", u.listFoundLine(list, version)))
		}
		return body, "", []layout.Widget{func(gtx layout.Context) layout.Dimensions {
			if !listOK {
				why := "No versions found at the address yet"
				switch {
				case list.Pending:
					why = "Reading the versions first"
				case list.Err != "":
					why = "The list of versions doesn't read: " + list.Err
				}
				return u.DisabledButton(gtx, "btn:own-look-inside", "Download and Look Inside", why)
			}
			return u.Button(gtx, look, "btn:own-look-inside", "Download and Look Inside", true)
		}}
	}
	return u.ownChecked(gtx, p, pn, body, mac)
}

func nameFromAddress(addr string) string {
	file := addr[strings.LastIndex(addr, "/")+1:]
	for i, r := range file {
		if r >= '0' && r <= '9' && i > 0 && (file[i-1] == '-' || file[i-1] == '_' || file[i-1] == 'v') {
			name := strings.TrimRight(file[:i], "-_v")
			return strings.TrimSuffix(name, "-cli")
		}
	}
	return strings.SplitN(file, ".", 2)[0]
}

func (u *SettingsView) candidateLines(ar OwnAddressRead, mac bool) []layout.Widget {
	var out []layout.Widget
	for _, pl := range tools.Platforms {
		if mac != (pl == tools.MacArm64) {
			continue
		}
		c, ok := ar.Platforms[pl]
		file, said, ink, mark := "", "not found at the pattern's addresses", SbRed(), kit.StepFailed
		if ok && c.Found {
			file, said, ink, mark = path.Base(c.URL), "", uiview.SbGreen(), kit.StepDone
			if c.Size > 0 {
				said = " · " + sizeWords(c.Size)
			}
		}
		out = append(out, u.Area("own-candidate:"+string(pl), func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Dp(96)
					return u.Label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, string(pl)).Layout(gtx)
				}),
				layout.Rigid(u.StepMarkOn(theme.TextSizeSmall, mark)),
				kit.Hspace(6),
				layout.Flexed(1, kit.OneLine(u.Label(theme.FontMono, theme.TextSizeSmall, ink, file),
					u.Label(theme.FontUI, theme.TextSizeSmall, ink, said))),
			)
		}))
	}
	return out
}

func downloadFailed(why string) string {
	if strings.HasSuffix(why, ".") {
		return "Couldn't download it. " + why
	}
	return "Couldn't download it: " + why
}

func (u *SettingsView) ownChecked(gtx layout.Context, p *SpacePage, pn *toolsPanel, body []layout.Widget, mac bool) ([]layout.Widget, string, []layout.Widget) {
	o := pn.own
	w := &u.Settings.Win.Sp
	if o.req == nil {
		return body, "", nil
	}
	o.read = u.ToolsSrc.OwnFiles(*o.req)
	r := o.read
	if r.Pending {
		u.WakeAt(gtx.Now.Add(200 * time.Millisecond))
		body = append(body, u.panelRow("files", "Files", u.loadingLine("own-downloading", "Downloading and checking "+filesWord(len(o.req.URLs))+"…")))
		wait := r.Wait
		body = append(body, func(gtx layout.Context) layout.Dimensions { return u.WaitLine(gtx, "own-wait", wait) })
		return body, "", nil
	}
	if r.Err != "" {
		body = append(body, u.Area("own-err", u.says(downloadFailed(r.Err), SbRed())))
		return body, "", nil
	}
	single := len(r.Inside) == 1 && !r.Inside[0].Dir
	execs := insideExecs(r.Inside)
	if !o.picked {
		o.binPath = defaultBinPath(r.Inside)
		o.picked = true
	}
	for _, e := range r.Inside {
		if (e.Dir || e.Exec) && w.Click("btn:own-folder:"+e.Path).Clicked(gtx) {
			if e.Dir {
				o.binPath = e.Path
			} else {
				o.binPath = path.Dir(e.Path)
				if o.binPath == "." {
					o.binPath = ""
				}
			}
		}
	}
	rename := w.Click("btn:own-rename")
	if rename.Clicked(gtx) {
		o.renamed = !o.renamed
		if o.bin.Text() == "" {
			o.bin.SetText(o.req.Name)
		}
	}
	whereSrc := w.Click("btn:own-source")
	if whereSrc.Clicked(gtx) {
		sr := SourceRead{Sources: r.Sources}
		u.openPanel(&toolsPanel{kind: panelSource, space: p.Sp.ID, name: o.req.Name, ft: r.Frozen, read: &sr, back: pn})
	}
	freeze := w.Click("btn:own-freeze")
	noCommand := !single && len(execs) == 0 && o.binPath == ""
	if freeze.Clicked(gtx) && !noCommand {
		u.freezeOwn(p, o)
		u.CloseToolsPanel()
		return body, "", nil
	}
	version := r.Frozen.Version
	var hashes []string
	for _, pl := range tools.Platforms {
		if f, ok := r.Frozen.Files[string(pl)]; ok {
			hashes = append(hashes, padRight(string(pl), 12)+ellipsisHash(f.Checksum)+" · "+sizeWords(r.Sizes[pl]))
		}
	}
	body = append(body, u.panelRow("version", "Version", u.says(version+" · "+filesWord(len(r.Frozen.Files))+" downloaded", theme.Text)))
	checked := []layout.Widget{}
	if s := firstSource(SourceRead{Sources: r.Sources}); s != nil {
		var good []string
		for _, pr := range s.Proofs {
			if pr.Level > provenance.LevelYours {
				good = append(good, pr.Words)
			}
		}
		if len(good) > 0 {
			checked = append(checked, u.Area("own-checked", u.says(strings.Join(good, "; "), uiview.SbGreen())))
		} else {
			checked = append(checked, u.Area("own-checked", u.says("no checksum from its author at this address: Freeze records the hashes you see", uiview.SbAmber())))
		}
	}
	checked = append(checked, u.monoLines(strings.Join(hashes, "\n"), theme.TextDim))
	body = append(body, u.panelRow("checked", "Checked by", checked...))
	switch {
	case single:
		cmd := o.req.Name
		if o.renamed && strings.TrimSpace(o.bin.Text()) != "" {
			cmd = strings.TrimSpace(o.bin.Text())
		}
		lines := []layout.Widget{func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
				layout.Rigid(u.Area("own-inside", u.Label(theme.FontUI, theme.TextSizeNote, theme.Text, "a single file → the command "+cmd).Layout)),
				kit.Hspace(8),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.Link(gtx, rename, "btn:own-rename", "Change the Name")
				}),
			)
		}}
		if o.renamed {
			lines = append(lines, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(220))
				gtx.Constraints.Min.X = min(gtx.Constraints.Min.X, gtx.Constraints.Max.X)
				return u.githubField(gtx, "field:own-bin", &o.bin, "the command's name")
			})
		}
		body = append(body, u.panelRow("inside", "Inside", lines...))
	case noCommand:
		body = append(body, u.Area("own-no-command", u.says("No executable file at the top, in bin/ or in a folder's bin/. Pick the command:", uiview.SbAmber())))
		body = append(body, u.panelRow("inside", "Inside", u.insideTree(o, r.Inside, true)))
	default:
		body = append(body, u.panelRow("inside", "Inside", u.insideTree(o, r.Inside, false)))
		folder := o.binPath
		if folder == "" {
			folder = "the archive's top"
		}
		body = append(body, u.panelRow("commands", "Commands", u.says("from "+folder+" on PATH · pick another folder in the tree", theme.Text)))
	}
	body = append(body, u.panelRow("path", "On PATH", u.says("yes, for agents in "+p.Sp.Name, theme.Text)))
	if r.Tried != "" || r.TriedErr != "" {
		body = append(body, u.panelRow("tried", "Tried", u.triedLines(gtx, p, r)...))
	}
	hint := "/usr/local/bin/" + o.req.Name + " (optional)"
	if o.binPath != "" && strings.Contains(o.binPath, "/") {
		hint = "/opt/" + strings.SplitN(o.binPath, "/", 2)[0] + " (optional, the whole folder)"
	}
	body = append(body, u.panelRow("also-at", "Also at", func(gtx layout.Context) layout.Dimensions {
		field := func(gtx layout.Context) layout.Dimensions {
			if mac {
				gtx = gtx.Disabled()
			}
			gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(360))
			gtx.Constraints.Min.X = min(gtx.Constraints.Min.X, gtx.Constraints.Max.X)
			return u.githubField(gtx, "field:own-also-at", &o.alsoAt, hint)
		}
		if !mac {
			return field(gtx)
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(field),
			layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "The Mac sandbox can't write outside the worktree and bento's folders, so the command is on PATH only.").Layout),
		)
	}))
	if strings.HasPrefix(o.req.Own.Source, "github:") {
		body = append(body, u.panelRow("where", "Source", func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.Link(gtx, whereSrc, "btn:own-source", "Where It Comes From ›")
				}),
				kit.Hspace(8),
				layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "who built it, from which commit, the full hashes").Layout),
			)
		}))
	} else {
		signIn := u.says("none needed", theme.TextDim)
		if own := o.req.Own; own.SignIn != "" && own.SignIn != core.SignInGitHub {
			name, scheme := tools.SignInHeader(own)
			signIn = u.Area("own-signed-in", u.says(name+": "+strings.TrimSpace(scheme+" ‹"+own.SignIn+"›")+", only to "+hostOfURL(firstFileURL(o.req.URLs))+", only while bento downloads it", theme.Text))
		}
		body = append(body, u.panelRow("sign-in", "Sign-in", signIn),
			u.panelRow("read-source", "Read its source", u.says("not offered: an archive without a repository", theme.TextDim)))
	}
	word := "Freeze " + version
	foot := "Freeze writes the version and " + hashesWord(len(r.Frozen.Files)) + " to space.yml"
	if !single && o.binPath != "" {
		foot = "Freeze writes the version, " + hashesWord(len(r.Frozen.Files)) + " and " + o.binPath + " to space.yml"
	}
	if noCommand {
		foot = "Nothing goes on PATH until you pick the command."
	}
	return body, foot, []layout.Widget{func(gtx layout.Context) layout.Dimensions {
		if noCommand {
			return u.DisabledButton(gtx, "btn:own-freeze", word, "Pick the command first: nothing goes on PATH until you do")
		}
		return u.Button(gtx, freeze, "btn:own-freeze", word, true)
	}}
}

func insideExecs(in []OwnEntry) []OwnEntry {
	var out []OwnEntry
	for _, e := range in {
		if e.Exec && !e.Dir {
			out = append(out, e)
		}
	}
	return out
}

func defaultBinPath(in []OwnEntry) string {
	has := func(p string) bool {
		return slices.ContainsFunc(in, func(e OwnEntry) bool { return e.Dir && e.Path == p })
	}
	if has("bin") {
		return "bin"
	}
	for _, e := range in {
		if e.Dir && strings.Count(e.Path, "/") == 1 && strings.HasSuffix(e.Path, "/bin") {
			return e.Path
		}
	}
	return ""
}

func (u *SettingsView) insideTree(o *ownSheet, in []OwnEntry, files bool) layout.Widget {
	w := &u.Settings.Win.Sp
	return func(gtx layout.Context) layout.Dimensions {
		var rows []layout.FlexChild
		for _, e := range in {
			depth := strings.Count(e.Path, "/")
			if depth > 2 || !e.Dir && !files && depth > 0 {
				continue
			}
			name, said := path.Base(e.Path), ""
			if e.Dir {
				name += "/"
				var execs []string
				for _, x := range in {
					if x.Exec && !x.Dir && path.Dir(x.Path) == e.Path {
						execs = append(execs, path.Base(x.Path))
					}
				}
				if len(execs) > 0 {
					if len(execs) > 3 {
						execs = append(execs[:3], "…")
					}
					name += " · " + strings.Join(execs, ", ") + " (executables)"
				}
			} else if e.ScriptHead != "" {
				said = " · a script, " + e.ScriptHead
			}
			on := e.Path == o.binPath || !e.Dir && path.Dir(e.Path) == o.binPath && files
			id := "btn:own-folder:" + e.Path
			rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = 0
				return layout.Inset{Left: unit.Dp(14 * depth), Bottom: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					if !e.Dir && !files {
						return kit.OneLine(u.Label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, name),
							u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, said))(gtx)
					}
					return u.Chip(gtx, w.Click(id), id, name+said, on)
				})
			}))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
	}
}

func (u *SettingsView) freezeOwn(p *SpacePage, o *ownSheet) {
	f := p.D.Sandbox()
	r := o.read
	ft := r.Frozen
	name := o.req.Name
	own := o.req.Own
	if ft.Own != nil {
		own = *ft.Own
	}
	if len(o.read.Inside) == 1 && !o.read.Inside[0].Dir {
		own.Bin = name
		if o.renamed && strings.TrimSpace(o.bin.Text()) != "" {
			own.Bin = strings.TrimSpace(o.bin.Text())
		}
	} else {
		own.BinPath = o.binPath
	}
	if f.Sb.Type != core.SandboxMac {
		own.AlsoAt = strings.TrimSpace(o.alsoAt.Text())
	}
	ft.Own = &own
	ft.For = ft.Version
	f.Sb.Toolchains = withTool(f.Sb.Toolchains, name, ft.Version)
	f.Sb.Frozen = withFrozen(f.Sb.Frozen, name, &ft)
	if s := o.newSecret; s != nil && !slices.ContainsFunc(f.Sb.Secrets, func(x core.Secret) bool { return x.Name == s.Name }) {
		f.Sb.Secrets = append(slices.Clone(f.Sb.Secrets), *s)
	}
	st := &u.Settings.Win.Sp.tools
	st.added[p.Sp.ID] = append(st.added[p.Sp.ID], name+" "+ft.Version+" added")
	u.Settings.Win.nextWhat = name + " " + ft.Version + " frozen in space.yml with " + hashesWord(len(ft.Files)) + ", for " + whoOf(p.D.SaveFor().Project)
}

func listPattern(pattern string) string {
	file := pattern[strings.LastIndex(pattern, "/")+1:]
	before, after, ok := strings.Cut(file, "{{version}}")
	if !ok {
		return ""
	}
	after, _, _ = strings.Cut(after, "{{arch}}")
	return regexp.QuoteMeta(before) + `(\d+(?:\.\d+)*)` + regexp.QuoteMeta(after)
}

func (u *SettingsView) ownListRead(gtx layout.Context, o *ownSheet) VersionsRead {
	if o.newer == 0 {
		return VersionsRead{}
	}
	for _, ed := range []*widget.Editor{&o.listURL, &o.listRe, &o.listPath} {
		for {
			ev, ok := ed.Update(gtx)
			if !ok {
				break
			}
			if _, ok := ev.(widget.ChangeEvent); ok {
				o.listTyped = gtx.Now
			}
		}
	}
	addr := strings.TrimSpace(o.listURL.Text())
	re, path := strings.TrimSpace(o.listRe.Text()), strings.TrimSpace(o.listPath.Text())
	if o.newer == 1 {
		path = ""
	} else {
		re = ""
	}
	switch {
	case !strings.HasPrefix(addr, "https://"):
		return VersionsRead{Err: "the address is an https:// one"}
	case re == "" && path == "":
		return VersionsRead{Err: map[bool]string{true: "a pattern reads the page", false: "a JSON path reads the answer"}[o.newer == 1]}
	}
	if wait := o.listTyped.Add(600 * time.Millisecond); gtx.Now.Before(wait) {
		u.WakeAt(wait)
		return VersionsRead{Pending: true}
	}
	r := u.ToolsSrc.OwnVersions(addr, re, path)
	if r.Pending {
		u.WakeAt(gtx.Now.Add(200 * time.Millisecond))
	}
	return r
}

func (u *SettingsView) listFoundLine(r VersionsRead, version string) layout.Widget {
	switch {
	case r.Pending:
		return u.loadingLine("own-list-reading", "Reading the address…")
	case r.Err != "":
		return u.Area("own-list-found", u.says(r.Err, SbRed()))
	case len(r.Listed) == 0:
		return u.Area("own-list-found", u.says("no release there: nothing matches, or only pre-releases do", SbRed()))
	}
	shown := r.Listed[:min(4, len(r.Listed))]
	text := kit.Plural(len(r.Listed), "release", "releases") + ", newest first: " + strings.Join(shown, " · ")
	if len(r.Listed) > len(shown) {
		text += " · …"
	}
	text += " (sorted by bento; pre-releases left out)"
	if n := tools.NewerListed(r.Listed, version); n != "" && version != "" {
		text += ". With " + version + " frozen, " + n + " shows as available."
	}
	return u.Area("own-list-found", u.says(text, uiview.SbGreen()))
}

func (u *SettingsView) triedLines(gtx layout.Context, p *SpacePage, r OwnFilesRead) []layout.Widget {
	if r.TriedErr == "" {
		return []layout.Widget{u.Area("own-tried", u.says(r.Tried+" · in a throwaway container of bento's image, no network", uiview.SbGreen()))}
	}
	ink := SbRed()
	if strings.HasPrefix(r.TriedErr, "not tried") {
		ink = uiview.SbAmber()
	}
	lines := []layout.Widget{u.Area("own-tried", u.says(r.TriedErr, ink))}
	if r.TriedMissing == "" {
		return lines
	}
	f := p.D.Sandbox()
	st := &u.Settings.Win.Sp.tools
	text := "bento's image doesn't include " + r.TriedMissing + ". "
	if r.TriedPackage == "" {
		lines = append(lines, u.Area("own-tried-missing", u.says(text+r.TriedWhy+".", theme.TextDim)))
		return lines
	}
	add := u.Settings.Win.Sp.Click("btn:own-tried-add:" + r.TriedPackage)
	have := slices.Contains(f.Sb.Packages, r.TriedPackage) || slices.Contains(st.pkgJob, r.TriedPackage)
	if add.Clicked(gtx) && !have && f.Sb.Type != core.SandboxMac {
		st.pkgFailed = ""
		st.pkgJob = append(slices.Clone(f.Sb.Packages), r.TriedPackage)
		have = true
	}
	lines = append(lines, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(u.Area("own-tried-missing", u.says(text+r.TriedWhy+".", theme.TextDim))),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if have {
					return u.Area("own-tried-added", u.says(r.TriedPackage+" is among the Debian packages: Freeze, then try again at the next start", theme.TextDim))(gtx)
				}
				return u.Link(gtx, add, "btn:own-tried-add:"+r.TriedPackage, "Add "+r.TriedPackage+" to the Debian Packages")
			}),
		)
	})
	return lines
}

func firstFileURL(urls map[tools.Platform]string) string {
	for _, p := range tools.Platforms {
		if u, ok := urls[p]; ok {
			return u
		}
	}
	return ""
}
