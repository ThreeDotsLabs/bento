package settingsview

import (
	"maps"
	"path"
	"slices"
	"strconv"
	"strings"

	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/repocheck"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func RepoCheckTitle(missing bool, t core.SandboxType, space string) string {
	where := "the " + t.Name()
	switch t {
	case core.SandboxDocker:
		where = "Docker sandbox"
	case core.SandboxMac:
		where = "the Mac sandbox"
	}
	if !missing {
		return "Nothing missing in " + where + " for " + space
	}
	return "Missing in " + where + " for " + space
}

func readFromWords(fs []repocheck.Finding) string {
	var files, skills []string
	for _, x := range fs {
		if skill, ok := skillOf(x.File); ok {
			if !slices.Contains(skills, skill) {
				skills = append(skills, skill)
			}
			continue
		}
		if !slices.Contains(files, x.File) {
			files = append(files, x.File)
		}
	}
	if len(skills) > 0 {
		files = append(files, kit.Plural(len(skills), "skill", "skills"))
	}
	return strings.Join(files, ", ")
}

func skillOf(p string) (string, bool) {
	_, rest, ok := strings.Cut("/"+p, "/.claude/skills/")
	if !ok {
		return "", false
	}
	name, _, _ := strings.Cut(rest, "/")
	return path.Join(strings.TrimSuffix(strings.TrimSuffix("/"+p, rest), "/.claude/skills/"), name), true
}

func repoHeadingTop(p *SpacePage) unit.Dp {
	if len(p.Items) == 0 {
		return 4
	}
	return 18
}

func (u *SettingsView) repoHeading(title, read string, addAll *widget.Clickable, n int) layout.Widget {
	return u.Area("space-section:repo-check", func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return layout.Inset{Bottom: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					l := u.Label(theme.FontUIBold, theme.TextSizeNote, theme.TextDim, title)
					l.MaxLines = 2
					return l.Layout(gtx)
				}),
				kit.Hspace(10),
				layout.Flexed(1, u.Area("repo-check:read", func(gtx layout.Context) layout.Dimensions {
					l := u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, read)
					l.MaxLines = 1
					return l.Layout(gtx)
				})),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if n < 2 {
						return layout.Dimensions{}
					}
					return layout.Inset{Left: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return u.SmallButton(gtx, addAll, "btn:repo-add-all", "Add All "+strconv.Itoa(n), false)
					})
				}),
			)
		})
	})
}

func (u *SettingsView) repoOnePress(p *SpacePage, shown []repocheck.Finding) []repocheck.Finding {
	var out []repocheck.Finding
	for _, x := range shown {
		if x.OK || x.Tool == "" {
			continue
		}
		switch x.Fix.Kind {
		case repocheck.FixAddTool:
		case repocheck.FixFreeze, repocheck.FixAddPackage:
			if !u.toolsOn() {
				continue
			}
			if u.repoAdding(p, x.Fix) {
				continue
			}
		default:
			continue
		}
		out = append(out, x)
	}
	return out
}

func (u *SettingsView) repoNotesLine(gtx layout.Context, p *SpacePage, found []repocheck.Finding) {
	var names []string
	for _, x := range found {
		if x.Weak && !x.OK {
			names = append(names, x.Tool)
		}
	}
	if len(names) == 0 {
		return
	}
	w := &u.Settings.Win.Sp
	open := w.repoNotesShown[p.Sp.ID]
	toggle := w.Click("btn:repo-notes")
	if toggle.Clicked(gtx) {
		if w.repoNotesShown == nil {
			w.repoNotesShown = map[core.ID]bool{}
		}
		open = !open
		w.repoNotesShown[p.Sp.ID] = open
		u.WakeAt(gtx.Now)
	}
	words, link := strconv.Itoa(len(names))+" more, named only in notes: "+strings.Join(names, ", "), "Show"
	if open {
		words, link = "Named only in notes: "+strings.Join(names, ", "), "Hide"
	}
	p.Add(8, u.Area("repo-check:notes", func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, words)
				l.MaxLines = 2
				return l.Layout(gtx)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.QuietLink(gtx, toggle, "btn:repo-notes", link)
				})
			}),
		)
	}))
}

