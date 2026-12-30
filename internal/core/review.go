package core

import (
	"cmp"
	"fmt"
	"path"
	"slices"
	"strings"
	"time"
)

type Review struct {
	Threads          []Thread     `json:"threads,omitempty"`
	Marks            []ReviewMark `json:"marks,omitempty"`
	BatchInstruction string       `json:"batchInstruction,omitempty"`
	Note             *NoteDraft   `json:"note,omitempty"`
	Seen             SeenMarks    `json:"seen,omitempty"`
	Viewed           *ViewedSync  `json:"viewed,omitempty"`
}

type NoteDraft struct {
	Context    ThreadContext `json:"context,omitzero"`
	Path       string        `json:"path,omitempty"`
	HunkID     string        `json:"hunkId,omitempty"`
	Start      int           `json:"start,omitempty"`
	End        int           `json:"end,omitempty"`
	Side       ThreadSide    `json:"side,omitempty"`
	Quote      []string      `json:"quote,omitempty"`
	Before     []string      `json:"before,omitempty"`
	After      []string      `json:"after,omitempty"`
	Place      string        `json:"place,omitempty"`
	Text       string        `json:"text,omitempty"`
	Suggestion string        `json:"suggestion,omitempty"`
}

type ReviewMark struct {
	Path    string   `json:"path"`
	Hash    string   `json:"hash"`
	Hunks   []string `json:"hunks,omitempty"`
	Content string   `json:"content,omitempty"`
}

func (r Review) MarkIn(keys []string, hash, content string) MarkState {
	state := NotReviewed
	for _, k := range keys {
		m, ok := r.MarkFor(k)
		if !ok {
			continue
		}
		if content != "" && m.Content == content || hash != "" && m.Hash == hash {
			return Reviewed
		}
		state = Stale
	}
	return state
}

func (r Review) MarkFor(key string) (ReviewMark, bool) {
	for _, m := range r.Marks {
		if m.Path == key {
			return m, true
		}
	}
	return ReviewMark{}, false
}

type ThreadSide string

const (
	SideNew ThreadSide = "new"
	SideOld ThreadSide = "old"
)

type ThreadState string

const (
	ThreadInBatch ThreadState = "batched"
	threadDraft   ThreadState = "draft"
	ThreadOutbox  ThreadState = "outbox"
	ThreadSent    ThreadState = "sent"
	ThreadWorking ThreadState = "working"
	ThreadDone    ThreadState = "done"
)

type ContextKind string

const (
	ContextChanges ContextKind = ""
	ContextBranch  ContextKind = "branch"
	ContextPR      ContextKind = "pr"
	ContextFile    ContextKind = "file"
	ContextCard    ContextKind = "card"
	ContextCommit  ContextKind = "commit"
)

type ThreadContext struct {
	Kind   ContextKind `json:"kind,omitempty"`
	PR     int         `json:"pr,omitempty"`
	Base   string      `json:"base,omitempty"`
	Commit string      `json:"commit,omitempty"`
	Range  string      `json:"range,omitempty"`
	Ref    string      `json:"ref,omitempty"`
	Field  string      `json:"field,omitempty"`
}

func (c ThreadContext) Same(o ThreadContext) bool {
	if c.Kind == ContextCommit {
		return o.Kind == ContextCommit && c.Commit == o.Commit
	}
	return c.Kind == o.Kind && c.PR == o.PR
}

func (t Thread) batchGroup(ownPR int) int {
	if t.Shared(ownPR) || t.Context.Kind != ContextPR {
		return 0
	}
	return 1 + t.Context.PR
}

type Thread struct {
	ID         ID            `json:"id"`
	Context    ThreadContext `json:"context,omitzero"`
	Path       string        `json:"path"`
	HunkID     string        `json:"hunkId,omitempty"`
	Start      int           `json:"start"`
	End        int           `json:"end"`
	Side       ThreadSide    `json:"side"`
	Quote      []string      `json:"quote,omitempty"`
	Before     []string      `json:"before,omitempty"`
	After      []string      `json:"after,omitempty"`
	Comments   []Comment     `json:"comments"`
	AgentID    ID            `json:"agentId,omitempty"`
	State      ThreadState   `json:"state"`
	Resolved   bool          `json:"resolved,omitempty"`
	Created    time.Time     `json:"created"`
	Updated    time.Time     `json:"updated"`
	Source     ThreadSource  `json:"source,omitempty"`
	URL        string        `json:"url,omitempty"`
	Outdated   bool          `json:"outdated,omitempty"`
	Suggestion string        `json:"suggestion,omitempty"`
}

func (t Thread) OnCard() bool { return t.Context.Kind == ContextCard }

func (t Thread) Shared(ownPR int) bool {
	if t.Source == SourceGitHub {
		return false
	}
	return t.Context.OwnCode(ownPR)
}

func (c ThreadContext) OwnCode(ownPR int) bool {
	if c.Kind == ContextCommit {
		return false
	}
	return c.Kind != ContextPR || (ownPR != 0 && c.PR == ownPR)
}

func (t Thread) InBatch() bool { return t.State == ThreadInBatch || t.State == threadDraft }

type ThreadSource string

const (
	SourceLocal  ThreadSource = ""
	SourceGitHub ThreadSource = "github"
)

type Comment struct {
	Author string    `json:"author"`
	Body   string    `json:"body"`
	At     time.Time `json:"at"`
}

type SendMode string

const (
	SendWhenDone SendMode = "whenDone"
	SendNow      SendMode = "now"
	AddToBatch   SendMode = "batch"
)

type OutboxItem struct {
	ID          ID            `json:"id"`
	WorktreeID  ID            `json:"worktreeId"`
	ThreadIDs   []ID          `json:"threadIds"`
	Instruction string        `json:"instruction,omitempty"`
	Text        string        `json:"text,omitempty"`
	Images      []PromptImage `json:"images,omitempty"`
	CardID      ID            `json:"cardId,omitempty"`
	Late        bool          `json:"late,omitempty"`
	Note        bool          `json:"note,omitempty"`
	Now         bool          `json:"now,omitempty"`
	Forced      bool          `json:"forced,omitempty"`
	Typed       time.Time     `json:"typed,omitzero"`
	TypedAs     string        `json:"typedAs,omitempty"`
	Reported    time.Time     `json:"reported,omitzero"`
	Sends       int           `json:"sends,omitempty"`
	PR          int           `json:"pr,omitempty"`
	ByOthers    bool          `json:"byOthers,omitempty"`
	Resume      bool          `json:"resume,omitempty"`
	FirstTask   bool          `json:"firstTask,omitempty"`
	Offered     Offered       `json:"offered,omitempty"`
	Partway     bool          `json:"partway,omitempty"`
	Bentos      bool          `json:"bentos,omitempty"`
	Ship        bool          `json:"ship,omitempty"`
	Created     time.Time     `json:"created"`
	Delivering  bool          `json:"-"`
	Written     bool          `json:"written,omitempty"`
	Reading     bool          `json:"-"`
	Goes        bool          `json:"-"`
}

