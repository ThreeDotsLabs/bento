package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
)

func remEnvSettings(settings []byte) string {
	var in map[string]json.RawMessage
	if json.Unmarshal([]byte(safeSettings(settings)), &in) != nil {
		return "{}"
	}
	out := map[string]json.RawMessage{}
	for _, k := range remenv.ClaudeSettingsKeys {
		if v, ok := in[k]; ok {
			out[k] = v
		}
	}
	b, _ := json.Marshal(out)
	return string(b)
}

var maxCopiedFile int64 = 512 << 20

var (
	maxCopiedTotal int64 = 1 << 30
	maxCopiedFiles       = 500
)

type copyCapped struct{ words, why string }

func (e copyCapped) Error() string { return e.words }

var remEnvFileName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,200}$`)

type remEnvCopy struct {
	remEnv     core.ID
	cfg        string
	folder     string
	mac        string
	codex      bool
	opencode   bool
	volume     string
	whole      bool
	src        string
	byTheBytes bool
}

func (a *App) copyRemEnvConversations(ctx context.Context, h core.RemEnv, c remEnvCopy) error {
	link := a.RemEnvs.Link
	if link == nil {
		return errors.New("no link to remote environments")
	}
	st := a.remEnvsState()
	st.copyMu.Lock()
	defer st.copyMu.Unlock()
	api, release, err := a.remEnvAPI(h)
	if err != nil {
		return err
	}
	defer release()
	b := &copyBudget{from: h.Name, byTheBytes: c.byTheBytes}
	if c.codex {
		return a.copyRemEnvCodex(ctx, api, c, b)
	}
	if err := b.count(a, c.mac); err != nil {
		return err
	}
	from := path.Join(c.cfg, "projects", c.folder)
	if err := a.copyRemEnvFolder(ctx, api, from, c.mac, b); err != nil {
		return err
	}
	return a.copySessionFolders(ctx, api, from, c.mac, b)
}

func (a *App) copySessionFolders(ctx context.Context, api remoteFiles, from, mac string, b *copyBudget) error {
	list, err := api.ListDir(ctx, from)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	heardFrom(ctx)
	for _, fi := range list {
		if !fi.Mode.IsDir() || !core.PlainSessionID(fi.Name) {
			continue
		}
		if err := a.mergeSessionTree(ctx, api, path.Join(from, fi.Name), filepath.Join(mac, fi.Name), b); err != nil {
			return err
		}
	}
	return nil
}

func (a *App) mergeSessionTree(ctx context.Context, api remoteFiles, dir, mac string, b *copyBudget) error {
	place := b.from
	list, err := api.ListDir(ctx, dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	heardFrom(ctx)
	for _, fi := range list {
		p, here := path.Join(dir, fi.Name), filepath.Join(mac, fi.Name)
		switch {
		case !remEnvFileName.MatchString(fi.Name):
		case fi.Mode.IsDir():
			if err := a.mergeSessionTree(ctx, api, p, here, b); err != nil {
				return err
			}
		case !fi.Mode.IsRegular() || fi.Size > maxCopiedFile:
		default:
			if st, err := a.Files.Lstat(here); err == nil && !st.Mode().IsRegular() {
				continue
			}
			if !b.byTheBytes && a.copySettled(p, fi, here) {
				continue
			}
			data, err := readRemote(ctx, api, p)
			if err != nil {
				return err
			}
			if err := a.Files.MkdirAll(mac, 0o700); err != nil {
				return err
			}
			have, err := a.Files.ReadFile(here)
			if err == nil && bytes.Equal(have, data) {
				a.settleCopy(p, fi, here)
				continue
			}
			if err == nil && bytes.HasPrefix(data, have) {
				if err := a.Files.WriteFile(here, data, 0o600); err != nil {
					return err
				}
				a.settleCopy(p, fi, here)
				continue
			}
			if err := a.addMemoryFile(mac, fi.Name, place, data); err != nil {
				return err
			}
			a.settleCopy(p, fi, here)
		}
	}
	return nil
}

type copyBudget struct {
	total      int64
	files      int
	from       string
	byTheBytes bool
}

func (b *copyBudget) count(a *App, dir string) error {
	es, err := a.Files.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	for _, e := range es {
		if info, err := e.Info(); err == nil && info.Mode().IsRegular() && strings.HasSuffix(e.Name(), ".jsonl") {
			b.total += info.Size()
			b.files++
		}
	}
	return nil
}

func (a *App) copyRemEnvCodex(ctx context.Context, api remenv.API, c remEnvCopy, b *copyBudget) error {
	root := path.Join(c.cfg, "codex", "sessions")
	level := func(dir string) ([]string, error) {
		list, err := api.ListDir(ctx, dir)
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		var out []string
		for _, fi := range list {
			if fi.Mode.IsDir() && codexDatePart.MatchString(fi.Name) {
				out = append(out, fi.Name)
			}
		}
		return out, nil
	}
	years, err := level(root)
	if err != nil {
		return err
	}
	var days [][3]string
	for _, y := range years {
		months, err := level(path.Join(root, y))
		if err != nil {
			return err
		}
		for _, m := range months {
			ds, err := level(path.Join(root, y, m))
			if err != nil {
				return err
			}
			for _, d := range ds {
				days = append(days, [3]string{y, m, d})
			}
		}
	}
	for _, d := range days {
		if err := b.count(a, filepath.Join(c.mac, d[0], d[1], d[2])); err != nil {
			return err
		}
	}
	for _, d := range days {
		if err := a.copyRemEnvFolder(ctx, api, path.Join(root, d[0], d[1], d[2]), filepath.Join(c.mac, d[0], d[1], d[2]), b); err != nil {
			return err
		}
	}
	return nil
}

var codexDatePart = regexp.MustCompile(`^[0-9]{2,4}$`)

func (a *App) copyRemEnvFolder(ctx context.Context, api remoteFiles, from, mac string, b *copyBudget) error {
	list, err := api.ListDir(ctx, from)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	heardFrom(ctx)
	if err := a.Files.MkdirAll(mac, 0o700); err != nil {
		return err
	}
	capped := func(what, why string) error {
		return copyCapped{words: "stopped at " + what + " on this Mac: what it writes there after isn't copied here", why: why}
	}
	for _, fi := range list {
		if !fi.Mode.IsRegular() || !strings.HasSuffix(fi.Name, ".jsonl") || !remEnvFileName.MatchString(fi.Name) || fi.Size > maxCopiedFile {
			continue
		}
		to := filepath.Join(mac, fi.Name)
		copiedTo(ctx, path.Join(from, fi.Name), to)
		if !b.byTheBytes && a.copySettled(path.Join(from, fi.Name), fi, to) {
			continue
		}
		have := int64(-1)
		if st, err := a.Files.Lstat(to); err == nil {
			if !st.Mode().IsRegular() {
				continue
			}
			have = st.Size()
		}
		if have < 0 {
			if b.files >= maxCopiedFiles {
				return capped(strconv.Itoa(maxCopiedFiles)+" conversations", whyOverCount())
			}
			have = 0
			b.files++
		}
		if have > 0 && fi.Size == have {
			if same, err := a.sameThere(ctx, api, path.Join(from, fi.Name), to); err != nil {
				return err
			} else if !same {
				if err := a.takeThereKeepMac(ctx, api, path.Join(from, fi.Name), to, b.from); err != nil {
					return err
				}
			}
			a.settleCopy(path.Join(from, fi.Name), fi, to)
			continue
		}
		if have > 0 && fi.Size != have {
			if apart, err := a.wentApart(ctx, api, path.Join(from, fi.Name), to, have, fi.Size); err != nil {
				return err
			} else if apart {
				if err := a.keepApart(ctx, api, path.Join(from, fi.Name), to, b.from); err != nil {
					return err
				}
				a.settleCopy(path.Join(from, fi.Name), fi, to)
				continue
			}
		}
		if fi.Size > have && b.total+fi.Size-have > maxCopiedTotal {
			return capped(remenv.MB(maxCopiedTotal), whyOverTotal())
		}
		if fi.Size > have {
			b.total += fi.Size - have
		}
		for have < fi.Size {
			data, total, err := api.ReadFileAt(ctx, path.Join(from, fi.Name), have)
			if err != nil {
				return err
			}
			heardFrom(ctx)
			if total < have {
				break
			}
			if len(data) == 0 {
				break
			}
			if err := appendTo(a, to, data); err != nil {
				return err
			}
			have += int64(len(data))
		}
		if have >= fi.Size {
			a.settleCopy(path.Join(from, fi.Name), fi, to)
		}
	}
	return nil
}

func appendTo(a *App, p string, b []byte) error {
	f, err := a.Files.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	_, werr := f.Write(b)
	if cerr := f.Close(); werr == nil {
		werr = cerr
	}
	return werr
}

func (a *App) remEnvCopyOf(paneID core.ID) (core.RemEnv, remEnvCopy, bool) {
	wt, ok := a.remEnvCopyWorktree(paneID)
	if !ok {
		return core.RemEnv{}, remEnvCopy{}, false
	}
	return a.remEnvCopyOfKind(paneID, wt, a.remEnvRanKind(paneID))
}

func (a *App) remEnvCopyWorktree(paneID core.ID) (core.Worktree, bool) {
	_, wt, _, ok := a.State.Pane(paneID)
	if !ok || wt.RemEnv == "" {
		return core.Worktree{}, false
	}
	return wt, true
}

func (a *App) remEnvCopyOfKnown(paneID core.ID) (core.RemEnv, remEnvCopy, bool) {
	wt, ok := a.remEnvCopyWorktree(paneID)
	if !ok {
		return core.RemEnv{}, remEnvCopy{}, false
	}
	kind, known := a.remEnvRanKindKnown(paneID)
	if !known {
		return core.RemEnv{}, remEnvCopy{}, false
	}
	return a.remEnvCopyOfKind(paneID, wt, kind)
}

func (a *App) remEnvCopyOfKind(paneID core.ID, wt core.Worktree, kind core.AgentKind) (core.RemEnv, remEnvCopy, bool) {
	cfg, known := a.remEnvsState().agentCfg[paneID]
	s := a.sessions.get(paneID)
	codex := s != nil && s.remEnvCodex || kind.Name() == string(core.AgentCodex)
	return a.remEnvCopyIn(wt, cfg, known, kind, codex)
}

func (a *App) remEnvCopyIn(wt core.Worktree, cfg string, known bool, kind core.AgentKind, codex bool) (core.RemEnv, remEnvCopy, bool) {
	h, ok := a.State.RemEnv(wt.RemEnv)
	if !ok {
		return core.RemEnv{}, remEnvCopy{}, false
	}
	if !known {
		if h.Facts.Home == "" || kind.Name() != string(core.AgentClaude) {
			return core.RemEnv{}, remEnvCopy{}, false
		}
		cfg = remenv.AgentConfigDir(h.Facts.Home, wt.AgentFolder())
	}
	_, remote, _ := remenv.SplitRemEnvPath(wt.Path)
	if codex {
		tree := a.remEnvCodexTree(h.ID)
		if tree == "" {
			return core.RemEnv{}, remEnvCopy{}, false
		}
		return h, remEnvCopy{remEnv: h.ID, cfg: cfg, folder: "codex", mac: filepath.Join(tree, wt.AgentFolder(), "sessions"), codex: true}, true
	}
	home, err := a.macClaudeHome()
	if err != nil {
		return core.RemEnv{}, remEnvCopy{}, false
	}
	return h, remEnvCopy{remEnv: h.ID, cfg: cfg, folder: sandbox.ProjectDirName(remote), mac: filepath.Join(home, "projects", sandbox.ProjectDirName(wt.Path))}, true
}

const copyEvery = 15 * time.Second

func (a *App) tickRemEnvCopies(now time.Time) {
	h := a.remEnvsState()
	if h.copying || now.Sub(h.copiedAt) < copyEvery || len(h.agentCfg) == 0 {
		return
	}
	type job struct {
		remEnv core.RemEnv
		c      remEnvCopy
	}
	var jobs []job
	for pane := range h.agentCfg {
		if remEnv, c, ok := a.remEnvCopyOfKnown(pane); ok {
			if r := h.chores[remEnv.ID]; r != nil && r.op == "remove-server" {
				continue
			}
			jobs = append(jobs, job{remEnv, c})
		}
	}
	h.copying, h.copiedAt = true, now
	a.background(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		for _, j := range jobs {
			err := a.copyRemEnvConversations(ctx, j.remEnv, j.c)
			var c copyCapped
			if errors.As(err, &c) {
				id, folder, words := j.remEnv.ID, j.c.folder, c.words
				a.post(func() { a.noteCopyCapped(id, folder, words) })
				continue
			}
			if err != nil {
				log.Printf("copying conversations from %s: %v", j.remEnv.Name, err)
			}
		}
		a.post(func() { h.copying = false })
	})
}

func (a *App) noteCopyCapped(remEnv core.ID, folder, words string) {
	h := a.remEnvsState()
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.capped == nil {
		h.capped = map[core.ID]map[string]string{}
	}
	if h.capped[remEnv] == nil {
		h.capped[remEnv] = map[string]string{}
	}
	h.capped[remEnv][folder] = words
}

func (a *App) RemEnvCopiesCapped(remEnv core.ID) map[string]string {
	h := a.remEnvsState()
	h.mu.Lock()
	defer h.mu.Unlock()
	return maps.Clone(h.capped[remEnv])
}

func (a *App) remEnvCopiesOn(remEnv core.ID) []remEnvCopy {
	var out []remEnvCopy
	for pane := range a.remEnvsState().agentCfg {
		if h, c, ok := a.remEnvCopyOf(pane); ok && h.ID == remEnv {
			out = append(out, c)
		}
	}
	return out
}
