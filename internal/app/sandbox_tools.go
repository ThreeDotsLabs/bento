package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/oswords"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/tools"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
)

type toolsRuntime struct {
	mu        sync.Mutex
	locks     *tools.Locks
	problems  map[core.ID]map[string]tools.Problem
	stops     map[core.ID]map[string]core.StartStop
	installed map[string]bool
	where     map[core.ID]string
	given     map[string]bool
	held      map[core.ID][]tools.Held
	moved     map[core.ID][]tools.Moved
	checked   time.Time
}

func (a *App) toolsLockPath() string {
	if a.Sandbox.ToolsLock != "" {
		return a.Sandbox.ToolsLock
	}
	if a.Sandbox.CacheDir != "" {
		return filepath.Join(a.Sandbox.CacheDir, "tools-lock.json")
	}
	home, _ := a.Files.UserHomeDir()
	return filepath.Join(home, ".config", "bento", "tools-lock.json")
}

func (a *App) toolLocks() *tools.Locks {
	t := &a.sbx.tools
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.locks == nil {
		ls, err := tools.LoadLocks(a.Files, a.toolsLockPath())
		if err != nil {
			ls, _ = tools.LoadLocks(a.Files, filepath.Join(a.Files.TempDir(), "bento-no-lock"))
		}
		t.locks = ls
	}
	return t.locks
}

func (a *App) macToolsStore() string {
	return filepath.Join(a.sandboxCache(), "tools", string(tools.MacArm64))
}

func (a *App) runMise(ctx context.Context, bin, dir string, env, args []string) ([]byte, []byte, error) {
	cmd := a.Programs.Command(ctx, bin, args...)
	cmd.Dir, cmd.Env = dir, env
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	return out, stderr.Bytes(), err
}

func (a *App) toolSource(ctx context.Context) (tools.Source, error) {
	if a.Sandbox.Tools != nil {
		return a.Sandbox.Tools, nil
	}
	bin, err := a.macMise(ctx)
	if err != nil {
		return nil, err
	}
	return tools.Mise{Bin: bin, Files: a.Files, Work: filepath.Join(a.sandboxCache(), "tools", "mise-work"), Npm: a.npmRegistry(), Go: a.goProxy(), Run: a.runMise}, nil
}

func (a *App) macMise(ctx context.Context) (string, error) {
	if runtime.GOARCH != "arm64" {
		return "", errors.New("bento's tools need a Mac with Apple silicon: install them with your own image")
	}
	rel := tools.Pinned
	return once(&a.sbx.flight, "mise:"+rel.Version, func() (string, error) {
		return rel.Ensure(a.Files, ctx, nil, filepath.Join(a.sandboxCache(), "tools", "mise"), tools.MacArm64)
	})
}

func (a *App) spaceToolLock(ctx context.Context, spaceID core.ID, sb core.Sandbox, say func(string)) (tools.Lock, error) {
	wanted := sb.Toolchains
	locks := a.toolLocks()
	now := a.clock()
	frozen := sb.Frozen
	if len(sb.ToolUpdates) > 0 {
		frozen = maps.Clone(sb.Frozen)
		mine := locks.Of(string(spaceID))
		for name := range sb.ToolUpdates {
			if e, ok := mine[name]; ok && e.Spec == wanted[name] && tools.Compare(e.Version, frozen[name].Version) >= 0 {
				delete(frozen, name)
			}
		}
	}
	base, teamHeld := tools.Reconcile(locks.Of(string(spaceID)), frozen, wanted, now)
	if !toolsDue(base, wanted, now) {
		a.noteHeld(spaceID, teamHeld, nil)
		if !sameLock(base, locks.Of(string(spaceID))) {
			locks.Set(string(spaceID), base)
			_ = locks.Save()
		}
		if err := needsStop(pick(base, wanted)); err != nil {
			return pick(base, wanted), err
		}
		return pick(base, wanted), nil
	}
	lock, err := once(&a.sbx.flight, "tools-lock:"+string(spaceID)+"\x00"+sandbox.ToolsRead(sb)+fmt.Sprint(sb.ToolUpdates), func() (tools.Lock, error) {
		if say != nil {
			say("Resolving " + tools.Words(wanted))
		}
		src, err := a.toolSource(ctx)
		if err != nil {
			if complete(base, wanted) {
				return base, needsStop(pick(base, wanted))
			}
			return nil, err
		}
		resolved, problems := tools.RefreshWith(ctx, src, base, wanted, sb.ToolUpdates, now)
		a.noteMovedByThemselves(spaceID, resolved, now, say)
		lock := a.ownNewer(ctx, resolved.WithoutRebuilds(frozenNames(sb, wanted)), now)
		locks.Set(string(spaceID), lock)
		if err := locks.Save(); err != nil {
			problems["lock"] = tools.Problem{Text: "bento's lock wasn't written: " + err.Error()}
		}
		a.noteToolProblems(spaceID, problems)
		a.noteHeld(spaceID, teamHeld)
		for _, name := range sortedKeys(wanted) {
			if _, ok := lock[name]; !ok || problems[name].Stops() {
				return lock, tools.StopError{Name: name, Problem: problems[name]}
			}
		}
		return lock, goModStop(pick(lock, wanted))
	})
	return pick(lock, wanted), err
}

