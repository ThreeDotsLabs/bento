package app

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/inspect"
	"github.com/ThreeDotsLabs/bento/internal/statusline"
)

const claudeSyncList = "bento-synced.json"

const remEnvPluginDir = "bento-plugin"

var (
	maxSyncFile  int64 = 16 << 20
	maxSyncTotal int64 = 256 << 20
)

var afterSkillScan = func() {}

type claudeSyncOf struct {
	home, skills bool
	hold         skillHold
}

func claudeSyncFor(sb core.Sandbox) claudeSyncOf {
	return claudeSyncOf{home: sb.Home != core.HomeNone, skills: sb.Skills != core.SkillsOff}
}

func (a *App) claudeSyncHeld(sp core.Space, settings core.SandboxSettings) claudeSyncOf {
	of := claudeSyncFor(sp.Sandbox)
	of.hold = a.skillHoldFor(sp, sp.Sandbox, settings)
	return of
}

type claudeFile struct {
	rel  string
	data []byte
	exec bool
}

type claudeSkip struct {
	rel, why string
}

type claudeSync struct {
	files      []claudeFile
	skipped    []claudeSkip
	total      int64
	installed  map[string]bool
	skillLinks map[string]heldSkill
	named      []string
}

func (a *App) macClaudeFiles(home string, of claudeSyncOf) claudeSync {
	var s claudeSync
	if of.skills {
		macHome, _ := a.Files.UserHomeDir()
		codexHome := a.terminalCodexHome()
		all := skillsFolders(a.Files, core.AgentClaude, home, codexHome, macHome)
		hold := of.hold
		if hold.fsys == nil {
			hold = skillHold{fsys: a.Files}
		}
		folders, _ := hold.hold(all)
		s.skillLinks = map[string]heldSkill{}
		for _, f := range all {
			for _, l := range f.Links {
				s.skillLinks[filepath.Join(f.Source, l.Name)] = heldSkill{why: "a link Bento can't tell is yours"}
			}
		}
		for _, f := range folders {
			for _, l := range f.Links {
				s.skillLinks[filepath.Join(f.Source, l.Name)] = holdSkill(a.Files, l)
			}
		}
		afterSkillScan()
		defer func() {
			for _, h := range s.skillLinks {
				if h.root != nil {
					h.root.Close()
				}
			}
		}()
	}
	if of.home {
		if b, err := files.ReadPlainFile(a.Files, filepath.Join(home, "settings.json"), maxSyncFile); err == nil {
			s.files = append(s.files, claudeFile{rel: "settings.json", data: []byte(remEnvSettings(b))})
		}
	}
	var parts []string
	for _, name := range remenv.ClaudeSeedNames {
		if name == "skills" && !of.skills || name != "skills" && !of.home {
			continue
		}
		parts = append(parts, name)
		a.walkClaude(&s, home, name, filepath.Join(home, name), nil)
	}
	if of.home {
		if b, err := files.ReadPlainFile(a.Files, filepath.Join(home, "settings.json"), maxSyncFile); err == nil {
			macHome, _ := a.Files.UserHomeDir()
			mac := inspect.StatusMac(a.Files, macHome, home)
			scripts := mac.Read(statusline.Both(statusline.Command(b), statusline.FileSuggestionCommand(b)))
			for _, sc := range scripts {
				if sc.Rel != "" && !sc.Never {
					s.named = append(s.named, sc.Rel)
				}
			}
			for _, sc := range statusline.Pick(scripts, parts, nil).Mount {
				a.walkClaude(&s, home, sc.Rel, sc.Path, nil)
			}
		}
	}
	slices.SortFunc(s.files, func(x, y claudeFile) int { return strings.Compare(x.rel, y.rel) })
	return s
}

func (a *App) walkClaude(s *claudeSync, home, rel, p string, chain []string) {
	if claudeCodesOwn(rel) {
		return
	}
	real, err := a.Files.EvalSymlinks(p)
	if err != nil {
		return
	}
	if real != p && inspect.TooOpen(a.Files, real) {
		s.skipped = append(s.skipped, claudeSkip{rel, "it leads to your home folder or a credential store"})
		return
	}
	if slices.Contains(chain, real) {
		return
	}
	st, err := a.Files.Lstat(real)
	if err != nil {
		return
	}
	if !st.IsDir() {
		root, err := files.OpenFenced(a.Files, filepath.Dir(real))
		if err != nil {
			return
		}
		defer root.Close()
		a.addClaudeFile(s, home, root, rel, filepath.Base(real))
		return
	}
	root, err := files.OpenFenced(a.Files, real)
	if err != nil {
		return
	}
	defer root.Close()
	if rel == "plugins" {
		s.installed = installedPlugins(root)
	}
	a.walkIn(s, home, root, real, rel, ".", append(chain, real))
}

