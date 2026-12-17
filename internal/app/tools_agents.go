package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/concierge"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/oswords"
	"github.com/ThreeDotsLabs/bento/internal/repocheck"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/catalog"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/tools"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
)

func (a *App) catalogueTool(ctx context.Context, caller concierge.Caller, t concierge.Tool, raw json.RawMessage) (any, error) {
	var out any
	var err error
	switch t.Name {
	case "search_tools":
		out, err = a.searchTools(ctx, caller, raw)
	case "get_tool_source":
		out, err = a.getToolSource(ctx, caller, raw)
	case "list_tool_suggestions":
		out, err = a.listToolSuggestions(ctx, caller, raw)
	case "propose_tools":
		return a.proposeTools(ctx, caller, t, raw)
	default:
		return nil, fmt.Errorf("unknown tool %s", t.Name)
	}
	return readsNext(caller, out), err
}

var atReadNext = "Adding a tool is propose_tools, which your access, Read, doesn't have: say so, and that the user can choose Read and ask in " +
	core.AgentTabsCanPlace + ", or add it by hand in the space's Settings › Image and tools. Change nothing under .bento/ by hand."

func readsNext(caller concierge.Caller, out any) any {
	m, ok := out.(map[string]any)
	if !ok || !caller.Agent() || caller.Access != core.AgentsRead {
		return out
	}
	m["next"] = atReadNext
	return m
}

func (a *App) toolSpace(ctx context.Context, caller concierge.Caller, name string) (core.Space, error) {
	var sp core.Space
	var err error
	if lerr := a.onLoop(ctx, func() {
		if err = a.notAnAgentTab(caller); err != nil {
			return
		}
		sp, err = a.findSpace(a.scopeOf(caller.ID), name)
	}); lerr != nil {
		return core.Space{}, lerr
	}
	return sp, err
}

func (a *App) catalogueFor(ctx context.Context) (catalog.Catalog, error) {
	c, err := a.toolsCatalog(ctx)
	if err != nil {
		return catalog.Catalog{}, fmt.Errorf("bento couldn't read the tools catalogue: %w. Try again in a moment", err)
	}
	return c, nil
}

type toolOut struct {
	Name       string   `json:"name"`
	Source     string   `json:"source"`
	About      string   `json:"about,omitempty"`
	Backend    string   `json:"backend,omitempty"`
	CheckedBy  []string `json:"checked_by,omitempty"`
	OnePress   bool     `json:"one_press"`
	WhyNot     string   `json:"why_not_one_press,omitempty"`
	Trap       string   `json:"trap,omitempty"`
	Version    string   `json:"version,omitempty"`
	InSpace    string   `json:"in_space,omitempty"`
	Command    string   `json:"command,omitempty"`
	Needs      []string `json:"needs,omitempty"`
	SourceHint string   `json:"source_hint,omitempty"`
}

func sourceHint(greyed, backend string) string {
	pkg, ok := strings.CutPrefix(backend, "aqua:")
	if greyed == "" || !ok || strings.Count(pkg, "/") != 1 {
		return ""
	}
	return "github:" + pkg + " (aqua's recipe reads its releases there): propose_tools with this source freezes them by their hash"
}

func resultOut(r catalog.Result, sp core.Space) toolOut {
	o := toolOut{Name: r.Name, Source: r.Source.Title(), About: r.About, Backend: r.Backend, CheckedBy: r.Checks, OnePress: r.Greyed == "", WhyNot: r.Greyed, Trap: r.Trap, SourceHint: sourceHint(r.Greyed, r.Backend), Command: r.Title, Version: r.Spec}
	for _, n := range r.Needs {
		if _, has := sp.Sandbox.Toolchains[n]; !has {
			o.Needs = append(o.Needs, n)
		}
	}
	if r.Package != nil {
		o.Version, _ = r.Package.Version()
		if slices.Contains(sp.Sandbox.Packages, r.Name) {
			o.InSpace = "in its packages"
		}
	}
	if spec, ok := sp.Sandbox.Toolchains[r.Name]; ok && r.Package == nil {
		o.InSpace = spec
		if ft, ok := sp.Sandbox.Frozen[r.Name]; ok {
			o.InSpace += " (" + ft.Version + ")"
		}
	}
	return o
}

