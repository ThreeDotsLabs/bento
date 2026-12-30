package settingsview

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"runtime"
	"strings"

	"gioui.org/layout"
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

const newSpaceFoldersHome = "~/src/"

const (
	NewSpaceWidth     = 860
	NewSpaceCardWidth = NewSpaceWidth - 2*newSpaceSide
	newSpaceSide      = 20
	newSpaceBarRoom   = 10
)

func folderProblem(typed string, err error) string {
	switch {
	case errors.Is(err, worktree.ErrMissing):
		return core.FolderMissing(typed)
	case errors.Is(err, worktree.ErrNotFolder):
		return core.FolderIsFile(typed)
	case errors.Is(err, worktree.ErrHome):
		return core.HomeNoProject
	case errors.Is(err, errLookSilent):
		return core.FolderSilent(typed)
	case errors.Is(err, fs.ErrPermission):
		return folderRefused(runtime.GOOS, typed)
	}
	return err.Error()
}

func folderRefused(goos, typed string) string {
	if goos == "darwin" {
		return "macOS didn't let bento read " + typed + ". Allow bento under System Settings › Privacy & Security › Files and Folders, then try again."
	}
	return "bento can't read " + typed + ": you don't have permission to open it."
}

func (u *SettingsView) NewSpaceName(d SettingsDialog) string {
	if name := strings.TrimSpace(d.NameField().Text()); name != "" {
		return name
	}
	return u.suggestedName(d)
}

func (u *SettingsView) suggestedName(d SettingsDialog) string {
	name := u.folderSpaceName(d)
	if name == "" {
		return ""
	}
	return u.State().FreeSpaceName(name, "")
}

func (u *SettingsView) folderSpaceName(d SettingsDialog) string {
	if d.Draft() != nil && d.Draft().link != "" {
		return linkName(d.Draft().link)
	}
	if u.usedRoot(d) {
		return u.usedRootName(d)
	}
	if d.Repo().Root != "" {
		return filepath.Base(d.Repo().Root)
	}
	path := DraftFolder(d)
	if DraftReading(d) {
		return folderName(path)
	}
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
		if isGitLink(DraftFolder(d)) {
			return d.RepoErr(), redClone
		}
		return d.RepoErr(), redFolder
	case d.Draft() != nil && d.Draft().link != "":
	case DraftReading(d):
	case u.ReposKnown() && d.Repo().Root == "":
		return noFolderYet, redFolder
	}
	name := u.NewSpaceName(d)
	switch {
	case name == "":
		return noFolderYet, redFolder
	case u.spaceNamed(name):
		return fmt.Sprintf("A space named %s exists already", name), redFolder
	case d.Agent().edited() && !d.Agent().valid():
		return "The agent's working directory is not valid", redAccount
	}
	if d.Draft() != nil && d.Draft().more {
		if st := u.followNewSpaceAgent(d); st.why != "" {
			return st.why, redAccount
		}
	}
	return "", redNone
}

const noFolderYet = "No folder yet"

func (u *SettingsView) spaceNamed(name string) bool {
	sp, ok := u.State().SpaceByName(name)
	return ok && sp.ID != core.DraftSpaceID
}

func (u *SettingsView) OpenNewSpaceSheet() {
	if u.ShownDialog().IsDraft() {
		return
	}
	d := u.NewDialog(uiview.DialogNewSpace, "")
	u.prepareDraft(d)
	u.SetDialog(d)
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
	if d.Draft() == nil {
		return
	}
	u.takeLook(d)
	u.checkTypedPath(d)
	u.followRanThere(d)
}

func (u *SettingsView) checkTypedPath(d SettingsDialog) {
	path := DraftFolder(d)
	if path == d.CheckedPath() {
		return
	}
	d.SetCheckedPath(path)
	*d.Repo() = worktree.Repo{}
	d.SetRepoErr("")
	dr := d.Draft()
	dr.link, dr.dest, dr.makeFolder = "", "", false
	dr.look, dr.unread = nil, false
	u.ForgetSpaceRead(core.DraftSpaceID)
	if isGitLink(path) {
		dest, _, ok := u.cloneDest(path)
		if !ok {
			d.SetRepoErr("bento can't read an owner and a repository in this link")
			return
		}
		dr.link, dr.dest = path, dest
		if u.ReposKnown() {
			u.lookAt(d, dest, func(_ worktree.Repo, err error) {
				switch {
				case errors.Is(err, worktree.ErrMissing):
				case err == nil || errors.Is(err, worktree.ErrNotFolder):
					d.SetRepoErr(dest + " is there already: type that folder instead, or change where clones go in Settings › GitHub")
				default:
					d.SetRepoErr(folderProblem(dest, err))
				}
			})
		}
		u.followNoRepo(d)
		return
	}
	if !u.ReposKnown() {
		return
	}
	if path == "" || path == newSpaceFoldersHome {
		u.followNoRepo(d)
		return
	}
	if dr.guarded && path == dr.suggested {
		dr.unread = true
		return
	}
	typing := strings.HasSuffix(path, "/")
	folder := strings.TrimRight(path, "/")
	if folder == "" {
		return
	}
	u.lookAt(d, folder, func(repo worktree.Repo, err error) { u.folderLooked(d, folder, typing, repo, err) })
}