func (it OutboxItem) BentosWords() bool {
	return it.Bentos || it.CardID != "" || it.Late || it.Note || it.Resume || it.PR != 0 || len(it.ThreadIDs) > 0
}

func (it OutboxItem) ownLine() bool {
	return it.Resume || it.Note || it.Bentos && it.ByOthers
}

func OutboxNoun(items []OutboxItem) (one, many string) {
	kind := func(it OutboxItem) int {
		switch {
		case it.CardID != "":
			return 1
		case it.Late:
			return 4
		case it.Note:
			return 5
		case it.Text != "":
			return 2
		}
		return 3
	}
	k := 0
	for _, it := range items {
		switch {
		case k == 0:
			k = kind(it)
		case k != kind(it):
			return "message", "messages"
		}
	}
	switch k {
	case 1:
		return "answer to its card", "answers to its cards"
	case 2:
		return "prompt", "prompts"
	case 4:
		return "answer to its call", "answers to its calls"
	case 5:
		return "note from bento", "notes from bento"
	}
	return "review message", "review messages"
}

func (a Agent) Held() bool { return a.Status == Blocked || a.Prompting }

type AddThread struct {
	WorktreeID    ID
	Context       ThreadContext
	Path          string
	HunkID        string
	Start, End    int
	Side          ThreadSide
	Quote         []string
	Before, After []string
	Body          string
	AgentID       ID
	NewAgent      bool
	Mode          SendMode
	Source        ThreadSource
	URL           string
	Comments      []Comment
	Suggestion    string
}

type ReplyThread struct {
	WorktreeID ID
	ThreadID   ID
	Body       string
	Author     string
}

type EditThread struct {
	WorktreeID ID
	ThreadID   ID
	Body       string
	Suggestion *string
}

type RepointThread struct {
	WorktreeID    ID
	ThreadID      ID
	Context       ThreadContext
	Path          string
	HunkID        string
	Start, End    int
	Side          ThreadSide
	Quote         []string
	Before, After []string
}

type SetNoteDraft struct {
	WorktreeID ID
	Draft      *NoteDraft
}

type ResolveThread struct {
	WorktreeID ID
	ThreadID   ID
	Resolved   bool
}

type DeleteThread struct {
	WorktreeID ID
	ThreadID   ID
}

type SendThread struct {
	WorktreeID ID
	ThreadID   ID
	AgentID    ID
	NewAgent   bool
	Mode       SendMode
}

type SetBatchInstruction struct {
	WorktreeID ID
	Text       string
}

type SendBatch struct {
	WorktreeID  ID
	ThreadIDs   []ID
	AgentID     ID
	NewAgent    bool
	Instruction string
	Now         bool
	OwnPR       int
}

type DiscardBatch struct{ WorktreeID ID }

const ThreadsNoticeKind = "threads-deleted"

const ThreadUndoFor = 10 * time.Second

type RestoreThreads struct {
	WorktreeID  ID
	Threads     []Thread
	Instruction string
}

type RestoreDraft struct{ Draft int }

type CloseUnsaved struct{}

type RemoveOutboxItem struct {
	AgentID ID
	ItemID  ID
	Unsent  bool
}

type RestoreOutboxItem struct {
	AgentID ID
	Item    OutboxItem
	At      int
}

type SendOutboxNow struct {
	AgentID, Item ID
	All           bool
}

type RetextShipAsk struct {
	AgentID, ItemID ID
	Text            string
}

type SetAgentUnsent struct {
	AgentID ID
	Unsent  bool
}

type OutboxDelivered struct {
	AgentID ID
	ItemIDs []ID
	Early   string
}

type OutboxDelivering struct {
	AgentID, ItemID ID
}

type OutboxWriting struct {
	AgentID, ItemID ID
}

type AgentSetActivity struct {
	AgentID   ID
	Activity  string
	Prompting bool
	Command   string
}

type AgentSetRunning struct {
	AgentID ID
	Running []string
}

type CheckHooks struct{ AgentID ID }

type HookChecked struct {
	AgentID ID
	Started time.Time
	Err     string
}

type HookCheck struct {
	Running, Done bool
	Err           string
}

const SilentAfter = 30 * time.Second

func (ag Agent) Silent(now time.Time) bool {
	return !ag.Ready && ag.StartAsks == "" && !ag.StartedAt.IsZero() && now.Sub(ag.SilentFrom()) >= SilentAfter
}

func (ag Agent) SilentFrom() time.Time {
	if ag.AnsweredAt.After(ag.StartedAt) {
		return ag.AnsweredAt
	}
	return ag.StartedAt
}

func (ag Agent) HeldFrom() time.Time {
	from := ag.SilentFrom()
	for i := range ag.Outbox {
		if it := &ag.Outbox[i]; it.WaitsForWord() && it.Typed.After(from) {
			from = it.Typed
		}
	}
	return from
}

type HookCheckRequested struct {
	AgentID, PaneID ID
	Started         time.Time
}

type AgentHoldsTask struct{ AgentID ID }

type AgentStartAsks struct {
	AgentID ID
	What    string
}

type AgentReady struct{ AgentID ID }

type AgentEdited struct {
	AgentID ID
	Path    string
}

type MoveThread struct {
	WorktreeID ID
	ThreadID   ID
	Start, End int
	Outdated   bool
}

type RevealThread struct {
	WorktreeID ID
	ThreadID   ID
}

const (
	HintBatchIntro   = "batch-intro"
	HintBatchBalloon = "batch-balloon"
)

type DismissHint struct{ Hint string }

func (AddThread) isCommand()           {}
func (ReplyThread) isCommand()         {}
func (EditThread) isCommand()          {}
func (RepointThread) isCommand()       {}
func (SetNoteDraft) isCommand()        {}
func (ResolveThread) isCommand()       {}
func (DeleteThread) isCommand()        {}
func (SendThread) isCommand()          {}
func (SetBatchInstruction) isCommand() {}
func (SendBatch) isCommand()           {}
func (DiscardBatch) isCommand()        {}
func (RestoreThreads) isCommand()      {}
func (RestoreDraft) isCommand()        {}
func (CloseUnsaved) isCommand()        {}
func (RemoveOutboxItem) isCommand()    {}
func (RestoreOutboxItem) isCommand()   {}
func (RetextShipAsk) isCommand()       {}
func (SendOutboxNow) isCommand()       {}
func (SetAgentUnsent) isCommand()      {}
func (OutboxDelivered) isCommand()     {}
func (OutboxDelivering) isCommand()    {}
func (OutboxWriting) isCommand()       {}
func (AgentSetActivity) isCommand()    {}
func (AgentSetRunning) isCommand()     {}
func (AgentReady) isCommand()          {}
func (AgentStartAsks) isCommand()      {}
func (AgentHoldsTask) isCommand()      {}
func (CheckHooks) isCommand()          {}
func (HookChecked) isCommand()         {}
func (AgentEdited) isCommand()         {}
func (RevealThread) isCommand()        {}
func (MoveThread) isCommand()          {}
func (DismissHint) isCommand()         {}

