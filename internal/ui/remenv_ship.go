package ui

import (
	"image"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/appsettings"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/spaceconfig"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
	"github.com/ThreeDotsLabs/bento/internal/spacesettings"
	"github.com/ThreeDotsLabs/bento/internal/ui/codeview"
	"github.com/ThreeDotsLabs/bento/internal/ui/findview"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/settingsview"
	"github.com/ThreeDotsLabs/bento/internal/ui/shipview"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *UI) OpenSubmitReview(r *shipview.SubmitReview) {
	u.popup = popupState{PopupList: uiview.PopupList{Kind: uiview.PopupSubmitReview}, review: r}
}

func (u *UI) OpenSubmitReviewOf() *shipview.SubmitReview { return u.popup.review }

func (u *UI) ShipGithubDrafts() *uiview.GithubDrafts { return &u.review.Kept }

func (u *UI) ShipBatchWidgets() *uiview.BatchWidgets { return &u.review.Batch }

func (u *UI) ShipComposerOpen() bool { return u.review.Composer.Open }

func (u *UI) ShipProposalWin() *uiview.ProposalWin { return &u.Settings.Win.Proposal }

func (u *UI) ShipSettingsDraft() bool { return u.dialog.isDraft() }

func (u *UI) ShipClearSettingsUndo() {
	w := &u.Settings.Win
	w.Steps, w.Balloon = nil, uiview.SettingsBalloon{}
}

func (u *UI) ShipDialogKind() uiview.DialogKind { return u.dialog.kind }

func (u *UI) ShipDialogTarget() core.ID { return u.dialog.target }

func (u *UI) ShipSpaceTab() uiview.SpaceTab { return u.dialog.spaceTab }

func (u *UI) ShipSettingsPage() uiview.SettingsPage { return u.Settings.Page }

func (u *UI) ShipSpacePageToTop(tab uiview.SpaceTab) {
	u.Settings.Win.Sp.List(tab).Position = layout.Position{}
}

func (u *UI) ShipSaveForTeam() bool { return u.dialog.saveFor.Project }

func (u *UI) ShipSetSaveForTeam(team bool) {
	d := u.dialog
	u.Settings.Win.Team, d.saveFor.Project = team, team
	d.followSaveFor()
}

func (u *UI) ShipSettingsFindEditor() *widget.Editor { return &u.Settings.Find.Ed }

func (u *UI) ShipSetSpaceJump(j uiview.SpaceJump) { u.Settings.Win.Jump = j }

func (u *UI) ShipSettingsClose() *widget.Clickable { return &u.Settings.Win.Close }

func (u *UI) ShipPRDialog() *shipview.PrDialog { return &u.dialog.pr }

func (u *UI) ShipPRWindowed() bool { return u.dialog.prWindowed() }

func (u *UI) ShipPushDialog() *shipview.PushDialog { return &u.dialog.push }

func (u *UI) ShipOpenPushDialog(wt core.ID) {
	u.dialog = &dialogState{kind: uiview.DialogPush, target: wt}
	u.dialog.push.Open = map[string]bool{}
}

func (u *UI) PushFixConflicts(wt core.Worktree, upstream string) {
	sp, w, ok := u.spaceWorktree(wt.ID)
	if !ok {
		return
	}
	f, _ := u.FreshnessOf(w.ID)
	u.fixConflictsSheet(sp, w, core.UpdateRef(f), true, core.PushPin(f, upstream))
}

func (u *UI) PushFixConflictsCant(wt core.ID) string {
	return fixConflictsCant(u.SpaceOfWorktree(wt))
}

func (u *UI) ShipDialogID() string { return u.dialog.id() }

func (u *UI) ShipDialogTitle() string { return u.dialog.title() }

func (u *UI) ShipDialogTag() event.Tag { return &u.dialog.tag }

func (u *UI) ShipDialogFocusTargets() []event.Tag { return u.dialog.focusTargets() }

func (u *UI) ShipDialogOK() *widget.Clickable     { return &u.dialog.ok }
func (u *UI) ShipDialogCancel() *widget.Clickable { return &u.dialog.cancel }

func (u *UI) ShipTermLineTyped(caller core.ID) bool { return u.Term.State(caller).KeepsRun() }

func (u *UI) ShipTermSlot(caller core.ID) *uiview.PaneSlot { return &u.Term.State(caller).Slot }

func (u *UI) ShipTermTag(caller core.ID) event.Tag { return &u.Term.State(caller).Tag }

func (u *UI) ShipTermRefocus(caller core.ID) { u.Term.Refocus = caller }