func frozenDiffers(sb core.Sandbox, differs []tools.Differ) []tools.Differ {
	frozen := frozenNames(sb, sb.Toolchains)
	return slices.DeleteFunc(differs, func(d tools.Differ) bool { return !frozen[d.Tool] && !d.Built })
}

func frozenNames(sb core.Sandbox, wanted map[string]string) map[string]bool {
	out := map[string]bool{}
	for name, spec := range wanted {
		if ft, ok := sb.Frozen[name]; ok && ft.For == spec {
			out[name] = true
		}
	}
	return out
}

func sameLock(a, b tools.Lock) bool {
	if len(a) != len(b) {
		return false
	}
	for n, e := range a {
		f, ok := b[n]
		if !ok || e.Spec != f.Spec || e.Version != f.Version || !e.Checked.Equal(f.Checked) || !maps.Equal(e.Files, f.Files) {
			return false
		}
	}
	return true
}

func (a *App) writeFrozen(spaceID core.ID, lock tools.Lock, names []string) error {
	sp, ok := a.State.Space(spaceID)
	if !ok {
		return nil
	}
	return a.writeFrozenOf(sp, lock, names)
}

func (a *App) writeFrozenOf(sp core.Space, lock tools.Lock, names []string) error {
	spaceID := sp.ID
	if sp.Path == "" {
		return nil
	}
	root := expandPath(a.Files, sp.Path)
	f, err := spacefile.Read(a.Files, root)
	if err != nil {
		return err
	}
	for _, n := range names {
		e, ok := lock[n]
		if !ok {
			continue
		}
		layer := spacefile.Project
		if f.IsMine("tools", n) {
			layer = spacefile.Mine
		}
		ft := e.Frozen()
		if err := spacefile.SetFrozen(a.Files, root, layer, n, &ft); err != nil {
			return err
		}
	}
	a.post(func() { _ = a.loadSpaceFile(a.clock(), spaceID) })
	return nil
}

func (a *App) WriteFrozenTools(spaceID core.ID) error {
	sp, ok := a.State.Space(spaceID)
	if !ok {
		return fmt.Errorf("no space %s", spaceID)
	}
	lock := pick(a.toolLocks().Of(string(spaceID)), sp.Sandbox.Toolchains)
	var names []string
	for _, n := range sortedKeys(sp.Sandbox.Toolchains) {
		if _, ok := lock[n]; ok && !frozenNames(sp.Sandbox, sp.Sandbox.Toolchains)[n] {
			names = append(names, n)
		}
	}
	return a.writeFrozen(spaceID, lock, names)
}

func (a *App) noteHeld(spaceID core.ID, lists ...[]tools.Held) {
	var all []tools.Held
	for _, l := range lists {
		all = append(all, l...)
	}
	t := &a.sbx.tools
	t.mu.Lock()
	if t.held == nil {
		t.held = map[core.ID][]tools.Held{}
	}
	if len(all) == 0 {
		delete(t.held, spaceID)
	} else {
		t.held[spaceID] = all
	}
	t.mu.Unlock()
}

