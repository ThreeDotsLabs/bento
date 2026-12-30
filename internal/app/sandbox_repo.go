package app

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/git"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/tools"
	"github.com/ThreeDotsLabs/bento/internal/spaceconfig"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
	"github.com/ThreeDotsLabs/bento/internal/spacesettings"
	"github.com/ThreeDotsLabs/bento/internal/worktree"
)

func (a *App) RepoSandbox(root string) (sandbox.RepoFile, error) {
	root = expandPath(a.Files, root)
	out := sandbox.RepoFile{Path: filepath.Join(root, spacefile.Project.Rel())}
	f, err := spacefile.Read(a.Files, root)
	if err != nil {
		return out, err
	}
	out.Found, out.Shared, out.Local, out.HasSandbox = f.Found, f.Shared, f.Local, f.HasSandbox
	out.Sandbox, out.Project, out.Hash = f.Sandbox, f.Project.Sandbox, f.Hash
	if f.Shared {
		out.By, out.When = a.lastCommitKept(root, spacefile.Project.Rel())
	}
	return out, nil
}

func (a *App) SpaceWorktree(root string) (w spacefile.Worktree, mine bool, err error) {
	f, err := spacefile.Read(a.Files, expandPath(a.Files, root))
	return f.Worktree, f.IsMine("worktree", "path"), err
}

func (a *App) loadSpaceFile(now time.Time, spaceID core.ID) error {
	return a.loadSpaceFileFrom(now, spaceID, nil)
}

func (a *App) loadSpaceFileFrom(now time.Time, spaceID core.ID, ahead *spaceAhead) error {
	sp, ok := a.State.Space(spaceID)
	if !ok || sp.Path == "" {
		return nil
	}
	readTeam := func() teamFiles { return readTeamFiles(a.Files, expandPath(a.Files, sp.Path)) }
	var team teamFiles
	if ahead != nil {
		team = ahead.team
	} else {
		team = readTeam()
	}
	if team.gone && a.spaceFolderOnThisMac(sp) {
		return spaceFolderGone{path: sp.Path}
	}
	team.gone = false
	a.localFor(sp)
	if ahead != nil && ahead.local != nil {
		a.settleLocal(now, sp.ID, expandPath(a.Files, sp.Path), *ahead.local, false)
	} else {
		a.askLocal(sp)
	}
	if !sp.SandboxFiled {
		a.fileSpace(now, sp)
		ahead = nil
		team = readTeam()
		team.gone = false
		if sp, ok = a.State.Space(spaceID); !ok || !sp.SandboxFiled {
			return nil
		}
	}
	repo := ""
	if ahead != nil {
		repo = ahead.repo
	} else {
		repo = canonRepo(a.Files, sp.Path)
	}
	if repo != sp.RepoPath {
		a.apply(now, core.SetSpaceRepo{SpaceID: sp.ID, Repo: repo})
		sp, _ = a.State.Space(spaceID)
	}
	a.settleTrust(now, sp, team.text)
	told := a.settleTeam(now, sp, team)
	f, err := ahead.spaceFile(a.Files, expandPath(a.Files, sp.Path))
	a.noteFileError(now, sp, err)
	if err != nil {
		return err
	}
	if f.Shared {
		a.lastCommitKept(expandPath(a.Files, sp.Path), spacefile.Project.Rel())
	}
	if f.Local {
		a.excludeLocal(sp)
	}
	a.trustScripts(now, sp, f)
	own := spacesettings.OwnValues(f.MineText)
	if f.SandboxTypo() != nil {
		own = keptSandboxOwn(own, sp.Own)
	}
	a.apply(now, core.SetSpaceOwn{SpaceID: sp.ID, Values: own})
	if a.fileCommands == nil {
		a.fileCommands = map[core.ID]string{}
	}
	a.fileCommands[sp.ID] = ""
	if !f.IsMine("agent", "command") {
		a.fileCommands[sp.ID] = f.Project.Agent.Command
	}
	a.loadSpaceAccounts(now, sp, f)
	a.apply(now, core.SetSpaceMCP{SpaceID: sp.ID, MCP: f.MCP, Mine: mcpMine(f)})
	a.apply(now, core.SetSpaceRun{SpaceID: sp.ID, Command: f.Run, Mine: f.RunMine(), FromFile: true})
	a.loadSpaceLook(now, sp, f)
	seen, known := a.spaceFiles[sp.ID]
	a.spaceFiles[sp.ID] = f.Hash
	if typo := f.SandboxTypo(); typo != nil {
		return typo
	}
	next := sandbox.WithNetwork(f.Sandbox, a.State.Sandboxing.UsualNetwork)
	allowEnds := a.judgeAllow(now, sp, &next, f)
	if sandbox.Key(next) == sandbox.Key(sp.Sandbox) {
		return nil
	}
	changes := sandbox.Changes(sp.Sandbox, next)
	a.apply(now, core.SetSpaceSandbox{SpaceID: sp.ID, Sandbox: next, FromFile: true})
	if allowEnds {
		a.apply(now, core.RemoveSpaceSetting{SpaceID: sp.ID, Key: editsKey})
	}
	if known && seen != f.Hash {
		a.noteTeamMoved(sp, tools.TeamMoved(sp.Sandbox.Frozen, next.Frozen, next.Toolchains))
	}
	if known && seen != f.Hash && len(changes) > 0 && !told {
		a.lastCommitThen(expandPath(a.Files, sp.Path), spacefile.Project.Rel(), func(by, when string) {
			title := sp.Name + ": space.yml changed"
			if by != "" {
				title += " · " + by + ", " + when
			}
			a.apply(a.now(), core.AddNotice{Notice: core.Notice{Title: title, Body: strings.Join(changes, "\n"), SpacePath: sp.Path, Info: true}})
		})
	}
	return nil
}

