package settingsview

import (
	"image"
	"slices"
	"strconv"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/unit"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/repocheck"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type RepoFilesSource interface {
	RepoFiles(root string) repocheck.Files
}

func (u *SettingsView) SetRepoFiles(s RepoFilesSource) { u.RepoFiles = s }

const repoCheckEvery = 5 * time.Second

type RepoRead struct {
	files repocheck.Files
	at    time.Time
	done  bool
	read  chan repocheck.Files
}

func (u *SettingsView) repoFilesOf(sp core.Space) (repocheck.Files, bool) {
	if u.RepoFiles == nil || sp.Path == "" {
		return repocheck.Files{}, false
	}
	if u.RepoReads == nil {
		u.RepoReads = map[string]*RepoRead{}
	}
	r := u.RepoReads[sp.Path]
	if r == nil {
		r = &RepoRead{}
		u.RepoReads[sp.Path] = r
	}
	if r.read != nil {
		select {
		case f := <-r.read:
			r.files, r.at, r.done, r.read = f, u.Now(), true, nil
		default:
			u.WakeAt(u.Now().Add(40 * time.Millisecond))
		}
	}
	if r.read == nil && (!r.done || u.Now().Sub(r.at) >= repoCheckEvery) {
		ch := make(chan repocheck.Files, 1)
		src, root := u.RepoFiles, sp.Path
		read := func() { ch <- src.RepoFiles(root) }
		r.read = ch
		if u.SpaceCfgReads() == nil {
			read()
		} else {
			u.SpaceCfgReads()(read)
		}
		if r.done {
			u.WakeAt(u.Now().Add(repoCheckEvery))
		} else {
			u.WakeAt(u.Now().Add(40 * time.Millisecond))
		}
	}
	return r.files, r.done
}

func (u *SettingsView) RepoCheckSection(gtx layout.Context, p *SpacePage) {
	f := p.D.Sandbox()
	if p.Sp.NoGit && p.Sp.Path == "" || !f.Sb.On() {
		return
	}
	files, ok := u.repoFilesOf(p.Sp)
	if !ok {
		return
	}
	if u.toolsOn() {
		u.toolsInit(p)
		u.toolsJobs(gtx, p)
		u.repoAddsLanded(p)
	}
	repo := u.State().SpaceRepo(p.Sp.ID)
	if p.Sp.ID == core.DraftSpaceID {
		repo = p.Sp.Path
	}
	all := repocheck.Check(files.For(u.repoAgentOf(p)), f.Sb)
	dismissed := u.Live().Sandboxing.DismissedIn(repo)
	if d := u.ShownDialog(); p.Sp.ID == core.DraftSpaceID && d.IsDraft() {
		for _, c := range d.Draft().held {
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
	w := &u.Settings.Win.Sp
	shown, weak := found, []repocheck.Finding(nil)
	if !w.repoNotesShown[p.Sp.ID] {
		shown, weak = nil, nil
		for _, x := range found {
			if x.Weak && !x.OK {
				weak = append(weak, x)
			} else {
				shown = append(shown, x)
			}
		}
	}
	adds := u.repoOnePress(p, shown)
	addAll := w.Click("btn:repo-add-all")
	if addAll.Clicked(gtx) && len(adds) >= 2 {
		for _, x := range adds {
			u.applyRepoFix(p, x)
		}
		u.Settings.Win.nextWhat = "Add All " + strconv.Itoa(len(adds)) + " for " + p.Sp.Name + ", for " + whoOf(p.D.SaveFor().Project)
		adds = nil
	}
	missing := slices.ContainsFunc(all, func(x repocheck.Finding) bool { return !x.OK })
	p.Add(repoHeadingTop(p), u.repoHeading(RepoCheckTitle(missing, f.Sb.Type, p.Sp.Name), "read from "+readFromWords(all), addAll, len(adds)))
	p.NewGroup()
	for _, x := range shown {
		p.InGroup(func(gtx layout.Context) layout.Dimensions { return u.repoFindingRow(gtx, p, repo, x) })
	}
	for _, k := range done {
		p.InGroup(func(gtx layout.Context) layout.Dimensions { return u.repoDoneRow(gtx, p, k) })
	}
	u.repoNotesLine(gtx, p, found)
	if len(found) == 0 && len(done) == 0 {
		p.Text("repo-check:quiet", kit.Plural(len(all), "finding", "findings")+" dismissed. Each comes back once its file changes.")
	}
}

func repoDoneKey(sp core.ID, id string) string { return string(sp) + "\x00" + id }

func (u *SettingsView) repoDoneOf(p *SpacePage, found []repocheck.Finding) []string {
	w := &u.Settings.Win.Sp
	var keys []string
	for k, d := range w.repoDone {
		if !strings.HasPrefix(k, string(p.Sp.ID)+"\x00") {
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

func (u *SettingsView) repoDoneRow(gtx layout.Context, p *SpacePage, key string) layout.Dimensions {
	w := &u.Settings.Win.Sp
	d, ok := w.repoDone[key]
	if !ok {
		return layout.Dimensions{}
	}
	id := d.finding.ID
	undo := w.Click("btn:repo-undo:" + id)
	if undo.Clicked(gtx) {
		delete(w.repoDone, key)
		if d.dismissed {
			u.Sink().Push(core.DismissRepoFinding{Repo: d.repo, Key: d.finding.Key(), Back: true})
		} else {
			repoUndo(p.D.Sandbox(), d)
		}
		u.WakeAt(gtx.Now)
	}
	text, ink := repoFixedWords(d.finding.Fix), uiview.SbGreen()
	what, label := d.finding.Text, d.finding.File
	if d.finding.Tool != "" {
		what, label = d.finding.Says, d.finding.Tool
	}
	if d.dismissed {
		text, ink = "Not now: "+what+". It comes back once "+d.finding.File+" changes.", theme.TextDim
		if u.InProposal() && p.Sp.ID != core.DraftSpaceID {
			text = "Not now, and not part of the proposal: " + what + ". It comes back once " + d.finding.File + " changes."
		}
	}
	return u.Area("repo-done:"+id, u.repoRow("repo-done-file:"+id, label, func(gtx layout.Context) layout.Dimensions {
		return u.Area("repo-done-text:"+id, u.saidWhole(text, ink))(gtx)
	}, u.smallButton(undo, "btn:repo-undo:"+id, "Undo")))(gtx)
}

const repoRowText unit.Dp = 340

func (u *SettingsView) repoRow(labelID, label string, body layout.Widget, buttons ...layout.Widget) layout.Widget {
	return inGroupRow(func(gtx layout.Context) layout.Dimensions {
		end := layout.Dimensions{}
		if len(buttons) > 0 {
			g := gtx
			g.Constraints.Min = image.Point{}
			end = gtxRecord(g, Actions(buttons...))
		}
		col := min(gtx.Dp(LookLabelColumn), gtx.Constraints.Max.X*2/5)
		if room := gtx.Constraints.Max.X - col - end.Size.X; end.Size.X > 0 && room < gtx.Dp(repoRowText) {
			said, under := body, Actions(buttons...)
			buttons = nil
			body = func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, layout.Rigid(said), kit.Vspace(8), layout.Rigid(under))
			}
		}
		line := gtx.Dp(LookLine)
		return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X, gtx.Constraints.Max.X = col, col
				l := u.Label(theme.FontMono, theme.TextSizeMono, theme.Text, label)
				l.MaxLines = 1
				return InMiddle(gtx, line, u.Area(labelID, l.Layout))
			}),
			kit.Hspace(lookRowGap),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				g := gtx
				g.Constraints.Min.Y = 0
				if gtxRecord(g, body).Size.Y <= line {
					return InMiddle(gtx, line, body)
				}
				return layout.Inset{Top: 5}.Layout(gtx, body)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if len(buttons) == 0 {
					return layout.Dimensions{}
				}
				return layout.Inset{Left: 12}.Layout(gtx, Actions(buttons...))
			}),
		)
	})
}

