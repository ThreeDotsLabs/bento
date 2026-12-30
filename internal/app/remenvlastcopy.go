package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
)

func (a *App) lastCopiesOn(h core.RemEnv) []remEnvCopy {
	seen := map[remEnvCopy]bool{}
	var out []remEnvCopy
	add := func(c remEnvCopy) {
		key := c
		key.volume = ""
		if !seen[key] {
			seen[key] = true
			out = append(out, c)
		}
	}
	for _, c := range a.remEnvCopiesOn(h.ID) {
		add(c)
	}
	var there []core.Worktree
	for _, sp := range a.State.Spaces {
		for _, w := range sp.Worktrees {
			if w.RemEnv == h.ID {
				there = append(there, w)
			}
		}
	}
	for _, r := range a.State.Removed {
		if r.Worktree.RemEnv == h.ID {
			there = append(there, r.Worktree)
		}
	}
	home, herr := a.macClaudeHome()
	tree := a.remEnvCodexTree(h.ID)
	for _, w := range there {
		cfg := path.Join(h.Facts.Home, remenv.AgentsRoot, w.AgentFolder())
		remote := a.State.WorktreePlace(w).FolderThere(w.Path)
		claude := remEnvCopy{remEnv: h.ID, cfg: cfg, folder: sandbox.ProjectDirName(remote), volume: w.AgentFolder()}
		if herr == nil {
			claude.mac = filepath.Join(home, "projects", sandbox.ProjectDirName(w.Path))
		}
		add(claude)
		codex := remEnvCopy{remEnv: h.ID, cfg: cfg, folder: "codex", codex: true, volume: w.AgentFolder()}
		if tree != "" {
			codex.mac = filepath.Join(tree, w.AgentFolder(), "sessions")
		}
		add(codex)
		oc := remEnvCopy{remEnv: h.ID, cfg: cfg, folder: "opencode", opencode: true, volume: w.AgentFolder()}
		if a.RemEnvConversationsDir != "" {
			oc.mac = filepath.Join(a.RemEnvConversationsDir, string(h.ID), "opencode", w.AgentFolder())
		}
		add(oc)
	}
	return out
}

func (a *App) machineCopies(ctx context.Context, h core.RemEnv, have []remEnvCopy) (out []remEnvCopy, fell int, err error) {
	fell = -1
	api, release, err := a.remEnvAPIAsked(h)
	if err != nil {
		return nil, fell, err
	}
	defer release()
	root := path.Join(h.Facts.Home, remenv.AgentsRoot)
	known := map[string]remEnvCopy{}
	for _, c := range have {
		if c.codex || c.opencode || c.whole {
			continue
		}
		known[cmp.Or(c.volume, path.Base(c.cfg))] = c
	}
	base := ""
	if a.RemEnvConversationsDir != "" {
		base = filepath.Join(a.RemEnvConversationsDir, string(h.ID))
	}
	names, err := api.AgentConfigs(ctx)
	if errors.Is(err, remenv.ErrNoAgentConfigs) {
		names, err = nil, nil
		for n := range known {
			names = append(names, n)
		}
		slices.Sort(names)
		fell = len(names)
		for _, n := range names {
			if _, err = api.AgentConfig(ctx, n); err != nil {
				break
			}
		}
	}
	if err != nil {
		return nil, fell, err
	}
	for _, name := range names {
		cfg := path.Join(root, name)
		k, isKnown := known[name]
		projects, err := api.ListDir(ctx, path.Join(cfg, "projects"))
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, fell, err
		}
		for _, p := range projects {
			if !p.Mode.IsDir() || isKnown && p.Name == k.folder {
				continue
			}
			c := remEnvCopy{remEnv: h.ID, whole: true, src: path.Join(cfg, "projects", p.Name), volume: name}
			switch {
			case isKnown && k.mac != "" && strings.HasPrefix(p.Name, k.folder):
				c.mac = k.mac + strings.TrimPrefix(p.Name, k.folder)
			case base != "":
				c.mac = filepath.Join(base, "claude", name, "projects", p.Name)
			}
			out = append(out, c)
		}
		if isKnown {
			continue
		}
		for _, hz := range []struct{ harness, sub string }{{"codex", "codex/sessions"}, {"opencode", "opencode/data"}} {
			c := remEnvCopy{remEnv: h.ID, whole: true, src: path.Join(cfg, hz.sub), volume: name}
			if base != "" {
				c.mac = filepath.Join(base, hz.harness, name)
			}
			out = append(out, c)
		}
	}
	return out, fell, nil
}