func (u *UI) ShipPaneTerminal(gtx layout.Context, pane core.Pane) layout.Dimensions {
	return u.Term.Layout(&u.WindowView, gtx, pane, u.shells(pane.ID))
}

func (u *UI) ShipAskDeaf(k uiview.PromptKey, now time.Time) bool {
	w := u.Asks[k]
	return w != nil && w.Deaf(&u.WindowView, now)
}

func (u *UI) ShipAskPressDeaf(k uiview.PromptKey, now time.Time) bool {
	w := u.Asks[k]
	return w != nil && w.PressDeaf(&u.WindowView, now)
}

func (u *UI) ShipAskRing(k uiview.PromptKey) bool { return u.AskRing(k) }

func (u *UI) ShipAskRingKeys(k uiview.PromptKey) []key.Event { return u.AskRingKeys(k) }

func (u *UI) ShipAskAnsweredOnKeys(k uiview.PromptKey, now time.Time) {
	u.AskAnsweredOnKeys(k, now)
}

func (u *UI) ShipSideWidth(tw uiview.ToolWindowID) unit.Dp {
	if w, ok := u.rowWindowWidth(tw); ok {
		return w
	}
	return u.sideOf(tw).width(u)
}

func (u *UI) ShipOverviewDrawing() core.ID { return u.Overview.Drawing }

func (u *UI) ShipOverviewFilesAction(a keymap.Action) bool {
	return u.Overview.FilesAction(&u.WindowView, a)
}

func (u *UI) ShipOverviewPRHead() (string, func(), bool) { return u.Overview.ShipPRHead(&u.WindowView) }

func (u *UI) ShipCardEnd(card core.ApprovalCard, now time.Time, w *shipview.CardWidgets) (string, []shipview.CardEndButton) {
	words, answers := u.cardEnd(card, now)
	out := make([]shipview.CardEndButton, len(answers))
	for i, a := range answers {
		out[i] = shipview.CardEndButton{Name: a.name, Label: a.label, Primary: a.primary, Click: a.click(w)}
	}
	return words, out
}

const cardDiffRows = 40

type cardDiff struct {
	v       codeview.DiffPane
	split   bool
	all     bool
	showAll widget.Clickable
	whole   bool
}

func (u *UI) cardDiffOf(id string) *cardDiff {
	if u.cardDiffs == nil {
		u.cardDiffs = map[string]*cardDiff{}
	}
	d, ok := u.cardDiffs[id]
	if !ok {
		d = &cardDiff{}
		d.v.Seg, d.v.Quiet, d.v.NoTicks = "card:"+id, true, true
		d.v.Hover, d.v.MenuRow = -1, -1
		d.v.List.Axis = layout.Vertical
		u.cardDiffs[id] = d
	}
	return d
}

func (d *cardDiff) layout(u *UI, gtx layout.Context, id, path string, fd gitdiff.FileDiff, text string) layout.Dimensions {
	v := &d.v
	v.Measure(&u.CodeView, gtx)
	v.Wrap = true
	v.Unified = !d.split
	v.Md.On, v.Md.Shown = false, false
	v.HighlightFor(path)
	v.Styled = false
	v.Lines.NewFrame(uiview.DiffLinesStamp{Size: v.FontSize, Family: v.FontFamily, Weight: v.FontWeight, Metric: v.Metric, Palette: theme.Current(), Shaper: u.Th.Shaper})
	v.HandleFolds(gtx)
	v.Text, v.TextOK = gitdiff.SplitLines(text), text != ""
	v.Diff = fd
	v.Frame++
	v.Build("", path, fd)
	if len(v.Rows) == 0 {
		return u.Area(id, u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "no change: the text is the same").Layout)(gtx)
	}
	if d.showAll.Clicked(gtx) {
		d.all = !d.all
	}
	n := len(v.Rows)
	if !d.all {
		n = min(n, cardDiffRows)
	}
	d.whole = n == len(v.Rows)
	rows := make([]layout.FlexChild, 0, n+1)
	for i := range n {
		i := i
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return v.LayoutRow(&u.CodeView, gtx, core.Worktree{}, path, i)
		}))
	}
	if len(v.Rows) > cardDiffRows {
		words, link := "Shows "+core.Thousands(n)+" of "+core.Thousands(len(v.Rows))+" lines of the change · ", "Show All"
		if d.all {
			words, link = "All "+core.Thousands(len(v.Rows))+" lines of the change · ", "Show Less"
		}
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 2, Bottom: 2, Left: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
					layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, words).Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.LinkSized(gtx, &d.showAll, id+":show-all", link, theme.TextSizeSmall)
					}),
				)
			})
		}))
	}
	return u.Area(id, func(gtx layout.Context) layout.Dimensions {
		return u.Box(gtx, theme.BorderLight, theme.Bg, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
		})
	})(gtx)
}

