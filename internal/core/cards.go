package core

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

const AwayAfter = 10 * time.Minute

const (
	CardDoneFor     = 10 * time.Second
	CardRejectedFor = 3 * time.Second
)

func (s *State) Card(id ID) (ApprovalCard, bool) {
	if c := s.card(id); c != nil {
		return *c, true
	}
	return ApprovalCard{}, false
}

func (s *State) CardOf(caller ID) (ApprovalCard, bool) {
	for i := len(s.Approvals) - 1; i >= 0; i-- {
		if s.Approvals[i].Caller == caller {
			return s.Approvals[i], true
		}
	}
	return ApprovalCard{}, false
}

func (s *State) ProposalOf(caller ID) (ApprovalCard, bool) {
	for i := len(s.Approvals) - 1; i >= 0; i-- {
		if c := &s.Approvals[i]; c.Caller == caller && !c.Apart() {
			return *c, true
		}
	}
	return ApprovalCard{}, false
}

func (s *State) RunningCardOf(caller ID) (ApprovalCard, bool) {
	newest, ok := s.CardOf(caller)
	if !ok {
		return ApprovalCard{}, false
	}
	for i := len(s.Approvals) - 1; i >= 0; i-- {
		c := s.Approvals[i]
		if c.Caller == caller && c.ID != newest.ID && (c.Running() || c.State == CardInterrupted) {
			return c, true
		}
	}
	return ApprovalCard{}, false
}

func (s *State) OpenCards() []ApprovalCard {
	var out []ApprovalCard
	for i := len(s.Approvals) - 1; i >= 0; i-- {
		if s.Approvals[i].Open() {
			out = append(out, s.Approvals[i])
		}
	}
	return out
}

func (s *State) card(id ID) *ApprovalCard {
	for i := range s.Approvals {
		if s.Approvals[i].ID == id {
			return &s.Approvals[i]
		}
	}
	return nil
}

func (c ApprovalCard) Item(id ID) (ApprovalItem, bool) {
	for _, it := range c.Items {
		if it.ID == id {
			return it, true
		}
	}
	return ApprovalItem{}, false
}

func (c ApprovalCard) ItemByRef(ref string) (ApprovalItem, bool) {
	if i := c.itemByRef(ref); i >= 0 {
		return c.Items[i], true
	}
	return ApprovalItem{}, false
}

func (c *ApprovalCard) itemByRef(ref string) int {
	return slices.IndexFunc(c.Items, func(it ApprovalItem) bool { return it.RefOf() == ref })
}

func (c ApprovalCard) Suggestions() int {
	n := 0
	if c.Suggestion != "" {
		n++
	}
	for _, it := range c.Items {
		if it.Suggestion != "" {
			n++
		}
	}
	return n
}

func (c ApprovalCard) Blocked() string {
	if c.Revising() {
		return RevisingBlocked
	}
	if _, only := c.HandRows(); only {
		return HandOnlyBlocked
	}
	if c.OnlyAllowsEdits() && c.Ticked() == 0 {
		return "Edits and commands isn't ticked: only your tick allows it"
	}
	if c.Ticked() == 0 {
		return "nothing is ticked"
	}
	if c.Stale == ProposalChangedSince {
		return c.Stale + ": Read Again first"
	}
	if c.Stale != "" {
		return c.Stale + ": Read Again"
	}
	for _, it := range c.Items {
		if !it.Off && it.Problem != "" {
			return blockedBy(it)
		}
	}
	for _, it := range c.Items {
		if it.Off || it.Kind != KindCommit {
			continue
		}
		for _, f := range it.Facts {
			if f.SecretWaits() {
				return f.SecretWhy()
			}
		}
	}
	return ""
}

func blockedBy(it ApprovalItem) string {
	ch, ok := SettingChangeOf(it)
	if !ok {
		return it.Title + ": " + it.Problem
	}
	if it.Problem == SecretWaits {
		return ch.Label + " waits for its value: paste it on the card"
	}
	return ch.Label + ": " + it.Problem
}

const RevisingBlocked = "waits for the new proposal"

var kindNewSpace = ApprovalKind("new_space")

var kindAddFolder = ApprovalKind("add_folder")

var kindShowCommit = ApprovalKind("show_commit")

var kindAddSetting = ApprovalKind("add_setting")

func (k ApprovalKind) Verb(n int) string {
	one, many := "", ""
	switch k {
	case KindCreateWorktree:
		one, many = "Create Worktree", "Create %d Worktrees"
	case KindSendPrompt:
		one, many = "Send Prompt", "Send %d Prompts"
	case KindSetSetting:
		one, many = "Change Setting", "Change %d Settings"
	case KindChangeSetting:
		one, many = "Change 1 Setting", "Change %d Settings"
	case kindAddSetting:
		one, many = "Add 1 Setting", "Add %d Settings"
	case KindReviewRule:
		one, many = "Change Review Rule", "Change %d Review Rules"
	case KindSpaceFile:
		one, many = "Rewrite Space File", "Rewrite %d Space Files"
	case KindRename:
		one, many = "Rename", "Rename %d"
	case KindFormatFile:
		one, many = "Format", "Format %d Files"
	case KindCloseTab:
		one, many = "Close Tab", "Close %d Tabs"
	case KindReply:
		one, many = "Reply", "Post %d Replies"
	case KindComment:
		one, many = "Comment", "Post %d Comments"
	case KindReview:
		one, many = "Post Review", "Post %d Reviews"
	case KindRemoveWorktree:
		one, many = "Remove Worktree", "Remove %d Worktrees"
	case KindKillAgent:
		one, many = "Kill Agent", "Kill %d Agents"
	case KindRestartAgent:
		one, many = "Restart Agent", "Restart %d Agents"
	case KindMoveAccount:
		one, many = "Move Agent", "Move %d Agents"
	case KindMoveAgent:
		one, many = "Move", "Move %d Agents"
	case KindSetBudget:
		one, many = "Change Budget", "Change %d Budgets"
	case KindMergePR:
		one, many = "Merge", "Merge %d"
	case KindRequestReview:
		one, many = "Re-request Review", "Re-request %d Reviews"
	case KindMoveChanges:
		one, many = "Move Changes", "Move %d Changes"
	case KindNewBranch:
		one, many = "New Branch", "New Branch"
	case KindCommit:
		one, many = "Commit", "Commit"
	case KindPush:
		one, many = "Push", "Push"
	case KindPull:
		one, many = "Pull", "Pull"
	case KindOpenPR:
		one, many = "Open PR", "Open %d PRs"
	case KindMergeOn:
		one, many = "Enable Auto-Merge", "Enable Auto-Merge"
	case KindShipReply:
		one, many = "Reply", "Reply"
	case KindMCPCall:
		one, many = "Approve", "Approve %d Calls"
	case KindAddRemote:
		one, many = "Add Remote", "Add %d Remotes"
	case KindPermission:
		one, many = "Set Rule", "Set %d Rules"
	case KindTool:
		one, many = "Approve Tool", "Approve %d Tools"
	case KindTakeBack:
		one, many = "Revoke", "Revoke %d Grants"
	case KindFolderRead:
		one, many = "Allow Reading", "Allow Reading %d Folders"
	case KindRollback:
		one, many = "Roll Back", "Roll Back %d"
	case KindTrackFiles:
		one, many = "Apply", "Apply %d"
	case KindUpdateWorktree:
		one, many = "Update", "Update %d"
	case KindRewriteCommits:
		one, many = "Rewrite", "Rewrite %d"
	case KindUpdatePR:
		one, many = "Update Pull Request", "Update %d Pull Requests"
	case KindRunCI:
		one, many = "Apply", "Apply %d"
	case KindUpdateIssue:
		one, many = "Update Issue", "Update %d Issues"
	case KindOpenIssue:
		one, many = "Open Issue", "Open %d Issues"
	case KindShareFeedback:
		one, many = "Review in Share Feedback…", "Review %d in Share Feedback…"
	case KindStarBento:
		one, many = "Star bento", "Star bento"
	case KindOpenTab:
		one, many = "Open Tab", "Open %d Tabs"
	case KindInterrupt:
		one, many = "Interrupt", "Interrupt %d Agents"
	case KindCloseSpace:
		one, many = "Close Space", "Close %d Spaces"
	case KindMark:
		one, many = "Mark", "Mark %d"
	case KindRunOnMac:
		one, many = "Run", "Run %d Commands"
	case KindRestore:
		one, many = "Restore", "Restore %d"
	case KindAddRemEnv:
		one, many = "Add Remote Environment", "Add %d Remote Environments"
	case KindRemoveRemEnv:
		one, many = "Remove Remote Environment", "Remove %d Remote Environments"
	case KindUpdateRemEnv:
		one, many = "Update", "Update %d Remote Environments"
	case KindSetRemEnvFolder:
		one, many = "Change Folder", "Change %d Folders"
	case KindRemoveRemEnvServer:
		one, many = "Remove bento's Server", "Remove bento's Server from %d Remote Environments"
	case kindNewSpace:
		one, many = "Add 1 Space", "Add %d Spaces"
	case kindAddFolder:
		one, many = "Add Space", "Add %d Spaces"
	case kindShowCommit:
		one, many = "Show Commit", "Show %d Commits"
	default:
		return fmt.Sprintf("Approve %d", n)
	}
	if n == 1 {
		return one
	}
	return fmt.Sprintf(many, n)
}