func (a *App) judgeAllow(now time.Time, sp core.Space, next *core.Sandbox, f spacefile.File) (ends bool) {
	loc, asked := spacefile.LocalOf(expandPath(a.Files, sp.Path))
	unread := f.MineText == nil && asked && loc.Verdict != spacefile.LocalMine
	edits, given := sp.AllowRead(*next, unread)
	ends = given != nil && given.Ended && (sp.AllowGiven == nil || !sp.AllowGiven.Ended)
	next.Edits = edits
	a.apply(now, core.SetAllowGiven{SpaceID: sp.ID, Given: given})
	return ends
}

func keptSandboxOwn(own, last map[string]string) map[string]string {
	out := map[string]string{}
	for k, v := range own {
		if !spacesettings.SandboxKey(k) {
			out[k] = v
		}
	}
	for k, v := range last {
		if spacesettings.SandboxKey(k) {
			out[k] = v
		}
	}
	return out
}

type spaceAhead struct {
	repo     string
	local    *localAnswer
	team     teamFiles
	texts    spacefile.Texts
	textsErr error
	held     map[string]string
	file     spacefile.File
	err      error
	config   *readConfig
}

func readSpaceAhead(fsys files.FS, sp core.Space, ask func(root string) localAnswer, store func(root string) string) *spaceAhead {
	root := expandPath(fsys, sp.Path)
	r := &spaceAhead{repo: canonRepo(fsys, sp.Path), team: readTeamFiles(fsys, root)}
	if ask != nil {
		ans := ask(root)
		r.local = &ans
		spacefile.SetLocal(root, spacefile.Local{Verdict: ans.verdict, Store: store(root)})
	}
	r.texts, r.textsErr = spacefile.ReadTexts(fsys, root)
	if r.textsErr == nil {
		r.held = spacefile.Held(root)
		r.file, r.err = spacefile.FromTexts(root, r.texts)
	}
	return r
}

func readSpacesAhead(fsys files.FS, spaces []core.Space, ask func(root string) localAnswer, store func(root string) string) map[core.ID]*spaceAhead {
	read := make([]*spaceAhead, len(spaces))
	sideBySide("reading the spaces' files", len(spaces), func(i int) {
		if spaces[i].Path != "" {
			read[i] = readSpaceAhead(fsys, spaces[i], ask, store)
		}
	})
	by := make(map[core.ID]*spaceAhead, len(spaces))
	for i, sp := range spaces {
		by[sp.ID] = read[i]
	}
	return by
}

func (r *spaceAhead) spaceFile(fsys files.FS, root string) (spacefile.File, error) {
	switch {
	case r == nil:
		return spacefile.Read(fsys, root)
	case r.textsErr != nil:
		return spacefile.File{}, r.textsErr
	case maps.Equal(spacefile.Held(root), r.held):
		return r.file, r.err
	}
	return spacefile.FromTexts(root, r.texts)
}