func (u *UI) ShipCardDiff(gtx layout.Context, id, path string, fd gitdiff.FileDiff, text string, split bool) layout.Dimensions {
	cd := u.cardDiffOf(id)
	cd.split = split
	return cd.layout(u, gtx, id, path, fd, text)
}

func (u *UI) ShipDiffTabUnseen(wt core.ID, path string) bool {
	d := &u.diff
	return d.Wt == wt && d.Path == path && d.Pr == 0 && !d.Branch && d.HasUnseen()
}

func (u *UI) ShipMdFold(id string) *uiview.MdFold { return u.md.Fold(id) }

func (u *UI) MdSelection(id string) string { return u.md.Selection(id) }

func (u *UI) MdFollowedLink() bool { return u.md.FollowedLink() }

func (u *UI) WithPostFiles(id string, f codeview.PostFiles) func() {
	return u.md.WithPostFiles(id, f)
}

func (u *UI) ShipMdExpectCurrent(n int) { u.md.ExpectCurrent(n) }

func (u *UI) ShipMdHighlight(f *findview.Finder) { u.md.Highlight = f }

func (u *UI) NoteOnSelection(gtx layout.Context, place uiview.NotePlace, sel string) {
	quote := strings.Split(strings.TrimSpace(sel), "\n")
	c, ok := u.PlaceComposer(codeview.ComposerState{Ctx: core.ThreadContext{Kind: core.ContextCard, Ref: place.Ref, Field: place.Field}, Quote: quote, Card: place.Card, Agent: place.Agent})
	if !ok {
		return
	}
	c.Suggesting = true
	kit.SetEditorText(&c.Suggestion, uiview.SuggestionFrom(quote))
	gtx.Execute(key.FocusCmd{Tag: &c.Editor})
	gtx.Execute(op.InvalidateCmd{})
}

func (u *UI) ShipKindBody(c *shipview.ShipCtx, it core.ApprovalItem, r *uiview.ApprovalRow) layout.Widget {
	switch spec := kindSpecOf(it.Kind); {
	case spec.step != nil:
		return func(gtx layout.Context) layout.Dimensions { return spec.step(u, gtx, c, it, r) }
	case spec.row != nil:
		return func(gtx layout.Context) layout.Dimensions { return spec.row(u, gtx, c.Card, it, true) }
	}
	return nil
}

func (u *UI) ShipDisabledFace() layout.Widget { return disabledFace(u) }

var mergePRSections = []rowSection{
	{name: "standing", lines: (*UI).MergeSecStandingLines, full: (*UI).MergeSecStanding},
	{name: "landing", shows: shipShows(shipview.NotMerging), lines: (*UI).MergeSecLandingLines, full: (*UI).MergeSecLanding},
	{name: "commit", shows: shipShows(shipview.NotMerging), full: (*UI).MergeSecCommit, whole: true},
	{name: "when", lines: (*UI).MergeSecWhenLines},
	{name: "stack", shows: (*UI).MergeSecStackShows, lines: (*UI).MergeSecStackLines, full: (*UI).MergeSecStack},
}

var requestReviewSections = []rowSection{
	{name: "where", lines: (*UI).RequestReviewWhereLines},
	{name: "who", lines: (*UI).RequestReviewWhoLines},
	{name: "does", lines: (*UI).RequestReviewDoesLines},
}

func (u *UI) ShipNewChangesPane(k uiview.HomeKind) {
	p := &codeview.DiffPane{}
	p.Hover, p.MenuRow = -1, -1
	p.ShareEdit(u.diff.EditOf())
	p.List.Axis = layout.Vertical
	u.shipPanes[k] = p
}

func (u *UI) ShipChangesPane(gtx layout.Context, k uiview.HomeKind, wt core.Worktree, src uiview.DiffSrc) layout.Dimensions {
	return u.shipPanes[k].Layout(&u.CodeView, gtx, wt, src)
}

func (u *UI) ShipChangesPaneScrollTo(k uiview.HomeKind, thread core.ID) {
	u.shipPanes[k].ScrollTo = thread
}

