package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/concierge"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/said"
	"github.com/ThreeDotsLabs/bento/internal/worktree"
)

func (a *App) requestFolderRead(ctx context.Context, caller concierge.Caller, t concierge.Tool, raw json.RawMessage) (any, error) {
	var args struct {
		Path string `json:"path"`
		Why  string `json:"why"`
	}
	if err := decode(raw, &args); err != nil {
		return nil, err
	}
	typed := strings.TrimRight(strings.TrimSpace(args.Path), "/")
	why := strings.TrimSpace(args.Why)
	switch {
	case isLink(typed):
		return nil, badArguments(errors.New("a git link has no folder on this Mac until it is cloned: nothing to read; set the space up from the user's answers, and read it once it is a space"))
	case why == "":
		return nil, badArguments(errors.New("why is required: what you will read it for, which the user reads on the card"))
	}
	if typed != "" {
		if _, _, err := a.macFolder(typed); err != nil {
			return nil, err
		}
	}
	root, shown, problem := a.readFolderLook(typed)
	var out any
	var refused error
	if err := a.onLoop(ctx, func() {
		out, refused = a.stageFolderRead(caller, t, shown, root, problem, why)
	}); err != nil {
		return nil, err
	}
	return out, refused
}

func (a *App) readFolderLook(typed string) (root, shown, problem string) {
	typed = strings.TrimRight(strings.TrimSpace(typed), "/")
	switch {
	case typed == "":
		return "", "", core.FolderReadEmpty
	case isLink(typed):
		return "", typed, core.FolderReadLink
	}
	dir, shown, err := a.macFolder(typed)
	if err != nil {
		return "", typed, core.FolderReadRelative(typed)
	}
	r, err := a.Worktrees.Inspect(dir)
	switch {
	case errors.Is(err, worktree.ErrMissing):
		return "", shown, core.FolderReadNotThere(shown, tildePath(a.Files, a.nearestFolder(dir)))
	case errors.Is(err, worktree.ErrNotFolder):
		return "", shown, core.FolderIsFile(shown)
	case err != nil:
		return "", shown, said.Of(err)
	}
	return r.Root, shown, ""
}

func (a *App) stageFolderRead(caller concierge.Caller, t concierge.Tool, shown, root, problem, why string) (any, error) {
	if a.State.Settings.Concierge.Files == core.FilesOff {
		return nil, turnedOff(errors.New("Settings › Concierge › Project files is Off: the user turned your reading of files off; go on from check_folder's findings and say what you couldn't read"))
	}
	if root != "" {
		if sp, ok := a.State.SpaceAtFolder(root, a.expand); ok {
			if !a.State.ConciergeKind().ConciergeReadsThroughBento() && !a.conciergeReachesSpace(sp) {
				return fmt.Sprintf("%s is the space %s, added after your start: your own Read, Grep and Glob reach it from your next start; read it now with read_project_file and search_project_files, space %q", shown, sp.Name, sp.Name), nil
			}
			return nil, noAccess(fmt.Errorf("%s is the space %s already: read it as a space (read_project_file with space, or your file tools)", shown, sp.Name))
		}
		for _, g := range a.State.FolderReadsStanding(a.expand) {
			if g.Path == root {
				return fmt.Sprintf("the user allowed reading %s already, in this conversation: read it with read_project_file and search_project_files, folder %q", shown, shown), nil
			}
		}
	}
	if card, ok := a.State.OpenProposalOf(caller.ID); ok && len(card.Items) > 0 {
		if asked, reads := readsAsked(card); reads {
			return nil, cardRule(fmt.Errorf("wait for the read card you asked for %s: the user hasn't answered it yet; ask the next read once they have", asked))
		}
		return nil, cardRule(errors.New("the read is asked on a card of its own, and your card holds other rows: call request_approval for what is staged first, then ask the read"))
	}
	row := core.FolderReadRow(shown, root, why)
	row.Problem = problem
	if _, err := a.stageBuilt(a.configureNow(), caller, t, []core.ApprovalItem{row}); err != nil {
		return nil, err
	}
	then := " Call request_approval now, with nothing else staged: its answer names the folder the user allowed; read it with read_project_file and search_project_files (folder, as the answer names it). " +
		"Don't Allow stops nothing: ask in your reply where the project is if you still need it, or go on from check_folder's findings, and tell the user what you couldn't read."
	ref := a.stagedRef(caller.ID, row.Ref)
	switch {
	case shown == "":
		return ref + " staged: the read card, which asks the user for the folder, with Choose…." + then, nil
	case problem != "":
		return fmt.Sprintf("%s staged: the read card, which asks the user for the folder: %s, so the card shows yours in its field with why, and they type or choose another.%s", ref, problem, then), nil
	}
	return fmt.Sprintf("%s staged: the read card for %s, which the user may change to another folder on it.%s", ref, shown, then), nil
}

