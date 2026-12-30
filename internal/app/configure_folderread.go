package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/concierge"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/said"
	"github.com/ThreeDotsLabs/bento/internal/worktree"
)

const folderReadsAtOnce = 10

func (a *App) requestFolderRead(ctx context.Context, caller concierge.Caller, t concierge.Tool, raw json.RawMessage) (any, error) {
	type folderArg struct {
		Path string `json:"path"`
		Why  string `json:"why"`
	}
	var args struct {
		folderArg
		Folders []folderArg `json:"folders"`
	}
	if err := decode(raw, &args); err != nil {
		return nil, err
	}
	line := strings.TrimSpace(args.Why)
	asked := args.Folders
	switch {
	case line == "":
		return nil, badArguments(errors.New("why is required: what you will read it for, which the user reads on the card"))
	case len(asked) > 0 && strings.TrimSpace(args.Path) != "":
		return nil, badArguments(errors.New("give path for one folder or folders for several, not both"))
	case len(asked) > folderReadsAtOnce:
		return nil, badArguments(fmt.Errorf("one card asks for %d folders at most: ask for the ones you need first", folderReadsAtOnce))
	case len(asked) == 0:
		asked = []folderArg{args.folderArg}
	}
	asks := make([]core.FolderReadAsk, 0, len(asked))
	for i, f := range asked {
		typed, why := placeTyped(f.Path), strings.TrimSpace(f.Why)
		if typed == "" && strings.TrimSpace(f.Path) != "" {
			typed = "/"
		}
		switch {
		case isLink(typed):
			return nil, badArguments(errors.New("a git link has no folder on this Mac until it is cloned: nothing to read; set the space up from the user's answers, and read it once it is a space"))
		case len(args.Folders) > 0 && typed == "":
			return nil, badArguments(fmt.Errorf("folders item %d needs a path: leave folders out for a card that asks the user for the folder", i+1))
		case why == "":
			return nil, badArguments(fmt.Errorf("folders item %d needs a why: what you will read it for, which the user reads beside it", i+1))
		}
		if typed != "" {
			dir, _, err := a.macFolder(typed)
			if err != nil {
				return nil, err
			}
			typed = tildePath(a.Files, dir)
		}
		root, shown, problem := a.readFolderLook(typed)
		if slices.ContainsFunc(asks, func(o core.FolderReadAsk) bool { return o.Shown == shown || root != "" && o.Path == root }) {
			continue
		}
		asks = append(asks, core.FolderReadAsk{Shown: shown, Path: root, Why: why, Problem: problem})
	}
	var out any
	var refused error
	if err := a.onLoop(ctx, func() { out, refused = a.stageFolderRead(caller, t, asks, line) }); err != nil {
		return nil, err
	}
	return out, refused
}

func (a *App) readFolderLook(typed string) (root, shown, problem string) {
	if cut := placeTyped(typed); cut != "" || strings.TrimSpace(typed) == "" {
		typed = cut
	}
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
	if problem := a.holdsHome(r.Root); problem != "" {
		return "", shown, problem
	}
	return r.Root, shown, ""
}

func (a *App) holdsHome(dir string) string {
	home, err := a.Files.UserHomeDir()
	if err != nil || home == "" {
		return ""
	}
	same := func(p string) bool {
		if samePath(a.Files, p, dir) {
			return true
		}
		x, errX := a.Files.Stat(p)
		y, errY := a.Files.Stat(dir)
		if errX != nil || errY != nil {
			return false
		}
		is, known := files.SameFile(x, y)
		return is && known
	}
	if same(home) {
		return core.FolderReadHome
	}
	homes := []string{filepath.Clean(home)}
	if real, err := a.Files.EvalSymlinks(home); err == nil && real != homes[0] {
		homes = append(homes, real)
	}
	for _, h := range homes {
		for p := filepath.Dir(h); ; p = filepath.Dir(p) {
			if same(p) {
				return core.FolderReadAboveHome
			}
			if p == filepath.Dir(p) {
				break
			}
		}
	}
	return ""
}

