package store

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/files"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/crash"
)

type Store interface {
	Load() (*core.State, error)
	Save(*core.State) error
}

type Memory struct {
	mu   sync.Mutex
	data []byte
}

func NewMemory() *Memory { return &Memory{} }

func (m *Memory) Load() (*core.State, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.data == nil {
		return core.NewInstallState(), nil
	}
	return decode(m.data)
}

func (m *Memory) Save(s *core.State) error {
	b, err := encode(s)
	if err != nil {
		return err
	}
	m.mu.Lock()
	m.data = b
	m.mu.Unlock()
	return nil
}

type JSON struct {
	fsys  files.FS
	path  string
	cards string

	mu      sync.Mutex
	written []byte
	seen    fs.FileInfo
	known   bool
	refused error
}

type writtenByAnother struct{ path string }

func (e writtenByAnother) Error() string {
	return "another bento saved " + e.path + " after this one read it: this one wrote nothing over it"
}

func (writtenByAnother) WrittenByAnother() bool { return true }

func WrittenByAnother(err error) bool {
	var w writtenByAnother
	return errors.As(err, &w)
}

func NewJSON(fsys files.FS, path string) *JSON {
	return &JSON{fsys: fsys, path: path, cards: CardsPath(path)}
}

func CardsPath(path string) string {
	return strings.TrimSuffix(path, filepath.Ext(path)) + "-decided-cards.json"
}

type placedCard struct {
	At   int               `json:"at"`
	Card core.ApprovalCard `json:"card"`
}

func decided(c core.ApprovalCard) bool {
	return c.State == core.CardDone || c.State == core.CardRejected || c.State == core.CardWithdrawn
}

func splitCards(all, kept []core.ApprovalCard, gone []placedCard) ([]core.ApprovalCard, []placedCard) {
	for i, c := range all {
		if decided(c) {
			gone = append(gone, placedCard{At: i, Card: c})
		} else {
			kept = append(kept, c)
		}
	}
	return kept, gone
}

func mergeCards(kept []core.ApprovalCard, gone []placedCard) []core.ApprovalCard {
	if len(gone) == 0 {
		return kept
	}
	ids := make(map[core.ID]bool, len(gone))
	for _, p := range gone {
		ids[p.Card.ID] = true
	}
	kept = slices.DeleteFunc(kept, func(c core.ApprovalCard) bool { return ids[c.ID] })
	all := make([]core.ApprovalCard, 0, len(kept)+len(gone))
	k := 0
	for i, p := range gone {
		if p.At < len(all) || p.At-len(all) > len(kept)-k {
			all = append(all, kept[k:]...)
			for _, q := range gone[i:] {
				all = append(all, q.Card)
			}
			return all
		}
		n := p.At - len(all)
		all = append(all, kept[k:k+n]...)
		k += n
		all = append(all, p.Card)
	}
	return append(all, kept[k:]...)
}

type shownState struct {
	*core.State
	Approvals []core.ApprovalCard `json:"approvals,omitempty"`
}

func DefaultPath(fsys files.FS) (string, error) {
	dir := fsys.Getenv("XDG_CONFIG_HOME")
	if dir == "" {
		home, err := fsys.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("resolving home dir: %w", err)
		}
		dir = filepath.Join(home, ".config")
	}
	return filepath.Join(dir, "bento", "state.json"), nil
}

func (j *JSON) Load() (*core.State, error) {
	type cardsRead struct {
		cards []placedCard
		err   error
	}
	read := make(chan cardsRead, 1)
	crash.Go("reading the decided cards", func() {
		r := cardsRead{err: errors.New("bento couldn't read its decided cards")}
		defer func() { read <- r }()
		r.cards, r.err = j.readCards()
	})
	b, seen, err := j.readState()
	if errors.Is(err, os.ErrNotExist) {
		<-read
		j.saw(nil)
		return core.NewInstallState(), nil
	}
	if err != nil {
		<-read
		return nil, fmt.Errorf("reading %s: %w", j.path, err)
	}
	s, err := decode(b)
	r := <-read
	if err != nil {
		return nil, fmt.Errorf("parsing %s: %w", j.path, err)
	}
	if r.err != nil {
		return nil, r.err
	}
	s.Approvals = mergeCards(s.Approvals, r.cards)
	j.saw(seen)
	return s, nil
}

