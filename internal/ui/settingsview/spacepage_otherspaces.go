package settingsview

import (
	"fmt"
	"strings"

	"gioui.org/layout"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
	"github.com/ThreeDotsLabs/bento/internal/spacesettings"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const otherSpacesKey = "sandbox.other-spaces.*"

type otherSpacesState struct {
	peek     string
	unticked bool
	reading  []string
}

var (
	otherLevelWords = []string{"Off", "Knows", "Sees", "Reads"}
	otherLevelIDs   = []string{"off", core.ReachKnow, core.ReachSee, core.ReachRead}
)

func otherLevelOf(r core.Reach) int {
	switch {
	case r.Read:
		return 3
	case r.See:
		return 2
	case r.Know:
		return 1
	}
	return 0
}

func otherReachAt(level int) core.Reach {
	return core.Reach{Know: level >= 1, See: level >= 2, Read: level >= 3}
}

func (u *SettingsView) agentsAskRow(p *SpacePage, f *SandboxForm, grey string) {
	line := "Cards you approve and reads, as Your other spaces says."
	if f.Sb.Tools == core.ToolsOff {
		line = "No cards and no reads from bento for " + uiview.PossessiveOf(u.spaceWords(f)) + " agents: their files and terminal only."
	}
	p.Row(uiview.SetRow{Key: "sandbox.tools", Label: spacesettings.ToolsLabel, Grey: grey, Help: line, Control: func(gtx layout.Context) layout.Dimensions {
		if grey != "" {
			gtx = gtx.Disabled()
		}
		return u.switchOf(gtx, "sandbox-tools", f.Sb.Tools != core.ToolsOff, func(on bool) {
			if !on {
				f.Sb.Tools = core.ToolsOff
				return
			}
			if f.Sb.Tools == core.ToolsOff {
				f.Sb.Tools = core.ToolsSpace
			}
		})
	}})
}

func (u *SettingsView) setOther(f *SandboxForm, folder string, r core.Reach) {
	f.Sb = f.Sb.WithOther(folder, u.Home(), r)
}

func (u *SettingsView) formReach(f *SandboxForm) core.Sandbox {
	sb := f.Sb
	if sb.Tools == core.ToolsAll && !u.granted(f, core.GrantToolsAll, "all") {
		sb.Tools = core.ToolsSpace
	}
	return sb
}

func (u *SettingsView) otherSpacesSection(gtx layout.Context, p *SpacePage) {
	f := p.D.Sandbox()
	name := u.spaceWords(f)
	p.HeadingWith("other-spaces", "Your other spaces", u.Area("other-spaces:only-you", u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "only you").Layout))
	if f.Sb.Tools == core.ToolsOff {
		p.InGroup(otherQuiet(u, "other-spaces:off", uiview.PossessiveOf(name)+" agents don't use bento's MCP, so they know nothing of your other spaces: turn "+spacesettings.ToolsLabel+" on above."), otherSpacesKey)
		return
	}
	legend := u.LevelLegend("other-spaces:legend", [][2]string{{"Knows", "its name and repository"}, {"Sees", "its rows of your Agents list, no code"}, {"Reads", "its code, never changing it"}}, "")
	p.Add(0, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(legend),
			layout.Rigid(u.Area("other-spaces:sub", u.NoteColour("An agent here can always ask you to start an agent in a space you name.", theme.TextDim))),
		)
	})
	if !f.Sb.Contains() {
		p.InGroup(otherQuiet(u, "other-spaces:grey", otherSpacesGreyWhy(name, f.Sb)), otherSpacesKey)
		for _, r := range u.otherRows(p) {
			r.grey, r.own, r.reach = true, false, greyedReach(f.Sb)
			p.InGroup(func(gtx layout.Context) layout.Dimensions { return u.otherRowView(gtx, p, r) })
		}
		return
	}
	for i, r := range u.otherRows(p) {
		var keys []string
		if i == 0 {
			keys = []string{otherSpacesKey}
		}
		p.InGroup(func(gtx layout.Context) layout.Dimensions { return u.otherRowView(gtx, p, r) }, keys...)
	}
	st := &u.Settings.Win.Sp.others
	if st.unticked {
		line := "From each agent's next call; files from its restart. What an agent already read stays in its conversation."
		if len(st.reading) > 0 {
			line += " " + uiview.AndWords(st.reading) + " still " + uiview.Plural3(len(st.reading), "reads", "read") + " its files until " + uiview.Plural3(len(st.reading), "it restarts", "they restart") + "."
		}
		p.InGroup(otherQuiet(u, "other-spaces:unticked", line))
	}
}