func toolsDue(lock tools.Lock, wanted map[string]string, now time.Time) bool {
	if len(lock) != len(wanted) {
		return true
	}
	for name, spec := range wanted {
		e, ok := lock[name]
		if !ok || e.Spec != spec || now.Sub(e.Checked) >= tools.CheckEvery {
			return true
		}
	}
	return false
}

func complete(lock tools.Lock, wanted map[string]string) bool {
	for name, spec := range wanted {
		if e, ok := lock[name]; !ok || e.Spec != spec {
			return false
		}
	}
	return true
}

func pick(lock tools.Lock, wanted map[string]string) tools.Lock {
	out := tools.Lock{}
	for name := range wanted {
		if e, ok := lock[name]; ok {
			out[name] = e
		}
	}
	return out
}

func (a *App) noteToolProblems(spaceID core.ID, problems map[string]tools.Problem) {
	t := &a.sbx.tools
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.problems == nil {
		t.problems = map[core.ID]map[string]tools.Problem{}
	}
	if len(problems) == 0 {
		delete(t.problems, spaceID)
		return
	}
	t.problems[spaceID] = problems
}

func (a *App) storeHas(store, toolAt string) bool {
	t := &a.sbx.tools
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.installed[store+"\x00"+toolAt]
}

func (a *App) storeSeen(store string, lock tools.Lock, names []string, p tools.Platform) {
	t := &a.sbx.tools
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.installed == nil {
		t.installed = map[string]bool{}
	}
	for _, n := range names {
		t.installed[store+"\x00"+storeKey(lock, n, p)] = true
	}
}

func storeKey(lock tools.Lock, name string, p tools.Platform) string {
	k := name + "@" + lock[name].Version + "#" + lock[name].Sum(p)
	if t, ok := tools.ToolIn(lock, name); ok && t.Link != "" {
		k += "#" + t.Link
	}
	return k
}

func (a *App) storeForget(store string) {
	t := &a.sbx.tools
	t.mu.Lock()
	defer t.mu.Unlock()
	for k := range t.installed {
		if strings.HasPrefix(k, store+"\x00") {
			delete(t.installed, k)
		}
	}
}

func (a *App) toolsVolume(install string) string {
	name := "bento"
	if install != "" {
		name += "-" + strings.ToLower(install)
	}
	return name + "-tools"
}

func installWords(lock tools.Lock, names []string) string {
	var parts []string
	for _, n := range names {
		title := n
		if t, ok := tools.Find(n); ok {
			title = t.Title
		} else if tools.IsGo(n) {
			title = tools.GoCommand(n)
		}
		parts = append(parts, title+" "+lock[n].Version)
	}
	return strings.Join(parts, ", ")
}

func firstUseWords(lock tools.Lock, missing []string) string {
	return "First use: " + useWords(lock, missing) + ", a few seconds to a minute each"
}

func couldntWords(lock tools.Lock, names []string) string {
	w := useWords(lock, names)
	w = strings.Replace(w, "installing ", "install ", 1)
	w = strings.Replace(w, " and building ", " or build ", 1)
	w = strings.Replace(w, "building ", "build ", 1)
	return w
}

func useWords(lock tools.Lock, names []string) string {
	var installed, built []string
	for _, n := range names {
		if tools.IsGo(n) && lock[n].Own == nil {
			built = append(built, n)
		} else {
			installed = append(installed, n)
		}
	}
	var parts []string
	if len(installed) > 0 {
		parts = append(parts, "installing "+installWords(lock, installed))
	}
	if len(built) > 0 {
		parts = append(parts, "building "+installWords(lock, built)+" with Go "+lock["go"].Version)
	}
	return strings.Join(parts, " and ")
}

