package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/concierge"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
)

func moveClash(target string, paths, dirty []string) error {
	var clash []string
	for _, p := range dirty {
		if slices.Contains(paths, p) {
			clash = append(clash, p)
		}
	}
	if len(clash) == 0 {
		return nil
	}
	return clashError{target: target, paths: clash}
}

type clashError struct {
	target string
	paths  []string
}

func (e clashError) Error() string {
	return fmt.Sprintf("nothing moves: %s has uncommitted changes in %s already; commit or move them there first, or leave those files out", e.target, strings.Join(e.paths, ", "))
}

func (a *App) dirtyPaths(ctx context.Context, dir string) ([]string, error) {
	if err := a.lookFailed("status"); err != nil {
		return nil, err
	}
	ch, err := gitdiff.Status(ctx, a.gitAt(dir))
	if err != nil {
		return nil, err
	}
	paths := make([]string, 0, len(ch.Files))
	for _, f := range ch.Files {
		paths = append(paths, f.Path)
	}
	return paths, nil
}

func (a *App) lookFailed(kind string) error {
	a.lookMu.Lock()
	defer a.lookMu.Unlock()
	if !a.lookFails[kind] {
		return nil
	}
	delete(a.lookFails, kind)
	return errors.New("the read of " + kind + " failed")
}

func (a *App) tellMoved(now time.Time, dst core.ID, from string, paths []string) {
	if len(paths) == 0 {
		return
	}
	text := fmt.Sprintf("%s moved into this worktree from %s, uncommitted: %s. Look at them before you commit.",
		plural(len(paths), "file was", "files were"), from, strings.Join(paths, ", "))
	for _, ag := range a.State.Agents {
		if ag.WorktreeID == dst {
			_ = a.Dispatch(now, core.TellAgent{AgentID: ag.ID, Text: text, At: now})
		}
	}
}

const paramIntoDirty = "into_dirty"

func intoDirty(p map[string]string) (dirty []string, read bool) {
	raw, ok := p[paramIntoDirty]
	delete(p, paramIntoDirty)
	if !ok {
		return nil, false
	}
	return dirty, json.Unmarshal([]byte(raw), &dirty) == nil
}

const paramOwnWork = "own_work"

type ownWorkParam struct {
	Uncommitted []string `json:"uncommitted,omitempty"`
	Untracked   []string `json:"untracked,omitempty"`
	Commits     int      `json:"commits,omitempty"`
	Ignored     int      `json:"ignored,omitempty"`
}

func ownWorkOfRow(p map[string]string) (w ownWorkParam, read bool) {
	raw, ok := p[paramOwnWork]
	if !ok {
		return w, false
	}
	return w, json.Unmarshal([]byte(raw), &w) == nil
}

func (a *App) moveChangesTool(ctx context.Context, caller concierge.Caller, t concierge.Tool, raw json.RawMessage) (any, error) {
	items, err := writeItems(raw)
	if err != nil {
		return nil, err
	}
	dirs := make([]string, len(items))
	type startFrom struct{ dst, src, main, name string }
	starts := make([]startFrom, len(items))
	if lerr := a.onLoop(ctx, func() {
		if err = a.notAnAgentTab(caller); err != nil {
			return
		}
		sc := a.scopeOf(caller.ID)
		for i, m := range items {
			delete(m, paramIntoDirty)
			delete(m, paramOwnWork)
			if arg(m, "into") == "" {
				continue
			}
			isp, target, ferr := a.findWorktree(sc, arg(m, "into"))
			if ferr != nil {
				continue
			}
			dirs[i] = expandHome(a.Files, target.Path)
			if arg(m, "start_from") != "true" {
				continue
			}
			if _, src, serr := a.findWorktree(sc, arg(m, "worktree")); serr == nil && len(isp.Worktrees) > 0 {
				starts[i] = startFrom{dst: dirs[i], src: expandHome(a.Files, src.Path), main: expandHome(a.Files, isp.Worktrees[0].Path), name: target.DisplayName()}
			}
		}
	}); lerr != nil {
		return nil, lerr
	}
	if err != nil {
		return nil, err
	}
	for i, dir := range dirs {
		if dir == "" {
			continue
		}
		dirty, derr := a.dirtyPaths(ctx, dir)
		if derr != nil {
			return nil, fmt.Errorf("item %d: could not read the status of the worktree the files go into: %w", i+1, derr)
		}
		list, _ := json.Marshal(dirty)
		items[i][paramIntoDirty] = string(list)
		if st := starts[i]; st.dst != "" {
			w, werr := a.ownWorkOf(ctx, a.realAt(st.dst), a.realAt(st.src), st.dst, st.main, st.name)
			if werr != nil {
				return nil, fmt.Errorf("item %d: Start from: %w", i+1, werr)
			}
			own, _ := json.Marshal(ownWorkParam{Uncommitted: w.uncommitted, Untracked: w.untracked, Commits: w.commits, Ignored: w.ignored})
			items[i][paramOwnWork] = string(own)
		}
	}
	if raw, err = json.Marshal(map[string]any{"items": items}); err != nil {
		return nil, err
	}
	var out any
	if lerr := a.onLoop(ctx, func() { out, err = a.writeTool(a.now(), caller, t, raw) }); lerr != nil {
		return nil, lerr
	}
	return out, err
}