func (c ApprovalCard) ActionLabel() string {
	if row, ok := c.StartRow(); ok {
		return c.startActionLabel(row)
	}
	if c.ReadsFolders() {
		return c.folderReadLabel()
	}
	words := c.actionWords()
	if c.IsShip() {
		words = c.shipActionWords()
	}
	switch n := len(words); {
	case n == 0:
		return "Approve"
	case n == 1:
		return words[0]
	case n <= 4 || c.IsShip():
		return strings.Join(words[:n-1], ", ") + " and " + words[n-1]
	}
	return fmt.Sprintf("Approve %d Changes", c.Ticked())
}

func (c ApprovalCard) ShortActionLabel() string {
	switch _, start := c.StartRow(); {
	case start:
		return c.ActionLabel()
	case c.IsShip():
		if len(c.shipActionWords()) <= 1 {
			return c.ActionLabel()
		}
		return fmt.Sprintf("Run %d Steps", c.ShipStepCount())
	case c.Ticked() == 1 && slices.ContainsFunc(c.Items, func(it ApprovalItem) bool { return !it.Off && AllowsEdits(it) }):
		return allowEditsVerb
	case len(c.actionWords()) <= 1:
		return c.ActionLabel()
	}
	return fmt.Sprintf("Approve %d Changes", c.Ticked())
}

func (c ApprovalCard) ShipStepCount() int {
	n := 0
	seen := map[string]bool{}
	for _, it := range c.Items {
		if !it.Off && it.Result != ResultDone {
			n++
		}
		if it.Step == nil {
			continue
		}
		for _, cm := range it.Step.Commits {
			if !cm.Pushed && !seen[cm.OID] {
				seen[cm.OID] = true
				n++
			}
		}
	}
	return n
}

func (c ApprovalCard) shipActionWords() []string {
	var words []string
	say := func(w string) {
		if w != "" && !slices.Contains(words, w) {
			words = append(words, w)
		}
	}
	for _, it := range c.Items {
		if it.Off || it.Result == ResultDone {
			continue
		}
		switch it.Kind {
		case KindCommit:
			say("Commit")
		case KindPull:
			say("Pull")
		case KindPush:
			w := "Push"
			if it.Danger {
				w = it.Verb
			}
			say(w)
		case KindOpenPR:
			say("Open " + it.PRWords().Short())
		case KindShipReply, KindReply:
			say("Reply")
		case KindComment:
			if it.Param(CommentParamReplyTo) != "" {
				say("Reply")
			} else {
				say(it.Kind.Verb(1))
			}
		case KindMergeOn:
			if !it.LeavesOpen() {
				say(it.Verb)
			}
		default:
			say(it.Kind.Verb(1))
		}
	}
	return words
}

func (c ApprovalCard) actionWords() []string {
	if c.Posts() {
		return c.postsActionWords()
	}
	type verb struct {
		kind   ApprovalKind
		text   string
		n      int
		change SettingChange
	}
	var verbs []verb
	for _, it := range c.Items {
		switch i := slices.IndexFunc(verbs, func(v verb) bool { return v.text == "" && v.kind == it.Kind }); {
		case it.Off, it.Result == ResultDone:
		case it.LeavesOpen():
		case TeamAllows(it):
			if !slices.ContainsFunc(verbs, func(x verb) bool { return x.text == TeamAllowVerb }) {
				verbs = append(verbs, verb{text: TeamAllowVerb})
			}
		case it.Kind == KindChangeSetting && it.Param(ChangeParamKey) == RepoTrustKey && it.Param(ChangeParamValue) == RepoTrustTrusted && c.Ticked() == 1:
			sp, _ := c.TrustsOnly()
			verbs = append(verbs, verb{text: "Trust " + sp})
		case ProposesSpace(it):
			if j := slices.IndexFunc(verbs, func(v verb) bool { return v.text == "" && v.kind == kindNewSpace }); j >= 0 {
				verbs[j].n++
			} else {
				verbs = append(verbs, verb{kind: kindNewSpace, n: 1})
			}
		case addsFolder(it):
			if j := slices.IndexFunc(verbs, func(v verb) bool { return v.text == "" && v.kind == kindAddFolder }); j >= 0 {
				verbs[j].n++
			} else {
				verbs = append(verbs, verb{kind: kindAddFolder, n: 1})
			}
		case it.Kind == KindUseSpace:
			if v := UseVerb(it.Param(UseParamPick)); v != "" && !slices.ContainsFunc(verbs, func(x verb) bool { return x.text == v }) {
				verbs = append(verbs, verb{text: v})
			}
		case ShowsCommit(it):
			if j := slices.IndexFunc(verbs, func(v verb) bool { return v.text == "" && v.kind == kindShowCommit }); j >= 0 {
				verbs[j].n++
			} else {
				verbs = append(verbs, verb{kind: kindShowCommit, n: 1})
			}
		case IsCommand(it) && it.Param(RunParamDanger) != "":
			if !slices.ContainsFunc(verbs, func(x verb) bool { return x.text == RunAnyway }) {
				verbs = append(verbs, verb{text: RunAnyway})
			}
		case it.Verb != "":
			verbs = append(verbs, verb{text: it.Verb})
		case i >= 0:
			verbs[i].n++
		default:
			ch, _ := SettingChangeOf(it)
			verbs = append(verbs, verb{kind: it.Kind, n: 1, change: ch})
		}
	}
	if c.addsOnly() {
		for i := range verbs {
			if verbs[i].kind == KindChangeSetting && verbs[i].text == "" {
				verbs[i].kind = kindAddSetting
			}
		}
	}
	words := make([]string, len(verbs))
	for i, v := range verbs {
		words[i] = v.text
		switch one := v.n == 1 && (v.kind == KindChangeSetting || v.kind == kindAddSetting); {
		case v.text != "":
		case one:
			words[i] = settingButton(v.change)
		default:
			words[i] = v.kind.Verb(v.n)
		}
	}
	return words
}

func (c ApprovalCard) addsOnly() bool {
	any := false
	for _, it := range c.Items {
		if ch, ok := SettingChangeOf(it); ok && !it.Off {
			if !SettingAdds(ch) {
				return false
			}
			any = true
		}
	}
	return any
}

type StageApproval struct {
	Caller     ID
	CallerName string
	WorktreeID ID
	Items      []ApprovalItem
	At         time.Time
	MCP        bool
}

type AwaitApproval struct {
	Caller  ID
	At      time.Time
	Rows    []string
	Summary string
}

type UserWroteToCaller struct {
	Caller  ID
	At      time.Time
	Prompt  bool
	NewTurn bool
}

const sameMessageWithin = 5 * time.Second

type CallerTold struct {
	CardID    ID
	UserWrote time.Time
	TakenBack bool
}

type CallerTurnEnded struct {
	Caller ID
	At     time.Time
}

type UndoReject struct {
	CardID ID
	At     time.Time
}

type CallerActed struct{ Caller ID }

type RestoreRow struct{ CardID, ItemID ID }

type CallerAway struct{ CardID ID }

type HeldCallOpen struct{ CardID ID }

type HeldCallClosed struct{ CardID ID }

type ToggleApprovalItem struct {
	CardID, ItemID ID
	Off            bool
}

type EditApprovalItem struct {
	CardID, ItemID ID
	Key, Value     string
}

type AddSettingToProposal struct {
	CardID ID
	Change SettingChange
}

type TakeNewer struct {
	CardID, ItemID ID
	Key            string
}

type KeepMine struct {
	CardID, ItemID ID
	Key            string
}

type DescribeApprovalItem struct {
	CardID, ItemID         ID
	Title, Detail, Problem string
	Verb                   string
}

type SetRowFacts struct {
	CardID, ItemID ID
	Facts          []RowFact
	Params         map[string]string
}

type SuggestChange struct {
	CardID, ItemID ID
	Text           string
}

type ApproveCard struct {
	CardID               ID
	AllowSession         bool
	AllowShow            bool
	AllowTab, AllowSpace bool
	At                   time.Time
}

