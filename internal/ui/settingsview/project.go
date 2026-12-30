package settingsview

import (
	"errors"
	"strings"
	"time"

	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/spaceconfig"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
	"github.com/ThreeDotsLabs/bento/internal/worktree"
)

func (u *SettingsView) NewProjectDraft() SettingsDialog {
	d := u.NewDialog(uiview.DialogNewSpace, "")
	u.prepareDraft(d)
	return d
}

func (u *SettingsView) prepareDraft(d SettingsDialog) {
	d.SetDraft(&NewSpaceDraft{})
	for _, ed := range []*widget.Editor{d.NameField(), d.PathField()} {
		ed.SingleLine, ed.Submit = true, true
	}
	d.Agent().load(u, "")
	d.Agent().SpaceID = core.DraftSpaceID
	if u.Sandbox() != nil {
		u.Sandbox().RefreshSandboxDetection()
	}
	u.setDraftBase(d, u.usualSandbox(), false, "")
	u.ForgetSpaceRead(core.DraftSpaceID)
}

func DraftMore(d SettingsDialog) bool { return d.Draft() != nil && d.Draft().more }

func DraftChanged(d SettingsDialog) bool {
	dr := d.Draft()
	return strings.TrimSpace(d.NameField().Text()) != "" || dr.picked || dr.agentIsPicked() || dr.like != nil || dr.repo.trusted ||
		d.Agent().AccountChanged() || len(dr.held) > 0
}

func DraftAimed(d SettingsDialog) bool {
	dr := d.Draft()
	return dr.moreBtn.Hovered() || dr.allPages.Hovered() || dr.likeBtn.Hovered()
}

func (u *SettingsView) SetDraftFolder(d SettingsDialog, path string) {
	setFieldText(d.PathField(), path)
	u.ReadDraft(d)
	u.checkPath(d)
}

func (u *SettingsView) SuggestDraftFolder(d SettingsDialog, path string, guarded bool) {
	d.Draft().suggested, d.Draft().guarded = path, guarded
	u.checkPath(d)
}

func DraftSuggested(d SettingsDialog) string { return d.Draft().suggested }

type draftLook struct {
	since  time.Time
	looked chan func()
	then   func(worktree.Repo, error)
}

const lookSlow = 300 * time.Millisecond

const lookFor = 10 * time.Second

var errLookSilent = errors.New("the folder doesn't answer")

func (u *SettingsView) lookAt(d SettingsDialog, path string, then func(worktree.Repo, error)) {
	at := uiview.ExpandHomeUI(u.Home(), path)
	looked := make(chan func(), 1)
	d.Draft().look = &draftLook{since: u.Now(), looked: looked, then: then}
	u.ReadBehind(func() {
		repo, err := u.InspectRepoAt(at)
		looked <- func() { then(repo, err) }
	})
	u.takeLook(d)
}

func (u *SettingsView) takeLook(d SettingsDialog) {
	look := d.Draft().look
	if look == nil {
		return
	}
	select {
	case then := <-look.looked:
		d.Draft().look = nil
		then()
	default:
		switch waited := u.Now().Sub(look.since); {
		case waited >= lookFor:
			d.Draft().look = nil
			look.then(worktree.Repo{}, errLookSilent)
		case waited >= lookSlow:
			u.WakeAt(look.since.Add(lookFor))
		default:
			u.WakeAt(look.since.Add(lookSlow))
		}
	}
}

func (u *SettingsView) ReadDraft(d SettingsDialog) {
	d.Draft().guarded = false
	if d.Draft().unread {
		d.Draft().unread = false
		d.SetCheckedPath("")
		u.checkPath(d)
	}
}

func DraftReading(d SettingsDialog) bool {
	return d.Draft() != nil && (d.Draft().look != nil || d.Draft().unread)
}

func (u *SettingsView) lookIsSlow(d SettingsDialog) bool {
	look := d.Draft().look
	return look != nil && u.Now().Sub(look.since) >= lookSlow
}

func draftReadingLine(d SettingsDialog) string {
	return "Reading " + DraftFolder(d) + "…"
}

func (u *SettingsView) followRanThere(d SettingsDialog) {
	dr, f := d.Draft(), d.Agent()
	if dr.agentIsPicked() {
		return
	}
	word := ""
	if !dr.teamFile && dr.link == "" && f.Cfg.CommandFrom != spaceconfig.LayerLocal {
		if pick := u.State().ProjectAgent(u.State().RanThere(u.draftRoot(d))); pick.Why == core.AgentPickRanThere {
			word = pick.Word
		}
	}
	if word == dr.agentRan {
		return
	}
	dr.agentRan, dr.agentPicked = word, word != ""
	u.setDraftAgent(f, word)
	if word == "" {
		dr.agentStart = ""
	}
}

func (dr *NewSpaceDraft) leaveAgentToApp(f *AgentForm) {
	if !dr.asksAgent() {
		f.Cmd.SetText(f.Cfg.Agent.Command)
	}
}

func ProjectFieldTakes(text string) bool {
	place, link := forge.PlaceTyped(text)
	return link || strings.HasPrefix(place, "/") || place == "~" || strings.HasPrefix(place, "~/")
}

func DraftFolder(d SettingsDialog) string {
	text := strings.TrimSpace(d.PathField().Text())
	if text == "" && d.Draft() != nil {
		return d.Draft().suggested
	}
	if _, issue := core.IssueRefOf(text); issue || !ProjectFieldTakes(text) {
		return ""
	}
	place, _ := forge.PlaceTyped(text)
	return place
}

func DraftLink(d SettingsDialog) bool { return d.Draft() != nil && d.Draft().link != "" }

func (u *SettingsView) DraftPlaceThere(d SettingsDialog) (core.Space, core.Worktree, bool) {
	sp, wt, ok := u.draftHeld(d)
	if !ok || draftSecond(d, sp, wt) {
		return core.Space{}, core.Worktree{}, false
	}
	return sp, wt, true
}

func draftSecond(d SettingsDialog, sp core.Space, wt core.Worktree) bool {
	return wt.ID == sp.Worktrees[0].ID && strings.TrimSpace(d.NameField().Text()) != ""
}

func (u *SettingsView) draftHeld(d SettingsDialog) (core.Space, core.Worktree, bool) {
	root := u.draftRoot(d)
	if root == "" || d.Draft() == nil || d.Draft().link != "" {
		return core.Space{}, core.Worktree{}, false
	}
	return u.State().FolderHeld(core.FolderAt{Path: root, Real: d.Repo().Real, Git: d.Repo().Git}, func(p string) string { return uiview.ExpandHomeUI(u.Home(), p) })
}

func (u *SettingsView) DraftAdding(d SettingsDialog) (adding, long bool) {
	add, ok := u.State().FolderAdding(u.draftRoot(d))
	if !ok {
		return false, false
	}
	if said := add.Since.Add(core.AddingSaid); u.Now().Before(said) {
		u.WakeAt(said)
		return true, false
	}
	return true, true
}

func (u *SettingsView) ReadDraftAgain(d SettingsDialog) {
	d.SetCheckedPath("")
	u.checkPath(d)
}

func (u *SettingsView) DraftCreateLabel(d SettingsDialog) string {
	name := u.NewSpaceName(d)
	switch {
	case name == "":
		return "Create"
	case DraftLink(d):
		return "Clone and Create " + name
	case d.Draft() != nil && d.Draft().makeFolder:
		return "Make Folder and Create " + name
	}
	return "Create " + name
}