func (j *JSON) readState() ([]byte, fs.FileInfo, error) {
	f, err := j.fsys.Open(j.path)
	if err != nil {
		return nil, nil, err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return nil, nil, err
	}
	var buf bytes.Buffer
	buf.Grow(int(fi.Size()) + bytes.MinRead)
	if _, err := buf.ReadFrom(f); err != nil {
		return nil, nil, err
	}
	return buf.Bytes(), fi, nil
}

func (j *JSON) saw(fi fs.FileInfo) {
	j.mu.Lock()
	j.seen, j.known = fi, true
	j.mu.Unlock()
}

func (j *JSON) stillMine() bool {
	if !j.known {
		return true
	}
	fi, err := j.fsys.Stat(j.path)
	if j.seen == nil {
		return errors.Is(err, os.ErrNotExist)
	}
	if err != nil {
		return true
	}
	same, told := files.SameFile(j.seen, fi)
	if !told {
		return true
	}
	return same && fi.Size() == j.seen.Size() && fi.ModTime().Equal(j.seen.ModTime())
}

func (j *JSON) readCards() ([]placedCard, error) {
	b, err := j.fsys.ReadFile(j.cards)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("reading %s: %w", j.cards, err)
	}
	var cards []placedCard
	if err := json.Unmarshal(b, &cards); err != nil {
		return nil, fmt.Errorf("parsing %s: %w", j.cards, err)
	}
	j.mu.Lock()
	j.written = b
	j.mu.Unlock()
	return cards, nil
}

func (j *JSON) Save(s *core.State) error {
	kept, gone := splitCards(s.Approvals, nil, []placedCard{})
	b, err := encode(&shownState{State: s, Approvals: kept})
	if err != nil {
		return err
	}
	cards, err := encodeCards(gone)
	if err != nil {
		return err
	}
	return j.write(b, cards)
}

func (j *JSON) write(state, cards []byte) error { return j.writeSynced(state, cards, false) }

func (j *JSON) writeSynced(state, cards []byte, synced bool) error {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.refused != nil {
		return j.refused
	}
	if !j.stillMine() {
		j.refused = writtenByAnother{path: j.path}
		return j.refused
	}
	if !bytes.Equal(cards, j.written) {
		if err := j.replace(j.cards, cards, false); err != nil {
			return err
		}
		j.written = append(j.written[:0], cards...)
	}
	return j.replace(j.path, state, synced)
}

func (j *JSON) replace(path string, b []byte, synced bool) error {
	if err := j.fsys.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("creating %s: %w", filepath.Dir(path), err)
	}
	tmp, err := j.fsys.CreateTemp(filepath.Dir(path), ".state-*.json")
	if err != nil {
		return fmt.Errorf("creating temp file: %w", err)
	}
	defer j.fsys.Remove(tmp.Name())
	if _, err := tmp.Write(b); err != nil {
		tmp.Close()
		return fmt.Errorf("writing %s: %w", tmp.Name(), err)
	}
	if synced {
		if err := tmp.Sync(); err != nil {
			tmp.Close()
			return fmt.Errorf("syncing %s: %w", tmp.Name(), err)
		}
	}
	written, statErr := tmp.Stat()
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("closing %s: %w", tmp.Name(), err)
	}
	if err := j.fsys.Rename(tmp.Name(), path); err != nil {
		return fmt.Errorf("replacing %s: %w", path, err)
	}
	if path == j.path {
		j.seen, j.known = written, statErr == nil
	}
	if !synced {
		return nil
	}
	dir, err := j.fsys.Open(filepath.Dir(path))
	if err != nil {
		return notSynced{fmt.Errorf("opening %s: %w", filepath.Dir(path), err)}
	}
	defer dir.Close()
	if err := dir.Sync(); err != nil {
		return notSynced{fmt.Errorf("syncing %s: %w", filepath.Dir(path), err)}
	}
	return nil
}