func (a *App) searchTools(ctx context.Context, caller concierge.Caller, raw json.RawMessage) (any, error) {
	var args struct {
		Query string `json:"query"`
		Space string `json:"space"`
	}
	if err := decode(raw, &args); err != nil {
		return nil, err
	}
	var sp core.Space
	if strings.TrimSpace(args.Space) != "" {
		var err error
		if sp, err = a.toolSpace(ctx, caller, args.Space); err != nil {
			return nil, err
		}
	} else if err := a.onLoop(ctx, func() {}); err != nil {
		return nil, err
	}
	c, err := a.catalogueFor(ctx)
	if err != nil {
		return nil, err
	}
	out := map[string]any{"query": args.Query}
	var results []toolOut
	var notes []string
	for _, g := range c.Search(ctx, args.Query) {
		for _, r := range g.Results {
			results = append(results, resultOut(r, sp))
		}
		if g.More > 0 {
			notes = append(notes, fmt.Sprintf("%s: %d more match; a longer query narrows them", g.Source.Title(), g.More))
		}
		if g.Note != "" {
			notes = append(notes, g.Source.Title()+": "+g.Note)
		}
	}
	out["results"] = results
	if len(notes) > 0 {
		out["notes"] = notes
	}
	out["next"] = "A one_press result: propose_tools with its name. Another: propose_tools with source (github:owner/repo or an https address of one platform's file), which the user's word or the project's files must give: never guess one."
	if len(results) == 0 {
		out["next"] = "Nothing of that name in bento's picks, mise's registry or Debian 13. A tool of the user's own needs source (github:owner/repo or an https address) in propose_tools: ask the user where it comes from."
	}
	return out, nil
}

func (a *App) getToolSource(ctx context.Context, caller concierge.Caller, raw json.RawMessage) (any, error) {
	var args struct {
		Name   string `json:"name"`
		Space  string `json:"space"`
		Source string `json:"source"`
	}
	if err := decode(raw, &args); err != nil {
		return nil, err
	}
	name := strings.TrimSpace(args.Name)
	if name == "" {
		return nil, errors.New("name is required")
	}
	var signIns string
	if strings.TrimSpace(args.Space) != "" {
		sp, err := a.toolSpace(ctx, caller, args.Space)
		if err != nil {
			return nil, err
		}
		signIns = toolSecretsWords(sp)
		if ft, ok := sp.Sandbox.Frozen[name]; ok {
			files := map[string]any{}
			for p, f := range ft.Files {
				files[p] = map[string]string{"url": f.URL, "sha256": strings.TrimPrefix(f.Checksum, "sha256:")}
			}
			out := map[string]any{"name": name, "space": sp.Name, "spec": sp.Sandbox.Toolchains[name], "version": ft.Version, "backend": ft.Backend, "files": files, "frozen_in": ".bento/space.yml"}
			if ft.Own != nil {
				out["own_source"] = ft.Own.Source
				out["checked_by"] = "the hash frozen in space.yml: a tool of the user's own"
				if ft.Own.SignIn != "" {
					out["sign_in"] = ft.Own.SignIn
				}
				if ft.Own.VersionList != "" {
					out["version_list_url"] = ft.Own.VersionList
				}
			}
			a.teamChangeOf(sp.ID, name, out)
			a.waitingOf(sp.ID, name, out)
			return out, nil
		}
		if spec, ok := sp.Sandbox.Toolchains[name]; ok {
			out := map[string]any{"name": name, "space": sp.Name, "spec": spec, "frozen_in": oswords.Say("frozen on this Mac only: this Mac's lock has its files, teammates may get others. propose_tools action freeze writes them to .bento/space.yml (by hand: the tool's menu on Image and tools › Write to space.yml)")}
			if e, ok := a.toolLocks().Of(string(sp.ID))[name]; ok && e.Version != "" {
				out["version"] = e.Version
			}
			a.waitingOf(sp.ID, name, out)
			return out, nil
		}
	} else if err := a.onLoop(ctx, func() { _ = a.notAnAgentTab(caller) }); err != nil {
		return nil, err
	}
	if s := strings.TrimSpace(args.Source); s != "" {
		facts, err := a.freezer().Preview(ctx, FreezeRequest{Name: name, Spec: "latest", Source: s})
		if err != nil {
			return nil, err
		}
		out := map[string]any{"name": name, "source": s, "facts": facts, "next": "propose_tools with this source freezes the files: bento downloads them and computes their sha256."}
		if signIns != "" {
			out["sign_in"] = "github (the GitHub account bento is signed in with), or a space secret for bento's downloads: " + signIns
		}
		return out, nil
	}
	c, err := a.catalogueFor(ctx)
	if err != nil {
		return nil, err
	}
	r, ok := c.Find(ctx, name)
	if !ok {
		return nil, fmt.Errorf("%s isn't in bento's picks, mise's registry or Debian 13: a tool of the user's own needs source (github:owner/repo or an https address)", name)
	}
	out := map[string]any{"name": r.Name, "source": r.Source.Title(), "about": r.About, "checked_by": r.Checks, "one_press": r.Greyed == ""}
	if r.Backend != "" {
		out["backend"] = r.Backend
	}
	if r.Recipe != "" {
		out["recipe"] = r.Recipe
	}
	if r.Greyed != "" {
		out["why_not_one_press"] = r.Greyed
		if h := sourceHint(r.Greyed, r.Backend); h != "" {
			out["source_hint"] = h
		}
	}
	if p := r.Package; p != nil {
		v, suite := p.Version()
		files := map[string]any{}
		for pl, f := range p.Files {
			files[string(pl)] = map[string]string{"deb": f.URL, "sha256": f.SHA256, "version": f.Version}
		}
		out["version"], out["suite"], out["maintainer"], out["files"] = v, suite, p.Maintainer, files
	}
	return out, nil
}

