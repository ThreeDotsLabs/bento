package catalog

import (
	"context"
	"slices"
	"strings"
	"sync"

	"github.com/ThreeDotsLabs/bento/internal/crash"

	"github.com/ThreeDotsLabs/bento/internal/sandbox/tools"
)

type Source int

const (
	FromPicks Source = iota
	FromRegistry
	FromDebian
	FromGo
)

func (s Source) Title() string {
	switch s {
	case FromPicks:
		return "bento's picks"
	case FromRegistry:
		return "mise's registry"
	case FromGo:
		return "Go modules"
	}
	return "Debian 13 packages"
}

type Result struct {
	Name    string
	Title   string
	Source  Source
	Backend string
	About   string
	Proof   Proof
	Checks  []string
	Greyed  string
	Trap    string
	Recipe  string
	Package *DebianPackage
	Spec    string
	Needs   []string
}

type Group struct {
	Source  Source
	Results []Result
	More    int
	Note    string
}

type Catalog struct {
	Picks    []tools.Tool
	Registry []RegistryTool
	Recipes  Recipes
	Debian   *DebianIndex
	Go       *tools.GoProxy
}

const PerGroup = 20

type Trap struct {
	Package string
	Command string
	Note    string
}

var Traps = []Trap{
	{Package: "taskwarrior", Command: "task", Note: "a to-do list; its command is task too"},
	{Package: "chromium-bsu", Note: "a space shooter, not the browser"},
}

func trapOf(pkg string) (Trap, bool) {
	i := slices.IndexFunc(Traps, func(t Trap) bool { return t.Package == pkg })
	if i < 0 {
		return Trap{}, false
	}
	return Traps[i], true
}

func rank(q, name string, also []string) (int, bool) {
	name = strings.ToLower(name)
	switch {
	case name == q:
		return 0, true
	case slices.ContainsFunc(also, func(a string) bool { return strings.ToLower(a) == q }):
		return 1, true
	case strings.HasPrefix(name, q):
		return 2, true
	case strings.Contains(name, q):
		return 3, true
	}
	return 0, false
}

type ranked struct {
	r    Result
	rank int
}

func best(src Source, rs []ranked) Group {
	slices.SortStableFunc(rs, func(a, b ranked) int {
		if a.rank != b.rank {
			return a.rank - b.rank
		}
		if len(a.r.Name) != len(b.r.Name) {
			return len(a.r.Name) - len(b.r.Name)
		}
		return strings.Compare(a.r.Name, b.r.Name)
	})
	g := Group{Source: src}
	for i, x := range rs {
		if i == PerGroup {
			g.More = len(rs) - PerGroup
			break
		}
		g.Results = append(g.Results, x.r)
	}
	return g
}

func (c Catalog) Search(ctx context.Context, query string) []Group {
	q := strings.ToLower(strings.TrimSpace(query))
	groups := []Group{c.searchPicks(q), c.searchRegistry(ctx, q), c.searchGo(ctx, query), c.searchDebian(q)}
	if r, ok := npmResult(query); ok {
		groups[1].Results = append([]Result{r}, groups[1].Results...)
	}
	return groups
}

func npmResult(name string) (Result, bool) {
	name = strings.TrimSpace(name)
	if !tools.IsNpm(name) {
		return Result{}, false
	}
	return Result{Name: name, Source: FromRegistry, Backend: name, About: "the npm package " + strings.TrimPrefix(name, "npm:"), Proof: ProofChecksum, Checks: NpmChecks}, true
}

var NpmChecks = []string{"npm's sha512 of every package, frozen as one graph", "its build's provenance, where the package publishes one"}