type OutboxChanged struct{ AgentID ID }

type ReviewChanged struct{ WorktreeID ID }

type ThreadsDone struct {
	AgentID    ID
	WorktreeID ID
	ThreadIDs  []ID
	Paths      []string
}

func (OutboxChanged) isEvent()      {}
func (ReviewChanged) isEvent()      {}
func (HookCheckRequested) isEvent() {}
func (ThreadsDone) isEvent()        {}

func (s *State) ThreadsOn(worktreeID ID, path string) []Thread {
	_, wt := s.worktree(worktreeID)
	if wt == nil {
		return nil
	}
	var out []Thread
	for _, t := range wt.Review.Threads {
		if t.Path == path {
			out = append(out, t)
		}
	}
	return out
}

func (s *State) ThreadsIn(worktreeID ID, ctx ThreadContext, path string) []Thread {
	var out []Thread
	for _, t := range s.ThreadsOn(worktreeID, path) {
		if t.Context.Same(ctx) {
			out = append(out, t)
		}
	}
	return out
}

func (s *State) ThreadsFor(worktreeID ID, ctx ThreadContext, ownPR int, path string) []Thread {
	var out []Thread
	own := ctx.OwnCode(ownPR)
	for _, t := range s.ThreadsOn(worktreeID, path) {
		if t.Context.Same(ctx) || own && t.Shared(ownPR) {
			out = append(out, t)
		}
	}
	return out
}

func (s *State) Batch(worktreeID ID) []Thread { return s.BatchFor(worktreeID, 0) }

func (s *State) BatchFor(worktreeID ID, ownPR int) []Thread {
	_, wt := s.worktree(worktreeID)
	if wt == nil {
		return nil
	}
	return batchOf(wt, ownPR)
}

func batchOf(wt *Worktree, ownPR int) []Thread {
	var out []Thread
	for _, t := range wt.Review.Threads {
		if t.InBatch() {
			out = append(out, t)
		}
	}
	slices.SortStableFunc(out, func(a, b Thread) int {
		if d := a.batchGroup(ownPR) - b.batchGroup(ownPR); d != 0 {
			return d
		}
		if c := strings.Compare(a.Path, b.Path); c != 0 {
			return c
		}
		return a.Start - b.Start
	})
	return out
}

func (s *State) BatchCount(worktreeID ID) int {
	_, wt := s.worktree(worktreeID)
	if wt == nil {
		return 0
	}
	n := 0
	for _, t := range wt.Review.Threads {
		if t.InBatch() {
			n++
		}
	}
	return n
}

func (s *State) Thread(id ID) (Worktree, Thread, bool) {
	for i := range s.Spaces {
		sp := &s.Spaces[i]
		for i := range sp.Worktrees {
			wt := &sp.Worktrees[i]
			for _, t := range wt.Review.Threads {
				if t.ID == id {
					return *wt, t, true
				}
			}
		}
	}
	return Worktree{}, Thread{}, false
}

func (s *State) LastEditor(worktreeID ID, path string) (Agent, bool) {
	var best Agent
	found := false
	for _, ag := range s.Agents {
		if ag.WorktreeID != worktreeID {
			continue
		}
		if slices.Contains(ag.Edited, path) && (!found || ag.EditedAt.After(best.EditedAt)) {
			best, found = ag, true
		}
	}
	return best, found
}

func (s *State) OutboxTotal() int {
	n := 0
	for _, ag := range s.Agents {
		n += len(ag.Outbox)
	}
	return n
}

type SetChannels struct{ On bool }

func (SetChannels) isCommand() {}