type notSynced struct{ err error }

func (e notSynced) Error() string { return e.err.Error() }
func (e notSynced) Unwrap() error { return e.err }

func (notSynced) WrittenNotSynced() bool { return true }

func WrittenNotSynced(err error) bool {
	var ns notSynced
	return errors.As(err, &ns)
}

func encode(s any) ([]byte, error) {
	b, err := json.Marshal(s)
	if err != nil {
		return nil, fmt.Errorf("encoding state: %w", err)
	}
	return b, nil
}

func encodeCards(cards []placedCard) ([]byte, error) {
	b, err := json.Marshal(cards)
	if err != nil {
		return nil, fmt.Errorf("encoding the decided cards: %w", err)
	}
	return b, nil
}

func decode(b []byte) (*core.State, error) {
	var s core.State
	if err := json.Unmarshal(b, &s); err != nil {
		return nil, fmt.Errorf("decoding state: %w", err)
	}
	s.MoveTrustToRepos()
	s.MigrateAgentAccess()
	s.MigrateNewSpaceAgent()
	s.MigrateOverviewSpace()
	s.MigrateHostKinds()
	s.PruneSettingsHistory(core.Now())
	s.Removed = slices.DeleteFunc(s.Removed, func(r core.RemovedWorktree) bool {
		return r.Gone && r.Trash == "" && (r.Worktree.Branch == "" || r.Worktree.Branch == "HEAD")
	})
	for i := range s.Removed {
		if s.Removed[i].Gone && s.Removed[i].Trash == "" {
			s.Removed[i].Lasting = true
		}
	}
	if s.RightSidebar.Width == 0 {
		s.RightSidebar.Width = s.Concierge.Width
	}
	s.Concierge.Width = 0
	if s.OpenToolWindows == nil && s.Sidebar.Collapsed {
		s.OpenToolWindows = []string{}
	}
	s.Sidebar.Collapsed = false
	if f := &s.Settings.Freshness; f.Merged == core.MergedGroup {
		f.Merged, f.HideMerged = core.MergedDim, true
	}
	for i := range s.Settings.Accounts {
		if a := &s.Settings.Accounts[i]; a.Way == core.WayTerminal && a.Name == "This Mac\u2019s sign-in" {
			a.Name = core.TerminalAccountName
		}
	}
	for i := range s.PRNews {
		n := &s.PRNews[i]
		if len(n.Kinds) == len(n.Items) {
			continue
		}
		n.Kinds = make([]core.NewsKind, len(n.Items))
		for j, it := range n.Items {
			switch it {
			case "Checks failed":
				n.Kinds[j] = core.NewsFailed
			case "Checks passed":
				n.Kinds[j] = core.NewsChecksPassed
			}
		}
	}
	return &s, nil
}

type Behind struct {
	inner *JSON
	write func(state, cards []byte, synced bool) error

	mu           sync.Mutex
	pending      *core.State
	running      bool
	err          error
	idle         *sync.Cond
	waiters      []syncWaiter
	saved, wrote uint64
	synced       bool
	spare        *core.State
	took         time.Duration
	wroteBytes   int

	copyMu sync.Mutex
	copier *copier

	out      snapshot
	enc      *json.Encoder
	cardsOut snapshot
	cardsEnc *json.Encoder
	kept     []core.ApprovalCard
	gone     []placedCard
}

type snapshot struct{ buf []byte }

func (s *snapshot) Write(p []byte) (int, error) {
	s.buf = append(s.buf, p...)
	return len(p), nil
}

func NewBehind(inner *JSON) *Behind { return newBehind(inner, inner.writeSynced) }

