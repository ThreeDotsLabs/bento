package ui

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
	"github.com/ThreeDotsLabs/bento/internal/spacesettings"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/worktree"
)

const newSpacePrefill = "~/src/"

const newSpaceWidth = 860

func folderProblem(typed string, err error) string {
	switch {
	case errors.Is(err, worktree.ErrMissing):
		return core.FolderMissing(typed)
	case errors.Is(err, worktree.ErrNotFolder):
		return core.FolderIsFile(typed)
	}
	return err.Error()
}

func (u *UI) newSpaceName(d *dialogState) string {
	if name := strings.TrimSpace(d.name.Text()); name != "" {
		return name
	}
	if d.draft != nil && d.draft.link != "" {
		return linkName(d.draft.link)
	}
	if d.repo.Root != "" {
		return filepath.Base(d.repo.Root)
	}
	path := strings.TrimSpace(d.path.Text())
	if u.repos != nil || path == "" || strings.HasSuffix(path, "/") {
		return ""
	}
	return filepath.Base(path)
}

func (u *UI) newSpaceWhy(d *dialogState) string {
	u.checkPath(d)
	switch {
	case d.repoErr != "":
		return d.repoErr
	case d.draft != nil && d.draft.link != "":
	case u.repos != nil && d.repo.Root == "":
		return typeAFolder
	}
	name := u.newSpaceName(d)
	switch {
	case name == "":
		return typeAFolder
	case u.spaceNamed(name):
		return fmt.Sprintf("A space named %s exists already", name)
	case !d.sandbox.ready():
		return "Choose the sandbox's network first"
	case d.agent.edited() && !d.agent.valid():
		return "The agent's working directory is not valid"
	}
	return ""
}

const typeAFolder = "Type a folder or paste a git link"

func (u *UI) spaceNamed(name string) bool {
	sp, ok := u.state.SpaceByName(name)
	return ok && sp.ID != core.DraftSpaceID
}

func (u *UI) openNewSpace() {
	if u.dialog.isDraft() {
		return
	}
	d := &dialogState{kind: dialogNewSpace, draft: &newSpaceDraft{}}
	u.dialog = d
	for _, ed := range []*widget.Editor{&d.name, &d.path} {
		ed.SingleLine, ed.Submit = true, true
	}
	d.path.SetText(newSpacePrefill)
	d.path.SetCaret(d.path.Len(), d.path.Len())
	d.agent.load(u, "")
	d.agent.spaceID = core.DraftSpaceID
	if u.sandbox != nil {
		u.sandbox.RefreshSandboxDetection()
	}
	u.setDraftBase(d, u.usualSandbox(), false, "")
	u.forgetSpaceRead(core.DraftSpaceID)
}

func (u *UI) OpenNewSpace() {
	if u.dialog.isDraft() {
		return
	}
	if u.dialog.kind != dialogNone {
		u.closeDialog()
	}
	u.openNewSpace()
}

func (u *UI) usualSandbox() core.Sandbox {
	return sandbox.NewSpaceSandbox(u.state.Sandboxing, u.sandboxRuns)
}

func (u *UI) setDraftBase(d *dialogState, base core.Sandbox, team bool, by string) {
	f, dr := &d.sandbox, d.draft
	pick, grants := f.sb, f.grants
	repo, repoErr := f.repo, f.repoErr
	f.load(base, core.DraftSpaceID)
	f.repo, f.repoErr, f.forProject = repo, repoErr, false
	if dr.picked {
		f.sb, f.grants = pick, grants
	}
	dr.base, dr.team, dr.teamBy = base, team, by
}

