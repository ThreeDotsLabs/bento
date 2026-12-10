package app

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/analytics"
	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/concierge"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/spacesettings"
)

type teamCommitSeen struct {
	sp      core.Space
	wt      core.Worktree
	changes int
	pin     string
}

func (a *App) agentTeamCommit(ctx context.Context, caller concierge.Caller, t concierge.Tool, raw json.RawMessage) (any, bool, error) {
	var args struct {
		Space    string   `json:"space"`
		Worktree string   `json:"worktree"`
		Message  string   `json:"message"`
		Files    []string `json:"files"`
	}
	if !caller.Agent() || json.Unmarshal(raw, &args) != nil || strings.TrimSpace(args.Space) == "" {
		return nil, false, nil
	}
	if strings.TrimSpace(args.Worktree) != "" {
		return nil, true, errors.New("pass space for its team file or worktree for that worktree's changes, not both")
	}
	var name string
	var refused error
	if err := a.onLoop(ctx, func() {
		sp, err := a.settingSpace(a.scopeOf(caller.ID), args.Space)
		if err != nil {
			refused = err
			return
		}
		if caller.Access != core.AgentsReadAsk {
			refused = errors.New("a team change is Read and ask's: ask the user, or to choose Read and ask in " + core.AgentTabsCanPlace)
			return
		}
		name = sp.Name
	}); err != nil {
		return nil, true, err
	}
	if refused != nil {
		return nil, true, refused
	}
	b, _ := json.Marshal(map[string]any{"space": name, "message": args.Message, "files": args.Files})
	out, err := a.teamCommitTool(ctx, caller, t, b)
	return out, true, err
}

func (a *App) teamCommitTool(ctx context.Context, caller concierge.Caller, t concierge.Tool, raw json.RawMessage) (any, error) {
	var args struct {
		Space    string   `json:"space"`
		Worktree string   `json:"worktree"`
		Message  string   `json:"message"`
		Files    []string `json:"files"`
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&args); err != nil {
		return nil, fmt.Errorf("arguments: %w: your commit takes space or worktree, message and files", err)
	}
	if strings.TrimSpace(args.Worktree) != "" {
		if strings.TrimSpace(args.Space) != "" {
			return nil, errors.New("pass space for its team file or worktree for that worktree's changes, not both")
		}
		return a.commitTool(ctx, caller, raw)
	}
	if strings.TrimSpace(args.Space) == "" {
		return nil, errors.New("pass space, for the team file of that space's main checkout, or worktree, for that worktree's changes")
	}
	message := strings.TrimSpace(args.Message)
	if message == "" {
		return nil, errors.New("commit needs a message: a subject line, a blank line, then why")
	}
	if len(args.Files) > 0 && (len(args.Files) != 1 || strings.TrimPrefix(strings.TrimSpace(args.Files[0]), "./") != core.TeamFile) {
		return nil, fmt.Errorf("the Concierge commits %s only: %s is refused; other changes of the main checkout stay out of the commit by themselves", core.TeamFile, strings.Join(args.Files, ", "))
	}
	var seen teamCommitSeen
	var refused error
	if err := a.onLoop(ctx, func() { seen, refused = a.teamCommitSnapshot(caller.ID, strings.TrimSpace(args.Space)) }); err != nil {
		return nil, err
	}
	if refused != nil {
		return nil, refused
	}
	row, err := a.readTeamCommit(ctx, seen.sp, seen.wt, message)
	if err != nil {
		return nil, err
	}
	step, left := row.Step.Team, row.Step.LeftOut
	if seen.changes == 0 && !step.OwnEdits() {
		return nil, fmt.Errorf("nothing in %s's %s changes on your card or uncommitted in its main checkout: stage the team change first (propose_settings with side team), then commit", seen.sp.Name, core.TeamFile)
	}
	if seen.pin != "" {
		row.Params[core.ParamReach], row.Params[core.ParamReachName] = seen.pin, seen.wt.DisplayName()
		if seen.pin == core.ReachOutside {
			delete(row.Params, core.ParamReachName)
		}
	}
	var out any
	if err := a.onLoop(ctx, func() {
		now := a.now()
		if _, err = a.stageBuilt(now, caller, t, []core.ApprovalItem{row}); err != nil {
			return
		}
		out = a.teamCommitStaged(caller.ID, row.Ref, message, step, left, seen.changes)
	}); err != nil {
		return nil, err
	}
	return out, err
}