func (a *App) lookAtReadFolder(now time.Time, card core.ApprovalCard, it core.ApprovalItem) {
	typed := it.Param(core.FolderReadParamShown)
	a.apply(now, core.DescribeApprovalItem{CardID: card.ID, ItemID: it.ID, Title: it.Title, Detail: it.Detail, Problem: core.FolderReadLooking})
	a.apply(now, core.SetRowFacts{CardID: card.ID, ItemID: it.ID, Facts: it.Facts, Params: map[string]string{core.FolderReadParamPath: ""}})
	if a.folderChecks == nil {
		a.folderChecks = map[core.ID]int{}
	}
	a.folderChecks[it.ID]++
	gen, cardID, itemID := a.folderChecks[it.ID], card.ID, it.ID
	a.background(func() {
		root, _, problem := a.readFolderLook(typed)
		a.post(func() {
			if a.folderChecks[itemID] != gen {
				return
			}
			card, ok := a.State.Card(cardID)
			if !ok || !card.Open() {
				return
			}
			it, ok := card.Item(itemID)
			if !ok || it.Param(core.FolderReadParamShown) != typed {
				return
			}
			now := a.now()
			if root != "" {
				a.apply(now, core.SetRowFacts{CardID: cardID, ItemID: itemID, Facts: it.Facts, Params: map[string]string{core.FolderReadParamPath: root}})
			}
			a.apply(now, core.DescribeApprovalItem{CardID: cardID, ItemID: itemID, Title: it.Title, Detail: it.Detail, Problem: problem})
		})
	})
}

func (a *App) executeFolderRead(now time.Time, it core.ApprovalItem, done rowDone) {
	shown := strings.TrimRight(strings.TrimSpace(it.Param(core.FolderReadParamShown)), "/")
	if err := a.Dispatch(now, core.GrantFolderRead{Path: it.Param(core.FolderReadParamPath), Shown: shown, At: now}); err != nil {
		done.onErr(err)
		return
	}
	done(rowResult{Out: map[string]string{core.FolderReadParamShown: shown}})
}

func (a *App) folderReadNext(card core.ApprovalCard) (string, bool) {
	if len(card.Items) != 1 || card.Items[0].Kind != core.KindFolderRead {
		return "", false
	}
	it := card.Items[0]
	switch {
	case card.State == core.CardRejected:
		return "The user didn't allow reading a folder (Don't Allow): nothing is granted. Ask in your reply where the project is if you still need it (a folder, or a git link to clone), or go on from check_folder's findings and say what you couldn't read.", true
	case it.Result != core.ResultDone:
		return "", false
	}
	shown := it.Out[core.FolderReadParamShown]
	if sp, ok := a.State.SpaceAtFolder(it.Param(core.FolderReadParamPath), a.expand); ok {
		return fmt.Sprintf("The user chose %s, which is the space %s: read it as a space (read_project_file and search_project_files with space %q, or your own file tools).", shown, sp.Name, sp.Name), true
	}
	return fmt.Sprintf("The user allowed reading %s, the folder they chose: check_folder it, then read it with read_project_file and search_project_files, folder %q. Tell the user briefly.", shown, shown), true
}

func readsAsked(card core.ApprovalCard) (string, bool) {
	var folders []string
	for _, it := range card.Items {
		if it.Kind != core.KindFolderRead {
			return "", false
		}
		folders = append(folders, it.Param(core.FolderReadParamShown))
	}
	return strings.Join(folders, ", "), len(folders) > 0
}

func (a *App) folderReadRoot(folder string) (string, core.Space, error) {
	typed := strings.TrimRight(strings.TrimSpace(folder), "/")
	dir := filepath.Clean(expandPath(a.Files, typed))
	for _, g := range a.State.FolderReadsStanding(a.expand) {
		if g.Path == dir || g.Shown == typed {
			return g.Path, core.Space{}, nil
		}
	}
	if sp, ok := a.State.SpaceAtFolder(dir, a.expand); ok {
		if !a.State.ConciergeKind().ConciergeReadsThroughBento() && !a.conciergeReachesSpace(sp) {
			return "", sp, nil
		}
		return "", core.Space{}, noAccess(fmt.Errorf("%s is the space %s now: read it as a space (space %q)", typed, sp.Name, sp.Name))
	}
	return "", core.Space{}, noAccess(fmt.Errorf("the user hasn't allowed reading %s in this conversation: ask with request_folder_read, or go on from check_folder's findings", typed))
}
