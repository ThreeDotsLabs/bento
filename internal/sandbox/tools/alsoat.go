package tools

import (
	"path"
	"sort"
	"strings"
)

func At(store, name string, lock Lock) (string, bool) {
	e := lock[name]
	t, ok := ToolIn(lock, name)
	if !ok || e.Version == "" {
		return "", false
	}
	dir := t.InstallDir(store, e.Version)
	if e.Own != nil {
		if e.Own.BinPath != "" {
			dir = path.Join(dir, e.Own.BinPath)
		}
		if e.Own.Bin != "" {
			return path.Join(dir, e.Own.Bin), true
		}
		return dir, true
	}
	bins := t.Bins
	if len(bins) == 0 {
		bins = []string{"bin"}
	}
	return path.Join(dir, BinAt(bins[0], e.Version)), true
}

type Link struct {
	Tool, Path, Target string
}

func Links(store string, lock Lock) []Link {
	var out []Link
	for _, name := range lock.Names() {
		e := lock[name]
		if e.Own == nil || e.Own.AlsoAt == "" {
			continue
		}
		t, ok := ToolOf(name, e)
		if !ok {
			continue
		}
		target := t.InstallDir(store, e.Version)
		switch {
		case e.Own.Bin != "":
			target, _ = At(store, name, lock)
		case strings.Contains(e.Own.BinPath, "/"):
			target = path.Join(target, strings.SplitN(e.Own.BinPath, "/", 2)[0])
		}
		out = append(out, Link{Tool: name, Path: e.Own.AlsoAt, Target: target})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out
}
