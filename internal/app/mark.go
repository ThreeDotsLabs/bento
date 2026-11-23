package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forge"
)

type markArgs struct {
	Action       string   `json:"action"`
	Agents       []string `json:"agents"`
	PullRequests []struct {
		Space  string `json:"space"`
		Number int    `json:"number"`
	} `json:"pull_requests"`
	All       bool     `json:"all"`
	Worktrees []string `json:"worktrees"`
	Why       string   `json:"why"`
	Ref       string   `json:"ref"`
	After     []string `json:"after"`
}

func (a *App) markRow(sc toolScope, raw json.RawMessage) (core.ApprovalItem, error) {
	var args markArgs
	if err := decode(raw, &args); err != nil {
		return core.ApprovalItem{}, err
	}
	p := map[string]string{core.MarkParamAction: args.Action}
	row := core.ApprovalItem{Kind: core.KindMark, Params: p, Replaces: args.Ref, After: args.After}
	if why := strings.TrimSpace(args.Why); why != "" {
		p[core.HandParamWhy] = why
	}
	var err error
	switch args.Action {
	case core.MarkWordRead, core.MarkWordUnread, core.MarkWordDone:
		if len(args.PullRequests) > 0 || args.All && args.Action == core.MarkWordRead && len(args.Agents) == 0 {
			if args.Action != core.MarkWordRead {
				return row, errors.New("a pull request has no Mark as Unread or Done: its news comes back as it arrives. Unread and done take agents")
			}
			err = a.markPRsRow(sc, &row, args)
			break
		}
		err = a.markAgentsRow(sc, &row, args)
	case core.MarkWordDoneAll:
		err = a.markAgentsRow(sc, &row, args)
	case core.MarkWordMute, core.MarkWordUnmute:
		err = a.markPRsRow(sc, &row, args)
	case core.MarkWordDismiss, core.MarkWordSuggest, core.MarkWordDontSuggest:
		err = a.markWorktreesRow(sc, &row, args)
	case core.MarkWordClearEarlier:
		err = a.clearEarlierRow(&row)
	default:
		return row, fmt.Errorf("action is one of %s, not %q", strings.Join(core.MarkWords, ", "), args.Action)
	}
	if err != nil {
		return row, err
	}
	row.Facts = append(row.Facts, core.RowFact{Kind: core.FactWaits, Text: "Undo in its balloon puts it back, for " + strconv.Itoa(int(RevertUndoFor/time.Second)) + " s after"})
	return row, nil
}

func (a *App) markAgentsRow(sc toolScope, row *core.ApprovalItem, args markArgs) error {
	p := row.Params
	var ags []core.Agent
	if args.Action == core.MarkWordDoneAll {
		if len(args.Agents) > 0 {
			return errors.New("done_all takes every finished result there is; name agents with done")
		}
		for _, ag := range a.agentsIn(sc) {
			if a.State.TurnOf(&ag).Kind == core.TurnResult {
				ags = append(ags, ag)
			}
		}
		if len(ags) == 0 {
			return errors.New("no agent has a finished result to mark done")
		}
	} else {
		if len(args.Agents) == 0 {
			return errors.New("agents is required: the agents whose results are marked (or pull_requests for pull requests)")
		}
		for _, ref := range args.Agents {
			ag, err := a.findAgent(sc, ref)
			if err != nil {
				return err
			}
			name := a.tabTitle(ag.TabID)
			switch args.Action {
			case core.MarkWordUnread:
				if ag.Status != core.Idle {
					return fmt.Errorf("%s is %s: only a result already handled (idle) is marked unread", name, ag.Status)
				}
			default:
				if _, ok := a.State.ResultOf(ag.ID); !ok && ag.Status != core.Done {
					return fmt.Errorf("%s has no result waiting: nothing to mark", name)
				}
			}
			if !slices.ContainsFunc(ags, func(x core.Agent) bool { return x.ID == ag.ID }) {
				ags = append(ags, ag)
			}
		}
	}
	var ids []core.ID
	var names []string
	for _, ag := range ags {
		ids = append(ids, ag.ID)
		_, wt := a.whereIs(ag)
		names = append(names, a.tabTitle(ag.TabID)+" in "+wt.DisplayName())
	}
	p[core.MarkParamAgents] = jsonOf(ids)
	what := plural(len(ags), "result", "results")
	switch args.Action {
	case core.MarkWordUnread:
		row.Title, row.Verb = "Mark "+plural(len(ags), "agent's result", "agents' results")+" as unread", "Mark as Unread"
		p[core.MarkParamHides] = "comes back among the results, in Needs you and the Overview's deck: " + strings.Join(names, ", ")
	default:
		row.Title, row.Verb = "Mark "+what+" done", "Done"
		p[core.MarkParamHides] = "hides " + what + " from Needs you and the Overview's deck: " + strings.Join(names, ", ")
	}
	row.Detail = strings.Join(names, ", ")
	return nil
}