func (a *App) readTeamCommit(ctx context.Context, sp core.Space, wt core.Worktree, message string) (core.ApprovalItem, error) {
	dir := expandHome(a.Files, wt.Path)
	g := a.gitAt(dir)
	st, err := gitdiff.Status(ctx, g)
	if err != nil {
		return core.ApprovalItem{}, fmt.Errorf("reading %s's main checkout: %w", sp.Name, err)
	}
	head, _, err := gitdiff.ShowBytes(a.Files, ctx, g, dir, "HEAD", core.TeamFile)
	if err != nil {
		return core.ApprovalItem{}, fmt.Errorf("reading %s at HEAD: %w", core.TeamFile, err)
	}
	disk, err := readTeamFile(a.Files, dir)
	if err != nil {
		return core.ApprovalItem{}, err
	}
	step := &core.TeamStep{Space: sp.ID, SpaceName: sp.Name, Branch: cmp.Or(st.Branch, wt.Branch), Head: string(head), Disk: string(disk)}
	var left []core.LeftOutFile
	var paths []string
	for _, f := range st.Files {
		paths = append(paths, f.Path)
		if f.Path != core.TeamFile {
			left = append(left, core.LeftOutFile{Path: f.Path, Why: "changed in the main checkout: not in this commit", Bento: true})
		}
	}
	return core.ApprovalItem{Ref: "commit:" + string(sp.ID), Kind: core.KindCommit, Verb: "Commit", Params: map[string]string{core.ParamMessage: message},
		Title:    "Commit " + core.TeamFile + " in " + sp.Name,
		Detail:   firstLine(message),
		Editable: []string{core.ParamMessage, core.ParamYours},
		Step: &core.ShipStep{Worktree: wt.ID, Head: st.Head, Seen: paths, Files: []string{core.TeamFile}, Message: message,
			LeftOut: left, Team: step}}, nil
}

func (a *App) stageTeamCommits(ev core.TeamCommitWanted) {
	card, ok := a.State.Card(ev.CardID)
	if !ok || !card.Open() {
		return
	}
	for _, id := range ev.Spaces {
		sp, ok := a.State.Space(id)
		if !ok {
			continue
		}
		wt, ok := sp.MainCheckout()
		if sp.NoGit || !ok {
			a.apply(a.now(), core.AddNotice{Notice: core.Notice{Title: "No commit of " + sp.Name + "'s " + core.TeamFile,
				Body: sp.Name + " has no git checkout: its team's settings are written, never committed.", SpaceID: sp.ID}})
			continue
		}
		message := core.TeamCommitMessage(card, sp.ID)
		a.background(func() {
			row, err := a.readTeamCommit(context.Background(), sp, wt, message)
			a.post(func() {
				if err != nil {
					a.apply(a.now(), core.AddNotice{Notice: core.Notice{Title: "No commit of " + sp.Name + "'s " + core.TeamFile + " staged",
						Body: errSentence(err) + "\nThe settings stay on the team's side of the card: For Only You Instead in its ⋯ takes them back.", SpaceID: sp.ID}})
					return
				}
				a.apply(a.now(), core.AddTeamCommit{CardID: ev.CardID, Item: row})
			})
		})
	}
}

