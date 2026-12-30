package agent

import (
	"bufio"
	"encoding/json"
	"io"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
)

type FolderHistory interface {
	RanFolders(FolderReading) []core.RanFolder
}

type FolderReading struct {
	Files files.FS
	Query func(db, query string) ([]byte, error)
}

func openHistory(fsys files.FS, dir string) (files.Root, error) {
	real, err := fsys.EvalSymlinks(dir)
	if err != nil {
		return nil, err
	}
	return files.OpenFenced(fsys, real)
}

const (
	folderReadMost = 200
	folderHeadMost = 512 << 10
)

func RanFolders(r FolderReading) []core.RanFolder {
	var out []core.RanFolder
	for _, kind := range core.BuiltInAgents {
		if h, ok := ProviderFor(kind).(FolderHistory); ok {
			out = append(out, h.RanFolders(r)...)
		}
	}
	return out
}

func (claudeProvider) RanFolders(r FolderReading) []core.RanFolder {
	dir := r.Files.Getenv("CLAUDE_CONFIG_DIR")
	if dir == "" {
		home, err := r.Files.UserHomeDir()
		if err != nil {
			return nil
		}
		dir = filepath.Join(home, ".claude")
	}
	root, err := openHistory(r.Files, filepath.Join(dir, "projects"))
	if err != nil {
		return nil
	}
	defer root.Close()
	var out []core.RanFolder
	for _, session := range newestSessions(root) {
		if cwd := headField(root, session.name, func(line []byte) string {
			var l struct {
				Cwd string `json:"cwd"`
			}
			if json.Unmarshal(line, &l) != nil {
				return ""
			}
			return l.Cwd
		}); cwd != "" {
			out = append(out, core.RanFolder{Path: cwd, Agent: core.AgentClaude, At: session.at})
		}
	}
	return out
}

func (codexProvider) RanFolders(r FolderReading) []core.RanFolder {
	home := CodexHome(r.Files)
	if home == "" {
		return nil
	}
	root, err := openHistory(r.Files, filepath.Join(home, "sessions"))
	if err != nil {
		return nil
	}
	defer root.Close()
	var out []core.RanFolder
	read := 0
	walkNewest(root, ".", 3, func(file string, at time.Time) bool {
		if !strings.HasSuffix(file, ".jsonl") {
			return true
		}
		read++
		if cwd := headField(root, file, func(line []byte) string {
			var l struct {
				Payload struct {
					Cwd string `json:"cwd"`
				} `json:"payload"`
			}
			if json.Unmarshal(line, &l) != nil {
				return ""
			}
			return l.Payload.Cwd
		}); cwd != "" {
			out = append(out, core.RanFolder{Path: cwd, Agent: core.AgentCodex, At: at})
		}
		return read < folderReadMost
	})
	return out
}

func (opencodeProvider) RanFolders(r FolderReading) []core.RanFolder {
	data := OpencodeDataDir(r.Files)
	if data == "" {
		return nil
	}
	root, err := openHistory(r.Files, data)
	if err != nil {
		return nil
	}
	defer root.Close()
	out := opencodeStoredProjects(root, filepath.Join("storage", "project"))
	if r.Query == nil {
		return out
	}
	if st, err := root.Lstat("opencode.db"); err != nil || !st.Mode().IsRegular() {
		return out
	}
	raw, err := r.Query(filepath.Join(data, "opencode.db"), "select worktree, max(time_updated, coalesce(time_active, 0)) as at from project order by at desc limit 200")
	if err != nil {
		return out
	}
	var rows []struct {
		Worktree string `json:"worktree"`
		At       int64  `json:"at"`
	}
	if json.Unmarshal(raw, &rows) != nil {
		return out
	}
	for _, row := range rows {
		out = append(out, core.RanFolder{Path: row.Worktree, Agent: core.AgentOpencode, At: time.UnixMilli(row.At)})
	}
	return out
}