type RejectCard struct {
	CardID ID
	At     time.Time
}

type ReviseCard struct {
	CardID  ID
	Note    string
	Threads []ID
	At      time.Time
}

type WithdrawCard struct {
	Caller   ID
	Why      string
	At       time.Time
	ByCaller bool
}

type InterruptCaller struct {
	Caller ID
	At     time.Time
}

const ConciergeInterruptedTitle = "You interrupted the Concierge · this card waits for its next proposal or your decision"

func (it ApprovalItem) SSOPage() string {
	if it.Step == nil {
		return ""
	}
	owner, _, ok := strings.Cut(cmp.Or(it.Step.BaseRepo, it.Step.HeadRepo), "/")
	if !ok || owner == "" {
		return ""
	}
	return "https://github.com/orgs/" + owner + "/sso"
}

type StopWay string

const (
	StopWaySignIn   StopWay = "sign_in"
	StopWayTerminal StopWay = "terminal"
	StopWaySSO      StopWay = "sso"
)

type SetApprovalResult struct {
	CardID, ItemID ID
	Result         ApprovalResult
	Error          string
	Note           string
	Out            map[string]string
	Output         string
	Facts          string
	NoRetry        bool
	RetryWhy       string
	Way            StopWay
	StageAgain     string
	At             time.Time
}

type RowRefused struct {
	CardID, ItemID ID
	Problem        string
}

type ContinueCard struct {
	CardID ID
	At     time.Time
}

type RowPosted struct {
	CardID, ItemID ID
	Key            string
}

const PostedReply = "reply"

type RetryCardFrom struct {
	CardID, ItemID ID
	At             time.Time
}

type SkipAndGoOn struct {
	CardID, ItemID ID
	At             time.Time
}

type CardDelivered struct{ CardID ID }

type DismissCard struct{ CardID ID }

type SetCardLarge struct {
	CardID ID
	Large  bool
}

type ApprovalsChanged struct{ CardID ID }

type CardApproved struct{ CardID ID }

type RowStartRequested struct {
	CardID, ItemID ID
	In             map[string]string
	Reconcile      bool
}

type CardDecided struct{ CardID ID }

type ApprovalItemEdited struct{ CardID, ItemID ID }

type UserWrote struct{ CardID ID }

func (StageApproval) isCommand()        {}
func (AwaitApproval) isCommand()        {}
func (UserWroteToCaller) isCommand()    {}
func (CallerTold) isCommand()           {}
func (CallerTurnEnded) isCommand()      {}
func (UndoReject) isCommand()           {}
func (CallerActed) isCommand()          {}
func (RestoreRow) isCommand()           {}
func (CallerAway) isCommand()           {}
func (HeldCallOpen) isCommand()         {}
func (HeldCallClosed) isCommand()       {}
func (ToggleApprovalItem) isCommand()   {}
func (EditApprovalItem) isCommand()     {}
func (AddSettingToProposal) isCommand() {}
func (TakeNewer) isCommand()            {}
func (KeepMine) isCommand()             {}
func (DescribeApprovalItem) isCommand() {}
func (SetRowFacts) isCommand()          {}
func (SuggestChange) isCommand()        {}
func (ApproveCard) isCommand()          {}
func (RejectCard) isCommand()           {}
func (ReviseCard) isCommand()           {}
func (WithdrawCard) isCommand()         {}
func (InterruptCaller) isCommand()      {}
func (SetApprovalResult) isCommand()    {}
func (RowRefused) isCommand()           {}
func (RowPosted) isCommand()            {}
func (ContinueCard) isCommand()         {}
func (RetryCardFrom) isCommand()        {}
func (SkipAndGoOn) isCommand()          {}
func (CardDelivered) isCommand()        {}
func (DismissCard) isCommand()          {}
func (SetCardLarge) isCommand()         {}

func (ApprovalsChanged) isEvent()   {}
func (CardApproved) isEvent()       {}
func (RowStartRequested) isEvent()  {}
func (CardDecided) isEvent()        {}
func (ApprovalItemEdited) isEvent() {}
func (UserWrote) isEvent()          {}