func otherQuiet(u *SettingsView, id, text string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: 9, Bottom: 9, Left: lookRowPadX, Right: lookRowPadX}.Layout(gtx, u.Area(id, u.NoteColour(text, theme.TextDim)))
	}
}

func otherSpacesGreyWhy(name string, sb core.Sandbox) string {
	where := "With no sandbox they can read your Mac as you do"
	switch {
	case sb.Type == core.SandboxMac:
		where = "In the Mac sandbox they reach bento as you do"
	case sb.Docker == core.DockerSocket:
		where = "With your Docker socket mounted, agents can reach any folder on your Mac"
	}
	where += ", so bento can't hide a space from them"
	if sb.Type == core.SandboxMac {
		where += "; they read none of their files"
	}
	return uiview.PossessiveOf(name) + " agents see every space and can ask you to start an agent in any of them. " + where + ". To choose access per space, switch " + uiview.PossessiveOf(name) + " agents to Docker or a Private VM above. Your choices here are kept for then."
}

func greyedReach(sb core.Sandbox) core.Reach {
	if sb.Type == core.SandboxMac {
		return core.Reach{Know: true, See: true}
	}
	return core.Reach{Know: true, See: true, Read: true}
}

type otherRow struct {
	id     string
	folder string
	name   string
	sub    string
	reach  core.Reach
	own    bool
	space  core.Space
	grey   bool
}

func (u *SettingsView) otherRows(p *SpacePage) []otherRow {
	sb, home := u.formReach(p.D.Sandbox()), u.Home()
	rows := []otherRow{{id: "every", name: "Every other space", sub: "and ones you add later", reach: sb.EveryOther()}}
	for _, sp := range u.State().Spaces {
		if sp.ID == p.Sp.ID {
			continue
		}
		rows = append(rows, otherRow{id: string(sp.ID), folder: sp.Path, name: sp.Name, sub: sp.Path,
			reach: sb.ReachIn(sp.Path, home), own: sb.OtherSpaces.OwnIn(sp.Path, home), space: sp})
	}
	return rows
}

func (u *SettingsView) stillReading(spaceID core.ID, folder string) []string {
	var out []string
	for _, ag := range u.State().Agents {
		if ag.SpaceID != spaceID {
			continue
		}
		_, wt, pane, ok := u.State().Pane(ag.PaneID)
		if !ok || pane.Sandbox.Phase != core.PhaseRunning {
			continue
		}
		if sb, ok := sandbox.FromKey(pane.Sandbox.Key); ok && sb.ReachIn(folder, u.Home()).Read {
			out = append(out, ag.Name+" in "+uiview.AgentBranch(wt))
		}
	}
	return out
}

