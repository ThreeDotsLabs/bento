package git

import (
	"context"
	"errors"
	"io"
	"time"
)

type Oid string

type Ref string

type Rev struct {
	Kind RevKind
	Oid  Oid
}

type RevKind uint8

const (
	RevCommit RevKind = iota
	RevIndex
	RevWorktree
)

func Commit(oid Oid) Rev { return Rev{Kind: RevCommit, Oid: oid} }

var (
	Index    = Rev{Kind: RevIndex}
	Worktree = Rev{Kind: RevWorktree}
	AtHead   = Rev{Kind: RevCommit, Oid: "HEAD"}
)

type Op[E, R any] interface {
	Events() <-chan E
	Wait() (R, error)
}

type Event interface{ event() }

type Output struct{ Text string }

type HookStarted struct {
	Hook string
	At   time.Time
}

type HookEnded struct {
	Hook string
	Code int
	At   time.Time
}

type StepStarted struct {
	Step PushStep
	At   time.Time
}

type Progress struct {
	Phase       string
	Percent     int
	Done, Total int64
	Line        string
}

func (Output) event()      {}
func (HookStarted) event() {}
func (HookEnded) event()   {}
func (StepStarted) event() {}
func (Progress) event()    {}

type Opener interface {
	Open(dir string) (Repo, error)
}

type Repo interface {
	Facts
	Changes
	History
	Staging
	Remotes
	Worktrees
}

type Facts interface {
	Head(ctx context.Context) (Head, error)
	Resolve(ctx context.Context, refs ...Ref) (map[Ref]Oid, error)
	CommitsByPrefix(ctx context.Context, prefix string) ([]Oid, error)
	Refs(ctx context.Context, prefixes ...string) ([]RefInfo, error)
	Compare(ctx context.Context, a, b Oid) (Comparison, error)
	MergeBase(ctx context.Context, a, b Oid) (Oid, error)
	IsAncestor(ctx context.Context, ancestor, of Oid) (bool, error)
	Reflog(ctx context.Context, ref Ref, limit int) ([]ReflogEntry, error)
	Config(ctx context.Context) (Config, error)
	Paths(ctx context.Context) (Paths, error)
	Shallow(ctx context.Context) (bool, error)
}

type Head struct {
	Branch                string
	Oid                   Oid
	Open                  Operation
	Stash                 Oid
	Done, Of              int
	RebaseFrom            Oid
	MergeHead, RebaseOnto Oid
	StackNote             string
}

const StackRecordsDir = "bento-rebase-stacks"

type Operation uint8

const (
	NoOperation Operation = iota
	Merging
	Rebasing
	CherryPicking
	Reverting
	Bisecting
	Applying
)

func (op Operation) Name() string {
	switch op {
	case Merging:
		return "merge"
	case Rebasing:
		return "rebase"
	case CherryPicking:
		return "cherry-pick"
	case Reverting:
		return "revert"
	case Bisecting:
		return "bisect"
	case Applying:
		return "am"
	}
	return ""
}

type RefInfo struct {
	Name     Ref
	Oid      Oid
	Upstream Ref
	Symref   Ref
}

type Comparison struct {
	MergeBase Oid
	OnlyA     int
	OnlyB     int
}

type ReflogEntry struct {
	Oid    Oid
	At     time.Time
	Action ReflogAction
	Text   string
}

type ReflogAction uint8

const (
	ReflogOther ReflogAction = iota
	ReflogCommit
	ReflogAmend
	ReflogMerge
	ReflogRebase
	ReflogReset
	ReflogPull
	ReflogBranch
	ReflogUpdateByPush
	ReflogFetch
)

type Config struct {
	UserName, UserEmail string
	Identity            string
	SignsCommits        bool
	HooksPath           string
	NoFastForward       bool
	Remotes             []Remote
	Branches            map[string]BranchConfig
}

type Remote struct {
	Name, FetchURL, PushURL string
}

type BranchConfig struct {
	Remote string
	Merge  Ref
}

type Paths struct {
	GitDir, CommonDir, Hooks, InfoExclude, Top string
}

type Changes interface {
	Status(ctx context.Context, opt StatusOptions) (Status, error)
	Files(ctx context.Context, from, to Rev, opt DiffOptions) ([]FileChange, error)
	FileDiff(ctx context.Context, from, to Rev, path string, opt DiffOptions) (FileDiff, error)
	FileDiffs(ctx context.Context, from, to Rev, opt DiffOptions, paths ...string) ([]FileDiff, error)
	Blobs(ctx context.Context, at Rev, paths ...string) (map[string]Blob, error)
	Read(ctx context.Context, limit int, oids ...Oid) (map[Oid][]byte, error)
	Contents(ctx context.Context, at Rev, paths ...string) (map[string][]byte, error)
	Tracked(ctx context.Context, pathspecs ...string) ([]string, error)
	HiddenFromStatus(ctx context.Context) ([]string, error)
	Names(ctx context.Context, from, to Oid, filter string) ([]string, error)
	AddedIn(ctx context.Context, base, head Oid) ([]string, error)
	IgnoredAt(ctx context.Context, at Oid, paths ...string) ([]string, error)
	InTheWay(ctx context.Context, head, incoming Oid, how MergeHow) ([]WayFile, error)
	Attributes(ctx context.Context, names []string, paths ...string) (map[string]map[string]string, error)
}