func (a *applier) applyReview(cmd Command) error {
	now := a.clock()
	switch c := cmd.(type) {
	case SetChannels:
		a.s.Settings.Channels = c.On
		a.emit(SettingsChanged{})
		return nil
	case AddThread:
		sp, wt := a.s.worktree(c.WorktreeID)
		if wt == nil {
			return NotFoundError{"worktree", c.WorktreeID}
		}
		if c.Context.Kind != ContextCard && strings.TrimSpace(c.Path) == "" {
			return ValidationError{"a thread needs a file"}
		}
		body := strings.TrimSpace(c.Body)
		suggestion := strings.TrimRight(c.Suggestion, " \t\n")
		if body == "" && len(c.Comments) == 0 && strings.TrimSpace(suggestion) == "" {
			return ValidationError{"a comment must not be empty"}
		}
		t := Thread{ID: a.s.newID("th"), Context: c.Context, Path: c.Path, HunkID: c.HunkID, Start: c.Start, End: c.End, Side: c.Side, Quote: c.Quote, Before: c.Before, After: c.After, Created: now, Updated: now, Source: c.Source, URL: c.URL, State: ThreadInBatch, Suggestion: suggestion}
		if t.Side == "" {
			t.Side = SideNew
		}
		if t.End < t.Start {
			t.End = t.Start
		}
		t.Comments = append(t.Comments, c.Comments...)
		if body != "" {
			t.Comments = append(t.Comments, Comment{Author: "you", Body: body, At: now})
		}
		if c.NewAgent || c.AgentID != "" {
			if c.Mode != AddToBatch && !c.NewAgent && a.s.agent(c.AgentID) == nil {
				return NotFoundError{"agent", c.AgentID}
			}
		}
		wt.Review.Threads = append(wt.Review.Threads, t)
		a.emit(ReviewChanged{wt.ID})
		switch {
		case c.Mode == AddToBatch:
			return nil
		case c.NewAgent:
			return a.sendToNewAgent(sp, wt, []Thread{t}, "")
		case c.AgentID == "":
			return nil
		}
		return a.route(wt, t.ID, c.AgentID, c.Mode)
	case SendThread:
		sp, wt := a.s.worktree(c.WorktreeID)
		if wt == nil {
			return NotFoundError{"worktree", c.WorktreeID}
		}
		t := a.thread(wt, c.ThreadID)
		if t == nil {
			return NotFoundError{"thread", c.ThreadID}
		}
		if c.NewAgent {
			return a.sendToNewAgent(sp, wt, []Thread{*t}, "")
		}
		return a.route(wt, c.ThreadID, c.AgentID, c.Mode)
	case EditThread:
		_, wt := a.s.worktree(c.WorktreeID)
		if wt == nil {
			return NotFoundError{"worktree", c.WorktreeID}
		}
		t := a.thread(wt, c.ThreadID)
		if t == nil {
			return NotFoundError{"thread", c.ThreadID}
		}
		body := strings.TrimSpace(c.Body)
		suggestion := t.Suggestion
		if c.Suggestion != nil {
			suggestion = strings.TrimRight(*c.Suggestion, " \t\n")
		}
		if body == "" && strings.TrimSpace(suggestion) == "" {
			return ValidationError{"a comment must not be empty"}
		}
		if !t.InBatch() {
			return ValidationError{"the comment was sent already"}
		}
		t.Suggestion = suggestion
		if body == "" {
			t.Comments = slices.DeleteFunc(t.Comments, func(c Comment) bool { return c.Author == "you" })
			t.Updated = now
			a.emit(ReviewChanged{wt.ID})
			return nil
		}
		edited := false
		for i := len(t.Comments) - 1; i >= 0; i-- {
			if t.Comments[i].Author == "you" {
				t.Comments[i].Body, edited = body, true
				break
			}
		}
		if !edited {
			t.Comments = append(t.Comments, Comment{Author: "you", Body: body, At: now})
		}
		t.Updated = now
		a.emit(ReviewChanged{wt.ID})
		return nil
	case ReplyThread:
		_, wt := a.s.worktree(c.WorktreeID)
		if wt == nil {
			return NotFoundError{"worktree", c.WorktreeID}
		}
		t := a.thread(wt, c.ThreadID)
		if t == nil {
			return NotFoundError{"thread", c.ThreadID}
		}
		if strings.TrimSpace(c.Body) == "" {
			return ValidationError{"a reply must not be empty"}
		}
		t.Comments = append(t.Comments, Comment{Author: cmp.Or(c.Author, "you"), Body: strings.TrimSpace(c.Body), At: now})
		t.Updated = now
		a.emit(ReviewChanged{wt.ID})
		return nil
	case RepointThread:
		_, wt := a.s.worktree(c.WorktreeID)
		if wt == nil {
			return NotFoundError{"worktree", c.WorktreeID}
		}
		t := a.thread(wt, c.ThreadID)
		if t == nil {
			return NotFoundError{"thread", c.ThreadID}
		}
		if !t.InBatch() {
			return ValidationError{"the note was sent already: write a new one"}
		}
		if c.Context.Kind != ContextCard && strings.TrimSpace(c.Path) == "" {
			return ValidationError{"a thread needs a file"}
		}
		t.Context, t.Path, t.HunkID, t.Start, t.End, t.Side = c.Context, c.Path, c.HunkID, c.Start, c.End, c.Side
		t.Quote, t.Before, t.After, t.Outdated, t.Updated = c.Quote, c.Before, c.After, false, now
		if t.Side == "" {
			t.Side = SideNew
		}
		if t.End < t.Start {
			t.End = t.Start
		}
		a.emit(ReviewChanged{wt.ID})
		return nil
	case SetNoteDraft:
		_, wt := a.s.worktree(c.WorktreeID)
		if wt == nil {
			return NotFoundError{"worktree", c.WorktreeID}
		}
		d := c.Draft
		if d != nil && strings.TrimSpace(d.Text) == "" && strings.TrimSpace(d.Suggestion) == "" {
			d = nil
		}
		if d == nil && wt.Review.Note == nil {
			return nil
		}
		if d != nil {
			cp := *d
			d = &cp
		}
		wt.Review.Note = d
		a.emit(ReviewChanged{wt.ID})
		return nil
	case ResolveThread:
		_, wt := a.s.worktree(c.WorktreeID)
		if wt == nil {
			return NotFoundError{"worktree", c.WorktreeID}
		}
		t := a.thread(wt, c.ThreadID)
		if t == nil {
			return NotFoundError{"thread", c.ThreadID}
		}
		t.Resolved = c.Resolved
		t.Updated = now
		a.emit(ReviewChanged{wt.ID})
		return nil
	case DeleteThread:
		_, wt := a.s.worktree(c.WorktreeID)
		if wt == nil {
			return NotFoundError{"worktree", c.WorktreeID}
		}
		t := a.thread(wt, c.ThreadID)
		if t == nil {
			return NotFoundError{"thread", c.ThreadID}
		}
		deleted := *t
		wt.Review.Threads = slices.DeleteFunc(wt.Review.Threads, func(t Thread) bool { return t.ID == c.ThreadID })
		for i := range a.s.Agents {
			ag := &a.s.Agents[i]
			for j := range ag.Outbox {
				ag.Outbox[j].ThreadIDs = removeID(ag.Outbox[j].ThreadIDs, c.ThreadID)
			}
			ag.Outbox = slices.DeleteFunc(ag.Outbox, func(it OutboxItem) bool { return len(it.ThreadIDs) == 0 })
		}
		a.emit(ReviewChanged{wt.ID})
		a.threadsDeleted(wt, []Thread{deleted}, "", false)
		return nil
	case RestoreDraft:
		return nil
	case RestoreThreads:
		_, wt := a.s.worktree(c.WorktreeID)
		if wt == nil {
			return NotFoundError{"worktree", c.WorktreeID}
		}
		for _, t := range c.Threads {
			if a.thread(wt, t.ID) != nil {
				continue
			}
			if t.State == ThreadOutbox {
				t.State, t.AgentID = ThreadInBatch, ""
			}
			wt.Review.Threads = append(wt.Review.Threads, t)
		}
		slices.SortStableFunc(wt.Review.Threads, func(x, y Thread) int { return x.Created.Compare(y.Created) })
		if c.Instruction != "" && wt.Review.BatchInstruction == "" {
			wt.Review.BatchInstruction = c.Instruction
		}
		a.emit(ReviewChanged{wt.ID})
		return nil
	case SetBatchInstruction:
		_, wt := a.s.worktree(c.WorktreeID)
		if wt == nil {
			return NotFoundError{"worktree", c.WorktreeID}
		}
		wt.Review.BatchInstruction = c.Text
		return nil
	case SendBatch:
		sp, wt := a.s.worktree(c.WorktreeID)
		if wt == nil {
			return NotFoundError{"worktree", c.WorktreeID}
		}
		batch := batchOf(wt, c.OwnPR)
		var threads []Thread
		if len(c.ThreadIDs) == 0 {
			threads = batch
		}
		for _, id := range c.ThreadIDs {
			i := slices.IndexFunc(batch, func(t Thread) bool { return t.ID == id })
			if i < 0 {
				return ValidationError{"a comment to send is not in the batch"}
			}
			threads = append(threads, batch[i])
		}
		if len(threads) == 0 {
			return ValidationError{"the batch is empty"}
		}
		instruction := strings.TrimSpace(c.Instruction)
		if c.NewAgent {
			if err := a.sendToNewAgent(sp, wt, threads, instruction); err != nil {
				return err
			}
		} else {
			ag := a.s.agent(c.AgentID)
			if ag == nil {
				return NotFoundError{"agent", c.AgentID}
			}
			ids := make([]ID, len(threads))
			for i, t := range threads {
				ids[i] = t.ID
			}
			if card := a.s.waitingCard(ag.ID, wt.ID); card != nil {
				if err := a.reviseCard(ReviseCard{CardID: card.ID, Note: instruction, Threads: ids, At: now}); err != nil {
					return err
				}
			} else {
				ag.Outbox = append(ag.Outbox, OutboxItem{ID: a.s.newID("ob"), WorktreeID: wt.ID, ThreadIDs: ids, Instruction: instruction, Now: c.Now, Created: now})
				a.setThreadStates(wt.ID, ids, ThreadOutbox, ag.ID)
				a.emit(OutboxChanged{ag.ID})
			}
		}
		wt.Review.BatchInstruction = ""
		if !a.s.Settings.BatchIntroDone || !a.s.Settings.BatchBalloonDone {
			a.s.Settings.BatchIntroDone, a.s.Settings.BatchBalloonDone = true, true
			a.emit(SettingsChanged{})
		}
		return nil
	case DiscardBatch:
		_, wt := a.s.worktree(c.WorktreeID)
		if wt == nil {
			return NotFoundError{"worktree", c.WorktreeID}
		}
		var discarded []Thread
		for _, t := range wt.Review.Threads {
			if t.InBatch() {
				discarded = append(discarded, t)
			}
		}
		instruction := wt.Review.BatchInstruction
		wt.Review.Threads = slices.DeleteFunc(wt.Review.Threads, func(t Thread) bool { return t.InBatch() })
		wt.Review.BatchInstruction = ""
		a.emit(ReviewChanged{wt.ID})
		a.threadsDeleted(wt, discarded, instruction, true)
		return nil
	case MoveThread:
		_, wt := a.s.worktree(c.WorktreeID)
		if wt == nil {
			return NotFoundError{"worktree", c.WorktreeID}
		}
		t := a.thread(wt, c.ThreadID)
		if t == nil {
			return NotFoundError{"thread", c.ThreadID}
		}
		if c.Start < 1 || c.End < c.Start {
			return ValidationError{fmt.Sprintf("move thread: lines %d–%d", c.Start, c.End)}
		}
		if t.Start == c.Start && t.End == c.End && t.Outdated == c.Outdated {
			return nil
		}
		t.Start, t.End, t.Outdated = c.Start, c.End, c.Outdated
		a.emit(ReviewChanged{wt.ID})
		return nil
	case RevealThread:
		sp, wt := a.s.worktree(c.WorktreeID)
		if wt == nil {
			return NotFoundError{"worktree", c.WorktreeID}
		}
		t := a.thread(wt, c.ThreadID)
		if t == nil {
			return NotFoundError{"thread", c.ThreadID}
		}
		return a.reveal(sp, wt, *t)
	case DismissHint:
		switch c.Hint {
		case HintBatchIntro:
			a.s.Settings.BatchIntroDone = true
		case HintBatchBalloon:
			a.s.Settings.BatchBalloonDone = true
		default:
			return ValidationError{"unknown hint " + c.Hint}
		}
		a.emit(SettingsChanged{})
		return nil
	case RemoveOutboxItem:
		ag := a.s.agent(c.AgentID)
		if ag == nil {
			return NotFoundError{"agent", c.AgentID}
		}
		i := slices.IndexFunc(ag.Outbox, func(it OutboxItem) bool { return it.ID == c.ItemID })
		if i < 0 {
			return nil
		}
		it := ag.Outbox[i]
		a.unsentPR(ag, it)
		ag.Outbox = slices.Delete(slices.Clone(ag.Outbox), i, i+1)
		a.shipAskTakenOut(ag, c.ItemID)
		switch {
		case it.isTask() && a.taskToDraft(ag.SpaceID, it):
		case len(it.ThreadIDs) > 0:
			a.itemToBatch(it)
		case it.Ship || it.ownLine() || c.Unsent:
		default:
			a.messageRemoved(ag, it, i)
		}
		a.emit(OutboxChanged{ag.ID})
		return nil
	case RestoreOutboxItem:
		ag := a.s.agent(c.AgentID)
		if ag == nil {
			return NotFoundError{"agent", c.AgentID}
		}
		if slices.ContainsFunc(ag.Outbox, func(it OutboxItem) bool { return it.ID == c.Item.ID }) {
			return nil
		}
		it := c.Item
		it.untyped()
		it.Delivering = false
		ag.Outbox = slices.Insert(slices.Clone(ag.Outbox), min(c.At, len(ag.Outbox)), it)
		a.emit(OutboxChanged{ag.ID})
		return nil
	case RetextShipAsk:
		return a.retextShipAsk(c)
	case ShipAskReads:
		return a.shipAskReads(c)
	case SetAgentUnsent:
		ag := a.s.agent(c.AgentID)
		if ag == nil {
			return NotFoundError{"agent", c.AgentID}
		}
		if ag.Unsent == c.Unsent {
			return nil
		}
		ag.Unsent = c.Unsent
		a.emit(PaneChanged{ag.PaneID})
		if !c.Unsent && ag.Waits() {
			a.emit(OutboxChanged{ag.ID})
		}
		return nil
	case SendOutboxNow:
		ag := a.s.agent(c.AgentID)
		if ag == nil {
			return NotFoundError{"agent", c.AgentID}
		}
		if why := a.s.SendNowWaits(ag, c.Item, a.now); why != "" {
			return ValidationError{Msg: why}
		}
		ag.sendNow(c.Item, c.All)
		ag.OutboxHeld = false
		a.emit(OutboxChanged{ag.ID})
		return nil
	case OutboxNotSent:
		ag := a.s.agent(c.AgentID)
		if ag == nil {
			return NotFoundError{"agent", c.AgentID}
		}
		for i := range ag.Outbox {
			ag.Outbox[i].Forced, ag.Outbox[i].Goes = false, false
			if c.Unwritten != "" && ag.Outbox[i].ID == c.Unwritten {
				ag.Outbox[i].Written = false
			}
		}
		return nil
	case AgentMissedTask:
		ag := a.s.agent(c.AgentID)
		if ag == nil {
			return NotFoundError{"agent", c.AgentID}
		}
		a.missedTask(ag, a.now.Add(1))
		return nil
	case OutboxWriting:
		ag := a.s.agent(c.AgentID)
		if ag == nil {
			return NotFoundError{"agent", c.AgentID}
		}
		for i := range ag.Outbox {
			if ag.Outbox[i].ID == c.ItemID {
				ag.Outbox[i].Written = true
				a.emit(PaneChanged{ag.PaneID})
			}
		}
		return nil
	case OutboxDelivering:
		ag := a.s.agent(c.AgentID)
		if ag == nil {
			return NotFoundError{"agent", c.AgentID}
		}
		for i := range ag.Outbox {
			if ag.Outbox[i].ID == c.ItemID {
				ag.Outbox[i].Delivering = true
			}
		}
		return nil
	case OutboxDelivered:
		ag := a.s.agent(c.AgentID)
		if ag == nil {
			return NotFoundError{"agent", c.AgentID}
		}
		if a.typedEarly(ag, c) {
			return nil
		}
		a.outboxDelivered(ag, c.ItemIDs)
		return nil
	case AgentSetRunning:
		ag := a.s.agent(c.AgentID)
		if ag == nil {
			return NotFoundError{"agent", c.AgentID}
		}
		if slices.Equal(ag.Running, c.Running) {
			return nil
		}
		ag.Running = slices.Clone(c.Running)
		a.emit(PaneChanged{ag.PaneID})
		return nil
	case AgentSetActivity:
		ag := a.s.agent(c.AgentID)
		if ag == nil {
			return NotFoundError{"agent", c.AgentID}
		}
		if ag.Activity == c.Activity && ag.Prompting == c.Prompting && ag.Command == c.Command {
			return nil
		}
		ag.Activity, ag.Prompting, ag.Command = c.Activity, c.Prompting, c.Command
		if c.Activity != "" {
			ag.ActivityAt = now
		}
		a.emit(PaneChanged{ag.PaneID})
		if !ag.Held() && ag.Waits() {
			a.emit(OutboxChanged{ag.ID})
		}
		return nil
	case CheckHooks:
		ag := a.s.agent(c.AgentID)
		if ag == nil {
			return NotFoundError{"agent", c.AgentID}
		}
		if ag.HookCheck.Running {
			return nil
		}
		ag.HookCheck = HookCheck{Running: true}
		a.emit(HookCheckRequested{AgentID: ag.ID, PaneID: ag.PaneID, Started: ag.StartedAt})
		a.emit(PaneChanged{ag.PaneID})
		return nil
	case HookChecked:
		ag := a.s.agent(c.AgentID)
		if ag == nil {
			return NotFoundError{"agent", c.AgentID}
		}
		if !ag.StartedAt.Equal(c.Started) {
			return nil
		}
		ag.HookCheck = HookCheck{Done: true, Err: c.Err}
		a.emit(PaneChanged{ag.PaneID})
		return nil
	case AgentHoldsTask:
		ag := a.s.agent(c.AgentID)
		if ag == nil {
			return NotFoundError{"agent", c.AgentID}
		}
		ag.TaskHeldAt = now
		a.emit(PaneChanged{ag.PaneID})
		return nil
	case AgentStartAsks:
		ag := a.s.agent(c.AgentID)
		if ag == nil {
			return NotFoundError{"agent", c.AgentID}
		}
		if ag.StartAsks == c.What || ag.Ready {
			return nil
		}
		a.startAsks(ag, c.What, now)
		return nil
	case AgentReady:
		ag := a.s.agent(c.AgentID)
		if ag == nil {
			return NotFoundError{"agent", c.AgentID}
		}
		if ag.Ready {
			return nil
		}
		a.startAsks(ag, "", now)
		ag.Ready = true
		for i := range ag.Outbox {
			if ag.Outbox[i].WaitsForWord() {
				ag.Outbox[i].Reported = now
			}
		}
		a.ranIn(ag)
		a.rewakeReady(ag)
		a.emit(PaneChanged{ag.PaneID})
		a.engineAgentUp(ag)
		if ag.Waits() {
			a.emit(OutboxChanged{ag.ID})
		}
		return nil
	case AgentEdited:
		ag := a.s.agent(c.AgentID)
		if ag == nil {
			return NotFoundError{"agent", c.AgentID}
		}
		ag.Edited = append(removeString(ag.Edited, c.Path), c.Path)
		if len(ag.Edited) > 50 {
			ag.Edited = ag.Edited[len(ag.Edited)-50:]
		}
		ag.EditedAt = now
		return nil
	}
	return ErrUnknownCommand
}

