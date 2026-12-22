package app

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/concierge"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
)

func (a *App) conciergeProjectRead(ctx context.Context, caller concierge.Caller, tool string, raw json.RawMessage) (any, error) {
	var in struct {
		Space  string `json:"space"`
		Folder string `json:"folder"`
		Path   string `json:"path"`
		Start  int    `json:"start_line"`
		Count  int    `json:"line_count"`
		Query  string `json:"query"`
		Glob   string `json:"glob"`
	}
	if err := decode(raw, &in); err != nil {
		return nil, err
	}
	var root, session string
	var ask, granted bool
	var refused error
	if err := a.onLoop(ctx, func() {
		session = a.State.Concierge.SessionID
		root, ask, granted, refused = a.projectReadRoot(caller, tool, raw, in.Space, in.Folder, false)
	}); err != nil {
		return nil, err
	}
	if ask {
		if ok, why := a.askProjectRead(ctx, agent.MCPCall{Server: "bento", Tool: tool, Input: raw, SessionID: session}, root); !ok {
			return nil, noAccess(errors.New(why))
		}
		if err := a.onLoop(ctx, func() {
			root, _, granted, refused = a.projectReadRoot(caller, tool, raw, in.Space, in.Folder, true)
		}); err != nil {
			return nil, err
		}
	}
	if refused != nil {
		return nil, refused
	}
	resolved, err := a.Files.EvalSymlinks(root)
	if err != nil {
		return nil, err
	}
	if tool == "read_project_file" {
		if granted && looksLikeKeyIn(a.Files, resolved, in.Path) {
			return nil, noAccess(fmt.Errorf("%s looks like a key or a sign-in by its name: such files stay closed in a folder the user let you read, as its card said; go on without it and tell the user you didn't open it", in.Path))
		}
		f, err := openProjectFile(a.Files, resolved, in.Path)
		if err != nil {
			return nil, err
		}
		defer f.Close()
		info, err := f.Stat()
		if err != nil {
			return nil, err
		}
		if !info.Mode().IsRegular() {
			return nil, errors.New("only regular text files can be read")
		}
		if info.Size() > 2<<20 {
			return nil, errors.New("file exceeds the 2 MiB text-read limit")
		}
		start, count := max(1, in.Start), in.Count
		if count == 0 {
			count = 200
		}
		if count < 1 || count > 1000 {
			return nil, errors.New("line_count must be between 1 and 1000")
		}
		scan := bufio.NewScanner(io.LimitReader(f, 2<<20))
		scan.Buffer(make([]byte, 4096), 2<<20)
		var lines []string
		line := 0
		for scan.Scan() {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			line++
			if line < start {
				continue
			}
			if !utf8.Valid(scan.Bytes()) || strings.ContainsRune(scan.Text(), 0) {
				return nil, errors.New("file is not UTF-8 text")
			}
			if len(lines) >= count {
				return map[string]any{"path": in.Path, "lines": lines, "truncated": true}, nil
			}
			lines = append(lines, fmt.Sprintf("%d: %s", line, scan.Text()))
		}
		return map[string]any{"path": in.Path, "lines": lines, "truncated": false}, scan.Err()
	}
	return searchProjectText(a.Files, ctx, resolved, in.Path, in.Query, in.Glob, granted)
}

func (a *App) projectReadRoot(caller concierge.Caller, tool string, raw json.RawMessage, space, folder string, asked bool) (root string, ask, granted bool, err error) {
	files := a.State.Settings.Concierge.Files
	throughBento := a.State.ConciergeKind().ConciergeReadsThroughBento()
	if !caller.Agent() && strings.TrimSpace(folder) != "" {
		if files == core.FilesOff {
			return "", false, false, turnedOff(errors.New(projectFilesOff))
		}
		root, sp, err := a.folderReadRoot(folder)
		if err != nil || sp.ID == "" {
			return root, false, err == nil, err
		}
		space = string(sp.ID)
	}
	if caller.Agent() {
		return "", false, false, noAccess(errors.New(projectFilesOff))
	}
	if files == core.FilesOff {
		return "", false, false, turnedOff(errors.New(projectFilesOff))
	}
	sp, err := a.findSpace(a.scopeOf(caller.ID), space)
	if err != nil {
		return "", false, false, err
	}
	if !throughBento && a.conciergeReachesSpace(sp) {
		return "", false, false, noAccess(errors.New("read a space's files with your own Read, Grep and Glob; read_project_file reads a folder that is no space yet (folder), and a space added after your start"))
	}
	root = expandPath(a.Files, sp.Path)
	perm := a.State.PermBook().Resolve(core.PermissionCall{Caller: core.CallerConcierge, SpaceID: sp.ID, Server: "bento", Tool: tool, Mark: core.MarkUnknown})
	if perm.Off() {
		return "", false, false, turnedOff(errors.New(projectReadsOff(perm, sp.Name)))
	}
	if files != core.FilesAsk {
		return root, false, false, nil
	}
	key := conciergeFilePermitKey(a.State.Concierge.SessionID, tool, raw)
	if perm.Runs() {
		delete(a.conc.filePermits, key)
		return root, false, false, nil
	}
	if a.conc.filePermits[key] < 1 {
		if !throughBento && !asked {
			return string(sp.ID), true, false, nil
		}
		return "", false, false, noAccess(errors.New("this project read needs approval in bento; no file was read"))
	}
	a.conc.filePermits[key]--
	return root, false, false, nil
}

