package app

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/prsend"
)

const sendPRTool = "send_pull_request"

func (a *App) agentExited(ag core.Agent) bool {
	s, ok := a.sessions.lookup(ag.PaneID)
	if ok && s.exited {
		return true
	}
	if !ok || !s.live() {
		return false
	}
	_, exited := s.exitCode()
	return exited
}

func (a *App) prSendRow(sc toolScope, row core.ApprovalItem, p map[string]string) (core.ApprovalItem, error) {
	number, _ := strconv.Atoi(cmp.Or(p["number"], p[core.ParamPRSendNumber]))
	wt, err := a.prSendWorktree(sc, cmp.Or(p[core.ParamPRSendWorktree], p["worktree"]), p["space"], number)
	if err != nil {
		return row, err
	}
	if number == 0 {
		number = a.worktreePRNumber(wt.ID)
	}
	w := a.Host(wt.ID).Words
	need, ok := a.State.PRNeedAsIs(wt.ID)
	if !ok {
		if pr, listed := a.PRForBranch(wt.ID); listed && pr.HasToSend() {
			need, ok = core.PRNeed{Number: pr.Number, Title: pr.Title, Failed: pr.Failed, Weak: pr.FailedWeak, Worktree: wt.ID}, true
		}
	}
	if !ok || number > 0 && need.Number != number {
		if number == 0 {
			return row, fmt.Errorf("no %s for %s", w.PR, wt.DisplayName())
		}
		return row, fmt.Errorf("%s's checks pass and nobody wrote since the user looked: nothing to send", w.Ref(number))
	}
	number = need.Number
	ag, err := a.prSendAgent(sc, wt, number, p["agent"])
	if err != nil {
		return row, err
	}
	if err := a.noWriteUp(sc, a.rankOf(ag.PaneID), a.tabTitle(ag.TabID)); err != nil {
		return row, err
	}
	if p[core.ParamPRSendWhen] != "" && p[core.ParamPRSendWhen] != "now" && p[core.ParamPRSendWhen] != "turn_end" {
		return row, fmt.Errorf("when is turn_end or now, not %q", p[core.ParamPRSendWhen])
	}
	facts, err := a.prSendFacts(wt, need)
	if err != nil {
		return row, err
	}
	items, running := prsend.Items(facts), prsend.Running(facts)
	var off []string
	if raw, edited := p[core.ParamPRSendOff]; edited {
		off = core.PRSendOff(raw)
	} else if off, err = prSendLeaveOut(items, p["leave_out"], w.Ref(number)); err != nil {
		return row, err
	}
	listed := make([]core.PRSendItem, 0, len(items))
	for i := range items {
		items[i].On = !slices.Contains(off, items[i].Key)
		listed = append(listed, core.PRSendItem{Key: items[i].Key, Label: items[i].Label, Note: items[i].Note})
	}
	text := prsend.Compose(items, running)
	ticked := slices.ContainsFunc(items, func(it prsend.Item) bool { return it.On })
	if _, edited := p[core.ParamPRSendOff]; !ticked && !edited {
		return row, fmt.Errorf("leave_out leaves nothing of %s to send", w.Ref(number))
	}
	raw, _ := json.Marshal(listed)
	row.Params = map[string]string{
		"agent":                  string(ag.ID),
		"text":                   text,
		core.ParamPRSendNumber:   strconv.Itoa(number),
		core.ParamPRSendWorktree: string(wt.ID),
		core.ParamPRSendItems:    string(raw),
		core.ParamPRSendOff:      core.PRSendOffParam(off),
		core.ParamPRSendWhen:     cmp.Or(p[core.ParamPRSendWhen], "turn_end"),
	}
	putWords(row.Params, w)
	row.Title = "Send " + w.Ref(number) + " to " + ag.Name + " in " + wt.DisplayName()
	row.Detail = prSendDetail(items)
	row.Editable = []string{core.ParamPRSendOff}
	if !ticked {
		row.Problem = "nothing ticked: tick an item to send"
	}
	return row, nil
}