type StatusOptions struct {
	Untracked bool
	Lines     bool
	Programs  *Programs
}

type Status struct {
	Head  Head
	Files []FileChange
}

type FileChange struct {
	Path, OldPath string
	Kind          ChangeKind
	Staged        bool
	Unstaged      bool
	Binary        bool
	Added         int
	Deleted       int
	OldMode       Mode
	NewMode       Mode
	OldBlob       Oid
	NewBlob       Oid
	Size          int64
}

type ChangeKind uint8

const (
	Modified ChangeKind = iota
	Added
	Deleted
	Renamed
	Untracked
	Unmerged
	TypeChanged
)

type Mode uint32

type DiffOptions struct {
	IgnoreWhitespace bool
	Context          int
	Renames          bool
	Untracked        bool
}

type FileDiff struct {
	Path, OldPath    string
	Binary           bool
	OldBlob, NewBlob Oid
	OldSize, NewSize int64
	Hunks            []Hunk
}

type Hunk struct {
	OldStart, OldLines int
	NewStart, NewLines int
	Header             string
	Lines              []Line
}

type Line struct {
	Kind         LineKind
	Text         string
	OldNo, NewNo int
	NoNewline    bool
}

type LineKind uint8

const (
	Context LineKind = iota
	Add
	Del
)

type Blob struct {
	Oid  Oid
	Mode Mode
	Size int64
}

type History interface {
	Log(ctx context.Context, q LogQuery) ([]CommitInfo, error)
	Count(ctx context.Context, q LogQuery) (int, error)
	Changed(ctx context.Context, since time.Time) (map[string]PathHistory, error)
}

type LogQuery struct {
	Include        []Oid
	Exclude        []Oid
	ExcludeRefs    []string
	CherryPickFrom Oid
	FirstParent    bool
	NoMerges       bool
	MergesOnly     bool
	Paths          []string
	Since          time.Time
	Limit          int
	Skip           int
	Reverse        bool
	Files          bool
}

type CommitInfo struct {
	Oid       Oid
	Short     string
	Parents   []Oid
	Author    Person
	Committer Person
	Subject   string
	Body      string
	Message   string
	Files     []FileChange
}

type Person struct {
	Name, Email string
	When        time.Time
}

type PathHistory struct {
	Commits, Authors int
	Last, Previous   time.Time
}

type Staging interface {
	Stage(ctx context.Context, sel []Staged) error
	StageFiles(ctx context.Context, paths ...string) error
	Unstage(ctx context.Context, paths ...string) error
	Track(ctx context.Context, paths ...string) error
	Untrack(ctx context.Context, paths ...string) error
	Move(ctx context.Context, from, to string) error
	Write(ctx context.Context, data ...[]byte) ([]Oid, error)
	WriteFiles(ctx context.Context, paths ...string) ([]Oid, error)
	WriteFrom(ctx context.Context, path string, content io.Reader) (Oid, error)
	GitlinkHead(ctx context.Context, path string) (head Oid, ok bool, err error)
	Commit(ctx context.Context, c CommitRequest) Op[Event, Oid]
	Reword(ctx context.Context, messages map[Oid]string) (Oid, error)
	Reset(ctx context.Context, to Oid, mode ResetMode) error
	UpdateRef(ctx context.Context, ref Ref, to, from Oid, reason string) error
	Checkout(ctx context.Context, paths ...string) error
	KeepFolder(ctx context.Context, message string) (commit, tree Oid, err error)
}

type Staged struct {
	Path  string
	Whole bool
	Blob  Oid
	Mode  Mode
}

type CommitRequest struct {
	Message   string
	Amend     bool
	Env       []string
	HooksPath string
}

type ResetMode uint8

const (
	Soft ResetMode = iota
	Mixed
	Keep
	Hard
)

type Remotes interface {
	Fetch(ctx context.Context, remote string, specs ...Refspec) Op[Event, struct{}]
	Push(ctx context.Context, p PushRequest) Op[Event, PushResult]
	CanPush(ctx context.Context, p PushRequest) error
	RemoteHead(ctx context.Context, remote, branch string) (Oid, error)
	RemoteURLs(ctx context.Context, remote string) (push, fetch string, err error)
	SetUpstream(ctx context.Context, branch, remote string, merge Ref) error
	CreateRemote(ctx context.Context, name, url string) error
	SaveIdentity(ctx context.Context, name, email string) error
}

type Refspec struct {
	Src   string
	Dst   Ref
	Force bool
}

type PushRequest struct {
	Remote    string
	Commit    Oid
	Branch    string
	Lease     Oid
	LeaseAny  bool
	NoVerify  bool
	HooksPath string
}

type PushStep uint8

const (
	StepConnect PushStep = iota
	StepPrePush
	StepSend
	StepRemote
)

