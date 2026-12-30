package git

import (
	"context"
	"io"
	"time"
)

func Broken(err error) Real { return broken{err} }

type broken struct{ err error }

func failed[R any](err error) Op[Event, R] {
	o := newOp[R]()
	var zero R
	o.Finish(zero, err)
	return o
}

func (b broken) Head(context.Context) (Head, error)                        { return Head{}, b.err }
func (b broken) Resolve(context.Context, ...Ref) (map[Ref]Oid, error)      { return nil, b.err }
func (b broken) Refs(context.Context, ...string) ([]RefInfo, error)        { return nil, b.err }
func (b broken) CommitsByPrefix(context.Context, string) ([]Oid, error)    { return nil, b.err }
func (b broken) Compare(context.Context, Oid, Oid) (Comparison, error)     { return Comparison{}, b.err }
func (b broken) MergeBase(context.Context, Oid, Oid) (Oid, error)          { return "", b.err }
func (b broken) IsAncestor(context.Context, Oid, Oid) (bool, error)        { return false, b.err }
func (b broken) Reflog(context.Context, Ref, int) ([]ReflogEntry, error)   { return nil, b.err }
func (b broken) Config(context.Context) (Config, error)                    { return Config{}, b.err }
func (b broken) Paths(context.Context) (Paths, error)                      { return Paths{}, b.err }
func (b broken) Shallow(context.Context) (bool, error)                     { return false, b.err }
func (b broken) Count(context.Context, LogQuery) (int, error)              { return 0, b.err }
func (b broken) Status(context.Context, StatusOptions) (Status, error)     { return Status{}, b.err }
func (b broken) Tracked(context.Context, ...string) ([]string, error)      { return nil, b.err }
func (b broken) HiddenFromStatus(context.Context) ([]string, error)        { return nil, b.err }
func (b broken) Names(context.Context, Oid, Oid, string) ([]string, error) { return nil, b.err }
func (b broken) AddedIn(context.Context, Oid, Oid) ([]string, error)       { return nil, b.err }
func (b broken) IgnoredAt(context.Context, Oid, ...string) ([]string, error) {
	return nil, b.err
}
func (b broken) InTheWay(context.Context, Oid, Oid, MergeHow) ([]WayFile, error) {
	return nil, b.err
}
func (b broken) Read(context.Context, int, ...Oid) (map[Oid][]byte, error) { return nil, b.err }
func (b broken) Files(context.Context, Rev, Rev, DiffOptions) ([]FileChange, error) {
	return nil, b.err
}
func (b broken) FileDiff(context.Context, Rev, Rev, string, DiffOptions) (FileDiff, error) {
	return FileDiff{}, b.err
}
func (b broken) FileDiffs(context.Context, Rev, Rev, DiffOptions, ...string) ([]FileDiff, error) {
	return nil, b.err
}
func (b broken) Blobs(context.Context, Rev, ...string) (map[string]Blob, error) { return nil, b.err }
func (b broken) Contents(context.Context, Rev, ...string) (map[string][]byte, error) {
	return nil, b.err
}
func (b broken) Attributes(context.Context, []string, ...string) (map[string]map[string]string, error) {
	return nil, b.err
}
func (b broken) Log(context.Context, LogQuery) ([]CommitInfo, error) { return nil, b.err }
func (b broken) Changed(context.Context, time.Time) (map[string]PathHistory, error) {
	return nil, b.err
}
func (b broken) Stage(context.Context, []Staged) error                      { return b.err }
func (b broken) Unstage(context.Context, ...string) error                   { return b.err }
func (b broken) StageFiles(context.Context, ...string) error                { return b.err }
func (b broken) Track(context.Context, ...string) error                     { return b.err }
func (b broken) Untrack(context.Context, ...string) error                   { return b.err }
func (b broken) Move(context.Context, string, string) error                 { return b.err }
func (b broken) Write(context.Context, ...[]byte) ([]Oid, error)            { return nil, b.err }
func (b broken) WriteFiles(context.Context, ...string) ([]Oid, error)       { return nil, b.err }
func (b broken) WriteFrom(context.Context, string, io.Reader) (Oid, error)  { return "", b.err }
func (b broken) GitlinkHead(context.Context, string) (Oid, bool, error)     { return "", false, b.err }
func (b broken) Commit(context.Context, CommitRequest) Op[Event, Oid]       { return failed[Oid](b.err) }
func (b broken) Reword(context.Context, map[Oid]string) (Oid, error)        { return "", b.err }
func (b broken) Reset(context.Context, Oid, ResetMode) error                { return b.err }
func (b broken) UpdateRef(context.Context, Ref, Oid, Oid, string) error     { return b.err }
func (b broken) Checkout(context.Context, ...string) error                  { return b.err }
func (b broken) KeepFolder(context.Context, string) (Oid, Oid, error)       { return "", "", b.err }
func (b broken) RemoteURLs(context.Context, string) (string, string, error) { return "", "", b.err }
func (b broken) CanPush(context.Context, PushRequest) error                 { return b.err }
func (b broken) RemoteHead(context.Context, string, string) (Oid, error)    { return "", b.err }
func (b broken) SetUpstream(context.Context, string, string, Ref) error     { return b.err }
func (b broken) CreateRemote(context.Context, string, string) error         { return b.err }
func (b broken) SaveIdentity(context.Context, string, string) error         { return b.err }
func (b broken) List(context.Context) ([]WorktreeInfo, error)               { return nil, b.err }
func (b broken) Lock(context.Context, string, string) error                 { return b.err }
func (b broken) Unlock(context.Context, string) error                       { return b.err }
func (b broken) Prune(context.Context, time.Duration) error                 { return b.err }
func (b broken) DeleteBranch(context.Context, string) error                 { return b.err }
func (b broken) RenameBranch(context.Context, string, string) error         { return b.err }
func (b broken) ApplyHunks(context.Context, []byte, ApplyOptions) error     { return b.err }
func (b broken) Patch(context.Context, Rev, Rev, ...string) ([]byte, error) { return nil, b.err }
func (b broken) Unresolve(context.Context, ...string) error                 { return b.err }
func (b broken) Abort(context.Context) error                                { return b.err }
func (b broken) NameRev(context.Context, Oid, string) (string, error)       { return "", b.err }
func (b broken) Blame(context.Context, Oid, string) (Blame, error)          { return Blame{}, b.err }
func (b broken) RemergeDiff(context.Context, Oid, string) (FileDiff, error) {
	return FileDiff{}, b.err
}
func (b broken) IndexSide(context.Context, Oid, Oid) (StackSide, error) { return 0, b.err }
func (b broken) WrittenOnDisk(context.Context, Oid, Oid) (bool, error)  { return false, b.err }
func (b broken) RemergeFiles(context.Context, Oid) ([]FileChange, []string, error) {
	return nil, nil, b.err
}
func (b broken) MergeTree(context.Context, Oid, Oid) (Oid, []string, error) {
	return "", nil, b.err
}
func (b broken) RebaseCheck(context.Context, RebaseCheck) (RebaseVerdict, error) {
	return RebaseVerdict{}, b.err
}
func (b broken) Fetch(context.Context, string, ...Refspec) Op[Event, struct{}] {
	return failed[struct{}](b.err)
}
func (b broken) Push(context.Context, PushRequest) Op[Event, PushResult] {
	return failed[PushResult](b.err)
}
func (b broken) Add(context.Context, AddWorktree) Op[Event, struct{}] {
	return failed[struct{}](b.err)
}
func (b broken) Remove(context.Context, string, bool) Op[Event, struct{}] {
	return failed[struct{}](b.err)
}
func (b broken) Merge(context.Context, Ref, Oid, MergeHow, string) Op[Event, struct{}] {
	return failed[struct{}](b.err)
}

func (b broken) Bundle(context.Context, io.Writer, ...string) error   { return b.err }
func (b broken) BundleFile(context.Context, string, ...string) error  { return b.err }
func (b broken) FetchBundle(context.Context, string, ...string) error { return b.err }
func (b broken) Unbundle(context.Context, io.Reader) error            { return b.err }