func (a *applier) applyCards(cmd Command) error {
	switch c := cmd.(type) {
	case StageApproval:
		if err := a.stageApproval(c); err != nil {
			return err
		}
		if card := a.proposalCard(c.Caller); card != nil && slices.ContainsFunc(c.Items, func(it ApprovalItem) bool { return it.Kind.Ships() }) {
			card.Checked = c.At
		}
		return nil
	case AwaitApproval:
		return a.awaitApproval(c)
	case UserWroteToCaller:
		a.userWrote(c)
		return nil
	case CallerTold:
		card := a.s.card(c.CardID)
		if card == nil {
			return NotFoundError{"approval card", c.CardID}
		}
		if !c.UserWrote.IsZero() {
			card.WroteTold = c.UserWrote
		}
		if c.TakenBack {
			card.TakenBack = false
		}
		a.emit(ApprovalsChanged{card.ID})
		return nil
	case CallerTurnEnded:
		a.turnEnded(c.Caller, false)
		if c.Caller == CallerConcierge {
			a.conciergeStoppedAsking()
		}
		return nil
	case UndoReject:
		return a.undoReject(c)
	case CallerActed:
		a.callerActed(c.Caller)
		return nil
	case RestoreRow:
		return a.restoreRow(c)
	case CallerAway:
		card := a.s.card(c.CardID)
		if card == nil {
			return NotFoundError{"approval card", c.CardID}
		}
		card.Away, card.CallOpen, card.CallBackground = true, false, false
		a.emit(ApprovalsChanged{card.ID})
		a.answerByOutbox(card)
		return nil
	case HeldCallOpen:
		card := a.s.card(c.CardID)
		if card == nil {
			return NotFoundError{"approval card", c.CardID}
		}
		card.CallOpen, card.Away, card.CallBackground = true, false, false
		a.emit(ApprovalsChanged{card.ID})
		return nil
	case HeldCallClosed:
		card := a.s.card(c.CardID)
		if card == nil {
			return NotFoundError{"approval card", c.CardID}
		}
		card.CallOpen, card.CallBackground = false, false
		a.emit(ApprovalsChanged{card.ID})
		return nil
	case ToggleApprovalItem:
		it, card, err := a.openItem(c.CardID, c.ItemID)
		if err != nil {
			return err
		}
		if c.Off && TeamAllows(*it) {
			return ValidationError{"one Allow answers all of " + it.Param(ChangeParamSpaceName) + "'s space.yml: its rows go together"}
		}
		if !c.Off && it.Kind == KindFolderRead && it.Problem != "" && len(card.Items) > 1 {
			return ValidationError{it.Problem}
		}
		if !c.Off && it.Cannot != "" {
			return ValidationError{it.Cannot}
		}
		if c.Off {
			a.untick(card, it.RefOf(), "")
		} else {
			a.tick(card, it.RefOf())
		}
		a.emit(ApprovalsChanged{card.ID})
		return nil
	case EditApprovalItem:
		it, card, err := a.openItem(c.CardID, c.ItemID)
		if err != nil {
			return err
		}
		if !slices.Contains(it.Editable, c.Key) {
			return ValidationError{c.Key + " cannot be changed here"}
		}
		if it.Params == nil {
			it.Params = map[string]string{}
		}
		was := it.Params[c.Key]
		if was == c.Value {
			return nil
		}
		if it.ByUser && c.Key == ChangeParamValue && c.Value == it.Param(ChangeParamOld) {
			card.Items = slices.DeleteFunc(card.Items, func(o ApprovalItem) bool { return o.ID == c.ItemID })
			card.Edited = slices.ContainsFunc(card.Items, ApprovalItem.Edited)
			a.emit(ApprovalsChanged{card.ID})
			return nil
		}
		if _, edited := it.Proposed[c.Key]; !edited {
			if it.Proposed == nil {
				it.Proposed = map[string]string{}
			}
			it.Proposed[c.Key] = was
		}
		it.Params[c.Key] = c.Value
		if it.Proposed[c.Key] == c.Value {
			delete(it.Proposed, c.Key)
			delete(it.Newer, c.Key)
		}
		card.Edited = card.Edited || it.Edited()
		a.syncPRDraft(card, it)
		a.emit(ApprovalsChanged{card.ID})
		a.emit(ApprovalItemEdited{card.ID, it.ID})
		return nil
	case AddSettingToProposal:
		return a.addSettingToProposal(c)
	case KeepMine:
		it, card, err := a.openItem(c.CardID, c.ItemID)
		if err != nil {
			return err
		}
		if _, ok := it.Newer[c.Key]; !ok {
			return nil
		}
		delete(it.Newer, c.Key)
		if len(it.Newer) == 0 {
			it.Newer = nil
		}
		a.emit(ApprovalsChanged{card.ID})
		return nil
	case TakeNewer:
		it, card, err := a.openItem(c.CardID, c.ItemID)
		if err != nil {
			return err
		}
		v, ok := it.Newer[c.Key]
		if !ok {
			return ValidationError{"the agent proposed nothing else for " + c.Key}
		}
		it.Params[c.Key] = v
		delete(it.Newer, c.Key)
		delete(it.Proposed, c.Key)
		a.syncPRDraft(card, it)
		a.emit(ApprovalsChanged{card.ID})
		a.emit(ApprovalItemEdited{card.ID, it.ID})
		return nil
	case DescribeApprovalItem:
		it, card, err := a.openItem(c.CardID, c.ItemID)
		if err != nil {
			return err
		}
		if c.Title != "" {
			it.Title = c.Title
		}
		if c.Verb != "" {
			it.Verb = c.Verb
		}
		it.Detail, it.Problem = c.Detail, strings.TrimSpace(c.Problem)
		a.emit(ApprovalsChanged{card.ID})
		return nil
	case SetRowFacts:
		it, card, err := a.openItem(c.CardID, c.ItemID)
		if err != nil {
			if card = a.s.card(c.CardID); card == nil || !card.Open() {
				return err
			}
			k := slices.IndexFunc(card.Next, func(n ApprovalItem) bool { return n.ID == c.ItemID })
			if k < 0 {
				return err
			}
			it = &card.Next[k]
		}
		it.Facts = c.Facts
		for k, v := range c.Params {
			if v == "" {
				delete(it.Params, k)
				continue
			}
			if it.Params == nil {
				it.Params = map[string]string{}
			}
			it.Params[k] = v
		}
		a.emit(ApprovalsChanged{card.ID})
		return nil
	case SuggestChange:
		if c.ItemID == "" {
			card := a.s.card(c.CardID)
			if card == nil {
				return NotFoundError{"approval card", c.CardID}
			}
			if !card.Open() {
				return ValidationError{"the card was already decided"}
			}
			card.Suggestion = strings.TrimSpace(c.Text)
			a.emit(ApprovalsChanged{card.ID})
			return nil
		}
		it, card, err := a.openItem(c.CardID, c.ItemID)
		if err != nil {
			return err
		}
		it.Suggestion = strings.TrimSpace(c.Text)
		a.emit(ApprovalsChanged{card.ID})
		return nil
	case ApproveCard:
		card := a.s.card(c.CardID)
		if card == nil {
			return NotFoundError{"approval card", c.CardID}
		}
		a.s.Settings.StarAsk.Used(a.now)
		if !card.Open() {
			return ValidationError{"the card was already decided"}
		}
		if why := a.s.ShipBlocked(*card); why != "" {
			return ValidationError{why}
		}
		if card.MCP && len(card.Items) == 1 {
			it := card.Items[0]
			a.countAllow(card.Caller, allowKey(it.Param(MCPParamServer), it.Param(MCPParamTool)))
		}
		if c.AllowSession && card.Caller == CallerConcierge {
			if a.s.SessionAllow == nil {
				a.s.SessionAllow = map[ApprovalKind]bool{}
			}
			for _, it := range card.Items {
				if !it.Off && it.Kind.Skippable() && !a.s.SessionAllow[it.Kind] {
					a.s.SessionAllow[it.Kind] = true
					a.grantMade(GrantRef{Scope: ScopeSession, Caller: CallerConcierge, Kind: it.Kind}, true, "on the Concierge's card")
				}
			}
		}
		if c.AllowTab || c.AllowSpace {
			if err := a.allowCardTracks(card, c.AllowSpace, c.At); err != nil {
				return err
			}
		}
		a.countCard(card, true, c.At)
		if c.AllowShow {
			if _, ok := a.s.ShowAllowOffer(*card); ok {
				a.giveShow(card.Caller, c.At)
				card.GaveShow = a.s.ShowsWithoutAsking(card.Caller)
			}
		}
		card.State, card.Decided, card.Large = CardApplying, c.At, false
		for i := range card.Items {
			if card.Items[i].Off {
				card.Items[i].Result = ResultRejected
			}
		}
		a.emit(ApprovalsChanged{card.ID})
		a.emit(CardApproved{card.ID})
		a.runNext(card, c.At)
		return nil
	case RejectCard:
		card := a.s.card(c.CardID)
		if card == nil {
			return NotFoundError{"approval card", c.CardID}
		}
		if card.State == CardInterrupted {
			for i := range card.Items {
				if it := &card.Items[i]; !it.Result.Ended() {
					it.Result, it.Error = ResultNotRun, "not run: stopped after bento quit"
				}
			}
			card.State, card.Until, card.Delivered = CardDone, time.Time{}, false
			a.emit(ApprovalsChanged{card.ID})
			a.decided(card)
			return nil
		}
		if !card.Open() && card.State != CardRevising {
			return ValidationError{"the card was already decided"}
		}
		a.abandonRevision(card)
		a.countCard(card, false, c.At)
		card.State, card.Decided, card.Until, card.Large = CardRejected, c.At, c.At.Add(RejectUndoFor), false
		card.Delivered, card.ActedOn = false, false
		for i := range card.Items {
			card.Items[i].Result = ResultRejected
		}
		a.emit(ApprovalsChanged{card.ID})
		a.decided(card)
		return nil
	case ReviseCard:
		return a.reviseCard(c)
	case WithdrawCard:
		a.withdraw(c.Caller, c.Why, c.At, c.ByCaller)
		return nil
	case InterruptCaller:
		for i := len(a.s.Approvals) - 1; i >= 0; i-- {
			card := &a.s.Approvals[i]
			if card.Caller != c.Caller || card.Apart() || !card.Open() {
				continue
			}
			a.abandonRevision(card)
			card.Waiting, card.InterruptedByUser = true, true
			if card.WaitingSince.IsZero() {
				card.WaitingSince = c.At
			}
			if c.Caller == CallerConcierge {
				card.Away = true
			}
			a.emit(ApprovalsChanged{card.ID})
			return nil
		}
		return nil
	case RowPosted:
		card := a.s.card(c.CardID)
		if card == nil {
			return NotFoundError{"approval card", c.CardID}
		}
		i := slices.IndexFunc(card.Items, func(it ApprovalItem) bool { return it.ID == c.ItemID })
		if i < 0 {
			return NotFoundError{"approval item", c.ItemID}
		}
		if it := &card.Items[i]; !slices.Contains(it.Posted, c.Key) {
			it.Posted = append(it.Posted, c.Key)
			a.emit(ApprovalsChanged{card.ID})
		}
		return nil
	case RowRefused:
		card := a.s.card(c.CardID)
		if card == nil {
			return NotFoundError{"approval card", c.CardID}
		}
		if card.State != CardApplying {
			return ValidationError{"only a card that applies has a row to refuse"}
		}
		for _, it := range card.Items {
			if it.ID != c.ItemID && (it.Result == ResultDone || it.Result == ResultFailed || it.Result == ResultCancelled) {
				return ValidationError{"a row ran already: the refused one fails with its reason instead"}
			}
		}
		for i := range card.Items {
			it := &card.Items[i]
			it.Result, it.Error = ResultPending, ""
			if it.ID == c.ItemID {
				it.Problem = c.Problem
			}
		}
		card.State, card.Decided = CardPending, time.Time{}
		a.emit(ApprovalsChanged{card.ID})
		return nil
	case SetApprovalResult:
		card := a.s.card(c.CardID)
		if card == nil {
			return NotFoundError{"approval card", c.CardID}
		}
		i := slices.IndexFunc(card.Items, func(it ApprovalItem) bool { return it.ID == c.ItemID })
		if i < 0 {
			return NotFoundError{"approval item", c.ItemID}
		}
		it := &card.Items[i]
		if c.Result == ResultRunning {
			it.Result, it.Began = ResultRunning, c.At
			a.emit(ApprovalsChanged{card.ID})
			return nil
		}
		it.Result, it.Error, it.Note = c.Result, strings.TrimSpace(c.Error), strings.TrimSpace(c.Note)
		it.Out, it.Output = nil, ""
		if len(c.Out) > 0 {
			it.Out = c.Out
		}
		if c.Result == ResultDone {
			fillOpenedNumber(card, *it)
		}
		it.FailFacts, it.NoRetry, it.RetryWhy, it.StageAgain, it.Way = "", false, "", "", ""
		if c.Result == ResultFailed || c.Result == ResultCancelled || IsCommand(*it) {
			it.Output = KeepOutput(strings.TrimSpace(c.Output))
		}
		if c.Result == ResultFailed {
			it.FailFacts, it.Way = strings.TrimSpace(c.Facts), c.Way
			it.NoRetry, it.RetryWhy, it.StageAgain = c.NoRetry, strings.TrimSpace(c.RetryWhy), strings.TrimSpace(c.StageAgain)
		}
		if it.Progress != nil {
			p := *it.Progress
			p.Ended, p.Cancel, p.Cancelling = c.At, nil, false
			it.Progress = &p
		}
		if c.Result == ResultCancelled {
			why := "not run: you cancelled " + RowNoun(*it)
			for j := i + 1; j < len(card.Items); j++ {
				if after := &card.Items[j]; after.Result == ResultPending {
					after.Result, after.Error = ResultNotRun, why
				}
			}
		}
		a.emit(ApprovalsChanged{card.ID})
		if it.Result != ResultRunning {
			a.tellAsker(card, *it)
		}
		if card.Running() {
			a.runNext(card, c.At)
		}
		return nil
	case StageAsk:
		return a.stageAsk(c)
	case HandOverRow:
		return a.handOverRow(c)
	case AskedHow:
		a.askedHow(c)
		return nil
	case SetAskedBy:
		return a.setAskedBy(c)
	case ContinueCard:
		card := a.s.card(c.CardID)
		if card == nil {
			return NotFoundError{"approval card", c.CardID}
		}
		if card.State != CardInterrupted {
			return ValidationError{"the card is not interrupted"}
		}
		card.State = CardApplying
		a.emit(ApprovalsChanged{card.ID})
		for i := range card.Items {
			it := &card.Items[i]
			if it.Result == ResultInterrupted {
				it.Result, it.Began = ResultRunning, c.At
				a.emit(RowStartRequested{CardID: card.ID, ItemID: it.ID, In: card.inputs(i), Reconcile: true})
				return nil
			}
		}
		a.runNext(card, c.At)
		return nil
	case RetryCardFrom:
		card := a.s.card(c.CardID)
		if card == nil {
			return NotFoundError{"approval card", c.CardID}
		}
		from := slices.IndexFunc(card.Items, func(it ApprovalItem) bool { return it.ID == c.ItemID })
		if from < 0 {
			return NotFoundError{"approval item", c.ItemID}
		}
		if card.State != CardDone && card.State != CardInterrupted {
			return ValidationError{"only a finished card is retried"}
		}
		switch card.Items[from].Result {
		case ResultFailed, ResultNotRun, ResultInterrupted, ResultCancelled:
		default:
			return ValidationError{"that row did not fail"}
		}
		for i := from; i < len(card.Items); i++ {
			it := &card.Items[i]
			switch it.Result {
			case ResultFailed, ResultNotRun, ResultInterrupted, ResultCancelled:
				it.Result, it.Error, it.Note, it.Out, it.Output, it.Progress, it.FailFacts = ResultPending, "", "", nil, "", nil, ""
				it.NoRetry, it.RetryWhy, it.StageAgain, it.Way = false, "", "", ""
			}
		}
		card.StopAfter = ""
		card.State, card.Until, card.Delivered = CardApplying, time.Time{}, false
		if !card.CallOpen {
			card.Away = true
		}
		a.dropCardOutbox(card)
		a.emit(ApprovalsChanged{card.ID})
		a.runNext(card, c.At)
		return nil
	case StepOpened:
		return a.stepOpened(c)
	case SetShipLeftOut:
		return a.setShipLeftOut(c)
	case SkipAndGoOn:
		card := a.s.card(c.CardID)
		if card == nil {
			return NotFoundError{"approval card", c.CardID}
		}
		if ok, why := card.CanSkip(c.ItemID); !ok {
			return ValidationError{why}
		}
		from := slices.IndexFunc(card.Items, func(it ApprovalItem) bool { return it.ID == c.ItemID })
		skipped := &card.Items[from]
		skipped.Result, skipped.Error = ResultSkipped, "skipped by you: "+strings.TrimPrefix(skipped.Error, "skipped by you: ")
		skipped.Progress = nil
		for i := from + 1; i < len(card.Items); i++ {
			if it := &card.Items[i]; it.Result == ResultNotRun {
				it.Result, it.Error = ResultPending, ""
			}
		}
		card.State, card.Until, card.Delivered = CardApplying, time.Time{}, false
		if !card.CallOpen {
			card.Away = true
		}
		a.dropCardOutbox(card)
		a.emit(ApprovalsChanged{card.ID})
		a.runNext(card, c.At)
		return nil
	case CardDelivered:
		card := a.s.card(c.CardID)
		if card == nil {
			return NotFoundError{"approval card", c.CardID}
		}
		card.Delivered, card.CallOpen, card.CallBackground = true, false, false
		a.dropCardOutbox(card)
		if card.State == CardRevising {
			a.cardThreadsSent(card, ThreadOutbox)
		}
		return nil
	case DismissCard:
		i := slices.IndexFunc(a.s.Approvals, func(card ApprovalCard) bool { return card.ID == c.CardID })
		if i < 0 {
			return NotFoundError{"approval card", c.CardID}
		}
		if card := a.s.Approvals[i]; card.Open() || card.Running() || card.State == CardRevising {
			return ValidationError{"the card is still in use"}
		}
		a.s.Approvals = slices.Delete(a.s.Approvals, i, i+1)
		a.emit(ApprovalsChanged{c.CardID})
		return nil
	case SetCardLarge:
		card := a.s.card(c.CardID)
		if card == nil {
			return NotFoundError{"approval card", c.CardID}
		}
		card.Large = c.Large && (card.Open() || card.Running())
		a.emit(ApprovalsChanged{card.ID})
		return nil
	}
	return ErrUnknownCommand
}