func (a *App) prSendWorktree(sc toolScope, ref, space string, number int) (core.Worktree, error) {
	if ref != "" {
		_, wt, err := a.findWorktree(sc, ref)
		return wt, err
	}
	if number <= 0 {
		return core.Worktree{}, errors.New("pass worktree, or space and number")
	}
	var spaces []core.Space
	w := forge.GitHubWords
	if space != "" {
		sp, err := a.findSpace(sc, space)
		if err != nil {
			return core.Worktree{}, err
		}
		spaces = []core.Space{sp}
		w = a.spaceWords(sp.ID)
	} else {
		for _, sp := range a.State.Spaces {
			if sc.allows(sp.ID) {
				spaces = append(spaces, sp)
			}
		}
	}
	for _, sp := range spaces {
		for _, wt := range sp.Worktrees {
			if pr, ok := a.PRForBranch(wt.ID); ok && pr.Number == number {
				return wt, nil
			}
		}
	}
	for _, sp := range spaces {
		if len(sp.Worktrees) > 0 {
			if _, loaded := a.PullRequests(sp.Worktrees[0].ID); !loaded {
				sw := a.spaceWords(sp.ID)
				return core.Worktree{}, fmt.Errorf("still reading %s's %s from %s; call %s again in a few seconds", sp.Name, sw.PRs, sw.Site, sendPRTool)
			}
		}
	}
	return core.Worktree{}, fmt.Errorf("%s has no worktree here: start_work with its link makes one on its branch, with what it needs after the link (the user's Start Work on This… in its %s tab does the same); then send it", w.Ref(number), w.Short)
}

func (a *App) worktreePRNumber(wt core.ID) int {
	if pr, ok := a.PRForBranch(wt); ok {
		return pr.Number
	}
	return a.State.PRWaits[wt].Number
}

func (a *App) prSendAgent(sc toolScope, wt core.Worktree, number int, ref string) (core.Agent, error) {
	w := a.Host(wt.ID).Words
	if ref != "" {
		ag, err := a.findAgent(sc, ref)
		if named, ok := a.agentNamedIn(wt.ID, ref); err != nil && ok {
			ag, err = named, nil
		}
		if err != nil {
			return core.Agent{}, err
		}
		if ag.WorktreeID != wt.ID {
			return core.Agent{}, fmt.Errorf("%s works in another worktree, not %s: %s goes to an agent of its own worktree (list_agents)", a.tabTitle(ag.TabID), wt.DisplayName(), w.Ref(number))
		}
		if a.agentExited(ag) {
			return core.Agent{}, fmt.Errorf("%s exited: nothing would type it; restart_agents restarts it", a.tabTitle(ag.TabID))
		}
		return ag, nil
	}
	t := a.State.PRSendTarget(wt.ID, number, "", a.agentExited)
	if ag, ok := a.State.Agent(t.Agent); ok && !t.NewAgent {
		return ag, nil
	}
	if ag, ok := a.exitedIn(wt.ID); ok {
		return core.Agent{}, fmt.Errorf("%s in %s exited: nothing would type %s into it. restart_agents starts it again in its tab (what waits in its outbox is typed once it is back); then call %s again. The user's Start claude on It… in %s's tab starts a new one with it", a.tabTitle(ag.TabID), wt.DisplayName(), w.Ref(number), sendPRTool, w.Ref(number))
	}
	return core.Agent{}, fmt.Errorf("%s has no agent that runs to send %s to: the user's Start claude on It… in its %s tab starts one with it, or create_worktrees with its branch %s starts one there", wt.DisplayName(), w.Ref(number), w.Short, wt.Branch)
}

func (a *App) exitedIn(wt core.ID) (core.Agent, bool) {
	for i := len(a.State.Agents) - 1; i >= 0; i-- {
		if ag := a.State.Agents[i]; ag.WorktreeID == wt && a.agentExited(ag) {
			return ag, true
		}
	}
	return core.Agent{}, false
}

func (a *App) agentNamedIn(wt core.ID, name string) (core.Agent, bool) {
	var found core.Agent
	ok := false
	for _, ag := range a.State.Agents {
		if ag.WorktreeID == wt && strings.EqualFold(ag.Name, name) && (!ok || !a.agentExited(ag)) {
			found, ok = ag, true
		}
	}
	return found, ok
}