func (u *UI) WithProposal(fn func()) {
	card, ok := u.ShownProposal()
	if !ok {
		if u.ShipProposalWin().Card != "" {
			u.leaveProposal()
		}
		fn()
		return
	}
	ov := u.ProposalOverlayOf(card)
	real := u.state
	u.state, u.liveState, u.inProposal = ov.State, real, true
	defer func() { u.state, u.liveState, u.inProposal = real, nil, false }()
	fn()
}

func (u *UI) CardWidgets(id core.ID) *shipview.CardWidgets {
	if u.cards == nil {
		u.cards = map[core.ID]*shipview.CardWidgets{}
	}
	w, ok := u.cards[id]
	if !ok {
		w = &shipview.CardWidgets{Rows: map[core.ID]*uiview.ApprovalRow{}}
		u.cards[id] = w
	}
	return w
}

func (u *UI) PrSendOf(wt core.ID) *uiview.PrSend {
	if u.prSends == nil {
		u.prSends = map[core.ID]*uiview.PrSend{}
	}
	ps, ok := u.prSends[wt]
	if !ok {
		ps = &uiview.PrSend{}
		u.prSends[wt] = ps
	}
	return ps
}

func (u *UI) SetChangesSource(s uiview.ChangesSource) { u.changes = s }

func (u *UI) SetGitHubPageSource(s uiview.GitHubPageSource) { u.ShipView.GitHubPages = s }

func (u *UI) SetPullSource(s uiview.PullSource) { u.pulls = s }

func (u *UI) AddAskShrink(dy int) { u.AskShrink += dy }

func (u *UI) NotePromptRow(id, label, line string, off bool) {
	if u.promptRowsAt != u.frameN {
		u.promptRowsAt, u.promptRows = u.frameN, u.promptRows[:0]
	}
	u.promptRows = append(u.promptRows, shipview.PromptDrawn{ID: id, Label: label, Line: line, Off: off})
}

func (u *UI) AskApprovedOn(card core.ID) bool { return u.AskApproved[card] }

func (u *UI) teamWaitLine(gtx layout.Context, d *dialogState, sp core.Space) layout.Dimensions {
	asking := sp.Team.Asking()
	if len(asking) == 0 || d.spaceTab == uiview.SpaceTabOverview {
		return layout.Dimensions{}
	}
	c := u.Settings.Win.Sp.Click("btn:team-wait-review")
	if c.Clicked(gtx) {
		u.ShowSpacePage(sp, uiview.SpaceTabOverview)
	}
	text := sp.Name + "'s space.yml needs your review"
	return layout.Inset{Top: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
			layout.Flexed(1, u.Area("settings:team-wait", func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontUI, theme.TextSizeSmall, uiview.SbAmber(), text)
				l.MaxLines = 0
				return l.Layout(gtx)
			})),
			kit.Hspace(10),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.Link(gtx, c, "btn:team-wait-review", "Show…")
			}),
		)
	})
}

func (u *UI) leaveProposal() {
	w := &u.Settings.Win
	cardID := w.Proposal.Card
	w.Proposal = uiview.ProposalWin{Answered: w.Proposal.Answered}
	w.Ap = uiview.ApplyState{}
	if !u.SettingsOpen() {
		return
	}
	if d := u.dialog; d.kind == uiview.DialogSpaceSettings && uiview.IsProposedSpace(d.target) {
		w.LandOn = ""
		if card, ok := u.state.Card(cardID); ok && card.State != core.CardRejected && card.State != core.CardWithdrawn {
			if it, ok := uiview.ProposedSpaceRow(card, d.target); ok {
				w.LandOn = proposedSpaceName(u.Home(), it)
			}
		}
		u.dialog = &dialogState{kind: uiview.DialogSettings}
		u.Settings.Page = uiview.PageSpaces
		u.RestoreSettingsForm(u.state)
		return
	}
	u.ReloadSettingsControls()
}

func proposedSpaceName(home string, it core.ApprovalItem) string {
	if n := strings.TrimSpace(it.Param(core.UseParamName)); n != "" {
		return n
	}
	root := ""
	if f, ok := it.NewSpaceFactsIn(); ok {
		root = f.Root
	}
	if root == "" {
		pick, _ := core.ParseUsePick(it.Param(core.UseParamPick))
		root = uiview.ExpandHomeUI(home, kit.CmpOr(it.Param(core.UseParamPath), pick.Folder))
	}
	return filepath.Base(filepath.Clean(root))
}

