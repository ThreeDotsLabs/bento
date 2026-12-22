package settingsview

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"gioui.org/layout"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/filepick"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
	"github.com/ThreeDotsLabs/bento/internal/spacesettings"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
	"github.com/ThreeDotsLabs/bento/internal/worktree"
)

const newSpacePrefill = "~/src/"

const NewSpaceWidth = 860

func folderProblem(typed string, err error) string {
	switch {
	case errors.Is(err, worktree.ErrMissing):
		return core.FolderMissing(typed)
	case errors.Is(err, worktree.ErrNotFolder):
		return core.FolderIsFile(typed)
	}
	return err.Error()
}

func (u *SettingsView) NewSpaceName(d SettingsDialog) string {
	if name := strings.TrimSpace(d.NameField().Text()); name != "" {
		return name
	}
	if d.Draft() != nil && d.Draft().link != "" {
		return linkName(d.Draft().link)
	}
	if u.usedRoot(d) {
		return u.usedRootName(d)
	}
	if d.Repo().Root != "" {
		return filepath.Base(d.Repo().Root)
	}
	path := strings.TrimSpace(d.PathField().Text())
	if u.ReposKnown() || path == "" || strings.HasSuffix(path, "/") {
		return ""
	}
	return filepath.Base(path)
}

func (u *SettingsView) NewSpaceWhy(d SettingsDialog) string {
	why, _ := u.newSpaceProblem(d)
	return why
}

func (u *SettingsView) newSpaceProblem(d SettingsDialog) (string, newSpaceRed) {
	u.checkPath(d)
	switch {
	case d.RepoErr() != "":
		if isGitLink(strings.TrimSpace(d.PathField().Text())) {
			return d.RepoErr(), redClone
		}
		return d.RepoErr(), redFolder
	case d.Draft() != nil && d.Draft().link != "":
	case u.ReposKnown() && d.Repo().Root == "":
		return typeAFolder, redFolder
	}
	name := u.NewSpaceName(d)
	switch {
	case name == "":
		return typeAFolder, redFolder
	case u.spaceNamed(name):
		return fmt.Sprintf("A space named %s exists already", name), redFolder
	case d.Agent().edited() && !d.Agent().valid():
		return "The agent's working directory is not valid", redAccount
	}
	if d.Draft() != nil {
		if st := u.followNewSpaceAgent(d); st.why != "" {
			return st.why, redAccount
		}
	}
	return "", redNone
}

const typeAFolder = "Type a folder or paste a git link"

func (u *SettingsView) spaceNamed(name string) bool {
	sp, ok := u.State().SpaceByName(name)
	return ok && sp.ID != core.DraftSpaceID
}

func (u *SettingsView) OpenNewSpaceSheet() {
	if u.ShownDialog().IsDraft() {
		return
	}
	d := u.NewDialog(uiview.DialogNewSpace, "")
	d.SetDraft(&NewSpaceDraft{})
	u.SetDialog(d)
	for _, ed := range []*widget.Editor{d.NameField(), d.PathField()} {
		ed.SingleLine, ed.Submit = true, true
	}
	d.PathField().SetText(newSpacePrefill)
	d.PathField().SetCaret(d.PathField().Len(), d.PathField().Len())
	d.Agent().load(u, "")
	d.Agent().SpaceID = core.DraftSpaceID
	if u.Sandbox() != nil {
		u.Sandbox().RefreshSandboxDetection()
	}
	u.setDraftBase(d, u.usualSandbox(), false, "")
	u.ForgetSpaceRead(core.DraftSpaceID)
}

func (u *SettingsView) OpenNewSpace() {
	if u.ShownDialog().IsDraft() {
		return
	}
	if u.ShownDialog().Kind() != uiview.DialogNone {
		u.CloseDialog()
	}
	u.CountUse(func(c *reportpb.Usage) { c.NewSpace.OpenedFrom.AppMenu++ })
	u.OpenNewSpaceSheet()
}

func (u *SettingsView) usualSandbox() core.Sandbox {
	return sandbox.NewSpaceSandbox(u.State().Sandboxing, u.SandboxRuns)
}

