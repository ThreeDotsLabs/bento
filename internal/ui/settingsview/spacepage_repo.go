package settingsview

import (
	"image"
	"path/filepath"
	"slices"
	"strconv"
	"time"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
	"github.com/ThreeDotsLabs/bento/internal/spacesettings"
	"github.com/ThreeDotsLabs/bento/internal/ui/asksheet"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type repoMem struct {
	diff      bool
	small     bool
	shown     []string
	drawnAt   time.Time
	changedAt time.Time
	unfold    bool
	opened    map[string]bool
	confirm   string
	allRows   bool
	col       asksheet.Column
	views     [2]widget.Clickable
}

const repoDeafFor = uiview.GuardChoice

const repoForgetView = 10 * time.Minute

const repoRedrawnFor = 10 * time.Second

func (u *SettingsView) repoMemOf(id core.ID) *repoMem {
	if u.repoMems == nil {
		u.repoMems = map[core.ID]*repoMem{}
	}
	m, ok := u.repoMems[id]
	if !ok {
		m = &repoMem{}
		u.repoMems[id] = m
	}
	return m
}

func (u *SettingsView) repoSection(gtx layout.Context, p *SpacePage) {
	sp := p.Sp
	if p.D.IsDraft() || sp.Path == "" {
		return
	}
	m := u.repoMemOf(sp.ID)
	if n, ok := u.repoAnswerNotice(sp); ok {
		p.Add(4, func(gtx layout.Context) layout.Dimensions { return u.repoAnswered(gtx, sp, n) }, "overview.repo-answered")
	}
	asking := sp.Team.Asking()
	var kept []core.TeamChange
	for _, c := range sp.Team.Waiting {
		if c.Kept {
			kept = append(kept, c)
		}
	}
	prompt := func(cs, kept []core.TeamChange) layout.Widget {
		item := len(p.Items)
		return func(gtx layout.Context) layout.Dimensions {
			dims := u.repoPrompt(gtx, p, cs, kept)
			if f := u.Sheets.Of("repo-prompt").Foot; f.H > 0 {
				p.pin = &pinnedFoot{item: item, Foot: f}
			}
			return dims
		}
	}
	switch {
	case len(asking) > 0:
		p.Add(4, prompt(asking, nil), "overview.repo-prompt")
	case len(kept) > 0 && m.unfold:
		p.Add(4, prompt(kept, kept), "overview.repo-prompt")
	case len(kept) > 0:
		p.Add(4, func(gtx layout.Context) layout.Dimensions { return u.repoFolded(gtx, p, kept) }, "overview.repo-folded")
	default:
		m.unfold = false
	}
	if len(asking) == 0 && !(len(kept) > 0 && m.unfold) {
		m.shown = nil
	}
	u.repoFileGroup(gtx, p)
	u.repoTrustGroup(gtx, p)
}

func (u *SettingsView) repoAnswerNotice(sp core.Space) (core.Notice, bool) {
	now := u.Now()
	for _, n := range u.State().Notices {
		if n.Kind == core.TeamAnswerKind && n.SpaceID == sp.ID && len(n.Actions) > 0 && (n.Held || n.Until.IsZero() || now.Before(n.Until)) {
			return n, true
		}
	}
	return core.Notice{}, false
}

func spaceAgents(st *core.State, sp core.Space) (panes []core.ID, inMain bool) {
	for i := range sp.Worktrees {
		wt := &sp.Worktrees[i]
		for j := range wt.Tabs {
			tab := &wt.Tabs[j]
			for k := range tab.Panes {
				id := tab.Panes[k].ID
				if _, ok := st.AgentForPane(id); !ok {
					continue
				}
				panes = append(panes, id)
				inMain = inMain || wt.Path == sp.Path
			}
		}
	}
	return panes, inMain
}

func (u *SettingsView) repoAnswered(gtx layout.Context, sp core.Space, n core.Notice) layout.Dimensions {
	allowed := true
	if c, ok := n.Actions[0].Cmd.(core.UndoTeamAnswer); ok {
		allowed = c.Allowed
	}
	r := asksheet.Result{ID: "repo-answered", What: "Allowed what " + sp.Name + "'s space.yml sets", Undo: true}
	panes, _ := spaceAgents(u.State(), sp)
	if !allowed {
		r.Mark, r.What = asksheet.ResultNo, "Not allowed: what "+sp.Name+"'s space.yml sets"
		r.Line = "Agents in " + sp.Name + " start without it."
	} else if len(panes) > 0 {
		r.Line = kit.Plural(len(panes), "agent", "agents") + " in " + sp.Name + " run with the earlier settings"
		r.Next = []asksheet.Action{{ID: "restart", Label: "Restart Them"}}
	}
	if !n.Until.IsZero() {
		gtx.Execute(op.InvalidateCmd{At: n.Until})
	}
	var press asksheet.ResultPress
	dims := u.Area(r.ID, func(gtx layout.Context) layout.Dimensions {
		return asksheet.ResultFrame(u.Kit, gtx, func(gtx layout.Context) layout.Dimensions {
			d, p := u.Sheets.ResultOf(r.ID).Layout(u.MenusOf(), gtx, &r)
			press = p
			return d
		})
	})(gtx)
	switch {
	case press.Undo:
		u.Sink().Push(core.DismissNotice{ID: n.ID})
		u.RunCommand(n.Actions[0].Cmd)
		u.ForgetSpaceRead(sp.ID)
	case press.Next == "restart":
		u.Sink().Push(core.RestartAgents{PaneIDs: panes, Later: true, From: core.RestartFromChange})
		u.Sink().Push(core.DismissNotice{ID: n.ID})
	}
	return dims
}

func (u *SettingsView) repoPrompt(gtx layout.Context, p *SpacePage, cs, kept []core.TeamChange) layout.Dimensions {
	sp := p.Sp
	m := u.repoMemOf(sp.ID)
	now := gtx.Now
	shown := core.TeamShown(cs)
	aimed := m.shown
	if m.shown == nil || now.Sub(m.drawnAt) > repoForgetView {
		m.diff, m.small = false, false
	}
	if m.shown != nil && !slices.Equal(m.shown, shown) {
		m.changedAt = now
	}
	m.shown, m.drawnAt = shown, now
	deaf := aimed == nil || now.Sub(m.changedAt) < repoDeafFor
	if !m.changedAt.IsZero() && now.Sub(m.changedAt) < repoRedrawnFor {
		gtx.Execute(op.InvalidateCmd{At: m.changedAt.Add(repoDeafFor)})
		gtx.Execute(op.InvalidateCmd{At: m.changedAt.Add(repoRedrawnFor)})
	}
	if aimed == nil {
		gtx.Execute(op.InvalidateCmd{})
	}

	sb := promptSandbox(cs, p.D.Sandbox().Sb.Type)
	a := asksheet.Ask{ID: "repo-prompt", Title: promptTitle(sp.Name, cs, sb), Caution: true, Fold: true, Small: m.small, Deaf: deaf, OwnGroups: true, FootApart: true,
		No:  asksheet.Button{Label: "Don't Allow"},
		Yes: asksheet.Button{Label: "Allow", Chord: keymap.Spell("⌘↩"), Kind: kit.ButtonPrimary},
		More: []asksheet.Item{
			{ID: "allow", Label: "Allow", Line: core.TeamAllowLine(sp.Name)},
			{ID: "trust", Label: "Allow and Trust " + sp.Name, Line: "Every agent in " + sp.Name + ", every later change, until you revoke it in Settings › " + sp.Name + " › Overview.", Caution: true},
		}}
	quote, by, fact := promptReason(sp, cs, u.State().Sandboxing.RecordsSince, now, u.Home())
	if kept != nil {
		quote, by, fact = "", "", stateRefused(now, time.Time{}, false)
	}
	if !m.changedAt.IsZero() && now.Sub(m.changedAt) < repoRedrawnFor {
		switch {
		case by != "":
			by += " · redrawn just now"
		case fact != "":
			fact += " · redrawn just now"
		default:
			fact = "Redrawn just now"
		}
	}
	a.Reason, a.By, a.Fact = quote, by, fact
	if cms := commits(cs); len(cms) > 0 {
		a.Dots = append(a.Dots, asksheet.Item{ID: "show-commit", Label: "Show the Commit"})
	} else if len(cs) > 0 && cs[0].From.Subject == "not committed" {
		a.Dots = append(a.Dots, asksheet.Item{ID: "show-commit", Label: "Open space.yml"})
	}
	a.Well = func(gtx layout.Context) layout.Dimensions { return u.repoPromptWell(gtx, p, m, cs, sb) }

	answer := func(allow, trust bool) {
		if deaf {
			return
		}
		var keys []string
		if kept != nil {
			for _, c := range kept {
				keys = append(keys, c.Key)
			}
		}
		switch {
		case trust:
			u.Sink().Push(core.SetRepoTrust{SpaceID: sp.ID, Trusted: true, Asker: core.TrustByHand, Via: core.TrustViaPrompt, Shown: aimed})
		case allow:
			u.Sink().Push(core.AllowTeamChanges{SpaceID: sp.ID, Keys: keys, Shown: aimed})
		case kept != nil:
			m.unfold = false
			return
		default:
			u.Sink().Push(core.KeepMineTeamChanges{SpaceID: sp.ID, Shown: aimed})
		}
		m.unfold = false
		u.ForgetSpaceRead(sp.ID)
	}
	for {
		ev, ok := gtx.Event(key.Filter{Name: key.NameReturn, Required: keymap.Shortcut()})
		if !ok {
			break
		}
		if e, ok := ev.(key.Event); ok && e.State == key.Press {
			answer(true, false)
		}
	}
	dims, press := u.PageAskSheet(gtx, &a)
	switch press.Kind {
	case asksheet.PressYes:
		answer(true, false)
	case asksheet.PressNo:
		answer(false, false)
	case asksheet.PressMore:
		answer(true, press.ID == "trust")
	case asksheet.PressShrink:
		m.small = true
	case asksheet.PressGrow:
		m.small = false
	case asksheet.PressDots:
		if press.ID == "show-commit" {
			u.showFileCommit(sp, cs)
		}
	}
	return dims
}

func (u *SettingsView) showFileCommit(sp core.Space, cs []core.TeamChange) {
	path := spacefile.Project.Rel()
	cms := commits(cs)
	if len(cms) == 0 || len(sp.Worktrees) == 0 {
		u.OpenInBento(filepath.Join(uiview.ExpandHomeUI(u.Home(), sp.Path), path), 0)
		return
	}
	from := cms[len(cms)-1]
	u.Sink().Push(core.ShowPast{WorktreeID: sp.Worktrees[0].ID, Path: path, Pin: true,
		Past: &core.PastRev{Commit: from.Hash, Path: path, Summary: from.Subject}})
	u.CloseDialog()
}

func (u *SettingsView) repoPromptWell(gtx layout.Context, p *SpacePage, m *repoMem, cs []core.TeamChange, sb core.SandboxType) layout.Dimensions {
	on := 0
	if m.diff {
		on = 1
	}
	btns := []*widget.Clickable{&m.views[0], &m.views[1]}
	for i, b := range btns {
		if b.Clicked(gtx) {
			m.diff = i == 1
			on = i
		}
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.SegmentedSmall(gtx, "repo-prompt:view", btns, []string{"Changes", "Diff"}, []string{"changes", "diff"}, on)
		}),
		kit.Vspace(10),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if m.diff {
				return u.repoDiff(gtx, p, cs)
			}
			return u.repoChanges(gtx, p, m, cs, sb)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if !m.diff {
				return layout.Dimensions{}
			}
			sp := p.Sp
			foot := diffFoot(sp, cs, fileDiff(sp.Team.Applied, cs), u.State().Sandboxing.Record(sp.Repo()), gtx.Now)
			return layout.Inset{Top: 8}.Layout(gtx, u.Area("repo-diff:foot", u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, foot).Layout))
		}),
	)
}