func (a *App) prSendFacts(wt core.Worktree, need core.PRNeed) (prsend.Facts, error) {
	d, read := a.PRDetail(wt.ID, need.Number)
	signedIn := false
	if sp, _, ok := a.spaceOfWorktree(wt.ID); ok {
		signedIn, _ = a.spaceSignedIn(sp.ID)
	}
	if !read && signedIn && a.PRDetailError(wt.ID, need.Number) == "" {
		w := a.Host(wt.ID).Words
		return prsend.Facts{}, fmt.Errorf("still reading %s from %s; call %s again in a few seconds", w.Ref(need.Number), w.Site, sendPRTool)
	}
	n := prsend.Need{Number: need.Number, Failed: need.Failed, Weak: need.Weak, Unread: need.ChecksUnread, News: need.News}
	since := time.Time{}
	if news, ok := a.State.NewsOf(a.State.PRKeyOf(wt.ID, need.Number)); ok {
		since = news.From
	}
	return prsend.FactsOf(d, read, n, since), nil
}

func prSendLeaveOut(items []prsend.Item, raw string, ref string) ([]string, error) {
	var names []string
	if strings.HasPrefix(raw, "[") {
		if err := json.Unmarshal([]byte(raw), &names); err != nil {
			return nil, errors.New("leave_out is a list of the items' names")
		}
	} else if raw != "" {
		names = []string{raw}
	}
	off := []string{}
	for _, name := range names {
		name = strings.TrimSpace(name)
		found := false
		for _, it := range items {
			if prSendNames(it, name) {
				found = true
				if !slices.Contains(off, it.Key) {
					off = append(off, it.Key)
				}
			}
		}
		if !found {
			labels := make([]string, 0, len(items))
			for _, it := range items {
				labels = append(labels, it.Label)
			}
			return nil, fmt.Errorf("leave_out names %q, which %s's send has no item of; its items: %s", name, ref, strings.Join(labels, ", "))
		}
	}
	return off, nil
}

func prSendNames(it prsend.Item, name string) bool {
	if strings.EqualFold(name, it.Key) || strings.EqualFold(name, it.Label) {
		return true
	}
	for _, c := range it.Checks {
		if strings.EqualFold(name, c.Name) {
			return true
		}
	}
	return it.Post.Author != "" && strings.EqualFold(name, it.Post.Author)
}

func prSendDetail(items []prsend.Item) string {
	on := 0
	for _, it := range items {
		if it.On {
			on++
		}
	}
	words := plural(on, "item", "items") + " ticked"
	if off := len(items) - on; off > 0 {
		words += fmt.Sprintf(" · %d left out", off)
	}
	return words
}

func prSendWords(it core.ApprovalItem) string {
	off := core.PRSendOffOf(it)
	var lines []string
	for _, x := range core.PRSendItemsOf(it) {
		state := "ticked"
		if slices.Contains(off, x.Key) {
			state = "left out"
		}
		line := "- " + x.Label
		if x.Note != "" {
			line += " (" + x.Note + ")"
		}
		lines = append(lines, line+": "+state)
	}
	when := "when its turn ends"
	if it.Param(core.ParamPRSendWhen) == "now" {
		when = "now, during its turn"
	}
	return fmt.Sprintf("\nIts items, by the names leave_out takes (the user may untick them on the card):\n%s\nTyped %s, once the user approves.", strings.Join(lines, "\n"), when)
}

func (a *App) prSendCommands(it core.ApprovalItem, now time.Time) []core.Command {
	agent := core.ID(it.Param("agent"))
	q := core.QueuePrompt{AgentID: agent, Text: it.Param("text"), At: now, Now: it.Param(core.ParamPRSendWhen) == "now", ByOthers: true, Bentos: true}
	wt := core.ID(it.Param(core.ParamPRSendWorktree))
	need, ok := a.State.PRNeedAsIs(wt)
	if !ok || strconv.Itoa(need.Number) != it.Param(core.ParamPRSendNumber) {
		return []core.Command{q}
	}
	q.PR = need.Number
	return []core.Command{q, core.HandlePR{WorktreeID: wt, Sent: true, To: agent}}
}
