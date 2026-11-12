package ui

import (
	"slices"
	"strings"
	"time"

	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/repocheck"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type RepoFilesSource interface {
	RepoFiles(root string) repocheck.Files
}

func (u *UI) SetRepoFiles(s RepoFilesSource) { u.repoFiles = s }

const repoCheckEvery = 5 * time.Second

type repoRead struct {
	files repocheck.Files
	at    time.Time
	done  bool
	read  chan repocheck.Files
}

func (u *UI) repoFilesOf(sp core.Space) (repocheck.Files, bool) {
	if u.repoFiles == nil || sp.Path == "" {
		return repocheck.Files{}, false
	}
	if u.repoReads == nil {
		u.repoReads = map[string]*repoRead{}
	}
	r := u.repoReads[sp.Path]
	if r == nil {
		r = &repoRead{}
		u.repoReads[sp.Path] = r
	}
	if r.read != nil {
		select {
		case f := <-r.read:
			r.files, r.at, r.done, r.read = f, u.now, true, nil
		default:
			u.wakeAt(u.now.Add(40 * time.Millisecond))
		}
	}
	if r.read == nil && (!r.done || u.now.Sub(r.at) >= repoCheckEvery) {
		ch := make(chan repocheck.Files, 1)
		src, root := u.repoFiles, sp.Path
		read := func() { ch <- src.RepoFiles(root) }
		r.read = ch
		if u.spaceCfgReads == nil {
			read()
		} else {
			u.spaceCfgReads(read)
		}
		if r.done {
			u.wakeAt(u.now.Add(repoCheckEvery))
		} else {
			u.wakeAt(u.now.Add(40 * time.Millisecond))
		}
	}
	return r.files, r.done
}

func (u *UI) repoCheckSection(gtx layout.Context, p *spacePage) {
	f := &p.d.sandbox
	if p.sp.NoGit && p.sp.Path == "" || !f.sb.On() {
		return
	}
	files, ok := u.repoFilesOf(p.sp)
	if !ok {
		return
	}
	repo := u.state.SpaceRepo(p.sp.ID)
	if p.sp.ID == core.DraftSpaceID {
		repo = p.sp.Path
	}
	all := repocheck.Check(files, f.sb)
	dismissed := u.live().Sandboxing.DismissedIn(repo)
	if d := u.dialog; p.sp.ID == core.DraftSpaceID && d.isDraft() {
		for _, c := range d.draft.held {
			if x, ok := c.(core.DismissRepoFinding); ok {
				dismissed = append(dismissed, x.Key)
			}
		}
	}
	found := repocheck.Quiet(all, dismissed)
	done := u.repoDoneOf(p, found)
	if len(all) == 0 && len(done) == 0 {
		return
	}
	var read []string
	for _, x := range all {
		if !containsString(read, x.File) {
			read = append(read, x.File)
		}
	}
	p.heading("repo-check", "For "+p.sp.Name+", from its files", "what "+presetName(f.sb.Type)+" does with them · read from "+strings.Join(read, ", "))
	for _, x := range found {
		p.add(0, func(gtx layout.Context) layout.Dimensions { return u.repoFindingRow(gtx, p, repo, x) })
	}
	for _, k := range done {
		p.add(0, func(gtx layout.Context) layout.Dimensions { return u.repoDoneRow(gtx, p, k) })
	}
	if len(found) == 0 && len(done) == 0 {
		p.text("repo-check:quiet", plural(len(all), "finding", "findings")+" dismissed: each speaks again once its file changes.")
	}
}

func repoDoneKey(sp core.ID, id string) string { return string(sp) + "\x00" + id }