func (u *SettingsView) repoChanges(gtx layout.Context, p *SpacePage, m *repoMem, cs []core.TeamChange, sb core.SandboxType) layout.Dimensions {
	sp := p.Sp
	remote := ""
	if h, ok := u.State().RemEnv(sp.NewWorktreesOn); ok {
		remote = h.Name
	}
	worktrees := sp.Team.Applied["sandbox.worktrees"]
	for _, c := range cs {
		if c.Key == "sandbox.worktrees" {
			worktrees = c.Now
		}
	}
	_, inMain := spaceAgents(u.State(), sp)
	byGroup := map[repoGroup][]asksheet.Row{}
	keys := map[repoGroup][]string{}
	var all []asksheet.Row
	show := u.Settings.Win.Sp.Click("btn:repo-g9-show")
	if show.Clicked(gtx) {
		u.ShowSpacePage(sp, uiview.SpaceTabSandbox)
	}
	rowOf := func(c core.TeamChange) asksheet.Row {
		r := asksheet.Row{ID: c.Key, Kind: kit.CmpOr(c.Label, spacesettings.Name(c.Key)), Value: promptValue(c.Now), Mono: c.Now != "",
			Sub: promptSub(sp.Name, c, sb, remote), SubCaution: spacesettings.PromptCaution(c)}
		if c.Was != "" {
			r.Aside = "was " + promptValue(c.Was)
		}
		return r
	}
	add := func(g repoGroup, r asksheet.Row) {
		byGroup[g] = append(byGroup[g], r)
		all = append(all, r)
	}
	for _, pr := range spacesettings.PromptRows(sp.Name, cs, sb, remote) {
		g := pr.Group
		for _, c := range pr.Changes {
			keys[g] = append(keys[g], c.Key)
		}
		if pr.Fold == spacesettings.FoldNone {
			add(g, rowOf(pr.Changes[0]))
			continue
		}
		id := "repo-fold:" + strconv.Itoa(int(g)) + ":" + strconv.Itoa(int(pr.Fold))
		click := u.Settings.Win.Sp.Click("btn:" + id)
		if click.Clicked(gtx) {
			if m.opened == nil {
				m.opened = map[string]bool{}
			}
			m.opened[id] = !m.opened[id]
		}
		aside := "Show…"
		if m.opened[id] {
			aside = "Hide"
		}
		add(g, asksheet.Row{ID: id, Kind: pr.Kind, Value: pr.Value, Mono: true, Sub: pr.Sub, SubCaution: pr.Caution, Aside: aside, AsideClick: click})
		if m.opened[id] {
			for _, c := range pr.Changes {
				add(g, rowOf(c))
			}
		}
	}
	kindW := m.col.Width(u.MenusOf(), gtx, all)
	var children []layout.FlexChild
	for _, g := range repoGroups {
		rows := byGroup[g]
		if len(rows) == 0 {
			continue
		}
		title := repoGroupTitle(g, sp.Name, sb)
		if len(children) > 0 {
			children = append(children, kit.Vspace(12))
		}
		id := "repo-prompt:group:" + strconv.Itoa(int(g))
		children = append(children,
			layout.Rigid(u.Area(id, u.Label(theme.FontUIBold, theme.TextSizeNote, theme.TextDim, title).Layout)),
		)
		if line := groupEditable(sp.Name, keys[g], worktrees, inMain); line != "" {
			id := id + ":g9"
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.CautionBefore(gtx, id, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
							layout.Flexed(1, u.Area(id, u.NoteColour(line, uiview.SbAmber()))),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								if spacesettings.WorktreesOf(worktrees) != core.WorktreesWrite {
									return layout.Dimensions{}
								}
								return layout.Inset{Left: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
									return u.Link(gtx, show, "btn:repo-g9-show", "Show…")
								})
							}),
						)
					})
				})
			}))
		}
		children = append(children,
			kit.Vspace(6),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return asksheet.RowGroups(gtx, len(rows), false, nil, func(gtx layout.Context, i int) layout.Dimensions {
					return asksheet.DrawRow(u.MenusOf(), gtx, "repo-prompt", &rows[i], false, kindW)
				})
			}),
		)
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (u *SettingsView) repoDiff(gtx layout.Context, p *SpacePage, cs []core.TeamChange) layout.Dimensions {
	sp := p.Sp
	lines := fileDiff(sp.Team.Applied, cs)
	return asksheet.Group(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: 6, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			children := make([]layout.FlexChild, 0, len(lines))
			for i, l := range lines {
				children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.diffLineView(gtx, "repo-diff:line:"+strconv.Itoa(i), l)
				}))
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
		})
	})
}