func (a *App) engineTools(ctx context.Context, s *sandboxStart, eng sandbox.Engine, img, arch string, update func(func(*core.PaneSandbox))) (volume string, paths, env []string, err error) {
	say := func(what string) { update(func(p *core.PaneSandbox) { toolsStepSays(p, what) }) }
	lock, err := a.spaceToolLock(ctx, s.sp.ID, s.sb, say)
	if err != nil {
		return "", nil, nil, err
	}
	if err := noteToolsAt(s, tools.StoreDir, lock); err != nil {
		return "", nil, nil, err
	}
	names := lock.Names()
	volume = a.toolsVolume(s.settings.InstallID)
	created, err := eng.EnsureVolume(ctx, volume, map[string]string{sandbox.LabelManaged: "true", sandbox.LabelOwner: s.settings.InstallID})
	if err != nil {
		return "", nil, nil, failedThen("bento couldn't make the tools' volume.", sandboxSaidErr("docker", err))
	}
	store := eng.Endpoint() + "\x00" + volume
	if created {
		a.storeForget(store)
	}
	plat := tools.LinuxPlatform(arch)
	var unsure []string
	for _, n := range names {
		if !a.storeHas(store, storeKey(lock, n, plat)) {
			unsure = append(unsure, n)
		}
	}
	labels := map[string]string{sandbox.LabelManaged: "true", sandbox.LabelOwner: s.settings.InstallID}
	if len(unsure) > 0 {
		code, out, err := eng.RunOnce(ctx, sandbox.OneShot{
			Image: img, User: "0:0", Entrypoint: []string{"/bin/sh", "-c"}, Cmd: []string{tools.ContainerMissing(lock, unsure, plat)},
			Mounts: []sandbox.Mount{{Kind: sandbox.Volume, Source: volume, Target: tools.StoreDir, ReadOnly: true}},
			Labels: labels, Network: "none",
		})
		switch {
		case err != nil:
			return "", nil, nil, failedThen("bento couldn't read the tools' store.", sandboxSaidErr("docker", err))
		case code != 0:
			return "", nil, nil, outputErr{text: sandboxSaid("bento couldn't read the tools' store.", "sh", out, exitStatus(code)), out: out}
		}
		missing, differs := tools.ParseProbe(out, lock, plat)
		missing = slices.DeleteFunc(missing, func(n string) bool { return !slices.Contains(unsure, n) })
		if differs = frozenDiffers(s.sb, differs); len(differs) > 0 {
			return "", nil, nil, differs[0]
		}
		if len(missing) > 0 {
			began := a.now()
			done := s.step("Tools: first use")
			defer func() { done(err) }()
			say(firstUseWords(lock, missing))
			if terr := tools.CheckWritable(lock, missing); terr != nil {
				return "", nil, nil, saidErr{terr}
			}
			for _, group := range tools.InstallGroups(lock, missing, nil) {
				script, env := tools.Pinned.ContainerInstall(lock, group.Names, plat)
				signIn, serr := a.signInEnv(ctx, s, lock, group.Names)
				if serr != nil {
					return "", nil, nil, serr
				}
				env = append(append(env, group.Env...), signIn...)
				code, out, err := eng.RunOnce(ctx, sandbox.OneShot{
					Image: img, User: "0:0", Entrypoint: []string{"/bin/sh", "-c"}, Cmd: []string{script}, Env: env,
					Mounts: []sandbox.Mount{{Kind: sandbox.Volume, Source: volume, Target: tools.StoreDir}},
					Labels: labels,
				})
				installing := "bento couldn't " + couldntWords(lock, missing) + "."
				switch {
				case err != nil:
					return "", nil, nil, failedThen(installing, sandboxSaidErr("docker", err))
				case code != 0:
					return "", nil, nil, failedThen(installing, tools.MiseFailed{Output: out, Err: exitStatus(code)})
				}
			}
			_ = began
		}
		a.storeSeen(store, lock, unsure, plat)
	}
	a.toolsWhere(s.sp.ID, "Docker")
	a.toolsGiven(lock)
	paths, env = tools.Paths(tools.StoreDir, lock)
	return volume, paths, env, nil
}

func (a *App) spaceExtras(ctx context.Context, s *sandboxStart, eng sandbox.Engine, imgRef, arch string) (img, toolsVolume string, paths, env []string, err error) {
	quiet := func(func(*core.PaneSandbox)) {}
	img = imgRef
	if tag, layer := packagesLayer(s.sb, imgRef); layer != nil {
		if err := a.ensureImage(ctx, eng, tag, layer, "", quiet); err != nil {
			return "", "", nil, nil, packagesFailed(err)
		}
		img = tag
	}
	s.image = img
	if len(s.sb.Toolchains) > 0 {
		if toolsVolume, paths, env, err = a.engineTools(ctx, s, eng, img, arch, quiet); err != nil {
			return "", "", nil, nil, err
		}
	}
	return img, toolsVolume, paths, env, nil
}

