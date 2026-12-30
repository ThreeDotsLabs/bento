package core

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	KindCommit  ApprovalKind = "commit"
	KindPush    ApprovalKind = "push"
	KindPull    ApprovalKind = "pull"
	KindOpenPR  ApprovalKind = "open_pr"
	KindMergeOn ApprovalKind = "merge_when"
)

const (
	RefCommit = "commit"
	RefPush   = "push"
	RefPull   = "pull"
	RefOpenPR = "open_pr"
	RefMerge  = "merge"
)

func (k ApprovalKind) Ships() bool {
	return k == KindNewBranch || k == KindCommit || k == KindPull || k == KindPush || k == KindOpenPR || k == KindMergeOn || k == KindShipReply
}

type PullVerdict string

const (
	PullChecking  PullVerdict = "checking"
	PullClean     PullVerdict = "clean"
	PullConflicts PullVerdict = "conflicts"
	PullUnchecked PullVerdict = "unchecked"
	PullFailed    PullVerdict = "failed"
)

type PullCheck struct {
	Verdict   PullVerdict `json:"verdict"`
	Files     []string    `json:"files,omitempty"`
	Why       string      `json:"why,omitempty"`
	Git       string      `json:"git,omitempty"`
	Onto      string      `json:"onto,omitempty"`
	ByBento   bool        `json:"by_bento,omitempty"`
	InTab     string      `json:"in_tab,omitempty"`
	DuringRun bool        `json:"during_run,omitempty"`
	Told      bool        `json:"told,omitempty"`
	Heard     bool        `json:"heard,omitempty"`
	Since     time.Time   `json:"since,omitzero"`
}

func (a *applier) pullAfterRun(c ShipPullAfterRun) error {
	card := a.s.card(c.CardID)
	if card == nil {
		return NotFoundError{"approval card", c.CardID}
	}
	push := card.itemByRef(RefPush)
	if card.State != CardDone || push < 0 || card.Items[push].Result != ResultFailed {
		return ValidationError{"the list did not stop at its push"}
	}
	row := c.Pull
	if j := card.itemByRef(RefPull); j >= 0 {
		old := &card.Items[j]
		old.Title, old.Detail, old.Step, old.Problem = row.Title, row.Detail, row.Step, row.Problem
		old.Result, old.Error, old.Note, old.Out, old.Output, old.Progress, old.Off = ResultPending, "", "", nil, "", nil, false
	} else {
		card.Items = slices.Insert(card.Items, push, a.newItem(card, row))
		push++
	}
	p := &card.Items[push]
	if !slices.ContainsFunc(p.Needs, func(n RowNeed) bool { return n.Ref == RefPull }) {
		p.Needs = append(slices.Clone(p.Needs), RowNeed{Ref: RefPull, Why: "the remote moved during the run"})
	}
	st := *p.Step
	st.RunMoved, st.Arrived, st.RemoteNow = nil, 0, ""
	p.Step = &st
	for i := push; i < len(card.Items); i++ {
		it := &card.Items[i]
		switch it.Result {
		case ResultFailed, ResultNotRun:
			it.Result, it.Error, it.Note, it.Out, it.Output, it.Progress, it.FailFacts = ResultPending, "", "", nil, "", nil, ""
			it.NoRetry, it.RetryWhy, it.StageAgain, it.Way = false, "", "", ""
		}
	}
	card.State, card.Until, card.Delivered, card.Decided = CardPending, time.Time{}, false, time.Time{}
	card.Waiting, card.WaitingSince, card.Away = true, c.At, true
	a.emit(ApprovalsChanged{card.ID})
	return nil
}

func pullBeforePush(items []ApprovalItem) []ApprovalItem {
	pull := slices.IndexFunc(items, func(it ApprovalItem) bool { return it.Kind == KindPull })
	push := slices.IndexFunc(items, func(it ApprovalItem) bool { return it.Kind == KindPush })
	if pull < 0 || push < 0 || pull == push-1 {
		return items
	}
	it := items[pull]
	items = slices.Delete(slices.Clone(items), pull, pull+1)
	if pull < push {
		push--
	}
	return slices.Insert(items, push, it)
}

func (c ApprovalCard) PullUntold() bool {
	it, ok := c.ItemByRef(RefPull)
	return c.Open() && ok && !it.Off && it.Step != nil && it.Step.Pull != nil && it.Step.Pull.Verdict == PullConflicts && !it.Step.Pull.Heard
}

func (c ApprovalCard) WaitsForCaller() bool { return c.Revising() || c.PullResolving() }

func (c ApprovalCard) PullInTab() (string, bool) {
	it, ok := c.ItemByRef(RefPull)
	if !ok || it.Step == nil || it.Step.Pull == nil || it.Step.Pull.InTab == "" {
		return "", false
	}
	return it.Step.Pull.InTab, true
}

func (c ApprovalCard) PullResolving() bool {
	it, ok := c.ItemByRef(RefPull)
	return ok && it.Step != nil && it.Step.Pull != nil && it.Step.Pull.Told
}

func PullProblem(c *PullCheck, callee string) string {
	if c == nil {
		return ""
	}
	if c.InTab != "" {
		return "finish or abort the rebase in the tab “" + c.InTab + "”"
	}
	switch c.Verdict {
	case PullChecking:
		return "checking whether the pull is clean"
	case PullConflicts:
		n := plural(len(c.Files), "conflict")
		if c.Told {
			return fmt.Sprintf("waits for %s: it resolves %d %s git found, then proposes again", cmpOr(callee, "the agent"), len(c.Files), n)
		}
		return "git expects conflicts in " + strings.Join(c.Files, ", ")
	}
	return ""
}