func (u *UI) ReloadSettingsControls() {
	d := u.dialog
	w := &u.Settings.Win
	w.Ap = uiview.ApplyState{}
	switch d.kind {
	case uiview.DialogSettings:
		u.RestoreSettingsForm(u.state)
	case uiview.DialogSpaceSettings:
		sp, ok := u.state.Space(d.target)
		if !ok {
			return
		}
		tab, team := d.spaceTab, d.saveFor.Project
		u.LoadSpaceForms(d, sp)
		d.spaceTab, d.saveFor.Project = tab, team
		d.followSaveFor()
		u.loadProposalAgent(d, sp)
		u.loadProposalForms(d, sp)
		if w.Sp.Hash == nil {
			w.Sp.Hash = map[core.ID]string{}
		}
		w.Sp.Hash[sp.ID] = u.SpaceSettingsOf(sp).File.Hash
		w.Sp.Seeded = nil
	}
}

func (u *UI) loadProposalAgent(d *dialogState, sp core.Space) {
	pv := u.ShipProposalWin()
	if !u.inProposal || pv.Ov == nil {
		return
	}
	texts, ok := pv.Ov.Texts[sp.ID]
	src, has := u.spaceConfig.(uiview.DraftConfigSource)
	if !ok || !has {
		return
	}
	cfg, err := src.DraftConfig(texts[0], texts[1])
	if err != nil {
		return
	}
	a := &d.agent
	shared := a.Shared.Value
	a.Cfg = cfg
	agent, run, name := cfg.Agent, cfg.Run, cfg.RunName
	if shared {
		agent, run, name = cfg.Project, cfg.RunProject, cfg.RunNameProject
	}
	a.Cmd.SetText(agent.Command)
	a.Dir.SetText(agent.Dir)
	a.Run.SetText(run)
	a.RunName.SetText(name)
	a.Effort = agent.Effort
}

func (u *UI) SpaceEdits() map[string]string {
	d := u.dialog
	out := map[string]string{}
	values := func(c spacefile.Config) map[string]string {
		return spacesettings.TeamValues(spacefile.Render("", c))
	}
	f := &d.agent
	base := f.Cfg.Agent
	if f.Shared.Value {
		base = f.Cfg.Project
	}
	v := f.Sendable()
	if v.Command != base.Command {
		out["agent.command"] = shipview.YamlText(v.Command)
	}
	if v.Dir != base.Dir {
		out["agent.dir"] = shipview.YamlText(v.Dir)
	}
	if v.Effort != base.Effort {
		out["agent.effort"] = shipview.YamlText(v.Effort)
	}
	if f.SpaceID != "" && f.RunChanged() {
		out["run"] = shipview.YamlText(f.RunValue())
	}
	if f.SpaceID != "" && f.RunNameChanged() {
		out["run-name"] = shipview.YamlText(f.RunNameValue())
	}
	if f.AccountChanged() {
		out["account"] = shipview.YamlText(f.AccountName())
	}
	was, now := values(spacefile.Config{Sandbox: d.sandbox.Loaded}), values(spacefile.Config{Sandbox: d.sandbox.Sb})
	for k, v := range now {
		if !spacefile.SameValue(was[k], v) {
			out[k] = v
		}
	}
	for k := range was {
		if _, ok := now[k]; !ok {
			out[k] = ""
		}
	}
	for name, v := range d.sandbox.Sb.Toolchains {
		if d.sandbox.Loaded.Toolchains[name] != v {
			out["tools."+name] = shipview.YamlText(v)
		}
	}
	for name := range d.sandbox.Loaded.Toolchains {
		if _, ok := d.sandbox.Sb.Toolchains[name]; !ok {
			out["tools."+name] = ""
		}
	}
	if !slices.Equal(d.sandbox.Sb.Packages, d.sandbox.Loaded.Packages) {
		out["packages"] = shipview.PackagesText(d.sandbox.Sb.Packages)
	}
	return out
}

func (u *UI) loadProposalForms(d *dialogState, sp core.Space) {
	texts, ok := u.ProposalTextsOf(sp)
	if !ok {
		return
	}
	if f, err := spacefile.FromText(texts[0], texts[1]); err == nil {
		w := &d.worktrees
		w.W = f.Worktree
		w.ForProject = f.Shared && !f.IsMine("worktree", "path")
		w.Path.SetText(f.Worktree.Path)
		w.Loaded = f.Worktree.Path
	}
	if m, err := shipview.TextsFS(texts); err == nil {
		if cfg, err := spaceconfig.Load(m, shipview.ProposalRoot); err == nil {
			d.review.LoadFrom(cfg.Review)
		}
	}
	if d.mcp.Loaded == sp.ID {
		d.mcp.Reseed(sp)
	}
}