func (r *spaceAhead) configNow(root string) *readConfig {
	if r == nil || r.textsErr != nil || !maps.Equal(spacefile.Held(root), r.held) {
		return nil
	}
	return r.config
}

func (a *App) excludeLocal(sp core.Space) {
	if sp.NoGit || a.localChecked[sp.ID] {
		return
	}
	a.localChecked[sp.ID] = true
	root := expandPath(a.Files, sp.Path)
	a.background(func() {
		added, err := spacesettings.ExcludeLocal(a.Files, context.Background(), a.gitAt(root), root)
		if err != nil || !added {
			return
		}
		a.post(func() {
			a.apply(a.clock(), core.AddNotice{Notice: core.Notice{Title: sp.Name + ": " + spacefile.LocalName + " kept out of git",
				Body: "The repository didn't ignore " + spacefile.Mine.Rel() + ": it's in .git/info/exclude now, on this Mac only.", SpacePath: sp.Path, Info: true}})
		})
	})
}

func (a *App) spaceFolderOnThisMac(sp core.Space) bool {
	for i := range sp.Worktrees {
		if wt := &sp.Worktrees[i]; wt.Path == sp.Path {
			return a.State.WorktreePlace(*wt).FoldersOnThisMac()
		}
	}
	return len(sp.Worktrees) == 0 || a.State.WorktreePlace(sp.Worktrees[0]).FoldersOnThisMac()
}

func (a *App) fileGate(now time.Time, pane core.ID, sp core.Space) bool {
	err := a.loadSpaceFileFrom(now, sp.ID, a.readAheadFor(pane, sp))
	if err == nil {
		delete(a.staleSaid, sp.ID)
		if a.stopsForFile(now, pane, sp.ID) {
			return false
		}
		return a.startAllowedGate(now, pane, sp.ID)
	}
	var gone spaceFolderGone
	if errors.As(err, &gone) {
		if sp.Sandbox.On() {
			a.apply(now, core.SetPaneSandbox{PaneID: pane, Sandbox: core.PaneSandbox{Type: sp.Sandbox.Type, Phase: core.PhaseBlocked, Problem: gone.Error()}})
		}
		a.apply(now, core.SetPaneStart{PaneID: pane, Error: gone.Error()})
		a.agentStartFailed(pane, err)
		return false
	}
	p := spacefile.ProblemOf(err)
	if sp, ok := a.State.Space(sp.ID); ok && a.startsStale(sp, p) {
		a.sayStale(now, sp, p)
		if a.stopsForFile(now, pane, sp.ID) {
			return false
		}
		return a.startAllowedGate(now, pane, sp.ID)
	}
	a.apply(now, core.SetPaneSandbox{PaneID: pane, Sandbox: core.PaneSandbox{Type: sp.Sandbox.Type, Phase: core.PhaseBlocked, Problem: p.String()}})
	if p.Path != "" {
		a.apply(now, core.SetPaneStart{PaneID: pane, Error: p.String(), File: p.Path})
	}
	a.agentStartFailed(pane, err)
	return false
}

func (a *App) startAllowedGate(now time.Time, pane, spaceID core.ID) bool {
	sp, ok := a.State.Space(spaceID)
	if !ok {
		return true
	}
	if err := a.startAllowed(sp); err != nil {
		a.refuseStart(now, pane, sp, err)
		return false
	}
	return true
}

func (a *App) startsStale(sp core.Space, p spacefile.Problem) bool {
	_, good := a.goodConfig(expandPath(a.Files, sp.Path))
	return good && (!p.Typo || sp.Sandbox.On())
}

func (a *App) sayStale(now time.Time, sp core.Space, p spacefile.Problem) {
	if a.staleSaid == nil {
		a.staleSaid = map[core.ID]string{}
	}
	if a.staleSaid[sp.ID] == p.String() {
		return
	}
	a.staleSaid[sp.ID] = p.String()
	then := "Until it's fixed, new agents of " + sp.Name + " use its last working version."
	if g, ok := a.lastGood(expandPath(a.Files, sp.Path)); ok && !g.kept.IsZero() {
		then = "Until it's fixed, new agents of " + sp.Name + " use its last working version, kept from before Bento restarted (" + g.kept.Local().Format("2 Jan 15:04") + ")."
	}
	if p.Typo {
		then = "Bento doesn't guess what it means: new agents of " + sp.Name + " start with the sandbox as it last read (" + sp.Sandbox.Type.Name() + "), never looser, until it's fixed."
	}
	a.apply(now, core.AddNotice{Notice: core.Notice{Title: sp.Name + ": " + p.Head(), Body: p.Detail() + "\n" + then, SpacePath: sp.Path}})
}