func (a *App) stageFolderRead(caller concierge.Caller, t concierge.Tool, asks []core.FolderReadAsk, line string) (any, error) {
	if a.State.Settings.Concierge.Files == core.FilesOff {
		return nil, turnedOff(errors.New("Settings › Concierge › Project files is Off: the user turned your reading of files off; go on from check_folder's findings and say what you couldn't read"))
	}
	var known []string
	if len(asks) == 1 {
		if words, err := a.folderReadKnown(asks[0]); words != "" || err != nil {
			if err != nil {
				return nil, err
			}
			return words, nil
		}
	} else {
		asks = slices.DeleteFunc(asks, func(f core.FolderReadAsk) bool {
			words, err := a.folderReadKnown(f)
			if err != nil {
				words = err.Error()
			}
			if words != "" {
				known = append(known, words)
			}
			return words != ""
		})
		if len(asks) == 0 {
			return strings.Join(known, "\n"), nil
		}
	}
	card, open := a.State.OpenProposalOf(caller.ID)
	open = open && len(card.Items) > 0
	if open && !card.ReadsFolders() {
		return nil, cardRule(errors.New("the read is asked on a card of its own, and your card holds other rows: call request_approval for what is staged first, then ask the read"))
	}
	if open && len(asks) == 1 && asks[0].Shown == "" {
		return "your read card is open and asks the user for the folder: it stays as it is. Name the folder they gave you (path) to put it on the card." + a.cardButton(caller.ID), nil
	}
	var rows []core.ApprovalItem
	if len(asks) == 1 {
		row := core.FolderReadRow(asks[0].Shown, asks[0].Path, asks[0].Why)
		row.Problem = asks[0].Problem
		if open && len(card.Items) == 1 && card.Items[0].Detail == core.FolderReadSub {
			row.Detail = core.FolderReadSub
		}
		rows = append(rows, row)
	} else {
		rows = core.FolderReadRows(asks, line)
	}
	if _, err := a.stageBuilt(a.configureNow(), caller, t, rows); err != nil {
		return nil, err
	}
	words := a.folderReadStaged(caller.ID, asks, rows, open)
	if len(known) > 0 {
		words = strings.Join(known, "\n") + "\n" + words
	}
	return words, nil
}

func (a *App) folderReadKnown(f core.FolderReadAsk) (string, error) {
	if f.Path == "" {
		return "", nil
	}
	if sp, ok := a.State.SpaceAtFolder(f.Path, a.expand); ok {
		if !a.State.ConciergeKind().ConciergeReadsThroughBento() && !a.conciergeReachesSpace(sp) {
			return fmt.Sprintf("%s is the space %s, added after your start: your own Read, Grep and Glob reach it from your next start; read it now with read_project_file and search_project_files, space %q", f.Shown, sp.Name, sp.Name), nil
		}
		return "", noAccess(fmt.Errorf("%s is the space %s already: read it as a space (read_project_file with space, or your file tools)", f.Shown, sp.Name))
	}
	for _, g := range a.State.FolderReadsStanding(a.expand) {
		if g.Path == f.Path {
			return fmt.Sprintf("the user allowed reading %s already, in this conversation: read it with read_project_file and search_project_files, folder %q", f.Shown, f.Shown), nil
		}
	}
	return "", nil
}