func (u *SettingsView) setDraftBase(d SettingsDialog, base core.Sandbox, team bool, by string) {
	f, dr := d.Sandbox(), d.Draft()
	pick, grants, links, take := f.Sb, f.grants, f.skillLinks, f.takeLinks
	repo, repoErr := f.repo, f.repoErr
	f.load(base, core.DraftSpaceID)
	f.repo, f.repoErr, f.forProject = repo, repoErr, false
	if dr.picked {
		f.Sb, f.grants, f.skillLinks, f.takeLinks = pick, grants, links, take
	}
	dr.base, dr.team, dr.teamBy = base, team, by
}

func (u *SettingsView) checkPath(d SettingsDialog) {
	path := strings.TrimSpace(d.PathField().Text())
	if path == d.CheckedPath() || d.Draft() == nil {
		return
	}
	d.SetCheckedPath(path)
	*d.Repo() = worktree.Repo{}
	d.SetRepoErr("")
	dr := d.Draft()
	dr.link, dr.dest, dr.makeFolder = "", "", false
	u.ForgetSpaceRead(core.DraftSpaceID)
	if isGitLink(path) {
		dest, _, ok := u.cloneDest(path)
		if !ok {
			d.SetRepoErr("bento can't read an owner and a repository in this link")
			return
		}
		dr.link, dr.dest = path, dest
		if u.ReposKnown() {
			if _, err := u.InspectRepoAt(uiview.ExpandHomeUI(u.Home(), dest)); !errors.Is(err, worktree.ErrMissing) {
				d.SetRepoErr(dest + " is there already: type that folder instead, or change where clones go in Settings › GitHub")
			}
		}
		u.followDraftFiles(d, sandbox.RepoFile{}, nil)
		return
	}
	if !u.ReposKnown() {
		return
	}
	if path == "" || path == newSpacePrefill {
		return
	}
	typing := strings.HasSuffix(path, "/")
	folder := strings.TrimRight(path, "/")
	if folder == "" {
		return
	}
	repo, err := u.InspectRepoAt(uiview.ExpandHomeUI(u.Home(), folder))
	if errors.Is(err, worktree.ErrMissing) && !typing {
		*d.Repo() = worktree.Repo{Root: uiview.ExpandHomeUI(u.Home(), folder), Inside: repo.Inside}
		dr.makeFolder = true
		u.followRepo(d)
		u.followDraftFiles(d, sandbox.RepoFile{}, nil)
		return
	}
	if err != nil {
		if !typing {
			d.SetRepoErr(folderProblem(folder, err))
		}
		return
	}
	*d.Repo() = repo
	u.followRepo(d)
	u.applyUseRoot(d)
	file, ferr := u.RepoFile(d.Repo().Root)
	u.followDraftFiles(d, file, ferr)
}

func (u *SettingsView) followDraftFiles(d SettingsDialog, file sandbox.RepoFile, err error) {
	f, dr := d.Sandbox(), d.Draft()
	f.loadSource(file, err)
	dr.teamFile = err == nil && file.Shared
	zero := sandbox.Key(core.Sandbox{})
	base, team, by := u.usualSandbox(), false, ""
	if err == nil && file.HasSandbox {
		base = file.Sandbox
		team = file.Shared && sandbox.Key(file.Project) != zero
		by = file.By
	}
	if dr.like != nil {
		base, team, by = dr.like.sandbox, false, ""
	}
	u.setDraftBase(d, base, team, by)
}

func (u *SettingsView) followRepo(d SettingsDialog) {
	f := d.Agent()
	if d.Repo().Root == "" || d.Repo().Root == f.root {
		return
	}
	typed, before, shared, account := f.Values(), f.Cfg.Agent, f.Shared.Value, f.accountPick
	f.load(u, d.Repo().Root)
	f.SpaceID, f.accountPick, f.accountWas = core.DraftSpaceID, account, ""
	if typed.Command != before.Command {
		f.Cmd.SetText(typed.Command)
	}
	if typed.Dir != before.Dir {
		f.Dir.SetText(typed.Dir)
	}
	if typed != before {
		f.Shared.Value = shared
	}
}