type lastExport struct {
	exp    agent.ConversationExporter
	mirror string
}

func (a *App) opencodeExportsOn(h core.RemEnv) []lastExport {
	var out []lastExport
	for paneID, s := range a.sessions.each() {
		_, wt, _, ok := a.State.Pane(paneID)
		if !ok || wt.RemEnv != h.ID || s == nil {
			continue
		}
		if exp, ok := s.codex.(agent.ConversationExporter); ok {
			dir, _ := a.mirrorDir(paneID)
			out = append(out, lastExport{exp: exp, mirror: dir})
		}
	}
	return out
}

func (a *App) exportOpencodeLast(ctx context.Context, h core.RemEnv, exps []lastExport) {
	if a.RemEnvConversationsDir == "" {
		return
	}
	dir := filepath.Join(a.RemEnvConversationsDir, string(h.ID))
	for _, e := range exps {
		ectx, cancel := context.WithTimeout(ctx, time.Minute)
		data, err := e.exp.ExportConversation(ectx)
		if err == nil {
			err = a.keepRemEnvExport(dir, data)
		}
		if err == nil && a.MirrorConversation != nil && e.mirror != "" {
			if _, merr := a.MirrorConversation(ectx, a.opencodeMacLaunch(), data, e.mirror); merr != nil {
				slog.Info("mirroring a remote environment's last conversation on this Mac", "host", h.ID, "err", merr)
			}
		}
		cancel()
		if err != nil {
			slog.Warn("exporting OpenCode's conversation before its server goes", "host", h.ID, "err", err)
		}
	}
}

type notCopied struct {
	files []core.NotCopiedFile
	why   string
}

type thereFile struct {
	path string
	fi   remenv.FileInfo
}

func (a *App) lastCopy(ctx context.Context, h core.RemEnv, c remEnvCopy) (notCopied, error) {
	c.byTheBytes = true
	if c.volume != "" {
		api, release, err := a.remEnvAPIAsked(h)
		if err != nil {
			return notCopied{}, err
		}
		c.cfg, err = api.AgentConfig(ctx, c.volume)
		release()
		if err != nil {
			return notCopied{}, err
		}
	}
	src, project := c.source()
	api, release, err := a.remEnvAPIAsked(h)
	if err != nil {
		return notCopied{}, err
	}
	defer release()
	var left notCopied
	leave := func(files []thereFile, why string) {
		for _, f := range files {
			left.add(project, src, f, cmp.Or(why, skippedWhy(f.fi), whyNotItsKind(c)))
		}
	}
	var m *macFolder
	if c.mac != "" {
		if m, err = openMacFolder(a.Files, filepath.Dir(c.mac)); err != nil {
			return notCopied{}, err
		}
		defer m.Close()
	}
	if c.whole && c.mac != "" {
		skipped, err := a.mergeTreeFromRemEnv(ctx, api, m, src, c.mac, h.Name)
		if err != nil {
			return notCopied{}, err
		}
		leave(skipped, "")
		return left, nil
	}
	if c.mac == "" {
		files, err := filesUnder(ctx, api, src)
		if err != nil {
			return notCopied{}, err
		}
		leave(files, whyNoFolder(c.harness()))
		return left, nil
	}
	switch {
	case c.opencode:
		skipped, err := a.mergeTreeFromRemEnv(ctx, api, m, src, c.mac, h.Name)
		if err != nil {
			return notCopied{}, err
		}
		leave(skipped, "")
		return left, nil
	case c.codex:
		capWhy := ""
		if err := a.copyRemEnvConversations(ctx, h, c); err != nil {
			var capped copyCapped
			if !errors.As(err, &capped) {
				return notCopied{}, err
			}
			capWhy = whyCapped(capped)
			left.why = capWhy
		}
		files, err := filesUnder(ctx, api, src)
		if err != nil {
			return notCopied{}, err
		}
		for _, f := range files {
			rel := strings.TrimPrefix(f.path, src+"/")
			if st, err := m.Lstat(filepath.Join(c.mac, filepath.FromSlash(rel))); err == nil && st.Mode().IsRegular() {
				continue
			}
			left.add(project, src, f, cmp.Or(skippedWhy(f.fi), capWhy, whyNotItsKind(c)))
		}
		return left, nil
	}
	if err := a.copyRemEnvConversations(ctx, h, c); err != nil {
		var capped copyCapped
		if !errors.As(err, &capped) {
			return notCopied{}, err
		}
		files, ferr := filesUnder(ctx, api, src)
		if ferr != nil {
			return notCopied{}, ferr
		}
		leave(files, whyCapped(capped))
		return left, nil
	}
	list, err := api.ListDir(ctx, src)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return notCopied{}, err
	}
	for _, fi := range list {
		p := path.Join(src, fi.Name)
		switch {
		case fi.Mode.IsRegular() && path.Ext(fi.Name) == ".jsonl":
			if !remEnvFileName.MatchString(fi.Name) || fi.Size > maxCopiedFile {
				left.add(project, src, thereFile{p, fi}, skippedWhy(fi))
			}
		case fi.Mode.IsDir() && remEnvFileName.MatchString(fi.Name):
			skipped, err := a.mergeTreeFromRemEnv(ctx, api, m, p, filepath.Join(c.mac, fi.Name), h.Name)
			if err != nil {
				return notCopied{}, err
			}
			leave(skipped, "")
		case fi.Mode.IsRegular():
		default:
			left.add(project, src, thereFile{p, fi}, skippedWhy(fi))
		}
	}
	return left, nil
}

