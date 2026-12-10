package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/concierge"
	"github.com/ThreeDotsLabs/bento/internal/core"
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
	case typed == "":
		return nil, errors.New("path is the folder the user named (~/src/shop)")
	case isLink(typed):
		return nil, errors.New("a git link has no folder on this Mac until it is cloned: nothing to read; set the space up from the user's answers, and read it once it is a space")
	case why == "":
		return nil, errors.New("why is required: what you will read it for, which the user reads on the card")
	}
	r, err := a.Worktrees.Inspect(filepath.Clean(expandPath(a.Files, typed)))
	switch {
	case errors.Is(err, worktree.ErrMissing):
		return nil, errors.New(core.FolderMissing(typed) + ": nothing to read; propose_space creates it, empty, on Approve")
	case errors.Is(err, worktree.ErrNotFolder):
		return nil, errors.New(core.FolderIsFile(typed))
	case err != nil:
		return nil, err
	}
	var out any
	var refused error
	if err := a.onLoop(ctx, func() {
		out, refused = a.stageFolderRead(caller, t, typed, r.Root, why)
	}); err != nil {
		return nil, err
	}
	return out, refused
}

func (a *App) stageFolderRead(caller concierge.Caller, t concierge.Tool, typed, root, why string) (any, error) {
	if a.State.Settings.Concierge.Files == core.FilesOff {
		return nil, errors.New("Settings › Concierge › Project files is Off: the user turned your reading of files off; go on from check_folder's findings and say what you couldn't read")
	}
	if sp, ok := a.State.SpaceAtFolder(root, a.expand); ok {
		return nil, fmt.Errorf("%s is the space %s already: read it as a space (read_project_file with space, or your file tools)", typed, sp.Name)
	}
	for _, g := range a.State.FolderReadsStanding(a.expand) {
		if g.Path == root {
			return fmt.Sprintf("the user allowed reading %s already, in this conversation: read it with read_project_file and search_project_files, folder %q", typed, typed), nil
		}
	}
	if card, ok := a.State.ProposalOf(caller.ID); ok && len(card.Items) > 0 {
		return nil, errors.New("the read is asked on a card of its own, and your card holds other rows: call request_approval for what is staged first, then ask the read")
	}
	row := core.FolderReadRow(typed, root, why)
	if _, err := a.stageBuilt(a.configureNow(), caller, t, []core.ApprovalItem{row}); err != nil {
		return nil, err
	}
	return fmt.Sprintf("%s staged: the read card for %s. Call request_approval now, with nothing else staged. "+
		"Approved, read it with read_project_file and search_project_files (folder %q). Don't Allow stops nothing: go on from check_folder's findings and tell the user what you couldn't read.",
		a.stagedRef(caller.ID, row.Ref), typed, typed), nil
}

func (a *App) folderReadRoot(folder string) (string, error) {
	typed := strings.TrimRight(strings.TrimSpace(folder), "/")
	dir := filepath.Clean(expandPath(a.Files, typed))
	for _, g := range a.State.FolderReadsStanding(a.expand) {
		if g.Path == dir || g.Shown == typed {
			return g.Path, nil
		}
	}
	if sp, ok := a.State.SpaceAtFolder(dir, a.expand); ok {
		return "", fmt.Errorf("%s is the space %s now: read it as a space (space %q)", typed, sp.Name, sp.Name)
	}
	return "", fmt.Errorf("the user hasn't allowed reading %s in this conversation: ask with request_folder_read, or go on from check_folder's findings", typed)
}