func unreadNotice(sp core.Space, err error) core.AddNotice {
	p := spacefile.ProblemOf(err)
	return core.AddNotice{Notice: core.Notice{Title: sp.Name + ": " + p.Head(), Body: p.Detail(), SpacePath: sp.Path}}
}

func (a *App) saveSpaceSandbox(now time.Time, ev core.SpaceSandboxChanged) {
	sp, ok := a.State.Space(ev.SpaceID)
	if !ok || sp.Path == "" || ev.FromFile {
		return
	}
	root := expandPath(a.Files, sp.Path)
	layer := spacefile.Mine
	if ev.Project {
		layer = spacefile.Project
	}
	keys := spacefile.ChangedKeys(ev.Was, sp.Sandbox)
	err := spacefile.SetSandbox(a.Files, root, layer, sp.Sandbox, keys)
	if ev.AllowInFile && len(keys) == 1 && "sandbox."+keys[0] == editsKey {
		err = nil
	}
	if err != nil {
		n := core.Notice{Title: "Couldn't write " + layer.Rel(), Body: spaceWriteWords(a.State.PlaceNameOfPath(root), root, err) + ".\nThe space keeps the change until bento quits.", SpacePath: sp.Path}
		if len(keys) == 1 && "sandbox."+keys[0] == editsKey && !ev.Project && allowEnded(sp) {
			n = a.stillSaysAllow(sp, root, err)
		}
		a.apply(now, core.AddNotice{Notice: n})
		return
	}
	if !sp.SandboxFiled {
		a.apply(now, core.ForgetSandboxSource{SpaceID: sp.ID})
	}
	if f, err := spacefile.Read(a.Files, root); err == nil {
		a.spaceFiles[sp.ID] = f.Hash
	}
	if err := a.loadSpaceFile(now, sp.ID); err != nil {
		a.apply(now, unreadNotice(sp, err))
	}
}

func (a *App) fileSpaces(now time.Time) {
	a.settleRepoKeys(now)
	for i := range a.State.Spaces {
		a.localFor(a.State.Spaces[i])
	}
	for _, sp := range a.State.Spaces {
		if !sp.SandboxFiled && sp.Path != "" {
			a.fileSpace(now, sp)
		}
	}
	ahead := readSpacesAhead(a.Files, a.State.Spaces, a.askGitLocal, a.localStore)
	var read []string
	for _, sp := range a.State.Spaces {
		if err := a.loadSpaceFileFrom(now, sp.ID, ahead[sp.ID]); err != nil {
			if errors.As(err, new(spaceFolderGone)) {
				continue
			}
			if p := spacefile.ProblemOf(err); a.startsStale(sp, p) {
				a.sayStale(now, sp, p)
				continue
			}
			a.apply(now, unreadNotice(sp, err))
			continue
		}
		read = append(read, sp.Path)
	}
	a.keepConfigs(read)
	a.liftRefusals()
	a.upgradeNotice(now)
}

func (a *App) keepConfigs(roots []string) {
	seen := map[string]bool{}
	var wg sync.WaitGroup
	for _, root := range roots {
		dir := expandPath(a.Files, root)
		if seen[dir] {
			continue
		}
		seen[dir] = true
		wg.Add(1)
		crash.Go("reading a space's config", func() {
			defer wg.Done()
			_, _ = a.SpaceConfig(root)
		})
	}
	wg.Wait()
}