type ShipStep struct {
	RemoteTip    string `json:"remoteTip,omitempty"`
	RemoteAsked  bool   `json:"remoteAsked,omitempty"`
	PushURL      string `json:"pushUrl,omitempty"`
	FetchURL     string `json:"fetchUrl,omitempty"`
	ResolvedRepo string `json:"resolvedRepo,omitempty"`
	HeadRef      string `json:"headRef,omitempty"`
	BaseRef      string `json:"baseRef,omitempty"`
	BaseRepo     string `json:"baseRepo,omitempty"`
	Worktree     ID     `json:"worktree,omitempty"`
	PushesTo     string `json:"pushesTo,omitempty"`

	Head        string           `json:"head,omitempty"`
	Commits     []ShipCommit     `json:"commits,omitempty"`
	Pull        *PullCheck       `json:"pull,omitempty"`
	RunMoved    *PullCheck       `json:"run_moved,omitempty"`
	Seen        []string         `json:"seen,omitempty"`
	Files       []string         `json:"files,omitempty"`
	Pins        []PinnedFile     `json:"pins,omitempty"`
	Message     string           `json:"message,omitempty"`
	Identity    string           `json:"identity,omitempty"`
	Hooks       []string         `json:"hooks,omitempty"`
	Signs       bool             `json:"signs,omitempty"`
	LeftOut     []LeftOutFile    `json:"leftOut,omitempty"`
	Generated   []GeneratedLabel `json:"generated,omitempty"`
	Important   []ImportantFile  `json:"important,omitempty"`
	CommitsBase string           `json:"commitsBase,omitempty"`
	CommitsOn   string           `json:"commitsOn,omitempty"`
	RolledBack  []RolledBack     `json:"rolledBack,omitempty"`
	Unticked    []string         `json:"unticked,omitempty"`
	MergeHead   string           `json:"mergeHead,omitempty"`

	From       string       `json:"from,omitempty"`
	NewTargets []PushChoice `json:"newTargets,omitempty"`

	Target     PushTarget     `json:"target,omitzero"`
	Targets    []PushChoice   `json:"targets,omitempty"`
	Sha        string         `json:"sha,omitempty"`
	RemoteHead string         `json:"remoteHead,omitempty"`
	Force      bool           `json:"force,omitempty"`
	Overwrites []OriginCommit `json:"overwrites,omitempty"`
	Moved      Moved          `json:"moved,omitempty"`
	RemoteNow  string         `json:"remoteNow,omitempty"`
	Arrived    int            `json:"arrived,omitempty"`

	HeadRepo   string `json:"headRepo,omitempty"`
	HeadRepoID string `json:"headRepoId,omitempty"`
	Base       string `json:"base,omitempty"`
	Existing   int    `json:"existing,omitempty"`
	PRHead     string `json:"prHead,omitempty"`

	Merge *MergeFacts `json:"mergeFacts,omitempty"`

	Team *TeamStep `json:"team,omitempty"`
}

type PushChoice struct {
	Remote string `json:"remote"`
	Branch string `json:"branch"`
	Tag    string `json:"tag,omitempty"`
	Words  string `json:"words,omitempty"`
	Warn   bool   `json:"warn,omitempty"`
	Off    string `json:"off,omitempty"`
}

func (p PushChoice) Target() PushTarget { return PushTarget{Remote: p.Remote, Branch: p.Branch} }

type ShipCommit struct {
	OID      string     `json:"oid"`
	Short    string     `json:"short"`
	Subject  string     `json:"subject"`
	Message  string     `json:"message,omitempty"`
	Author   string     `json:"author,omitempty"`
	Pushed   bool       `json:"pushed,omitempty"`
	By       string     `json:"by,omitempty"`
	Caller   bool       `json:"caller,omitempty"`
	Merge    *ShipMerge `json:"merge,omitempty"`
	Approved time.Time  `json:"approved,omitzero"`
	New      bool       `json:"new,omitempty"`
}

type ShipMerge struct {
	Read      bool     `json:"read,omitempty"`
	Resolved  []string `json:"resolved,omitempty"`
	Conflicts []string `json:"conflicts,omitempty"`
	From      string   `json:"from,omitempty"`
	Brings    int      `json:"brings,omitempty"`
}

func (m *ShipMerge) Clean() bool { return m != nil && m.Read && len(m.Resolved) == 0 }

type LeftOutFile struct {
	Path  string    `json:"path"`
	By    ChangedBy `json:"by,omitempty"`
	Why   string    `json:"why,omitempty"`
	Bento bool      `json:"bento,omitempty"`
}

const LeftOutYours = "you changed it by hand: tick it to commit it"

type ChangedBy string

const (
	ChangedByUnknown ChangedBy = ""
	ChangedByAgent   ChangedBy = "agent"
	ChangedByYou     ChangedBy = "you"
	ChangedByBoth    ChangedBy = "both"
)

func (c ApprovalCard) ShipLeftOut() []LeftOutFile {
	if c.LeaveOut != nil {
		return c.LeaveOut
	}
	for _, it := range c.Items {
		if it.Kind.Ships() && it.Step != nil && len(it.Step.LeftOut) > 0 {
			return it.Step.LeftOut
		}
	}
	return nil
}

func (c ApprovalCard) ShipCommits() []ShipCommit {
	for _, it := range c.Items {
		if it.Kind.Ships() && it.Step != nil && len(it.Step.Commits) > 0 {
			return it.Step.Commits
		}
	}
	return nil
}

func (c ApprovalCard) ShipCommitsFrom() (base, remote string) {
	for _, it := range c.Items {
		if it.Kind.Ships() && it.Step != nil && len(it.Step.Commits) > 0 {
			return it.Step.CommitsBase, it.Step.CommitsOn
		}
	}
	return "", ""
}

func RewordKey(oid string) string { return "reword:" + oid }

type Moved string

const (
	MovedRemote    Moved = "remote"
	MovedRewritten Moved = "rewritten"
)

type FactKind string

const (
	FactSecret      FactKind = "secret"
	FactNotTheirs   FactKind = "not_written_by_agent"
	FactLFS         FactKind = "lfs"
	FactBigFile     FactKind = "big_file"
	FactSubmodule   FactKind = "submodule"
	FactHeldBack    FactKind = "held_back"
	FactIdentity    FactKind = "identity"
	FactNoIdentity  FactKind = "no_identity"
	FactWaits       FactKind = "waits"
	FactFirstCommit FactKind = "first_commit"
	FactIgnored     FactKind = "ignored"
	FactOwnRepo     FactKind = "own_repo"
	FactMoved       FactKind = "moved"
	FactOverwrite   FactKind = "overwrite"
	FactOthersPR    FactKind = "someone_elses_pr"
	FactRemEnv      FactKind = "host"
	FactPRForHead   FactKind = "pr_for_head"
	FactBypass      FactKind = "bypass"
	FactDraftPR     FactKind = "draft"
	FactQueue       FactKind = "merge_queue"
	FactAsked       FactKind = "agent_asked"
	FactDraftOffer  FactKind = "draft_offer"
	FactRefused     FactKind = "refused"
	FactAgentWorks  FactKind = "agent_works"
)

type FactOffer string

const (
	OfferPullThenPush FactOffer = "pull_then_push"
	OfferUntickFile   FactOffer = "untick_file"
	OfferNotASecret   FactOffer = "not_a_secret"
	OfferTakeNewer    FactOffer = "take_newer"
	OfferSetIdentity  FactOffer = "set_identity"
)

type RowFact struct {
	Kind     FactKind  `json:"kind"`
	Text     string    `json:"text"`
	Warn     bool      `json:"warn,omitempty"`
	Place    string    `json:"place,omitempty"`
	Path     string    `json:"path,omitempty"`
	Line     int       `json:"line,omitempty"`
	Key      string    `json:"key,omitempty"`
	Offer    FactOffer `json:"offer,omitempty"`
	No       bool      `json:"no,omitempty"`
	Saving   bool      `json:"-"`
	Failed   string    `json:"failed,omitempty"`
	Unticked bool      `json:"unticked,omitempty"`
}

