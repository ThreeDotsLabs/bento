package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/concierge"
	"github.com/ThreeDotsLabs/bento/internal/core"
)

func (a *App) pendingOnCard(caller core.ID, rows []core.ApprovalItem) bool {
	for _, it := range rows {
		if len(it.After) > 0 {
			return true
		}
		for _, n := range it.Needs {
			if !n.Met {
				return true
			}
		}
	}
	card, ok := a.State.ProposalOf(caller)
	if !ok || !card.Open() {
		return false
	}
	ships := false
	for _, it := range rows {
		ships = ships || it.Kind.Ships()
	}
	if !ships {
		return false
	}
	held := card.Items
	if card.Waiting || card.Revising() {
		held = card.Next
	}
	for _, it := range held {
		if !it.Off && it.Kind.Ships() && it.Result == core.ResultPending {
			return true
		}
	}
	return false
}

func (a *App) recheckPush(now time.Time, wt core.Worktree, it core.ApprovalItem, in map[string]string, done rowDone) bool {
	if in["rechecked"] != "" || it.Step.PushURL == "" {
		return false
	}
	if _, onCard := a.cardOfItem(it.ID); onCard {
		return false
	}
	dir, remote := expandHome(a.Files, wt.Path), it.Step.Target.Remote
	actor := a.actor
	a.background(func() {
		push, fetch, err := a.gitAt(dir).RemoteURLs(context.Background(), remote)
		a.post(func() {
			defer a.acting(actor)()
			if err != nil || push != it.Step.PushURL || fetch != it.Step.FetchURL {
				done.onErr(fmt.Errorf("where %s pushes changed since the step was checked (now %s): it waits for the user", remote, cmp.Or(push, "unreadable")))
				return
			}
			next := map[string]string{"rechecked": "true"}
			for k, v := range in {
				next[k] = v
			}
			a.executeShip(a.now(), it, next, done)
		})
	})
	return true
}

func refusedErr(ans core.StepAnswer) error {
	return errors.New(strings.TrimSpace(ans.Refusal + " " + ans.Works))
}

func (a *App) runAgentAtOnce(sc toolScope, now time.Time, caller concierge.Caller, rows []core.ApprovalItem, ans core.StepAnswer) string {
	allowed := "allowed in " + a.callerSpaceName(caller.ID)
	if ans.ByTab {
		allowed = "allowed until the user closes your tab"
	}
	var lines []string
	told := &ranCall{waiting: len(rows)}
	end := func() {
		if told.waiting--; told.waiting == 0 && len(told.rows) > 0 {
			slices.SortFunc(told.rows, func(x, y ranRow) int { return x.i - y.i })
			a.tellRanAtOnce(caller.ID, told.rows, ans)
		}
	}
	for i := range rows {
		row := rows[i]
		if row.Kind == core.KindOpenPR {
			row.Params = cloneParams(row.Params)
			row.Params["draft"] = "true"
		}
		var result rowResult
		ran := false
		by := a.cardBy(sc, row)
		by.by = core.SetByAgentAtOnce
		restore := a.actAs(by)
		a.execute(sc, now, row, nil, func(r rowResult) {
			result, ran = r, true
			if r.Err != nil {
				a.atOnceFailed(caller.ID, row, r.Err, ans)
			} else {
				told.rows = append(told.rows, ranRow{i: i, row: row, r: r})
			}
			end()
		})
		restore()
		switch {
		case !ran:
			lines = append(lines, row.Title+": started")
		case result.Err != nil:
			lines = append(lines, row.Title+": failed: "+result.Err.Error()+" (it is on your card now; the user can run it again)")
		default:
			lines = append(lines, row.Title+": "+cmp.Or(result.Note, "done"))
		}
	}
	return "bento: ran at once, no card: " + allowed + ". The user sees what you did in Notifications; tell them in one line what you did and why. Ran:\n" + strings.Join(lines, "\n")
}

func cloneParams(p map[string]string) map[string]string {
	out := make(map[string]string, len(p)+1)
	for k, v := range p {
		out[k] = v
	}
	return out
}

func (a *App) callerSpaceName(caller core.ID) string {
	if sp, _, _, ok := a.State.Pane(caller); ok {
		return sp.Name
	}
	return "its space"
}

func (a *App) atOnceFailed(caller core.ID, row core.ApprovalItem, err error, ans core.StepAnswer) {
	now := a.now()
	row.ID, row.Result, row.Error = "", "", ""
	where := "allowed in " + a.callerSpaceName(caller)
	if ans.ByTab {
		where = "allowed until you close its tab"
	}
	row.Facts = append(row.Facts, core.RowFact{Kind: core.FactAsked, Text: "Ran at once (" + where + ") and failed: " + err.Error() + ". Approve runs it again", Warn: true})
	var wt core.ID
	if _, w, _, ok := a.State.Pane(caller); ok {
		wt = w.ID
	}
	_ = a.Dispatch(now, core.StageApproval{Caller: caller, CallerName: a.callerName(caller), WorktreeID: wt, Items: []core.ApprovalItem{row}, At: now})
}

type ranCall struct {
	waiting int
	rows    []ranRow
}

type ranRow struct {
	i   int
	row core.ApprovalItem
	r   rowResult
}

