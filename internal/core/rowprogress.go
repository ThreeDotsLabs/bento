package core

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

type RowProgress struct {
	Doing          string
	Step           string
	Percent        int
	Done, Total    int
	Line, Output   string
	Note           string
	Started, Ended time.Time
	Cancel         Command
	Cancelling     bool
	NoCancel       string
	EndsFirst      bool
	Waits          []StepWait
	Run            *NoticeProgress
}

func (p RowProgress) Said(now time.Time) string {
	if waits := ShownWaits(p.Waits, now); len(waits) > 0 {
		what, clock := WaitWords(waits[0], now)
		return what + " · " + clock
	}
	if p.Run == nil || !p.Run.Running || p.Run.Started.IsZero() || now.Sub(p.Run.Started) < WaitShownAfter {
		return ""
	}
	st, ok := p.Run.Current()
	if !ok {
		return ""
	}
	parts := []string{st.Name, waitClock(st.Took(now))}
	if l := strings.TrimSpace(st.Line); l != "" {
		parts = append(parts, l)
	}
	return strings.Join(parts, " · ")
}

func (p RowProgress) RunShown(now time.Time) bool {
	return p.Run != nil && !p.Run.Started.IsZero() && now.Sub(p.Run.Started) >= WaitShownAfter
}

func (p RowProgress) Words() string {
	if p.Step == "" {
		return p.Line
	}
	w := p.Step
	if p.Percent > 0 {
		w += " " + strconv.Itoa(p.Percent) + "%"
	}
	if p.Total > 0 {
		w += " · " + Thousands(p.Done) + " of " + Thousands(p.Total)
	}
	return w
}

const CancelAfter = 10 * time.Second

type SetRowProgress struct {
	CardID, ItemID ID
	Progress       RowProgress
}

type CancelRow struct {
	CardID, ItemID ID
	At             time.Time
}

type RowCancelRequested struct{ CardID, ItemID ID }

func (SetRowProgress) isCommand()   {}
func (CancelRow) isCommand()        {}
func (RowCancelRequested) isEvent() {}

func (a *applier) applyRowProgress(cmd Command) error {
	switch c := cmd.(type) {
	case SetRowProgress:
		if it := a.runningItem(c.CardID, c.ItemID); it != nil {
			p := c.Progress
			if it.Progress != nil && it.Progress.Cancelling {
				p.Cancelling = true
			}
			it.Progress = &p
		}
		return nil
	case CancelRow:
		card := a.s.card(c.CardID)
		if card == nil {
			return NotFoundError{"approval card", c.CardID}
		}
		it := a.runningItem(c.CardID, c.ItemID)
		if it == nil {
			return ValidationError{"that row isn't running"}
		}
		if it.Progress == nil || it.Progress.Cancel == nil {
			card.StopAfter = it.ID
			a.emit(ApprovalsChanged{card.ID})
			return nil
		}
		if it.Progress.Cancelling {
			return nil
		}
		p := *it.Progress
		p.Cancelling = true
		it.Progress = &p
		a.emit(ApprovalsChanged{card.ID})
		a.emit(RowCancelRequested{CardID: card.ID, ItemID: it.ID})
		return nil
	}
	return ErrUnknownCommand
}

func (a *applier) runningItem(cardID, itemID ID) *ApprovalItem {
	card := a.s.card(cardID)
	if card == nil || !card.Running() {
		return nil
	}
	for i := range card.Items {
		if it := &card.Items[i]; it.ID == itemID && it.Result == ResultRunning {
			return it
		}
	}
	return nil
}

func (s *State) RowNow(card ApprovalCard, it ApprovalItem) (RowProgress, bool) {
	if it.Result != ResultRunning {
		return RowProgress{}, false
	}
	began := func(p RowProgress) RowProgress {
		if p.Started.IsZero() {
			p.Started = it.Began
		}
		return p
	}
	if it.Progress != nil {
		return began(*it.Progress), true
	}
	if p, ok := s.commitOf(it); ok {
		return began(p), true
	}
	for _, n := range s.Notices {
		p := n.Progress
		if p == nil || !p.Running {
			continue
		}
		if n.Row == it.ID || s.noticeFollows(card, it, n) {
			return began(noticeRowProgress(n)), true
		}
	}
	if it.Kind == KindCreateWorktree {
		p, ok := s.agentStartOf(card, it)
		return began(p), ok
	}
	return RowProgress{Started: it.Began}, true
}

func (s *State) commitOf(it ApprovalItem) (RowProgress, bool) {
	if it.Kind != KindCommit || it.Step == nil {
		return RowProgress{}, false
	}
	_, wt := s.worktree(it.Step.Worktree)
	if wt == nil || !wt.Changes.Committing() {
		return RowProgress{}, false
	}
	run := wt.Changes.Run
	out := RowProgress{Doing: "Committing", Started: run.Started, Run: run}
	if st, ok := run.Current(); ok {
		out.Step, out.Line = st.Name, strings.TrimSpace(st.Line)
	}
	if out.Step == out.Line {
		out.Line = ""
	}
	return out, true
}

func (s *State) NoticeRow(n Notice) (ApprovalCard, ApprovalItem, bool) {
	for _, card := range s.Approvals {
		for _, it := range card.Items {
			if n.Row != "" && n.Row == it.ID || card.Running() && it.Result == ResultRunning && s.noticeFollows(card, it, n) {
				return card, it, true
			}
		}
	}
	return ApprovalCard{}, ApprovalItem{}, false
}