func (u *SettingsView) pickDraftCard(d SettingsDialog, t core.SandboxType) {
	next, _ := sandbox.SwitchPreset(d.Sandbox().Sb, t)
	if t == d.Draft().base.Type {
		next = d.Draft().base
	}
	d.Sandbox().Sb = next
	d.Draft().picked = true
}

func (u *SettingsView) NewSpaceSheet(gtx layout.Context, d SettingsDialog) layout.Dimensions {
	u.checkPath(d)
	p := u.NewSpacePage(d, u.draftSpace(d))
	u.newSpaceItems(gtx, p)
	l := d.SandboxList()
	l.Axis = layout.Vertical
	gtx.Constraints.Max.Y = max(gtx.Constraints.Max.Y-gtx.Dp(24), gtx.Dp(160))
	gtx.Constraints.Min.Y = 0
	return u.MaterialList(gtx, l, 1, func(gtx layout.Context, _ int) layout.Dimensions {
		return layout.Inset{Right: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return u.newSpaceItemsList(gtx, p)
		})
	})
}

func (u *SettingsView) newSpaceItemsList(gtx layout.Context, p *SpacePage) layout.Dimensions {
	wells := make([]int, len(p.Items))
	for i, it := range p.Items {
		wells[i] = it.Well
	}
	children := make([]layout.FlexChild, 0, len(p.Items))
	for i, it := range p.Items {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.Inset{Top: it.Top}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return InWell(gtx, wellOf(wells, i), it.W)
			})
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (u *SettingsView) newSpaceItems(gtx layout.Context, p *SpacePage) {
	d, dr := p.D, p.D.Draft()
	name := kit.CmpOr(p.Sp.Name, "the new space")
	p.Add(0, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Bottom: 14}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return u.setUpBand(gtx, &u.Settings.setUpNewSpace, newSpaceBand, func() string { return u.newSpaceMessage(d) })
		})
	})
	if dr.likeFileAsk {
		p.Add(0, func(gtx layout.Context) layout.Dimensions { return u.likeFileRow(gtx, d) })
	}
	if dr.like != nil {
		p.Add(0, func(gtx layout.Context) layout.Dimensions { return u.likeNote(gtx, d) })
	}
	nameHint := "my-project"
	if d.Repo().Root != "" {
		nameHint = filepath.Base(d.Repo().Root)
	}
	if dr.link != "" {
		nameHint = linkName(dr.link)
	}
	if u.usedRoot(d) {
		nameHint = u.usedRootName(d)
	}
	p.Row(uiview.SetRow{Id: "new-space-folder", Label: "Folder", NoTag: true,
		Control: fieldAs(520, u.PathRowField("field:path", d.PathField(), "~/src/my-project, or a git link", uiview.PathOpts{Kind: filepick.Folder, Title: "The folder of the new space", Button: "Choose Folder", Counted: u.countNewSpaceChoose})),
		LineW:   u.newSpaceStatus(d)})
	if f := d.Agent(); f.cfgErr != nil {
		p.Add(4, func(gtx layout.Context) layout.Dimensions {
			return u.spaceFileError(gtx, spacefile.ProblemOf(f.cfgErr), f.root, &f.openErr)
		})
	}
	p.Row(uiview.SetRow{Id: "new-space-name", Label: "Name", NoTag: true, Control: fieldAs(240, u.RowField("field:name", d.NameField(), nameHint, false))})

	p.Heading("new-space-cards", "How agents run here", "")
	p.Add(8, func(gtx layout.Context) layout.Dimensions {
		return u.PresetCardsRow(gtx, d.Sandbox(), func(t core.SandboxType) { u.pickDraftCard(d, t) }, u.draftTag(d, name))
	}, "sandbox.runs-in")

	u.newSpaceRepoGroup(gtx, p)

	switch {
	case dr.link != "":
		p.Heading("repo-check", RepoCheckTitle(true, d.Sandbox().Sb.Type, name), "read once it is cloned")
		p.Text("new-space:check-after-clone", "Create clones it first; then Sandbox › "+RepoCheckTitle(true, d.Sandbox().Sb.Type, name)+" lists what its compose file, .env addresses, lockfiles and tools need there.")
	case dr.makeFolder:
	case d.Repo().Root != "" || !u.ReposKnown() && p.Sp.Path != "":
		u.RepoCheckSection(gtx, p)
	}

	if line := u.newSpaceSeenBy(name); line != "" {
		p.Heading("new-space-seen-by", "Seen by your other spaces", "as Every other space is ticked on their pages")
		p.Text("new-space:seen-by", line)
	}

	p.Add(14, func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{} })
	agentSt := u.followNewSpaceAgent(d)
	agentCtl, agentLine := u.draftAgentRow(d, agentSt)
	p.Row(uiview.SetRow{Key: "agent.command", Label: "Agent", NoTag: true, Control: agentCtl, LineW: agentLine})
	control, account := u.agentAccountControl(d.Agent(), false)
	switch {
	case agentSt.command == "":
		control, account = u.noAgentAccount("The agent's accounts, once you pick it above.")
	case agentSt.install != "":
		control, account = u.noAgentAccount("The agent's accounts, once it is installed.")
	}
	p.Row(uiview.SetRow{Key: "account", Keys: []string{"accounts.*"}, Label: "Account", Control: control, LineW: account})
}