func (u *SettingsView) repoAgentOf(p *SpacePage) core.AgentKind {
	cmd := ""
	if a := p.D.Agent(); a != nil {
		cmd = a.Values().Command
	}
	if cmd == "" && p.Sp.ID != core.DraftSpaceID && !uiview.IsProposedSpace(p.Sp.ID) {
		cmd = u.SpaceConfigOf(p.Sp, u.Now()).Agent.Command
	}
	return core.AgentKindOf(kit.CmpOr(cmd, string(core.AgentClaude)))
}

func (u *SettingsView) noteRepoAdding(p *SpacePage, x repocheck.Finding) {
	if x.Fix.Kind != repocheck.FixFreeze && x.Fix.Kind != repocheck.FixAddPackage {
		return
	}
	w := &u.Settings.Win.Sp
	if w.repoAddingNow == nil {
		w.repoAddingNow = map[string]repoDone{}
	}
	if w.repoAddFailed == nil {
		w.repoAddFailed = map[string]string{}
	}
	d := repoDone{finding: x}
	deepCopy(p.D.Sandbox().Sb, &d.prev)
	w.repoAddingNow[repoDoneKey(p.Sp.ID, x.ID)] = d
	delete(w.repoAddFailed, repoDoneKey(p.Sp.ID, x.ID))
}

func (u *SettingsView) repoAdding(p *SpacePage, fx repocheck.Fix) bool {
	st := &u.Settings.Win.Sp.tools
	switch fx.Kind {
	case repocheck.FixFreeze:
		_, busy := st.jobs[fx.Tool]
		return busy
	case repocheck.FixAddPackage:
		return slices.Contains(st.pkgJob, fx.Tool) && !slices.Contains(p.D.Sandbox().Sb.Packages, fx.Tool)
	}
	return false
}

func (u *SettingsView) repoAddLoad(x repocheck.Finding) kit.Load {
	st := &u.Settings.Win.Sp.tools
	if x.Fix.Kind == repocheck.FixAddPackage {
		return kit.Load{What: "Debian's snapshot archive is freezing " + x.Fix.Tool + " with the others", Op: "tools/freeze-packages", Since: st.pkgJobAt}
	}
	return kit.Load{What: "bento is freezing " + x.Fix.Tool + ": its version and each platform's file and hash", Op: "tools/freeze", Since: st.jobs[x.Fix.Tool].at}
}

func (u *SettingsView) repoAddsLanded(p *SpacePage) {
	w := &u.Settings.Win.Sp
	sb := p.D.Sandbox().Sb
	for _, k := range slices.Sorted(maps.Keys(w.repoAddingNow)) {
		if !strings.HasPrefix(k, string(p.Sp.ID)+"\x00") {
			continue
		}
		d := w.repoAddingNow[k]
		fx := d.finding.Fix
		if u.repoAdding(p, fx) {
			continue
		}
		delete(w.repoAddingNow, k)
		_, tool := sb.Toolchains[fx.Tool]
		switch {
		case fx.Kind == repocheck.FixFreeze && tool, fx.Kind == repocheck.FixAddPackage && slices.Contains(sb.Packages, fx.Tool):
			u.noteRepoDone(p, d)
		case fx.Kind == repocheck.FixFreeze:
			w.repoAddFailed[k] = kit.CmpOr(w.tools.failed[fx.Tool], "it didn't resolve")
		default:
			w.repoAddFailed[k] = kit.CmpOr(w.tools.pkgFailed, "it didn't resolve")
		}
	}
}

