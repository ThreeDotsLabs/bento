package core

import (
	"encoding/json"
	"slices"
)

const KindMark ApprovalKind = "mark"

const (
	MarkParamAction    = "action"
	MarkParamAgents    = "agents"
	MarkParamPRs       = "pull_requests"
	MarkParamWorktrees = "worktrees"
	MarkParamHistory   = "history"
	MarkParamHides     = "hides"
)

const (
	MarkWordRead         = "read"
	MarkWordUnread       = "unread"
	MarkWordMute         = "mute"
	MarkWordUnmute       = "unmute"
	MarkWordDismiss      = "dismiss"
	MarkWordDone         = "done"
	MarkWordDoneAll      = "done_all"
	MarkWordSuggest      = "suggest"
	MarkWordDontSuggest  = "dont_suggest"
	MarkWordClearEarlier = "clear_earlier"
)

var MarkWords = []string{MarkWordRead, MarkWordUnread, MarkWordMute, MarkWordUnmute, MarkWordDismiss, MarkWordDone, MarkWordDoneAll, MarkWordSuggest, MarkWordDontSuggest, MarkWordClearEarlier}

type MarkedPR struct {
	PR    PRKey    `json:"pr"`
	Items []string `json:"items,omitempty"`
}

func MarkAgents(it ApprovalItem) []ID { return jsonIDs(it.Param(MarkParamAgents)) }

func MarkWorktrees(it ApprovalItem) []ID { return jsonIDs(it.Param(MarkParamWorktrees)) }

func MarkHistory(it ApprovalItem) []ID { return jsonIDs(it.Param(MarkParamHistory)) }

func MarkPRs(it ApprovalItem) []MarkedPR {
	var out []MarkedPR
	_ = json.Unmarshal([]byte(it.Param(MarkParamPRs)), &out)
	return out
}

func jsonIDs(s string) []ID {
	var out []ID
	_ = json.Unmarshal([]byte(s), &out)
	return out
}

type ReadPRItems struct {
	PR    PRKey
	Items []string
}

type MarkUndo struct {
	News    []PRNews
	Results []AgentResult
	Unread  []ID
	Mute    []MutePR
	Handled []UnhandlePR
	Suggest []SetPRSuggestOff
	History []HistoryEntry
}

type UndoMark struct{ Undo MarkUndo }

func (ReadPRItems) isCommand() {}
func (UndoMark) isCommand()    {}

func (a *applier) applyMark(cmd Command) error {
	switch c := cmd.(type) {
	case ReadPRItems:
		news, ok := a.s.NewsOf(c.PR)
		if !ok {
			return nil
		}
		keep := 0
		for _, item := range news.Items {
			if !slices.Contains(c.Items, item) {
				keep++
			}
		}
		if keep == 0 || len(c.Items) == 0 {
			a.readPR(c.PR)
			return nil
		}
		for i := range a.s.PRNews {
			n := &a.s.PRNews[i]
			if n.PR != c.PR {
				continue
			}
			var items []string
			var kinds []NewsKind
			for j, item := range n.Items {
				if slices.Contains(c.Items, item) {
					continue
				}
				items = append(items, item)
				if j < len(n.Kinds) {
					kinds = append(kinds, n.Kinds[j])
				}
			}
			n.Items, n.Kinds = items, kinds
		}
		a.emit(PRNewsChanged{})
		return nil
	case UndoMark:
		u := c.Undo
		for _, was := range u.News {
			if i := slices.IndexFunc(a.s.PRNews, func(n PRNews) bool { return n.PR == was.PR }); i >= 0 {
				n := &a.s.PRNews[i]
				for j, item := range was.Items {
					if !slices.Contains(n.Items, item) && len(n.Items) < PRNewsMax {
						n.Items = append(n.Items, item)
						if j < len(was.Kinds) && len(n.Kinds) == len(n.Items)-1 {
							n.Kinds = append(n.Kinds, was.Kinds[j])
						}
					}
				}
				if was.From.Before(n.From) {
					n.From = was.From
				}
				continue
			}
			a.s.PRNews = append(a.s.PRNews, was)
		}
		if len(u.News) > 0 {
			a.emit(PRNewsChanged{})
		}
		if len(u.Results) > 0 {
			if err := a.apply(RestoreResults{Results: u.Results}); err != nil {
				return err
			}
		}
		for _, id := range u.Unread {
			if ag := a.s.agent(id); ag != nil && ag.Status == Done {
				a.doneWith(ag)
			}
		}
		for _, m := range u.Mute {
			_ = a.apply(m)
		}
		for _, h := range u.Handled {
			if _, w := a.s.worktree(h.WorktreeID); w != nil {
				_ = a.apply(h)
			}
		}
		for _, sg := range u.Suggest {
			if _, w := a.s.worktree(sg.WorktreeID); w != nil {
				_ = a.apply(sg)
			}
		}
		if len(u.History) > 0 {
			for _, e := range u.History {
				if !slices.ContainsFunc(a.s.History, func(h HistoryEntry) bool { return h.ID == e.ID }) {
					a.s.History = append(a.s.History, e)
				}
			}
			slices.SortStableFunc(a.s.History, func(x, y HistoryEntry) int { return y.At.Compare(x.At) })
			a.emit(HistoryChanged{})
		}
		return nil
	}
	return ErrUnknownCommand
}