func (u *UI) repoDoneOf(p *spacePage, found []repocheck.Finding) []string {
	w := &u.settings.win.sp
	var keys []string
	for k, d := range w.repoDone {
		if !strings.HasPrefix(k, string(p.sp.ID)+"\x00") {
			continue
		}
		if i := slices.IndexFunc(found, func(x repocheck.Finding) bool { return x.ID == d.finding.ID }); i >= 0 {
			if !found[i].OK {
				delete(w.repoDone, k)
			}
			continue
		}
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

func (u *UI) repoDoneRow(gtx layout.Context, p *spacePage, key string) layout.Dimensions {
	w := &u.settings.win.sp
	d, ok := w.repoDone[key]
	if !ok {
		return layout.Dimensions{}
	}
	id := d.finding.ID
	undo := w.click("btn:repo-undo:" + id)
	if undo.Clicked(gtx) {
		delete(w.repoDone, key)
		if d.dismissed {
			u.sink.Push(core.DismissRepoFinding{Repo: d.repo, Key: d.finding.Key(), Back: true})
		} else {
			deepCopy(d.prev, &p.d.sandbox.sb)
		}
		u.wakeAt(gtx.Now)
	}
	text, ink := "✓ "+repoFixedWords(d.finding.Fix), sbGreen()
	if d.dismissed {
		text, ink = "Dismissed: "+d.finding.Text+" · speaks again once "+d.finding.File+" changes", theme.TextDim
		if u.inProposal && p.sp.ID != core.DraftSpaceID {
			text = "Dismissed now, not part of the proposal: " + d.finding.Text + " · speaks again once " + d.finding.File + " changes"
		}
	}
	return u.area("repo-done:"+id, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 8, Bottom: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							gtx.Constraints.Min.X, gtx.Constraints.Max.X = gtx.Dp(labelWidth), gtx.Dp(labelWidth)
							return layout.Inset{Top: 2, Right: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								l := u.label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, d.finding.File)
								l.MaxLines = 1
								return l.Layout(gtx)
							})
						}),
						layout.Flexed(1, u.area("repo-done-text:"+id, func(gtx layout.Context) layout.Dimensions {
							l := u.label(theme.FontUI, theme.TextSize, ink, text)
							l.MaxLines = 2
							return l.Layout(gtx)
						})),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return layout.Inset{Left: 10, Top: 3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								return u.quietLink(gtx, undo, "btn:repo-undo:"+id, "Undo")
							})
						}),
					)
				})
			}),
			layout.Rigid(hline(theme.Border)),
		)
	})(gtx)
}

func repoFixedWords(fx repocheck.Fix) string {
	switch {
	case strings.HasPrefix(fx.Label, "Allow "):
		return strings.TrimPrefix(fx.Label, "Allow ") + " allowed"
	case strings.HasPrefix(fx.Label, "Add "):
		return strings.TrimPrefix(fx.Label, "Add ") + " added"
	case strings.HasPrefix(fx.Label, "Use "):
		return strings.TrimPrefix(fx.Label, "Use ") + " in use"
	}
	return fx.Label + " · done"
}

func (u *UI) noteRepoDone(p *spacePage, d repoDone) {
	w := &u.settings.win.sp
	if w.repoDone == nil {
		w.repoDone = map[string]repoDone{}
	}
	w.repoDone[repoDoneKey(p.sp.ID, d.finding.ID)] = d
}