func (u *SettingsView) diffLineView(gtx layout.Context, id string, l diffLine) layout.Dimensions {
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	rec := op.Record(gtx.Ops)
	dims := layout.Inset{Left: 12, Right: 12, Top: 1, Bottom: 1}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Dp(16)
				return u.Label(theme.FontMono, theme.TextSizeMono, theme.TextDim, string(l.Mark)).Layout(gtx)
			}),
			layout.Flexed(1, u.Area(id, func(gtx layout.Context) layout.Dimensions {
				t := u.Label(theme.FontMono, theme.TextSizeMono, theme.Text, l.Text)
				t.MaxLines = 0
				return t.Layout(gtx)
			})),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !l.InUse {
					return layout.Dimensions{}
				}
				return layout.Inset{Left: 12}.Layout(gtx, u.Area(id+":in-use", u.Label(theme.FontUI, theme.TextSizeNote, theme.Caution, "in use, asks").Layout))
			}),
		)
	})
	call := rec.Stop()
	switch {
	case l.InUse:
		kit.FillRectAt(gtx, image.Rect(0, 0, gtx.Dp(2), dims.Size.Y), theme.Caution)
	case l.Mark == '+':
		kit.FillRectAt(gtx, image.Rectangle{Max: dims.Size}, theme.DiffAddBg)
	case l.Mark == '-':
		kit.FillRectAt(gtx, image.Rectangle{Max: dims.Size}, theme.DiffDelBg)
	}
	call.Add(gtx.Ops)
	return dims
}