func (a *App) fileSpace(now time.Time, sp core.Space) {
	a.localFor(sp)
	root := expandPath(a.Files, sp.Path)
	if st, err := a.Files.Stat(root); err != nil || !st.IsDir() {
		return
	}
	f, err := spacefile.Read(a.Files, root)
	if err != nil {
		return
	}
	if !f.HasSandbox {
		project, mine, err := oldSettings(a.Files, root, sp)
		if err != nil {
			return
		}
		const header = "This space's settings: where its agents run, what they may touch, and\nwhere its worktrees go. Written by bento from the settings it had; edit it\nhere or in Space Settings."
		carried := spacefile.Carried(a.Files)
		if !f.Shared {
			err = spacefile.WriteNew(carried, root, spacefile.Project, header, project)
		} else {
			err = spacefile.SetSandbox(carried, root, spacefile.Project, project.Sandbox, spacefile.ChangedKeys(core.Sandbox{}, project.Sandbox))
		}
		if err != nil {
			return
		}
		if err := spacefile.SetSandbox(a.Files, root, spacefile.Mine, mine.Sandbox, spacefile.ChangedKeys(project.Sandbox, mine.Sandbox)); err != nil {
			return
		}
		if !f.Found && mine.Agent != (spacefile.Agent{}) {
			if err := spacefile.SetAgent(a.Files, root, spacefile.Mine, mine.Agent); err != nil {
				return
			}
		}
	}
	a.apply(now, core.ForgetSandboxSource{SpaceID: sp.ID})
}

func oldSettings(fsys files.FS, root string, sp core.Space) (project, mine spacefile.Config, err error) {
	mine.Sandbox = sp.Sandbox
	if sp.SandboxFrom == core.SandboxFromRepository {
		b, rerr := spacefile.ReadIn(fsys, root, filepath.Join(root, spacefile.Dir, spacefile.OldSandboxName))
		switch {
		case rerr == nil:
			if project.Sandbox, err = spacefile.ReadOldSandbox(b); err != nil {
				return project, mine, err
			}
		case sp.SandboxRepo != nil:
			project.Sandbox = *sp.SandboxRepo
		}
	}
	cfg, err := spaceconfig.Load(fsys, root)
	if err != nil {
		return project, mine, fmt.Errorf("the old settings don't read: %w", err)
	}
	if cfg.Project.Dir != spaceconfig.DefaultDir {
		project.Agent.Dir = cfg.Project.Dir
	}
	if cfg.DirFrom == spaceconfig.LayerLocal {
		mine.Agent.Dir = cfg.Agent.Dir
	}
	return project, mine, nil
}

const LastCommitFresh = 10 * time.Second

type lastCommits struct {
	mu   sync.Mutex
	seen map[string]lastCommitSeen
}

type lastCommitSeen struct {
	by         string
	when, at   time.Time
	refreshing bool
}

func (m *lastCommits) keep(key string, s lastCommitSeen) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.seen == nil {
		m.seen = map[string]lastCommitSeen{}
	}
	m.seen[key] = s
}

func (a *App) lastCommitKept(root, rel string) (by, when string) {
	if !worktree.GitAt(a.Files, root) {
		return "", ""
	}
	key, now, m := root+"\x00"+rel, a.now(), &a.lastCommits
	m.mu.Lock()
	seen, ok := m.seen[key]
	read := !seen.refreshing && (!ok || now.Sub(seen.at) >= LastCommitFresh)
	if read {
		if m.seen == nil {
			m.seen = map[string]lastCommitSeen{}
		}
		m.seen[key] = lastCommitSeen{by: seen.by, when: seen.when, at: seen.at, refreshing: true}
	}
	m.mu.Unlock()
	if read {
		a.background(func() { m.keep(key, a.readLastCommit(context.Background(), root, rel, a.now())) })
	}
	if seen.by == "" {
		return "", ""
	}
	return seen.by, gitAgo(now.Sub(seen.when))
}

func (a *App) lastCommitThen(root, rel string, then func(by, when string)) {
	key, m, fsys := root+"\x00"+rel, &a.lastCommits, a.Files
	a.background(func() {
		if !worktree.GitAt(fsys, root) {
			a.post(func() { then("", "") })
			return
		}
		seen := a.readLastCommit(context.Background(), root, rel, a.now())
		m.keep(key, seen)
		a.post(func() {
			if seen.by == "" {
				then("", "")
				return
			}
			then(seen.by, gitAgo(a.now().Sub(seen.when)))
		})
	})
}

func (a *App) readLastCommit(ctx context.Context, root, rel string, now time.Time) lastCommitSeen {
	log, err := a.gitAt(root).Log(ctx, git.LogQuery{Paths: []string{rel}, Limit: 1})
	if err != nil || len(log) == 0 {
		return lastCommitSeen{at: now}
	}
	return lastCommitSeen{by: log[0].Author.Name, when: log[0].Author.When, at: now}
}

