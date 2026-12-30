package app

import (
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
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/settingsback"
)

type backKind struct {
	name, program string
	keys          []string
	read          func([]byte, []string) (settingsback.Values, error)
	set           func([]byte, []settingsback.Change) ([]byte, error)
	file          string
}

var (
	claudeBack = backKind{name: "Claude Code's settings.json", program: "Claude Code", keys: settingsback.ClaudeKeys, read: settingsback.ReadJSON, set: settingsback.SetJSON, file: "settings.json"}
	codexBack  = backKind{name: "Codex's config.toml", program: "Codex", keys: settingsback.CodexKeys, read: settingsback.ReadTOML, set: settingsback.SetTOML, file: "config.toml"}
)

func backKindOf(kind core.AgentKind) (backKind, bool) {
	switch kind {
	case core.AgentClaude:
		return claudeBack, true
	case core.AgentCodex:
		return codexBack, true
	}
	return backKind{}, false
}

type agentCopy struct {
	data  []byte
	at    time.Time
	there bool
}

type backSource struct {
	where       string
	kind        backKind
	read        func(ctx context.Context) (agentCopy, error)
	container   core.ID
	containerID string
}

func (src backSource) withContainer(c sandboxContainer) backSource {
	if src.container != "" {
		src.read = func(ctx context.Context) (agentCopy, error) { return readContainerCopy(ctx, c, src.kind) }
	}
	return src
}

type settingsBackRuntime struct {
	mu       sync.Mutex
	sources  map[core.ID]backSource
	running  map[core.ID]bool
	again    map[core.ID]bool
	seen     settingsback.Seen
	lookOn   atomic.Bool
	looking  atomic.Bool
	lookedAt time.Time
	liveMu   sync.Mutex
	live     map[string]map[core.ID]sandboxContainer
	offers   map[string]*settingsOffer
}

const macSettingsEvery = 5 * time.Second

func (a *App) backSeenFile(macPath string) string {
	return settingsback.RecordFile(filepath.Join(a.sandboxCache(), "settings-back"), macPath)
}

func (a *App) noteMacLocked(macPath string, v settingsback.Values, mtime, now time.Time) {
	if _, ok := a.back.seen.Mtime(macPath); !ok {
		if b, err := a.Files.ReadFile(a.backSeenFile(macPath)); err == nil {
			var r settingsback.Record
			if json.Unmarshal(b, &r) == nil {
				a.back.seen.Restore(macPath, r)
			}
		}
	}
	if a.back.seen.Note(macPath, v, mtime, now) {
		a.keepSeenLocked(macPath)
	}
}

func (a *App) keepSeenLocked(macPath string) {
	r, ok := a.back.seen.Record(macPath)
	if !ok {
		return
	}
	b, err := json.Marshal(r)
	if err == nil {
		err = writeAtomic(a.Files, a.backSeenFile(macPath), b, 0o600)
	}
	if err != nil {
		log.Printf("settings that come back: keeping when the keys of %s changed: %v", macPath, err)
	}
}

func (a *App) lookAtMacSettings() {
	a.takeCodexOffers()
	for _, k := range []backKind{claudeBack, codexBack} {
		file, err := a.macBackFile(k)
		if err != nil {
			continue
		}
		if real, err := a.Files.EvalSymlinks(file); err == nil {
			file = real
		}
		st, err := a.Files.Stat(file)
		if err != nil {
			continue
		}
		if at, ok := a.back.seen.Mtime(file); ok && at.Equal(st.ModTime()) {
			continue
		}
		data, err := files.ReadPlainFile(a.Files, file, maxMacSettings)
		if err != nil {
			continue
		}
		v, err := k.read(data, k.keys)
		if err != nil {
			continue
		}
		a.back.mu.Lock()
		a.noteMacLocked(file, v, st.ModTime(), a.now())
		a.back.mu.Unlock()
	}
}

func (a *App) lookAtMacSettingsAlways() { a.back.lookOn.Store(true) }

func (a *App) tickMacSettings(now time.Time) {
	if !a.back.lookOn.Load() || a.back.looking.Load() || now.Sub(a.back.lookedAt) < macSettingsEvery {
		return
	}
	a.back.looking.Store(true)
	a.back.lookedAt = now
	a.background(func() {
		a.lookAtMacSettings()
		a.back.looking.Store(false)
	})
}

func (a *App) codexSettingsTimes() string {
	a.lookAtMacSettingsAlways()
	return filepath.Join(a.sandboxCache(), "settings-back")
}