func (u *SettingsView) otherRowView(gtx layout.Context, p *SpacePage, r otherRow) layout.Dimensions {
	f := p.D.Sandbox()
	w := &u.Settings.Win.Sp
	st := &w.others
	home := u.spaceWords(f)
	peekID := r.folder
	if r.id == "every" {
		peekID = "*"
	}
	show := w.Click("btn:other-spaces-show:" + r.id)
	if show.Clicked(gtx) {
		if st.peek == peekID {
			st.peek = ""
		} else {
			st.peek = peekID
		}
	}
	level := otherLevelOf(r.reach)
	control := func(gtx layout.Context) layout.Dimensions {
		if r.grey {
			gtx = gtx.Disabled()
		}
		id := "other-spaces:" + r.id
		dims := u.LookTrack(gtx, id, otherLevelIDs, otherLevelWords, level, kit.ArrowMoves, func(i int) {
			if !r.grey {
				u.otherPick(f, r, i)
			}
		})
		state := otherLevelIDs[level]
		if r.grey {
			state = "greyed"
		}
		return kit.LabelledBox(id+":is:"+state, func(gtx layout.Context) layout.Dimensions { return dims })(gtx)
	}
	var lineText string
	switch {
	case r.grey:
	case r.id != "every" && r.reach.Hidden():
		lineText = "Hidden: they only see it if you mention it."
	case r.id != "every" && sandbox.Rank(r.space.Sandbox) < sandbox.Rank(f.Sb):
		lineText = fmt.Sprintf("A request for an agent here reaches you as a prompt to start yourself: %s agents run %s, looser than %s %s.", uiview.PossessiveOf(r.name), core.RunsWords(r.space.Sandbox), uiview.PossessiveOf(home), f.Sb.Type.Name())
	case r.reach.Read:
		lineText = "Reads its files from each agent's next restart, never changing them."
	}
	showWords := "What they would see"
	if st.peek == peekID {
		showWords = "Hide what they would see"
	}
	row := LookRow{ID: "other-spaces:row:" + r.id, Label: r.name, Sub: r.sub, Grey: map[bool]string{true: " "}[r.grey], Control: control,
		Caution: !r.grey && r.reach.Read,
		LineW: func(gtx layout.Context) layout.Dimensions {
			if r.grey {
				return layout.Dimensions{}
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if lineText == "" {
						return layout.Dimensions{}
					}
					return layout.Inset{Right: 10}.Layout(gtx, u.Area("other-spaces:line:"+r.id, func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Max.X = max(gtx.Constraints.Max.X-gtx.Dp(160), gtx.Constraints.Max.X/2)
						return u.NoteColour(lineText, theme.TextDim)(gtx)
					}))
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.moreLink(gtx, show, "btn:other-spaces-show:"+r.id, showWords)
				}),
			)
		},
	}
	if r.id != "every" && r.reach.Hidden() {
		row.LineW = func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
				layout.Rigid(u.Area("other-spaces:hidden:"+r.id, u.NoteColour(lineText, theme.TextDim))),
				kit.Hspace(10),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.moreLink(gtx, show, "btn:other-spaces-show:"+r.id, showWords)
				}),
			)
		}
	}
	if r.own && !r.grey {
		row.Word = func(gtx layout.Context) layout.Dimensions {
			return u.sourceWord(gtx, "word:other:"+r.id, "other-spaces:you:"+r.id, "yours", func() []menus.MenuItem {
				every := otherLevelWords[otherLevelOf(u.formReach(f).EveryOther())]
				return []menus.MenuItem{
					menuHead("other-word-head:"+r.id, "Yours, in "+spacefile.LocalName+": changed from Every other space"),
					{Id: "btn:other-spaces-reset:" + r.id, Label: "Reset to Every Other Space", Line: "Every other space's: " + every, Action: func() { u.otherReset(f, r) }},
				}
			})
		}
	}
	if st.peek == peekID && !r.grey {
		row.More = func(gtx layout.Context) layout.Dimensions { return u.otherPeek(gtx, p, r) }
	}
	return u.LookRowView(gtx, row)
}

func (u *SettingsView) otherPick(f *SandboxForm, r otherRow, level int) {
	st := &u.Settings.Win.Sp.others
	next := otherReachAt(level)
	if level < otherLevelOf(r.reach) {
		st.reading = nil
		if r.reach.Read && !next.Read && r.folder != "" {
			st.reading = u.stillReading(f.spaceID, r.folder)
		}
		u.setOther(f, r.folder, next)
		st.unticked = true
		return
	}
	st.unticked = false
	if next.Read {
		f.Confirm = u.otherReadConfirm(f, r.folder, r.name, func(f *SandboxForm) { u.setOther(f, r.folder, next) })
		return
	}
	u.setOther(f, r.folder, next)
}

func (u *SettingsView) otherReset(f *SandboxForm, r otherRow) {
	every := u.formReach(f).EveryOther()
	reset := func(f *SandboxForm) { f.Sb.OtherSpaces = f.Sb.OtherSpaces.ResetIn(r.folder, u.Home()) }
	if every.Read && !r.reach.Read {
		f.Confirm = u.otherReadConfirm(f, r.folder, r.name, reset)
		return
	}
	reset(f)
}