func (u *SettingsView) repoFolded(gtx layout.Context, p *SpacePage, kept []core.TeamChange) layout.Dimensions {
	sp := p.Sp
	now := gtx.Now
	rec := u.State().Sandboxing.Record(sp.Repo())
	at, revoked := time.Time{}, false
	for _, c := range kept {
		if v, ok := recorded(rec, c.Key, c.Now); ok && v.Refused && v.At.After(at) {
			at, revoked = v.At, v.Revoked
		}
	}
	line := refusedHow(now, at, revoked) + " · " + kit.Plural(len(kept), "setting", "settings")
	switch l := lastAllowed(rec); {
	case revoked:
		line += " · agents start without them"
	case !l.IsZero():
		line += " · agents run with what you allowed " + onDay(now, l)
	default:
		line += " · agents run with Bento's defaults"
	}
	r := asksheet.Result{ID: "repo-folded", Mark: asksheet.ResultNo, What: sp.Name + "'s space.yml: not allowed", Line: line,
		Next: []asksheet.Action{{ID: "allow", Label: "Allow…"}}}
	var press asksheet.ResultPress
	dims := u.Area(r.ID, func(gtx layout.Context) layout.Dimensions {
		return asksheet.ResultFrame(u.Kit, gtx, func(gtx layout.Context) layout.Dimensions {
			d, p := u.Sheets.ResultOf(r.ID).Layout(u.MenusOf(), gtx, &r)
			press = p
			return d
		})
	})(gtx)
	if press.Next == "allow" {
		m := u.repoMemOf(sp.ID)
		m.unfold, m.diff, m.small = true, false, false
	}
	return dims
}

