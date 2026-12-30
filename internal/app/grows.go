package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
)

const maxNoteFile = 16 << 20

func (a *App) cancelPromptRow(row core.ApprovalItem, ag core.Agent, p map[string]string) (core.ApprovalItem, error) {
	id := core.ID(p[core.PromptParamCancel])
	i := slices.IndexFunc(ag.Outbox, func(it core.OutboxItem) bool { return it.ID == id })
	name := a.tabTitle(ag.TabID)
	if i < 0 {
		return row, fmt.Errorf("no message %s waits for %s (get_agent lists what waits, by id)", id, name)
	}
	item := ag.Outbox[i]
	if item.CardID != "" || item.Late || item.Note {
		return row, errors.New("that message is bento's own (a card's answer or a note of its sandbox): only a prompt or notes are taken back")
	}
	if item.Delivering {
		return row, errors.New("that message is being typed now: it can't be taken back")
	}
	p["agent"], p["text"] = string(ag.ID), ""
	_, wt := a.whereIs(ag)
	row.Title, row.Verb = "Take back the message waiting for "+name, "Take Back"
	row.Detail = "“" + firstLine(a.State.RenderOutboxItem(item)) + "” · " + wt.DisplayName() + " · it is never typed"
	return row, nil
}

func (a *App) promptNotes(ag core.Agent, p map[string]string) error {
	raw := p[core.PromptParamNotes]
	if raw == "" {
		return nil
	}
	var in []struct {
		Path string `json:"path"`
		Line int    `json:"line"`
		End  int    `json:"end_line"`
		Text string `json:"text"`
	}
	if err := json.Unmarshal([]byte(raw), &in); err != nil {
		return fmt.Errorf("notes: %w", err)
	}
	_, wt := a.whereIs(ag)
	var notes []core.PromptNote
	for i, n := range in {
		path := strings.TrimPrefix(filepath.ToSlash(strings.TrimSpace(n.Path)), "./")
		if path == "" || strings.TrimSpace(n.Text) == "" || n.Line < 1 {
			return fmt.Errorf("notes %d: path, line (from 1) and text are required", i+1)
		}
		end := max(n.End, n.Line)
		b, err := files.ReadUnder(a.Files, expandHome(a.Files, wt.Path), path, maxNoteFile)
		if err != nil {
			return fmt.Errorf("notes %d: %s is no file of %s", i+1, path, wt.DisplayName())
		}
		lines := strings.Split(string(b), "\n")
		if end > len(lines) {
			return fmt.Errorf("notes %d: %s has %d lines, not %d", i+1, path, len(lines), end)
		}
		notes = append(notes, core.PromptNote{Path: path, Start: n.Line, End: end, Quote: slices.Clone(lines[n.Line-1 : end])})
		p[core.PromptNoteKey(i)] = strings.TrimSpace(n.Text)
	}
	p[core.PromptParamNotes] = jsonOf(notes)
	return nil
}

func (a *App) sendNotes(now time.Time, it core.ApprovalItem, done rowDone) {
	ag, ok := a.State.Agent(core.ID(it.Param("agent")))
	if !ok {
		done.onErr(errors.New("the agent is gone"))
		return
	}
	_, wt := a.whereIs(ag)
	before := map[core.ID]bool{}
	for _, t := range wt.Review.Threads {
		before[t.ID] = true
	}
	for i, n := range core.PromptNotes(it) {
		if err := a.Dispatch(now, core.AddThread{WorktreeID: wt.ID, Path: n.Path, Start: n.Start, End: n.End, Side: core.SideNew, Quote: n.Quote, Body: it.Param(core.PromptNoteKey(i))}); err != nil {
			done.onErr(err)
			return
		}
	}
	_, wt = a.whereIs(ag)
	var ids []core.ID
	for _, t := range wt.Review.Threads {
		if !before[t.ID] {
			ids = append(ids, t.ID)
		}
	}
	if err := a.Dispatch(now, core.SendBatch{WorktreeID: wt.ID, ThreadIDs: ids, AgentID: ag.ID, Instruction: it.Param("text"), Now: it.Param("when") == "now"}); err != nil {
		done.onErr(err)
		return
	}
	done(rowResult{Note: plural(len(ids), "note", "notes") + " sent, as Send Batch to Agent… sends them"})
}