func (a *applier) withdraw(caller ID, why string, at time.Time, byCaller bool) {
	for i := range a.s.Approvals {
		card := &a.s.Approvals[i]
		if card.Caller != caller || (!card.Open() && card.State != CardRevising) || byCaller && card.Apart() {
			continue
		}
		a.abandonRevision(card)
		card.State, card.Decided, card.Until, card.Large = CardWithdrawn, at, at.Add(CardRejectedFor), false
		card.Delivered, card.Note, card.ByCaller = true, why, byCaller
		card.UserWrote, card.WroteTold = time.Time{}, time.Time{}
		a.dropCardOutbox(card)
		a.emit(ApprovalsChanged{card.ID})
		a.emit(CardDecided{card.ID})
	}
}

func (a *applier) openItem(cardID, itemID ID) (*ApprovalItem, *ApprovalCard, error) {
	card := a.s.card(cardID)
	if card == nil {
		return nil, nil, NotFoundError{"approval card", cardID}
	}
	if !card.Open() {
		return nil, nil, ValidationError{"the card was already decided"}
	}
	i := slices.IndexFunc(card.Items, func(it ApprovalItem) bool { return it.ID == itemID })
	if i < 0 {
		return nil, nil, NotFoundError{"approval item", itemID}
	}
	return &card.Items[i], card, nil
}

func needs(it ApprovalItem, ref string) (RowNeed, bool) {
	for _, n := range it.Needs {
		if n.Ref == ref && !n.Met {
			return n, true
		}
	}
	return RowNeed{}, false
}

func fillOpenedNumber(card *ApprovalCard, opened ApprovalItem) {
	n, issue := opened.Out["pr"], opened.Kind == KindOpenIssue
	if issue {
		n = opened.Out["issue"]
	}
	if n == "" {
		return
	}
	num, _ := strconv.Atoi(n)
	for j := range card.Items {
		it := &card.Items[j]
		if it.Params == nil || it.Params[CommentParamOn] != opened.RefOf() {
			continue
		}
		it.Params["number"] = n
		if issue {
			it.Title = strings.Replace(it.Title, OpenedIssueWords, "#"+n, 1)
			continue
		}
		w := it.PRWords()
		it.Title = strings.Replace(it.Title, "Review on "+OpenedPR(w), "Review "+w.Ref(num), 1)
		it.Title = strings.Replace(it.Title, OpenedPR(w), w.Ref(num), 1)
	}
}

func (a *applier) untick(card *ApprovalCard, ref, why string) {
	i := card.itemByRef(ref)
	if i < 0 || card.Items[i].Off {
		return
	}
	card.Items[i].Off, card.Items[i].OffWhy = true, why
	title := card.Items[i].Title
	for j := range slices.Backward(card.Items) {
		if n, ok := needs(card.Items[j], ref); ok && !card.Items[j].Off {
			why := "Needs " + title
			if n.Why != "" {
				why += ": " + n.Why
			}
			if ref == RefBranch {
				why = n.Why
			}
			a.untick(card, card.Items[j].RefOf(), why)
		}
	}
}