func (a *App) teamCommitSnapshot(caller core.ID, name string) (teamCommitSeen, error) {
	sp, ok := a.State.SpaceByName(name)
	if !ok {
		return teamCommitSeen{}, fmt.Errorf("no space %s: list_spaces names them", name)
	}
	if sp.NoGit {
		return teamCommitSeen{}, fmt.Errorf("%s isn't a git repository: its settings have no team side to commit", sp.Name)
	}
	wt, ok := sp.MainCheckout()
	if !ok {
		return teamCommitSeen{}, fmt.Errorf("%s has no main checkout", sp.Name)
	}
	seen := teamCommitSeen{sp: sp, wt: wt}
	if caller != core.CallerConcierge {
		if own, ownWt, _, ok := a.State.Pane(caller); ok && own.ID != sp.ID {
			seen.pin = core.ReachOutside
		} else if ok && ownWt.ID != wt.ID {
			seen.pin = core.ReachWorktree
		}
	}
	if card, ok := a.State.ProposalOf(caller); ok {
		for _, it := range slices.Concat(card.Items, card.Next) {
			if ch, ok := core.SettingChangeOf(it); ok && ch.Side == core.SideTeam && ch.SpaceID == sp.ID {
				seen.changes++
			}
		}
	}
	return seen, nil
}

func (a *App) teamCommitStaged(caller core.ID, ref, message string, step *core.TeamStep, left []core.LeftOutFile, changes int) string {
	lines := []string{fmt.Sprintf("%s staged: commit %s on %s in %s's main checkout: %q; nothing is pushed (the user pushes)",
		a.stagedRef(caller, ref), core.TeamFile, step.Branch, step.SpaceName, firstLine(message))}
	if len(left) > 0 {
		var names []string
		for _, l := range left {
			names = append(names, l.Path)
		}
		lines = append(lines, "left out: "+strings.Join(names, ", ")+" (other changes of the main checkout; the card says so)")
	}
	switch {
	case step.OwnEdits() && changes > 0:
		lines = append(lines, "the user's own changes in "+core.TeamFile+" stay out unless they tick them in on the card")
	case changes == 0:
		lines = append(lines, "it commits the user's uncommitted changes of "+core.TeamFile+": your card changes nothing in it")
	}
	if card, ok := a.State.ProposalOf(caller); ok {
		rows := card.Items
		if card.Revising() {
			rows = card.Next
		}
		var refs []string
		for _, it := range rows {
			refs = append(refs, it.CallerRef())
		}
		lines = append(lines, "Next: request_approval with rows "+strings.Join(refs, ", ")+" in that order (each team change before its commit)")
	}
	return strings.Join(lines, "\n")
}

func readTeamFile(fsys files.FS, dir string) ([]byte, error) {
	path := filepath.Join(dir, core.TeamFile)
	fi, err := fsys.Lstat(path)
	switch {
	case errors.Is(err, os.ErrNotExist):
		return nil, nil
	case err != nil:
		return nil, fmt.Errorf("reading %s: %w", core.TeamFile, err)
	case !fi.Mode().IsRegular():
		return nil, fmt.Errorf("%s is not a regular file (%s): bento commits only the file itself, never what a link points to", core.TeamFile, fi.Mode().Type())
	}
	b, err := fsys.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading %s: %w", core.TeamFile, err)
	}
	return b, nil
}

var errTeamFileMoved = stepError{err: analytics.WrapFailure(fmt.Errorf("%s changed since it was staged: nothing was committed", core.TeamFile), func(u *reportpb.Usage) { u.Shipping.CommitFailed.FilesChangedSince++ }), noRetry: true,
	retryWhy: "a retry would commit what the card didn't show", stageAgain: "the commit again: it reads the file anew, and the card shows what changed"}

