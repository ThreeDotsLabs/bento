package app

import (
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"syscall"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/oswords"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
	"github.com/ThreeDotsLabs/bento/internal/spacesettings"
)

const editsKey = core.EditsAndCommandsKey

const editsTick = "lets agents edit files and run commands in the sandbox without asking"

func allowsEdits(ch core.SettingChange) bool {
	return ch.Key == editsKey && ch.Looser()
}

func (a *App) stillSaysAllow(sp core.Space, root string, err error) core.Notice {
	why := spaceWriteWords(a.State.PlaceNameOfPath(root), root, err)
	if errors.Is(err, fs.ErrPermission) && !files.Says(err, syscall.EROFS) {
		why = "bento couldn't change the file (permission denied)"
	}
	return core.Notice{
		Title:    sp.Name + "'s " + spacefile.LocalName + " still says Allow",
		Body:     fullStop(why) + "\nAgents still ask before each edit and command.",
		NoNotNow: true,
	}
}

func allowEnded(sp core.Space) bool { return sp.AllowGiven != nil && sp.AllowGiven.Ended }

func (a *App) judgeEdits(caller core.ID, ch core.SettingChange, call []core.SettingChange) (core.SettingChange, error) {
	sp, ok := a.State.Space(ch.SpaceID)
	if !ok || !allowsEdits(ch) {
		return ch, nil
	}
	sb := sp.Sandbox
	for _, o := range a.proposedWith(caller, ch.SpaceID, call) {
		sb = spacesettings.SandboxWith(sb, o.Key, o.InEffect())
	}
	if !sb.On() {
		return ch, fmt.Errorf("%s: %s's agents run with no sandbox, where they always ask: Allow holds only inside one. Send %s in the same call, or leave it out", editsKey, sp.Name, runsInKey)
	}
	if why := sandbox.AllowWhy(sb); why != "" {
		return ch, fmt.Errorf("%s: allow gives nothing in %s: %s Leave it out", editsKey, sp.Name, oswords.Say(why))
	}
	ch.Lets = oswords.Say(sandbox.EditsAllowWords(sp.Name, sb, a.State.ReadyRemEnvNames()))
	return ch, nil
}

func (a *App) waitForEditsTick(caller core.ID, row *core.ApprovalItem, ch core.SettingChange, call []core.SettingChange) {
	if !allowsEdits(ch) {
		return
	}
	row.TickWhy = editsTick
	sp, ok := a.State.Space(ch.SpaceID)
	if !ok {
		return
	}
	for _, o := range a.proposedWith(caller, ch.SpaceID, call) {
		if o.Key == runsInKey && spacesettings.SandboxWith(sp.Sandbox, o.Key, o.InEffect()).Type != sp.Sandbox.Type {
			row.Needs = []core.RowNeed{{Ref: core.SettingChangeRef(o.SpaceID, o.Side, o.Key), Why: "it is given for that sandbox"}}
		}
	}
}

func (a *App) proposedWith(caller, space core.ID, call []core.SettingChange) []core.SettingChange {
	var out []core.SettingChange
	if card, ok := a.State.ProposalOf(caller); ok {
		for _, it := range slices.Concat(card.Items, card.Next) {
			if o, ok := core.SettingChangeOf(it); ok && !it.Off && o.SpaceID == space {
				out = append(out, o)
			}
		}
	}
	for _, o := range call {
		if o.SpaceID == space {
			out = append(out, o)
		}
	}
	return out
}

func editsByFile(was core.EditsMode, next spacefile.Config) error {
	if next.Sandbox.Edits != core.EditsAllow || was == core.EditsAllow {
		return nil
	}
	return fmt.Errorf("%s: allow isn't set by writing the file: propose_settings puts it on the card as a row of its own, which only the user ticks", editsKey)
}