func (u *SettingsView) repoFileGroup(gtx layout.Context, p *SpacePage) {
	sp := p.Sp
	rows := slices.DeleteFunc(fileRows(sp, u.State().Sandboxing, u.Now()), func(r fileRow) bool { return r.Waits })
	if len(rows) == 0 {
		return
	}
	m := u.repoMemOf(sp.ID)
	w := &u.Settings.Win.Sp
	trusted := u.State().RepoTrustOf(sp.ID).Trusted
	var allowed bool
	var revoke []core.TeamChange
	for _, r := range rows {
		if r.Allowed {
			allowed = true
			revoke = append(revoke, core.TeamChange{Key: r.Key, Label: r.Label, Now: r.Value, Hash: r.Hash})
		}
	}
	head, id := "", ""
	if !trusted && allowed {
		head, id = "Revoke…", "btn:repo-file-revoke"
	}
	var btn *widget.Clickable
	if id != "" {
		btn = w.Click(id)
		if btn.Clicked(gtx) {
			m.confirm = "revoke"
		}
	}
	if m.confirm == "revoke" && len(revoke) == 0 {
		m.confirm = ""
	}
	if m.confirm == "revoke" {
		p.HeadingAsk(func(gtx layout.Context) layout.Dimensions {
			dims, press := u.confirmBand(gtx, ConfirmBand{ID: "repo-revoke", Title: "Revoke what " + sp.Name + "'s space.yml sets?",
				Fact: "From their next start, agents in " + sp.Name + " start without it, as after Don't Allow. Running agents keep theirs.",
				No:   "Cancel", Yes: "Revoke"})
			switch press {
			case ConfirmYes:
				u.Sink().Push(core.RevokeTeamValues{SpaceID: sp.ID, Changes: revoke})
				u.ForgetSpaceRead(sp.ID)
				m.confirm = ""
			case ConfirmNo:
				m.confirm = ""
			}
			return dims
		}, "overview.repo-revoke")
	} else {
		p.HeadingWith("repo-file", "From "+sp.Name+"'s space.yml", func(gtx layout.Context) layout.Dimensions {
			if btn == nil {
				return layout.Dimensions{}
			}
			return u.SmallButton(gtx, btn, id, head, false)
		})
	}
	_, inMain := spaceAgents(u.State(), sp)
	worktrees := sp.Team.Applied["sandbox.worktrees"]
	show := w.Click("btn:repo-g9-row-show")
	if show.Clicked(gtx) {
		u.ShowSpacePage(sp, uiview.SpaceTabSandbox)
	}
	shown := rows
	if !m.allRows && len(rows) > repoRowsShown+1 {
		shown = rows[:repoRowsShown]
		more := w.Click("btn:repo-file-more")
		if more.Clicked(gtx) {
			m.allRows = true
		}
		defer p.Add(4, func(gtx layout.Context) layout.Dimensions {
			return u.Link(gtx, more, "btn:repo-file-more", "… "+strconv.Itoa(len(rows)-repoRowsShown)+" more rows")
		}, "overview.repo-more")
	}
	for _, r := range shown {
		g9 := ""
		if r.Allowed || r.State == stateTrusted {
			g9 = fileEditable(sp.Name, r.Key, worktrees, inMain)
		}
		p.InGroup(u.Area("repo-row:"+r.Key, func(gtx layout.Context) layout.Dimensions {
			return u.LookRowView(gtx, LookRow{ID: "repo:" + r.Key, Label: r.Label,
				Control: func(gtx layout.Context) layout.Dimensions {
					l := u.Label(theme.FontMono, theme.TextSizeMono, theme.Text, promptValue(r.Value))
					l.MaxLines = 3
					if r.Was == "" {
						return layout.Inset{Top: 2}.Layout(gtx, l.Layout)
					}
					return layout.Inset{Top: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
							layout.Rigid(l.Layout),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return layout.Inset{Left: 10}.Layout(gtx, u.Area("repo-was:"+r.Key, u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "was "+promptValue(r.Was)).Layout))
							}),
						)
					})
				},
				LineW: func(gtx layout.Context) layout.Dimensions {
					ink := theme.TextDim
					if r.Waits {
						ink = uiview.SbAmber()
					}
					text := r.State
					if r.Changed && r.From != "" {
						text += " · changed in " + r.From
					}
					state := u.Area("repo-state:"+r.Key, u.NoteColour(text, ink))
					if g9 == "" {
						return state(gtx)
					}
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(state),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.CautionBefore(gtx, "repo-g9:"+r.Key, u.Area("repo-g9:"+r.Key, u.NoteColour(g9, uiview.SbAmber())))
						}),
					)
				}})
		}), r.Key)
	}
}