func (a *applier) tick(card *ApprovalCard, ref string) {
	i := card.itemByRef(ref)
	if i < 0 || card.Items[i].Cannot != "" {
		return
	}
	card.Items[i].Off, card.Items[i].OffWhy = false, ""
	for _, n := range card.Items[i].Needs {
		if j := card.itemByRef(n.Ref); !n.Met && j >= 0 && card.Items[j].Off {
			a.tick(card, n.Ref)
		}
	}
}

func (a *applier) runNext(card *ApprovalCard, at time.Time) {
	if slices.ContainsFunc(card.Items, func(it ApprovalItem) bool { return it.Result == ResultRunning }) {
		return
	}
	stop := slices.IndexFunc(card.Items, func(it ApprovalItem) bool { return it.Result == ResultFailed && !ShowsOnly(it) })
	for i := range card.Items {
		it := &card.Items[i]
		if it.Result != ResultPending {
			continue
		}
		if stop >= 0 && stop < i {
			it.Result, it.Error = ResultNotRun, "not run: stopped at "+RowNoun(card.Items[stop])
			continue
		}
		if j := card.itemIndex(card.StopAfter); j >= 0 && j < i {
			it.Result, it.Error = ResultNotRun, "not run: you cancelled after "+RowNoun(card.Items[j])
			continue
		}
		if why := card.unmet(*it); why != "" {
			it.Result, it.Error = ResultNotRun, why
			continue
		}
		it.Result, it.Began = ResultRunning, at
		a.emit(ApprovalsChanged{card.ID})
		a.emit(RowStartRequested{CardID: card.ID, ItemID: it.ID, In: card.inputs(i)})
		return
	}
	card.State, card.Until, card.Delivered = CardDone, at.Add(CardDoneFor), false
	if card.Unsettled() > 0 || card.IsShip() || a.s.waitsInTab(card) {
		card.Until = time.Time{}
	}
	a.emit(ApprovalsChanged{card.ID})
	a.decided(card)
}

func (c *ApprovalCard) unmet(it ApprovalItem) string {
	for _, n := range it.Needs {
		j := c.itemByRef(n.Ref)
		if j < 0 {
			continue
		}
		need := c.Items[j]
		if n.Met {
			switch need.Result {
			case ResultFailed, ResultCancelled, ResultNotRun, ResultInterrupted:
			default:
				continue
			}
		}
		switch need.Result {
		case ResultDone:
		case ResultFailed:
			return "not run: " + RowNoun(need) + " failed"
		case ResultCancelled:
			return "not run: you cancelled " + RowNoun(need)
		case ResultRejected:
			return "not run: " + need.Title + " was unticked"
		default:
			return "not run: " + need.Title + " did not run"
		}
	}
	return ""
}

func (c *ApprovalCard) inputs(i int) map[string]string {
	needed := make([]bool, i)
	var mark func(it ApprovalItem)
	mark = func(it ApprovalItem) {
		for _, n := range it.Needs {
			if j := c.itemByRef(n.Ref); j >= 0 && j < i && !needed[j] {
				needed[j] = true
				mark(c.Items[j])
			}
		}
	}
	mark(c.Items[i])
	var in map[string]string
	for j, it := range c.Items[:i] {
		if !needed[j] || it.Result != ResultDone {
			continue
		}
		for k, v := range it.Out {
			if in == nil {
				in = map[string]string{}
			}
			in[k] = v
		}
	}
	return in
}

func (a *applier) stageApproval(c StageApproval) error {
	if c.Caller == "" {
		return ValidationError{"a card needs a caller"}
	}
	if len(c.Items) == 0 {
		return ValidationError{"nothing to stage"}
	}
	if err := a.shipRefused(c); err != nil {
		return err
	}
	if !c.MCP {
		if err := afterNeeds(a.proposalCard(c.Caller), c.Items); err != nil {
			return err
		}
	}
	for i := range c.Items {
		commitMessageParam(&c.Items[i])
	}
	for _, it := range c.Items {
		if it.Kind.Ships() && it.Step != nil && it.Step.Worktree != "" && it.Step.Team == nil {
			a.forgetShips(it.Step.Worktree)
			delete(a.s.ShipDrafts, it.Step.Worktree)
			break
		}
	}
	var card *ApprovalCard
	if !c.MCP {
		card = a.proposalCard(c.Caller)
		a.callerActed(c.Caller)
	}
	if c.MCP {
		a.s.Approvals = append(a.s.Approvals, ApprovalCard{ID: a.s.newID("card"), Caller: c.Caller, State: CardPending, Created: c.At, Proposal: 1, MCP: true, Waiting: true, WaitingSince: c.At, CallOpen: true})
		card = &a.s.Approvals[len(a.s.Approvals)-1]
	}
	fresh := card == nil
	if card == nil {
		if r := slices.IndexFunc(c.Items, func(it ApprovalItem) bool { return it.Replaces != "" }); r >= 0 {
			return ValidationError{c.Items[r].Replaces + " is not a row of your card: you have no open card, so stage it without ref"}
		}
		a.forgetFinished(c.Caller, slices.ContainsFunc(c.Items, func(it ApprovalItem) bool { return it.Kind.Ships() }))
		a.s.Approvals = append(a.s.Approvals, ApprovalCard{ID: a.s.newID("card"), Caller: c.Caller, State: CardPending, Created: c.At, Proposal: 1})
		card = &a.s.Approvals[len(a.s.Approvals)-1]
	}
	if c.CallerName != "" {
		card.CallerName = c.CallerName
	}
	if c.WorktreeID != "" {
		card.WorktreeID = c.WorktreeID
	}
	if fresh || c.MCP {
		for _, it := range c.Items {
			card.Items = append(card.Items, a.newItem(card, it))
		}
	} else if err := a.stageOnCard(card, c); err != nil {
		return err
	}
	card.Stale, card.InterruptedByUser = "", false
	card.Items, card.Next = pullBeforePush(card.Items), pullBeforePush(card.Next)
	a.shipStaged(card)
	a.shipAskStaged(card.ShipFor(), c.Caller)
	if fresh {
		a.shipViewFromStart(card)
	}
	if IsShipCaller(c.Caller) {
		card.Waiting, card.WaitingSince = true, c.At
	}
	a.emit(ApprovalsChanged{card.ID})
	return nil
}

func (a *applier) newItem(card *ApprovalCard, it ApprovalItem) ApprovalItem {
	card.LastItem++
	it.ID = ID(fmt.Sprintf("%s-%d", card.ID, card.LastItem))
	it.Result, it.Error, it.Note, it.Out, it.Off, it.OffWhy, it.Posted = ResultPending, "", "", nil, false, "", nil
	it.Proposed, it.Newer, it.Suggestion = nil, nil, ""
	it.Alone = false
	if it.TickWhy != "" {
		it.Off, it.OffWhy = true, it.TickWhy
	}
	if it.Cannot != "" {
		it.Off, it.OffWhy = true, it.Cannot
	}
	return it
}

func (a *applier) settleLoneTicks() {
	defer a.settleEditsVerb()
	for i := range a.s.Approvals {
		c := &a.s.Approvals[i]
		if !c.Open() {
			continue
		}
		lone := len(c.Items) == 1
		for j := range c.Items {
			it := &c.Items[j]
			switch {
			case lone && it.TickWhy != "" && !ByHand(*it) && !AllowsEdits(*it) && it.Off && it.OffWhy == it.TickWhy:
				it.Off, it.OffWhy, it.Alone = false, "", true
			case !lone && it.Alone:
				it.Off, it.OffWhy, it.Alone = true, it.TickWhy, false
			}
		}
	}
}

func AllowsEdits(it ApprovalItem) bool {
	ch, ok := SettingChangeOf(it)
	return ok && ch.Key == EditsAndCommandsKey && ch.Looser()
}

func (c ApprovalCard) OnlyAllowsEdits() bool {
	return len(c.Items) == 1 && AllowsEdits(c.Items[0])
}

const allowEditsVerb = "Allow Edits and Commands"

func (a *applier) settleEditsVerb() {
	for i := range a.s.Approvals {
		c := &a.s.Approvals[i]
		if !c.Open() {
			continue
		}
		for j := range c.Items {
			it := &c.Items[j]
			if !AllowsEdits(*it) {
				continue
			}
			it.Verb = ""
			ch, _ := SettingChangeOf(*it)
			if sp, ok := a.s.Space(ch.SpaceID); ok && !it.Off && c.Ticked() == 1 {
				it.Verb = allowEditsVerb + " in " + sp.Name + "'s " + sandboxTitle(sp.Sandbox.Type)
			}
		}
	}
}

func sandboxTitle(t SandboxType) string {
	switch t {
	case SandboxMac:
		return "Mac Sandbox"
	case SandboxVM:
		return "Private VM"
	}
	return "Docker Sandbox"
}