func (a *applier) threadsDeleted(wt *Worktree, deleted []Thread, instruction string, batch bool) {
	if len(deleted) == 0 {
		return
	}
	undo := RestoreThreads{WorktreeID: wt.ID, Instruction: instruction}
	if i := slices.IndexFunc(a.s.Notices, func(n Notice) bool { return n.Kind == ThreadsNoticeKind && n.WorktreeID == wt.ID }); i >= 0 {
		if old, ok := a.s.Notices[i].Actions[0].Cmd.(RestoreThreads); ok {
			undo.Threads = append(undo.Threads, old.Threads...)
			if undo.Instruction == "" {
				undo.Instruction = old.Instruction
			}
			batch = false
		}
		a.s.Notices = slices.Delete(a.s.Notices, i, i+1)
	}
	undo.Threads = append(undo.Threads, deleted...)
	title, body := fmt.Sprintf("%d comments deleted", len(undo.Threads)), wt.DisplayName()
	switch {
	case batch:
		title, body = "Batch discarded", fmt.Sprintf("%d %s", len(deleted), plural(len(deleted), "comment"))
	case len(undo.Threads) == 1:
		title, body = "Comment deleted", ThreadTitle(deleted[0])
	}
	a.s.Notices = append(a.s.Notices, Notice{
		ID: a.s.newID("notice"), Kind: ThreadsNoticeKind, WorktreeID: wt.ID, Info: true,
		Title: title, Body: body, Until: a.now.Add(ThreadUndoFor),
		Actions: []NoticeAction{{Label: "Undo", Cmd: undo}},
	})
	a.emit(NoticesChanged{})
}

