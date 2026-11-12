package app

import (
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
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/tools"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
)

type toolsRuntime struct {
	mu        sync.Mutex
	locks     *tools.Locks
	problems  map[core.ID]map[string]string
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

func (a *App) toolSource(ctx context.Context) (tools.Source, error) {
	if a.Sandbox.Tools != nil {
		return a.Sandbox.Tools, nil
	}
	bin, err := a.macMise(ctx)
	if err != nil {
		return nil, err
	}
	return tools.Mise{Bin: bin, Files: a.Files, Work: filepath.Join(a.sandboxCache(), "tools", "mise-work")}, nil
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
	base, teamHeld := tools.Reconcile(locks.Of(string(spaceID)), sb.Frozen, wanted, now)
	if !toolsDue(base, wanted, now) {
		a.noteHeld(spaceID, teamHeld, nil)
		if !sameLock(base, locks.Of(string(spaceID))) {
			locks.Set(string(spaceID), base)
			_ = locks.Save()
		}
		return pick(base, wanted), nil
	}
	lock, err := once(&a.sbx.flight, "tools-lock:"+string(spaceID), func() (tools.Lock, error) {
		if say != nil {
			say("Resolving " + tools.Words(wanted))
		}
		src, err := a.toolSource(ctx)
		if err != nil {
			if complete(base, wanted) {
				return base, nil
			}
			return nil, err
		}
		resolved, changes, problems := tools.Refresh(ctx, src, base, wanted, now)
		frozen := frozenNames(sb, wanted)
		write, checkHeld, lock := tools.SortCheck(base, resolved, frozen)
		lock = a.ownNewer(ctx, lock, now)
		locks.Set(string(spaceID), lock)
		if err := locks.Save(); err != nil {
			problems["lock"] = "bento's lock wasn't written: " + err.Error()
		}
		if len(write) > 0 {
			if err := a.writeFrozen(spaceID, lock, write); err != nil {
				problems["frozen"] = "space.yml wasn't written: " + err.Error()
			}
		}
		a.noteToolProblems(spaceID, problems)
		a.noteHeld(spaceID, teamHeld, checkHeld)
		moved := slices.DeleteFunc(changes, func(c tools.Change) bool { return frozen[c.Tool] })
		if len(moved) > 0 {
			a.post(func() { a.toolsMoved(spaceID, moved) })
		}
		for _, name := range sortedKeys(wanted) {
			if _, ok := lock[name]; !ok {
				return lock, fmt.Errorf("tools.%s: %s", name, problems[name])
			}
		}
		return lock, nil
	})
	return pick(lock, wanted), err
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
	same := slices.Equal(t.held[spaceID], all)
	if len(all) == 0 {
		delete(t.held, spaceID)
	} else {
		t.held[spaceID] = all
	}
	t.mu.Unlock()
	if same || len(all) == 0 {
		return
	}
	a.post(func() { a.toolsHeld(spaceID, all) })
}

func (a *App) toolsHeld(spaceID core.ID, held []tools.Held) {
	sp, ok := a.State.Space(spaceID)
	if !ok {
		return
	}
	var lines []string
	for _, h := range held {
		title := h.Tool
		if t, ok := tools.Find(h.Tool); ok {
			title = t.Title
		}
		lines = append(lines, title+" "+h.From+" → "+h.To+": "+h.Why)
	}
	a.apply(a.clock(), core.AddNotice{Notice: core.Notice{
		Title:     sp.Name + ": trust lowered, waiting for you",
		Body:      strings.Join(lines, "\n") + "\nAgents keep the files they had until you look, on Image and tools.",
		SpacePath: sp.Path,
	}})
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

func (a *App) noteToolProblems(spaceID core.ID, problems map[string]string) {
	t := &a.sbx.tools
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.problems == nil {
		t.problems = map[core.ID]map[string]string{}
	}
	if len(problems) == 0 {
		delete(t.problems, spaceID)
		return
	}
	t.problems[spaceID] = problems
}

func (a *App) toolsMoved(spaceID core.ID, changes []tools.Change) {
	sp, ok := a.State.Space(spaceID)
	if !ok {
		return
	}
	var lines []string
	for _, c := range changes {
		title := c.Tool
		if t, ok := tools.Find(c.Tool); ok {
			title = t.Title
		}
		lines = append(lines, title+" "+c.From+" → "+c.To)
	}
	now := a.clock()
	a.apply(now, core.AddNotice{Notice: core.Notice{
		Title:     sp.Name + ": newer tools for new agents",
		Body:      strings.Join(lines, "\n") + "\nRunning agents keep theirs, and are told. Pin a version on Image and tools to keep it.",
		SpacePath: sp.Path, Info: true,
	}})
	a.apply(now, core.TellSpaceAgents{SpaceID: sp.ID, At: now,
		Text: "A note from bento: a daily check moved this space's tools for new agents (" + strings.Join(lines, ", ") + "). You keep the versions you started with until you're restarted."})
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
	return name + "@" + lock[name].Version + "#" + lock[name].Sum(p)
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
		}
		parts = append(parts, title+" "+lock[n].Version)
	}
	return strings.Join(parts, ", ")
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
		return "", nil, nil, fmt.Errorf("the tools' volume: %w", err)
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
		if err != nil || code != 0 {
			return "", nil, nil, fmt.Errorf("reading the tools' store: %v %s", err, strings.TrimSpace(out))
		}
		missing, differs := tools.ParseProbe(out, lock, plat)
		missing = slices.DeleteFunc(missing, func(n string) bool { return !slices.Contains(unsure, n) })
		if len(differs) > 0 {
			return "", nil, nil, differs[0]
		}
		if len(missing) > 0 {
			began := a.now()
			done := s.step("Tools: first use")
			defer func() { done(err) }()
			say("First use: installing " + installWords(lock, missing) + ", a few seconds to a minute each")
			script, env := tools.Pinned.ContainerInstall(lock, missing, plat)
			signIn, serr := a.signInEnv(ctx, s, lock, missing)
			if serr != nil {
				return "", nil, nil, serr
			}
			env = append(env, signIn...)
			code, out, err := eng.RunOnce(ctx, sandbox.OneShot{
				Image: img, User: "0:0", Entrypoint: []string{"/bin/sh", "-c"}, Cmd: []string{script}, Env: env,
				Mounts: []sandbox.Mount{{Kind: sandbox.Volume, Source: volume, Target: tools.StoreDir}},
				Labels: labels,
			})
			if err != nil || code != 0 {
				why := strings.TrimSpace(out)
				if err != nil {
					why = strings.TrimSpace(err.Error() + "\n" + why)
				}
				return "", nil, nil, fmt.Errorf("installing %s: %s", installWords(lock, missing), tools.Said(why, 4))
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
			return "", "", nil, nil, fmt.Errorf("the space's packages: %w", err)
		}
		img = tag
	}
	s.image = img
	if len(s.sb.Toolchains) > 0 {
		if toolsVolume, paths, env, err = a.engineTools(ctx, s, eng, img, arch, quiet); err != nil {
			return "", "", nil, nil, fmt.Errorf("the space's tools: %w", err)
		}
	}
	return img, toolsVolume, paths, env, nil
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
	if len(differs) > 0 {
		return nil, nil, "", differs[0]
	}
	if len(missing) > 0 {
		if say != nil {
			say("First use: installing " + installWords(lock, missing) + ", a few seconds to a minute each")
		}
		install := a.Sandbox.MacInstall
		if install == nil {
			install = func(ctx context.Context, store string, lock tools.Lock, names []string) error {
				bin, err := a.macMise(ctx)
				if err != nil {
					return err
				}
				signIn, err := a.signInEnv(ctx, s, lock, names)
				if err != nil {
					return err
				}
				m := tools.Mise{Bin: bin, Files: a.Files, Work: filepath.Join(a.sandboxCache(), "tools", "mise-work"), Env: signIn}
				return m.Install(ctx, store, lock, names, tools.MacArm64)
			}
		}
		if _, err := once(&a.sbx.flight, "mac-tools:"+installWords(lock, missing), func() (struct{}, error) {
			return struct{}{}, install(ctx, store, lock, missing)
		}); err != nil {
			return nil, nil, "", fmt.Errorf("installing %s: %w", installWords(lock, missing), err)
		}
		if err := tools.WriteSums(a.Files, store, lock, missing, tools.MacArm64); err != nil {
			return nil, nil, "", fmt.Errorf("recording what was installed: %w", err)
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
			token = a.currentToken()
			if token == "" {
				return nil, fmt.Errorf("%s signs in with your GitHub account, and bento isn't signed in to GitHub: sign in in Settings › GitHub", n)
			}
		default:
			i := slices.IndexFunc(s.sb.Secrets, func(sec core.Secret) bool { return sec.Name == e.Own.SignIn })
			if i < 0 {
				return nil, fmt.Errorf("%s signs in with the secret %s, which the space doesn't have", n, e.Own.SignIn)
			}
			sec := s.sb.Secrets[i]
			if sec.Delivery != core.DeliverTools {
				return nil, fmt.Errorf("%s signs in with %s, which agents get too: a tool's sign-in takes a secret for: tools only", n, sec.Name)
			}
			approved := func(cmd string) bool { return s.settings.Granted(core.GrantCommand, s.sp.ID, s.sp.Repo(), cmd) }
			v, st := a.resolver().Resolve(ctx, s.sp.ID, expandPath(a.Files, s.sp.Path), sec, approved, false)
			if v.Empty() {
				return nil, fmt.Errorf("%s signs in with %s, which has no value: %s", n, sec.Name, st.Err)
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
		if p, ok := tools.At(store, n, lock[n]); ok {
			at[n] = p
		}
	}
	s.toolsAt = at
	return sandbox.ToolRefsMissing(s.sb.Env, at)
}
