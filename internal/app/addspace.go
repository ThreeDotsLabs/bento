package app

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/analytics"
	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/concierge"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/oswords"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/detect"
	"github.com/ThreeDotsLabs/bento/internal/spaceconfig"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
	"github.com/ThreeDotsLabs/bento/internal/spacesettings"
	"github.com/ThreeDotsLabs/bento/internal/worktree"
)

type newSpaceSeen struct {
	settings core.SandboxSettings
	det      detect.Detection
	detected bool
}

func (a *App) newSpaceSeen() newSpaceSeen {
	return newSpaceSeen{settings: settingsSnapshot(a.State.Sandboxing), det: a.sbx.detection, detected: a.sbx.detected}
}

func (a *App) readNewSpaceFacts(ctx context.Context, typed, dir string, seen newSpaceSeen) (core.NewSpaceFacts, error) {
	type read struct {
		facts core.NewSpaceFacts
		err   error
	}
	got, ok := answersIn("reading a folder to add", folderLookFor, func() read {
		f, err := a.newSpaceFacts(ctx, typed, dir, seen)
		return read{f, err}
	})
	if !ok {
		return core.NewSpaceFacts{}, folderSilent(typed)
	}
	return got.facts, got.err
}

func (a *App) newSpaceFacts(ctx context.Context, typed, dir string, seen newSpaceSeen) (core.NewSpaceFacts, error) {
	repo, err := a.Worktrees.Inspect(dir)
	missing := errors.Is(err, worktree.ErrMissing)
	switch {
	case missing:
		repo = worktree.Repo{Root: dir, Inside: repo.Inside}
	case errors.Is(err, worktree.ErrNotFolder):
		return core.NewSpaceFacts{}, folderIsFile(typed)
	case err != nil:
		return core.NewSpaceFacts{}, err
	case worktree.IsHome(a.Files, dir, repo.Real):
		return core.NewSpaceFacts{}, errHomeNoProject
	}
	det := seen.det
	if !seen.detected && seen.settings.DefaultType != core.SandboxNone {
		det = a.sandboxDetect()(ctx)
	}
	f := core.NewSpaceFacts{Folder: dir, Root: repo.Root, Branch: repo.Branch, Git: repo.Git, Create: missing, Inside: repo.Inside, Real: repo.Real}
	f.Sandbox = sandbox.NewSpaceSandbox(seen.settings, func(t core.SandboxType) bool {
		return det.Runs(t, seen.settings.Engine)
	})
	if file, err := a.RepoSandbox(repo.Root); !missing && err == nil && file.HasSandbox {
		f.Sandbox, f.ForProject = file.Sandbox, file.Shared
	}
	f.Sandbox = sandbox.WithNetwork(f.Sandbox, a.State.Sandboxing.UsualNetwork)
	f.Command = spaceconfig.DefaultAgent.Command
	if cfg, err := filedConfig(a.Files, repo.Root); !missing && err == nil {
		f.Command = cmp.Or(cfg.Agent.Command, f.Command)
	}
	if !missing && repo.Git {
		f.Waits = waitsAtAdd(a.Files, repo.Root, seen.settings)
	}
	return f, nil
}