func (a *App) tellRanAtOnce(caller core.ID, rows []ranRow, ans core.StepAnswer) {
	sp, wt, _, ok := a.State.Pane(caller)
	if !ok || len(rows) == 0 {
		return
	}
	ag, _ := a.State.AgentForPane(caller)
	who := cmp.Or(ag.Name, "the agent")
	var all, gone []string
	var url, open string
	draft := false
	for _, x := range rows {
		what := ranWords(x.row, x.r)
		all = append(all, what)
		url = cmp.Or(url, x.r.Out["url"])
		if core.StepPolicy(x.row.Kind).Class != core.ClassGitHubWrite {
			continue
		}
		gone = append(gone, what)
		draft = draft || x.row.Kind == core.KindOpenPR
		open = cmp.Or(open, x.r.Out["url"], commitURL(x.row, x.r))
	}
	left := len(gone) > 0
	entry := core.HistoryEntry{Stack: "change:" + caller, Kind: core.PingChange, AgentID: ag.ID,
		Title: who + " · " + wt.DisplayName(), Where: sp.Name + " · " + wt.Branch, What: joinRan(all), URL: url, Quiet: !left}
	a.apply(a.now(), core.RecordHistory{Entries: []core.HistoryEntry{entry}})
	if !left {
		return
	}
	body := "Allowed in " + sp.Name
	if ans.ByTab {
		body = "Allowed until you close " + who + "'s tab"
	}
	if draft {
		body += " · nobody is notified until it is marked ready"
	}
	n := core.Notice{Title: who + " " + joinRan(gone), Body: body, Info: true, WorktreeID: wt.ID, SpaceID: sp.ID}
	if open != "" {
		n.Open, n.OpenLabel = core.OpenURL{URL: open}, "Open"
	}
	a.apply(a.now(), core.AddNotice{Notice: n})
}

func joinRan(whats []string) string {
	const one = "started worktree "
	var out, started []string
	at := -1
	for _, w := range whats {
		if name, ok := strings.CutPrefix(w, one); ok {
			if at < 0 {
				at = len(out)
				out = append(out, "")
			}
			started = append(started, name)
			continue
		}
		out = append(out, w)
	}
	if at >= 0 {
		out[at] = one + started[0]
		if len(started) > 1 {
			out[at] = "started worktrees " + strings.Join(started, ", ")
		}
	}
	if len(out) == 1 {
		return out[0]
	}
	return strings.Join(out[:len(out)-1], ", ") + " and " + out[len(out)-1]
}

func commitURL(row core.ApprovalItem, r rowResult) string {
	sha := r.Out["pushed"]
	if row.Kind != core.KindPush || sha == "" || row.Step == nil || strings.Count(row.Step.HeadRepo, "/") != 1 {
		return ""
	}
	return "https://github.com/" + row.Step.HeadRepo + "/commit/" + sha
}

func ranWords(row core.ApprovalItem, r rowResult) string {
	num := func(n string) string {
		if n == "" {
			return ""
		}
		return " #" + n
	}
	switch row.Kind {
	case core.KindCreateWorktree:
		return "started worktree " + row.Param("branch")
	case core.KindOpenTab:
		return "opened a tab: " + strings.TrimPrefix(cmp.Or(r.Note, row.Title), "opened ")
	case core.KindSendPrompt:
		return "sent a prompt: " + strings.TrimPrefix(row.Title, "Prompt to ")
	case core.KindRename:
		return "renamed to " + row.Param("name")
	case core.KindCloseTab:
		return "closed a tab: " + strings.TrimPrefix(row.Title, "Close ")
	case core.KindInterrupt:
		return "stopped a turn: " + row.Title
	case core.KindPush:
		return "pushed " + cmp.Or(r.Out["branch"], row.Param("branch"))
	case core.KindPull:
		return "pulled into " + row.Param("branch")
	case core.KindOpenPR:
		return "opened draft" + num(r.Out["pr"])
	case core.KindOpenIssue:
		return "opened issue" + num(r.Out["issue"])
	case core.KindUpdateIssue:
		return "updated issue" + num(row.Param("number"))
	case core.KindComment, core.KindReply, core.KindReview:
		return "commented on" + num(row.Param("number"))
	case core.KindMergePR, core.KindMergeOn:
		return "merged" + num(cmp.Or(row.Param("number"), r.Out["pr"]))
	case core.KindRunCI:
		return "ran CI: " + row.Title
	case core.KindUpdatePR:
		return "updated" + num(row.Param("number")) + ": " + row.Title
	case core.KindRequestReview:
		return "asked for a review on" + num(row.Param("number"))
	}
	if r.Note != "" {
		return r.Note
	}
	return "ran: " + row.Title
}

func (a *App) withSender(from, to core.ID, text string) string {
	if from == "" || from == core.CallerConcierge || strings.HasPrefix(strings.TrimSpace(text), "/") {
		return text
	}
	ag, ok := a.State.AgentForPane(from)
	if !ok || ag.ID == to {
		return text
	}
	_, wt, _, _ := a.State.Pane(from)
	return strings.TrimRight(text, "\n") + "\n\n(from " + cmp.Or(ag.Name, "an agent") + " in " + wt.DisplayName() + ")"
}