func packagesFailed(err error) error {
	var built imageFailed
	var over sentenceErr
	if errors.As(err, &built) || errors.As(err, &over) {
		return err
	}
	return failedThen("The space's packages weren't installed.", sandboxSaidErr("docker", err))
}

func (a *App) macTools(ctx context.Context, s *sandboxStart, say func(string)) (paths, env []string, store string, err error) {
	lock, err := a.spaceToolLock(ctx, s.sp.ID, s.sb, say)
	if err != nil {
		return nil, nil, "", err
	}
	if err := noteToolsAt(s, a.macToolsStore(), lock); err != nil {
		return nil, nil, "", err
	}
	store = a.macToolsStore()
	names := lock.Names()
	missing, differs := tools.StoreCheck(a.Files, store, lock, names, tools.MacArm64)
	if differs = frozenDiffers(s.sb, differs); len(differs) > 0 {
		return nil, nil, "", differs[0]
	}
	var ask []core.GrantItem
	var scripted []string
	for _, n := range slices.Clone(missing) {
		text := tools.InstallScriptAsk(n, lock[n])
		if text == "" {
			continue
		}
		st := s.settings
		switch {
		case st.Granted(core.GrantCommand, s.sp.ID, s.sp.Repo(), text), slices.Contains(st.Once, strings.TrimSpace(text)):
			scripted = append(scripted, n)
		case st.Refusal(s.sp.Repo(), core.ScriptSandbox, text).Never, slices.Contains(st.Skip, strings.TrimSpace(text)):
			missing = slices.DeleteFunc(missing, func(m string) bool { return m == n })
			delete(lock, n)
			if say != nil {
				say("Without " + n + ": its install script wasn't run")
			}
		default:
			ask = append(ask, core.GrantItem{Kind: core.GrantCommand, Value: text, Line: installScriptLine(n, lock[n].Graph.Script)})
		}
	}
	if len(ask) > 0 {
		return nil, nil, "", needsScriptGrant{items: ask}
	}
	if len(missing) > 0 {
		if say != nil {
			say(firstUseWords(lock, missing))
		}
		install := a.Sandbox.MacInstall
		if install == nil {
			install = func(ctx context.Context, store string, lock tools.Lock, names []string) error {
				bin, err := a.macMise(ctx)
				if err != nil {
					return err
				}
				for _, group := range tools.InstallGroups(lock, names, scripted) {
					signIn, err := a.signInEnv(ctx, s, lock, group.Names)
					if err != nil {
						return err
					}
					m := tools.Mise{Bin: bin, Files: a.Files, Work: filepath.Join(a.sandboxCache(), "tools", "mise-work"), Env: append(slices.Clone(group.Env), signIn...), Run: a.runMise}
					if err := m.Install(ctx, store, lock, group.Names, tools.MacArm64); err != nil {
						return err
					}
				}
				return nil
			}
		}
		if _, err := once(&a.sbx.flight, "mac-tools:"+installWords(lock, missing), func() (struct{}, error) {
			return struct{}{}, install(ctx, store, lock, missing)
		}); err != nil {
			return nil, nil, "", failedThen("bento couldn't "+couldntWords(lock, missing)+" on this Mac.", err)
		}
		if err := tools.WriteSums(a.Files, store, lock, missing, tools.MacArm64); err != nil {
			return nil, nil, "", notRecorded(err)
		}
	}
	a.toolsWhere(s.sp.ID, "the Mac sandbox")
	a.toolsGiven(lock)
	paths, env = tools.Paths(store, lock)
	return paths, env, store, nil
}

func toolsStepSays(p *core.PaneSandbox, what string) {
	p.Progress = what
	for i := range p.Steps {
		if p.Steps[i].Name == stepTools {
			p.Steps[i].Detail = what
		}
	}
}

func (a *App) toolsGiven(lock tools.Lock) {
	t := &a.sbx.tools
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.given == nil {
		t.given = map[string]bool{}
	}
	for name, e := range lock {
		if tool, ok := tools.Find(name); ok && e.Version != "" {
			t.given[tool.InstallRel(e.Version)] = true
		}
	}
}