func (c remEnvCopy) source() (src, project string) {
	switch {
	case c.whole:
		return c.src, path.Base(c.src)
	case c.codex:
		return path.Join(c.cfg, "codex", "sessions"), "Codex"
	case c.opencode:
		return path.Join(c.cfg, "opencode", "data"), "OpenCode"
	}
	return path.Join(c.cfg, "projects", c.folder), c.folder
}

func (c remEnvCopy) harness() string {
	switch {
	case c.codex:
		return "Codex"
	case c.opencode:
		return "OpenCode"
	}
	return "Claude Code"
}

func (n *notCopied) add(project, src string, f thereFile, why string) {
	n.files = append(n.files, core.NotCopiedFile{
		Project: project, Name: strings.TrimPrefix(f.path, src+"/"), Path: f.path,
		Size: f.fi.Size, Written: f.fi.ModTime, Why: why,
	})
	if n.why == "" {
		n.why = why
	}
}

func (a *App) mergeTreeFromRemEnv(ctx context.Context, api remoteFiles, m *macFolder, dir, mac, from string) ([]thereFile, error) {
	list, err := api.ListDir(ctx, dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	heardFrom(ctx)
	var skipped []thereFile
	for _, fi := range list {
		p := path.Join(dir, fi.Name)
		switch {
		case !remEnvFileName.MatchString(fi.Name):
			skipped = append(skipped, thereFile{p, fi})
		case fi.Mode.IsDir():
			more, err := a.mergeTreeFromRemEnv(ctx, api, m, p, filepath.Join(mac, fi.Name), from)
			if err != nil {
				return nil, err
			}
			skipped = append(skipped, more...)
		case !fi.Mode.IsRegular() || fi.Size > maxCopiedFile:
			skipped = append(skipped, thereFile{p, fi})
		default:
			data, err := readRemote(ctx, api, p)
			if err != nil {
				return nil, err
			}
			if err := m.MkdirAll(mac); err != nil {
				return nil, err
			}
			if err := addMemoryFile(m, mac, fi.Name, from, data); err != nil {
				return nil, err
			}
			copiedTo(ctx, p, filepath.Join(mac, fi.Name))
		}
	}
	return skipped, nil
}

func filesUnder(ctx context.Context, api remoteFiles, dir string) ([]thereFile, error) {
	list, err := api.ListDir(ctx, dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	heardFrom(ctx)
	var out []thereFile
	for _, fi := range list {
		p := path.Join(dir, fi.Name)
		if fi.Mode.IsDir() {
			more, err := filesUnder(ctx, api, p)
			if err != nil {
				return nil, err
			}
			out = append(out, more...)
			continue
		}
		out = append(out, thereFile{p, fi})
	}
	return out, nil
}

func leftWords(place string, n int, why string) string {
	them := "them"
	if n == 1 {
		them = "it"
	}
	return fmt.Sprintf("%s only on %s, in ~/%s: bento couldn't copy %s (%s)",
		plural(n, "conversation stays", "conversations stay"), place, remenv.AgentsRoot, them, strings.TrimSuffix(why, "."))
}