func newBehind(inner *JSON, write func(state, cards []byte, synced bool) error) *Behind {
	b := &Behind{inner: inner, write: write, copier: newStateCopier()}
	b.idle = sync.NewCond(&b.mu)
	return b
}

func (b *Behind) Load() (*core.State, error) {
	if err := b.Wait(); err != nil {
		return nil, err
	}
	return b.inner.Load()
}

func (b *Behind) Save(s *core.State) error {
	data := b.copied(s)
	b.mu.Lock()
	defer b.mu.Unlock()
	b.hand(data, false)
	return b.err
}

func (b *Behind) SaveSynced(s *core.State) func() error {
	data := b.copied(s)
	done := make(chan error, 1)
	b.mu.Lock()
	b.hand(data, true)
	b.waiters = append(b.waiters, syncWaiter{seq: b.saved, done: done})
	b.mu.Unlock()
	return func() error { return <-done }
}

func (b *Behind) EncodeTook() time.Duration {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.took
}

func (b *Behind) Wrote() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.wroteBytes
}

type syncWaiter struct {
	seq  uint64
	done chan error
}

func (b *Behind) copied(s *core.State) *core.State {
	b.copyMu.Lock()
	defer b.copyMu.Unlock()
	b.mu.Lock()
	data := b.spare
	b.spare = nil
	b.mu.Unlock()
	if data == nil {
		data = &core.State{}
	}
	b.copier.state(data, s)
	return data
}

func (b *Behind) hand(data *core.State, synced bool) {
	if b.pending != nil {
		b.spare = b.pending
	}
	b.pending = data
	b.saved++
	b.synced = b.synced || synced
	if !b.running {
		b.running = true
		crash.Go("saving the state", b.drain)
	}
}

func (b *Behind) encode(s *core.State) (state, cards []byte, err error) {
	if b.enc == nil {
		b.enc = json.NewEncoder(&b.out)
		b.cardsEnc = json.NewEncoder(&b.cardsOut)
	}
	if b.gone == nil {
		b.gone = []placedCard{}
	}
	b.kept, b.gone = splitCards(s.Approvals, b.kept[:0], b.gone[:0])
	defer func() {
		clear(b.kept)
		clear(b.gone)
	}()
	b.out.buf = b.out.buf[:0]
	if err := b.enc.Encode(&shownState{State: s, Approvals: b.kept}); err != nil {
		return nil, nil, fmt.Errorf("encoding state: %w", err)
	}
	b.cardsOut.buf = b.cardsOut.buf[:0]
	if err := b.cardsEnc.Encode(b.gone); err != nil {
		return nil, nil, fmt.Errorf("encoding the decided cards: %w", err)
	}
	return bytes.TrimSuffix(b.out.buf, []byte("\n")), bytes.TrimSuffix(b.cardsOut.buf, []byte("\n")), nil
}

func (b *Behind) drain() {
	b.mu.Lock()
	for b.pending != nil {
		data, seq, synced := b.pending, b.saved, b.synced
		b.pending, b.synced = nil, false
		b.mu.Unlock()
		took, size, err := b.safeWrite(data, synced)
		b.mu.Lock()
		b.err, b.wrote, b.took = err, seq, took
		if err == nil {
			b.wroteBytes = size
		}
		b.spare = data
		waiting := b.waiters[:0]
		for _, w := range b.waiters {
			if w.seq <= seq {
				w.done <- err
				continue
			}
			waiting = append(waiting, w)
		}
		b.waiters = waiting
		b.idle.Broadcast()
	}
	b.running = false
	b.idle.Broadcast()
	b.mu.Unlock()
}

func (b *Behind) safeWrite(data *core.State, synced bool) (took time.Duration, size int, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("saving the state: %v", r)
		}
	}()
	start := time.Now()
	state, cards, err := b.encode(data)
	took = time.Since(start)
	if err != nil {
		return took, 0, err
	}
	return took, len(state), b.write(state, cards, synced)
}

func (b *Behind) Wait() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	for b.running {
		b.idle.Wait()
	}
	return b.err
}
