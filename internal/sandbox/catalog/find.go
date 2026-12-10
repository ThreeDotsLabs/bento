package catalog

import (
	"context"
	"maps"
	"slices"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/sandbox/tools"
)

func (c Catalog) Find(ctx context.Context, name string) (Result, bool) {
	if r, ok := npmResult(name); ok {
		return r, true
	}
	q := strings.ToLower(strings.TrimSpace(name))
	if q == "" {
		return Result{}, false
	}
	if g := c.searchPicks(q); len(g.Results) > 0 && (g.Results[0].Name == q || g.Results[0].Title == q && g.Results[0].Greyed == "") {
		return g.Results[0], true
	}
	if r, ok := c.findGo(ctx, name, q); ok {
		return r, true
	}
	var reg []Result
	for _, t := range c.Registry {
		if t.Name == q || slices.Contains(t.Aliases, q) || slices.Contains(t.Bins, q) {
			reg = append(reg, Result{Name: t.Name, Source: FromRegistry, Backend: t.Backend(), About: t.Description})
		}
	}
	slices.SortStableFunc(reg, func(a, b Result) int {
		return boolInt(a.Name != q) - boolInt(b.Name != q)
	})
	if len(reg) > 1 {
		reg = reg[:1]
	}
	c.readProofs(ctx, reg)
	if len(reg) > 0 && reg[0].Greyed == "" {
		return reg[0], true
	}
	if d, ok := c.findDebian(q); ok {
		return d, true
	}
	if len(reg) > 0 {
		return reg[0], true
	}
	return Result{}, false
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func (c Catalog) findDebian(q string) (Result, bool) {
	ix := c.Debian
	if ix == nil {
		return Result{}, false
	}
	pick := ""
	if _, ok := ix.pkgs[q]; ok {
		pick = q
	} else if ps := ix.providers[q]; len(ps) == 1 {
		pick = ps[0]
	}
	if _, trap := trapOf(pick); pick == "" || trap {
		return Result{}, false
	}
	g := c.searchDebian(pick)
	for _, r := range g.Results {
		if r.Name == pick {
			return r, true
		}
	}
	return Result{}, false
}

type Name struct {
	Command string
	Tool    string
	Source  Source
	Backend string
	Proof   Proof
}

func (c Catalog) Names() []Name {
	seen := map[string]bool{}
	var out []Name
	add := func(n Name) {
		if n.Command == "" || seen[n.Command] {
			return
		}
		seen[n.Command] = true
		out = append(out, n)
	}
	for _, p := range c.Picks {
		add(Name{Command: p.Name, Tool: p.Name, Source: FromPicks, Proof: ProofChecksum})
	}
	for _, t := range c.Registry {
		n := Name{Tool: t.Name, Source: FromRegistry, Backend: t.Backend()}
		if pkg, ok := strings.CutPrefix(n.Backend, "aqua:"); ok {
			if b, ok := c.Recipes.Cache.read("aqua/" + c.Recipes.Commit + "/" + pkg + "/registry.yaml"); ok {
				if p, err := recipeProof(b); err == nil {
					n.Proof = p.Level
				}
			}
		}
		for _, cmd := range append([]string{t.Name}, t.Bins...) {
			n.Command = cmd
			add(n)
		}
	}
	if ix := c.Debian; ix != nil {
		for _, name := range ix.names {
			if _, trap := trapOf(name); !trap {
				add(Name{Command: name, Tool: name, Source: FromDebian, Proof: ProofSignature})
			}
		}
		for _, cmd := range slices.Sorted(maps.Keys(ix.providers)) {
			if ps := ix.providers[cmd]; len(ps) == 1 {
				if _, trap := trapOf(ps[0]); !trap {
					add(Name{Command: cmd, Tool: ps[0], Source: FromDebian, Proof: ProofSignature})
				}
			}
		}
	}
	slices.SortFunc(out, func(a, b Name) int { return strings.Compare(a.Command, b.Command) })
	return out
}

func (c Catalog) findGo(ctx context.Context, name, q string) (Result, bool) {
	if strings.Contains(q, "/") {
		if r, ok := c.goPath(ctx, name); ok && r.Greyed == "" {
			return r, true
		}
		return Result{}, false
	}
	for _, cmd := range tools.GoCommands {
		if cmd.Name == q {
			return goResult("go:"+cmd.Package, cmd.About), true
		}
	}
	return Result{}, false
}