func (a *App) waitingOf(spaceID core.ID, name string, out map[string]any) {
	e, ok := a.toolLocks().Of(string(spaceID))[name]
	if !ok {
		return
	}
	switch {
	case e.Newer != "" && e.Rebuilt:
		out["newer"] = e.Newer + ", the same version built again (other files): offered; propose_tools update without a version takes it, keeping the spec"
	case e.Newer != "":
		out["newer"] = e.Newer + ": offered; propose_tools update without a version takes it, keeping the spec"
	}
	if c := e.Coming; c != nil {
		out["coming"] = c.Version + ": seen " + c.Seen.Format("2006-01-02") + ", offered from " + c.Seen.Add(tools.OfferAfter).Format("2006-01-02") + " (bento waits " + strconv.Itoa(int(tools.OfferAfter.Hours()/24)) + " days)"
	}
}

var toolFixes = []repocheck.FixKind{repocheck.FixAddTool, repocheck.FixFreeze, repocheck.FixAddPackage, repocheck.FixOwnTool}

func (a *App) listToolSuggestions(ctx context.Context, caller concierge.Caller, raw json.RawMessage) (any, error) {
	var args struct {
		Space string `json:"space"`
	}
	if err := decode(raw, &args); err != nil {
		return nil, err
	}
	sp, err := a.toolSpace(ctx, caller, args.Space)
	if err != nil {
		return nil, err
	}
	if sp.Path == "" {
		return nil, fmt.Errorf("%s has no folder to read", sp.Name)
	}
	var dismissed []string
	if err := a.onLoop(ctx, func() { dismissed = a.State.Sandboxing.DismissedIn(a.State.SpaceRepo(sp.ID)) }); err != nil {
		return nil, err
	}
	kind := core.AgentClaude
	if cfg, err := a.agentConfig(sp); err == nil {
		kind = core.AgentKindOf(cfg.Command)
	}
	files := a.RepoFiles(sp.Path).For(kind)
	type suggestion struct {
		Name     string `json:"name"`
		Uses     string `json:"uses"`
		Help     string `json:"help"`
		OnePress bool   `json:"one_press"`
		Package  bool   `json:"debian_package,omitempty"`
		Version  string `json:"version,omitempty"`
		WhyNot   string `json:"why_not_one_press,omitempty"`
		Hint     string `json:"source_hint,omitempty"`
		Quiet    bool   `json:"dismissed_by_the_user,omitempty"`
		Notes    bool   `json:"named_only_in_notes,omitempty"`
	}
	var out []suggestion
	for _, f := range repocheck.Check(files, sp.Sandbox) {
		if !slices.Contains(toolFixes, f.Fix.Kind) {
			continue
		}
		s := suggestion{Name: f.Fix.Tool, Uses: f.Text, Help: f.Help, OnePress: f.Fix.Kind != repocheck.FixOwnTool, Package: f.Fix.Kind == repocheck.FixAddPackage, WhyNot: f.Fix.Why, Hint: sourceHint(f.Fix.Why, f.Fix.Backend), Quiet: slices.Contains(dismissed, f.Key()), Notes: f.Weak}
		if f.Fix.Spec != "latest" {
			s.Version = f.Fix.Spec
		}
		out = append(out, s)
	}
	var skipped []string
	for _, s := range files.Skipped {
		skipped = append(skipped, s.Words())
	}
	answer := map[string]any{"space": sp.Name, "suggestions": out}
	if len(skipped) > 0 {
		answer["skipped"] = skipped
	}
	if !sp.Sandbox.Type.Containers() {
		answer["note"] = sp.Name + "'s agents don't run in a container of bento's image: the check suggests tools only there"
	}
	answer["next"] = "Propose what the user wants with propose_tools: a one_press suggestion by name, another with source. A suggestion the user dismissed stays theirs: propose it only if they ask."
	return answer, nil
}