func (a *App) restartActionRow(row core.ApprovalItem, ag core.Agent, p map[string]string) (core.ApprovalItem, error) {
	name := a.tabTitle(ag.TabID)
	_, wt := a.whereIs(ag)
	_, _, pane, _ := a.State.Pane(ag.PaneID)
	switch p["action"] {
	case "mark_idle":
		if a.State.MayBeDone(&ag) {
			row.Title, row.Verb, row.Detail = "Mark "+name+" in "+wt.DisplayName()+" as idle", "Mark as Idle", "bento takes its turn as ended; its next hook sets what it says"
			break
		}
		fallthrough
	case "resume":
		if ag.Status != core.Interrupted || ag.Resuming {
			return row, fmt.Errorf("%s isn't cut off by a restart of bento, nor may it be done: nothing to resume or mark idle", name)
		}
		if why := a.State.ResumeOff(&ag); why != "" && p["action"] == "resume" {
			return row, fmt.Errorf("%s can't be resumed: %s", name, why)
		}
		if p["action"] == "resume" {
			row.Title, row.Verb, row.Detail = "Resume "+name+" in "+wt.DisplayName(), "Resume", "its cut-off turn goes on, as Resume does"
			if a.State.RefusedWhy(&ag) != "" {
				row.Detail = a.State.ResumeSays(&ag, "")
			}
		} else {
			row.Title, row.Verb, row.Detail = "Mark "+name+" in "+wt.DisplayName()+" as idle", "Mark as Idle", "its cut-off turn is let go; it waits at its prompt"
		}
	case vmRestartAction, vmAsIsAction:
		r := pane.Sandbox.VMRestart
		if r == nil {
			return row, fmt.Errorf("%s's start isn't waiting for its space's VM: nothing to restart it for", name)
		}
		if p["action"] == vmRestartAction {
			others := a.vmOthers(pane.ID)
			row.Title, row.Verb = "Restart the Private VM of "+wt.DisplayName()+" for "+name, "Restart the VM"
			row.Detail = fmt.Sprintf("%d other agents in it stop and start again with their conversations", others)
			if others == 1 {
				row.Detail = "1 other agent in it stops and starts again with its conversation"
			}
		} else {
			if !r.AsIs {
				return row, fmt.Errorf("%s's own worktree is among what the VM doesn't see: only restart_vm starts it", name)
			}
			row.Title, row.Verb = "Start "+name+" in the VM as it runs", "Start Without"
			row.Detail = "without " + foldersWords(r.Folders) + ", this once"
			if len(r.Folders) == 0 {
				row.Detail = "with the VM's CPUs and memory as they are, this once"
			}
		}
	case "cancel":
		if pane.RestartNext == nil {
			return row, fmt.Errorf("no restart of %s waits for its turn", name)
		}
		row.Title, row.Verb, row.Detail = "Cancel the restart of "+name+" in "+wt.DisplayName(), "Cancel Restart", "it goes on as it runs now"
	default:
		return row, fmt.Errorf(`action is "restart" (the default), "resume", "mark_idle", "cancel", "restart_vm" or "start_vm_as_is", not %q`, p["action"])
	}
	p["agent"] = string(ag.ID)
	return row, nil
}

func restartActionCommand(ag core.Agent, p map[string]string) core.Command {
	switch p["action"] {
	case helperTryAction:
		return core.RetryHelper{}
	case helperEndAction:
		return core.EndHelper{}
	case helperUpdateAction:
		return core.UpdateHelper{}
	case engineStartAction, engineLeaveAction, engineRestartAction:
		return engineActionCommand(p)
	case reachTryAction:
		return core.TryRemEnvAgain{RemEnv: core.ID(p["remote_environment"])}
	case rollingNowAction:
		return core.ForceRolling{Place: core.ID(p["place"]), PaneID: core.ID(p["pane"])}
	case "resume":
		return core.ResumeInterrupted{AgentID: ag.ID}
	case "mark_idle":
		return core.DismissInterrupted{AgentID: ag.ID}
	case "cancel":
		return core.CancelRestart{PaneID: ag.PaneID}
	case vmRestartAction:
		return core.RestartVMFor{PaneID: ag.PaneID}
	case vmAsIsAction:
		return core.StartVMAsIs{PaneID: ag.PaneID}
	}
	return restartCommand(ag, p)
}

func (a *App) cancelMoveRow(row core.ApprovalItem, ag core.Agent, p map[string]string) (core.ApprovalItem, error) {
	_, _, pane, _ := a.State.Pane(ag.PaneID)
	name := a.tabTitle(ag.TabID)
	if pane.AccountNext == "" {
		return row, fmt.Errorf("%s isn't waiting to move to another account", name)
	}
	to, _ := a.State.Account(pane.AccountNext)
	p["agent"], p["account"] = string(ag.ID), ""
	_, wt := a.whereIs(ag)
	row.Title, row.Verb = "Cancel the move of "+name+" in "+wt.DisplayName()+" to "+to.Name, "Cancel Move"
	row.Detail = "it stays on the account it runs on"
	return row, nil
}

func (a *App) keepWorktreeRow(row core.ApprovalItem, sp core.Space, wt core.Worktree, p map[string]string) (core.ApprovalItem, error) {
	if wt.RemoveOnMerge == nil {
		return row, fmt.Errorf("%s isn't waiting to be removed when it merges", wt.DisplayName())
	}
	row.Title, row.Verb = "Keep "+sp.Name+" / "+wt.DisplayName(), "Keep It"
	row.Detail = "its removal when its " + a.spaceWords(sp.ID).PR + " merges is called off"
	return row, nil
}