func (c ApprovalCard) AfterWhat(it ApprovalItem) string {
	for _, n := range it.Needs {
		if n.Met {
			continue
		}
		if j := c.itemByRef(n.Ref); j >= 0 && !c.Items[j].Result.Ended() {
			return "after " + RowNoun(c.Items[j])
		}
	}
	if row, _, _, ok := c.Applying(); ok {
		return "after " + RowNoun(row)
	}
	return "waits its turn"
}

func (s *State) noticeFollows(card ApprovalCard, it ApprovalItem, n Notice) bool {
	switch {
	case it.Kind == KindPush && it.Step != nil:
		return n.Kind == PushKind && n.WorktreeID == it.Step.Worktree
	case it.Kind == KindCreateWorktree:
		space, branch := card.rowSpace(it), strings.TrimSpace(it.Param("branch"))
		return n.Kind == CreateKind && space != "" && n.SpaceID == space && n.Branch == branch
	case it.Kind == KindMoveChanges:
		return n.Kind == MoveKind && n.WorktreeID != "" && n.WorktreeID == ID(it.Param("worktree"))
	case it.Kind == KindRemoveWorktree:
		sp, _ := s.worktree(ID(it.Param("worktree")))
		return n.Kind == RemoveKind && sp != nil && n.SpaceID == sp.ID
	}
	return false
}

func noticeRowProgress(n Notice) RowProgress {
	p := n.Progress
	out := RowProgress{Doing: n.Title, Line: strings.TrimSpace(p.Line), Output: p.Output, Percent: p.Percent, Started: p.Started, Cancel: p.Cancel}
	if p.WaitsForYou() {
		out.Started = time.Time{}
	}
	if st, ok := p.Current(); ok {
		out.Step, out.Line = st.Name, cmpOr(strings.TrimSpace(st.Line), out.Line)
		if st.Kind == PushStepBring && st.Line != "" {
			out.Step += " · " + st.Line
		}
		if st.Percent > 0 {
			out.Percent = st.Percent
		}
	}
	if out.Step == out.Line {
		out.Line = ""
	}
	return out
}

func (s *State) agentStartOf(card ApprovalCard, it ApprovalItem) (RowProgress, bool) {
	name := cmpOr(it.Param(ParamAgentName), string(AgentClaude))
	branch := strings.TrimSpace(it.Param("branch"))
	sp, ok := s.Space(card.rowSpace(it))
	if !ok {
		return RowProgress{Doing: "Creating " + branch}, true
	}
	out := RowProgress{Doing: "Creating " + branch}
	for i := range sp.Worktrees {
		wt := &sp.Worktrees[i]
		if wt.Branch != branch {
			continue
		}
		out.Doing = "Starting " + name + " in " + branch
		for i := range wt.Tabs {
			t := &wt.Tabs[i]
			for i := range t.Panes {
				p := &t.Panes[i]
				if p.Kind != PaneAgent || !p.Starting.Active() {
					continue
				}
				out.Started = p.Starting.Began
				if st, ok := p.Starting.Now(); ok {
					out.Step = st.Name
				}
				return out, true
			}
		}
	}
	return out, true
}

func (c ApprovalCard) rowSpace(it ApprovalItem) ID {
	if sp := it.Param("space"); sp != "" {
		return ID(sp)
	}
	for i := range c.Items {
		if c.Items[i].ID == it.ID {
			return ID(c.inputs(i)["space"])
		}
	}
	return ""
}

func RowNoun(it ApprovalItem) string {
	switch it.Kind {
	case KindUseSpace:
		if p, _ := ParseUsePick(it.Param(UseParamPick)); p.Clone {
			return "the clone"
		}
		return "the space"
	case KindAddRemote:
		return "the remote"
	case KindCreateWorktree:
		if InWorktree(it) {
			return cmpOr(it.Param(ParamAgentName), string(AgentClaude)) + "'s start"
		}
		return "the worktree"
	case KindNewBranch:
		return "the new branch"
	case KindCommit:
		return "the commit"
	case KindPush:
		return "the push"
	case KindPull:
		return "the pull"
	case KindOpenPR:
		return "the " + it.PRWords().PR()
	}
	return it.Title
}

func (c ApprovalCard) StoppedAt() (n, of int, ok bool) {
	_, n, of, ok = c.Stopped()
	return n, of, ok
}

func (c ApprovalCard) Stopped() (row ApprovalItem, n, of int, ok bool) {
	after := c.State == CardDone && c.StopAfter != "" && slices.ContainsFunc(c.Items, func(it ApprovalItem) bool {
		return it.Result == ResultNotRun && strings.HasPrefix(it.Error, "not run: you cancelled after ")
	})
	for _, it := range c.Items {
		if it.Result == ResultRejected || !it.Listed() {
			continue
		}
		of++
		if it.Result == ResultCancelled || after && it.ID == c.StopAfter {
			row, n, ok = it, of, true
		}
	}
	return row, n, of, ok
}

func Thousands(n int) string {
	s := strconv.Itoa(n)
	if n < 0 || len(s) <= 3 {
		return s
	}
	var b strings.Builder
	head := len(s) % 3
	b.WriteString(s[:head])
	for i := head; i < len(s); i += 3 {
		if b.Len() > 0 {
			b.WriteByte(',')
		}
		b.WriteString(s[i : i+3])
	}
	return b.String()
}

func StepTime(d time.Duration) string {
	switch {
	case d < 10*time.Second:
		return fmt.Sprintf("%.1f s", d.Seconds())
	case d < time.Minute:
		return fmt.Sprintf("%d s", int(d.Seconds()))
	}
	return fmt.Sprintf("%d min %02d s", int(d.Minutes()), int(d.Seconds())%60)
}