func gitAgo(d time.Duration) string {
	n := func(v int64, one, many string) string {
		if v == 1 {
			return "1 " + one
		}
		return fmt.Sprintf("%d %s", v, many)
	}
	s := int64(d / time.Second)
	switch {
	case s < 90:
		return n(s, "second", "seconds") + " ago"
	case s < 90*60:
		return n((s+30)/60, "minute", "minutes") + " ago"
	case s < 36*3600:
		return n((s+1800)/3600, "hour", "hours") + " ago"
	}
	days := (s + 43200) / 86400
	switch {
	case days < 14:
		return n(days, "day", "days") + " ago"
	case days < 70:
		return n((days+3)/7, "week", "weeks") + " ago"
	case days < 365:
		return n((days+15)/30, "month", "months") + " ago"
	}
	years, months := days/365, (days%365+15)/30
	if months == 0 {
		return n(years, "year", "years") + " ago"
	}
	return n(years, "year", "years") + ", " + n(months, "month", "months") + " ago"
}

func (a *App) spaceCreated(now time.Time, ev core.SpaceCreated) {
	sp, ok := a.State.Space(ev.ID)
	if !ok || sp.Path == "" {
		return
	}
	a.localFor(sp)
	root := expandPath(a.Files, sp.Path)
	f, err := spacefile.Read(a.Files, root)
	var keys []string
	switch {
	case err != nil:
	case !f.HasSandbox && sp.Sandbox.On():
		keys = spacefile.ChangedKeys(core.Sandbox{}, sp.Sandbox)
	case f.HasSandbox:
		keys = spacefile.ChangedKeys(f.Sandbox, sp.Sandbox)
	}
	if len(keys) > 0 {
		layer := spacefile.Mine
		if ev.SandboxForProject {
			layer = spacefile.Project
		}
		if err := spacefile.SetSandbox(a.Files, root, layer, sp.Sandbox, keys); err != nil {
			a.apply(now, core.AddNotice{Notice: core.Notice{Title: "Couldn't write " + layer.Rel(), Body: spaceWriteWords(a.State.PlaceNameOfPath(root), root, err) + ".", SpacePath: sp.Path}})
			return
		}
	}
	a.apply(now, core.ForgetSandboxSource{SpaceID: sp.ID})
	if err := a.loadSpaceFile(now, sp.ID); err != nil {
		a.apply(now, unreadNotice(sp, err))
	}
}

func (a *App) worktreeSettings(sp core.Space) (worktree.Settings, error) {
	f, err := spacefile.Read(a.Files, expandPath(a.Files, sp.Path))
	if err != nil {
		return worktree.Settings{}, err
	}
	home, _ := a.Files.UserHomeDir()
	return worktree.Settings{Path: a.worktreePathInUse(sp, f.Worktree.Path), Home: home, OnCreate: f.Worktree.OnCreate, OnRemove: f.Worktree.OnRemove,
		Env: a.scriptEnv}, nil
}

func (a *App) worktreePathInUse(sp core.Space, path string) string {
	if path == "" {
		return ""
	}
	st := a.State.Sandboxing
	if spacesettings.Allowed(sp, st, "worktree.path", path) == nil {
		return path
	}
	if v, ok := sp.Team.Applied["worktree.path"]; ok && v != "" && spacesettings.Allowed(sp, st, "worktree.path", v) == nil {
		return v
	}
	return ""
}

func worktreeScript(fsys files.FS, sp core.Space, kind core.ScriptKind) core.Script {
	return scriptOfKind(scriptsOf(fsys, sp), kind)
}

func scriptOfKind(scripts []core.Script, kind core.ScriptKind) core.Script {
	for _, sc := range scripts {
		if sc.Kind == kind {
			return sc
		}
	}
	return core.Script{Kind: kind}
}

func (a *App) scriptEnv() []string {
	if env := a.userShellEnv(); env != nil {
		return env
	}
	return a.Files.Environ()
}

func (a *App) noteFileError(now time.Time, sp core.Space, err error) {
	var fe *core.SpaceFileError
	if err != nil {
		p := spacefile.ProblemOf(err)
		_, good := a.lastGood(expandPath(a.Files, sp.Path))
		fe = &core.SpaceFileError{Head: p.Head(), Path: p.Path, Line: p.Line, Good: good}
	}
	a.apply(now, core.SetSpaceFileError{SpaceID: sp.ID, Error: fe})
}
