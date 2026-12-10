package keytally

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
)

type Store interface {
	Load() (Tally, error)
	Save(Tally) error
}

const FileName = "key-uses.json"

func PathBeside(statePath string) string {
	return filepath.Join(filepath.Dir(statePath), FileName)
}

type File struct {
	fsys files.FS
	path string
}

func NewFile(fsys files.FS, path string) *File { return &File{fsys: fsys, path: path} }

func (f *File) Load() (Tally, error) {
	b, err := f.fsys.ReadFile(f.path)
	if errors.Is(err, fs.ErrNotExist) {
		return Tally{}, nil
	}
	if err != nil {
		return Tally{}, fmt.Errorf("reading %s: %w", f.path, err)
	}
	var t Tally
	if err := json.Unmarshal(b, &t); err != nil {
		return Tally{}, fmt.Errorf("parsing %s: %w", f.path, err)
	}
	return t, nil
}

func (f *File) Save(t Tally) error {
	b, err := json.Marshal(t)
	if err != nil {
		return fmt.Errorf("encoding the key tally: %w", err)
	}
	dir := filepath.Dir(f.path)
	if err := f.fsys.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("creating %s: %w", dir, err)
	}
	tmp := f.path + ".new"
	if err := f.fsys.WriteFile(tmp, b, 0o600); err != nil {
		return fmt.Errorf("writing %s: %w", tmp, err)
	}
	if err := f.fsys.Rename(tmp, f.path); err != nil {
		return fmt.Errorf("replacing %s: %w", f.path, err)
	}
	return nil
}

type Memory struct {
	mu    sync.Mutex
	t     Tally
	Fail  error
	Saves int
}

func (m *Memory) Load() (Tally, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.t.Clone(), nil
}

func (m *Memory) Save(t Tally) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.Fail != nil {
		return m.Fail
	}
	m.t, m.Saves = t.Clone(), m.Saves+1
	return nil
}

type Behind struct {
	inner Store

	mu      sync.Mutex
	pending *Tally
	last    Tally
	running bool
	err     error
	idle    *sync.Cond
}

func NewBehind(inner Store) *Behind {
	b := &Behind{inner: inner}
	b.idle = sync.NewCond(&b.mu)
	return b
}

func (b *Behind) Load() (Tally, error) {
	if err := b.Wait(); err != nil {
		return Tally{}, err
	}
	t, err := b.inner.Load()
	b.mu.Lock()
	b.last = t.Clone()
	b.mu.Unlock()
	return t, err
}

func (b *Behind) Latest() Tally {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.last.Clone()
}

func (b *Behind) Save(t Tally) error {
	c := t.Clone()
	b.mu.Lock()
	defer b.mu.Unlock()
	b.pending, b.last = &c, c.Clone()
	if !b.running {
		b.running = true
		crash.Go("saving the key tally", b.drain)
	}
	return b.err
}

func (b *Behind) drain() {
	b.mu.Lock()
	for b.pending != nil {
		t := *b.pending
		b.pending = nil
		b.mu.Unlock()
		err := b.inner.Save(t)
		b.mu.Lock()
		b.err = err
	}
	b.running = false
	b.idle.Broadcast()
	b.mu.Unlock()
}

func (b *Behind) Wait() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	for b.running {
		b.idle.Wait()
	}
	return b.err
}

type Keeper struct {
	store Store
	t     Tally
}

func NewKeeper(s Store) *Keeper {
	k, _ := LoadKeeper(s)
	return k
}

func LoadKeeper(s Store) (*Keeper, error) {
	t, err := s.Load()
	return &Keeper{store: s, t: t}, err
}

func (k *Keeper) Use(a keymap.Action, w Way, now time.Time) error {
	if !k.t.Use(a, w, now) {
		return nil
	}
	return k.store.Save(k.t)
}

func (k *Keeper) Counts(now time.Time) map[keymap.Action]float64 { return k.t.Counts(now) }

func (k *Keeper) Splits(now time.Time) (map[keymap.Action]Split, time.Time) {
	return k.t.Splits(now), k.t.SplitSince
}

func (k *Keeper) Tally() Tally { return k.t.Clone() }

func (k *Keeper) Change(f func(*Tally)) error {
	f(&k.t)
	return k.store.Save(k.t)
}