func (u *UI) proposalPageChanges(d *dialogState, sp core.Space) layout.Widget {
	card, ok := u.ShownProposal()
	if !ok {
		return nil
	}
	var keys []string
	for _, it := range card.Items {
		ch, ok := core.SettingChangeOf(it)
		if !ok || it.Off || ch.SpaceID != sp.ID || slices.Contains(keys, ch.Key) {
			continue
		}
		github := ch.Key == "mac.github-reads" && d.spaceTab == uiview.SpaceTabGitHub
		if uiview.TabOfKey(ch.Key) != d.spaceTab && !github {
			continue
		}
		keys = append(keys, ch.Key)
	}
	if len(keys) == 0 {
		return nil
	}
	return func(gtx layout.Context) layout.Dimensions {
		p := u.NewSpacePage(d, sp)
		children := []layout.FlexChild{layout.Rigid(u.Area("proposal-page-changes", u.Label(theme.FontUIBold, theme.TextSizeSmall, theme.TextDim, kit.Plural(len(keys), "change", "changes")+" of the proposal on this page").Layout))}
		for _, k := range keys {
			r := uiview.SetRow{Key: k, Label: shipview.SettingName(sp.ID, k), NoTag: true}
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.SetRowView(gtx, p, r) }))
		}
		children = append(children, kit.Vspace(10))
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	}
}

func (u *UI) besideColumn(gtx layout.Context) (image.Rectangle, bool) {
	if !u.inProposal || !u.docks.shown(uiview.TwConcierge) {
		return image.Rectangle{}, false
	}
	if u.inRowDock(uiview.TwConcierge) {
		r := u.plan.dock[u.docks.place[uiview.TwConcierge]]
		return r.Add(image.Pt(0, u.bodyTop)), !r.Empty()
	}
	s := u.sideOf(uiview.TwConcierge)
	if !s.inRow(u) {
		return image.Rectangle{}, false
	}
	width := s.shownW + gtx.Dp(theme.DragHandleHit)
	if s.hasStrip(u) {
		width += gtx.Dp(theme.StripWidth)
	}
	size := gtx.Constraints.Max
	if s.right {
		return image.Rect(size.X-width, u.bodyTop, size.X, size.Y), true
	}
	return image.Rect(0, u.bodyTop, width, size.Y), true
}

func (u *UI) AppProposalMarks(b *settingsview.PageRows) map[int]core.ApprovalItem {
	card, ok := u.ShownProposal()
	if !ok {
		return nil
	}
	var out map[int]core.ApprovalItem
	for _, it := range card.Items {
		ch, ok := core.SettingChangeOf(it)
		if !ok || it.Off || !ch.ThisMac() {
			continue
		}
		r, ok := appsettings.Find(ch.Key)
		if !ok || shipview.PageOfChange(ch).Page != b.Page {
			continue
		}
		row := -1
		for _, want := range []string{r.Label, r.Group} {
			for _, e := range b.Entries {
				if want != "" && e.Label == want && row < 0 {
					row = e.Row
				}
			}
		}
		if row < 0 {
			continue
		}
		if out == nil {
			out = map[int]core.ApprovalItem{}
		}
		out[row] = it
	}
	return out
}

func (u *UI) proposalGets(p *settingsview.SpacePage) (now, after spacesettings.Tldr, ok bool) {
	live := u.LiveSettingsOf(p.Sp)
	if live == nil {
		return now, after, false
	}
	in := u.TldrIn(p)
	after = spacesettings.ReadTldr(in)
	pv := u.ShipProposalWin()
	if pv.Gets == nil {
		pv.Gets = map[core.ID]spacesettings.Tldr{}
	}
	if pv.Ov.Fresh[p.Sp.ID] {
		pv.Gets[p.Sp.ID] = after
		return spacesettings.Tldr{}, after, true
	}
	if sp, found := u.Live().Space(p.Sp.ID); found {
		in.Sandbox = sp.Sandbox
	}
	in.Values = live
	now = spacesettings.ReadTldr(in)
	if reflect.DeepEqual(now, after) {
		return now, after, false
	}
	pv.Gets[p.Sp.ID] = after
	return now, after, true
}

