package store

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync"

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
		return core.NewState(), nil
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
	fsys files.FS
	path string
}

func NewJSON(fsys files.FS, path string) *JSON { return &JSON{fsys: fsys, path: path} }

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
	b, err := j.fsys.ReadFile(j.path)
	if errors.Is(err, os.ErrNotExist) {
		return core.NewState(), nil
	}
	if err != nil {
		return nil, fmt.Errorf("reading %s: %w", j.path, err)
	}
	s, err := decode(b)
	if err != nil {
		return nil, fmt.Errorf("parsing %s: %w", j.path, err)
	}
	return s, nil
}

func (j *JSON) Save(s *core.State) error {
	b, err := encode(s)
	if err != nil {
		return err
	}
	return j.write(b)
}

func (j *JSON) write(b []byte) error {
	if err := j.fsys.MkdirAll(filepath.Dir(j.path), 0o755); err != nil {
		return fmt.Errorf("creating %s: %w", filepath.Dir(j.path), err)
	}
	tmp, err := j.fsys.CreateTemp(filepath.Dir(j.path), ".state-*.json")
	if err != nil {
		return fmt.Errorf("creating temp file: %w", err)
	}
	defer j.fsys.Remove(tmp.Name())
	if _, err := tmp.Write(b); err != nil {
		tmp.Close()
		return fmt.Errorf("writing %s: %w", tmp.Name(), err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("closing %s: %w", tmp.Name(), err)
	}
	if err := j.fsys.Rename(tmp.Name(), j.path); err != nil {
		return fmt.Errorf("replacing %s: %w", j.path, err)
	}
	return nil
}

func encode(s *core.State) ([]byte, error) {
	b, err := json.Marshal(s)
	if err != nil {
		return nil, fmt.Errorf("encoding state: %w", err)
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
	s.PruneSettingsHistory(core.Now())
	s.Removed = slices.DeleteFunc(s.Removed, func(r core.RemovedWorktree) bool {
		return !r.Gone || r.Worktree.Branch == "" || r.Worktree.Branch == "HEAD"
	})
	for i := range s.Removed {
		s.Removed[i].Lasting = true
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
	write func([]byte) error

	mu      sync.Mutex
	pending []byte
	running bool
	err     error
	idle    *sync.Cond
	spare   []byte

	encMu sync.Mutex
	out   snapshot
	enc   *json.Encoder
}

type snapshot struct{ buf []byte }

func (s *snapshot) Write(p []byte) (int, error) {
	s.buf = append(s.buf, p...)
	return len(p), nil
}

func NewBehind(inner *JSON) *Behind { return newBehind(inner, inner.write) }

func newBehind(inner *JSON, write func([]byte) error) *Behind {
	b := &Behind{inner: inner, write: write}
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
	data, err := b.encode(s)
	if err != nil {
		return err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.pending != nil {
		b.spare = b.pending
	}
	b.pending = data
	if !b.running {
		b.running = true
		crash.Go("saving the state", b.drain)
	}
	return b.err
}

func (b *Behind) encode(s *core.State) ([]byte, error) {
	b.encMu.Lock()
	defer b.encMu.Unlock()
	b.mu.Lock()
	b.out.buf, b.spare = b.spare[:0], nil
	b.mu.Unlock()
	if b.enc == nil {
		b.enc = json.NewEncoder(&b.out)
	}
	if err := b.enc.Encode(s); err != nil {
		return nil, fmt.Errorf("encoding state: %w", err)
	}
	data := bytes.TrimSuffix(b.out.buf, []byte("\n"))
	b.out.buf = nil
	return data, nil
}

func (b *Behind) drain() {
	b.mu.Lock()
	for b.pending != nil {
		data := b.pending
		b.pending = nil
		b.mu.Unlock()
		err := b.safeWrite(data)
		b.mu.Lock()
		b.err = err
		b.spare = data
	}
	b.running = false
	b.idle.Broadcast()
	b.mu.Unlock()
}

func (b *Behind) safeWrite(data []byte) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("saving the state: %v", r)
		}
	}()
	return b.write(data)
}

func (b *Behind) Wait() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	for b.running {
		b.idle.Wait()
	}
	return b.err
}