func (u *SettingsView) otherReadConfirm(f *SandboxForm, folder, name string, apply func(f *SandboxForm)) *sandboxConfirm {
	files, title := "every other space's files, also the ones you add later", "Let agents in %s read every other space's files?"
	if folder != "" {
		files, title = uiview.PossessiveOf(name)+" files", "Let agents in %s read "+uiview.PossessiveOf(name)+" files?"
	}
	rows := []confirmRow{
		{kind: "Reads", value: files + ": the main checkout and every worktree, uncommitted work and files git ignores (.env) included, from each agent's next restart"},
		{kind: "Sees", value: "what is in progress there too: its rows of your Agents list"},
		{kind: "Can't", value: "change a file there; start an agent there without your card"},
	}
	switch p, _ := f.Sb.Net().Parts(); {
	case p.Internet == core.InternetListed && !p.Host:
		rows = append(rows, confirmRow{kind: "Reaches", value: uiview.PossessiveOf(u.spaceWords(f)) + " agents reach the addresses listed and their model: what they read can go there"})
	default:
		rows = append(rows, confirmRow{kind: "Reaches", value: uiview.PossessiveOf(u.spaceWords(f)) + " agents can reach the Internet: what they read can leave your Mac"})
	}
	rows = append(rows, confirmRow{kind: "Until", value: "you set it back here"})
	return &sandboxConfirm{id: "other-spaces-read", title: title, rows: rows, button: "Let Them Read", apply: apply}
}

const otherPeekNever = "Excluded: file contents and diffs (requires Read its files), terminal output, full conversations beyond the list preview, queued messages, settings, and secrets. Pull request text uses repository permissions instead."

func (u *SettingsView) otherPeek(gtx layout.Context, p *SpacePage, r otherRow) layout.Dimensions {
	home := u.spaceWords(p.D.Sandbox())
	reach := r.reach
	var children []layout.FlexChild
	line := func(id, text string) {
		children = append(children, kit.Vspace(2), layout.Rigid(u.Area(id, u.NoteColour(text, theme.Text))))
	}
	if r.id == "every" {
		children = append(children, layout.Rigid(u.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.Text, "What they would see of each space, as you tick it").Layout))
		line("other-peek:each-know", "Know it exists: its name, its folder and its repository.")
		line("other-peek:each-agent", "See what is in progress there: each agent's "+strings.Join(core.AgentRowFieldWords(), ", ")+"; its worktrees' branches and pull request numbers; its changed files' names and line counts.")
		line("other-peek:each-read", "Read its files: its main checkout and every worktree, read-only, from each agent's next restart.")
	} else {
		sp, _ := u.State().Space(core.ID(r.id))
		children = append(children, layout.Rigid(u.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.Text, "What "+uiview.PossessiveOf(home)+" agents would see of "+r.name+", right now").Layout))
		if reach.Hidden() {
			line("other-peek:hidden:"+r.id, "Nothing: they only see "+r.name+" if you mention it.")
		} else {
			line("other-peek:know:"+r.id, "Name "+sp.Name+" · folder "+sp.Path+" · its repository, as its remotes name it.")
		}
		if reach.See {
			children = append(children, kit.Vspace(6), layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.peekAgents(gtx, sp) }))
			line("other-peek:worktrees:"+r.id, "Worktrees: "+core.SeenWorktreeWords(u.State().SeenWorktrees(sp, u.prNumber)))
			line("other-peek:files:"+r.id, "Changed files: "+u.peekFiles(sp))
		}
		if reach.Read {
			line("other-peek:read:"+r.id, "Read-only, from each agent's next restart: "+strings.Join(u.peekFolders(sp), " · "))
		}
	}
	children = append(children, kit.Vspace(8), layout.Rigid(kit.Hline(theme.Border)), kit.Vspace(6),
		layout.Rigid(u.Area("other-peek:never", u.NoteColour(otherPeekNever, theme.TextDim))))
	return u.Area("other-peek:"+r.id, u.rowBox(func(gtx layout.Context) layout.Dimensions {
		return layout.UniformInset(10).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
		})
	}))(gtx)
}

