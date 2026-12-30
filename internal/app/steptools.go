package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/concierge"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
)

var errShipSplit = errors.New(concierge.ShipSplit)

type stepArgs struct {
	Ref      string   `json:"ref"`
	After    []string `json:"after"`
	Worktree string   `json:"worktree"`
}

func (a *App) commitTool(ctx context.Context, caller concierge.Caller, raw json.RawMessage) (any, error) {
	var args struct {
		shipCommitArg
		stepArgs
		LeaveOut []struct {
			Path string `json:"path"`
			Why  string `json:"why"`
		} `json:"leave_out"`
	}
	if err := decode(raw, &args); err != nil {
		return nil, err
	}
	if strings.TrimSpace(args.Message) == "" {
		return nil, errors.New("commit needs a message")
	}
	if err := checkGeneratedArgs(args.Generated); err != nil {
		return nil, err
	}
	if err := checkImportantArgs("commit", args.Important); err != nil {
		return nil, err
	}
	sargs := shipArgs{Commit: &args.shipCommitArg, LeaveOut: args.LeaveOut, step: args.stepArgs}
	for i, l := range sargs.LeaveOut {
		if strings.TrimSpace(l.Path) == "" || strings.TrimSpace(l.Why) == "" {
			return nil, fmt.Errorf("leave_out %d: give the path and why you leave it out", i+1)
		}
	}
	return a.stageStep(ctx, caller, sargs)
}

func (a *App) pushTool(ctx context.Context, caller concierge.Caller, raw json.RawMessage) (any, error) {
	var args struct {
		Remote         string         `json:"remote"`
		Branch         string         `json:"branch"`
		ForceWithLease string         `json:"force_with_lease"`
		PullFirst      bool           `json:"pull_first"`
		Important      []importantArg `json:"important"`
		stepArgs
	}
	if err := decode(raw, &args); err != nil {
		return nil, err
	}
	if err := checkImportantArgs("push", args.Important); err != nil {
		return nil, err
	}
	sargs := shipArgs{step: args.stepArgs, pullFirst: args.PullFirst, pushImportant: args.Important}
	sargs.Push = &struct {
		Remote         string `json:"remote"`
		Branch         string `json:"branch"`
		ForceWithLease string `json:"force_with_lease"`
	}{Remote: args.Remote, Branch: args.Branch, ForceWithLease: args.ForceWithLease}
	return a.stageStep(ctx, caller, sargs)
}

func (a *App) openPRTool(ctx context.Context, caller concierge.Caller, raw json.RawMessage) (any, error) {
	var args struct {
		openPRArg
		stepArgs
	}
	if err := decode(raw, &args); err != nil {
		return nil, err
	}
	if strings.TrimSpace(args.Title) == "" {
		return nil, errors.New("open_pr needs a title")
	}
	return a.stageStep(ctx, caller, shipArgs{OpenPR: &args.openPRArg, step: args.stepArgs})
}

func (a *App) mergeWhen(ctx context.Context, caller concierge.Caller, raw json.RawMessage) (any, bool, error) {
	var args struct {
		When   string `json:"when"`
		Bypass bool   `json:"bypass"`
		Method string `json:"method"`
		Number int    `json:"number"`
		stepArgs
	}
	if json.Unmarshal(raw, &args) != nil || args.When == "" {
		return nil, false, nil
	}
	switch core.MergeWhen(args.When) {
	case core.MergeReady, core.MergeNow:
	default:
		return nil, true, errors.New("when is ready (auto-merge once the base's rules are met) or now")
	}
	sargs := shipArgs{step: args.stepArgs}
	sargs.Merge = &struct {
		When   string `json:"when"`
		Bypass bool   `json:"bypass"`
		Method string `json:"method"`
	}{When: args.When, Bypass: args.Bypass, Method: args.Method}
	out, err := a.stageStep(ctx, caller, sargs)
	return out, true, err
}

func (a *App) stageStep(ctx context.Context, caller concierge.Caller, args shipArgs) (any, error) {
	var seen shipSeen
	var refused error
	if err := a.onLoop(ctx, func() { seen, refused = a.shipSnapshot(caller, args) }); err != nil {
		return nil, err
	}
	if refused != nil {
		return nil, refused
	}
	read, err := a.shipReads(ctx, seen, args)
	if err != nil {
		return nil, err
	}
	var out any
	if err := a.onLoop(ctx, func() { out, err = a.stageShip(a.now(), caller, seen, args, read) }); err != nil {
		return nil, err
	}
	return out, err
}