func (f RowFact) SecretWaits() bool { return f.Kind == FactSecret && !f.Unticked }

func (f RowFact) SecretWhy() string {
	where := f.Path
	if f.Line > 0 {
		where += ":" + fmt.Sprint(f.Line)
	}
	what := strings.TrimSuffix(f.Text, ": "+where)
	if what != "" {
		what = strings.ToLower(what[:1]) + what[1:]
	}
	return where + " " + what + ": Untick This File or Not a Secret"
}

type MergeWhen string

const (
	MergeLeave MergeWhen = "open"
	MergeReady MergeWhen = "ready"
	MergeNow   MergeWhen = "now"
)

type MergeFacts struct {
	Base         string    `json:"base,omitempty"`
	Methods      []string  `json:"methods,omitempty"`
	AutoMerge    bool      `json:"autoMerge,omitempty"`
	Required     []string  `json:"required,omitempty"`
	YouCanBypass bool      `json:"youCanBypass,omitempty"`
	Queue        bool      `json:"queue,omitempty"`
	Draft        bool      `json:"draft,omitempty"`
	Asked        MergeWhen `json:"asked,omitempty"`
	PRWords      PRWords   `json:"prWords,omitzero"`
	Unread       bool      `json:"unread,omitempty"`
}

type MergeOption struct {
	When  MergeWhen
	Label string
	Off   string
	Warn  bool
}

func (m MergeFacts) Options() []MergeOption {
	base := m.Base
	if base == "" {
		base = "the base"
	}
	leave := MergeOption{When: MergeLeave, Label: "Leave it open"}
	if len(m.Required) > 0 {
		leave.Label = "Leave it open for review"
	}
	ready := MergeOption{When: MergeReady, Label: "Auto-merge when it's ready"}
	switch {
	case m.Draft:
		ready.Off = "a draft " + m.PRWords.PR() + " does not auto-merge"
	case !m.AutoMerge:
		ready.Off = "the repository does not allow auto-merge"
	}
	if m.Queue && ready.Off == "" {
		ready.Label = "Add it to " + base + "'s merge queue when it's ready"
	}
	now := MergeOption{When: MergeNow, Label: "Merge now, bypassing " + base + "'s rules", Warn: true}
	switch {
	case len(m.Required) == 0:
		now.Label, now.Warn = "Merge now", false
	case !m.YouCanBypass:
		now.Off = "you cannot bypass " + base + "'s rules"
	}
	if m.Draft && now.Off == "" {
		now.Off = "a draft " + m.PRWords.PR() + " cannot be merged"
	}
	if m.Unread {
		ready.Off = "needs a " + m.PRWords.SiteName() + " sign-in"
		now.Off = ready.Off
	}
	return []MergeOption{leave, ready, now}
}

func (m MergeFacts) Option(w MergeWhen) (MergeOption, bool) {
	for _, o := range m.Options() {
		if o.When == w {
			return o, o.Off == ""
		}
	}
	return MergeOption{}, false
}

type PinnedFile struct {
	Path    string `json:"path"`
	OldPath string `json:"oldPath,omitempty"`
	Blob    string `json:"blob,omitempty"`
	Mode    string `json:"mode,omitempty"`
	Gone    bool   `json:"gone,omitempty"`
	Disk    string `json:"disk,omitempty"`
}

func (p PinnedFile) Newer() bool { return p.Disk != "" }

type DraftOffer struct {
	From    ID           `json:"from"`
	By      string       `json:"by,omitempty"`
	Message string       `json:"message"`
	Pinned  []PinnedFile `json:"pinned,omitempty"`
	At      time.Time    `json:"at,omitzero"`
}

func (c Changes) Pin(p string) (PinnedFile, bool) {
	i, ok := pinIndex(c.Pinned, p)
	if !ok {
		return PinnedFile{}, false
	}
	return c.Pinned[i], true
}

func pinIndex(pins []PinnedFile, p string) (int, bool) {
	return slices.BinarySearchFunc(pins, p, func(f PinnedFile, p string) int { return strings.Compare(f.Path, p) })
}

func putPin(pins []PinnedFile, f PinnedFile) []PinnedFile {
	i, ok := pinIndex(pins, f.Path)
	if ok {
		pins[i] = f
		return pins
	}
	return slices.Insert(pins, i, f)
}

func pinsSorted(pins []PinnedFile) bool {
	return slices.IsSortedFunc(pins, func(a, b PinnedFile) int { return strings.Compare(a.Path, b.Path) })
}

func sortedPins(pins []PinnedFile) []PinnedFile {
	out := slices.Clone(pins)
	slices.SortStableFunc(out, func(a, b PinnedFile) int { return strings.Compare(a.Path, b.Path) })
	return out
}

func (c Changes) FromAgent() bool { return c.From != "" }

func (c Changes) EditedByUser() bool {
	if c.From == "" {
		return false
	}
	return strings.TrimSpace(c.Message) != strings.TrimSpace(c.ProposedMessage) || len(c.Unticked) > 0 || c.UserPinned
}

func (c Changes) Users() bool {
	if c.From != "" {
		return c.EditedByUser()
	}
	return strings.TrimSpace(c.Message) != "" || len(c.Unticked) > 0 || len(c.UntickedHunks) > 0
}

func (c Changes) NewerOnDisk() []string {
	var out []string
	for _, p := range c.Pinned {
		if p.Newer() {
			out = append(out, p.Path)
		}
	}
	return out
}

func (s *State) ShipCardOf(wt ID) (ApprovalCard, bool) {
	if _, w := s.worktree(wt); w != nil && w.ShipCard != "" {
		if c, ok := s.Card(w.ShipCard); ok && c.ShipFor() == wt && (c.Open() || c.Running() || c.State == CardRevising || c.State == CardInterrupted) {
			return c, true
		}
	}
	for i := len(s.Approvals) - 1; i >= 0; i-- {
		c := s.Approvals[i]
		if c.ShipFor() == wt && (c.Open() || c.Running() || c.State == CardRevising || c.State == CardInterrupted) {
			return c, true
		}
	}
	return ApprovalCard{}, false
}

func (c ApprovalCard) ShipFor() ID {
	for _, it := range c.Items {
		if it.Kind.Ships() && it.Step != nil && it.Step.Worktree != "" && it.Step.Team == nil {
			return it.Step.Worktree
		}
	}
	return ""
}

func (c ApprovalCard) ShipPR() int {
	for _, it := range c.Items {
		if n, _ := strconv.Atoi(it.Out["pr"]); n > 0 {
			return n
		}
		if it.Step != nil && it.Step.Existing > 0 {
			return it.Step.Existing
		}
	}
	return 0
}

func (c ApprovalCard) Danger() bool {
	return slices.ContainsFunc(c.Items, func(it ApprovalItem) bool { return !it.Off && (it.Danger || it.Bypasses()) })
}