var hashKeys = []string{"sha256", "sha", "hash", "checksum", "checksums", "digest", "sha256sum", "files"}

type toolItem struct {
	Action          string `json:"action"`
	Name            string `json:"name"`
	Version         string `json:"version"`
	Source          string `json:"source"`
	SignIn          string `json:"sign_in"`
	Header          string `json:"header"`
	VersionListURL  string `json:"version_list_url"`
	VersionRegex    string `json:"version_regex"`
	VersionJSONPath string `json:"version_json_path"`
}

func (it toolItem) ownExtras() bool {
	return it.SignIn != "" || it.Header != "" || it.VersionListURL != "" || it.VersionRegex != "" || it.VersionJSONPath != ""
}

func (a *App) proposeTools(ctx context.Context, caller concierge.Caller, t concierge.Tool, raw json.RawMessage) (any, error) {
	var args struct {
		Space string            `json:"space"`
		Tools []json.RawMessage `json:"tools"`
		Why   string            `json:"why"`
	}
	if err := decode(raw, &args); err != nil {
		return nil, err
	}
	var items []toolItem
	for i, r := range args.Tools {
		var m map[string]any
		if err := json.Unmarshal(r, &m); err != nil {
			return nil, fmt.Errorf("tools[%d] isn't an object: %w", i, err)
		}
		for _, k := range hashKeys {
			if _, ok := m[k]; ok {
				return nil, fmt.Errorf("tools[%d] gives %s: bento downloads each file and computes its sha256 itself, and takes no hash from you. Leave %s out", i, k, k)
			}
		}
		var it toolItem
		if err := json.Unmarshal(r, &it); err != nil {
			return nil, fmt.Errorf("tools[%d]: %w", i, err)
		}
		it.Action, it.Name = strings.TrimSpace(cmpOr(it.Action, "add")), strings.TrimSpace(it.Name)
		it.Version, it.Source = strings.TrimSpace(it.Version), strings.TrimSpace(it.Source)
		it.SignIn, it.Header = strings.TrimSpace(it.SignIn), strings.TrimSpace(it.Header)
		it.VersionListURL, it.VersionRegex, it.VersionJSONPath = strings.TrimSpace(it.VersionListURL), strings.TrimSpace(it.VersionRegex), strings.TrimSpace(it.VersionJSONPath)
		if !slices.Contains(concierge.ToolActions, it.Action) {
			return nil, fmt.Errorf("tools[%d]: action is add, update, remove, keep or freeze, not %q", i, it.Action)
		}
		if it.ownExtras() && it.Source == "" {
			return nil, fmt.Errorf("tools[%d]: sign_in, header and version_list_url are for a tool from a source of the user's: give source too", i)
		}
		if it.Name == "" {
			return nil, fmt.Errorf("tools[%d]: name is required", i)
		}
		items = append(items, it)
	}
	why := strings.TrimSpace(args.Why)
	switch {
	case len(items) == 0:
		return nil, errors.New("tools is required: one item per tool to add, update or remove")
	case why == "":
		return nil, errors.New("why is required: the user's words or the fact that led to it, shown on the card")
	}
	sp, err := a.toolSpace(ctx, caller, args.Space)
	if err != nil {
		return nil, err
	}
	var declined []string
	if err := a.onLoop(ctx, func() { declined = a.declinedWords(caller.ID, items) }); err != nil {
		return nil, err
	}
	var rows []core.ApprovalItem
	var brought []string
	for i, it := range items {
		row, needs, err := a.toolRow(ctx, sp, it, why)
		if err != nil {
			return nil, fmt.Errorf("tools[%d] (%s): %w", i, it.Name, err)
		}
		rows = append(rows, row)
		for _, n := range needs {
			named := slices.ContainsFunc(items, func(o toolItem) bool { return o.Name == n })
			if _, has := sp.Sandbox.Toolchains[n]; !has && !named && !slices.Contains(brought, n) {
				brought = append(brought, n)
			}
		}
	}
	for _, n := range brought {
		row, _, err := a.toolRow(ctx, sp, toolItem{Action: "add", Name: n}, why)
		if err != nil {
			return nil, fmt.Errorf("%s, which the tools need: %w", n, err)
		}
		rows = append(rows, row)
	}
	var out any
	if lerr := a.onLoop(ctx, func() { out, err = a.stageBuilt(a.now(), caller, t, rows) }); lerr != nil {
		return nil, lerr
	}
	if err != nil {
		return nil, err
	}
	words := fmt.Sprint(out) + "\nAdding a tool always asks: when everything for this request is staged, call request_approval with every row. On approval bento writes them to " + sp.Name + "'s .bento/space.yml; agents get them from their next start."
	if slices.ContainsFunc(items, func(it toolItem) bool { return it.Action == "keep" }) {
		words += " A keep row is written to the user's own .bento/space.local.yml instead: only their agents keep the old files."
	}
	for _, d := range declined {
		words += "\n" + d
	}
	return words, nil
}