func (a *App) toolsKept() map[string]bool {
	keep := a.toolLocks().Kept()
	t := &a.sbx.tools
	t.mu.Lock()
	defer t.mu.Unlock()
	for k := range t.given {
		keep[k] = true
	}
	return keep
}

func (a *App) toolsWhere(spaceID core.ID, where string) {
	t := &a.sbx.tools
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.where == nil {
		t.where = map[core.ID]string{}
	}
	t.where[spaceID] = where
}

func (a *App) SpaceTools(spaceID core.ID) tools.State {
	st := tools.State{Lock: a.toolLocks().Of(string(spaceID))}
	t := &a.sbx.tools
	t.mu.Lock()
	defer t.mu.Unlock()
	st.Problems = t.problems[spaceID]
	if sp, ok := a.State.Space(spaceID); ok {
		read := sandbox.ToolsRead(sp.Sandbox)
		for name, stop := range t.stops[spaceID] {
			if stop.Read == read {
				if st.Stops == nil {
					st.Stops = map[string]core.StartStop{}
				}
				st.Stops[name] = stop
			}
		}
	}
	st.Held = t.held[spaceID]
	st.Moved = t.moved[spaceID]
	st.Where = t.where[spaceID]
	return st
}

func (a *App) tickTools(now time.Time) {
	t := &a.sbx.tools
	if !t.checked.IsZero() && now.Sub(t.checked) < time.Hour {
		return
	}
	t.checked = now
	a.checkToolsDaily()
}

func (a *App) checkToolsDaily() {
	now := a.clock()
	locks := a.toolLocks()
	for _, sp := range a.State.Spaces {
		if !sp.Sandbox.On() || len(sp.Sandbox.Toolchains) == 0 {
			continue
		}
		base, _ := tools.Reconcile(locks.Of(string(sp.ID)), sp.Sandbox.Frozen, sp.Sandbox.Toolchains, now)
		if !toolsDue(base, sp.Sandbox.Toolchains, now) {
			continue
		}
		id, sb := sp.ID, sp.Sandbox
		a.background(func() {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
			defer cancel()
			_, _ = a.spaceToolLock(ctx, id, sb, nil)
		})
	}
}

func notRecorded(err error) error {
	return fileFailed("bento couldn't record what was installed", err)
}

func (a *App) signInEnv(ctx context.Context, s *sandboxStart, lock tools.Lock, names []string) ([]string, error) {
	var env []string
	for _, n := range names {
		e := lock[n]
		if e.Own == nil || e.Own.SignIn == "" {
			continue
		}
		var token string
		switch e.Own.SignIn {
		case core.SignInGitHub:
			if u := tools.NotGitHub(e); u != "" {
				return nil, saidErr{fmt.Errorf("%s signs in with your GitHub account, and its download %s isn't GitHub's. Bento sends that sign-in only to GitHub.", n, u)}
			}
			token = a.currentToken()
			if token == "" {
				return nil, saidErr{fmt.Errorf("%s signs in with your GitHub account, and bento isn't signed in to GitHub. Sign in in Settings › GitHub.", n)}
			}
		default:
			i := slices.IndexFunc(s.sb.Secrets, func(sec core.Secret) bool { return sec.Name == e.Own.SignIn })
			if i < 0 {
				return nil, saidErr{fmt.Errorf("%s signs in with the secret %s, which the space doesn't have.", n, e.Own.SignIn)}
			}
			sec := s.sb.Secrets[i]
			if sec.Delivery != core.DeliverTools {
				return nil, saidErr{fmt.Errorf("%s signs in with %s, which agents get too. A tool's sign-in takes a secret for: tools only.", n, sec.Name)}
			}
			v, st := a.resolver().Resolve(ctx, s.sp.ID, expandPath(a.Files, s.sp.Path), sec, secretsMay(s.sp, s.settings), false)
			if v.Empty() {
				return nil, saidErr{fmt.Errorf("%s signs in with %s, which has no value. %s", n, sec.Name, fullStop(st.Err))}
			}
			token = v.Reveal()
		}
		env = append(env, tools.SignInEnv(n)+"="+token)
	}
	return env, nil
}