func (it ApprovalItem) Bypasses() bool {
	if it.Kind != KindMergeOn || it.Step == nil || it.Step.Merge == nil || MergeWhen(it.Param("when")) != MergeNow {
		return false
	}
	return it.Step.Merge.bypassOffered()
}

func (it ApprovalItem) mergeUnread() bool {
	return it.Step != nil && it.Step.Merge != nil && it.Step.Merge.Unread
}

func (c ApprovalCard) MergeUnread() bool {
	return c.Open() && slices.ContainsFunc(c.Items, ApprovalItem.mergeUnread)
}

func (m MergeFacts) bypassOffered() bool {
	return len(m.Required) > 0 && m.YouCanBypass && !m.Draft
}

func (it ApprovalItem) MergeTextEdited() bool {
	_, title := it.Proposed["title"]
	_, body := it.Proposed["body"]
	return title || body
}

type TakeNewerOnDisk struct {
	WorktreeID     ID
	Paths          []string
	CardID, ItemID ID
}

type PinFiles struct {
	WorktreeID     ID
	Files          []PinnedFile
	Newer          bool
	CardID, ItemID ID
}

type TickStepFiles struct {
	CardID, ItemID ID
	Paths          []string
	On             bool
}

type SetDiskBlobs struct {
	WorktreeID ID
	Disk       map[string]string
}

type NotASecret struct {
	WorktreeID ID
	Key        string
}

type SaveGitIdentity struct {
	WorktreeID  ID
	Name, Email string
}

type SaveGitIdentityRequested struct {
	WorktreeID  ID
	Name, Email string
}

func (SaveGitIdentityRequested) isEvent() {}

type SetCommitIdentity struct {
	WorktreeID ID
	Identity   string
}

type GitIdentityNotSaved struct {
	WorktreeID ID
	Why        string
}

func IdentityFact(identity string) RowFact {
	if identity == "" {
		return RowFact{Kind: FactNoIdentity, Warn: true, Offer: OfferSetIdentity, Text: "Git has no name and email here to commit as."}
	}
	return RowFact{Kind: FactIdentity, Text: "Committed as " + identity}
}

func (a *applier) identityFacts(wt ID, to func(f RowFact, step *ShipStep) RowFact) {
	for i := range a.s.Approvals {
		card := &a.s.Approvals[i]
		if card.ShipFor() != wt || !card.Open() {
			continue
		}
		for j := range card.Items {
			it := &card.Items[j]
			k := slices.IndexFunc(it.Facts, func(f RowFact) bool { return f.Kind == FactNoIdentity })
			if k < 0 {
				continue
			}
			if it.Step != nil {
				step := *it.Step
				it.Step = &step
			}
			it.Facts = slices.Clone(it.Facts)
			it.Facts[k] = to(it.Facts[k], it.Step)
			a.emit(ApprovalsChanged{card.ID})
		}
	}
}

func (c ApprovalCard) LacksIdentity() bool {
	return slices.ContainsFunc(c.CommitSteps(), func(it ApprovalItem) bool {
		return slices.ContainsFunc(it.Facts, func(f RowFact) bool { return f.Kind == FactNoIdentity })
	})
}

type ReadCardAgain struct{ CardID ID }

type MarkCardStale struct {
	CardID ID
	Why    string
}

type ShipRemoteMoved struct {
	CardID, ItemID ID
	Head           string
	Arrived        int
}

type AskPullResolve struct{ CardID ID }

type PullResolveAsked struct{ CardID ID }

type PullInTerminal struct{ CardID ID }

type PullInTerminalRequested struct {
	CardID, WorktreeID ID
	Target             PushTarget
	Command            string
}

func PullMyselfCommand(t PushTarget) string {
	return "git rebase --autostash " + t.Remote + "/" + t.Branch
}

type ShipPullTabEnded struct{ CardID ID }

func PullResolvePrompt(it ApprovalItem, word string) string {
	if it.Step == nil || it.Step.Pull == nil {
		return ""
	}
	t := it.Step.Target.Remote + "/" + it.Step.Target.Branch
	n := 0
	for _, c := range it.Step.Overwrites {
		n += 1 + len(c.Brings)
	}
	return fmt.Sprintf("%s has %d %s not on this branch, and git expects conflicts with the work here in %s. "+
		"Rebase onto %s here and resolve them yourself: update_worktree won't do this rebase (its update brings the base, and where that conflicts it stages %q, a new %s tab). "+
		"git rebase %s doesn't stop before a file git ignores would be written over: read git status --ignored first. Commit the uncommitted changes first. Resolve the conflicts, run what checks the change, then propose it again on your card.",
		t, n, plural(n, "commit"), strings.Join(it.Step.Pull.Files, ", "), t, "Fix conflicts in "+it.Step.Target.Branch+" with "+word, word, t)
}

type ShipRunMoved struct {
	CardID, ItemID ID
	Check          PullCheck
}

type ShipPullAfterRun struct {
	CardID ID
	Pull   ApprovalItem
	At     time.Time
}

type ShipPullChecking struct{ CardID ID }

type ShipPullTold struct {
	CardID    ID
	Resolving bool
}

type ShipPRChanged struct {
	CardID, ItemID ID
	Words          string
}

type ShipCommitsArrived struct {
	CardID     ID
	From, Head string
	Commits    []ShipCommit
}

type ShipCommitsListed struct {
	CardID   ID
	Commits  []ShipCommit
	Base, On string
}

type RefreshShipRows struct {
	CardID ID
	Rows   []ApprovalItem
	At     time.Time
}

type ShipChecked struct {
	CardID ID
	At     time.Time
}

type ShipRolledBack struct {
	WorktreeID ID
	Paths      []string
	Changes    int
}

type RolledBack struct {
	Path    string `json:"path"`
	Changes int    `json:"changes,omitempty"`
}

func (r RolledBack) what() (string, bool) {
	switch r.Changes {
	case 0:
		return r.Path, false
	case 1:
		return "a change in " + r.Path, false
	}
	return fmt.Sprintf("%d changes in %s", r.Changes, r.Path), true
}

func (r RolledBack) Words() string {
	what, many := r.what()
	return "You rolled back " + what + ": the commit no longer has " + itOrThem(many)
}

func (r RolledBack) AgentWords() string {
	what, many := r.what()
	return "the user rolled back " + what + ": your commit step no longer has " + itOrThem(many)
}

func itOrThem(many bool) string {
	if many {
		return "them"
	}
	return "it"
}

func (c ApprovalCard) ShipRolledBackOf() []RolledBack {
	var out []RolledBack
	for _, it := range c.Items {
		if it.Kind == KindCommit && it.Step != nil {
			out = append(out, it.Step.RolledBack...)
		}
	}
	return out
}