const repoRowsShown = 3

func (u *SettingsView) repoTrustGroup(gtx layout.Context, p *SpacePage) {
	sp := p.Sp
	if sp.NoGit {
		return
	}
	tr := u.State().RepoTrustOf(sp.ID)
	unread := p.S.Problem != nil && p.S.Problem.Path == spacefile.Project.Rel()
	if !tr.Trusted && !p.S.File.Shared && !unread && len(sp.Team.Applied) == 0 && len(sp.Team.Waiting) == 0 {
		return
	}
	m := u.repoMemOf(sp.ID)
	w := &u.Settings.Win.Sp
	trust, revoke := w.Click("btn:repo-trust"), w.Click("btn:repo-revoke-trust")
	if !tr.Trusted && trust.Clicked(gtx) {
		m.confirm = "trust"
	}
	if tr.Trusted && revoke.Clicked(gtx) {
		u.Sink().Push(core.SetRepoTrust{SpaceID: sp.ID, Trusted: false, Asker: core.TrustByHand, Via: core.TrustViaSettings})
		u.ForgetSpaceRead(sp.ID)
	}
	if tr.Trusted && m.confirm == "trust" {
		m.confirm = ""
	}
	now := u.Now()
	if m.confirm == "trust" {
		p.HeadingAsk(func(gtx layout.Context) layout.Dimensions {
			dims, press := u.confirmBand(gtx, ConfirmBand{ID: "repo-trust-ask", Title: "Trust " + sp.Name + "'s repository?", Caution: true,
				Fact: "Anyone who can change space.yml can run commands on your Mac.",
				No:   "Cancel", Yes: "Trust " + sp.Name,
				Under: &asksheet.Under{Label: "Trust " + sp.Name, Line: "Every agent in " + sp.Name + ", every later change, until you revoke it in Settings › " + sp.Name + " › Overview."}})
			switch press {
			case ConfirmYes:
				u.Sink().Push(core.SetRepoTrust{SpaceID: sp.ID, Trusted: true, Asker: core.TrustByHand, Via: core.TrustViaSettings})
				u.ForgetSpaceRead(sp.ID)
				m.confirm = ""
			case ConfirmNo:
				m.confirm = ""
			}
			return dims
		}, "overview.repo-trust-ask")
	} else {
		p.Heading("repo-trust", "Repository", "")
	}
	line := "Bento asks you before space.yml can change anything on your Mac"
	if tr.Trusted {
		line = "Since " + dayWords(now, tr.Since) + " · changes apply without asking"
		if l := tr.Last; l != nil {
			last := ""
			switch {
			case l.From.Hash != "" && l.From.By != "":
				last = uiShort(l.From.Hash) + ", " + l.From.By
			case l.From.Hash != "":
				last = uiShort(l.From.Hash)
			default:
				last = dayWords(now, l.At)
			}
			line += " · last change " + last
		}
	}
	p.InGroup(u.Area("repo-trust", func(gtx layout.Context) layout.Dimensions {
		return u.LookRowView(gtx, LookRow{ID: "repo-trust", Label: "space.yml",
			Control: func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						if tr.Trusted {
							return u.CautionBefore(gtx, "repo-trust", u.Area("repo-trust:state", u.Label(theme.FontUI, theme.TextSize, theme.Text, "Trusted").Layout))
						}
						return u.Area("repo-trust:state", u.Label(theme.FontUI, theme.TextSize, theme.Text, "Restricted").Layout)(gtx)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Left: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							if tr.Trusted {
								return u.SmallButton(gtx, revoke, "btn:repo-revoke-trust", "Revoke", false)
							}
							return u.SmallButton(gtx, trust, "btn:repo-trust", "Trust…", false)
						})
					}),
				)
			},
			LineW: u.Area("repo-trust:line", u.NoteColour(line, theme.TextDim))})
	}), core.RepoTrustKey)
}