func noteToolsAt(s *sandboxStart, store string, lock tools.Lock) error {
	at := map[string]string{}
	for _, n := range lock.Names() {
		if p, ok := tools.At(store, n, lock); ok {
			at[n] = p
		}
	}
	s.toolsAt = at
	return sandbox.ToolRefsMissing(s.sb.Env, at)
}

func needsStop(lock tools.Lock) error {
	if err := goModStop(lock); err != nil {
		return err
	}
	problems := tools.NeedsOf(lock)
	if len(problems) == 0 {
		return nil
	}
	name := slices.Sorted(maps.Keys(problems))[0]
	return tools.StopError{Name: name, Problem: problems[name]}
}

func goModStop(lock tools.Lock) error {
	for _, name := range slices.Sorted(maps.Keys(lock)) {
		if e := lock[name]; tools.IsGo(name) && e.Own == nil {
			if err := tools.CheckGoMod(name, e); err != nil {
				return tools.StopError{Name: name, Problem: tools.Problem{Text: "space.yml's module for it isn't one bento builds: " + err.Error()}}
			}
		}
	}
	return nil
}

type needsScriptGrant struct{ items []core.GrantItem }

func (needsScriptGrant) Error() string {
	return "a tool's install script waits for your answer before it runs on your Mac"
}

func installScriptLine(tool, script string) string {
	return oswords.Say("Runs on your Mac when ") + tool + " installs: " + strings.ReplaceAll(script, "\n", "; ")
}

func (a *App) noteMovedByThemselves(spaceID core.ID, lock tools.Lock, now time.Time, say func(string)) {
	var changes []core.SettingsChange
	var words []string
	for _, name := range lock.Names() {
		e := lock[name]
		if e.MovedFrom == "" || !e.MovedAt.Equal(now) {
			continue
		}
		title := toolTitleOf(name)
		words = append(words, title+" "+e.MovedFrom+" → "+e.Version+", by itself")
		changes = append(changes, core.SettingsChange{At: now, Kind: core.ChangeOfSetting, SpaceID: spaceID, Key: "tools." + name, Label: "Tool: " + title,
			Side: core.SideMac, Before: e.MovedFrom, After: e.Version, By: core.SetByItself, Why: "its updates: " + e.Spec + " is " + e.Version + " now"})
	}
	if len(changes) == 0 {
		return
	}
	if say != nil {
		say(strings.Join(words, "; "))
	}
	a.post(func() {
		sp, ok := a.State.Space(spaceID)
		if !ok {
			return
		}
		for i := range changes {
			changes[i].SpaceName = sp.Name
		}
		a.apply(a.clock(), core.RecordSettingsChanges{Changes: changes})
	})
}

func (a *App) undoMovedByItself(now time.Time, ch core.SettingsChange) error {
	name := strings.TrimPrefix(ch.Key, "tools.")
	sp, ok := a.State.Space(ch.SpaceID)
	if !ok {
		return errors.New("the space isn't open any more")
	}
	locks := a.toolLocks()
	lock := locks.Of(string(sp.ID))
	e, has := lock[name]
	if !has || e.Prev == nil || e.Version != ch.After {
		return errors.New(toolTitleOf(name) + " has moved on since: choose its version on Image and tools")
	}
	prev := *e.Prev
	prev.Checked = now
	lock[name] = prev
	locks.Set(string(sp.ID), lock)
	if err := locks.Save(); err != nil {
		return err
	}
	if sp.Sandbox.ToolUpdates[name] != "" {
		team := true
		if f, err := spacefile.Read(a.Files, expandPath(a.Files, sp.Path)); err == nil && f.IsMine("tool-updates", name) {
			team = false
		}
		if err := a.Dispatch(now, core.RemoveSpaceSetting{SpaceID: sp.ID, Key: "tool-updates." + name, Team: team}); err != nil {
			return err
		}
	}
	a.apply(now, core.AddNotice{Notice: core.Notice{Info: true, SpaceID: sp.ID, Until: now.Add(core.NetworkUndoFor),
		Title: toolTitleOf(name) + " is back at " + prev.Version + " in " + sp.Name,
		Body:  "Applies from each agent's next start. Future updates will ask first; " + ch.After + " is offered on its row."}})
	return nil
}