type UndoCommit struct {
	WorktreeID ID
	OID        string
	Pins       *DraftPins
}

type PinRequested struct {
	WorktreeID     ID
	Paths          []string
	Newer          bool
	CardID, ItemID ID
}

type CardReadAgainRequested struct{ CardID ID }

type UndoCommitRequested struct {
	WorktreeID ID
	OID        string
	Pins       *DraftPins
}

func (TakeNewerOnDisk) isCommand()       {}
func (TickStepFiles) isCommand()         {}
func (PinFiles) isCommand()              {}
func (SetDiskBlobs) isCommand()          {}
func (NotASecret) isCommand()            {}
func (SaveGitIdentity) isCommand()       {}
func (GitIdentityNotSaved) isCommand()   {}
func (SetCommitIdentity) isCommand()     {}
func (ReadCardAgain) isCommand()         {}
func (MarkCardStale) isCommand()         {}
func (ShipRemoteMoved) isCommand()       {}
func (ShipPullTold) isCommand()          {}
func (ShipPullChecking) isCommand()      {}
func (ShipRunMoved) isCommand()          {}
func (ShipPullAfterRun) isCommand()      {}
func (ShipPullTabEnded) isCommand()      {}
func (AskPullResolve) isCommand()        {}
func (PullInTerminal) isCommand()        {}
func (PullResolveAsked) isEvent()        {}
func (PullInTerminalRequested) isEvent() {}
func (ShipCommitsArrived) isCommand()    {}
func (ShipCommitsListed) isCommand()     {}
func (ShipPRChanged) isCommand()         {}
func (UndoCommit) isCommand()            {}
func (ShipRolledBack) isCommand()        {}
func (RefreshShipRows) isCommand()       {}
func (ShipChecked) isCommand()           {}

func (PinRequested) isEvent()           {}
func (CardReadAgainRequested) isEvent() {}
func (UndoCommitRequested) isEvent()    {}