func (a *App) walkIn(s *claudeSync, home string, root files.Root, real, rel, sub string, chain []string) {
	if strings.HasPrefix(rel, "plugins/") && path.Base(rel) == ".git" {
		return
	}
	es, err := files.ReadDirIn(root, sub)
	if err != nil {
		return
	}
	if market, ok := strings.CutPrefix(rel, "plugins/marketplaces/"); ok && !strings.Contains(market, "/") {
		if parts, whole := marketplaceParts(root, sub, market, s.installed); !whole {
			for _, part := range parts {
				a.walkEntry(s, home, root, real, rel+"/"+part, filepath.Join(sub, filepath.FromSlash(part)), chain)
			}
			return
		}
	}
	for _, e := range es {
		a.walkEntry(s, home, root, real, rel+"/"+e.Name(), filepath.Join(sub, e.Name()), chain)
	}
}

func (a *App) walkEntry(s *claudeSync, home string, root files.Root, real, rel, name string, chain []string) {
	if claudeCodesOwn(rel) {
		return
	}
	full := filepath.Join(real, name)
	st, err := root.Lstat(name)
	if err != nil {
		return
	}
	if st.Mode()&fs.ModeSymlink != 0 && strings.HasPrefix(rel, "skills/") && strings.Count(rel, "/") == 1 {
		a.walkSkillLink(s, home, rel, full, chain)
		return
	}
	if st.Mode()&fs.ModeSymlink != 0 {
		to, err := a.Files.EvalSymlinks(full)
		inside := ""
		if err == nil {
			if r, err := filepath.Rel(real, to); err == nil && filepath.IsLocal(r) {
				inside = r
			}
		}
		if inside == "" {
			if err == nil {
				s.skipped = append(s.skipped, claudeSkip{rel, "a link that leads out of ~/.claude/" + strings.SplitN(rel, "/", 2)[0]})
			}
			return
		}
		if slices.Contains(chain, to) {
			return
		}
		name, full = inside, to
		if st, err = root.Lstat(name); err != nil || st.Mode()&fs.ModeSymlink != 0 {
			return
		}
	}
	switch {
	case st.IsDir():
		a.walkIn(s, home, root, real, rel, name, append(chain, full))
	case st.Mode().IsRegular():
		a.addClaudeFile(s, home, root, rel, name)
	}
}

type heldSkill struct {
	root       files.Root
	real, name string
	why        string
}

func holdSkill(fsys files.FS, l sandbox.HomeLink) heldSkill {
	const changed = "where it leads changed since Bento looked"
	if inspect.TooOpen(fsys, l.Source) {
		return heldSkill{why: "it leads to your home folder or a credential store"}
	}
	dir, name := l.Source, "."
	if fi, err := fsys.Lstat(l.Source); err != nil {
		return heldSkill{why: changed}
	} else if !fi.IsDir() {
		dir, name = filepath.Dir(l.Source), filepath.Base(l.Source)
	}
	root, err := files.OpenFencedPath(fsys, dir)
	if err != nil {
		return heldSkill{why: changed}
	}
	at, err := root.Lstat(name)
	switch {
	case err != nil, name == "." && !at.IsDir(), name != "." && !at.Mode().IsRegular(),
		l.ID != "" && files.IDOf(at) != l.ID:
		root.Close()
		return heldSkill{why: changed}
	}
	return heldSkill{root: root, real: l.Source, name: name}
}

func (a *App) walkSkillLink(s *claudeSync, home, rel, full string, chain []string) {
	h, ok := s.skillLinks[full]
	if !ok {
		why := "a link Bento can't tell is yours"
		if to, err := a.Files.EvalSymlinks(full); err == nil && inspect.TooOpen(a.Files, to) {
			why = "it leads to your home folder or a credential store"
		}
		s.skipped = append(s.skipped, claudeSkip{rel, why})
		return
	}
	if h.root == nil {
		s.skipped = append(s.skipped, claudeSkip{rel, h.why})
		return
	}
	if h.name != "." {
		a.addClaudeFile(s, home, h.root, rel, h.name)
		return
	}
	if slices.Contains(chain, h.real) {
		return
	}
	a.walkIn(s, home, h.root, h.real, rel, ".", append(chain, h.real))
}