func (a *applier) route(wt *Worktree, threadID, agentID ID, mode SendMode) error {
	t := a.thread(wt, threadID)
	if mode == AddToBatch {
		t.State, t.AgentID, t.Updated = ThreadInBatch, "", a.clock()
		a.emit(ReviewChanged{wt.ID})
		return nil
	}
	ag := a.s.agent(agentID)
	if ag == nil {
		return NotFoundError{"agent", agentID}
	}
	if card := a.s.waitingCard(ag.ID, wt.ID); card != nil {
		t.State, t.AgentID, t.Updated = ThreadInBatch, "", a.clock()
		return a.reviseCard(ReviseCard{CardID: card.ID, Threads: []ID{threadID}, At: a.clock()})
	}
	t.AgentID = ag.ID
	t.Updated = a.clock()
	switch mode {
	default:
		item := OutboxItem{ID: a.s.newID("ob"), WorktreeID: wt.ID, ThreadIDs: []ID{threadID}, Now: mode == SendNow, Created: a.clock()}
		ag.Outbox = append(ag.Outbox, item)
		t.State = ThreadOutbox
		a.emit(ReviewChanged{wt.ID})
		a.emit(OutboxChanged{ag.ID})
		return nil
	}
}

func (a *applier) sendToNewAgent(sp *Space, wt *Worktree, threads []Thread, instruction string) error {
	name := instruction
	if strings.TrimSpace(name) == "" && len(threads[0].Comments) > 0 {
		name = threads[0].Comments[len(threads[0].Comments)-1].Body
	}
	tab := Tab{ID: a.s.newID("tab"), Title: strings.TrimSpace(strings.SplitN(strings.TrimSpace(name), "\n", 2)[0]), Renamed: true}
	if tab.Title == "" {
		tab.Title = "Review"
	}
	tab.Title = truncateTitle(tab.Title, 40)
	a.addTab(a.s.homeOf(wt), tab, PaneAgent, "", "")
	ag := a.s.agent(wt.Tabs[len(wt.Tabs)-1].only().AgentID)
	var ids []ID
	for _, t := range threads {
		ids = append(ids, t.ID)
	}
	ag.Outbox = append(ag.Outbox, OutboxItem{ID: a.s.newID("ob"), WorktreeID: wt.ID, ThreadIDs: ids, Instruction: strings.TrimSpace(instruction), Now: true, Created: a.clock()})
	a.setThreadStates(wt.ID, ids, ThreadOutbox, ag.ID)
	a.emit(OutboxChanged{ag.ID})
	return nil
}