func (u *SettingsView) folderLooked(d SettingsDialog, folder string, typing bool, repo worktree.Repo, err error) {
	if errors.Is(err, worktree.ErrMissing) && !typing {
		*d.Repo() = worktree.Repo{Root: uiview.ExpandHomeUI(u.Home(), folder), Inside: repo.Inside}
		d.Draft().makeFolder = true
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
	if d.Repo().Root != "" {
		u.loadDraftAgent(d, d.Repo().Root)
	}
}

func (u *SettingsView) followNoRepo(d SettingsDialog) {
	u.loadDraftAgent(d, "")
	u.followDraftFiles(d, sandbox.RepoFile{}, nil)
}

func (u *SettingsView) loadDraftAgent(d SettingsDialog, root string) {
	f := d.Agent()
	if root == f.root {
		return
	}
	typed, before, shared, account := f.Values(), f.Cfg.Agent, f.Shared.Value, f.accountPick
	f.load(u, root)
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

func (u *SettingsView) NewSpaceSheet(gtx layout.Context, d SettingsDialog, card FolderCard) layout.Dimensions {
	u.checkPath(d)
	p := u.NewSpacePage(d, u.draftSpace(d))
	u.newSpaceItems(gtx, p, card)
	l := d.SandboxList()
	l.Axis = layout.Vertical
	gtx.Constraints.Max.Y = max(gtx.Constraints.Max.Y-gtx.Dp(24), gtx.Dp(160))
	gtx.Constraints.Min.Y = 0
	return u.Area("new-space:body", func(gtx layout.Context) layout.Dimensions {
		room := gtx.Dp(newSpaceBarRoom)
		gtx.Constraints.Max.X += room
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		dims := u.OverlayList(gtx, l, 1, func(gtx layout.Context, _ int) layout.Dimensions {
			gtx.Constraints.Max.X -= room
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return u.newSpaceItemsList(gtx, p)
		})
		dims.Size.X -= room
		return dims
	})(gtx)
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

type FolderCard struct {
	Chosen func(uiview.ChooseEnd)
	Line   func() DraftLine
	Rows   layout.Widget
}

func DraftLineIsTheFields(d SettingsDialog) bool { return d.Draft() != nil && d.Draft().choosing == "" }

func (u *SettingsView) NewSpaceFolderCard(gtx layout.Context, d SettingsDialog, card FolderCard) layout.Dimensions {
	u.checkPath(d)
	p := u.NewSpacePage(d, u.draftSpace(d))
	u.folderCard(p, card)
	return u.newSpaceItemsList(gtx, p)
}

func (u *SettingsView) folderCard(p *SpacePage, card FolderCard) {
	d := p.D
	field := u.PathRowField("field:path", d.PathField(), "~/src/my-project", uiview.PathOpts{
		Kind: filepick.Folder, Title: "The folder of the new space", Button: "Choose Folder",
		Counted: func(end uiview.ChooseEnd) {
			u.countNewSpaceChoose(end)
			card.Chosen(end)
		},
		Waiting: func(words string) { d.Draft().choosing = words },
		Under:   d.Draft().lineH,
	})
	p.Row(uiview.SetRow{Id: "new-space-folder", Label: "Folder", NoTag: true, Control: fieldAtLeast(340, 520, field),
		LineW: func(gtx layout.Context) layout.Dimensions {
			line := card.Line()
			if words := d.Draft().choosing; words != "" {
				line = DraftLine{ID: "path-picking:field:path", Words: words, Ink: theme.TextDim}
			}
			return u.draftLineSlot(gtx, d, line)
		}})
	if card.Rows != nil {
		p.InGroup(card.Rows)
	}
}

func (u *SettingsView) newSpaceItems(gtx layout.Context, p *SpacePage, card FolderCard) {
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
		p.Add(0, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Bottom: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return u.likeNote(gtx, d) })
		})
	}
	nameHint := kit.CmpOr(u.suggestedName(d), "my-project")
	u.folderCard(p, card)
	if !dr.more {
		return
	}
	if f := d.Agent(); f.cfgErr != nil {
		p.Add(4, func(gtx layout.Context) layout.Dimensions {
			return u.spaceFileError(gtx, spacefile.ProblemOf(f.cfgErr), f.root, &f.openErr)
		})
	}
	p.Row(uiview.SetRow{Id: "new-space-name", Label: "Name", NoTag: true, Control: fieldAs(240, func(gtx layout.Context) layout.Dimensions {
		return u.lookEditor(gtx, "field:name", d.NameField(), nameHint, kit.FieldWords)
	})})

	p.Heading("new-space-cards", "How agents run here", "")
	p.Add(0, func(gtx layout.Context) layout.Dimensions {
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
	case agentSt.why == newSpaceAgentLooking:
		control, account = u.noAgentAccount(d.Agent(), "")
	case agentSt.command == "":
		control, account = u.noAgentAccount(d.Agent(), "The agent's accounts, once you pick it above.")
	case agentSt.install != "":
		control, account = u.noAgentAccount(d.Agent(), "The agent's accounts, once it is installed.")
	}
	if said := account; said != nil {
		account = func(gtx layout.Context) layout.Dimensions {
			return dr.accountRoom.layout(gtx, agentSt.why == newSpaceAgentLooking, 28, said)
		}
	}
	p.Row(uiview.SetRow{Key: "account", Keys: []string{"accounts.*"}, Label: "Account", Control: control, LineW: account})
}

func (u *SettingsView) newSpaceMessage(d SettingsDialog) string {
	dr := d.Draft()
	folder := strings.TrimSpace(d.PathField().Text())
	if folder == newSpaceFoldersHome {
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