func (a *App) markPRsRow(sc toolScope, row *core.ApprovalItem, args markArgs) error {
	p := row.Params
	var marked []core.MarkedPR
	var names []string
	var w forge.Words
	add := func(k core.PRKey) {
		if slices.ContainsFunc(marked, func(m core.MarkedPR) bool { return m.PR == k }) {
			return
		}
		news, _ := a.State.NewsOf(k)
		marked = append(marked, core.MarkedPR{PR: k, Items: slices.Clone(news.Items)})
		kw := a.spaceWords(k.SpaceID)
		if len(marked) == 1 {
			w = kw
		}
		name := kw.Ref(k.Number)
		if sp, ok := a.State.Space(k.SpaceID); ok && len(a.spacesIn(sc)) > 1 {
			name += " of " + sp.Name
		}
		names = append(names, name)
	}
	if args.All {
		if args.Action != core.MarkWordRead {
			return errors.New("all is for read: Mark All Pull Requests as Read")
		}
		for _, n := range a.State.PRNews {
			if sc.allows(n.PR.SpaceID) {
				add(n.PR)
			}
		}
		if len(marked) == 0 {
			return errors.New("no pull request has news to read")
		}
	}
	for _, ref := range args.PullRequests {
		sp, err := a.findSpace(sc, ref.Space)
		if err != nil {
			return err
		}
		if ref.Number <= 0 {
			return errors.New("each pull request needs its number")
		}
		k := core.PRKey{SpaceID: sp.ID, Number: ref.Number}
		pr := a.spaceWords(sp.ID).Ref(ref.Number)
		switch args.Action {
		case core.MarkWordRead:
			if _, ok := a.State.NewsOf(k); !ok {
				return fmt.Errorf("%s of %s has nothing unread", pr, sp.Name)
			}
		case core.MarkWordMute:
			if a.State.PRMuted(k) {
				return fmt.Errorf("%s of %s is muted already", pr, sp.Name)
			}
		case core.MarkWordUnmute:
			if !a.State.PRMuted(k) {
				return fmt.Errorf("%s of %s isn't muted", pr, sp.Name)
			}
		}
		add(k)
	}
	if len(marked) == 0 {
		return errors.New("pull_requests is required: each with space and number")
	}
	p[core.MarkParamPRs] = jsonOf(marked)
	what := plural(len(marked), w.PR, w.PRs)
	list := strings.Join(names, ", ")
	switch args.Action {
	case core.MarkWordRead:
		row.Title, row.Verb = "Mark "+what+" as read", "Mark as Read"
		items := 0
		for _, m := range marked {
			items += len(m.Items)
		}
		p[core.MarkParamHides] = "hides " + what + " from Needs you and their unread dots (" + plural(items, "thing", "things") + " new on them now): " + list + ". What arrives after stays unread"
	case core.MarkWordMute:
		row.Title, row.Verb = "Mute notifications of "+what, "Mute"
		p[core.MarkParamHides] = "no balloon or sound for " + list + " from now on; the unread dot goes on working"
	case core.MarkWordUnmute:
		row.Title, row.Verb = "Unmute notifications of "+what, "Unmute"
		p[core.MarkParamHides] = "balloons and sounds come back for " + list
	}
	row.Detail = list
	return nil
}

func (a *App) markWorktreesRow(sc toolScope, row *core.ApprovalItem, args markArgs) error {
	p := row.Params
	if len(args.Worktrees) == 0 {
		return errors.New("worktrees is required")
	}
	var ids []core.ID
	var names []string
	var w forge.Words
	for i, ref := range args.Worktrees {
		_, wt, err := a.findWorktree(sc, ref)
		if err != nil {
			return err
		}
		ww := a.Host(wt.ID).Words
		if i == 0 {
			w = ww
		}
		switch args.Action {
		case core.MarkWordDismiss:
			need, ok := a.State.PRNeedOf(wt.ID)
			if !ok {
				return fmt.Errorf("%s has no %s bar waiting for you: nothing to dismiss", wt.DisplayName(), ww.PR)
			}
			names = append(names, wt.DisplayName()+" ("+ww.Ref(need.Number)+")")
		case core.MarkWordSuggest, core.MarkWordDontSuggest:
			off := args.Action == core.MarkWordDontSuggest
			if wt.PR.NoSuggest == off {
				return fmt.Errorf("%s's branch is %s already", wt.DisplayName(), map[bool]string{true: "not suggested a " + ww.PR, false: "suggested a " + ww.PR}[off])
			}
			names = append(names, wt.DisplayName())
		}
		ids = append(ids, wt.ID)
	}
	p[core.MarkParamWorktrees] = jsonOf(ids)
	list := strings.Join(names, ", ")
	switch args.Action {
	case core.MarkWordDismiss:
		row.Title, row.Verb = "Dismiss the "+w.PR+" bar of "+list, "Dismiss"
		p[core.MarkParamHides] = "hides the bar above the agent and its place in Needs you, until something new happens on the " + w.PR + ": " + list
	case core.MarkWordSuggest:
		row.Title, row.Verb = "Suggest a "+w.PR+" for "+list, "Suggest"
		p[core.MarkParamHides] = "bento offers Create " + w.PRTitle + "… for the branch again once it is pushed: " + list
	case core.MarkWordDontSuggest:
		row.Title, row.Verb = "Don't suggest a "+w.PR+" for "+list, "Don't Suggest"
		p[core.MarkParamHides] = "hides bento's Create " + w.PRTitle + "… offer for the branch: " + list
	}
	row.Detail = list
	return nil
}