func (a *App) toolRow(ctx context.Context, sp core.Space, it toolItem, why string) (row core.ApprovalItem, needs []string, err error) {
	if it.Source == "" && it.Action == "add" {
		if c, cerr := a.catalogueFor(ctx); cerr == nil {
			if r, ok := c.Find(ctx, it.Name); ok && r.Source != catalog.FromDebian && (r.Name != it.Name && r.Title == it.Name || r.Name == it.Name && r.Source == catalog.FromPicks) {
				it.Name = r.Name
				if it.Version == "" {
					it.Version = r.Spec
				}
			}
		}
	}
	row, needs, err = a.toolRowOf(ctx, sp, it, why)
	return row, needs, err
}

func (a *App) toolRowOf(ctx context.Context, sp core.Space, it toolItem, why string) (core.ApprovalItem, []string, error) {
	spec := cmpOr(it.Version, "latest")
	p := map[string]string{core.ToolParamSpace: string(sp.ID), core.ToolParamAction: it.Action, core.ToolParamName: it.Name, core.ToolParamWhy: why, core.ToolParamFile: spacefile.Project.Rel()}
	row := core.ApprovalItem{Kind: core.KindTool, Ref: "tool:" + string(sp.ID) + ":" + it.Name, Params: p}
	has, isPackage := sp.Sandbox.Toolchains[it.Name], slices.Contains(sp.Sandbox.Packages, it.Name)
	offered := false
	_, hasTool := sp.Sandbox.Toolchains[it.Name]
	switch it.Action {
	case "remove":
		if !hasTool && !isPackage {
			return row, nil, fmt.Errorf("%s has no tool or package %s", sp.Name, it.Name)
		}
		if isPackage && !hasTool {
			p[core.ToolParamPackage] = "true"
		}
		p[core.ToolParamBefore] = has
		row.Title = "Remove " + it.Name + " from " + sp.Name
		row.Detail = "agents of " + sp.Name + " start without it from their next start"
		return row, nil, nil
	case "add":
		if hasTool || isPackage {
			return row, nil, fmt.Errorf("%s has %s already (%s): to change its version, action update", sp.Name, it.Name, cmpOr(has, "a Debian package"))
		}
	case "keep":
		row, err := a.keepRow(sp, row, it)
		return row, nil, err
	case "freeze":
		row, err := a.freezeRow(sp, row, it)
		return row, nil, err
	case "update":
		if !hasTool {
			return row, nil, fmt.Errorf("%s has no tool %s to update: action add", sp.Name, it.Name)
		}
		p[core.ToolParamBefore] = has
		if ft, ok := sp.Sandbox.Frozen[it.Name]; ok {
			p[core.ToolParamBefore] = has + " (" + ft.Version + ")"
		}
		if it.Version == "" {
			e := a.toolLocks().Of(string(sp.ID))[it.Name]
			if e.Newer == "" {
				return row, nil, fmt.Errorf("no newer %s is offered in %s yet (get_tool_source says what waits): give version to move it anyway", it.Name, sp.Name)
			}
			it.Version, offered = e.Newer, true
		}
		spec = it.Version
	}
	req := FreezeRequest{Name: it.Name, Spec: spec, Source: it.Source}
	var facts []core.ToolFact
	var needs []string
	if it.Source == "" {
		c, err := a.catalogueFor(ctx)
		if err != nil {
			return row, nil, err
		}
		r, ok := c.Find(ctx, it.Name)
		switch {
		case !ok:
			return row, nil, fmt.Errorf("%s isn't in bento's picks, mise's registry or Debian 13 (search_tools finds names). A tool of the user's own needs source: github:owner/repo or an https address of one platform's file; ask the user where it comes from", it.Name)
		case r.Greyed != "":
			return row, nil, fmt.Errorf("%s can't be added in one press: %s. Give source: github:owner/repo or an https address of one platform's file, from the user or the project's files; never guess one", it.Name, r.Greyed)
		case r.Source == catalog.FromDebian:
			row, err := a.packageRow(sp, row, r)
			return row, nil, err
		}
		req.Backend, needs = r.Backend, r.Needs
		from := "bento's picks"
		switch r.Source {
		case catalog.FromRegistry:
			from = "mise's registry (" + r.Backend + ")"
		case catalog.FromGo:
			from = "Go modules: " + tools.GoPackage(r.Name) + ", built with " + sp.Name + "'s Go on each machine"
		}
		facts = append(facts, core.ToolFact{Name: "From", Text: from}, core.ToolFact{Name: "Checked by", Text: strings.Join(r.Checks, ", "), Mark: core.FactOK})
	}
	own, ownFacts, err := a.ownExtras(ctx, sp, it, &req)
	if err != nil {
		return row, nil, err
	}
	fz, err := a.freezer().Freeze(ctx, req)
	if se := asksSignIn(err); se != nil && it.SignIn == "" {
		have := toolSecretsWords(sp)
		return row, nil, fmt.Errorf("%s answered %d: its download needs a sign-in. Give sign_in: the name of one of the space's secrets for bento's downloads (%s), and header if it isn't Authorization: Bearer", sourceHost(it.Source), se.Code, have)
	}
	if err != nil {
		return row, nil, err
	}
	ft := fz.Tool
	ft.For = specFor(it, ft)
	if it.Action == "update" && (offered || takes(has, it.Version)) {
		ft.For = has
	}
	if ft.Own != nil && it.ownExtras() {
		o := *ft.Own
		o.SignIn, o.Header = own.SignIn, own.Header
		o.VersionList, o.VersionRegex, o.VersionJSONPath = own.VersionList, own.VersionRegex, own.VersionJSONPath
		ft.Own = &o
	}
	facts = append(facts, fz.Facts...)
	facts = append(facts, ownFacts...)
	var hashes []string
	for _, pl := range []string{"linux-arm64", "linux-x64", "macos-arm64"} {
		if f, ok := ft.Files[pl]; ok {
			hashes = append(hashes, pl+" "+core.ShortHash(f.Checksum))
		}
	}
	if len(hashes) > 0 {
		facts = append(facts, core.ToolFact{Name: "Frozen", Text: strings.Join(hashes, ", ")})
	}
	b, _ := json.Marshal(ft)
	fb, _ := json.Marshal(facts)
	p[core.ToolParamSpec], p[core.ToolParamVersion], p[core.ToolParamFrozen], p[core.ToolParamFacts] = ft.For, ft.Version, string(b), string(fb)
	verb := "Add "
	if it.Action == "update" {
		verb = "Update "
	}
	row.Title = verb + it.Name + " " + ft.Version + " in " + sp.Name
	row.Detail = "for every agent of " + sp.Name + " from their next start; frozen in " + spacefile.Project.Rel()
	return row, needs, nil
}