func (a *applier) forgetFinished(caller ID, ship bool) {
	a.s.Approvals = slices.DeleteFunc(a.s.Approvals, func(c ApprovalCard) bool {
		over := c.State == CardDone || c.State == CardRejected || c.State == CardWithdrawn
		keep := c.State == CardDone && c.IsShip() && !ship
		return c.Caller == caller && over && !keep
	})
}

func (a *applier) forgetShips(wt ID) {
	a.s.Approvals = slices.DeleteFunc(a.s.Approvals, func(c ApprovalCard) bool {
		over := c.State == CardDone || c.State == CardRejected || c.State == CardWithdrawn
		return c.ShipFor() == wt && over
	})
}

func matchRow(old []ApprovalItem, used []bool, it ApprovalItem, placed []ApprovalItem) int {
	if it.Ref != "" {
		j := slices.IndexFunc(old, func(o ApprovalItem) bool { return o.Ref == it.Ref })
		if j >= 0 && used[j] {
			return -1
		}
		return j
	}
	for j, o := range old {
		if !used[j] && o.Kind == it.Kind && o.Ref == "" && o.Title != "" && o.Title == it.Title {
			return j
		}
	}
	n := 0
	for _, p := range placed {
		if p.Kind == it.Kind && p.Ref == "" {
			n++
		}
	}
	for j, o := range old {
		if o.Kind != it.Kind || o.Ref != "" {
			continue
		}
		if n == 0 {
			if used[j] {
				return -1
			}
			return j
		}
		n--
	}
	return -1
}

func rowChanged(o, it ApprovalItem) bool {
	if o.Title != it.Title || o.Detail != it.Detail {
		return true
	}
	was, now := proposalText(o), proposalText(it)
	if len(was) != len(now) {
		return true
	}
	for k, v := range now {
		if w, ok := was[k]; !ok || w != v {
			return true
		}
	}
	return false
}

func proposalText(it ApprovalItem) map[string]string {
	out := cloneParams(it.Params)
	if it.Kind == KindCommit && it.Step != nil {
		if out == nil {
			out = map[string]string{}
		}
		for k := range out {
			if strings.HasPrefix(k, RewordKey("")) {
				delete(out, k)
			}
		}
		out[WasMessage], out[WasFiles] = it.Step.Message, strings.Join(it.Step.Files, "\n")
		out[WasCode] = CodeOf(it.Step.Pins)
	}
	return out
}

const (
	WasMessage = "(message)"
	WasFiles   = "(files)"
	WasCode    = "(code)"
)

func CodeOf(pins []PinnedFile) string {
	lines := make([]string, 0, len(pins))
	for _, p := range pins {
		lines = append(lines, p.Path+"\t"+p.Blob+"\t"+p.Mode+"\t"+strconv.FormatBool(p.Gone))
	}
	slices.Sort(lines)
	return strings.Join(lines, "\n")
}

func ChangedCode(was, now string) []string {
	byPath := func(code string) map[string]string {
		out := map[string]string{}
		for _, l := range strings.Split(code, "\n") {
			if path, _, ok := strings.Cut(l, "\t"); ok {
				out[path] = l
			}
		}
		return out
	}
	a, b := byPath(was), byPath(now)
	var paths []string
	for p, l := range a {
		if b[p] != l {
			paths = append(paths, p)
		}
	}
	for p := range b {
		if _, ok := a[p]; !ok {
			paths = append(paths, p)
		}
	}
	slices.Sort(paths)
	return paths
}