func (a *App) stepRowsOf(caller core.ID, args shipArgs, rows []core.ApprovalItem) {
	card, _ := a.State.ProposalOf(caller)
	held := card.Items
	if card.Waiting || card.State == core.CardRevising || card.Revising() {
		held = card.Next
	}
	for i := range rows {
		if rows[i].Kind == core.KindNewBranch {
			if j := slices.IndexFunc(held, func(o core.ApprovalItem) bool { return o.Kind == core.KindNewBranch }); j >= 0 {
				rows[i].Replaces = held[j].CallerRef()
			}
			continue
		}
		rows[i].Replaces, rows[i].After = args.step.Ref, args.step.After
		if rows[i].Kind == core.KindCommit && args.step.Ref == "" &&
			slices.ContainsFunc(held, func(o core.ApprovalItem) bool { return o.Kind == core.KindCommit && o.Ref == core.RefCommit }) {
			rows[i].Ref = ""
		}
		if rows[i].Kind == core.KindPush && args.pullFirst {
			rows[i].Params["pull_first"] = "true"
		}
	}
}

func (a *App) checkLeftOut(ctx context.Context, caller concierge.Caller, leave map[string]string) (string, error) {
	var card core.ApprovalCard
	var wt core.Worktree
	var userEdited, edited []string
	ok := false
	if err := a.onLoop(ctx, func() {
		c, has := a.State.ProposalOf(caller.ID)
		if !has || !c.IsShip() || len(c.CommitSteps()) == 0 && len(c.Next) == 0 {
			return
		}
		_, w, has := a.worktreeOf(c.ShipFor())
		card, wt, ok, userEdited = c, w, has, w.UserEdited
		if _, own, _, found := a.State.Pane(caller.ID); found && own.ID == w.ID {
			if ag, isAgent := a.State.AgentForPane(caller.ID); isAgent {
				edited = slices.Clone(ag.Edited)
			}
		}
	}); err != nil || !ok {
		return "", err
	}
	status, err := gitdiff.Status(context.Background(), a.gitAt(expandHome(a.Files, wt.Path)))
	if err != nil {
		return "", nil
	}
	steps := slices.Concat(card.CommitSteps(), card.Next)
	committed := map[string]bool{}
	whys := map[string]string{}
	for _, it := range steps {
		if it.Kind != core.KindCommit || it.Step == nil {
			continue
		}
		d := it.CommitDraft()
		for _, p := range it.Step.Files {
			if d.Ticked(p, false) {
				committed[p] = true
			}
		}
		for _, l := range it.Step.LeftOut {
			if l.Why != "" {
				whys[l.Path] = l.Why
			}
		}
	}
	for p, why := range leave {
		whys[p] = why
	}
	dir := expandHome(a.Files, wt.Path)
	wrote := func(p string) bool { return wroteIt(edited, dir, p) }
	var files []core.LeftOutFile
	for _, f := range status.Files {
		if committed[f.Path] {
			continue
		}
		l := core.LeftOutFile{Path: f.Path, By: core.ChangedByOf(wt, wrote, f.Path)}
		switch why, said := whys[f.Path]; {
		case said:
			l.Why = why
		case slices.Contains(userEdited, f.Path):
			l.Why, l.Bento = core.LeftOutYours, true
		}
		files = append(files, l)
	}
	named, rest := cutLeftOut(files)
	var unsaid []string
	for _, l := range named {
		if l.Why == "" {
			unsaid = append(unsaid, l.Path)
		}
	}
	if more := unexplained(rest); more > 0 {
		unsaid = append(unsaid, "and "+strconv.Itoa(more)+" more you didn't change")
	}
	if err := a.onLoop(ctx, func() { _ = a.Dispatch(a.now(), core.SetShipLeftOut{CardID: card.ID, Files: files}) }); err != nil {
		return "", err
	}
	if len(unsaid) == 0 {
		return "every change is committed or explained", nil
	}
	return "not committed and not explained: " + strings.Join(unsaid, ", ") + " (commit them in a step, or call request_approval with leave_out and why)", nil
}