func (u *UI) ProposalSpacePage(p *settingsview.SpacePage) {
	card, ok := u.ShownProposal()
	if !ok {
		return
	}
	pv := u.ShipProposalWin()
	fresh := uiview.IsProposedSpace(p.Sp.ID)
	if pv.Only && !fresh {
		var kept []uiview.SpaceItem
		for _, it := range p.Items {
			if _, _, ok := u.ProposalChangeAt(card, p.Sp.ID, it.Keys); ok {
				kept = append(kept, it)
			}
		}
		if len(kept) > 0 {
			kept[0].Top = 4
		}
		p.Items = kept
	}
	if !u.FirstProposalPage(card, p.Sp.ID, p.D.SpaceTab()) {
		return
	}
	now, after, ok := u.proposalGets(p)
	if !ok {
		return
	}
	name := p.Sp.Name
	gets := uiview.SpaceItem{Top: 4, W: func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Bottom: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return u.GetsView(gtx, name, now, after, fresh) })
	}}
	if fresh {
		gets.Top = 22
		p.Items = append(p.Items, gets)
		return
	}
	if len(p.Items) > 0 && p.Items[0].Top < 12 {
		p.Items[0].Top = 12
	}
	p.Items = append([]uiview.SpaceItem{gets}, p.Items...)
}

func (u *UI) NewSpaceProposalItems(gtx layout.Context, p *settingsview.SpacePage) {
	card, ok := u.ShownProposal()
	if !ok {
		return
	}
	row, ok := uiview.ProposedSpaceRow(card, p.Sp.ID)
	if !ok {
		return
	}
	pv := u.ShipProposalWin()
	d := p.D
	name := p.Sp.Name
	pick, _ := core.ParseUsePick(row.Param(core.UseParamPick))
	clone := pick.Clone
	if row.Problem != "" {
		p.Add(4, u.Area("new-space-proposal:problem", u.NoteColour(uiview.UpperFirst(row.Problem), theme.Danger)))
	}

	status := core.FolderLine
	if f, ok := row.NewSpaceFactsIn(); ok && f.Inside != "" && !f.Git {
		status = core.InsideRepoLine(uiview.TildeUI(u.Home(), f.Inside))
	}
	if f, ok := row.NewSpaceFactsIn(); ok && f.Git {
		status = "Git repository"
		if f.Branch != "" {
			status += " · branch " + f.Branch
		}
	}
	if clone {
		status = "A git link: " + row.Param(core.UseParamURL) + ", cloned into " + row.Param(core.UseParamPath) + " on Approve, not before · Settings › GitHub says where clones go"
	}
	proposedSheetRow(u, p, false, uiview.SetRow{Id: "new-space-folder", Label: "Folder", Control: u.DimMono(uiview.TildeUI(u.Home(), p.Sp.Path)), Help: status,
		Tag: func(gtx layout.Context) layout.Dimensions { return u.ProposalTag(gtx, "proposal-tag:folder", false) }})

	ed := pv.NameEditor(p.Sp.ID)
	want := strings.TrimSpace(row.Param(core.UseParamName))
	for {
		ev, ok := ed.Update(gtx)
		if !ok {
			break
		}
		if _, changed := ev.(widget.ChangeEvent); changed {
			if typed := strings.TrimSpace(ed.Text()); typed != want {
				u.sink.Push(core.EditApprovalItem{CardID: card.ID, ItemID: row.ID, Key: core.UseParamName, Value: typed})
				want = typed
			}
		}
	}
	if !gtx.Source.Focused(ed) && strings.TrimSpace(ed.Text()) != want {
		ed.SetText(want)
	}
	wasName, nameYours := row.Proposed[core.UseParamName]
	useName := pv.Link("use-it:name")
	if useName.Clicked(gtx) && nameYours {
		u.sink.Push(core.EditApprovalItem{CardID: card.ID, ItemID: row.ID, Key: core.UseParamName, Value: wasName})
		ed.SetText(wasName)
	}
	var nameMore layout.Widget
	if nameYours {
		nameMore = u.YoursLine("name", "yours · the Concierge proposed "+kit.CmpOr(wasName, filepath.Base(p.Sp.Path)), useName)
	}
	proposedSheetRow(u, p, nameYours, uiview.SetRow{Id: "new-space-name", Label: "Name", Control: u.Field("field:name", "", ed, filepath.Base(p.Sp.Path), false), More: nameMore,
		Tag: func(gtx layout.Context) layout.Dimensions { return u.ProposalTag(gtx, "proposal-tag:name", nameYours) }})

	p.Heading("new-space-cards", "How agents run here", "")
	p.Add(10, func(gtx layout.Context) layout.Dimensions {
		return u.PresetCardsRow(gtx, d.Sandbox(), func(t core.SandboxType) {
			if w := core.RunsWord(t); w != row.Param(core.UseParamRuns) {
				u.sink.Push(core.EditApprovalItem{CardID: card.ID, ItemID: row.ID, Key: core.UseParamRuns, Value: w})
			}
		}, settingsview.PresetTag{Changes: true})
	}, "sandbox.runs-in")
	p.Add(8, func(gtx layout.Context) layout.Dimensions { return u.ProposedRunsLines(gtx, card, row, name) })

	switch {
	case clone:
		p.Heading("repo-check", settingsview.RepoCheckTitle(true, d.Sandbox().Sb.Type, name), "read once it is cloned")
		p.Text("new-space:check-after-clone", "Approve clones it first; then Sandbox › "+settingsview.RepoCheckTitle(true, d.Sandbox().Sb.Type, name)+" lists what its compose file, .env addresses, lockfiles and tools need there.")
	default:
		u.RepoCheckSection(gtx, p)
	}

	p.Add(14, func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{} })
	p.Row(uiview.SetRow{Key: "account", Keys: []string{"accounts.*"}, Label: "Account", Control: u.SpaceAccountWidget(d.Agent(), false)})

	var rest []string
	for _, ch := range core.NewSpaceSettings(row) {
		rest = append(rest, ch.Key)
	}
	if len(rest) > 0 {
		p.Heading("new-space-rest", "And what else "+name+" gets", "each setting as its page has it")
		p.Items = append(p.Items, u.rowsOfKeys(gtx, p, rest)...)
	}
}