func takes(spec, version string) bool {
	s, err := tools.ParseSpec(spec)
	if err != nil || s.Kind != tools.Major && s.Kind != tools.Minor {
		return false
	}
	v, err := tools.ParseSpec(version)
	return err == nil && v.Kind == tools.Exact && strings.HasPrefix(version, s.Text+".")
}

func (a *App) freezeRow(sp core.Space, row core.ApprovalItem, it toolItem) (core.ApprovalItem, error) {
	spec, ok := sp.Sandbox.Toolchains[it.Name]
	if !ok {
		return row, fmt.Errorf("%s has no tool %s", sp.Name, it.Name)
	}
	if ft, frozen := sp.Sandbox.Frozen[it.Name]; frozen && ft.For == spec {
		return row, fmt.Errorf("%s's %s is frozen in .bento/space.yml already, at %s", sp.Name, it.Name, ft.Version)
	}
	e, ok := a.toolLocks().Of(string(sp.ID))[it.Name]
	if !ok || e.Version == "" || e.Spec != spec || len(e.Files) == 0 {
		return row, fmt.Errorf("this Mac has no files of %s %s yet: they come with the next agent's start in %s", it.Name, spec, sp.Name)
	}
	ft := e.Frozen()
	ft.For = spec
	var hashes []string
	for _, pl := range []string{"linux-arm64", "linux-x64", "macos-arm64"} {
		if f, ok := ft.Files[pl]; ok {
			hashes = append(hashes, pl+" "+core.ShortHash(f.Checksum))
		}
	}
	facts := []core.ToolFact{{Name: "From", Text: "this Mac's lock: the files its agents have now"}, {Name: "Frozen", Text: strings.Join(hashes, ", ")}}
	b, _ := json.Marshal(ft)
	fb, _ := json.Marshal(facts)
	p := row.Params
	p[core.ToolParamSpec], p[core.ToolParamVersion], p[core.ToolParamFrozen], p[core.ToolParamFacts] = spec, ft.Version, string(b), string(fb)
	p[core.ToolParamBefore] = spec + " (frozen on this Mac only)"
	row.Title = "Write " + it.Name + " " + ft.Version + " to space.yml in " + sp.Name
	row.Detail = "teammates' agents get the same files; it goes with your next commit"
	return row, nil
}