func truncateTitle(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}

func (a *applier) thread(wt *Worktree, id ID) *Thread {
	for i := range wt.Review.Threads {
		if wt.Review.Threads[i].ID == id {
			return &wt.Review.Threads[i]
		}
	}
	return nil
}

func (a *applier) backToBatch(worktreeID ID, ids []ID) {
	_, wt := a.s.worktree(worktreeID)
	if wt == nil {
		return
	}
	for i := range wt.Review.Threads {
		t := &wt.Review.Threads[i]
		if slices.Contains(ids, t.ID) {
			t.State, t.AgentID, t.Updated = ThreadInBatch, "", a.clock()
		}
	}
	a.emit(ReviewChanged{wt.ID})
}

func (a *applier) reveal(sp *Space, wt *Worktree, t Thread) error {
	switch t.Context.Kind {
	case ContextFile:
		return a.openFile(OpenFile{WorktreeID: wt.ID, Path: t.Path, Line: t.Start})
	case ContextPR:
		if wt.PR.Number != t.Context.PR {
			wt.PR.Number = t.Context.PR
			a.emit(PROpened{WorktreeID: wt.ID, Number: t.Context.PR})
		}
		wt.PR.Selected, wt.PR.InDiff, wt.PR.Branch.InDiff, wt.PR.Branch.History.InDiff = t.Path, true, false, false
		a.emit(PRChanged{wt.ID})
	case ContextCommit:
		return a.apply(OpenCommit{WorktreeID: wt.ID, OID: t.Context.Commit, Path: t.Path})
	case ContextBranch:
		if !wt.PR.Branch.Open {
			wt.PR.Branch.Open = true
			a.emit(BranchReviewRequested{wt.ID})
		}
		wt.PR.Branch.Selected, wt.PR.Branch.InDiff, wt.PR.InDiff, wt.PR.Branch.History.InDiff = t.Path, true, false, false
		a.emit(PRChanged{wt.ID})
	default:
		wt.Changes.Selected = t.Path
		wt.PR.InDiff, wt.PR.Branch.InDiff, wt.PR.Branch.History.InDiff = false, false, false
		a.emit(ChangesChanged{wt.ID})
	}
	tab := diffTabOf(wt)
	if tab == nil {
		a.addTab(a.s.homeOf(wt), Tab{ID: a.s.newID("tab"), Title: DiffTabPrefix + path.Base(t.Path)}, PaneDiff, "", "")
		tab = diffTabOf(wt)
	}
	a.retitleDiffTab(wt)
	a.setSelection(sp.ID, wt.ID, tab.ID)
	return nil
}

func (s *State) Upgrade() {
	_ = s.Settings.Editor.markdownReading()
	if s.Sandboxing.InstallID == "" {
		s.Sandboxing.InstallID = NewSessionID()[:8]
	}
	s.upgradeShipViews()
	s.upgradeBeta()
	s.upgradeFeedback()
	s.settleRemEnvSetups()
	s.upgradeCommitSteps()
	s.upgradeNotes()
	s.upgradeStartedUnder()
	s.upgradeMergeNeeds()
	s.fitUsageShares()
	s.weighByTokens()
	s.relearnRates()
	for si := range s.Spaces {
		for wi := range s.Spaces[si].Worktrees {
			if ch := &s.Spaces[si].Worktrees[wi].Changes; ch.Pinned != nil {
				ch.Pinned = sortedPins(ch.Pinned)
			}
		}
	}
	for si := range s.Spaces {
		for wi := range s.Spaces[si].Worktrees {
			threads := s.Spaces[si].Worktrees[wi].Review.Threads
			for i := range threads {
				if threads[i].InBatch() {
					threads[i].State, threads[i].AgentID = ThreadInBatch, ""
				}
			}
		}
	}
}

func (a *applier) setThreadStates(worktreeID ID, ids []ID, st ThreadState, agentID ID) {
	_, wt := a.s.worktree(worktreeID)
	if wt == nil {
		return
	}
	changed := false
	for i := range wt.Review.Threads {
		t := &wt.Review.Threads[i]
		if slices.Contains(ids, t.ID) {
			t.State = st
			t.Updated = a.clock()
			if agentID != "" {
				t.AgentID = agentID
			}
			changed = true
		}
	}
	if changed {
		a.emit(ReviewChanged{wt.ID})
	}
}

func (a *applier) threadsFollowStatus(ag *Agent, from, to Status) {
	if to == Idle && from == Working {
		to = Done
	}
	if to != Working && to != Done {
		return
	}
	for si := range a.s.Spaces {
		for wi := range a.s.Spaces[si].Worktrees {
			wt := &a.s.Spaces[si].Worktrees[wi]
			var done []ID
			var paths []string
			changed := false
			for i := range wt.Review.Threads {
				t := &wt.Review.Threads[i]
				if t.AgentID != ag.ID {
					continue
				}
				switch {
				case to == Working && t.State == ThreadSent:
					t.State, changed = ThreadWorking, true
				case to == Done && ag.Refused != nil:
					if t.State == ThreadWorking {
						t.State, changed = ThreadSent, true
					}
				case to == Done && (t.State == ThreadSent || t.State == ThreadWorking):
					t.State, changed = ThreadDone, true
					done = append(done, t.ID)
					if !slices.Contains(paths, t.Path) {
						paths = append(paths, t.Path)
					}
				}
			}
			if changed {
				a.emit(ReviewChanged{wt.ID})
			}
			if len(done) > 0 {
				a.emit(ThreadsDone{AgentID: ag.ID, WorktreeID: wt.ID, ThreadIDs: done, Paths: paths})
			}
		}
	}
}

type MessageSource struct {
	Text  func(path string) ([]string, bool)
	OwnPR int
}

func RenderMessage(wt *Worktree, threads []Thread, instruction string) string {
	return RenderMessageWith(wt, threads, instruction, MessageSource{})
}