const projectFilesOff = "the Concierge cannot read project files; Settings › Concierge › Project files"

func (a *App) conciergeReachesSpace(sp core.Space) bool {
	return slices.Contains(a.conc.reach, expandPath(a.Files, sp.Path))
}

func openProjectFile(fsys files.FS, root, name string) (files.File, error) {
	if name == "" || filepath.IsAbs(name) {
		return nil, errors.New("use a relative path within the repository")
	}
	dir, err := fsys.OpenRoot(root)
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	return dir.Open(name)
}

func looksLikeKeyIn(fsys files.FS, root, name string) bool {
	if core.LooksLikeKey(name) {
		return true
	}
	real, err := fsys.EvalSymlinks(filepath.Join(root, name))
	return err == nil && core.LooksLikeKey(real)
}

const skippedNamed = 20

func skippedKeys(paths []string) string {
	named, more := paths, ""
	if len(named) > skippedNamed {
		named, more = named[:skippedNamed], fmt.Sprintf(" and %d more", len(paths)-skippedNamed)
	}
	return plural(len(paths), "file looks", "files look") + " like a key or a sign-in by name and stayed closed: " + strings.Join(named, ", ") + more
}

func searchProjectText(fsys files.FS, ctx context.Context, root, folder, query, glob string, keysClosed bool) (any, error) {
	var re *regexp.Regexp
	var err error
	start := "."
	if folder = filepath.ToSlash(folder); folder != "" && folder != "." {
		if filepath.IsAbs(folder) || strings.HasPrefix(folder, "/") {
			return nil, errors.New("path is a folder inside the space, relative to it: use a relative path within the repository")
		}
		folder = strings.TrimRight(folder, "/")
		if folder == ".." || strings.HasPrefix(folder, "../") || strings.Contains(folder, "/../") || strings.HasSuffix(folder, "/..") {
			return nil, errors.New("path is a folder inside the space: use a relative path within the repository")
		}
		start = filepath.ToSlash(filepath.Clean(folder))
	}
	if query != "" {
		re, err = regexp.Compile(query)
		if err != nil {
			return nil, err
		}
	}
	if glob != "" {
		if _, err := filepath.Match(glob, ""); err != nil {
			return nil, err
		}
	}
	var matches, skipped []string
	visited, truncated := 0, false
	dir, err := fsys.OpenRoot(root)
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	if start != "." {
		info, err := fs.Stat(dir.FS(), start)
		if err != nil || !info.IsDir() {
			return nil, fmt.Errorf("%s is no folder of the space", start)
		}
	}
	err = fs.WalkDir(dir.FS(), start, func(path string, entry fs.DirEntry, walkErr error) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if walkErr != nil {
			return walkErr
		}
		visited++
		if visited > 20000 || len(matches) >= 200 {
			truncated = true
			return fs.SkipAll
		}
		if entry.IsDir() {
			if path != "." && (entry.Name() == ".git" || entry.Name() == "node_modules") {
				return fs.SkipDir
			}
			return nil
		}
		if !entry.Type().IsRegular() {
			return nil
		}
		if glob != "" {
			ok, _ := filepath.Match(glob, entry.Name())
			if !ok {
				return nil
			}
		}
		if keysClosed && core.LooksLikeKey(entry.Name()) {
			skipped = append(skipped, filepath.ToSlash(path))
			return nil
		}
		rel := path
		if re == nil {
			matches = append(matches, filepath.ToSlash(rel))
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if info.Size() > 1<<20 {
			return nil
		}
		f, err := dir.Open(path)
		if err != nil {
			return err
		}
		defer f.Close()
		scan := bufio.NewScanner(io.LimitReader(f, 1<<20))
		scan.Buffer(make([]byte, 4096), 1<<20)
		line := 0
		for scan.Scan() {
			line++
			if !utf8.Valid(scan.Bytes()) || strings.ContainsRune(scan.Text(), 0) {
				break
			}
			if re.Match(scan.Bytes()) {
				matches = append(matches, fmt.Sprintf("%s:%d:%s", filepath.ToSlash(rel), line, scan.Text()))
			}
			if len(matches) >= 200 {
				truncated = true
				return fs.SkipAll
			}
		}
		return scan.Err()
	})
	out := map[string]any{"matches": matches, "truncated": truncated}
	if len(skipped) > 0 {
		out["skipped"] = skippedKeys(skipped)
	}
	return out, err
}

func projectReadsOff(perm core.Permission, space string) string {
	if perm.Level == core.LevelEverywhere {
		return "project reads are off in " + core.PermissionsPage("")
	}
	return "project reads are off in " + core.PermissionsPage(space)
}