func (a *App) macBackFile(k backKind) (string, error) {
	if k.file == codexBack.file {
		return filepath.Join(a.terminalCodexHome(), k.file), nil
	}
	home, err := a.macClaudeHome()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, k.file), nil
}

func (a *App) backBase(where string, k backKind) string {
	sum := sha256.Sum256([]byte(where))
	return filepath.Join(a.sandboxCache(), "settings-back", hex.EncodeToString(sum[:12])+"."+k.file)
}

func (a *App) gaveSettings(where string, k backKind, data []byte) {
	a.back.mu.Lock()
	defer a.back.mu.Unlock()
	if err := writeAtomic(a.Files, a.backBase(where, k), data, 0o600); err != nil {
		log.Printf("settings that come back: keeping what bento gave %s: %v", where, err)
	}
}

func (a *App) takeSettingsBack(where string, k backKind, pane core.ID, place string, c agentCopy) (offerNews, error) {
	news := offerNews{where: where, kind: k, pane: pane, place: place}
	if !c.there {
		return news, nil
	}
	a.back.mu.Lock()
	defer a.back.mu.Unlock()
	readAt := a.now()
	basePath := a.backBase(where, k)
	keepBase := func() {
		if err := writeAtomic(a.Files, basePath, c.data, 0o600); err != nil {
			log.Printf("settings an agent set: keeping the base of %s: %v", where, err)
		}
	}
	base, err := a.Files.ReadFile(basePath)
	noBase := errors.Is(err, fs.ErrNotExist)
	if err != nil && !noBase {
		return news, fmt.Errorf("reading what bento last gave the agent: %w", err)
	}
	var baseV settingsback.Values
	if !noBase {
		if baseV, err = k.read(base, k.keys); err != nil {
			noBase = true
		}
	}
	var baseAt time.Time
	if st, err := a.Files.Stat(basePath); err == nil && !noBase {
		baseAt = st.ModTime()
	}
	agentV, err := k.read(c.data, k.keys)
	if err != nil {
		if noBase {
			keepBase()
			return news, nil
		}
		return news, fmt.Errorf("the agent's %s: %w", k.name, err)
	}
	macPath, mac, macAt, _, err := a.readMacBack(k)
	if err != nil {
		if noBase {
			keepBase()
		}
		return news, err
	}
	macV, err := k.read(mac, k.keys)
	if err != nil {
		if noBase {
			keepBase()
		}
		return news, fmt.Errorf("your %s: %w", k.name, err)
	}
	a.noteMacLocked(macPath, macV, macAt, readAt)
	if noBase {
		keepBase()
		news.noBase = settingsback.Differ(agentV, macV, k.keys)
		return news, nil
	}
	agentAt := c.at
	if agentAt.Before(baseAt) || agentAt.After(readAt) {
		agentAt = readAt
	}
	later := func(key string) bool { return agentAt.After(a.back.seen.At(macPath, key)) }
	changes, conflicts := settingsback.Merge(baseV, agentV, macV, k.keys, later)
	offered := a.offerChangesLocked(where, k, macPath, macV, agentV, changes, conflicts, agentAt)
	news.shown, news.dropped = offered.shown, offered.dropped
	if news.shown {
		a.offerPlaceLocked(where, pane, place)
	}
	keepBase()
	return news, nil
}

func (a *App) offerPlaceLocked(where string, pane core.ID, place string) {
	if o := a.offersLocked()[where]; o != nil && (o.Pane != pane || o.Place != place) {
		o.Pane, o.Place = pane, place
		a.keepOffersLocked()
	}
}

const maxMacSettings = 16 << 20

func (a *App) readMacBack(k backKind) (file string, data []byte, at time.Time, mode fs.FileMode, err error) {
	file, err = a.macBackFile(k)
	if err != nil {
		return "", nil, time.Time{}, 0, err
	}
	if real, err := a.Files.EvalSymlinks(file); err == nil {
		file = real
	}
	data, err = files.ReadPlainFile(a.Files, file, maxMacSettings)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", nil, time.Time{}, 0, fmt.Errorf("reading your %s: %w", k.name, err)
	}
	mode = 0o600
	if st, err := a.Files.Stat(file); err == nil {
		at, mode = st.ModTime(), st.Mode().Perm()
	}
	return file, data, at, mode, nil
}

func (a *App) settingsFromFile(file string, k backKind) backSource {
	return backSource{where: "mac:" + file, kind: k, read: func(context.Context) (agentCopy, error) {
		return a.readCopyFile(file)
	}}
}