func (a *App) folderReadStaged(caller core.ID, asks []core.FolderReadAsk, rows []core.ApprovalItem, changed bool) string {
	card := "the read card"
	if changed {
		card = "your open read card, changed,"
	}
	var refs, names, cant []string
	for i, f := range asks {
		refs, names = append(refs, a.stagedRef(caller, rows[i].Ref)), append(names, f.Shown)
		if f.Problem != "" {
			cant = append(cant, f.Shown+": "+strings.TrimSuffix(f.Problem, "."))
		}
	}
	var words string
	switch {
	case len(asks) > 1:
		words = fmt.Sprintf("%s staged: %s asks for %s, a row each, ticked; the user may untick any.", strings.Join(refs, ", "), card, strings.Join(names, ", "))
		if len(cant) > 0 {
			words += " Greyed, with why: " + strings.Join(cant, "; ") + "."
		}
	case asks[0].Shown == "":
		words = refs[0] + " staged: " + card + " asks the user for the folder, with Choose…; its button is greyed until they give one, and then names it."
	case len(cant) > 0:
		words = refs[0] + " staged: " + card + " asks the user for the folder, yours in its field, its button greyed with why (" + cant[0] + "); they type or choose another."
	default:
		words = refs[0] + " staged: " + card + " asks for " + asks[0].Shown + ", which the user may change to another folder on it."
	}
	words += a.cardButton(caller)
	words += a.readCardMessage(asks, cant)
	return words +
		" Stage nothing else with it. request_approval's answer names what the user allowed; read that with read_project_file and search_project_files (folder, as the answer names it). " +
		"Don't Allow stops nothing: ask in your reply where the project is if you still need it, or go on from check_folder's findings, and tell the user what you couldn't read."
}

func (a *App) readCardMessage(asks []core.FolderReadAsk, cant []string) string {
	switch {
	case len(asks) == 1 && asks[0].Shown == "":
		return stepChoose
	case len(cant) > 0 || len(a.State.FolderReadsStanding(a.expand)) > 0:
		return ""
	case len(asks) == 1:
		return stepSaid(stepReadOne, "folder", asks[0].Shown)
	case len(asks) == 2:
		return stepSaid(stepReadMany, "folders", "Both folders")
	}
	return stepSaid(stepReadMany, "folders", fmt.Sprintf("The %d folders", len(asks)))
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
	if !card.ReadsFolders() {
		return "", false
	}
	if len(card.Items) > 1 {
		return a.folderReadsNext(card)
	}
	it := card.Items[0]
	switch {
	case card.State == core.CardRejected:
		return "The user didn't allow reading a folder (Don't Allow): nothing is granted. Ask in your reply where the project is if you still need it (a folder, or a git link to clone), or go on from check_folder's findings." + stepNotRead, true
	case it.Result != core.ResultDone:
		return "", false
	}
	shown := it.Out[core.FolderReadParamShown]
	if sp, ok := a.State.SpaceAtFolder(it.Param(core.FolderReadParamPath), a.expand); ok {
		return fmt.Sprintf("The user chose %s, which is the space %s: read it as a space (read_project_file and search_project_files with space %q, or your own file tools).", shown, sp.Name, sp.Name), true
	}
	if was, picked := it.Proposed[core.FolderReadParamShown]; picked && was == "" {
		return stepSaid(stepPicked, "folder", shown), true
	}
	return stepSaid(stepAllowed+stepRead, "folder", shown), true
}

func (a *App) folderReadsNext(card core.ApprovalCard) (string, bool) {
	var allowed, left, cant []string
	for _, it := range card.Items {
		shown := it.Param(core.FolderReadParamShown)
		switch {
		case it.Problem != "":
			cant = append(cant, shown+" ("+strings.TrimSuffix(it.Problem, ".")+")")
		case it.Result == core.ResultDone:
			allowed = append(allowed, shown)
		case it.Off, card.State == core.CardRejected:
			left = append(left, shown)
		default:
			return "", false
		}
	}
	if card.State == core.CardRejected {
		return "The user didn't allow reading these folders (Don't Allow): nothing is granted. Go on without them." + stepNotRead, true
	}
	words := "The user allowed reading " + strings.Join(allowed, ", ") + ": read each with read_project_file and search_project_files, folder as named here."
	if len(left) > 0 {
		words += " They unticked " + strings.Join(left, ", ") + ": not allowed; say what you didn't read."
	}
	if len(cant) > 0 {
		words += " Not allowed, as it can't be read: " + strings.Join(cant, ", ") + "."
	}
	return words + " " + stepReadSeveral, true
}

func (a *App) folderReadRoot(folder string) (string, core.Space, error) {
	typed := placeTyped(folder)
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