func OpencodeDataDir(fsys files.FS) string {
	if xdg := fsys.Getenv("XDG_DATA_HOME"); xdg != "" {
		return filepath.Join(xdg, "opencode")
	}
	home, err := fsys.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".local", "share", "opencode")
}

func opencodeStoredProjects(root files.Root, dir string) []core.RanFolder {
	var out []core.RanFolder
	for _, e := range newestEntries(root, dir, func(e fs.DirEntry) bool { return strings.HasSuffix(e.Name(), ".json") }) {
		f, err := files.OpenPlain(root, filepath.Join(dir, e.name))
		if err != nil {
			continue
		}
		raw, err := files.ReadAllMax(f, e.name, folderHeadMost)
		f.Close()
		if err != nil {
			continue
		}
		var p struct {
			Worktree string `json:"worktree"`
			Time     struct {
				Updated int64 `json:"updated"`
			} `json:"time"`
		}
		if json.Unmarshal(raw, &p) != nil || p.Worktree == "" {
			continue
		}
		at := e.at
		if p.Time.Updated > 0 {
			at = time.UnixMilli(p.Time.Updated)
		}
		out = append(out, core.RanFolder{Path: p.Worktree, Agent: core.AgentOpencode, At: at})
	}
	return out
}

type dated struct {
	name string
	at   time.Time
}

func newestEntries(root files.Root, dir string, keep func(fs.DirEntry) bool) []dated {
	return newest(datedEntries(root, dir, keep))
}

func newest(list []dated) []dated {
	slices.SortStableFunc(list, func(a, b dated) int { return b.at.Compare(a.at) })
	return list[:min(len(list), folderReadMost)]
}

func newestSessions(root files.Root) []dated {
	entries, err := files.ReadDirIn(root, ".")
	if err != nil {
		return nil
	}
	var out []dated
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		var last dated
		for _, s := range datedEntries(root, e.Name(), func(e fs.DirEntry) bool {
			return e.Type().IsRegular() && strings.HasSuffix(e.Name(), ".jsonl")
		}) {
			if last.name == "" || s.at.After(last.at) {
				last = dated{name: filepath.Join(e.Name(), s.name), at: s.at}
			}
		}
		if last.name != "" {
			out = append(out, last)
		}
	}
	return newest(out)
}

func datedEntries(root files.Root, dir string, keep func(fs.DirEntry) bool) []dated {
	entries, err := files.ReadDirIn(root, dir)
	if err != nil {
		return nil
	}
	var out []dated
	for _, e := range entries {
		if !keep(e) {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		out = append(out, dated{name: e.Name(), at: info.ModTime()})
	}
	return out
}

func walkNewest(root files.Root, dir string, depth int, fn func(file string, at time.Time) bool) bool {
	if depth == 0 {
		for _, e := range newestEntries(root, dir, func(e fs.DirEntry) bool { return e.Type().IsRegular() }) {
			if !fn(filepath.Join(dir, e.name), e.at) {
				return false
			}
		}
		return true
	}
	entries, err := files.ReadDirIn(root, dir)
	if err != nil {
		return true
	}
	var names []string
	for _, e := range entries {
		if e.IsDir() {
			names = append(names, e.Name())
		}
	}
	slices.Sort(names)
	slices.Reverse(names)
	for _, n := range names {
		if !walkNewest(root, filepath.Join(dir, n), depth-1, fn) {
			return false
		}
	}
	return true
}

func headField(root files.Root, file string, field func(line []byte) string) string {
	f, err := files.OpenPlain(root, file)
	if err != nil {
		return ""
	}
	defer f.Close()
	lines := bufio.NewScanner(io.LimitReader(f, folderHeadMost))
	lines.Buffer(make([]byte, 0, 64<<10), folderHeadMost)
	for n := 0; n < 20 && lines.Scan(); n++ {
		if p := field(lines.Bytes()); filepath.IsAbs(p) {
			return p
		}
	}
	return ""
}