func (a *App) readCopyFile(file string) (agentCopy, error) {
	r, rel, err := inOwn(a.Files, filepath.Dir(file))
	if errors.Is(err, fs.ErrNotExist) {
		return agentCopy{}, nil
	}
	if err != nil {
		return agentCopy{}, err
	}
	defer r.Close()
	name := filepath.Join(rel, filepath.Base(file))
	st, err := r.Lstat(name)
	if errors.Is(err, fs.ErrNotExist) || err == nil && !st.Mode().IsRegular() {
		return agentCopy{}, nil
	}
	if err != nil {
		return agentCopy{}, err
	}
	f, err := files.OpenPlain(r, name)
	if errors.Is(err, files.ErrFenced) || errors.Is(err, files.ErrNotAFile) {
		return agentCopy{}, nil
	}
	if err != nil {
		return agentCopy{}, err
	}
	defer f.Close()
	if st, err = f.Stat(); err != nil {
		return agentCopy{}, err
	}
	b, err := files.ReadAllMax(f, file, maxClaudeJSON)
	if err != nil {
		return agentCopy{}, err
	}
	return agentCopy{data: b, at: st.ModTime(), there: true}, nil
}

func (a *App) takeFileBack(file string, k backKind) {
	src := a.settingsFromFile(file, k)
	a.takeBackNow(context.Background(), "", src)
}

func settingsInContainer(pane core.ID, id, where string, k backKind) backSource {
	return backSource{where: where, kind: k, container: pane, containerID: id}
}

func readContainerCopy(ctx context.Context, c sandboxContainer, k backKind) (agentCopy, error) {
	if c.engine == nil || c.id == "" {
		return agentCopy{}, nil
	}
	script := `f="${CLAUDE_CONFIG_DIR:-$HOME/.claude}/settings.json"; [ -f "$f" ] || exit 3; date +%s && stat -c %Y "$f" && cat "$f"`
	code, out, err := c.engine.Exec(ctx, c.id, "", []string{"sh", "-c", script})
	now := time.Now()
	if err != nil {
		return agentCopy{}, err
	}
	if code == 3 {
		return agentCopy{}, nil
	}
	if code != 0 {
		return agentCopy{}, fmt.Errorf("reading the agent's %s in its container: exit %d: %s", k.name, code, strings.TrimSpace(out))
	}
	there, rest, _ := strings.Cut(out, "\n")
	first, rest, _ := strings.Cut(rest, "\n")
	thereNow, err1 := strconv.ParseInt(strings.TrimSpace(there), 10, 64)
	secs, err2 := strconv.ParseInt(strings.TrimSpace(first), 10, 64)
	if err1 != nil || err2 != nil {
		return agentCopy{}, fmt.Errorf("reading the agent's %s in its container: %q and %q aren't times", k.name, there, first)
	}
	age := time.Duration(thereNow-secs) * time.Second
	return agentCopy{data: []byte(rest), at: now.Add(-age), there: true}, nil
}

func (a *App) settingsOnRemEnv(h core.RemEnv, cfg string, k backKind) backSource {
	return backSource{where: remEnvBackWhere(h.Name, cfg, k), kind: k, read: func(ctx context.Context) (agentCopy, error) {
		api, release, err := a.remEnvAPI(h)
		if err != nil {
			return agentCopy{}, err
		}
		defer release()
		return readRemEnvCopy(ctx, api, path.Join(cfg, k.file))
	}}
}

func remEnvBackWhere(place, cfg string, k backKind) string {
	return "remenv:" + place + ":" + path.Join(cfg, k.file)
}

func readRemEnvCopy(ctx context.Context, api remenv.API, p string) (agentCopy, error) {
	fi, err := api.StatFile(ctx, p, false)
	if errors.Is(err, fs.ErrNotExist) {
		return agentCopy{}, nil
	}
	if err != nil {
		return agentCopy{}, err
	}
	if !fi.Mode.IsRegular() {
		return agentCopy{}, nil
	}
	b, err := api.ReadFile(ctx, p)
	if errors.Is(err, fs.ErrNotExist) {
		return agentCopy{}, nil
	}
	if err != nil {
		return agentCopy{}, err
	}
	return agentCopy{data: b, at: fi.ModTime, there: true}, nil
}