func (u *UI) checkPath(d *dialogState) {
	path := strings.TrimSpace(d.path.Text())
	if path == d.checkedPath || d.draft == nil {
		return
	}
	d.checkedPath = path
	d.repo, d.repoErr = worktree.Repo{}, ""
	dr := d.draft
	dr.link, dr.dest = "", ""
	u.forgetSpaceRead(core.DraftSpaceID)
	if isGitLink(path) {
		dest, _, ok := u.cloneDest(path)
		if !ok {
			d.repoErr = "bento can't read an owner and a repository in this link"
			return
		}
		dr.link, dr.dest = path, dest
		if u.repos != nil {
			if _, err := u.repos.Inspect(expandHomeUI(u.home(), dest)); !errors.Is(err, worktree.ErrMissing) {
				d.repoErr = dest + " is there already: type that folder instead, or change where clones go in Settings › GitHub"
			}
		}
		u.followDraftFiles(d, sandbox.RepoFile{}, nil)
		return
	}
	if u.repos == nil {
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
	repo, err := u.repos.Inspect(expandHomeUI(u.home(), folder))
	if err != nil {
		if !typing {
			d.repoErr = folderProblem(folder, err)
		}
		return
	}
	d.repo = repo
	u.followRepo(d)
	file, ferr := u.repoFile(d.repo.Root)
	u.followDraftFiles(d, file, ferr)
}

func (u *UI) followDraftFiles(d *dialogState, file sandbox.RepoFile, err error) {
	f, dr := &d.sandbox, d.draft
	f.loadSource(file, err)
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

func (u *UI) followRepo(d *dialogState) {
	f := &d.agent
	if d.repo.Root == "" || d.repo.Root == f.root {
		return
	}
	typed, before, shared, account := f.values(), f.cfg.Agent, f.shared.Value, f.accountPick
	f.load(u, d.repo.Root)
	f.spaceID, f.accountPick, f.accountWas = core.DraftSpaceID, account, ""
	if typed.Command != before.Command {
		f.cmd.SetText(typed.Command)
	}
	if typed.Dir != before.Dir {
		f.dir.setText(typed.Dir)
	}
	if typed != before {
		f.shared.Value = shared
	}
}

func (u *UI) pickDraftCard(d *dialogState, t core.SandboxType) {
	next, _ := sandbox.SwitchPreset(d.sandbox.sb, t)
	if t == d.draft.base.Type {
		next = d.draft.base
	}
	d.sandbox.sb = next
	d.draft.picked = true
}

func (u *UI) newSpaceSheet(gtx layout.Context, d *dialogState) layout.Dimensions {
	u.checkPath(d)
	p := u.newSpacePage(d, u.draftSpace(d))
	u.newSpaceItems(gtx, p)
	l := &d.sandboxList
	l.Axis = layout.Vertical
	gtx.Constraints.Max.Y = max(gtx.Constraints.Max.Y-gtx.Dp(24), gtx.Dp(160))
	gtx.Constraints.Min.Y = 0
	return u.materialList(gtx, l, 1, func(gtx layout.Context, _ int) layout.Dimensions {
		return layout.Inset{Right: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return u.newSpaceItemsList(gtx, p)
		})
	})
}

func (u *UI) newSpaceItemsList(gtx layout.Context, p *spacePage) layout.Dimensions {
	{
		children := make([]layout.FlexChild, 0, len(p.items))
		for _, it := range p.items {
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: it.top}.Layout(gtx, it.w)
			}))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	}
}