func cloneParams(m map[string]string) map[string]string {
	if m == nil {
		return nil
	}
	out := make(map[string]string, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

func (a *applier) reviseCard(c ReviseCard) error {
	card := a.s.card(c.CardID)
	if card == nil {
		return NotFoundError{"approval card", c.CardID}
	}
	if !card.Open() {
		return ValidationError{"the card was already decided"}
	}
	if card.Revising() {
		return ValidationError{"its next proposal is coming: write to it, or wait for the proposal"}
	}
	note := strings.TrimSpace(c.Note)
	if s := card.Suggestion; s != "" {
		note = strings.TrimSpace(s + "\n\n" + note)
	}
	var threads []ID
	if len(c.Threads) > 0 {
		_, wt := a.s.worktree(card.WorktreeID)
		if wt == nil {
			return ValidationError{"the card's worktree is gone"}
		}
		for _, id := range c.Threads {
			t := a.thread(wt, id)
			if t == nil || !t.InBatch() {
				return ValidationError{"a comment to send is not in the batch"}
			}
			threads = append(threads, id)
		}
	}
	if note == "" && len(threads) == 0 && card.Suggestions() == 0 {
		return ValidationError{"say what should change: a note, a suggestion or a comment"}
	}
	card.State, card.Decided, card.Large = CardRevising, c.At, false
	card.Note, card.Threads, card.Delivered, card.Suggestion = note, threads, false, ""
	a.emit(ApprovalsChanged{card.ID})
	a.decided(card)
	if len(threads) > 0 {
		a.cardThreadsSent(card, ThreadInBatch)
	}
	return nil
}

func (a *applier) cardThreadsSent(card *ApprovalCard, from ThreadState) {
	_, wt := a.s.worktree(card.WorktreeID)
	if wt == nil {
		return
	}
	var ids []ID
	for _, t := range wt.Review.Threads {
		if slices.Contains(card.Threads, t.ID) && (t.State == from || from == ThreadInBatch && t.InBatch()) {
			ids = append(ids, t.ID)
		}
	}
	agentID := ID("")
	if ag := a.s.agentByPane(card.Caller); ag != nil {
		agentID = ag.ID
	}
	if len(ids) > 0 {
		a.setThreadStates(wt.ID, ids, ThreadSent, agentID)
	}
}

func (s *State) waitingCard(agentID, worktreeID ID) *ApprovalCard {
	for i := range s.Approvals {
		card := &s.Approvals[i]
		if !card.Open() || card.Revising() || card.Apart() || card.WorktreeID == "" || card.WorktreeID != worktreeID {
			continue
		}
		if ag := s.agentByPane(card.Caller); ag != nil && ag.ID == agentID {
			return card
		}
	}
	return nil
}

func (s *State) WaitingCard(agentID, worktreeID ID) (ApprovalCard, bool) {
	if card := s.waitingCard(agentID, worktreeID); card != nil {
		return *card, true
	}
	return ApprovalCard{}, false
}

func (a *applier) decided(card *ApprovalCard) {
	if card.Caller == CallerStart || IsShipCaller(card.Caller) || card.Ask {
		card.Delivered = true
	}
	if card.Ask && card.State == CardRejected {
		a.tellDiscarded(card)
	}
	card.TakenBack, card.Typed = false, false
	card.UserWrote, card.WroteTold = time.Time{}, time.Time{}
	a.emit(CardDecided{card.ID})
	a.answerByOutbox(card)
}

func (a *applier) answerByOutbox(card *ApprovalCard) {
	switch card.State {
	case CardDone, CardRejected, CardRevising:
	default:
		return
	}
	if !card.Away || card.Delivered {
		return
	}
	if card.Caller == CallerConcierge {
		a.answerConciergeByOutbox(card)
		return
	}
	ag := a.s.agentByPane(card.Caller)
	if ag == nil || slices.ContainsFunc(ag.Outbox, func(it OutboxItem) bool { return it.CardID == card.ID }) {
		return
	}
	item := OutboxItem{ID: a.s.newID("ob"), WorktreeID: ag.WorktreeID, CardID: card.ID, Created: a.now}
	msg := a.s.CardMessage(*card)
	if card.State == CardRevising && len(card.Threads) > 0 {
		item.WorktreeID, item.ThreadIDs, item.Instruction = card.WorktreeID, card.Threads, msg
		a.setThreadStates(card.WorktreeID, card.Threads, ThreadOutbox, ag.ID)
	} else {
		item.Text = msg
	}
	ag.Outbox = append(ag.Outbox, item)
	a.emit(OutboxChanged{ag.ID})
}

func (a *applier) answerConciergeByOutbox(card *ApprovalCard) {
	if card.Typed || slices.ContainsFunc(a.s.Concierge.Outbox, func(it OutboxItem) bool { return it.CardID == card.ID }) {
		return
	}
	a.s.Concierge.Outbox = append(a.s.Concierge.Outbox, OutboxItem{ID: a.s.newID("ob"), CardID: card.ID, Text: DecisionSaid(*card), Created: a.now})
	a.emit(ConciergeOutboxChanged{})
}

func (a *applier) conciergeStoppedAsking() {
	for i := range a.s.Approvals {
		card := &a.s.Approvals[i]
		if card.Caller != CallerConcierge || card.Apart() || card.Open() || card.Away || card.Delivered {
			continue
		}
		card.Away = true
		a.answerByOutbox(card)
	}
}

func (a *applier) dropCardOutbox(card *ApprovalCard) {
	if card.Caller == CallerConcierge {
		n := len(a.s.Concierge.Outbox)
		a.s.Concierge.Outbox = slices.DeleteFunc(a.s.Concierge.Outbox, func(it OutboxItem) bool { return it.CardID == card.ID })
		if len(a.s.Concierge.Outbox) != n {
			a.emit(ConciergeOutboxChanged{})
		}
		return
	}
	ag := a.s.agentByPane(card.Caller)
	if ag == nil {
		return
	}
	a.dropCardNotes(ag, card.ID)
	n := len(ag.Outbox)
	ag.Outbox = slices.DeleteFunc(ag.Outbox, func(it OutboxItem) bool {
		if it.CardID != card.ID {
			return false
		}
		if len(it.ThreadIDs) > 0 && !card.Delivered {
			a.setThreadStates(it.WorktreeID, it.ThreadIDs, ThreadInBatch, "")
		}
		return true
	})
	if len(ag.Outbox) != n {
		a.emit(OutboxChanged{ag.ID})
	}
}

func (a *applier) cardsTurnEnded(ag *Agent) {
	a.turnEnded(ag.PaneID, ag.TurnStopped)
	for i := range a.s.Approvals {
		card := &a.s.Approvals[i]
		if card.Caller != ag.PaneID || !card.TakenBack || !card.Open() {
			continue
		}
		card.TakenBack = false
		ag.Outbox = append(ag.Outbox, OutboxItem{ID: a.s.newID("ob"), WorktreeID: ag.WorktreeID, Text: TakenBackMessage(*card), ByOthers: true, Bentos: true, Created: a.now})
		a.emit(OutboxChanged{ag.ID})
	}
	for i := range a.s.Approvals {
		card := &a.s.Approvals[i]
		if card.Caller != ag.PaneID || card.Away || card.CallOpen || card.Delivered && !card.Open() {
			continue
		}
		card.Away = true
		a.emit(ApprovalsChanged{card.ID})
		a.answerByOutbox(card)
	}
}

func (a *applier) cardsRestarted() {
	for i := range a.s.Approvals {
		card := &a.s.Approvals[i]
		changed := false
		if card.Running() {
			card.State, changed = CardInterrupted, true
			for j := range card.Items {
				if card.Items[j].Result == ResultRunning {
					card.Items[j].Result = ResultInterrupted
				}
			}
		}
		if card.Caller == CallerStart && card.Open() {
			card.State, card.Note, changed = CardWithdrawn, "closed", true
		}
		if card.Open() || !card.Delivered {
			card.Away, changed = true, true
		}
		if changed {
			a.emit(ApprovalsChanged{card.ID})
			a.answerByOutbox(card)
		}
	}
}

func TakenBackMessage(card ApprovalCard) string {
	return fmt.Sprintf("bento: the user took back discarding your approval card (proposal %d); the card waits again. Call request_approval to wait for their decision.", max(card.Proposal, 1))
}

func (s *State) CardMessage(card ApprovalCard) string {
	if card.HeldCall() {
		return mcpCardMessage(card)
	}
	var b strings.Builder
	name := fmt.Sprintf("your approval card (proposal %d)", max(card.Proposal, 1))
	switch card.State {
	case CardRejected:
		fmt.Fprintf(&b, "bento: the user discarded %s: nothing was changed. They may say why in chat; ask them before proposing it again.", name)
		return b.String()
	case CardWithdrawn:
		fmt.Fprintf(&b, "bento: %s was withdrawn. Nothing was changed.", name)
		return b.String()
	case CardRevising:
		fmt.Fprintf(&b, "bento: the user sent %s back. Change what they ask, stage it again and call request_approval; the card shows them what changed.", name)
		if card.Note != "" {
			b.WriteString("\n\nTheir note: " + card.Note)
		}
		for _, it := range card.Items {
			if it.Suggestion != "" {
				fmt.Fprintf(&b, "\n\nOn %s: %s", it.Title, it.Suggestion)
			}
		}
		b.WriteString("\n\nThe card as they left it:")
		writeRows(&b, card, false)
		return b.String()
	}
	verb := "approved"
	if card.Edited {
		verb = "approved with their edits"
	}
	fmt.Fprintf(&b, "bento: the user %s %s. What ran:", verb, name)
	writeRows(&b, card, true)
	if words, ok := card.FailedWords(); ok {
		b.WriteString("\n\n" + words)
	}
	return b.String()
}

func mcpCardMessage(card ApprovalCard) string {
	it := card.Items[0]
	call := it.Param(MCPParamServer) + " · " + it.Param(MCPParamTool)
	switch card.State {
	case CardRejected:
		return "bento: the user didn't allow your call of " + call + ": it did not run. They may say why in chat; ask them before trying it again."
	case CardWithdrawn:
		return "bento: your call of " + call + " was withdrawn: it did not run."
	case CardRevising:
		text := "bento: the user sent your call of " + call + " back without running it."
		if card.Note != "" {
			text += "\n\nTheir note: " + card.Note
		}
		if it.Suggestion != "" {
			text += "\n\nOn it: " + it.Suggestion
		}
		return text + "\n\nChange it as they ask and call the tool again."
	}
	verb := "approved"
	if card.Edited {
		verb = "approved with their edits"
	}
	switch it.Result {
	case ResultDone:
		text := "bento: the user " + verb + " your call of " + call + ", and bento ran it."
		for _, k := range sortedKeys(it.Proposed) {
			text += fmt.Sprintf("\n%s, edited by the user: %s", strings.TrimPrefix(k, "arg."), it.Params[k])
		}
		if it.Note != "" {
			text += " (" + it.Note + ")"
		}
		return text + "\n\nThe server answered:\n" + it.Out[MCPOutAnswer]
	case ResultFailed:
		return "bento: the user " + verb + " your call of " + call + ", but it failed: " + it.Error
	}
	return "bento: the user " + verb + " your call of " + call + ", but it did not run: " + cmp.Or(it.Error, string(it.Result))
}

func writeRows(b *strings.Builder, card ApprovalCard, results bool) {
	for _, it := range card.Items {
		b.WriteString("\n- " + it.Title)
		switch {
		case !results && it.Off:
			b.WriteString(" (unticked)")
		case results && it.Result == ResultRejected:
			b.WriteString(": unticked, not run")
		case results && it.Result == ResultFailed:
			b.WriteString(": failed: " + it.Error)
		case results && it.Result == ResultCancelled:
			b.WriteString(": cancelled by the user: " + it.Error)
		case results && it.Result == ResultNotRun:
			b.WriteString(": " + it.Error)
		case results && it.Result != "":
			b.WriteString(": " + string(it.Result))
		}
		if results && it.Note != "" {
			b.WriteString(" (" + it.Note + ")")
		}
		for _, k := range sortedKeys(it.Out) {
			if k == RowOutWaitsIn {
				continue
			}
			fmt.Fprintf(b, "\n  %s: %s", k, it.Out[k])
		}
		if it.ByUser {
			b.WriteString("\n  added by the user (in Settings, or on the card): not in your proposal")
		}
		for _, k := range sortedKeys(it.Proposed) {
			fmt.Fprintf(b, "\n  %s, edited by the user: %s", k, it.Params[k])
		}
	}
}

func sortedKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

func CardOutcome(card ApprovalCard) (gone, detail, url string) {
	switch card.State {
	case CardPending:
		return "", "", ""
	case CardRejected:
		if card.HeldCall() {
			return "Not allowed", "", ""
		}
		return "Discarded", "", ""
	case CardWithdrawn:
		return "Withdrawn", card.Note, ""
	case CardRevising:
		return "Sent back to the agent", card.Note, ""
	case CardInterrupted:
		gone = "Interrupted"
	case CardApplying:
		gone = "Approved · applying"
	default:
		gone = "Approved"
		if card.Edited {
			gone = "Approved with your edits"
		}
		if failed := card.Unsettled(); failed > 0 {
			gone += fmt.Sprintf(" · %d failed", failed)
		}
	}
	var parts []string
	for _, it := range card.Items {
		if it.Result == ResultRejected || !it.Listed() {
			continue
		}
		r := string(it.Result)
		switch it.Result {
		case ResultPending:
			r = "waiting"
		case ResultNotRun:
			r = "not run"
		case ResultCancelled:
			r = "cancelled by you"
		}
		parts = append(parts, it.Title+": "+r)
		if url == "" {
			url = it.Out["url"]
		}
	}
	return gone, strings.Join(parts, " · "), url
}
