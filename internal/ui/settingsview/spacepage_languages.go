package settingsview

import (
	"strconv"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/repocheck"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/tools"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func languageLabelWidth(gtx layout.Context) int {
	return min(gtx.Dp(LookLabelColumn), gtx.Constraints.Max.X*2/5) + gtx.Dp(lookRowGap)
}

func (u *SettingsView) imageLanguages(gtx layout.Context, p *SpacePage, ts tools.State) {
	sb := p.D.Sandbox().Sb
	if !sb.On() || u.RepoFiles == nil || p.Sp.Path == "" {
		return
	}
	w := &u.Settings.Win.Sp
	again := w.Click("btn:languages-look-again")
	if again.Clicked(gtx) {
		u.readRepoAgain(p.Sp)
	}
	files, read := u.repoFilesOf(p.Sp)
	looking := u.repoReading(p.Sp)
	top := unit.Dp(4)
	if len(p.Items) > 0 {
		top = 18
	}
	p.Add(top, u.Area("space-section:image-languages", func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return layout.Inset{Bottom: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
				layout.Rigid(u.Label(theme.FontUIBold, theme.TextSize, theme.Text, "Languages").Layout),
				kit.Hspace(8),
				layout.Flexed(1, u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "found in "+p.Sp.Name+"'s files").Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if looking {
						return u.Area("languages-looking", u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "Looking…").Layout)(gtx)
					}
					return u.SmallButton(gtx, again, "btn:languages-look-again", "Look Again", false)
				}),
			)
		})
	}))
	p.NewGroup()
	if !read {
		p.InGroup(inGroupRow(u.Area("languages-reading", u.NoteColour("Reading "+p.Sp.Name+"'s files…", theme.TextDim))))
		return
	}
	repo := u.State().SpaceRepo(p.Sp.ID)
	findings := repocheck.Quiet(repocheck.Check(files.For(u.repoAgentOf(p)), sb), u.Live().Sandboxing.DismissedIn(repo))
	langs := repocheck.LanguagesOf(files, sb, findings)
	if len(langs) == 0 {
		p.InGroup(inGroupRow(u.Area("languages-none", u.NoteColour("No language found in "+p.Sp.Name+"'s files. Tools and caches are added by hand below and in Sandbox › Caches.", theme.TextDim))))
		return
	}
	for _, l := range langs {
		p.InGroup(inGroupRow(u.languageView(gtx, p, repo, l, ts)))
	}
}

func toolVersion(ts tools.State) func(name, spec string) string {
	return func(name, spec string) string {
		if e, ok := ts.Lock[name]; ok && e.Spec == spec && e.Version != "" {
			return e.Version
		}
		return spec
	}
}

func (u *SettingsView) languageView(gtx layout.Context, p *SpacePage, repo string, l repocheck.Found, ts tools.State) layout.Widget {
	w := &u.Settings.Win.Sp
	name := l.Language.Name
	lines := repocheck.Lines(l, p.D.Sandbox().Sb, toolVersion(ts))
	for _, ln := range lines {
		if ln.Finding == nil {
			continue
		}
		x := *ln.Finding
		if w.Click("btn:repo-fix:"+x.ID).Clicked(gtx) && x.Fix.Kind != repocheck.FixNone {
			u.applyRepoFix(p, x)
		}
		if w.Click("btn:repo-dismiss:" + x.ID).Clicked(gtx) {
			u.Sink().Push(core.DismissRepoFinding{Repo: repo, Key: x.Key()})
			u.noteRepoDone(p, repoDone{finding: x, dismissed: true, repo: repo})
		}
	}
	return u.Area("language:"+name, func(gtx layout.Context) layout.Dimensions {
		for _, ln := range lines {
			if ln.Change && w.Click(changeID(name, ln.Label)).Clicked(gtx) {
				u.openCachesSheet(p)
			}
		}
		rows := []layout.FlexChild{
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
					layout.Rigid(u.Label(theme.FontUIMedium, theme.TextSize, theme.Text, name).Layout),
					kit.Hspace(10),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						l := u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, strings.Join(l.From, ", "))
						l.MaxLines = 2
						return u.Area("language-from:"+name, l.Layout)(gtx)
					}),
				)
			}),
		}
		for i, ln := range lines {
			rows = append(rows, kit.Vspace(6), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.languageLineView(gtx, name, i, ln, uiview.IsProposedSpace(p.Sp.ID))
			}))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
	})
}

func (u *SettingsView) languageLineView(gtx layout.Context, name string, i int, ln repocheck.Line, proposed bool) layout.Dimensions {
	w := &u.Settings.Win.Sp
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			col := languageLabelWidth(gtx)
			gtx.Constraints.Min.X, gtx.Constraints.Max.X = col, col
			return layout.Inset{Top: 1}.Layout(gtx, u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, ln.Label).Layout)
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontUI, theme.TextSize, theme.Text, ln.Text)
			l.MaxLines = 3
			return u.Area("language-line:"+name+":"+strconv.Itoa(i), l.Layout)(gtx)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			switch {
			case ln.Finding != nil && ln.Finding.Fix.Kind != repocheck.FixNone:
				x := ln.Finding
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					kit.Hspace(12),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if proposed {
							return layout.Dimensions{}
						}
						return layout.Inset{Right: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return u.SmallButton(gtx, w.Click("btn:repo-dismiss:"+x.ID), "btn:repo-dismiss:"+x.ID, "Not Now", false)
						})
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.SmallButton(gtx, w.Click("btn:repo-fix:"+x.ID), "btn:repo-fix:"+x.ID, x.Fix.Label, false)
					}),
				)
			case ln.Change:
				id := changeID(name, ln.Label)
				return layout.Inset{Left: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.SmallButton(gtx, w.Click(id), id, "Change…", false)
				})
			}
			return layout.Dimensions{}
		}),
	)
}

func changeID(language, label string) string {
	what := "caches"
	if label == repocheck.LineBuilt {
		what = "built"
	}
	return "btn:languages-change:" + language + ":" + what
}

func (u *SettingsView) openCachesSheet(p *SpacePage) {
	w := &u.Settings.Win
	if p.D.Kind() == uiview.DialogNewSpace {
		u.customizeDraft(p.D, uiview.SpaceTabSandbox)
	} else {
		u.ShowSpacePage(p.Sp, uiview.SpaceTabSandbox)
	}
	if w.Sp.Open == nil {
		w.Sp.Open = map[string]bool{}
	}
	w.Sp.Open["sandbox-option:"+string(sandbox.OptCaches)] = true
	w.Jump = uiview.SpaceJump{Pending: true, Space: p.Sp.ID, Tab: uiview.SpaceTabSandbox, Key: "sandbox.caches.*"}
}

func (u *SettingsView) readRepoAgain(sp core.Space) {
	if r := u.RepoReads[sp.Path]; r != nil && r.read == nil {
		r.at = time.Time{}
	}
}

func (u *SettingsView) repoReading(sp core.Space) bool {
	r := u.RepoReads[sp.Path]
	return r != nil && r.read != nil
}