func (a *App) addClaudeFile(s *claudeSync, home string, root files.Root, rel, name string) {
	f, err := files.OpenPlain(root, name)
	if err != nil {
		return
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return
	}
	switch {
	case st.Size() > maxSyncFile:
		s.skipped = append(s.skipped, claudeSkip{rel, "over " + remenv.MB(maxSyncFile)})
		return
	case s.total+st.Size() > maxSyncTotal:
		s.skipped = append(s.skipped, claudeSkip{rel, "past " + remenv.MB(maxSyncTotal) + " in all"})
		return
	}
	b, err := io.ReadAll(io.LimitReader(f, maxSyncFile+1))
	if err != nil || int64(len(b)) > maxSyncFile {
		return
	}
	if rel == "plugins/installed_plugins.json" || rel == "plugins/known_marketplaces.json" {
		b = pluginPathsThere(b, home, a.Files.EvalSymlinks)
	}
	s.total += int64(len(b))
	s.files = append(s.files, claudeFile{rel: rel, data: b, exec: st.Mode().Perm()&0o100 != 0})
}

func installedPlugins(root files.Root) map[string]bool {
	var list struct {
		Plugins map[string]json.RawMessage `json:"plugins"`
	}
	b, err := files.ReadIn(root, "installed_plugins.json", maxSyncFile)
	if err != nil || json.Unmarshal(b, &list) != nil {
		return nil
	}
	out := map[string]bool{}
	for k := range list.Plugins {
		out[k] = true
	}
	return out
}

func marketplaceParts(root files.Root, dir, market string, installed map[string]bool) (parts []string, whole bool) {
	var list struct {
		Plugins []struct {
			Name   string          `json:"name"`
			Source json.RawMessage `json:"source"`
		} `json:"plugins"`
	}
	b, err := files.ReadIn(root, filepath.Join(dir, ".claude-plugin", "marketplace.json"), maxSyncFile)
	if err != nil || json.Unmarshal(b, &list) != nil {
		return nil, true
	}
	parts = []string{".claude-plugin"}
	for _, p := range list.Plugins {
		var src string
		if !installed[p.Name+"@"+market] || json.Unmarshal(p.Source, &src) != nil {
			continue
		}
		src = path.Clean(src)
		switch {
		case src == ".":
			return nil, true
		case src == ".claude-plugin", path.IsAbs(src), src == "..", strings.HasPrefix(src, "../"):
			continue
		}
		if !slices.Contains(parts, src) {
			parts = append(parts, src)
		}
	}
	return parts, false
}

func pluginPathsThere(b []byte, home string, real func(string) (string, error)) []byte {
	homes := []string{home}
	if r, err := real(home); err == nil && r != home {
		homes = append(homes, r)
	}
	for _, h := range homes {
		from, _ := json.Marshal(filepath.ToSlash(h) + "/")
		to, _ := json.Marshal(remenv.AgentClaudeDir + "/")
		b = bytes.ReplaceAll(b, from[:len(from)-1], to[:len(to)-1])
	}
	return b
}

func claudeLeftOut(skipped []claudeSkip, where string) string {
	if len(skipped) == 0 {
		return ""
	}
	const show = 3
	var parts []string
	for i, s := range skipped {
		if i == show {
			parts = append(parts, fmt.Sprintf("and %d more", len(skipped)-show))
			break
		}
		parts = append(parts, "~/.claude/"+s.rel+" ("+s.why+")")
	}
	return "Not sent to " + where + " of your ~/.claude: " + strings.Join(parts, ", ")
}

func (a *App) syncRemEnvConfig(ctx context.Context, api remenv.API, cfg, place string, of claudeSyncOf, counted func(done, total int)) ([]claudeSkip, error) {
	skipped, _, err := a.syncRemEnvConfigWrote(ctx, api, cfg, place, of, counted)
	return skipped, err
}