func (u *SettingsView) repoFindings(gtx layout.Context, p *SpacePage) {
	sp := p.Sp
	w := &u.Settings.Win.Sp
	rec := u.State().Sandboxing.Record(sp.Repo())
	now := u.Now()
	if f := sp.LocalFinding; f != nil {
		copyFix := w.Click("btn:repo-local-copy")
		if copyFix.Clicked(gtx) && f.Fix != "" {
			u.SetPendingCopy(f.Fix)
		}
		text := sp.Name + "'s repository tracks " + f.Path + ", so Bento doesn't read it"
		line := "That file is for one person's settings. To make it yours again: " + f.Fix + ", then commit."
		btn, label := copyFix, "Copy the Command"
		if f.Fix == "" {
			text = "Bento doesn't read " + f.Path + ": git couldn't say whose it is"
			line, btn = f.Why, nil
		}
		p.Add(4, func(gtx layout.Context) layout.Dimensions {
			return u.repoFinding(gtx, "repo-finding:local", text, line, btn, "btn:repo-local-copy", label)
		}, "overview.local-finding")
	}
	if pr := p.S.Problem; pr != nil {
		open := w.Click("btn:space-file-open-error")
		if open.Clicked(gtx) {
			u.OpenInBento(filepath.Join(sp.Path, pr.Path), pr.Line)
		}
		good := p.S.LastGood()
		text, line := problemWords(sp, *pr, good, rec, now)
		p.Add(4, func(gtx layout.Context) layout.Dimensions {
			return u.repoFinding(gtx, "overview:problem", text, line, open, "btn:space-file-open-error", "Open in Editor")
		}, "overview.problem")
	}
	if key := p.S.File.Closed; key != "" {
		text := "Bento keeps all of " + sp.Name + "'s space.yml out: it couldn't keep " + spacesettings.Name(key) + " out alone"
		line := "The values in use before this version stay in use · " + key
		p.Add(4, func(gtx layout.Context) layout.Dimensions {
			return u.repoFinding(gtx, "repo-finding:closed", text, line, nil, "", "")
		}, "overview.closed")
	}
	if len(p.S.Unknown) > 0 {
		if u.Settings.Win.ignoredOpen == nil {
			u.Settings.Win.ignoredOpen = map[string]*widget.Clickable{}
		}
		rest := "Left out. The rest of " + sp.Name + "'s space.yml is in use as you allowed it."
		if u.State().RepoTrustOf(sp.ID).Trusted {
			rest = "Left out. The rest of " + sp.Name + "'s space.yml is in use."
		}
		for _, k := range p.S.Unknown {
			if pr := p.S.Problem; pr != nil && pr.Typo && pr.Path == k.Path && pr.Line == k.Line {
				continue
			}
			c := u.Settings.Win.ignoredOpen[k.Path+":"+k.Key]
			if c == nil {
				c = &widget.Clickable{}
				u.Settings.Win.ignoredOpen[k.Path+":"+k.Key] = c
			}
			path := filepath.Join(uiview.ExpandHomeUI(u.Home(), sp.Path), k.Path)
			if c.Clicked(gtx) {
				u.OpenInBento(path, k.Line)
			}
			line := rest + " · line " + strconv.Itoa(k.Line) + " of " + k.Path
			p.Add(4, func(gtx layout.Context) layout.Dimensions {
				return u.repoFinding(gtx, "overview-ignored:"+k.Key, "This Bento doesn't know "+k.Key, line, c, "link:open-ignored:"+k.Key, "Open in Editor")
			}, unknownKey(k))
		}
	}
}