func (u *SettingsView) saidWhole(text string, ink kit.Colour) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		l := u.Label(theme.FontUI, theme.TextSize, ink, text)
		l.MaxLines, l.LineHeightScale = 0, theme.Leading
		return l.Layout(gtx)
	}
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
	return fx.Label + ": done"
}

func (u *SettingsView) noteRepoDone(p *SpacePage, d repoDone) {
	w := &u.Settings.Win.Sp
	if w.repoDone == nil {
		w.repoDone = map[string]repoDone{}
	}
	w.repoDone[repoDoneKey(p.Sp.ID, d.finding.ID)] = d
}

func (u *SettingsView) repoFindingRow(gtx layout.Context, p *SpacePage, repo string, x repocheck.Finding) layout.Dimensions {
	w := &u.Settings.Win.Sp
	id := x.ID
	fix := w.Click("btn:repo-fix:" + id)
	dismiss := w.Click("btn:repo-dismiss:" + id)
	if fix.Clicked(gtx) && x.Fix.Kind != repocheck.FixNone {
		u.applyRepoFix(p, x)
	}
	if dismiss.Clicked(gtx) {
		u.Sink().Push(core.DismissRepoFinding{Repo: repo, Key: x.Key()})
		u.noteRepoDone(p, repoDone{finding: x, dismissed: true, repo: repo})
	}
	undo := w.Click("btn:repo-undo:" + id)
	if d, ok := w.repoDone[repoDoneKey(p.Sp.ID, id)]; ok && undo.Clicked(gtx) {
		delete(w.repoDone, repoDoneKey(p.Sp.ID, id))
		repoUndo(p.D.Sandbox(), d)
	}
	if x.Tool != "" && !x.OK {
		return u.repoToolRow(gtx, p, x, fix, dismiss)
	}
	fixLabel, widens := x.Fix.Label, false
	if !x.OK && repoFixWidens(x.Fix.Kind) {
		fixLabel, widens = fixLabel+" for "+p.Sp.Name, true
	}
	text, ink, label := x.Text, theme.Text, x.File
	if x.Tool != "" {
		text, label = x.Says, x.Tool
	}
	if x.OK {
		ink = uiview.SbGreen()
	}
	body := func(gtx layout.Context) layout.Dimensions {
		children := []layout.FlexChild{
			layout.Rigid(u.Area("repo-finding-text:"+id, func(gtx layout.Context) layout.Dimensions {
				says := u.saidWhole(text, ink)
				if x.OK {
					return u.StepBefore(gtx, "repo-finding:"+id, kit.StepDone, says)
				}
				if widens {
					return u.CautionBefore(gtx, "repo-finding:"+id, says)
				}
				return says(gtx)
			})),
		}
		if x.Help != "" {
			children = append(children, kit.Vspace(3), layout.Rigid(u.Area("repo-finding-help:"+id, u.NoteColour(x.Help, theme.TextDim))))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	}
	var buttons []layout.Widget
	if !x.OK && !uiview.IsProposedSpace(p.Sp.ID) {
		buttons = append(buttons, u.smallButton(dismiss, "btn:repo-dismiss:"+id, "Not Now"))
	}
	if x.Fix.Kind != repocheck.FixNone {
		buttons = append(buttons, u.smallButton(fix, "btn:repo-fix:"+id, fixLabel))
	}
	if x.OK {
		if _, fixed := w.repoDone[repoDoneKey(p.Sp.ID, id)]; fixed {
			buttons = append(buttons, u.smallButton(undo, "btn:repo-undo:"+id, "Undo"))
		}
	}
	return u.Area("repo-finding:"+id, u.repoRow("repo-finding-file:"+id, label, body, buttons...))(gtx)
}

func repoFixWidens(k repocheck.FixKind) bool {
	switch k {
	case repocheck.FixAllowPorts, repocheck.FixHostNetwork, repocheck.FixSudo, repocheck.FixWebKit:
		return true
	}
	return false
}

func (u *SettingsView) applyRepoFix(p *SpacePage, x repocheck.Finding) {
	f := p.D.Sandbox()
	w := &u.Settings.Win
	draft := p.D.Kind() == uiview.DialogNewSpace
	if draft && (x.Fix.Kind == repocheck.FixImage || x.Fix.Kind == repocheck.FixHostNetwork) {
		tab := uiview.SpaceTabSandbox
		if x.Fix.Kind == repocheck.FixImage {
			tab = uiview.SpaceTabImage
		}
		u.customizeDraft(p.D, tab)
	}
	switch x.Fix.Kind {
	case repocheck.FixImage:
		if !draft {
			u.ShowSpacePage(p.Sp, uiview.SpaceTabImage)
		}
		w.Jump = uiview.SpaceJump{Pending: true, Space: p.Sp.ID, Tab: uiview.SpaceTabImage, Key: "sandbox.image.dockerfile"}
		return
	case repocheck.FixUse:
		if card, ok := u.ShownProposal(); ok {
			if row, ok := uiview.ProposedSpaceRow(card, p.Sp.ID); ok {
				u.Sink().Push(core.EditApprovalItem{CardID: card.ID, ItemID: row.ID, Key: core.UseParamRuns, Value: core.RunsWord(x.Fix.Type)})
				return
			}
		}
		u.switchPreset(p, x.Fix.Type)
		return
	case repocheck.FixHostNetwork:
		u.chooseNetwork(f, core.NetHost)
		if f.Confirm != nil {
			w.Jump = uiview.SpaceJump{Pending: true, Space: p.Sp.ID, Tab: uiview.SpaceTabSandbox, Key: "sandbox.network"}
			return
		}
	case repocheck.FixFreeze, repocheck.FixAddPackage, repocheck.FixOwnTool:
		if !u.toolsOn() {
			return
		}
		u.toolsInit(p)
		if u.repoAdding(p, x.Fix) {
			return
		}
		u.noteRepoAdding(p, x)
		u.addSuggestion(p, x)
		return
	case repocheck.FixWebKit:
		f.Sb = x.Fix.Apply(f.Sb)
		f.grant(core.GrantExtra, core.ExtraWebKit)
	default:
		var prev core.Sandbox
		deepCopy(f.Sb, &prev)
		f.Sb = x.Fix.Apply(f.Sb)
		u.noteRepoDone(p, repoDone{finding: x, prev: prev})
	}
	w.nextWhat = x.Fix.Label + " for " + p.Sp.Name + ", for " + whoOf(p.D.SaveFor().Project) + ", from " + x.File
}