func (a *App) syncRemEnvConfigWrote(ctx context.Context, api remenv.API, cfg, place string, of claudeSyncOf, counted func(done, total int)) ([]claudeSkip, int, error) {
	home, err := a.macClaudeHome()
	if err != nil {
		return nil, 0, err
	}
	s := a.macClaudeFiles(home, of)
	where := remEnvBackWhere(place, cfg, claudeBack)
	if of.home {
		if c, err := readRemEnvCopy(ctx, api, path.Join(cfg, claudeBack.file)); err != nil {
			log.Printf("settings that come back: %s on %s stays as it is: %v", claudeBack.name, place, err)
		} else if news, err := a.takeSettingsBack(where, claudeBack, "", place, c); err != nil {
			log.Printf("settings an agent set: %s on %s stays as it is: %v", claudeBack.name, place, err)
		} else {
			a.tellOffer(news)
		}
		for i, f := range s.files {
			if f.rel == claudeBack.file {
				s.files[i].data = a.withOffered(where, claudeBack, f.data)
			}
		}
	}
	had := map[string]string{}
	if b, err := api.ReadFile(ctx, path.Join(cfg, claudeSyncList)); err == nil {
		_ = json.Unmarshal(b, &had)
	}
	now := map[string]string{}
	for _, f := range s.files {
		now[f.rel] = hexSum(f.data)
	}
	var gone []string
	for rel := range had {
		if _, ok := now[rel]; ok || !remEnvSyncedName(rel) && !slices.Contains(s.named, rel) {
			continue
		}
		gone = append(gone, rel)
	}
	slices.Sort(gone)
	listed := listRemEnvDirs(ctx, api, cfg, s.files, gone)
	there := func(rel string) (remenv.FileInfo, bool) {
		fi, ok := listed[path.Dir(path.Join(cfg, rel))][path.Base(rel)]
		return fi, ok
	}
	if counted == nil {
		counted = func(int, int) {}
	}
	var (
		mu      sync.Mutex
		wrote   int
		done    int
		kept    []claudeSkip
		folders = map[string]*remEnvFolder{}
	)
	makeDir := func(ctx context.Context, dir string) error {
		mu.Lock()
		f := folders[dir]
		if f == nil {
			f = &remEnvFolder{}
			folders[dir] = f
		}
		mu.Unlock()
		return f.make(ctx, api, dir)
	}
	counted(0, len(s.files))
	err = inParallel(ctx, len(s.files), func(ctx context.Context, i int) error {
		f := s.files[i]
		fi, ok := there(f.rel)
		sent, why, err := sendClaudeFile(ctx, api, cfg, place, f, had[f.rel], now[f.rel], fi, ok, makeDir)
		mu.Lock()
		defer mu.Unlock()
		done++
		counted(done, len(s.files))
		switch {
		case err != nil:
			return err
		case why != "":
			kept = append(kept, claudeSkip{f.rel, why})
			now[f.rel] = had[f.rel]
		case sent:
			wrote++
		}
		return nil
	})
	if err != nil {
		return nil, 0, err
	}
	err = inParallel(ctx, len(gone), func(ctx context.Context, i int) error {
		rel := gone[i]
		fi, ok := there(rel)
		if !ok || !fi.Mode.IsRegular() {
			return nil
		}
		if err := keepAgentsChange(ctx, api, path.Join(cfg, rel), had[rel], "", place); err != nil {
			mu.Lock()
			defer mu.Unlock()
			kept = append(kept, claudeSkip{rel, keepFailedWhy(err)})
			now[rel] = had[rel]
			return nil
		}
		if err := api.RemoveFile(ctx, path.Join(cfg, rel), false); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		mu.Lock()
		defer mu.Unlock()
		wrote++
		return nil
	})
	if err != nil {
		return nil, 0, err
	}
	slices.SortFunc(kept, func(x, y claudeSkip) int { return strings.Compare(x.rel, y.rel) })
	s.skipped = append(s.skipped, kept...)
	for _, f := range s.files {
		if f.rel == claudeBack.file && now[f.rel] == hexSum(f.data) {
			a.gaveSettings(where, claudeBack, f.data)
		}
	}
	b, _ := json.Marshal(now)
	if err := api.WriteFile(ctx, path.Join(cfg, claudeSyncList), b, 0o600); err != nil {
		return nil, 0, err
	}
	return s.skipped, wrote, nil
}

const syncInFlight = 16

func inParallel(ctx context.Context, n int, do func(ctx context.Context, i int) error) error {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	slots := make(chan struct{}, syncInFlight)
	var wg sync.WaitGroup
	for i := range n {
		select {
		case slots <- struct{}{}:
		case <-ctx.Done():
		}
		if ctx.Err() != nil {
			break
		}
		wg.Go(func() {
			defer func() { <-slots }()
			if err := do(ctx, i); err != nil {
				cancel(err)
			}
		})
	}
	wg.Wait()
	return context.Cause(ctx)
}

func listRemEnvDirs(ctx context.Context, api remenv.API, cfg string, files []claudeFile, gone []string) map[string]map[string]remenv.FileInfo {
	var dirs []string
	for _, f := range files {
		dirs = append(dirs, path.Dir(path.Join(cfg, f.rel)))
	}
	for _, rel := range gone {
		dirs = append(dirs, path.Dir(path.Join(cfg, rel)))
	}
	slices.Sort(dirs)
	dirs = slices.Compact(dirs)
	lists := make([][]remenv.FileInfo, len(dirs))
	_ = inParallel(ctx, len(dirs), func(ctx context.Context, i int) error {
		lists[i], _ = api.ListDir(ctx, dirs[i])
		return nil
	})
	out := make(map[string]map[string]remenv.FileInfo, len(dirs))
	for i, dir := range dirs {
		in := make(map[string]remenv.FileInfo, len(lists[i]))
		for _, fi := range lists[i] {
			in[fi.Name] = fi
		}
		out[dir] = in
	}
	return out
}