func specFor(it toolItem, ft core.FrozenTool) string {
	if it.Source != "" || it.Version != "" && it.Version != "latest" {
		return strings.TrimPrefix(cmpOr(it.Version, ft.Version), "v")
	}
	return cmpOr(ft.For, "latest")
}

func (a *App) packageRow(sp core.Space, row core.ApprovalItem, r catalog.Result) (core.ApprovalItem, error) {
	p := row.Params
	p[core.ToolParamPackage] = "true"
	facts := []core.ToolFact{{Name: "From", Text: "Debian 13 package " + r.Name}, {Name: "Checked by", Text: strings.Join(r.Checks, ", "), Mark: core.FactOK}}
	if pk := r.Package; pk != nil {
		v, _ := pk.Version()
		p[core.ToolParamVersion] = v
		var hashes []string
		for _, pl := range []string{"linux-arm64", "linux-x64"} {
			for k, f := range pk.Files {
				if string(k) == pl {
					hashes = append(hashes, pl+" "+core.ShortHash(f.SHA256))
				}
			}
		}
		if len(hashes) > 0 {
			facts = append(facts, core.ToolFact{Name: "Frozen", Text: strings.Join(hashes, ", ") + " (Debian's, at the next start's snapshot)"})
		}
	}
	if r.Trap != "" {
		facts = append(facts, core.ToolFact{Name: "Note", Text: r.Trap, Mark: core.FactWarn})
	}
	fb, _ := json.Marshal(facts)
	p[core.ToolParamFacts] = string(fb)
	row.Title = "Add the Debian package " + r.Name + " to " + sp.Name
	row.Detail = "for every agent of " + sp.Name + " from their next start; in " + spacefile.Project.Rel() + "'s packages"
	return row, nil
}

func (a *App) toolRowAgain(sc toolScope, row core.ApprovalItem, p map[string]string) (core.ApprovalItem, error) {
	if _, err := a.findSpace(sc, p[core.ToolParamSpace]); err != nil {
		return row, err
	}
	return row, nil
}