func (u *SettingsView) prNumber(wt core.ID) int {
	if u.Pulls() == nil {
		return 0
	}
	if pr, ok := u.Pulls().PRForBranch(wt); ok {
		return pr.Number
	}
	return 0
}

func (u *SettingsView) peekFolders(sp core.Space) []string {
	out := []string{sp.Path}
	for _, wt := range sp.Worktrees {
		if wt.Path != sp.Path {
			out = append(out, wt.Path)
		}
	}
	return out
}

func (u *SettingsView) peekAgents(gtx layout.Context, sp core.Space) layout.Dimensions {
	var rows []layout.FlexChild
	for i := range u.State().Agents {
		ag := &u.State().Agents[i]
		if ag.SpaceID != sp.ID {
			continue
		}
		row := u.State().AgentRowOf(ag, u.Now())
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.peekRow(gtx, string(ag.ID), row) }))
	}
	if len(rows) == 0 {
		return u.Area("other-peek:no-agents", u.NoteColour("no agents", theme.TextDim))(gtx)
	}
	return u.Box(gtx, theme.Border, theme.Surface, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
	})
}

func PeekWords(row core.AgentRow) map[string]string {
	out := map[string]string{"Status": row.Status, "Title": row.Title, "Space": row.Space, "Branch": row.Branch, "Age": row.Age, "Under": row.Under}
	count := func(n int, one, many string) string {
		if n == 0 {
			return ""
		}
		return fmt.Sprintf("%d %s", n, uiview.Plural3(n, one, many))
	}
	out["Subagents"], out["Shells"], out["Queued"] = count(row.Subagents, "subagent", "subagents"), count(row.Shells, "shell", "shells"), count(row.Queued, "queued", "queued")
	if row.Held {
		out["Held"] = "held"
	}
	if row.RemoteEnvironment != "" {
		out["RemoteEnvironment"] = "on " + row.RemoteEnvironment
	}
	if row.RemoteLinkDown {
		out["RemoteLinkDown"] = "can't reach " + row.RemoteEnvironment
	}
	if row.NotReached != "" {
		since, ok := strings.CutPrefix(row.NotReached, "not reached ")
		if !ok {
			since = ": " + row.NotReached
		}
		out["NotReached"] = since
	}
	if row.UsageShare > 0 {
		out["UsageShare"] = fmt.Sprintf("%d%% of the week", row.UsageShare)
	}
	if row.Working {
		out["Working"] = "working"
	}
	return out
}

func (u *SettingsView) peekRow(gtx layout.Context, id string, row core.AgentRow) layout.Dimensions {
	words := PeekWords(row)
	status := core.Idle
	for _, st := range []core.Status{core.Idle, core.Working, core.Blocked, core.Done, core.Interrupted} {
		if st.String() == row.Status {
			status = st
		}
	}
	signs := []string{}
	for _, k := range []string{"Subagents", "Shells", "Queued", "Held", "RemoteEnvironment", "RemoteLinkDown", "UsageShare", "Working"} {
		w := words[k]
		if k == "RemoteLinkDown" && w != "" && words["NotReached"] != "" {
			if !strings.HasPrefix(words["NotReached"], ":") {
				w += " "
			}
			w += words["NotReached"]
		}
		if w != "" {
			signs = append(signs, w)
		}
	}
	return u.Area("peek-row:"+id, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: 3, Bottom: 3, Left: theme.Pad, Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			first := layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}
			parts := []layout.FlexChild{
				layout.Rigid(kit.LabelledBox("peek-row:"+id+":status:"+row.Status, u.DotWidget(status, false))),
				kit.Hspace(theme.Pad),
				layout.Flexed(1, u.Label(theme.FontUI, theme.TextSize, theme.Text, words["Title"]).Layout),
				layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, words["Space"]+" · "+words["Branch"]).Layout),
			}
			if len(signs) > 0 {
				parts = append(parts, kit.Hspace(8), layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, strings.Join(signs, " · ")).Layout))
			}
			if words["Age"] != "" {
				parts = append(parts, kit.Hspace(8), layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, uiview.AgentAgeInk(status), words["Age"]).Layout))
			}
			lines := []layout.FlexChild{layout.Rigid(func(gtx layout.Context) layout.Dimensions { return first.Layout(gtx, parts...) })}
			if words["Under"] != "" {
				lines = append(lines, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: theme.Pad + theme.Dot + theme.Pad}.Layout(gtx, u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, words["Under"]).Layout)
				}))
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, lines...)
		})
	})(gtx)
}