type PushResult struct {
	Steps []StepTime
	Sent  int64
}

type StepTime struct {
	Step       PushStep
	Start, End time.Time
}

type Worktrees interface {
	List(ctx context.Context) ([]WorktreeInfo, error)
	Add(ctx context.Context, w AddWorktree) Op[Event, struct{}]
	Remove(ctx context.Context, path string, force bool) Op[Event, struct{}]
	Lock(ctx context.Context, path, reason string) error
	Unlock(ctx context.Context, path string) error
	Prune(ctx context.Context, expire time.Duration) error
	DeleteBranch(ctx context.Context, branch string) error
	RenameBranch(ctx context.Context, from, to string) error
}

type WorktreeInfo struct {
	Path, Branch string
	Head         Oid
	Main         bool
	Locked       string
}

type AddWorktree struct {
	Path, Branch string
	Base         Oid
	New          bool
}

type Surgery interface {
	ApplyHunks(ctx context.Context, patch []byte, opt ApplyOptions) error
	Patch(ctx context.Context, from, to Rev, paths ...string) ([]byte, error)
	Unresolve(ctx context.Context, paths ...string) error
	Merge(ctx context.Context, ref Ref, at Oid, how MergeHow, hooksPath string) Op[Event, struct{}]
	Abort(ctx context.Context) error
	MergeTree(ctx context.Context, ours, theirs Oid) (tree Oid, conflicts []string, err error)
	RebaseCheck(ctx context.Context, c RebaseCheck) (RebaseVerdict, error)
	RemergeFiles(ctx context.Context, merge Oid) (files []FileChange, conflicts []string, err error)
	RemergeDiff(ctx context.Context, merge Oid, path string) (FileDiff, error)
	IndexSide(ctx context.Context, from, to Oid) (StackSide, error)
	WrittenOnDisk(ctx context.Context, from, to Oid) (bool, error)
	NameRev(ctx context.Context, oid Oid, refs string) (string, error)
	Blame(ctx context.Context, at Oid, path string) (Blame, error)
	Bundle(ctx context.Context, w io.Writer, revs ...string) error
	BundleFile(ctx context.Context, file string, revs ...string) error
	FetchBundle(ctx context.Context, file string, refspecs ...string) error
	Unbundle(ctx context.Context, bundle io.Reader) error
}

var ErrBundleBase = errors.New("the repository lacks the commits the bundle starts from")

type WayFile struct {
	Path       string
	By         Oid
	Need, Have string
}

func WayPaths(files []WayFile) []string {
	var out []string
	for _, f := range files {
		out = append(out, f.Path)
	}
	return out
}

type MergeHow uint8

const (
	MergeCommit MergeHow = iota
	MergeFastForward
	Rebase
)

type ApplyOptions struct {
	Cached, Index, Reverse, ThreeWay bool
}

var (
	ErrNotARepository  = errors.New("not a git repository")
	ErrNoCommits       = errors.New("the repository has no commits yet")
	ErrNotFound        = errors.New("no such ref, commit or path")
	ErrMoved           = errors.New("the ref moved meanwhile")
	ErrNothingToCommit = errors.New("nothing to commit")
	ErrNoRemoteRef     = errors.New("the remote has no such ref")
	ErrAuth            = errors.New("the remote refused the sign-in")
	ErrNetwork         = errors.New("the remote could not be reached")
	ErrDiskFull        = errors.New("no space left on the disk")
	ErrLocked          = errors.New("another git holds the index")
	ErrNoRemerge       = errors.New("git has no --remerge-diff (git 2.36 or newer has)")
	ErrOptionLike      = errors.New("a name can't start with -")
	ErrNoReplay        = errors.New("git can't rebase in memory (git 2.44 or newer can)")
)

type RebaseCheck struct {
	Onto, Upstream, Tip Oid
	Paths               []string
}

type RebaseVerdict struct {
	Conflicts []string
}

type NoReplayError struct{ Version string }

func (e *NoReplayError) Error() string {
	return "git " + e.Version + " here can't rebase in memory (2.44 or newer can)"
}

func (e *NoReplayError) Unwrap() error { return ErrNoReplay }

type HookError struct {
	Hook   string
	Code   int
	Output string
}

func (e *HookError) Error() string { return e.Hook + " stopped it" }

type SigningError struct{ Output string }

func (e *SigningError) Error() string { return "signing the commit failed" }

type RejectedError struct {
	Why     Rejection
	Output  string
	Secrets []PushProtection
}

func (e *RejectedError) Error() string { return "the remote refused the push" }

type Rejection uint8

const (
	NotFastForward Rejection = iota
	StaleLease
	ProtectedBranch
	SecretFound
	RemoteHook
)

type PushProtection struct {
	Secret, Commit, Path string
	Line                 int
}

type ConflictError struct {
	Paths  []string
	Output string
}

func (e *ConflictError) Error() string { return "conflicts" }

type DirtyError struct{ Files []string }

func (e *DirtyError) Error() string { return "the worktree has changes" }

type ApplyError struct{ Output string }

func (e *ApplyError) Error() string { return "the patch does not apply" }