func (a *App) executeTool(now time.Time, it core.ApprovalItem, done rowDone) {
	sp, ok := a.State.Space(core.ID(it.Param(core.ToolParamSpace)))
	if !ok || sp.Path == "" {
		done.onErr(errors.New("the space is gone"))
		return
	}
	root := expandPath(a.Files, sp.Path)
	name, action := it.Param(core.ToolParamName), it.Param(core.ToolParamAction)
	ft, frozen := core.ToolFrozen(it)
	pkg := it.Param(core.ToolParamPackage) == "true"
	if !pkg && action != "remove" && !frozen {
		done.onErr(errors.New("the row has no frozen files: propose it again"))
		return
	}
	a.background(func() {
		var err error
		if action == "keep" {
			err = a.keepTool(root, sp.ID, name, it, ft)
		} else {
			err = writeTool(a, root, name, action, pkg, it.Param(core.ToolParamSpec), ft)
		}
		a.post(func() {
			if err != nil {
				done.onErr(err)
				return
			}
			if action == "keep" {
				if f, err := spacefile.Read(a.Files, root); err == nil {
					a.spaceFiles[sp.ID] = f.Hash
				}
			}
			_ = a.loadSpaceFile(a.clock(), sp.ID)
			note := "in " + sp.Name + "'s .bento/space.yml: agents get it from their next start; it goes with your next commit"
			if action == "keep" {
				note = "in your .bento/space.local.yml, only you: your agents keep " + ft.Version + " from their next start"
			}
			if action == "remove" {
				note = "out of " + sp.Name + "'s .bento/space.yml: agents start without it from their next start"
			}
			done(rowResult{Note: note, Out: map[string]string{"tool": name}})
		})
	})
}

func writeTool(a *App, root, name, action string, pkg bool, spec string, ft core.FrozenTool) error {
	f, err := spacefile.Read(a.Files, root)
	if err != nil {
		return err
	}
	if pkg {
		list := slices.Clone(f.Project.Sandbox.Packages)
		if action == "remove" {
			if !slices.Contains(list, name) {
				return fmt.Errorf("%s is in your space.local.yml, not the team's file: remove it on Image and tools", name)
			}
			list = slices.DeleteFunc(list, func(s string) bool { return s == name })
		} else if !slices.Contains(list, name) {
			list = append(list, name)
		}
		return spacefile.SetSandbox(a.Files, root, spacefile.Project, core.Sandbox{Packages: list}, []string{spacefile.KeyPackages})
	}
	layer := spacefile.Project
	if f.IsMine("tools", name) {
		layer = spacefile.Mine
	}
	if action == "remove" {
		if err := spacefile.SetValue(a.Files, root, layer, spacefile.JoinPath("tools", name), ""); err != nil {
			return err
		}
		return spacefile.SetFrozen(a.Files, root, layer, name, nil)
	}
	if err := spacefile.SetValue(a.Files, root, layer, spacefile.JoinPath("tools", name), yamlScalar(spec)); err != nil {
		return err
	}
	return spacefile.SetFrozen(a.Files, root, layer, name, &ft)
}

func yamlScalar(s string) string {
	if _, err := strconv.ParseFloat(s, 64); err == nil {
		return strconv.Quote(s)
	}
	return s
}

func (a *App) declinedWords(caller core.ID, items []toolItem) []string {
	var out []string
	for _, it := range items {
		if at, ok := a.conc.declinedTools[caller][it.Name]; ok {
			out = append(out, fmt.Sprintf("Note: the user declined %s at %s in this conversation.", it.Name, at.Format("15:04")))
		}
	}
	return out
}

func (a *App) noteDeclinedTools(cardID core.ID) {
	card, ok := a.State.Card(cardID)
	if !ok || card.State != core.CardRejected {
		return
	}
	for _, it := range card.Items {
		if it.Kind != core.KindTool {
			continue
		}
		if a.conc.declinedTools == nil {
			a.conc.declinedTools = map[core.ID]map[string]time.Time{}
		}
		if a.conc.declinedTools[card.Caller] == nil {
			a.conc.declinedTools[card.Caller] = map[string]time.Time{}
		}
		a.conc.declinedTools[card.Caller][it.Param(core.ToolParamName)] = card.Decided
	}
}

func (a *App) teamChangeOf(spaceID core.ID, name string, out map[string]any) {
	t := &a.sbx.tools
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, h := range t.held[spaceID] {
		if h.Tool == name {
			out["held"] = oswords.Say("the team's space.yml asks for " + h.To + " and bento holds it, because " + h.Why + ": this Mac's agents keep " + h.From + " until the user takes it")
			out["next"] = "To keep " + h.From + " for this user alone: propose_tools with action keep. Taking " + h.To + " is the user's, on Image and tools."
		}
	}
	for _, m := range t.moved[spaceID] {
		if m.Tool == name {
			out["from_the_team"] = "a commit of the team's moved it from " + m.Was.Version + " to " + m.To + " from the same releaser; new agents get " + m.To
			out["next"] = "To keep " + m.Was.Version + " for this user alone: propose_tools with action keep."
		}
	}
}