func (a *applier) applyShip(cmd Command) error {
	switch c := cmd.(type) {
	case OpenShip:
		return a.openShip(c, true)
	case NameNewBranch:
		return a.nameNewBranch(c)
	case ShipWorktree:
		return a.shipWorktree(c)
	case ShipDraftFailed:
		delete(a.s.ShipDrafts, c.WorktreeID)
		if a.s.ShipDraftErrs == nil {
			a.s.ShipDraftErrs = map[ID]string{}
		}
		a.s.ShipDraftErrs[c.WorktreeID] = c.Err
		a.emit(ApprovalsChanged{})
		return nil
	case TakeNewerOnDisk:
		_, wt := a.s.worktree(c.WorktreeID)
		if wt == nil {
			return NotFoundError{"worktree", c.WorktreeID}
		}
		paths := c.Paths
		if c.CardID != "" {
			it, _, err := a.commitStep(c.CardID, c.ItemID)
			if err != nil {
				return err
			}
			if len(paths) == 0 {
				paths = it.CommitDraft().NewerOnDisk()
			}
		} else if len(paths) == 0 {
			paths = wt.Changes.NewerOnDisk()
		}
		if len(paths) == 0 {
			return ValidationError{"no file is newer on disk"}
		}
		a.emit(PinRequested{WorktreeID: wt.ID, Paths: paths, Newer: true, CardID: c.CardID, ItemID: c.ItemID})
		return nil
	case TickStepFiles:
		it, card, err := a.commitStep(c.CardID, c.ItemID)
		if err != nil {
			return err
		}
		step := *it.Step
		var pin []string
		for _, p := range c.Paths {
			if !c.On {
				step.Unticked = add(step.Unticked, p)
				continue
			}
			step.Unticked = remove(step.Unticked, p)
			if _, ok := pinIndex(sortedPins(step.Pins), p); !ok {
				pin = append(pin, p)
			}
		}
		it.Step = &step
		if len(step.Unticked) == 0 {
			it.Step.Unticked = nil
		}
		if _, wt := a.s.worktree(step.Worktree); wt != nil {
			a.syncSecrets(wt)
		}
		a.emit(ApprovalsChanged{card.ID})
		if len(pin) > 0 {
			a.emit(PinRequested{WorktreeID: step.Worktree, Paths: pin, CardID: card.ID, ItemID: it.ID})
		}
		if card.itemByRef(RefPull) >= 0 {
			a.emit(CardReadAgainRequested{card.ID})
		}
		return nil
	case PinFiles:
		_, wt := a.s.worktree(c.WorktreeID)
		if wt == nil {
			return NotFoundError{"worktree", c.WorktreeID}
		}
		if c.CardID != "" {
			it, card, err := a.commitStep(c.CardID, c.ItemID)
			if err != nil {
				return err
			}
			step := *it.Step
			step.Pins = sortedPins(step.Pins)
			for _, f := range c.Files {
				f.Disk = ""
				step.Pins = putPin(step.Pins, f)
				if !slices.Contains(step.Files, f.Path) {
					step.Files = append(slices.Clone(step.Files), f.Path)
				}
				if c.Newer {
					wt.Review.Marks = slices.DeleteFunc(wt.Review.Marks, func(m ReviewMark) bool { return m.Path == f.Path })
				}
			}
			it.Step = &step
			if c.Newer {
				tookNewer(card, c.Files)
			}
			if len(wt.Review.Marks) == 0 {
				wt.Review.Marks = nil
			}
			a.syncSecrets(wt)
			a.emit(ApprovalsChanged{card.ID})
			if c.Newer {
				a.emit(ReviewChanged{wt.ID})
			}
			return nil
		}
		ch := &wt.Changes
		for _, f := range c.Files {
			f.Disk = ""
			ch.Pinned = putPin(ch.Pinned, f)
			if c.Newer {
				ch.UserPinned = true
				wt.Review.Marks = slices.DeleteFunc(wt.Review.Marks, func(m ReviewMark) bool { return m.Path == f.Path })
			}
		}
		if len(wt.Review.Marks) == 0 {
			wt.Review.Marks = nil
		}
		a.emit(ChangesChanged{wt.ID})
		if c.Newer {
			a.emit(ReviewChanged{wt.ID})
		}
		return nil
	case SetDiskBlobs:
		_, wt := a.s.worktree(c.WorktreeID)
		if wt == nil {
			return NotFoundError{"worktree", c.WorktreeID}
		}
		if markNewer(wt.Changes.Pinned, c.Disk) {
			a.emit(ChangesChanged{wt.ID})
		}
		for i := range a.s.Approvals {
			card := &a.s.Approvals[i]
			if card.ShipFor() != wt.ID || !card.Open() {
				continue
			}
			for j := range card.Items {
				it := &card.Items[j]
				if it.Kind != KindCommit || it.Step == nil || len(it.Step.Pins) == 0 {
					continue
				}
				pins := slices.Clone(it.Step.Pins)
				if markNewer(pins, c.Disk) {
					step := *it.Step
					step.Pins = pins
					it.Step = &step
					a.emit(ApprovalsChanged{card.ID})
				}
			}
		}
		return nil
	case SaveGitIdentity:
		if _, wt := a.s.worktree(c.WorktreeID); wt == nil {
			return NotFoundError{"worktree", c.WorktreeID}
		}
		name, email := strings.TrimSpace(c.Name), strings.TrimSpace(c.Email)
		if name == "" || email == "" {
			return ValidationError{"git needs both a name and an email"}
		}
		a.identityFacts(c.WorktreeID, func(f RowFact, _ *ShipStep) RowFact {
			f.Saving, f.Failed = true, ""
			return f
		})
		a.emit(SaveGitIdentityRequested{WorktreeID: c.WorktreeID, Name: name, Email: email})
		return nil
	case GitIdentityNotSaved:
		a.identityFacts(c.WorktreeID, func(f RowFact, _ *ShipStep) RowFact {
			f.Saving, f.Failed = false, c.Why
			return f
		})
		return nil
	case SetCommitIdentity:
		if c.Identity == "" {
			return nil
		}
		a.identityFacts(c.WorktreeID, func(_ RowFact, step *ShipStep) RowFact {
			if step != nil {
				step.Identity = c.Identity
			}
			return IdentityFact(c.Identity)
		})
		return nil
	case NotASecret:
		_, wt := a.s.worktree(c.WorktreeID)
		if wt == nil {
			return NotFoundError{"worktree", c.WorktreeID}
		}
		if c.Key == "" {
			return ValidationError{"which finding?"}
		}
		wt.Changes.NotSecrets = add(wt.Changes.NotSecrets, c.Key)
		for i := range a.s.Approvals {
			card := &a.s.Approvals[i]
			if card.ShipFor() != wt.ID {
				continue
			}
			for j := range card.Items {
				it := &card.Items[j]
				n := len(it.Facts)
				it.Facts = slices.DeleteFunc(it.Facts, func(f RowFact) bool { return f.Kind == FactSecret && f.Key == c.Key })
				if len(it.Facts) != n {
					a.emit(ApprovalsChanged{card.ID})
				}
			}
		}
		a.emit(ChangesChanged{wt.ID})
		return nil
	case ReadCardAgain:
		card := a.s.card(c.CardID)
		if card == nil {
			return NotFoundError{"approval card", c.CardID}
		}
		if !card.Open() {
			return ValidationError{"the card was already decided"}
		}
		a.emit(CardReadAgainRequested{card.ID})
		return nil
	case ShipRolledBack:
		return a.shipRolledBack(c)
	case ShipChecked:
		card := a.s.card(c.CardID)
		if card == nil {
			return NotFoundError{"approval card", c.CardID}
		}
		if c.At.After(card.Checked) {
			card.Checked = c.At
			a.emit(ApprovalsChanged{card.ID})
		}
		return nil
	case MarkCardStale:
		card := a.s.card(c.CardID)
		if card == nil {
			return NotFoundError{"approval card", c.CardID}
		}
		if card.Stale == c.Why {
			return nil
		}
		card.Stale = c.Why
		a.emit(ApprovalsChanged{card.ID})
		return nil
	case ShipPRChanged:
		card := a.s.card(c.CardID)
		if card == nil {
			return NotFoundError{"approval card", c.CardID}
		}
		i := card.itemIndex(c.ItemID)
		if i < 0 {
			return NotFoundError{"approval item", c.ItemID}
		}
		if card.Items[i].PRNow == c.Words {
			return nil
		}
		card.Items[i].PRNow = c.Words
		a.emit(ApprovalsChanged{card.ID})
		return nil
	case ShipCommitsArrived:
		card := a.s.card(c.CardID)
		if card == nil {
			return NotFoundError{"approval card", c.CardID}
		}
		if !card.Open() || card.ShipHead() != c.From || c.Head == c.From {
			return nil
		}
		holder, push := -1, -1
		for i := range card.Items {
			it := &card.Items[i]
			if !it.Kind.Ships() || it.Step == nil {
				continue
			}
			st := *it.Step
			if st.Head == c.From {
				st.Head = c.Head
			}
			if st.Sha == c.From {
				st.Sha = c.Head
			}
			it.Step = &st
			if holder < 0 && len(st.Commits) > 0 {
				holder = i
			}
			if push < 0 && it.Kind == KindPush {
				push = i
			}
		}
		if holder < 0 {
			holder = push
		}
		if holder < 0 {
			holder = card.firstCommitStep()
		}
		if holder >= 0 {
			st := *card.Items[holder].Step
			fresh := slices.Clone(c.Commits)
			for i := range fresh {
				fresh[i].New = true
			}
			st.Commits = append(fresh, st.Commits...)
			card.Items[holder].Step = &st
		}
		a.emit(ApprovalsChanged{card.ID})
		return nil
	case ShipCommitsListed:
		card := a.s.card(c.CardID)
		if card == nil {
			return NotFoundError{"approval card", c.CardID}
		}
		for _, rows := range [][]ApprovalItem{card.Items, card.Next} {
			for i := range rows {
				it := &rows[i]
				if !it.Kind.Ships() || it.Step == nil || len(it.Step.Commits) == 0 && it.Kind != KindPush {
					continue
				}
				st := *it.Step
				commits := slices.Clone(c.Commits)
				for j := range commits {
					commits[j].New = slices.ContainsFunc(st.Commits, func(o ShipCommit) bool { return o.OID == commits[j].OID && o.New })
				}
				st.Commits, st.CommitsBase, st.CommitsOn = commits, c.Base, c.On
				it.Step = &st
			}
		}
		a.emit(ApprovalsChanged{card.ID})
		return nil
	case ShipRemoteMoved:
		card := a.s.card(c.CardID)
		if card == nil {
			return NotFoundError{"approval card", c.CardID}
		}
		i := card.itemIndex(c.ItemID)
		if i < 0 || card.Items[i].Step == nil {
			return NotFoundError{"approval item", c.ItemID}
		}
		st := *card.Items[i].Step
		if c.Head == st.RemoteHead {
			c.Head, c.Arrived = "", 0
		}
		if st.RemoteNow == c.Head && st.Arrived == c.Arrived {
			return nil
		}
		st.RemoteNow, st.Arrived = c.Head, c.Arrived
		card.Items[i].Step = &st
		a.emit(ApprovalsChanged{card.ID})
		return nil
	case ShipPullChecking:
		card := a.s.card(c.CardID)
		if card == nil {
			return NotFoundError{"approval card", c.CardID}
		}
		if !card.Open() {
			return nil
		}
		if j := card.itemByRef(RefPull); j >= 0 && card.Items[j].Step != nil {
			pst := *card.Items[j].Step
			pc := PullCheck{Verdict: PullChecking, Since: a.now}
			if pst.Pull != nil {
				pc.ByBento = pst.Pull.ByBento
			}
			pst.Pull = &pc
			card.Items[j].Step, card.Items[j].Problem = &pst, PullProblem(&pc, card.CallerName)
		} else if i := card.itemByRef(RefPush); i >= 0 && card.Items[i].Problem == "" && card.Items[i].Step != nil {
			st := card.Items[i].Step
			card.Items[i].Problem = fmt.Sprintf("checking whether a pull of %d new %s from %s is clean", st.Arrived, plural(st.Arrived, "commit"), st.Target.Remote+"/"+st.Target.Branch)
		}
		a.emit(ApprovalsChanged{card.ID})
		return nil
	case ShipRunMoved:
		card := a.s.card(c.CardID)
		if card == nil {
			return NotFoundError{"approval card", c.CardID}
		}
		i := card.itemIndex(c.ItemID)
		if i < 0 || card.Items[i].Step == nil {
			return NotFoundError{"approval item", c.ItemID}
		}
		st := *card.Items[i].Step
		check := c.Check
		st.RunMoved = &check
		card.Items[i].Step = &st
		a.emit(ApprovalsChanged{card.ID})
		return nil
	case ShipPullAfterRun:
		return a.pullAfterRun(c)
	case AskPullResolve:
		card := a.s.card(c.CardID)
		if card == nil {
			return NotFoundError{"approval card", c.CardID}
		}
		j := card.itemByRef(RefPull)
		if j < 0 || card.Items[j].Step == nil || card.Items[j].Step.Pull == nil || card.Items[j].Step.Pull.Verdict != PullConflicts {
			return ValidationError{"no conflicts to resolve"}
		}
		st := *card.Items[j].Step
		pc := *st.Pull
		pc.Heard, pc.Told = false, false
		st.Pull = &pc
		card.Items[j].Step = &st
		a.emit(ApprovalsChanged{card.ID})
		a.emit(PullResolveAsked{card.ID})
		return nil
	case PullInTerminal:
		card := a.s.card(c.CardID)
		if card == nil {
			return NotFoundError{"approval card", c.CardID}
		}
		j := card.itemByRef(RefPull)
		if j < 0 || card.Items[j].Step == nil {
			return ValidationError{"the card has no Pull step"}
		}
		st := *card.Items[j].Step
		cmd := PullMyselfCommand(st.Target)
		pc := PullCheck{}
		if st.Pull != nil {
			pc = *st.Pull
		}
		pc.InTab = cmd
		st.Pull = &pc
		card.Items[j].Step, card.Items[j].Problem = &st, PullProblem(&pc, card.CallerName)
		a.emit(ApprovalsChanged{card.ID})
		a.emit(PullInTerminalRequested{CardID: card.ID, WorktreeID: st.Worktree, Target: st.Target, Command: cmd})
		return nil
	case ShipPullTabEnded:
		card := a.s.card(c.CardID)
		if card == nil {
			return NotFoundError{"approval card", c.CardID}
		}
		j := card.itemByRef(RefPull)
		if j < 0 || card.Items[j].Step == nil || card.Items[j].Step.Pull == nil || card.Items[j].Step.Pull.InTab == "" {
			return nil
		}
		st := *card.Items[j].Step
		pc := *st.Pull
		pc.InTab = ""
		st.Pull = &pc
		card.Items[j].Step, card.Items[j].Problem = &st, PullProblem(&pc, card.CallerName)
		a.emit(ApprovalsChanged{card.ID})
		return nil
	case ShipPullTold:
		card := a.s.card(c.CardID)
		if card == nil {
			return NotFoundError{"approval card", c.CardID}
		}
		j := card.itemByRef(RefPull)
		if j < 0 || card.Items[j].Step == nil || card.Items[j].Step.Pull == nil {
			return NotFoundError{"pull step", c.CardID}
		}
		st := *card.Items[j].Step
		pc := *st.Pull
		pc.Told, pc.Heard = c.Resolving, true
		st.Pull = &pc
		callee := card.CallerName
		if ag, ok := a.s.AgentForPane(card.Caller); ok && ag.Name != "" {
			callee = ag.Name
		}
		card.Items[j].Step, card.Items[j].Problem = &st, PullProblem(&pc, callee)
		a.emit(ApprovalsChanged{card.ID})
		return nil
	case RefreshShipRows:
		card := a.s.card(c.CardID)
		if card == nil {
			return NotFoundError{"approval card", c.CardID}
		}
		if !card.Open() {
			return ValidationError{"the card was already decided"}
		}
		pulls := false
		for _, r := range c.Rows {
			pulls = pulls || r.Kind == KindPull
			i := card.itemByRef(r.Ref)
			if i < 0 && r.Kind == KindPull {
				at := card.itemByRef(RefPush)
				if at < 0 {
					continue
				}
				card.Items = slices.Insert(card.Items, at, a.newItem(card, r))
				continue
			}
			if i < 0 {
				continue
			}
			it := &card.Items[i]
			if it.mergeUnread() && !r.mergeUnread() && r.Param("method") != "" {
				it.Params["method"] = r.Param("method")
			}
			it.Step, it.Facts, it.Needs, it.Danger = r.Step, r.Facts, r.Needs, r.Danger
			if r.Title != "" {
				it.Title = r.Title
			}
			it.Detail, it.Problem = r.Detail, r.Problem
			if r.Verb != "" {
				it.Verb = r.Verb
			}
			setCannot(it, r.Cannot)
			if r.TickWhy != "" && it.TickWhy == "" {
				it.Off, it.OffWhy = true, r.TickWhy
			}
			it.TickWhy = r.TickWhy
		}
		if j := card.itemByRef(RefPull); j >= 0 && !pulls && slices.ContainsFunc(c.Rows, func(r ApprovalItem) bool { return r.Kind == KindPush }) {
			card.Items = slices.Delete(card.Items, j, j+1)
		}
		card.Stale = ""
		if !c.At.IsZero() {
			card.Checked = c.At
		}
		a.emit(ApprovalsChanged{card.ID})
		return nil
	case UndoCommit:
		if _, wt := a.s.worktree(c.WorktreeID); wt == nil {
			return NotFoundError{"worktree", c.WorktreeID}
		}
		if c.OID == "" {
			return ValidationError{"which commit?"}
		}
		a.emit(UndoCommitRequested(c))
		return nil
	}
	return ErrUnknownCommand
}

