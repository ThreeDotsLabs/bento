package app

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/inspect"
	"github.com/ThreeDotsLabs/bento/internal/statusline"
)

const claudeSyncList = "bento-synced.json"

const remEnvPluginDir = "bento-plugin"

var (
	maxSyncFile  int64 = 16 << 20
	maxSyncTotal int64 = 256 << 20
)

type claudeSyncOf struct {
	home, skills bool
}

func claudeSyncFor(sb core.Sandbox) claudeSyncOf {
	return claudeSyncOf{home: sb.Home != core.HomeNone, skills: sb.Skills != core.SkillsOff}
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
	files     []claudeFile
	skipped   []claudeSkip
	total     int64
	installed map[string]bool
	named     []string
}

func (a *App) macClaudeFiles(home string, of claudeSyncOf) claudeSync {
	s := claudeSync{installed: a.installedPlugins(home)}
	if of.home {
		if b, err := a.Files.ReadFile(filepath.Join(home, "settings.json")); err == nil {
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
		if b, err := a.Files.ReadFile(filepath.Join(home, "settings.json")); err == nil {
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
	real, err := a.Files.EvalSymlinks(p)
	if err != nil {
		return
	}
	if real != p && inspect.TooOpen(a.Files, real) {
		s.skipped = append(s.skipped, claudeSkip{rel, "it leads to your home folder or a credential store"})
		return
	}
	st, err := a.Files.Stat(real)
	if err != nil {
		return
	}
	switch {
	case st.IsDir():
		if slices.Contains(chain, real) {
			return
		}
		if strings.HasPrefix(rel, "plugins/") && path.Base(rel) == ".git" {
			return
		}
		es, err := a.Files.ReadDir(real)
		if err != nil {
			return
		}
		chain = append(chain, real)
		if market, ok := strings.CutPrefix(rel, "plugins/marketplaces/"); ok && !strings.Contains(market, "/") {
			if parts, whole := a.marketplaceParts(real, market, s.installed); !whole {
				for _, part := range parts {
					a.walkClaude(s, home, rel+"/"+part, filepath.Join(real, filepath.FromSlash(part)), chain)
				}
				return
			}
		}
		for _, e := range es {
			a.walkClaude(s, home, rel+"/"+e.Name(), filepath.Join(real, e.Name()), chain)
		}
	case st.Mode().IsRegular():
		switch {
		case st.Size() > maxSyncFile:
			s.skipped = append(s.skipped, claudeSkip{rel, "over " + remenv.MB(maxSyncFile)})
			return
		case s.total+st.Size() > maxSyncTotal:
			s.skipped = append(s.skipped, claudeSkip{rel, "past " + remenv.MB(maxSyncTotal) + " in all"})
			return
		}
		b, err := a.Files.ReadFile(real)
		if err != nil {
			return
		}
		if rel == "plugins/installed_plugins.json" || rel == "plugins/known_marketplaces.json" {
			b = pluginPathsThere(b, home, a.Files.EvalSymlinks)
		}
		s.total += int64(len(b))
		s.files = append(s.files, claudeFile{rel: rel, data: b, exec: st.Mode().Perm()&0o100 != 0})
	}
}

func (a *App) installedPlugins(home string) map[string]bool {
	var list struct {
		Plugins map[string]json.RawMessage `json:"plugins"`
	}
	b, err := a.Files.ReadFile(filepath.Join(home, "plugins", "installed_plugins.json"))
	if err != nil || json.Unmarshal(b, &list) != nil {
		return nil
	}
	out := map[string]bool{}
	for k := range list.Plugins {
		out[k] = true
	}
	return out
}

func (a *App) marketplaceParts(dir, market string, installed map[string]bool) (parts []string, whole bool) {
	var list struct {
		Plugins []struct {
			Name   string          `json:"name"`
			Source json.RawMessage `json:"source"`
		} `json:"plugins"`
	}
	b, err := a.Files.ReadFile(filepath.Join(dir, ".claude-plugin", "marketplace.json"))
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
	wrote := 0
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
	listed := map[string]map[string]remenv.FileInfo{}
	there := func(rel string) (remenv.FileInfo, bool) {
		dir := path.Dir(path.Join(cfg, rel))
		in, ok := listed[dir]
		if !ok {
			in = map[string]remenv.FileInfo{}
			list, _ := api.ListDir(ctx, dir)
			for _, fi := range list {
				in[fi.Name] = fi
			}
			listed[dir] = in
		}
		fi, ok := in[path.Base(rel)]
		return fi, ok
	}
	made := map[string]bool{}
	now := map[string]string{}
	if counted == nil {
		counted = func(int, int) {}
	}
	for i, f := range s.files {
		counted(i, len(s.files))
		sum := sha256.Sum256(f.data)
		want := hex.EncodeToString(sum[:])
		now[f.rel] = want
		fi, ok := there(f.rel)
		execThere := fi.Mode.Perm()&0o100 != 0
		if ok && had[f.rel] == want && fi.Mode.IsRegular() && fi.Size == int64(len(f.data)) && execThere == f.exec {
			continue
		}
		to := path.Join(cfg, f.rel)
		if ok && fi.Mode.IsRegular() {
			if err := keepAgentsChange(ctx, api, to, had[f.rel], want, place); err != nil {
				s.skipped = append(s.skipped, claudeSkip{f.rel, keepFailedWhy(err)})
				now[f.rel] = had[f.rel]
				continue
			}
		}
		if ok && fi.Mode.IsRegular() && execThere != f.exec {
			if err := api.RemoveFile(ctx, to, false); err != nil && !errors.Is(err, fs.ErrNotExist) {
				return nil, 0, err
			}
		}
		if dir := path.Dir(to); !made[dir] {
			if err := api.MakeDir(ctx, dir); err != nil && !errors.Is(err, fs.ErrExist) {
				return nil, 0, err
			}
			made[dir] = true
		}
		mode := fs.FileMode(0o600)
		if f.exec {
			mode = 0o700
		}
		if err := api.WriteFile(ctx, to, f.data, mode); err != nil {
			return nil, 0, err
		}
		wrote++
	}
	for rel := range had {
		if _, ok := now[rel]; ok || !remEnvSyncedName(rel) && !slices.Contains(s.named, rel) {
			continue
		}
		if fi, ok := there(rel); ok && fi.Mode.IsRegular() {
			if err := keepAgentsChange(ctx, api, path.Join(cfg, rel), had[rel], "", place); err != nil {
				s.skipped = append(s.skipped, claudeSkip{rel, keepFailedWhy(err)})
				now[rel] = had[rel]
				continue
			}
			if err := api.RemoveFile(ctx, path.Join(cfg, rel), false); err != nil && !errors.Is(err, fs.ErrNotExist) {
				return nil, 0, err
			}
			wrote++
		}
	}
	counted(len(s.files), len(s.files))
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
	return first == "settings.json" || first == remEnvPluginDir || slices.Contains(remenv.ClaudeSeedNames, first)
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