type remEnvFolder struct {
	once sync.Once
	err  error
}

func (f *remEnvFolder) make(ctx context.Context, api remenv.API, dir string) error {
	f.once.Do(func() {
		if err := api.MakeDir(ctx, dir); err != nil && !errors.Is(err, fs.ErrExist) {
			f.err = err
		}
	})
	return f.err
}

func sendClaudeFile(ctx context.Context, api remenv.API, cfg, place string, f claudeFile, put, want string, fi remenv.FileInfo, ok bool, makeDir func(context.Context, string) error) (sent bool, why string, err error) {
	execThere := fi.Mode.Perm()&0o100 != 0
	if ok && put == want && fi.Mode.IsRegular() && fi.Size == int64(len(f.data)) && execThere == f.exec {
		return false, "", nil
	}
	to := path.Join(cfg, f.rel)
	if ok && fi.Mode.IsRegular() {
		if err := keepAgentsChange(ctx, api, to, put, want, place); err != nil {
			return false, keepFailedWhy(err), nil
		}
	}
	if ok && fi.Mode.IsRegular() && execThere != f.exec {
		if err := api.RemoveFile(ctx, to, false); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return false, "", err
		}
	}
	if err := makeDir(ctx, path.Dir(to)); err != nil {
		return false, "", err
	}
	mode := fs.FileMode(0o600)
	if f.exec {
		mode = 0o700
	}
	if err := api.WriteFile(ctx, to, f.data, mode); err != nil {
		return false, "", err
	}
	return true, "", nil
}

func keepAgentsChange(ctx context.Context, api remenv.API, p, put, want, place string) error {
	data, err := api.ReadFile(ctx, p)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	sum := sha256.Sum256(data)
	now := hex.EncodeToString(sum[:])
	if now == put || now == want {
		return nil
	}
	k := p + keptSuffix(place+"-"+now[:12])
	if fi, err := api.StatFile(ctx, k, false); err == nil {
		if fi.Size == int64(len(data)) {
			if had, err := api.ReadFile(ctx, k); err == nil && sha256.Sum256(had) == sum {
				return nil
			}
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return api.WriteFile(ctx, k, data, 0o600)
}

func keepFailedWhy(err error) string {
	return "your agent changed it there and bento couldn't keep a copy, so it stays as the agent has it: " + err.Error()
}

func remEnvSyncedName(rel string) bool {
	if rel == "" || path.IsAbs(rel) || path.Clean(rel) != rel || rel == ".." || strings.HasPrefix(rel, "../") {
		return false
	}
	first, _, _ := strings.Cut(rel, "/")
	return (first == "settings.json" || first == remEnvPluginDir || slices.Contains(remenv.ClaudeSeedNames, first)) && !claudeCodesOwn(rel)
}

func claudeCodesOwn(rel string) bool {
	first, rest, ok := strings.Cut(rel, "/")
	if !ok || first != "skills" && first != "plugins" {
		return false
	}
	dir, _, _ := strings.Cut(rest, "/")
	return dir == ".trash" || dir == "synced"
}

func remEnvSessionArgs(ctx context.Context, api remenv.API, cfg, id string, goesOn, mustResume bool, where string) (args []string, gone string, err error) {
	if !core.PlainSessionID(id) {
		return nil, "", nil
	}
	if goesOn {
		there, err := remEnvTranscript(ctx, api, cfg, id)
		if err != nil {
			return nil, "", err
		}
		if there {
			return []string{"--resume", id}, "", nil
		}
		if mustResume {
			return nil, id + " isn't in its folder on " + where + ", so it can't be resumed there; bento starts no new one in its place", nil
		}
	}
	return []string{"--session-id", id}, "", nil
}

func remEnvTranscript(ctx context.Context, api remenv.API, cfg, id string) (bool, error) {
	projects := path.Join(cfg, "projects")
	list, err := api.ListDir(ctx, projects)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	for _, fi := range list {
		if !fi.Mode.IsDir() {
			continue
		}
		if st, err := api.StatFile(ctx, path.Join(projects, fi.Name, id+".jsonl"), true); err == nil && st.Mode.IsRegular() {
			return true, nil
		}
	}
	return false, nil
}

func hexSum(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}
