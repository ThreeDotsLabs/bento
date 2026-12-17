package catalog

import (
	"context"
	"errors"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/sandbox/tools"
)

var GoChecks = []string{"Go's checksum database", "its module's sums and every dependency's, frozen", "built with the space's Go"}

const PrivateGo = "private module (not verifiable via Go's checksum database)"

func (c Catalog) searchGo(ctx context.Context, query string) Group {
	g := Group{Source: FromGo}
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return g
	}
	if r, ok := c.goPath(ctx, query); ok {
		g.Results = append(g.Results, r)
	}
	var rs []ranked
	for _, cmd := range tools.GoCommands {
		name := "go:" + cmd.Package
		if isLangPick(name) || len(g.Results) > 0 && g.Results[0].Name == name {
			continue
		}
		n, ok := rank(q, cmd.Name, []string{cmd.Package})
		if !ok {
			continue
		}
		rs = append(rs, ranked{rank: n, r: goResult(name, cmd.About)})
	}
	more := best(FromGo, rs)
	g.Results, g.More = append(g.Results, more.Results...), more.More
	return g
}

func (c Catalog) goPath(ctx context.Context, query string) (Result, bool) {
	name := strings.TrimSpace(query)
	if !strings.HasPrefix(name, "go:") {
		if !strings.Contains(name, "/") {
			return Result{}, false
		}
		name = "go:" + name
	}
	if !tools.IsGo(name) {
		return Result{}, false
	}
	r := goResult(name, "the Go command "+tools.GoCommand(name)+", built from "+tools.GoPackage(name))
	if c.Go != nil {
		if _, _, err := c.Go.Module(ctx, tools.GoPackage(name)); errors.Is(err, tools.ErrNotOnProxy) {
			r.Greyed = PrivateGo
		} else if err != nil {
			r.Greyed = "Go's module proxy couldn't be read: " + err.Error()
		}
	}
	return r, true
}

func goResult(name, about string) Result {
	return Result{Name: name, Title: tools.GoCommand(name), Source: FromGo, About: about, Proof: ProofChecksum, Checks: GoChecks, Needs: []string{"go"}}
}

func isLangPick(name string) bool {
	for _, p := range tools.LangPicks {
		if p.Tool == name {
			return true
		}
	}
	return false
}

func langResult(p tools.LangPick) Result {
	about := p.Language + "'s language server, as bento's editor installs it on the Mac"
	if p.Version != "" {
		about += " (" + p.Version + ")"
	}
	r := Result{Name: p.Tool, Title: p.Server, Source: FromPicks, Backend: p.Backend, About: about, Spec: p.Version, Needs: p.Needs, Greyed: p.Greyed, Proof: ProofChecksum}
	switch {
	case tools.IsGo(p.Tool):
		r.Checks = GoChecks
	case tools.IsNpm(p.Tool):
		r.Checks = NpmChecks
	}
	return r
}

func olderThanPick(name, version string) string {
	p, ok := tools.LangPickFor(name)
	if !ok || p.Min == "" {
		return ""
	}
	if tools.Compare(tools.DebianUpstream(version), p.Min) >= 0 {
		return ""
	}
	return "older than bento's editor requires (" + p.Min + " or newer); use bento's pick " + p.Server + " " + p.Version + " above"
}