func markNewer(pins []PinnedFile, disk map[string]string) bool {
	changed := false
	for i := range pins {
		p := &pins[i]
		d, ok := disk[p.Path]
		if !ok || p.Blob == "" && !p.Gone {
			continue
		}
		newer := ""
		if p.Gone && d != "gone" || !p.Gone && d != p.Blob {
			newer = d
		}
		if p.Disk != newer {
			p.Disk, changed = newer, true
		}
	}
	return changed
}

func (a *applier) commitStep(cardID, itemID ID) (*ApprovalItem, *ApprovalCard, error) {
	card := a.s.card(cardID)
	if card == nil {
		return nil, nil, NotFoundError{"approval card", cardID}
	}
	i := card.itemIndex(itemID)
	if i < 0 {
		return nil, nil, NotFoundError{"approval item", itemID}
	}
	it := &card.Items[i]
	stopped := card.State == CardDone && it.Result != ResultDone && it.Result != ResultRejected
	if !card.Open() && !stopped {
		return nil, nil, ValidationError{"the card was already decided"}
	}
	if it.Kind != KindCommit || it.Step == nil {
		return nil, nil, ValidationError{it.Title + " is no commit step"}
	}
	return it, card, nil
}

func (a *applier) shipRefused(c StageApproval) error {
	for _, it := range c.Items {
		if it.Kind.Ships() && it.Step != nil {
			if _, wt := a.s.worktree(it.Step.Worktree); wt == nil {
				return NotFoundError{"worktree", it.Step.Worktree}
			}
		}
	}
	return nil
}