func (u *UI) newSpaceItems(gtx layout.Context, p *spacePage) {
	d, dr := p.d, p.d.draft
	name := cmpOr(p.sp.Name, "the new space")
	if dr.likeFileAsk {
		p.add(0, func(gtx layout.Context) layout.Dimensions { return u.likeFileRow(gtx, d) })
	}
	if dr.like != nil {
		p.add(0, func(gtx layout.Context) layout.Dimensions { return u.likeNote(gtx, d) })
	}
	nameHint := "my-project"
	if d.repo.Root != "" {
		nameHint = filepath.Base(d.repo.Root)
	}
	if dr.link != "" {
		nameHint = linkName(dr.link)
	}
	p.row(setRow{id: "new-space-folder", label: "Folder", noTag: true,
		control: u.field("field:path", "", &d.path, "~/src/my-project, or a git link", false),
		more:    u.newSpaceStatus(d)})
	if f := &d.agent; f.cfgErr != nil {
		p.add(4, func(gtx layout.Context) layout.Dimensions {
			return u.spaceFileError(gtx, spacefile.ProblemOf(f.cfgErr), f.root, &f.openErr)
		})
	}
	p.row(setRow{id: "new-space-name", label: "Name", noTag: true, control: u.field("field:name", "", &d.name, nameHint, false)})

	title, sub := "How agents run here", "each card says what it blocks"
	if dr.team {
		title, sub = "What agents here get", name+"'s team settings"
		if dr.teamBy != "" {
			sub += ", by " + dr.teamBy
		}
	}
	p.heading("new-space-cards", title, sub)
	p.add(10, func(gtx layout.Context) layout.Dimensions {
		return u.presetCardsRow(gtx, &d.sandbox, func(t core.SandboxType) { u.pickDraftCard(d, t) })
	}, "sandbox.runs-in")
	line, ink := u.draftCardsLine(d, name)
	p.add(8, u.area("new-space:cards-line", u.noteColour(line, ink)))

	switch {
	case dr.link != "":
		p.heading("repo-check", "For "+name+", from its files", "read once it is cloned")
		p.text("new-space:check-after-clone", "Create clones it first; then Sandbox › For "+name+" says what "+presetName(d.sandbox.sb.Type)+" does with its compose file, .env addresses, lockfiles and tools.")
	case d.repo.Root != "" || u.repos == nil && p.sp.Path != "":
		u.repoCheckSection(gtx, p)
	}

	p.add(14, func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{} })
	p.row(setRow{key: "account", keys: []string{"accounts.*"}, label: "Account", control: u.spaceAccountWidget(&d.agent, false)})
}

func (u *UI) newSpaceStatus(d *dialogState) layout.Widget {
	status, colour, id := "Or paste a git link: it's cloned on Create.", theme.TextDim, "repo:unchecked"
	switch {
	case d.repoErr != "":
		status, colour, id = d.repoErr, theme.Danger, "repo:invalid"
	case d.draft.link != "":
		status, id = "A git link: cloned into "+d.draft.dest+" on Create, not before · Settings › GitHub says where clones go", "repo:link"
	case u.repos == nil:
	case d.repo.Git:
		status, id = "Git repository · branch "+d.repo.Branch, "repo:ok"
	case d.repo.Root != "":
		status, id = core.FolderLine, "repo:folder"
	}
	return u.area(id, u.noteColour(status, colour))
}

func (u *UI) draftCardsLine(d *dialogState, name string) (string, colour) {
	dr, sb := d.draft, d.sandbox.sb
	changes := func(sb core.Sandbox) string {
		cs := sandbox.PresetChanges(sb)
		if len(cs) == 0 {
			return presetName(sb.Type)
		}
		var labels []string
		for _, c := range cs {
			labels = append(labels, c.Label)
		}
		return presetName(sb.Type) + " · " + plural(len(cs), "change", "changes") + ": " + strings.Join(labels, ", ")
	}
	mine := sameSandbox(sb, dr.base) == false
	switch {
	case dr.like != nil && !mine:
		return "Like " + dr.like.from + ": " + changes(sb), theme.Accent
	case dr.team && !mine:
		by := ""
		if dr.teamBy != "" {
			by = ", by " + dr.teamBy
		}
		return name + "'s team settings: " + changes(sb) + by + " · another card changes it only for you", sourceInk(spacesettings.Team)
	case dr.team:
		return "Yours: " + changes(sb) + " · written to " + spacefile.LocalName + " at Create; the team's " + presetName(dr.base.Type) + " stays in " + spacefile.SharedName, sourceInk(spacesettings.You)
	case !mine && !sb.On():
		return "On your Mac: no sandbox, as Settings › Sandboxing has it for new spaces", theme.TextDim
	case !mine:
		return changes(sb) + ": your usual for new spaces, from Settings › Sandboxing", theme.TextDim
	}
	return "Yours: " + changes(sb) + " · written to " + spacefile.LocalName + " at Create", sourceInk(spacesettings.You)
}