func (c Catalog) searchPicks(q string) Group {
	var rs []ranked
	for i, t := range c.Picks {
		n, ok := rank(q, t.Name, append([]string{t.Title}, t.Also...))
		if q == "" {
			n, ok = i, true
		}
		if !ok {
			continue
		}
		checks := t.Checked
		if checks == "" {
			checks = "the checksum in bento's lock"
		}
		rs = append(rs, ranked{rank: n, r: Result{Name: t.Name, Source: FromPicks, About: t.About, Proof: ProofChecksum, Checks: []string{checks}}})
	}
	if q != "" {
		for _, lp := range tools.LangPicks {
			if n, ok := rank(q, lp.Server, []string{lp.Language}); ok {
				rs = append(rs, ranked{rank: n, r: langResult(lp)})
			}
		}
	}
	if q == "" {
		g := Group{Source: FromPicks}
		for _, x := range rs {
			g.Results = append(g.Results, x.r)
		}
		return g
	}
	return best(FromPicks, rs)
}

func (c Catalog) searchRegistry(ctx context.Context, q string) Group {
	if q == "" {
		return Group{Source: FromRegistry}
	}
	var rs []ranked
	for _, t := range c.Registry {
		if slices.ContainsFunc(c.Picks, func(p tools.Tool) bool { return p.Name == t.Name }) {
			continue
		}
		n, ok := rank(q, t.Name, append(slices.Clone(t.Aliases), t.Bins...))
		if !ok {
			continue
		}
		rs = append(rs, ranked{rank: n, r: Result{Name: t.Name, Source: FromRegistry, Backend: t.Backend(), About: t.Description}})
	}
	g := best(FromRegistry, rs)
	c.readProofs(ctx, g.Results)
	return g
}

func (c Catalog) readProofs(ctx context.Context, rs []Result) {
	type answer struct {
		p   RecipeProof
		err error
	}
	answers := map[string]*answer{}
	var wg sync.WaitGroup
	for _, r := range rs {
		pkg, ok := strings.CutPrefix(r.Backend, "aqua:")
		if !ok || answers[pkg] != nil {
			continue
		}
		a := &answer{}
		answers[pkg] = a
		wg.Add(1)
		crash.Go("catalog: an aqua recipe's proof", func() {
			defer wg.Done()
			a.p, a.err = c.Recipes.Proof(ctx, pkg)
		})
	}
	wg.Wait()
	for i := range rs {
		r := &rs[i]
		kind, pkg, _ := strings.Cut(r.Backend, ":")
		switch {
		case r.Backend == "":
			r.Greyed = PluginsOnly
		case kind == "npm":
			r.Proof, r.Checks = ProofChecksum, NpmChecks
		case kind != "aqua":
			r.Greyed = "file verification isn't known (bento reads checksums from aqua recipes, but mise uses " + kind + ":)"
		case answers[pkg].err != nil:
			r.Greyed = answers[pkg].err.Error()
		default:
			p := answers[pkg].p
			r.Proof, r.Checks, r.Recipe = p.Level, p.Checks, p.URL
			if !p.Level.OnePress() {
				r.Greyed = p.Why
			}
			if r.About == "" {
				r.About = p.Description
			}
		}
	}
}

func (c Catalog) searchDebian(q string) Group {
	ix := c.Debian
	if ix == nil {
		return Group{Source: FromDebian, Note: "Debian package index isn't loaded yet"}
	}
	if q == "" {
		return Group{Source: FromDebian}
	}
	seen := map[string]bool{}
	var rs []ranked
	addPkg := func(name string, n int) {
		if seen[name] {
			return
		}
		e, ok := ix.pkgs[name]
		if !ok {
			return
		}
		seen[name] = true
		p := e.pkg()
		version, suite := p.Version()
		r := Result{
			Name: name, Source: FromDebian, About: p.Description, Package: &p,
			Proof:  ProofSignature,
			Checks: []string{"Debian's signed index (" + suite + " " + version + ", snapshot of " + ix.Snapshot.Day() + ")"},
		}
		if t, ok := trapOf(name); ok {
			r.Trap = t.Note
		}
		if older := olderThanPick(name, version); older != "" {
			r.Trap = older
		}
		rs = append(rs, ranked{rank: n, r: r})
	}
	for _, name := range ix.providers[q] {
		addPkg(name, 1)
	}
	for _, t := range Traps {
		if t.Command == q {
			addPkg(t.Package, 1)
		}
	}
	for _, name := range ix.names {
		if n, ok := rank(q, name, nil); ok {
			addPkg(name, n)
		}
	}
	return best(FromDebian, rs)
}