func RenderMessageWith(wt *Worktree, threads []Thread, instruction string, src MessageSource) string {
	var b strings.Builder
	if instruction = strings.TrimSpace(instruction); instruction != "" {
		b.WriteString(instruction)
		b.WriteString("\n\n")
	}
	many := len(threads) > 1
	if many {
		fmt.Fprintf(&b, "%d review comments on worktree %s:\n\n", len(threads), wt.Branch)
	}
	for i, t := range threads {
		if many {
			fmt.Fprintf(&b, "%d. ", i+1)
		}
		switch {
		case t.OnCard():
			b.WriteString("Note on " + CardPlaceWords(t.Context))
		case t.Source == SourceGitHub:
			fmt.Fprintf(&b, "Review thread on %s:%s%s", t.Path, lineSpan(t.Start, t.End), oldSide(t))
			if t.URL != "" {
				fmt.Fprintf(&b, " (%s)", t.URL)
			}
		case !t.Shared(src.OwnPR):
			fmt.Fprintf(&b, "Review comment on %s:%s%s (%s)", t.Path, lineSpan(t.Start, t.End), oldSide(t), contextNote(wt, t.Context, many))
		case t.Side == SideOld:
			fmt.Fprintf(&b, "Review comment on %s, on lines that were removed", t.Path)
		default:
			b.WriteString("Review comment on " + t.Path + ":" + src.where(t))
		}
		b.WriteString("\n\n")
		for _, q := range t.Quote {
			b.WriteString("    ")
			b.WriteString(q)
			b.WriteString("\n")
		}
		if len(t.Quote) > 0 {
			b.WriteString("\n")
		}
		for _, c := range t.Comments {
			if c.Author != "you" {
				fmt.Fprintf(&b, "%s: ", c.Author)
			}
			b.WriteString(c.Body)
			b.WriteString("\n")
		}
		if t.Suggestion != "" {
			if len(t.Comments) > 0 {
				b.WriteString("\n")
			}
			b.WriteString("Suggested wording, in place of the quoted text:\n\n")
			for _, l := range strings.Split(t.Suggestion, "\n") {
				b.WriteString("    ")
				b.WriteString(l)
				b.WriteString("\n")
			}
		}
		if i < len(threads)-1 {
			b.WriteString("\n")
		}
	}
	return strings.TrimRight(b.String(), "\n")
}

func CardPlaceWords(c ThreadContext) string {
	step := map[string]string{"commit": "the commit", "push": "the push", "open_pr": "the pull request", "merge": "the merge", "reply": "the replies"}[c.Ref]
	switch {
	case step != "":
	case c.Ref != "":
		step = "the row"
	default:
		step = "the proposal"
	}
	field := map[string]string{"title": "title", "body": "description", "message": "message", "base": "base branch", "branch": "branch"}[c.Field]
	if field == "" && c.Field != "" {
		field = c.Field
	}
	if field != "" {
		return step + "'s " + field
	}
	return step
}

func (src MessageSource) where(t Thread) string {
	if src.Text == nil {
		return lineSpan(t.Start, t.End)
	}
	lines, ok := src.Text(t.Path)
	if !ok {
		return lineSpan(t.Start, t.End)
	}
	start, found := RelocateThread(lines, t)
	if !found {
		return lineSpan(t.Start, t.End) + " (the lines have changed since)"
	}
	return lineSpan(start, start+t.End-t.Start)
}

func lineSpan(start, end int) string {
	if end > start {
		return fmt.Sprintf("%d-%d", start, end)
	}
	return fmt.Sprint(start)
}

func oldSide(t Thread) string {
	if t.Side == SideOld {
		return " (old version)"
	}
	return ""
}

func contextNote(wt *Worktree, c ThreadContext, many bool) string {
	at := ""
	if c.Commit != "" {
		at = ", at " + shortSHA(c.Commit)
	}
	switch {
	case strings.Contains(c.Range, ".."):
		at = ", in commits " + c.Range
	case c.Range != "":
		at = ", in commit " + c.Range
	}
	switch c.Kind {
	case ContextCommit:
		return "commit " + shortSHA(c.Commit)
	case ContextBranch:
		base := c.Base
		if base == "" {
			base = "its base"
		}
		return fmt.Sprintf("branch %s compared with %s%s", wt.Branch, base, at)
	case ContextPR:
		return fmt.Sprintf("pull request #%d%s", c.PR, at)
	case ContextFile:
		if many {
			return "the file as it is in the worktree"
		}
		return "the file as it is in worktree " + wt.Branch
	}
	if many {
		return "uncommitted change"
	}
	return "uncommitted change, worktree " + wt.Branch
}

func shortSHA(s string) string {
	if len(s) > 7 {
		return s[:7]
	}
	return s
}

func (s *State) RenderOutboxItem(item OutboxItem) string {
	return s.RenderOutboxItemWith(item, MessageSource{})
}

func (s *State) RenderOutboxItemWith(item OutboxItem, src MessageSource) string {
	if item.Text != "" {
		return item.Text
	}
	_, wt := s.worktree(item.WorktreeID)
	if wt == nil {
		return ""
	}
	var threads []Thread
	for _, id := range item.ThreadIDs {
		if t := (&applier{s: s}).thread(wt, id); t != nil {
			threads = append(threads, *t)
		}
	}
	if len(threads) == 0 {
		return ""
	}
	return RenderMessageWith(wt, threads, item.Instruction, src)
}

func ThreadTitle(t Thread) string {
	if t.OnCard() {
		return "Note on " + CardPlaceWords(t.Context)
	}
	if t.Start == 0 {
		return path.Base(t.Path)
	}
	if t.End > t.Start {
		return fmt.Sprintf("%s:%d–%d", path.Base(t.Path), t.Start, t.End)
	}
	return fmt.Sprintf("%s:%d", path.Base(t.Path), t.Start)
}

func removeID(list []ID, id ID) []ID {
	out := list[:0:0]
	for _, v := range list {
		if v != id {
			out = append(out, v)
		}
	}
	return out
}

func removeString(list []string, s string) []string {
	return remove(list, s)
}

var Now = func() time.Time { return time.Now() }

func (a *applier) clock() time.Time {
	if !a.now.IsZero() {
		return a.now
	}
	return Now()
}

func (it OutboxItem) Movable() bool { return it.CardID == "" && !it.Late && !it.Note }

func (a *applier) moveOutbox(from, to ID) {
	src, dst := a.s.agent(from), a.s.agent(to)
	if src == nil || dst == nil {
		return
	}
	var kept []OutboxItem
	for _, it := range src.Outbox {
		if it.Movable() {
			it.untyped()
			dst.Outbox = append(dst.Outbox, it)
			if h, ok := a.s.PRHandled[it.WorktreeID]; ok && it.PR > 0 && h.Number == it.PR && h.To == from {
				h.To = to
				a.s.PRHandled[it.WorktreeID] = h
			}
		} else {
			kept = append(kept, it)
		}
	}
	src.Outbox = kept
	a.shipAskMoves(src, dst, true)
	a.emit(OutboxChanged{src.ID})
	a.emit(OutboxChanged{dst.ID})
}

func (a *applier) startAsks(ag *Agent, what string, now time.Time) {
	switch {
	case what != "":
		ag.StartAsks, ag.Prompting, ag.Activity, ag.ActivityAt = what, true, "Asks "+what, now
	case ag.StartAsks != "":
		ag.StartAsks, ag.Prompting, ag.Activity, ag.AnsweredAt = "", false, "", now
	default:
		return
	}
	a.emit(PaneChanged{ag.PaneID})
	if !ag.Held() && ag.Waits() {
		a.emit(OutboxChanged{ag.ID})
	}
}