func (u *SettingsView) newSpaceMessage(d SettingsDialog) string {
	dr := d.Draft()
	folder := strings.TrimSpace(d.PathField().Text())
	if folder == newSpacePrefill {
		folder = ""
	}
	name := strings.TrimSpace(d.NameField().Text())
	runs := ""
	if dr != nil && dr.picked {
		runs = uiview.PresetName(d.Sandbox().Sb.Type)
	}
	link, dest := "", ""
	if dr != nil {
		link, dest = dr.link, dr.dest
	}
	return core.NewSpaceMessage(folder, link, dest, name, runs)
}

func (u *SettingsView) newSpaceSeenBy(name string) string { return u.State().NewSpaceSeenBy(name) }

func (u *SettingsView) newSpaceStatus(d SettingsDialog) layout.Widget {
	status, colour, id := "Or paste a git link: it's cloned on Create.", theme.TextDim, "repo:unchecked"
	switch {
	case d.RepoErr() != "":
		status, colour, id = d.RepoErr(), theme.Danger, "repo:invalid"
	case u.insideRoot(d) != "":
		return u.insideStatus(d)
	case d.Draft().makeFolder:
		status, id = core.FolderToCreate(strings.TrimRight(strings.TrimSpace(d.PathField().Text()), "/")), "repo:create"
	case d.Draft().link != "":
		status, id = "A git link: cloned into "+d.Draft().dest+" on Create, not before · Settings › GitHub says where clones go", "repo:link"
	case !u.ReposKnown():
	case d.Repo().Git && u.usedRoot(d):
		return u.usedRootStatus(d, "Git repository · branch "+d.Repo().Branch)
	case d.Repo().Git:
		status, id = "Git repository · branch "+d.Repo().Branch, "repo:ok"
	case d.Repo().Root != "":
		status, id = core.FolderLine, "repo:folder"
	}
	return u.Area(id, u.NoteColour(status, colour))
}

func (u *SettingsView) draftTag(d SettingsDialog, name string) PresetTag {
	dr, sb := d.Draft(), d.Sandbox().Sb
	mine := !sameSandbox(sb, dr.base)
	switch {
	case dr.like != nil && !mine:
		return PresetTag{Words: "like " + dr.like.from, Changes: true}
	case dr.team && !mine:
		words := name + "'s team settings"
		if dr.teamBy != "" {
			words += ", by " + dr.teamBy
		}
		return PresetTag{Words: words, Ink: uiview.SourceInk(spacesettings.Team), Changes: true}
	case dr.team:
		return PresetTag{Words: "only for you, in " + spacefile.LocalName, Ink: uiview.SourceInk(spacesettings.You), Changes: true}
	case !mine:
		return PresetTag{Words: "default", Changes: true}
	}
	return PresetTag{Changes: true}
}