func waitsAtAdd(fsys files.FS, root string, st core.SandboxSettings) int {
	b, err := spacefile.ReadIn(fsys, root, filepath.Join(root, spacefile.Project.Rel()))
	if err != nil {
		return 0
	}
	repo := core.RepoKey(root)
	return len(spacesettings.WaitsAtAdd(b, spacesettings.Judge{Record: st.Record(repo), Script: func(kind core.ScriptKind, text string) bool {
		_, ok := st.Allows(repo, kind, text)
		return ok
	}}))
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
	if _, contained, err := a.containedOffLoop(ctx, caller); err != nil {
		return nil, err
	} else if contained {
		return nil, errOwnSpaceOnly
	}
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
	var name string
	if err := a.onLoop(ctx, func() {
		if refused = a.inBentoAlready(typed, f.At()); refused != nil {
			return
		}
		name = a.freeSpaceName(cmp.Or(strings.TrimSpace(args.Name), filepath.Base(dir)), "")
		p := map[string]string{
			core.UseParamPick: "folder:" + typed, core.UseParamPath: typed,
			core.UseParamName: name, useParamNameFor: typed,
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
	if words, ok := out.(string); ok && f.Waits > 0 {
		out = words + "\nOnce added, its space.yml needs the user's review: " + oswords.Say(f.WaitsWords()) + " They answer in Settings › " + name + " › Overview; you can propose it with apply_team_changes."
	}
	if words, ok := out.(string); ok && f.Inside != "" {
		rel, _ := filepath.Rel(f.Inside, dir)
		out = words + "\n" + typed + " is inside the git repository " + f.Inside + ": as its own space it gets no worktrees, commits or pull requests, and its agents share the folder. To work there with git, propose add_space with path " + f.Inside + " instead, then its Working directory (agent.dir) as " + rel + " with propose_settings, so its agents start in " + rel + "."
	}
	return out, nil
}

func (a *App) freeSpaceName(base, repo string) string { return a.State.FreeSpaceName(base, repo) }

func (a *App) addSpaceAt(it core.ApprovalItem, path, repo string, done func(core.ID, error)) {
	dir := filepath.Clean(expandPath(a.Files, path))
	by, who := a.changeByNow(), cmp.Or(a.actor, analytics.Bento)
	add := func(f core.NewSpaceFacts) {
		defer a.actAs(by)()
		defer a.acting(who)()
		cmd := core.NewSpace{Name: cmp.Or(it.Param(core.UseParamName), filepath.Base(dir)), Path: f.Root, Branch: f.Branch, NoGit: !f.Git, Sandbox: f.Sandbox, SandboxForProject: f.ForProject,
			NoTab: repo != "" || f.Create || a.State.NoAgentFor(it)}
		if sp, _, held := a.State.FolderHeld(f.At(), a.expand); held && repo != "" {
			done(sp.ID, nil)
			return
		}
		placed, err := a.addFolder(a.now(), folderAdd{at: f.At(), cmd: cmd, repo: repo})
		if err != nil || placed.there {
			done(placed.space.ID, err)
			return
		}
		sp := placed.space
		a.writeNewSpaceAgent(sp.Path, func() { done(sp.ID, nil) })
	}
	if sp, _, held := a.State.FolderHeld(core.FolderAt{Path: dir}, a.expand); held {
		add(core.NewSpaceFacts{Root: dir, Git: !sp.NoGit})
		return
	}
	if f, ok := it.NewSpaceFactsOf(dir); ok && f.Create {
		a.background(func() {
			_, err := a.folderForSpace(path, dir, true)
			a.post(func() {
				if err != nil {
					done("", err)
					return
				}
				add(f)
			})
		})
		return
	}
	staged, ok := it.NewSpaceFactsOf(dir)
	seen := a.newSpaceSeen()
	a.background(func() {
		f, err := a.readNewSpaceFacts(context.Background(), path, dir, seen)
		if err == nil && f.Create {
			err = folderNotThere(path)
		}
		a.post(func() {
			if err != nil {
				done("", err)
				return
			}
			if ok {
				staged.Real = f.Real
				f = staged
			}
			add(f)
		})
	})
}

func (a *App) addClonedSpace(now time.Time, path, repo string, f core.NewSpaceFacts) (core.ID, error) {
	dir := filepath.Clean(expandPath(a.Files, path))
	at := core.FolderAt{Path: dir, Real: f.Real, Git: true}
	if sp, _, held := a.State.FolderHeld(at, a.expand); held {
		return sp.ID, nil
	}
	placed, err := a.addFolder(now, folderAdd{at: at, repo: repo, cloned: true,
		cmd: core.NewSpace{Name: filepath.Base(dir), Path: path, Sandbox: f.Sandbox, SandboxForProject: f.ForProject, NoTab: true}})
	return placed.space.ID, err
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
	a.writeProjectAgent(path, a.State.NewSpaceAgentNow(), then)
}

func (a *App) countFirstTaskLink() {
	a.count(func(u *reportpb.Usage) { u.NewSpace.FirstTask.FromLink++ })
}