func (u *SettingsView) peekFiles(sp core.Space) string {
	if sp.NoGit {
		return "none: not a git repository"
	}
	if u.Changes() == nil {
		return "none"
	}
	var files []gitdiff.FileCount
	for _, wt := range sp.Worktrees {
		if ch, ok := u.Changes().Changes(wt.ID); ok {
			files = append(files, ch.Counts()...)
		}
	}
	if len(files) == 0 {
		return "none"
	}
	return gitdiff.CountWords(files)
}

func (u *SettingsView) whoSeesSection(p *SpacePage) {
	seen := u.State().WhoSees(p.Sp.ID)
	p.Heading("who-sees", "Who sees "+p.Sp.Name, "")
	if len(seen) == 0 {
		p.InGroup(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 9, Bottom: 9, Left: lookRowPadX, Right: lookRowPadX}.Layout(gtx,
				u.Area("who-sees:none", u.NoteColour("No other space's agents see "+p.Sp.Name+" unless you mention it.", theme.TextDim)))
		}, otherSpacesKey)
		return
	}
	for _, s := range seen {
		p.InGroup(func(gtx layout.Context) layout.Dimensions { return u.whoSeesRow(gtx, p, s) }, otherSpacesKey)
	}
}

func (u *SettingsView) whoSeesRow(gtx layout.Context, p *SpacePage, s core.SeenBy) layout.Dimensions {
	other, _ := u.State().Space(s.Space)
	revoke := u.Settings.Win.Sp.Click("btn:who-sees-revoke:" + string(s.Space))
	if revoke.Clicked(gtx) && !s.Always {
		u.Sink().Push(core.SetSpaceSandbox{SpaceID: other.ID, Sandbox: other.Sandbox.WithOther(p.Sp.Path, u.Home(), core.Reach{})})
	}
	row := LookRow{ID: "who-sees:" + string(s.Space), Label: other.Name, Caution: s.Reach.Read && !s.Always,
		Control: func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, u.Area("who-sees-what:"+string(s.Space), func(gtx layout.Context) layout.Dimensions {
					l := u.Label(theme.FontUI, theme.TextSize, theme.Text, seenWords(s, other, p.Sp.Name))
					l.MaxLines = 2
					return l.Layout(gtx)
				})),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if s.Always {
						return layout.Dimensions{}
					}
					return layout.Inset{Left: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return u.rowButton(gtx, revoke, "btn:who-sees-revoke:"+string(s.Space), "Revoke")
					})
				}),
			)
		},
		Line: whoSeesLine(other, s, p.Sp.Name),
	}
	return u.LookRowView(gtx, row)
}

func whoSeesLine(other core.Space, s core.SeenBy, name string) string {
	switch {
	case s.Always && other.Sandbox.Type == core.SandboxMac:
		return "Runs in the Mac sandbox: it can't hide a space, and reads none of its files"
	case s.Always:
		return "No sandbox of its own: its agents run as you"
	}
	return "Runs " + core.RunsWords(other.Sandbox) + " · set in " + other.Name + " › Sandbox"
}

func seenWords(s core.SeenBy, other core.Space, name string) string {
	if s.Always && other.Sandbox.Type != core.SandboxMac {
		return "sees everything"
	}
	parts := []string{"knows " + name + " exists"}
	if s.Reach.See {
		parts = append(parts, "sees what is in progress here (no code)")
	}
	if s.Reach.Read {
		parts = append(parts, "reads "+name+"'s files, never changing them")
	}
	return strings.Join(parts, " · ")
}