func (u *UI) repoFindingRow(gtx layout.Context, p *spacePage, repo string, x repocheck.Finding) layout.Dimensions {
	w := &u.settings.win.sp
	id := x.ID
	fix := w.click("btn:repo-fix:" + id)
	dismiss := w.click("btn:repo-dismiss:" + id)
	if fix.Clicked(gtx) && x.Fix.Kind != repocheck.FixNone {
		u.applyRepoFix(p, x)
	}
	if dismiss.Clicked(gtx) {
		u.sink.Push(core.DismissRepoFinding{Repo: repo, Key: x.Key()})
		u.noteRepoDone(p, repoDone{finding: x, dismissed: true, repo: repo})
	}
	undo := w.click("btn:repo-undo:" + id)
	if d, ok := w.repoDone[repoDoneKey(p.sp.ID, id)]; ok && undo.Clicked(gtx) {
		delete(w.repoDone, repoDoneKey(p.sp.ID, id))
		deepCopy(d.prev, &p.d.sandbox.sb)
	}
	text, ink := x.Text, theme.Text
	if x.OK {
		text, ink = "✓ "+x.Text, sbGreen()
	}
	return u.area("repo-finding:"+id, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 8, Bottom: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							gtx.Constraints.Min.X, gtx.Constraints.Max.X = gtx.Dp(labelWidth), gtx.Dp(labelWidth)
							return layout.Inset{Top: 2, Right: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								l := u.label(theme.FontMono, theme.TextSizeSmall, theme.Text, x.File)
								l.MaxLines = 1
								return l.Layout(gtx)
							})
						}),
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							children := []layout.FlexChild{
								layout.Rigid(u.area("repo-finding-text:"+id, func(gtx layout.Context) layout.Dimensions {
									l := u.label(theme.FontUI, theme.TextSize, ink, text)
									l.MaxLines = 3
									return l.Layout(gtx)
								})),
							}
							if x.Help != "" {
								children = append(children, vspace(3), layout.Rigid(u.area("repo-finding-help:"+id, u.noteColour(x.Help, theme.TextDim))))
							}
							return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if x.Fix.Kind == repocheck.FixNone {
								return layout.Dimensions{}
							}
							return layout.Inset{Left: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								return u.smallButton(gtx, fix, "btn:repo-fix:"+id, x.Fix.Label, false)
							})
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if isProposedSpace(p.sp.ID) && !x.OK {
								return layout.Dimensions{}
							}
							if x.OK {
								if _, fixed := w.repoDone[repoDoneKey(p.sp.ID, id)]; fixed {
									return layout.Inset{Left: 10, Top: 3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
										return u.quietLink(gtx, undo, "btn:repo-undo:"+id, "Undo")
									})
								}
								return layout.Dimensions{}
							}
							return layout.Inset{Left: 10, Top: 3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								return u.quietLink(gtx, dismiss, "btn:repo-dismiss:"+id, "Dismiss")
							})
						}),
					)
				})
			}),
			layout.Rigid(hline(theme.Border)),
		)
	})(gtx)
}

func (u *UI) applyRepoFix(p *spacePage, x repocheck.Finding) {
	f := &p.d.sandbox
	w := &u.settings.win
	draft := p.d.kind == dialogNewSpace
	if draft && (x.Fix.Kind == repocheck.FixImage || x.Fix.Kind == repocheck.FixHostNetwork) {
		tab := spaceTabSandbox
		if x.Fix.Kind == repocheck.FixImage {
			tab = spaceTabImage
		}
		u.customizeDraft(p.d, tab)
	}
	switch x.Fix.Kind {
	case repocheck.FixImage:
		if !draft {
			u.showSpacePage(p.sp, spaceTabImage)
		}
		w.jump = spaceJump{pending: true, space: p.sp.ID, tab: spaceTabImage, key: "sandbox.image.dockerfile"}
		return
	case repocheck.FixUse:
		if card, ok := u.shownProposal(); ok {
			if row, ok := proposedSpaceRow(card, p.sp.ID); ok {
				u.sink.Push(core.EditApprovalItem{CardID: card.ID, ItemID: row.ID, Key: core.UseParamRuns, Value: core.RunsWord(x.Fix.Type)})
				return
			}
		}
		u.switchPreset(p, x.Fix.Type)
		return
	case repocheck.FixHostNetwork:
		u.chooseNetwork(f, core.NetHost)
		if f.confirm != nil {
			w.jump = spaceJump{pending: true, space: p.sp.ID, tab: spaceTabSandbox, key: "sandbox.network"}
			return
		}
	case repocheck.FixFreeze, repocheck.FixAddPackage, repocheck.FixOwnTool:
		if !u.toolsOn() {
			return
		}
		u.toolsInit(p)
		u.addSuggestion(p, x)
		return
	case repocheck.FixWebKit:
		f.sb = x.Fix.Apply(f.sb)
		f.grant(core.GrantExtra, core.ExtraWebKit)
	default:
		var prev core.Sandbox
		deepCopy(f.sb, &prev)
		f.sb = x.Fix.Apply(f.sb)
		u.noteRepoDone(p, repoDone{finding: x, prev: prev})
	}
	w.nextWhat = x.Fix.Label + " for " + p.sp.Name + ", for " + whoOf(p.d.saveFor.project) + " · from " + x.File
}