func proposedSheetRow(u *UI, p *settingsview.SpacePage, yours bool, r uiview.SetRow) {
	p.Add(0, func(gtx layout.Context) layout.Dimensions {
		return u.ChangedRowBar(gtx, yours, func(gtx layout.Context) layout.Dimensions { return u.SetRowView(gtx, p, r) })
	})
}

func (u *UI) rowsOfKeys(gtx layout.Context, p *settingsview.SpacePage, keys []string) []uiview.SpaceItem {
	pages := map[uiview.SpaceTab]*settingsview.SpacePage{}
	shown := map[uiview.SpaceTab]map[int]bool{}
	var out []uiview.SpaceItem
	for _, k := range keys {
		tab := uiview.TabOfKey(k)
		q := pages[tab]
		if q == nil {
			q = u.NewSpacePage(p.D, p.Sp)
			switch tab {
			case uiview.SpaceTabSandbox:
				u.SandboxPage(gtx, q)
			case uiview.SpaceTabAgent:
				u.AgentPage(gtx, q)
			case uiview.SpaceTabImage:
				u.ImagePage(gtx, q)
			}
			pages[tab], shown[tab] = q, map[int]bool{}
		}
		i := uiview.ItemOf(q.Items, k)
		if i < 0 {
			v, _ := p.S.Value(k)
			p := p
			out = append(out, uiview.SpaceItem{Keys: []string{k}, W: func(gtx layout.Context) layout.Dimensions {
				return u.SetRowView(gtx, p, uiview.SetRow{Key: k, Label: spacesettings.Name(k), Control: u.PlainValue(uiview.ListWords(v.Row.ValueLabel(v.Text)), false)})
			}})
			continue
		}
		if shown[tab][i] {
			continue
		}
		shown[tab][i] = true
		it := q.Items[i]
		it.Top = 0
		out = append(out, it)
	}
	return out
}

func (u *UI) OpenPermissions(c core.OpenPermissions) {
	u.permissionsTarget = c
	if c.SpaceID == "" {
		u.OpenSettingsPermissions(c)
		return
	}
	sp, ok := u.state.Space(c.SpaceID)
	if !ok {
		return
	}
	u.OpenSpaceSettingsOn(sp, uiview.SpaceTabMCP)
	f := &u.dialog.mcp
	f.Load(u.state, sp)
	f.Perms.Land = uiview.PermLanding{Pending: true, Server: c.Server, Tool: c.Tool, Read: c.Read}
	f.Perms.Picked, f.Perms.Task = true, c.Task
}

func (d *dialogState) prWindowed() bool {
	return d.kind == uiview.DialogCreatePR && d.pr.Info.Existing == 0
}

func shipShows(f func(*shipview.ShipView, core.ApprovalCard, core.ApprovalItem) bool) func(*UI, core.ApprovalCard, core.ApprovalItem) bool {
	return func(u *UI, card core.ApprovalCard, it core.ApprovalItem) bool { return f(&u.ShipView, card, it) }
}
