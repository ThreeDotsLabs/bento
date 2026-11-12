package app

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/concierge"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/detect"
	"github.com/ThreeDotsLabs/bento/internal/spaceconfig"
	"github.com/ThreeDotsLabs/bento/internal/worktree"
)

type newSpaceSeen struct {
	settings core.SandboxSettings
	det      detect.Detection
	detected bool
}

func (a *App) newSpaceSeen() newSpaceSeen {
	return newSpaceSeen{settings: a.State.Sandboxing, det: a.sbx.detection, detected: a.sbx.detected}
}

func (a *App) readNewSpaceFacts(ctx context.Context, typed, dir string, seen newSpaceSeen) (core.NewSpaceFacts, error) {
	repo, err := a.Worktrees.Inspect(dir)
	switch {
	case errors.Is(err, worktree.ErrMissing):
		return core.NewSpaceFacts{}, errors.New(core.FolderMissing(typed))
	case errors.Is(err, worktree.ErrNotFolder):
		return core.NewSpaceFacts{}, errors.New(core.FolderIsFile(typed))
	case err != nil:
		return core.NewSpaceFacts{}, err
	}
	det := seen.det
	if !seen.detected && seen.settings.DefaultType != core.SandboxNone {
		det = a.sandboxDetect()(ctx)
	}
	f := core.NewSpaceFacts{Folder: dir, Root: repo.Root, Branch: repo.Branch, Git: repo.Git}
	f.Sandbox = sandbox.NewSpaceSandbox(seen.settings, func(t core.SandboxType) bool {
		return det.Runs(t, seen.settings.Engine)
	})
	if file, err := a.RepoSandbox(repo.Root); err == nil && file.HasSandbox {
		f.Sandbox, f.ForProject = file.Sandbox, file.Shared
	}
	if f.Sandbox.On() && f.Sandbox.Network == core.NetUnset {
		return core.NewSpaceFacts{}, fmt.Errorf("New Space would ask for %s's network first: Settings' usual network isn't one it has. Add %s with New Space, or set the usual network in Settings › Sandboxing", f.Sandbox.Type.Name(), typed)
	}
	f.Command = spaceconfig.DefaultAgent.Command
	if cfg, err := filedConfig(a.Files, repo.Root); err == nil {
		f.Command = cmp.Or(cfg.Agent.Command, f.Command)
	}
	return f, nil
}

func (a *App) addSpace(ctx context.Context, caller concierge.Caller, t concierge.Tool, raw json.RawMessage) (any, error) {
	var args struct {
		Path string `json:"path"`
		Name string `json:"name"`
	}
	if err := decode(raw, &args); err != nil {
		return nil, err
	}
	typed := strings.TrimRight(strings.TrimSpace(args.Path), "/")
	if typed == "" {
		return nil, errors.New("path is the folder to add, as ~/notes/journal")
	}
	dir := filepath.Clean(expandPath(a.Files, typed))
	var seen newSpaceSeen
	if err := a.onLoop(ctx, func() { seen = a.newSpaceSeen() }); err != nil {
		return nil, err
	}
	f, err := a.readNewSpaceFacts(ctx, typed, dir, seen)
	if err != nil {
		return nil, err
	}
	facts, _ := json.Marshal(f)
	var out any
	var refused error
	if err := a.onLoop(ctx, func() {
		p := map[string]string{
			core.UseParamPick: "folder:" + typed, core.UseParamPath: typed,
			core.UseParamName: a.freeSpaceName(cmp.Or(strings.TrimSpace(args.Name), filepath.Base(dir)), ""), useParamNameFor: typed,
			core.UseParamNewSpace: string(facts),
		}
		row, serr := a.useRow(p)
		if serr != nil {
			refused = serr
			return
		}
		row.Ref, row.Editable = "space:"+dir, nil
		out, refused = a.stageBuilt(a.now(), caller, t, []core.ApprovalItem{row})
	}); err != nil {
		return nil, err
	}
	if refused != nil {
		return nil, refused
	}
	return out, nil
}

func (a *App) freeSpaceName(base, repo string) string {
	if _, taken := a.State.SpaceByName(base); taken {
		if owner, _, ok := strings.Cut(repo, "/"); ok {
			base = owner + "-" + base
		}
	}
	name := base
	for i := 2; ; i++ {
		if _, taken := a.State.SpaceByName(name); !taken {
			return name
		}
		name = fmt.Sprintf("%s-%d", base, i)
	}
}

func (a *App) addSpaceAt(it core.ApprovalItem, path, repo string, done func(core.ID, error)) {
	dir := filepath.Clean(expandPath(a.Files, path))
	if sp, ok := a.State.SpaceAtFolder(dir, a.expand); ok {
		done(sp.ID, nil)
		return
	}
	by := a.changeByNow()
	add := func(f core.NewSpaceFacts) {
		defer a.actAs(by)()
		if sp, ok := a.State.SpaceAtFolder(f.Root, a.expand); ok {
			done(sp.ID, nil)
			return
		}
		name := it.Param(core.UseParamName)
		if name == "" || a.spaceNamed(name) {
			name = a.freeSpaceName(cmp.Or(name, filepath.Base(dir)), repo)
		}
		cmd := core.NewSpace{Name: name, Path: f.Root, Branch: f.Branch, NoGit: !f.Git, Sandbox: f.Sandbox, SandboxForProject: f.ForProject, NoTab: repo != ""}
		if err := a.Dispatch(a.now(), cmd); err != nil {
			done("", err)
			return
		}
		sp, ok := a.State.SpaceByName(name)
		if !ok {
			done("", errors.New("the space was not added"))
			return
		}
		done(sp.ID, nil)
	}
	if f, ok := it.NewSpaceFactsOf(dir); ok {
		add(f)
		return
	}
	seen := a.newSpaceSeen()
	a.background(func() {
		f, err := a.readNewSpaceFacts(context.Background(), path, dir, seen)
		a.post(func() {
			if err != nil {
				done("", err)
				return
			}
			add(f)
		})
	})
}

func (a *App) addClonedSpace(now time.Time, path, repo string, f core.NewSpaceFacts) (core.ID, error) {
	if sp, ok := a.State.SpaceAtFolder(filepath.Clean(expandPath(a.Files, path)), a.expand); ok {
		return sp.ID, nil
	}
	name := a.freeSpaceName(filepath.Base(expandPath(a.Files, path)), repo)
	if err := a.Dispatch(now, core.NewSpace{Name: name, Path: path, Sandbox: f.Sandbox, SandboxForProject: f.ForProject, NoTab: true}); err != nil {
		return "", err
	}
	sp, ok := a.State.SpaceByName(name)
	if !ok {
		return "", errors.New("the space was not added")
	}
	return sp.ID, nil
}

func (a *App) spaceNamed(name string) bool {
	_, ok := a.State.SpaceByName(name)
	return ok
}