func (a *App) clearEarlierRow(row *core.ApprovalItem) error {
	var ids []core.ID
	for _, e := range a.State.History {
		if e.Dealt() {
			ids = append(ids, e.ID)
		}
	}
	if len(ids) == 0 {
		return errors.New("the bell's list has nothing earlier to clear")
	}
	row.Params[core.MarkParamHistory] = jsonOf(ids)
	row.Title, row.Verb = "Clear "+plural(len(ids), "earlier entry", "earlier entries")+" of the notifications", "Clear Earlier"
	row.Params[core.MarkParamHides] = "hides " + plural(len(ids), "entry", "entries") + " you dealt with from the bell's list; what waits for you stays"
	return nil
}

func (a *App) executeMark(now time.Time, it core.ApprovalItem, done rowDone) {
	var undo core.MarkUndo
	var cmds []core.Command
	action := it.Param(core.MarkParamAction)
	for _, id := range core.MarkAgents(it) {
		ag, ok := a.State.Agent(id)
		if !ok {
			continue
		}
		switch action {
		case core.MarkWordUnread:
			if ag.Status == core.Idle {
				undo.Unread = append(undo.Unread, id)
				cmds = append(cmds, core.MarkUnread{AgentID: id})
			}
		default:
			if r, ok := a.State.ResultOf(id); ok {
				undo.Results = append(undo.Results, r)
			}
			cmds = append(cmds, core.DoneWith{AgentIDs: []core.ID{id}})
		}
	}
	for _, m := range core.MarkPRs(it) {
		switch action {
		case core.MarkWordRead:
			if news, ok := a.State.NewsOf(m.PR); ok {
				undo.News = append(undo.News, news)
				cmds = append(cmds, core.ReadPRItems{PR: m.PR, Items: m.Items})
			}
		case core.MarkWordMute, core.MarkWordUnmute:
			undo.Mute = append(undo.Mute, core.MutePR{PR: m.PR, Mute: a.State.PRMuted(m.PR)})
			cmds = append(cmds, core.MutePR{PR: m.PR, Mute: action == core.MarkWordMute})
		}
	}
	for _, id := range core.MarkWorktrees(it) {
		_, wt, ok := a.worktreeOf(id)
		if !ok {
			continue
		}
		switch action {
		case core.MarkWordDismiss:
			var was *core.PRHandled
			if h, ok := a.State.PRHandled[id]; ok {
				was = &h
			}
			undo.Handled = append(undo.Handled, core.UnhandlePR{WorktreeID: id, Was: was})
			cmds = append(cmds, core.HandlePR{WorktreeID: id})
		case core.MarkWordSuggest, core.MarkWordDontSuggest:
			undo.Suggest = append(undo.Suggest, core.SetPRSuggestOff{WorktreeID: id, Off: wt.PR.NoSuggest})
			cmds = append(cmds, core.SetPRSuggestOff{WorktreeID: id, Off: action == core.MarkWordDontSuggest})
		}
	}
	if ids := core.MarkHistory(it); len(ids) > 0 {
		for _, e := range a.State.History {
			if slices.Contains(ids, e.ID) {
				undo.History = append(undo.History, e)
				cmds = append(cmds, core.ClearHistory{ID: e.ID})
			}
		}
	}
	if len(cmds) == 0 {
		done(rowResult{Note: "nothing left to mark: what the card listed changed since"})
		return
	}
	for _, c := range cmds {
		if err := a.Dispatch(now, c); err != nil {
			done.onErr(err)
			return
		}
	}
	title := strings.TrimSuffix(it.Title, ".")
	if verb, rest, ok := strings.Cut(title, " "); ok {
		title = pastTense(verb) + " " + rest
	}
	a.apply(now, core.AddNotice{Notice: core.Notice{Title: title, Info: true, Until: now.Add(RevertUndoFor),
		Actions: []core.NoticeAction{{Label: "Undo", Cmd: core.UndoMark{Undo: undo}}}}})
	done(rowResult{Note: strings.ToLower(title[:1]) + title[1:] + " · Undo in its balloon for " + strconv.Itoa(int(RevertUndoFor/time.Second)) + " s"})
}

func pastTense(verb string) string {
	switch verb {
	case "Mark":
		return "Marked"
	case "Mute":
		return "Muted"
	case "Unmute":
		return "Unmuted"
	case "Dismiss":
		return "Dismissed"
	case "Suggest":
		return "Suggesting"
	case "Clear":
		return "Cleared"
	case "Don't":
		return "Not"
	}
	return verb
}
