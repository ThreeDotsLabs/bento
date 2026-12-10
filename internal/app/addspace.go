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

	"github.com/ThreeDotsLabs/bento/internal/analytics"
	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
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
	missing := errors.Is(err, worktree.ErrMissing)
	switch {
	case missing:
		repo = worktree.Repo{Root: dir}
	case errors.Is(err, worktree.ErrNotFolder):
		return core.NewSpaceFacts{}, folderIsFile(typed)
	case err != nil:
		return core.NewSpaceFacts{}, err
	}
	det := seen.det
	if !seen.detected && seen.settings.DefaultType != core.SandboxNone {
		det = a.sandboxDetect()(ctx)
	}
	f := core.NewSpaceFacts{Folder: dir, Root: repo.Root, Branch: repo.Branch, Git: repo.Git, Create: missing}
	f.Sandbox = sandbox.NewSpaceSandbox(seen.settings, func(t core.SandboxType) bool {
		return det.Runs(t, seen.settings.Engine)
	})
	if file, err := a.RepoSandbox(repo.Root); !missing && err == nil && file.HasSandbox {
		f.Sandbox, f.ForProject = file.Sandbox, file.Shared
	}
	if f.Sandbox.On() && f.Sandbox.Network == core.NetUnset {
		return core.NewSpaceFacts{}, analytics.WrapFailure(fmt.Errorf("New Space would ask for %s's network first: Settings' usual network isn't one it has. Add %s with New Space, or set the usual network in Settings › Sandboxing", f.Sandbox.Type.Name(), typed),
			func(u *reportpb.Usage) { u.NewSpace.AddFailed.SandboxNetworkUnset++ })
	}
	f.Command = spaceconfig.DefaultAgent.Command
	if cfg, err := filedConfig(a.Files, repo.Root); !missing && err == nil {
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
		if f.Create {
			p[core.UseParamCreate] = typed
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
	by, who := a.changeByNow(), cmp.Or(a.actor, analytics.Bento)
	add := func(f core.NewSpaceFacts) {
		defer a.actAs(by)()
		defer a.acting(who)()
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
			done("", analytics.WrapFailure(err, func(u *reportpb.Usage) { u.NewSpace.AddFailed.Other++ }))
			return
		}
		sp, ok := a.State.SpaceByName(name)
		if !ok {
			done("", errors.New("the space was not added"))
			return
		}
		a.countSpaceAdded(sp, false)
		a.writeNewSpaceAgent(sp.Path, func() { done(sp.ID, nil) })
	}
	if f, ok := it.NewSpaceFactsOf(dir); ok {
		if !f.Create {
			add(f)
			return
		}
		a.background(func() {
			err := a.Files.MkdirAll(dir, 0o755)
			a.post(func() {
				if err != nil {
					done("", fmt.Errorf("couldn't create %s: %w", path, err))
					return
				}
				add(f)
			})
		})
		return
	}
	seen := a.newSpaceSeen()
	a.background(func() {
		f, err := a.readNewSpaceFacts(context.Background(), path, dir, seen)
		if err == nil && f.Create {
			err = folderMissing(path)
		}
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
		return "", analytics.WrapFailure(err, func(u *reportpb.Usage) { u.NewSpace.AddFailed.Other++ })
	}
	sp, ok := a.State.SpaceByName(name)
	if !ok {
		return "", errors.New("the space was not added")
	}
	a.countSpaceAdded(sp, true)
	return sp.ID, nil
}

func folderMissing(typed string) error {
	return analytics.NewFailure(core.FolderMissing(typed), func(u *reportpb.Usage) { u.NewSpace.AddFailed.FolderMissing++ })
}

func folderIsFile(typed string) error {
	return analytics.NewFailure(core.FolderIsFile(typed), func(u *reportpb.Usage) { u.NewSpace.AddFailed.IsAFile++ })
}

func (a *App) countSpaceAdded(sp core.Space, cloned bool) {
	var where func(*reportpb.Usage)
	switch sp.Sandbox.Type {
	case core.SandboxNone:
		where = func(u *reportpb.Usage) { u.NewSpace.Added.Sandbox.None++ }
	case core.SandboxMac:
		where = func(u *reportpb.Usage) { u.NewSpace.Added.Sandbox.MacSandbox++ }
	case core.SandboxDocker:
		where = func(u *reportpb.Usage) { u.NewSpace.Added.Sandbox.Docker++ }
	case core.SandboxVM:
		where = func(u *reportpb.Usage) { u.NewSpace.Added.Sandbox.Vm++ }
	default:
		a.Analytics.Bug()
		where = func(*reportpb.Usage) {}
	}
	a.count(func(u *reportpb.Usage) {
		if cloned {
			u.NewSpace.Added.Source.Link++
		} else {
			u.NewSpace.Added.Source.Folder++
		}
		where(u)
	})
}

func (a *App) spaceNamed(name string) bool {
	_, ok := a.State.SpaceByName(name)
	return ok
}

func (a *App) writeNewSpaceAgent(path string, then func()) {
	if !a.State.NewSpaceAgentNow().Known() {
		then()
		return
	}
	dir := expandPath(a.Files, path)
	a.background(func() {
		cfg, err := filedConfig(a.Files, dir)
		a.post(func() {
			if c := a.newSpaceCommand(cfg); err == nil && c != "" {
				_ = a.saveSpaceConfig(core.SpaceConfigSaveRequested{Path: path, Command: c, CommandOnly: true})
			}
			then()
		})
	})
}
