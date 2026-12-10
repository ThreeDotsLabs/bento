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
	Graph   *Graph
	GoMod   *GoMod
}

type Source interface {
	Versions(ctx context.Context, t Tool) ([]string, error)
	Lock(ctx context.Context, t Tool, version string) (Locked, error)
}

type Entry struct {
	Spec      string            `json:"spec"`
	Version   string            `json:"version"`
	Backend   string            `json:"backend,omitempty"`
	Files     map[Platform]File `json:"files,omitempty"`
	Graph     *Graph            `json:"graph,omitempty"`
	GoMod     *GoMod            `json:"goMod,omitempty"`
	Resolved  time.Time         `json:"resolved,omitzero"`
	Checked   time.Time         `json:"checked,omitzero"`
	Newer     string            `json:"newer,omitempty"`
	Rebuilt   bool              `json:"rebuilt,omitempty"`
	Coming    *Coming           `json:"coming,omitempty"`
	Own       *core.OwnTool     `json:"own,omitempty"`
	MovedFrom string            `json:"movedFrom,omitempty"`
	MovedAt   time.Time         `json:"movedAt,omitzero"`
	Prev      *Entry            `json:"prev,omitempty"`
}

type Lock map[string]Entry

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
			return Entry{Spec: spec, Version: v, Backend: l.Backend, Files: l.Files, Graph: l.Graph, GoMod: l.GoMod, Resolved: now, Checked: now}, nil
		}
		if firstMissing == "" {
			firstMissing = fmt.Sprintf("%s %s has no build for %s", t.Title, v, strings.Join(missing, ", "))
		}
	}
	return Entry{}, errors.New(firstMissing)
}

func missingPlatforms(t Tool, l Locked) []string {
	if t.Checked != "" && len(l.Files) == 0 || l.Graph != nil || l.GoMod != nil {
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

const OfferAfter = 3 * 24 * time.Hour

type Coming struct {
	Version string    `json:"version"`
	Rebuilt bool      `json:"rebuilt,omitempty"`
	Seen    time.Time `json:"seen"`
}

func Refresh(ctx context.Context, src Source, lock Lock, wanted map[string]string, now time.Time) (Lock, map[string]Problem) {
	return RefreshWith(ctx, src, lock, wanted, nil, now)
}

func RefreshWith(ctx context.Context, src Source, lock Lock, wanted, updates map[string]string, now time.Time) (Lock, map[string]Problem) {
	out := Lock{}
	problems := map[string]Problem{}
	names := make([]string, 0, len(wanted))
	for n := range wanted {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, name := range names {
		spec := wanted[name]
		e, had := lock[name]
		follows := e.Own == nil && updates[name] != ""
		if had && (e.Own != nil || FromRegistry(name, e) && !follows) && e.Spec == spec {
			out[name] = e
			continue
		}
		t, ok := Find(name)
		if !ok && IsNpm(name) {
			t, ok = NpmTool(name, Entry{}), true
		}
		if !ok && IsGo(name) {
			t, ok = GoTool(name, Entry{}, ""), true
		}
		if had && !ok {
			t, ok = ToolOf(name, e)
		}
		if !ok {
			problems[name] = Problem{Kind: UnknownTool, Text: fmt.Sprintf("%q isn't in bento's catalogue: %s", name, strings.Join(Titles(), ", "))}
			continue
		}
		fresh := had && e.Spec == spec && e.Version != ""
		if fresh && now.Sub(e.Checked) < CheckEvery {
			out[name] = e
			continue
		}
		if !fresh {
			next, err := Resolve(ctx, src, t, spec, now)
			if err != nil {
				problems[name] = problemOf(err)
				if had {
					out[name] = e
				}
				continue
			}
			out[name] = next
			continue
		}
		found, rebuilt, err := newerThan(ctx, src, t, e, now)
		if err != nil {
			problems[name] = problemOf(err)
			out[name] = e
			continue
		}
		e.see(found, rebuilt, now)
		e.Checked = now
		if next, ok := movedByItself(ctx, src, t, e, updates[name], found, rebuilt, now); ok {
			e = next
		}
		out[name] = e
	}
	for name, p := range NeedsOf(out) {
		if _, bad := problems[name]; !bad {
			problems[name] = p
		}
	}
	return out, problems
}

func newerThan(ctx context.Context, src Source, t Tool, e Entry, now time.Time) (version string, rebuilt bool, err error) {
	if s, _ := ParseSpec(e.Spec); s.Kind == Exact {
		if v := newerOfMajor(ctx, src, t, e.Version); v != "" {
			return v, false, nil
		}
		l, err := src.Lock(ctx, t, e.Version)
		if err != nil || len(l.Files) == 0 && l.Graph == nil {
			return "", false, nil
		}
		return e.Version, !sameFiles(e, Entry{Files: l.Files, Graph: l.Graph}), nil
	}
	next, err := Resolve(ctx, src, t, e.Spec, now)
	if err != nil {
		return "", false, err
	}
	switch c := Compare(next.Version, e.Version); {
	case c > 0:
		return next.Version, false, nil
	case c == 0 && !sameFiles(e, next):
		return e.Version, true, nil
	}
	return "", false, nil
}

func (e *Entry) see(version string, rebuilt bool, now time.Time) {
	if version == "" || e.Newer != "" && !e.Rebuilt && Compare(version, e.Newer) < 0 {
		e.Newer, e.Rebuilt = "", false
	}
	if version == "" || version == e.Newer && rebuilt == e.Rebuilt {
		e.Coming = nil
		return
	}
	if c := e.Coming; c == nil || c.Version != version || c.Rebuilt != rebuilt {
		e.Coming = &Coming{Version: version, Rebuilt: rebuilt, Seen: now}
	}
	if now.Sub(e.Coming.Seen) >= OfferAfter {
		e.Newer, e.Rebuilt, e.Coming = e.Coming.Version, e.Coming.Rebuilt, nil
	}
}

func (e *Entry) See(version string, now time.Time) { e.see(version, false, now) }

func (l Lock) WithoutRebuilds(frozen map[string]bool) Lock {
	out := Lock{}
	for n, e := range l {
		if !frozen[n] {
			if e.Rebuilt {
				e.Newer, e.Rebuilt = "", false
			}
			if e.Coming != nil && e.Coming.Rebuilt {
				e.Coming = nil
			}
		}
		out[n] = e
	}
	return out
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
		if e.Own != nil || FromRegistry(n, e) || IsNpm(n) || IsGo(n) {
			own = append(own, n)
		}
	}
	sort.Strings(own)
	return slices.Clip(append(out, own...))
}

type State struct {
	Lock     Lock
	Problems map[string]Problem
	Stops    map[string]core.StartStop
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

func movedByItself(ctx context.Context, src Source, t Tool, e Entry, mode, found string, rebuilt bool, now time.Time) (Entry, bool) {
	if found == "" || rebuilt || e.Own != nil {
		return e, false
	}
	if s, _ := ParseSpec(e.Spec); s.Kind == Exact {
		return e, false
	}
	switch mode {
	case core.ToolUpdatesAtOnce:
	case core.ToolUpdatesAfterWait:
		if e.Newer != found {
			return e, false
		}
	default:
		return e, false
	}
	next, err := Resolve(ctx, src, t, e.Spec, now)
	if err != nil || Compare(next.Version, e.Version) <= 0 || !SameTrust(e, next) {
		return e, false
	}
	prev := e
	prev.Prev = nil
	next.MovedFrom, next.MovedAt, next.Prev = e.Version, now, &prev
	return next, true
}