func problemWords(sp core.Space, pr spacefile.Problem, good bool, rec *core.RepoRecord, now time.Time) (text, line string) {
	name := "space.yml"
	if pr.Path != "" {
		name = filepath.Base(pr.Path)
	}
	switch {
	case pr.Invalid:
		text = sp.Name + "'s " + name + " is not in use: " + pr.Msg
	case pr.Typo:
		return sp.Name + "'s " + pr.Head(), pr.Detail() + " · " + problemThen(sp, pr, good)
	default:
		text = sp.Name + "'s " + name + " has an error: " + pr.Detail()
		if pr.Conflict {
			text = sp.Name + "'s " + name + " has a merge conflict: " + pr.Detail()
		}
	}
	if !good {
		until := "Until it's fixed"
		if pr.Invalid {
			until = "Until it's fixed"
		}
		return text, "Nothing of it is in use. " + until + ", new agents of " + sp.Name + " don't start."
	}
	return text, "Nothing of this version is in use. " + runsWithLine(rec, now)
}

func (u *SettingsView) repoFinding(gtx layout.Context, id, text, line string, btn *widget.Clickable, btnID, label string) layout.Dimensions {
	return u.Area(id, func(gtx layout.Context) layout.Dimensions {
		return layout.Background{}.Layout(gtx,
			func(gtx layout.Context) layout.Dimensions {
				kit.NoticeFace(gtx, gtx.Constraints.Min, uiview.SbAmber())
				return layout.Dimensions{Size: gtx.Constraints.Min}
			},
			func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return layout.UniformInset(10).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return u.CautionBefore(gtx, id, u.Area(id+":text", func(gtx layout.Context) layout.Dimensions {
										l := u.Label(theme.FontUIBold, theme.TextSize, theme.Text, text)
										l.MaxLines = 0
										return l.Layout(gtx)
									}))
								}),
								kit.Vspace(3),
								layout.Rigid(u.Area(id+":line", u.NoteColour(line, theme.TextDim))),
							)
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if btn == nil {
								return layout.Dimensions{}
							}
							return layout.Inset{Left: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								return u.Button(gtx, btn, btnID, label, false)
							})
						}),
					)
				})
			},
		)
	})(gtx)
}
