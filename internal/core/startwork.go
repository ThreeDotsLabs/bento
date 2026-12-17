package core

import (
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
)

const CallerStart ID = "start"

const (
	ParamLink       = "link"
	ParamIssueState = "issue_state"
	ParamIssueKind  = "issue_kind"
	ParamChecked    = "checked"
	ParamSignedIn   = "signed_in"
	ParamReads      = "reads"
	ParamCameFrom   = "came_from"
	ParamAgentName  = "agent_name"
	ParamPRNeedsIn  = "pr_needs_in"
	ParamPRNeeds    = "pr_needs"
)

const (
	UseParamGuard       = "guard"
	UseParamGuardFiles  = "guard_files"
	UseParamGuardRef    = "guard_ref"
	UseParamGuardAt     = "guard_at"
	UseParamGuardPick   = "guard_pick"
	UseParamGuardUnread = "guard_unread"
)

func (it ApprovalItem) GuardFilePage(file string) string {
	if at := it.Param(UseParamGuardAt); at != "" {
		return at + file
	}
	return "https://github.com/" + it.Param(UseParamRepo) + "/blob/" + cmpOr(it.Param(UseParamGuardRef), "HEAD") + "/" + file
}

func GuardUnreadWords(why string) string {
	why = strings.TrimRight(strings.TrimSpace(why), ".")
	return "Its .bento/space.yml could not be read before cloning. " + upperFirst(why) + "."
}

const GuardUnreadAsks = "After the clone, what it sets that reaches your Mac waits for your answer."

func HeldUnreadWhy(why string) string {
	return strings.TrimSuffix(lowerFirst(GuardUnreadWords(why)), ".")
}

const (
	GuardIts   = "its"
	GuardPlain = "plain"
)

const (
	StartPickWhere = "Pick Where to Work"
	StartPickGuard = "Pick How claude Starts"
)

type StartLoad struct {
	Link  string
	Ref   string
	Since time.Time
	Err   string
}

type StartWorkFrom struct {
	Link string
	At   time.Time
}

type StartWorkStaged struct {
	Link  string
	Items []ApprovalItem
	Err   string
	Again bool
	At    time.Time
}

type CancelStartWork struct{ At time.Time }

type RecheckStartWork struct{ CardID ID }

type StartWorkRequested struct{ Link string }

type StartWorkRecheckRequested struct{ CardID ID }

func (StartWorkFrom) isCommand()           {}
func (StartWorkStaged) isCommand()         {}
func (CancelStartWork) isCommand()         {}
func (RecheckStartWork) isCommand()        {}
func (StartWorkRequested) isEvent()        {}
func (StartWorkRecheckRequested) isEvent() {}

func (a *applier) applyStartWork(cmd Command) error {
	switch c := cmd.(type) {
	case StartWorkFrom:
		ref, ok := IssueRefOf(c.Link)
		if !ok {
			return ValidationError{"not a link to an issue or pull/merge request: " + strings.TrimSpace(c.Link)}
		}
		a.withdrawStart(c.At)
		a.s.StartLoad = &StartLoad{Link: strings.TrimSpace(c.Link), Ref: ref, Since: c.At}
		a.emit(StartWorkRequested{Link: strings.TrimSpace(c.Link)})
		a.emit(ApprovalsChanged{})
		return nil
	case StartWorkStaged:
		if c.Again {
			card, ok := a.s.ProposalOf(CallerStart)
			if !ok || !card.Open() || len(c.Items) == 0 {
				return nil
			}
			return a.stageApproval(StageApproval{Caller: CallerStart, Items: c.Items, At: c.At})
		}
		if a.s.StartLoad == nil || a.s.StartLoad.Link != strings.TrimSpace(c.Link) {
			return nil
		}
		if c.Err != "" || len(c.Items) == 0 {
			a.s.StartLoad.Err = cmpOr(c.Err, "bento found nothing to start from")
			a.emit(ApprovalsChanged{})
			return nil
		}
		a.s.StartLoad = nil
		if err := a.stageApproval(StageApproval{Caller: CallerStart, CallerName: "Start Work", Items: c.Items, At: c.At}); err != nil {
			return err
		}
		if card := a.s.card(a.newestCardOf(CallerStart)); card != nil {
			card.Waiting, card.WaitingSince, card.Large = true, c.At, true
		}
		return nil
	case CancelStartWork:
		a.s.StartLoad = nil
		a.withdrawStart(c.At)
		a.emit(ApprovalsChanged{})
		return nil
	case RecheckStartWork:
		card := a.s.card(c.CardID)
		if card == nil {
			return NotFoundError{"card", c.CardID}
		}
		checked := slices.ContainsFunc(card.Items, func(it ApprovalItem) bool {
			return it.Kind == KindCreateWorktree && it.Param(ParamChecked) != ""
		})
		if !checked || !card.Open() {
			return ValidationError{"only an open card with a worktree row's checks is checked again"}
		}
		a.emit(StartWorkRecheckRequested{CardID: c.CardID})
		return nil
	}
	return ErrUnknownCommand
}

func (a *applier) withdrawStart(at time.Time) {
	for i := range a.s.Approvals {
		if card := &a.s.Approvals[i]; card.Caller == CallerStart && card.Open() {
			card.State, card.Decided, card.Note = CardWithdrawn, at, "closed"
			a.emit(ApprovalsChanged{card.ID})
		}
	}
}

func (a *applier) newestCardOf(caller ID) ID {
	c, _ := a.s.ProposalOf(caller)
	return c.ID
}

func cmpOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func (c ApprovalCard) StartRow() (ApprovalItem, bool) {
	var row ApprovalItem
	n := 0
	for _, it := range c.Items {
		switch it.Kind {
		case KindCreateWorktree:
			if NoAgent(it) {
				return ApprovalItem{}, false
			}
			n++
			row = it
		case KindUseSpace, KindAddRemote:
		default:
			return ApprovalItem{}, false
		}
	}
	if n != 1 || row.Param("issue") == "" && row.Param("pull_request") == "" && row.Param(ParamLink) == "" {
		return ApprovalItem{}, false
	}
	return row, true
}

func (c ApprovalCard) UseRow() (ApprovalItem, bool) {
	i := slices.IndexFunc(c.Items, func(it ApprovalItem) bool { return it.Kind == KindUseSpace })
	if i < 0 {
		return ApprovalItem{}, false
	}
	return c.Items[i], true
}

func (it ApprovalItem) StartNumber() string {
	if n := it.Param("pull_request"); n != "" {
		return "#" + n
	}
	for _, s := range []string{it.Param(ParamLink), it.Param("issue")} {
		if ref, ok := IssueRefOf(s); ok {
			_, n, _ := strings.Cut(ref, "#")
			return "#" + n
		}
		if _, n, ok := strings.Cut(s, "#"); ok && n != "" {
			return "#" + n
		}
	}
	return ""
}

func (c ApprovalCard) startActionLabel(row ApprovalItem) string {
	agent := cmpOr(row.Param(ParamAgentName), string(AgentClaude))
	if use, ok := c.UseRow(); ok {
		if o, ok := use.PickedOption(); ok && o.Agent != "" {
			agent = o.Agent
		}
	}
	var first []string
	for _, it := range c.Items {
		if it.Off || it.Result == ResultDone {
			continue
		}
		switch it.Kind {
		case KindUseSpace:
			switch it.Problem {
			case StartPickWhere, StartPickGuard:
				return it.Problem
			}
			if v := UseVerb(it.Param(UseParamPick)); v != "" {
				first = append(first, v)
			}
		case KindAddRemote:
			first = append(first, "Add Remote")
		}
	}
	if len(first) == 0 {
		if n := row.StartNumber(); n != "" {
			return "Start " + agent + " on " + n
		}
		return "Start " + agent
	}
	return strings.Join(first, ", ") + " and Start " + agent
}

func IssueRefOf(link string) (string, bool) {
	s := strings.TrimSpace(link)
	for _, p := range []string{"https://", "http://"} {
		s = strings.TrimPrefix(s, p)
	}
	s = strings.TrimPrefix(s, "www.")
	if ref, ok := gitLabRefOf(s); ok {
		return ref, true
	}
	rest, ok := strings.CutPrefix(s, "github.com/")
	if !ok {
		return "", false
	}
	rest, _, _ = strings.Cut(rest, "#")
	rest, _, _ = strings.Cut(rest, "?")
	parts := strings.Split(strings.Trim(rest, "/"), "/")
	if len(parts) < 4 || parts[0] == "" || parts[1] == "" || parts[2] != "issues" && parts[2] != "pull" {
		return "", false
	}
	if n, err := strconv.Atoi(parts[3]); err != nil || n <= 0 {
		return "", false
	}
	return parts[0] + "/" + parts[1] + "#" + parts[3], true
}

func StartBranch(number int, title string) string {
	branch := "fix-" + strconv.Itoa(number)
	var words []string
	for _, w := range strings.FieldsFunc(strings.ToLower(title), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
		if branchStopWords[w] || !isASCII(w) {
			continue
		}
		words = append(words, w)
		if len(words) == 3 {
			break
		}
	}
	if len(words) > 0 {
		branch += "-" + strings.Join(words, "-")
	}
	return branch
}

var branchStopWords = map[string]bool{"a": true, "an": true, "the": true, "in": true, "of": true, "on": true, "to": true, "for": true, "and": true, "or": true, "with": true, "is": true, "it": true, "at": true, "by": true}

func isASCII(s string) bool {
	for _, r := range s {
		if r > unicode.MaxASCII {
			return false
		}
	}
	return true
}

func (s *State) CameFrom(ref string, pull bool) (Space, Worktree, bool) {
	repo, num, _ := strings.Cut(ref, "#")
	n, _ := strconv.Atoi(num)
	for i := range s.Spaces {
		sp := &s.Spaces[i]
		for i := range sp.Worktrees {
			wt := &sp.Worktrees[i]
			switch {
			case wt.Removing:
			case !pull && strings.EqualFold(wt.Issue, ref):
				return *sp, *wt, true
			case pull && wt.From != nil && wt.From.Number == n && strings.EqualFold(wt.From.Repo, repo):
				return *sp, *wt, true
			}
		}
	}
	return Space{}, Worktree{}, false
}

func gitLabRefOf(s string) (string, bool) {
	s, _, _ = strings.Cut(s, "#")
	s, _, _ = strings.Cut(s, "?")
	repo, page, ok := strings.Cut(strings.Trim(s, "/"), "/-/")
	host, path, _ := strings.Cut(repo, "/")
	if !ok || !strings.Contains(host, ".") || !strings.Contains(path, "/") {
		return "", false
	}
	parts := strings.Split(page, "/")
	if len(parts) < 2 {
		return "", false
	}
	if n, err := strconv.Atoi(parts[1]); err != nil || n <= 0 {
		return "", false
	}
	switch parts[0] {
	case "merge_requests":
		return strings.ToLower(host) + "/" + path + "!" + parts[1], true
	case "issues", "work_items":
		return strings.ToLower(host) + "/" + path + "#" + parts[1], true
	}
	return "", false
}
