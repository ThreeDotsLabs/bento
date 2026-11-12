package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
)

type File struct {
	URL      string `json:"url,omitempty"`
	Checksum string `json:"checksum,omitempty"`
}

type Locked struct {
	Backend string
	Files   map[Platform]File
}

type Source interface {
	Versions(ctx context.Context, t Tool) ([]string, error)
	Lock(ctx context.Context, t Tool, version string) (Locked, error)
}

type Entry struct {
	Spec     string            `json:"spec"`
	Version  string            `json:"version"`
	Backend  string            `json:"backend,omitempty"`
	Files    map[Platform]File `json:"files,omitempty"`
	Resolved time.Time         `json:"resolved,omitzero"`
	Checked  time.Time         `json:"checked,omitzero"`
	Newer    string            `json:"newer,omitempty"`
	Own      *core.OwnTool     `json:"own,omitempty"`
}

type Lock map[string]Entry

type Change struct {
	Tool, From, To string
}

const maxTries = 5

func Resolve(ctx context.Context, src Source, t Tool, spec string, now time.Time) (Entry, error) {
	s, err := ParseSpec(spec)
	if err != nil {
		return Entry{}, err
	}
	listed, err := src.Versions(ctx, t)
	if err != nil {
		return Entry{}, fmt.Errorf("listing %s's versions: %w", t.Title, err)
	}
	cands, err := t.candidates(s, listed)
	if err != nil {
		return Entry{}, err
	}
	var firstMissing string
	for i, v := range cands {
		if i == maxTries {
			break
		}
		l, err := src.Lock(ctx, t, v)
		if err != nil {
			return Entry{}, fmt.Errorf("locking %s %s: %w", t.Title, v, err)
		}
		missing := missingPlatforms(t, l)
		if len(missing) == 0 {
			return Entry{Spec: spec, Version: v, Backend: l.Backend, Files: l.Files, Resolved: now, Checked: now}, nil
		}
		if firstMissing == "" {
			firstMissing = fmt.Sprintf("%s %s has no build for %s", t.Title, v, strings.Join(missing, ", "))
		}
	}
	return Entry{}, errors.New(firstMissing)
}

func missingPlatforms(t Tool, l Locked) []string {
	if t.Checked != "" && len(l.Files) == 0 {
		return nil
	}
	var out []string
	for _, p := range Platforms {
		if f, ok := l.Files[p]; !ok || f.URL == "" {
			out = append(out, string(p))
		}
	}
	return out
}

const CheckEvery = 24 * time.Hour

func Refresh(ctx context.Context, src Source, lock Lock, wanted map[string]string, now time.Time) (Lock, []Change, map[string]string) {
	out := Lock{}
	var changes []Change
	problems := map[string]string{}
	names := make([]string, 0, len(wanted))
	for n := range wanted {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, name := range names {
		spec := wanted[name]
		e, had := lock[name]
		if had && (e.Own != nil || FromRegistry(name, e)) && e.Spec == spec {
			out[name] = e
			continue
		}
		t, ok := Find(name)
		if had && !ok {
			t, ok = ToolOf(name, e)
		}
		if !ok {
			problems[name] = fmt.Sprintf("%q isn't in bento's catalogue: %s", name, strings.Join(Titles(), ", "))
			continue
		}
		fresh := had && e.Spec == spec && e.Version != ""
		if fresh && now.Sub(e.Checked) < CheckEvery {
			out[name] = e
			continue
		}
		if fresh {
			if s, _ := ParseSpec(spec); s.Kind == Exact {
				e.Newer = newerOfMajor(ctx, src, t, e.Version)
				e.Checked = now
				out[name] = e
				continue
			}
		}
		next, err := Resolve(ctx, src, t, spec, now)
		if err != nil {
			problems[name] = err.Error()
			if had {
				out[name] = e
			}
			continue
		}
		if fresh && next.Version != e.Version {
			changes = append(changes, Change{Tool: name, From: e.Version, To: next.Version})
		}
		if fresh && next.Version == e.Version {
			next.Resolved = e.Resolved
		}
		out[name] = next
	}
	return out, changes, problems
}

func newerOfMajor(ctx context.Context, src Source, t Tool, version string) string {
	listed, err := src.Versions(ctx, t)
	if err != nil {
		return ""
	}
	for _, v := range t.releases(listed) {
		if major(v) == major(version) {
			if Compare(v, version) > 0 {
				return v
			}
			return ""
		}
	}
	return ""
}

type Locks struct {
	mu     sync.Mutex
	fsys   files.FS
	path   string
	spaces map[string]Lock
}

func LoadLocks(fsys files.FS, path string) (*Locks, error) {
	ls := &Locks{fsys: fsys, path: path, spaces: map[string]Lock{}}
	b, err := fsys.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return ls, nil
	}
	if err != nil {
		return ls, err
	}
	var f struct {
		Spaces map[string]Lock `json:"spaces"`
	}
	if err := json.Unmarshal(b, &f); err != nil {
		return ls, fmt.Errorf("reading %s: %w", path, err)
	}
	if f.Spaces != nil {
		ls.spaces = f.Spaces
	}
	return ls, nil
}

func (ls *Locks) Of(space string) Lock {
	ls.mu.Lock()
	defer ls.mu.Unlock()
	out := Lock{}
	for k, v := range ls.spaces[space] {
		out[k] = v
	}
	return out
}

func (ls *Locks) Set(space string, l Lock) {
	ls.mu.Lock()
	defer ls.mu.Unlock()
	if len(l) == 0 {
		delete(ls.spaces, space)
		return
	}
	ls.spaces[space] = l
}

func (ls *Locks) Save() error {
	ls.mu.Lock()
	b, err := json.MarshalIndent(struct {
		Spaces map[string]Lock `json:"spaces"`
	}{ls.spaces}, "", "  ")
	ls.mu.Unlock()
	if err != nil {
		return err
	}
	if err := ls.fsys.MkdirAll(filepath.Dir(ls.path), 0o755); err != nil {
		return err
	}
	tmp := ls.path + ".part"
	if err := ls.fsys.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return ls.fsys.Rename(tmp, ls.path)
}

func (l Lock) Names() []string {
	var out []string
	for _, t := range Catalogue {
		if e, ok := l[t.Name]; ok && e.Own == nil {
			out = append(out, t.Name)
		}
	}
	var own []string
	for n, e := range l {
		if e.Own != nil || FromRegistry(n, e) {
			own = append(own, n)
		}
	}
	sort.Strings(own)
	return slices.Clip(append(out, own...))
}

type State struct {
	Lock     Lock
	Problems map[string]string
	Held     []Held
	Moved    []Moved
	Where    string
}

func Words(wanted map[string]string) string {
	names := make([]string, 0, len(wanted))
	for n := range wanted {
		names = append(names, n)
	}
	sort.Strings(names)
	parts := make([]string, len(names))
	for i, n := range names {
		title := n
		if t, ok := Find(n); ok {
			title = t.Title
		}
		parts[i] = title + " " + wanted[n]
	}
	return strings.Join(parts, ", ")
}
