package tools

import (
	"maps"
	"net/url"
	"sort"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

func (e Entry) Frozen() core.FrozenTool {
	ft := core.FrozenTool{For: e.Spec, Version: e.Version, Backend: e.Backend, Own: e.Own}
	if g := e.Graph; g != nil {
		ft.Graph = &core.FrozenGraph{Digest: g.Digest, Manifest: g.Manifest, Lock: g.Lock, Script: g.Script}
		for _, n := range g.Needs {
			ft.Graph.Needs = append(ft.Graph.Needs, core.FrozenNeed{Command: n.Command, Range: n.Range, For: n.For})
		}
	}
	if g := e.GoMod; g != nil {
		ft.GoMod = &core.FrozenGoMod{Module: g.Module, Sum: g.Sum, ModSum: g.ModSum, GoSum: g.GoSum, Go: g.Go}
	}
	if len(e.Files) > 0 {
		ft.Files = make(map[string]core.FrozenFile, len(e.Files))
		for p, f := range e.Files {
			ft.Files[string(p)] = core.FrozenFile{URL: f.URL, Checksum: f.Checksum}
		}
	}
	return ft
}

func FromFrozen(ft core.FrozenTool) Entry {
	e := Entry{Spec: ft.For, Version: ft.Version, Backend: ft.Backend, Own: ownOf(ft)}
	if g := ft.Graph; g != nil {
		e.Graph = &Graph{Digest: g.Digest, Manifest: g.Manifest, Lock: g.Lock, Script: g.Script}
		for _, n := range g.Needs {
			e.Graph.Needs = append(e.Graph.Needs, Need{Command: n.Command, Range: n.Range, For: n.For})
		}
	}
	if g := ft.GoMod; g != nil {
		e.GoMod = &GoMod{Module: g.Module, Sum: g.Sum, ModSum: g.ModSum, GoSum: g.GoSum, Go: g.Go}
	}
	if len(ft.Files) > 0 {
		e.Files = make(map[Platform]File, len(ft.Files))
		for p, f := range ft.Files {
			e.Files[Platform(p)] = File{URL: f.URL, Checksum: f.Checksum}
		}
	}
	return e
}

func SameTrust(a, b Entry) bool {
	if a.Backend != b.Backend {
		return false
	}
	for p, fa := range a.Files {
		fb, ok := b.Files[p]
		if !ok || fb.Checksum == "" || host(fa.URL) != host(fb.URL) {
			return false
		}
	}
	return true
}

func host(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return u.Hostname()
}

type Held struct {
	Tool, From, To string
	Why            string
}

type Moved struct {
	Tool, To string
	Was      core.FrozenTool
	By       string
}

func TeamMoved(before, after map[string]core.FrozenTool, wanted map[string]string) []Moved {
	var out []Moved
	for _, name := range sortedNames(wanted) {
		was, had := before[name]
		now, ok := after[name]
		if !had || !ok || now.For != wanted[name] || was.Version == now.Version && maps.EqualFunc(was.Files, now.Files, func(a, b core.FrozenFile) bool { return a == b }) {
			continue
		}
		if !SameTrust(FromFrozen(was), FromFrozen(now)) {
			continue
		}
		out = append(out, Moved{Tool: name, To: now.Version, Was: was})
	}
	return out
}

func Reconcile(lock Lock, frozen map[string]core.FrozenTool, wanted map[string]string, now time.Time) (Lock, []Held) {
	out := Lock{}
	var held []Held
	for _, name := range sortedNames(wanted) {
		spec := wanted[name]
		mine, had := lock[name]
		ft, ok := frozen[name]
		if !ok || ft.For != spec {
			if had && mine.Spec == spec {
				out[name] = mine
			}
			continue
		}
		next := FromFrozen(ft)
		switch {
		case had && mine.Spec == spec && mine.Version == next.Version && sameFiles(mine, next):
			next.Resolved, next.Checked, next.Newer, next.Rebuilt, next.Coming = mine.Resolved, mine.Checked, mine.Newer, mine.Rebuilt, mine.Coming
		case had && mine.Spec == spec && mine.Version != "" && !SameTrust(mine, next):
			held = append(held, Held{Tool: name, From: mine.Version, To: next.Version, Why: trustWhy(mine, next)})
			out[name] = mine
			continue
		default:
			next.Resolved, next.Checked = now, now
		}
		out[name] = next
	}
	return out, held
}

func trustWhy(a, b Entry) string {
	if a.Backend != b.Backend {
		return "it would come from " + b.Backend + " instead of " + a.Backend
	}
	for _, p := range sortedPlatforms(a.Files) {
		fb, ok := b.Files[p]
		switch {
		case !ok:
			return "it would have no file for " + string(p)
		case fb.Checksum == "":
			return "its " + string(p) + " file would have no checksum"
		case host(a.Files[p].URL) != host(fb.URL):
			return "its files would come from " + host(fb.URL) + " instead of " + host(a.Files[p].URL)
		}
	}
	return "its files would change where they come from"
}

func sameFiles(a, b Entry) bool {
	if len(a.Files) != len(b.Files) || graphID(a.Graph) != graphID(b.Graph) {
		return false
	}
	for p, f := range a.Files {
		if b.Files[p] != f {
			return false
		}
	}
	return true
}

func sortedNames[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func sortedPlatforms(m map[Platform]File) []Platform {
	out := make([]Platform, 0, len(m))
	for p := range m {
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}