func (a *applier) shipStaged(card *ApprovalCard) {
	for i := range card.Items {
		it := &card.Items[i]
		if !it.Kind.Ships() || it.Step == nil {
			continue
		}
		commitMessageParam(it)
		for _, cm := range it.Step.Commits {
			key := RewordKey(cm.OID)
			if cm.Pushed {
				it.Editable = remove(it.Editable, key)
				delete(it.Params, key)
				continue
			}
			it.Editable = add(it.Editable, key)
			if it.Params == nil {
				it.Params = map[string]string{}
			}
			if _, ok := it.Params[key]; !ok {
				it.Params[key] = cm.Message
			}
		}
	}
	if _, wt := a.s.worktree(card.ShipFor()); wt != nil {
		a.syncSecrets(wt)
		if t := shipTabOf(wt); t != nil {
			t.Title = ShipTabTitleOf(*card, wt.Branch)
		}
	}
}

const ParamMessage = "message"

func commitMessageParam(it *ApprovalItem) {
	if it.Kind != KindCommit || it.Step == nil {
		return
	}
	if !pinsSorted(it.Step.Pins) {
		step := *it.Step
		step.Pins = sortedPins(step.Pins)
		it.Step = &step
	}
	if _, ok := it.Params[ParamMessage]; !ok {
		if it.Params == nil {
			it.Params = map[string]string{}
		} else {
			it.Params = maps.Clone(it.Params)
		}
		it.Params[ParamMessage] = it.Step.Message
	}
	if !slices.Contains(it.Editable, ParamMessage) {
		it.Editable = append(slices.Clone(it.Editable), ParamMessage)
	}
}

func (it ApprovalItem) CommitMessage() string {
	if m, ok := it.Params[ParamMessage]; ok {
		return m
	}
	if it.Step != nil {
		return it.Step.Message
	}
	return ""
}

func (it ApprovalItem) CommitDraft() Changes {
	if it.Step == nil {
		return Changes{Pinned: []PinnedFile{}}
	}
	pins := it.Step.Pins
	if !pinsSorted(pins) {
		pins = sortedPins(pins)
	}
	if pins == nil {
		pins = []PinnedFile{}
	}
	return Changes{Pinned: pins, Unticked: it.Step.Unticked, Message: it.CommitMessage()}
}

func (c ApprovalCard) CommitSteps() []ApprovalItem {
	var out []ApprovalItem
	for _, it := range c.Items {
		if it.Kind == KindCommit && it.Step != nil {
			out = append(out, it)
		}
	}
	return out
}

func (a *applier) syncSecrets(wt *Worktree) {
	for i := range a.s.Approvals {
		card := &a.s.Approvals[i]
		if card.ShipFor() != wt.ID || !card.Open() {
			continue
		}
		changed := false
		for j := range card.Items {
			it := &card.Items[j]
			draft := it.CommitDraft()
			for k := range it.Facts {
				f := &it.Facts[k]
				if f.Kind != FactSecret || f.Path == "" {
					continue
				}
				if out := !draft.Ticked(f.Path, false); out != f.Unticked {
					f.Unticked, changed = out, true
				}
			}
		}
		if changed {
			a.emit(ApprovalsChanged{card.ID})
		}
	}
}

func (a *applier) shipRolledBack(c ShipRolledBack) error {
	_, wt := a.s.worktree(c.WorktreeID)
	if wt == nil {
		return NotFoundError{"worktree", c.WorktreeID}
	}
	var card *ApprovalCard
	for i := len(a.s.Approvals) - 1; i >= 0; i-- {
		if x := &a.s.Approvals[i]; x.ShipFor() == wt.ID && x.Open() {
			card = x
			break
		}
	}
	if card == nil {
		return nil
	}
	for i := range card.Items {
		it := &card.Items[i]
		if it.Kind != KindCommit || it.Step == nil || it.Result == ResultDone {
			continue
		}
		step := *it.Step
		step.RolledBack = slices.Clone(step.RolledBack)
		draft := it.CommitDraft()
		var pinned []string
		for _, p := range c.Paths {
			if _, pin := draft.Pin(p); !pin {
				continue
			}
			pinned = append(pinned, p)
			j := slices.IndexFunc(step.RolledBack, func(r RolledBack) bool { return r.Path == p })
			switch {
			case j < 0:
				step.RolledBack = append(step.RolledBack, RolledBack{Path: p, Changes: c.Changes})
			case c.Changes == 0 || step.RolledBack[j].Changes == 0:
				step.RolledBack[j].Changes = 0
			default:
				step.RolledBack[j].Changes += c.Changes
			}
		}
		if len(pinned) == 0 {
			continue
		}
		it.Step = &step
		a.emit(ApprovalsChanged{card.ID})
		a.emit(PinRequested{WorktreeID: wt.ID, Paths: pinned, Newer: true, CardID: card.ID, ItemID: it.ID})
	}
	return nil
}

func (it ApprovalItem) RemoteMoved() string {
	if it.Step == nil || it.Step.Arrived == 0 {
		return ""
	}
	return fmt.Sprintf("%s moved · %d new %s", it.Step.Target.Remote, it.Step.Arrived, plural(it.Step.Arrived, "commit"))
}

func (c ApprovalCard) ShipHead() string {
	for _, it := range c.Items {
		if it.Kind == KindCommit && it.Step != nil && it.Step.Head != "" {
			return it.Step.Head
		}
	}
	for _, it := range c.Items {
		if it.Kind == KindPush && it.Step != nil {
			return it.Step.Sha
		}
	}
	return ""
}

func (c *ApprovalCard) firstCommitStep() int {
	return slices.IndexFunc(c.Items, func(it ApprovalItem) bool { return it.Kind == KindCommit && it.Step != nil })
}