func repoUndo(f *SandboxForm, d repoDone) {
	fx := d.finding.Fix
	switch fx.Kind {
	case repocheck.FixAddTool, repocheck.FixFreeze:
		f.Sb.Toolchains = withTool(f.Sb.Toolchains, fx.Tool, d.prev.Toolchains[fx.Tool])
		var was *core.FrozenTool
		if ft, ok := d.prev.Frozen[fx.Tool]; ok {
			was = &ft
		}
		if _, now := f.Sb.Frozen[fx.Tool]; now || was != nil {
			f.Sb.Frozen = withFrozen(f.Sb.Frozen, fx.Tool, was)
		}
	case repocheck.FixAddPackage:
		names := append([]string{fx.Tool}, fx.Also...)
		added := func(n string) bool { return slices.Contains(names, n) && !slices.Contains(d.prev.Packages, n) }
		f.Sb.Packages = slices.DeleteFunc(slices.Clone(f.Sb.Packages), added)
		if len(f.Sb.Packages) == 0 {
			f.Sb.Packages = nil
		}
		if fp := f.Sb.FrozenPackages; fp != nil {
			next := &core.FrozenPackages{Snapshot: fp.Snapshot, Packages: maps.Clone(fp.Packages)}
			maps.DeleteFunc(next.Packages, func(n string, _ core.FrozenPackage) bool { return added(n) })
			if len(next.Packages) == 0 {
				next = nil
			}
			f.Sb.FrozenPackages = next
		}
	default:
		deepCopy(d.prev, &f.Sb)
	}
}

func (u *SettingsView) repoToolRow(gtx layout.Context, p *SpacePage, x repocheck.Finding, fix, dismiss *widget.Clickable) layout.Dimensions {
	id := x.ID
	w := &u.Settings.Win.Sp
	busy, failed := u.repoAdding(p, x.Fix), w.repoAddFailed[repoDoneKey(p.Sp.ID, x.ID)]
	var greys []string
	for _, g := range []string{x.WhyNot, x.Also} {
		if g != "" {
			greys = append(greys, g)
		}
	}
	if failed != "" && !busy {
		greys = append(greys, "Couldn't add it: "+failed)
	}
	return u.Area("repo-finding:"+id, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 8, Bottom: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							gtx.Constraints.Min.X, gtx.Constraints.Max.X = gtx.Dp(uiview.LabelWidth), gtx.Dp(uiview.LabelWidth)
							return layout.Inset{Top: 2, Right: 12}.Layout(gtx, u.Area("repo-finding-tool:"+id, func(gtx layout.Context) layout.Dimensions {
								l := u.Label(theme.FontMono, theme.TextSizeSmall, theme.Text, x.Tool)
								l.MaxLines = 1
								return l.Layout(gtx)
							}))
						}),
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							says := func(gtx layout.Context) layout.Dimensions {
								l := u.Label(theme.FontUI, theme.TextSize, theme.Text, x.Says)
								l.MaxLines = 0
								return l.Layout(gtx)
							}
							children := []layout.FlexChild{
								layout.Rigid(u.Area("repo-finding-text:"+id, func(gtx layout.Context) layout.Dimensions {
									if x.Full == "" {
										return says(gtx)
									}
									return u.winTip(gtx, "repo-finding-full:"+id, x.Full, says)
								})),
							}
							for i, g := range greys {
								children = append(children, kit.Vspace(3), layout.Rigid(u.Area("repo-finding-help:"+id+":"+strconv.Itoa(i), u.NoteColour(g, theme.TextDim))))
							}
							return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return layout.Inset{Left: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								if busy {
									return u.UnderLoad(gtx, "repo-adding-wait:"+id, u.repoAddLoad(x), layout.Inset{Left: 6}, u.Area("repo-adding:"+id, func(gtx layout.Context) layout.Dimensions {
										return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
											layout.Rigid(u.Loader(theme.TextDim, uiview.LoaderSmall)),
											kit.Hspace(6),
											layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Freezing…").Layout),
										)
									}))
								}
								return u.SmallButton(gtx, fix, "btn:repo-fix:"+id, x.Fix.Label, false)
							})
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if uiview.IsProposedSpace(p.Sp.ID) {
								return layout.Dimensions{}
							}
							return layout.Inset{Left: 10, Top: 3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								return u.QuietLink(gtx, dismiss, "btn:repo-dismiss:"+id, "Not Now")
							})
						}),
					)
				})
			}),
			layout.Rigid(kit.Hline(theme.Border)),
		)
	})(gtx)
}
