package core

import (
	"fmt"
	"hash/fnv"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

var neverSkip = map[ApprovalKind]string{
	KindNewBranch: "a new branch is never skipped: the commits after it would land on the branch it leaves",
	KindCommit:    "a commit is never skipped: a push or a reply after it may send or name it",
	KindPush:      "a push is never skipped: what comes after it may count on it",
}

func SkipSafe(k ApprovalKind) (bool, string) {
	if why, ok := neverSkip[k]; ok {
		return false, why
	}
	return true, ""
}

func (c ApprovalCard) CanSkip(id ID) (bool, string) {
	i := slices.IndexFunc(c.Items, func(it ApprovalItem) bool { return it.ID == id })
	if i < 0 {
		return false, "the row is gone"
	}
	it := c.Items[i]
	if c.State != CardDone || it.Result != ResultFailed {
		return false, "only a failed row of a stopped card is skipped"
	}
	var builds []string
	picked := false
	for _, after := range c.Items[i+1:] {
		if after.LeavesOpen() {
			continue
		}
		picked = true
		if slices.ContainsFunc(after.Needs, func(n RowNeed) bool { return n.Ref == it.RefOf() }) {
			builds = append(builds, after.Title)
		}
	}
	if len(builds) > 0 {
		verb := " builds on "
		if len(builds) > 1 {
			verb = " build on "
		}
		return false, andList(builds) + verb + RowNoun(it)
	}
	if ok, why := SkipSafe(it.Kind); !ok {
		return false, why
	}
	if !picked {
		return false, SkipLeadsNowhere
	}
	return true, ""
}

const SkipLeadsNowhere = "nothing is left to go on with"

func afterNeeds(card *ApprovalCard, items []ApprovalItem) error {
	for i := range items {
		for _, ref := range items[i].After {
			named := func(o ApprovalItem) bool { return o.CallerRef() == ref }
			var o ApprovalItem
			if card == nil {
				return ValidationError{ref + " is not a row of your card: you have no open card, so stage the step it runs after first"}
			}
			if j := slices.IndexFunc(card.Next, named); j >= 0 {
				o = card.Next[j]
			} else if j := slices.IndexFunc(card.Items, named); j >= 0 {
				o = card.Items[j]
			} else {
				return ValidationError{ref + " is not a row of your card: get_card lists its rows and their refs"}
			}
			if !slices.ContainsFunc(items[i].Needs, func(n RowNeed) bool { return n.Ref == o.RefOf() }) {
				items[i].Needs = append(items[i].Needs, RowNeed{Ref: o.RefOf(), Why: "after " + ref})
			}
		}
		items[i].After = nil
	}
	return nil
}

func StepMark(n int) string {
	if n >= 1 && n <= 9 {
		return string(rune('①' + n - 1))
	}
	return "(" + strconv.Itoa(n) + ")"
}

func (s *State) upgradeMergeNeeds() {
	for ci := range s.Approvals {
		card := &s.Approvals[ci]
		if card.itemByRef(RefPush) < 0 {
			continue
		}
		for i := range card.Items {
			it := &card.Items[i]
			if it.Kind == KindMergeOn && !slices.ContainsFunc(it.Needs, func(n RowNeed) bool { return n.Ref == RefPush }) {
				it.Needs = append(it.Needs, RowNeed{Ref: RefPush, Met: true})
			}
		}
	}
}

func (c *ApprovalCard) itemIndex(id ID) int {
	if id == "" {
		return -1
	}
	return slices.IndexFunc(c.Items, func(it ApprovalItem) bool { return it.ID == id })
}

func StepWord(it ApprovalItem) string {
	switch it.Kind {
	case KindNewBranch:
		return "New Branch"
	case KindCommit:
		return "Commit"
	case KindPush:
		return "Push"
	case KindPull:
		return "Pull"
	case KindOpenPR:
		return "Open " + it.PRWords().Short()
	case KindMergeOn, KindMergePR:
		return "Merge"
	case KindShipReply, KindReply:
		return "Reply"
	case KindComment:
		return "Comment"
	case KindRequestReview:
		return "Re-request review"
	}
	l := it.Kind.Label()
	return strings.ToUpper(l[:1]) + l[1:]
}

func (c ApprovalCard) StopWords(n int) string { return c.stopWords(n, true) }

func (c ApprovalCard) StopWhere(n int) string { return c.stopWords(n, false) }

func (c ApprovalCard) stopWords(n int, why bool) string {
	f, ok := c.Failed()
	if !ok {
		return ""
	}
	done, notRun := c.agentsCommits(), 0
	for _, it := range c.Items {
		if !it.Counts() {
			continue
		}
		switch it.Result {
		case ResultDone:
			done++
		case ResultNotRun, ResultPending:
			notRun++
		}
	}
	if f.Item.Step != nil && f.Item.Step.RunMoved != nil {
		t := f.Item.Step.Target.Remote + "/" + f.Item.Step.Target.Branch
		s := fmt.Sprintf("Stopped at %s %s: %s moved during the run. ", StepMark(n), StepWord(f.Item), t)
		if m := f.Item.Step.RunMoved; m.Verdict == PullConflicts {
			return s + "git expects conflicts in " + strings.Join(m.Files, ", ") + ": the agent heard them."
		}
		return s + "bento checks whether a pull is clean."
	}
	where := "Stopped at " + StepMark(n) + " " + StepWord(f.Item)
	if why {
		where += ": " + strings.TrimSuffix(withoutQuote(f.Item.Error), ".")
	}
	if done == 0 && notRun == 0 {
		return where + "."
	}
	s := fmt.Sprintf("%s. %d done", where, done)
	if notRun > 0 {
		s += fmt.Sprintf(", %d not run", notRun)
	}
	return s + "."
}

var programSaid = regexp.MustCompile(`\. \S+ said: `)

func withoutQuote(s string) string {
	at := programSaid.FindStringIndex(s)
	if at == nil || !strings.Contains(s[:at[0]], ": ") {
		return s
	}
	return s[:at[0]]
}

type StepOpened struct {
	CardID, ItemID ID
}

func (StepOpened) isCommand() {}

func StepSeenKey(it ApprovalItem) string {
	one := func(parts ...string) uint64 {
		h := fnv.New64a()
		for _, p := range parts {
			_, _ = io.WriteString(h, p)
			_, _ = h.Write([]byte{0})
		}
		return h.Sum64()
	}
	sum := one(string(it.Kind), it.Title)
	for k, v := range it.Params {
		if it.Kind == KindCommit && strings.HasPrefix(k, RewordKey("")) {
			continue
		}
		sum += one(k, v)
	}
	if it.Kind == KindCommit && it.Step != nil {
		sum += one(WasMessage, it.Step.Message)
		for _, f := range it.Step.Files {
			sum += one(WasFiles, f)
		}
	}
	return strconv.FormatUint(sum, 36)
}

func (it ApprovalItem) StepSeen() bool { return it.Seen != "" && it.Seen == StepSeenKey(it) }

func (a *applier) stepOpened(c StepOpened) error {
	card := a.s.card(c.CardID)
	if card == nil {
		return NotFoundError{"approval card", c.CardID}
	}
	i := card.itemIndex(c.ItemID)
	if i < 0 {
		return NotFoundError{"approval item", c.ItemID}
	}
	it := &card.Items[i]
	if key := StepSeenKey(*it); it.Seen != key {
		it.Seen = key
		a.emit(ApprovalsChanged{card.ID})
	}
	return nil
}

func ShipTabTitleOf(card ApprovalCard, branch string) string {
	if card.CommitsOnly() {
		return "Commit: " + branch
	}
	return ShipTabTitle(branch)
}

func (c ApprovalCard) CommitsOnly() bool {
	commits := false
	for _, it := range c.Items {
		switch it.Kind {
		case KindCommit:
			commits = true
		case KindPush:
			if it.Cannot == "" {
				return false
			}
		}
	}
	return commits
}

func (c ApprovalCard) ShipWord() string {
	if c.CommitsOnly() {
		return "commit"
	}
	return "ship"
}

func asLanded(items []ApprovalItem) []landing {
	out := make([]landing, len(items))
	for i, it := range items {
		out[i] = landing{it: it}
	}
	return out
}

func stepNeeds(items, others []ApprovalItem) {
	all := append(slices.Clone(items), others...)
	for i := range items {
		it := &items[i]
		switch {
		case it.Kind == KindPush && it.Step != nil:
			own := slices.ContainsFunc(it.Step.Commits, func(c ShipCommit) bool { return !c.Pushed })
			for _, c := range all {
				if c.Kind != KindCommit || c.Step == nil || c.Step.Worktree != it.Step.Worktree || c.ID == it.ID {
					continue
				}
				addNeed(it, RowNeed{Ref: c.RefOf(), Met: own, Why: "it sends what " + c.Title + " commits"})
			}
		case it.TeamCommit():
			for _, o := range all {
				if ch, ok := SettingChangeOf(o); ok && ch.Side == SideTeam && ch.SpaceID == it.Step.Team.Space && o.ID != it.ID {
					addNeed(it, RowNeed{Ref: o.RefOf(), Why: "it commits that change"})
				}
			}
		case postKind(it.Kind) && strings.Contains(postText(*it), "<sha>"):
			for _, p := range all {
				if p.Kind == KindPush {
					addNeed(it, RowNeed{Ref: p.RefOf(), Why: "it posts <sha>"})
					break
				}
			}
		case ContinueGoes(*it):
			for _, c := range all {
				if c.ID != it.ID && Continues(c) && !ContinueGoes(c) {
					addNeed(it, RowNeed{Ref: c.RefOf(), Met: true, Why: "a copy forks your conversation before you go: your tab closes once you run there"})
				}
			}
		}
	}
}

func addNeed(it *ApprovalItem, n RowNeed) {
	for i := range it.Needs {
		if it.Needs[i].Ref == n.Ref {
			return
		}
	}
	it.Needs = append(slices.Clone(it.Needs), n)
}

func postText(it ApprovalItem) string {
	var b strings.Builder
	for k, v := range it.Params {
		if k == "body" || strings.HasSuffix(k, ".body") {
			b.WriteString(v)
			b.WriteByte('\n')
		}
	}
	return b.String()
}

type SetShipLeftOut struct {
	CardID ID
	Files  []LeftOutFile
}

func (SetShipLeftOut) isCommand() {}

func (a *applier) setShipLeftOut(c SetShipLeftOut) error {
	card := a.s.card(c.CardID)
	if card == nil {
		return NotFoundError{"approval card", c.CardID}
	}
	files := c.Files
	if files == nil {
		files = []LeftOutFile{}
	}
	card.LeaveOut = files
	a.emit(ApprovalsChanged{card.ID})
	return nil
}

func (c ApprovalCard) UncommittedAfter(id ID, files []string) (left []string, after int) {
	i := c.itemIndex(id)
	if i < 0 {
		return files, 0
	}
	wt := ID(c.Items[i].Param("worktree"))
	committed := map[string]bool{}
	for _, it := range c.Items[:i] {
		if it.Kind != KindCommit || it.Off || it.Step == nil || it.Result == ResultDone || it.Step.Worktree != wt {
			continue
		}
		d := it.CommitDraft()
		for _, p := range it.Step.Files {
			if d.Ticked(p, false) {
				committed[p] = true
			}
		}
		after = c.StepNumber(it.ID)
	}
	if after == 0 {
		return files, 0
	}
	for _, p := range files {
		if !committed[p] {
			left = append(left, p)
		}
	}
	return left, after
}

func UncommittedWords(left []string, after int) string {
	names := strings.Join(left, ", ")
	if len(left) > 3 {
		names = strings.Join(left[:3], ", ") + " and " + strconv.Itoa(len(left)-3) + " more " + plural(len(left)-3, "file")
	}
	switch {
	case after > 0 && len(left) == 0:
		return "nothing stays uncommitted after " + StepMark(after)
	case after > 0 && len(left) == 1:
		return "1 file stays uncommitted after " + StepMark(after) + ": " + names
	case after > 0:
		return strconv.Itoa(len(left)) + " files stay uncommitted after " + StepMark(after) + ": " + names
	case len(left) == 1:
		return "1 uncommitted file goes with the checkout: " + names
	}
	return strconv.Itoa(len(left)) + " uncommitted files go with the checkout: " + names
}