func (a *App) watchSettings(pane core.ID, src backSource) {
	if a.back.sources == nil {
		a.back.sources = map[core.ID]backSource{}
	}
	a.forgetLive(pane)
	a.back.sources[pane] = src
	if src.container != "" {
		if c, ok := a.sbx.containers[src.container]; ok && c.id == src.containerID {
			a.back.liveMu.Lock()
			if a.back.live == nil {
				a.back.live = map[string]map[core.ID]sandboxContainer{}
			}
			if a.back.live[src.where] == nil {
				a.back.live[src.where] = map[core.ID]sandboxContainer{}
			}
			a.back.live[src.where][pane] = c
			a.back.liveMu.Unlock()
		}
	}
	a.lookAtMacSettingsAlways()
}

func (a *App) forgetSettings(pane core.ID) {
	a.forgetLive(pane)
	delete(a.back.sources, pane)
}

func (a *App) forgetLive(pane core.ID) {
	src, ok := a.back.sources[pane]
	if !ok || src.container == "" {
		return
	}
	a.back.liveMu.Lock()
	delete(a.back.live[src.where], pane)
	if len(a.back.live[src.where]) == 0 {
		delete(a.back.live, src.where)
	}
	a.back.liveMu.Unlock()
}

func (a *App) takeBackShared(ctx context.Context, where string, k backKind) {
	a.back.liveMu.Lock()
	var pane core.ID
	var c sandboxContainer
	for p, cc := range a.back.live[where] {
		pane, c = p, cc
		break
	}
	a.back.liveMu.Unlock()
	if c.id == "" {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	src := backSource{where: where, kind: k, read: func(ctx context.Context) (agentCopy, error) { return readContainerCopy(ctx, c, k) }}
	a.takeBackNow(ctx, pane, src)
}

func (a *App) settingsHeard(ev agent.Event) {
	switch ev.Hook {
	case agent.HookStop, agent.HookSessionEnd, agent.HookUserPromptSubmit, agent.HookSessionStart:
	default:
		return
	}
	a.takeBackSoon(ev.PaneID)
}

func (a *App) takeBackSoon(pane core.ID) {
	src, ok := a.back.sources[pane]
	if !ok {
		return
	}
	src = src.withContainer(a.sbx.containers[src.container])
	if a.back.running[pane] {
		if a.back.again == nil {
			a.back.again = map[core.ID]bool{}
		}
		a.back.again[pane] = true
		return
	}
	if a.back.running == nil {
		a.back.running = map[core.ID]bool{}
	}
	a.back.running[pane] = true
	a.background(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		a.takeBackNow(ctx, pane, src)
		a.post(func() {
			delete(a.back.running, pane)
			if a.back.again[pane] {
				delete(a.back.again, pane)
				a.takeBackSoon(pane)
			}
		})
	})
}

func (a *App) takeBackNow(ctx context.Context, pane core.ID, src backSource) {
	c, err := src.read(ctx)
	if err == nil {
		var news offerNews
		news, err = a.takeSettingsBack(src.where, src.kind, pane, "", c)
		a.tellOffer(news)
	}
	if err != nil {
		log.Printf("settings an agent set: %s of tab %s stays as it is: %v", src.kind.name, pane, err)
	}
}

func (a *App) beforeGivingSettings(s *sandboxStart, file string, k backKind) (gave func()) {
	if s.kind != sandbox.KindAgent || s.sb.Home == core.HomeNone {
		return func() {}
	}
	src := a.settingsFromFile(file, k)
	a.takeBackNow(context.Background(), s.paneID, src)
	return func() {
		if c, err := a.readCopyFile(file); err == nil && c.there {
			data := a.withOffered(src.where, k, c.data)
			if string(data) != string(c.data) {
				if err := writeAtomic(a.Files, file, data, 0o600); err != nil {
					log.Printf("settings an agent set: keeping them in %s: %v", file, err)
					data = c.data
				}
			}
			a.gaveSettings(src.where, k, data)
		}
		pane := s.paneID
		a.post(func() { a.watchSettings(pane, src) })
	}
}

func containerBackWhere(s *sandboxStart) string {
	if s.sb.Home == core.HomeShared {
		return "shared:" + s.engineName
	}
	return "home:" + s.engineName + ":" + string(s.sp.ID)
}

func (a *App) watchSandboxSettings(s *sandboxStart, id string) {
	if s.kind != sandbox.KindAgent || s.sb.Home == core.HomeNone || !sandbox.ClaudeAgent(s.agentKind()) {
		return
	}
	a.watchSettings(s.paneID, settingsInContainer(s.paneID, id, containerBackWhere(s), claudeBack))
}