func (a *App) commitTeamChange(now time.Time, wt core.Worktree, it core.ApprovalItem, done rowDone) {
	card, _ := a.cardOfItem(it.ID)
	yours := card.TakesYours(it)
	changes := card.TeamChanges(it)
	retry := a.teamHookFailed[it.ID]
	staged := []byte(it.Step.Team.Disk)
	message := strings.TrimSpace(it.CommitMessage())
	if message == "" {
		done.onErr(stepError{err: analytics.NewFailure("the commit has no message", func(u *reportpb.Usage) { u.Shipping.CommitFailed.NoMessage++ }), stageAgain: "the commit with a message"})
		return
	}
	dir := expandHome(a.Files, wt.Path)
	actor := a.actor
	a.background(func() {
		ctx := context.Background()
		g := a.gitAt(dir)
		head, _, err := gitdiff.ShowBytes(a.Files, ctx, g, dir, "HEAD", core.TeamFile)
		text := spacesettings.TeamTextAfter(head, changes)
		var disk []byte
		if err != nil {
			err = fmt.Errorf("reading %s at HEAD: %w", core.TeamFile, err)
		} else {
			disk, err = readTeamFile(a.Files, dir)
		}
		switch {
		case err != nil:
		case retry:
			text = disk
		case !bytes.Equal(disk, spacesettings.TeamTextAfter(staged, changes)):
			err = errTeamFileMoved
		case yours:
			text = disk
		}
		var blob string
		if err == nil && !bytes.Equal(text, head) {
			oids, werr := g.Write(ctx, text)
			if err = werr; err == nil {
				blob = string(oids[0])
			}
		}
		a.post(func() {
			defer a.acting(actor)()
			switch {
			case err != nil:
				done.onErr(err)
				return
			case blob == "":
				done.onErr(stepError{err: fmt.Errorf("nothing to commit: %s is as committed", core.TeamFile), noRetry: true, retryWhy: "the file has no change to commit"})
				return
			}
			sel := gitdiff.Selection{core.TeamFile: gitdiff.FileSelection{Blob: blob, Mode: "100644"}}
			a.commitWith(now, core.CommitRequested{WorktreeID: wt.ID, Message: message}, sel, func(oid string, err error) {
				if err != nil {
					var se stepError
					if errors.As(err, &se) {
						if a.teamHookFailed == nil {
							a.teamHookFailed = map[core.ID]bool{}
						}
						a.teamHookFailed[it.ID] = true
					}
					done.onErr(teamCommitFailure(err))
					return
				}
				delete(a.teamHookFailed, it.ID)
				a.count(func(u *reportpb.Usage) { u.Shipping.CommittedFrom.ApprovalCard++ })
				a.noteCommitted(now, it, oid, message)
				done(rowResult{Out: map[string]string{"commit": oid}, Note: "committed as " + short(oid) + " on " + cmp.Or(it.Step.Team.Branch, "the checkout's branch") + " · not pushed"})
			})
		})
	})
}

func teamCommitFailure(err error) error {
	var se stepError
	if !errors.As(err, &se) {
		return err
	}
	se.noRetry, se.retryWhy = false, ""
	se.stageAgain = "fix what the hook says in " + core.TeamFile + " (or ask the user to), then the user retries from the commit; the setting stays written"
	return se
}

func (a *App) noteCommitted(now time.Time, it core.ApprovalItem, oid, message string) {
	card, ok := a.cardOfItem(it.ID)
	if !ok {
		return
	}
	var ids []core.ID
	for _, o := range card.Items {
		ch, ok := core.SettingChangeOf(o)
		if !ok || o.Off || ch.Side != core.SideTeam || ch.SpaceID != it.Step.Team.Space {
			continue
		}
		if id := o.Out[core.ChangeOutHistory]; id != "" {
			ids = append(ids, core.ID(id))
		}
	}
	if len(ids) == 0 {
		return
	}
	subject, _, _ := strings.Cut(message, "\n")
	a.apply(now, core.NoteSettingsCommitted{IDs: ids, Commit: core.TeamCommit{Hash: short(oid), Subject: subject, When: now}})
}
