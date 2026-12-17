package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/toolread"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/tools"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
)

var headerRe = regexp.MustCompile(`^[A-Za-z0-9-]+$`)

func (a *App) ownExtras(ctx context.Context, sp core.Space, it toolItem, req *FreezeRequest) (core.OwnTool, []core.ToolFact, error) {
	var own core.OwnTool
	var facts []core.ToolFact
	for _, f := range [][2]string{{"source", it.Source}, {"version_list_url", it.VersionListURL}} {
		what, u := f[0], f[1]
		if strings.HasPrefix(u, "https://") {
			if why := spacefile.HTTPSProblem(u); why != "" {
				return own, nil, errors.New(what + " " + why)
			}
		}
	}
	if !it.ownExtras() {
		return own, nil, nil
	}
	if it.Header != "" && it.SignIn == "" {
		return own, nil, errors.New("header goes with sign_in: the secret whose value it carries")
	}
	if it.SignIn != "" {
		own.SignIn, own.Header = it.SignIn, it.Header
		name, _ := tools.SignInHeader(own)
		if !headerRe.MatchString(name) {
			return own, nil, fmt.Errorf("header %q: its name is one word, like Authorization or X-Api-Key, then a colon and the scheme (Authorization: Bearer)", it.Header)
		}
		req.SignIn = it.SignIn
		host := sourceHost(it.Source)
		if it.SignIn == core.SignInGitHub {
			if a.currentToken() == "" {
				return own, nil, errors.New("sign_in github needs bento signed in to GitHub: the user signs in in Settings › GitHub")
			}
			facts = append(facts, core.ToolFact{Name: "Sign-in", Text: core.SignInGitHubAllows(it.Name, cmpOr(strings.TrimPrefix(it.Source, "github:"), host), sp.Name)})
		} else {
			if !strings.HasPrefix(it.Source, "https://") {
				return own, nil, errors.New("a secret signs in an https address's download; a GitHub release signs in with sign_in github")
			}
			sec, approved, err := a.toolSecret(ctx, sp, it.SignIn)
			if err != nil {
				return own, nil, err
			}
			read := func(core.Secret) error { return errors.New("nothing says it may be read") }
			_ = a.onLoop(ctx, func() { read = secretsMay(sp, settingsSnapshot(a.State.Sandboxing)).Read })
			hdr, err := a.signInHeader(ctx, toolread.OwnFilesRequest{Space: sp.ID, Name: it.Name, Own: own, Secret: &sec, Approved: approved}, expandPath(a.Files, sp.Path), read)
			if err != nil {
				return own, nil, err
			}
			req.Header = hdr
			facts = append(facts, core.ToolFact{Name: "Sign-in", Text: core.SignInAllows(sec, host, it.Name, sp.Name)})
		}
	}
	if it.VersionListURL != "" || it.VersionRegex != "" || it.VersionJSONPath != "" {
		switch {
		case !strings.HasPrefix(it.VersionListURL, "https://"):
			return own, nil, errors.New("version_list_url is the https address of a page that lists the versions")
		case (it.VersionRegex == "") == (it.VersionJSONPath == ""):
			return own, nil, errors.New("version_list_url is read with version_regex (a listing page; its first group is the version) or version_json_path (a JSON answer, like .releases[].version), one of them")
		}
		b, err := a.page(ctx, it.VersionListURL)
		if err != nil {
			return own, nil, fmt.Errorf("reading %s: %w", it.VersionListURL, err)
		}
		listed, err := tools.ListedVersions(b, it.VersionRegex, it.VersionJSONPath)
		if err != nil {
			return own, nil, err
		}
		if len(listed) == 0 {
			return own, nil, fmt.Errorf("%s lists no release that bento reads: nothing matches, or only pre-releases do. Read the page and give a pattern that finds its versions", it.VersionListURL)
		}
		own.VersionList, own.VersionRegex, own.VersionJSONPath = it.VersionListURL, it.VersionRegex, it.VersionJSONPath
		how := "the pattern " + it.VersionRegex
		if it.VersionJSONPath != "" {
			how = "the JSON path " + it.VersionJSONPath
		}
		facts = append(facts, core.ToolFact{Name: "Newer versions", Text: fmt.Sprintf("from %s read with %s: %d releases, newest %s (sorted by bento; pre-releases left out). bento's daily check says when a newer one comes; nothing changes by itself", it.VersionListURL, how, len(listed), listed[0])})
	}
	return own, facts, nil
}

func sourceHost(src string) string {
	if h := hostOfAddr(src); h != "" {
		return h
	}
	return src
}

func hostOfAddr(src string) string {
	rest, ok := strings.CutPrefix(src, "https://")
	if !ok {
		return ""
	}
	h, _, _ := strings.Cut(rest, "/")
	return h
}

func (a *App) toolSecret(ctx context.Context, sp core.Space, name string) (core.Secret, []string, error) {
	i := slices.IndexFunc(sp.Sandbox.Secrets, func(s core.Secret) bool { return s.Name == name })
	have := toolSecretsWords(sp)
	if i < 0 {
		return core.Secret{}, nil, fmt.Errorf("%s has no secret %s; %s", sp.Name, name, have)
	}
	sec := sp.Sandbox.Secrets[i]
	if sec.Delivery != core.DeliverTools {
		return sec, nil, fmt.Errorf("%s reaches the agents too, so it can't sign a download in: a sign-in takes a secret for bento's downloads only; %s", name, have)
	}
	var approved, missing []string
	err := a.onLoop(ctx, func() {
		for _, src := range sec.Sources {
			if src.Kind != core.SourceCommand {
				continue
			}
			if a.State.Sandboxing.Granted(core.GrantCommand, sp.ID, sp.Repo(), src.Value) {
				approved = append(approved, src.Value)
			} else {
				missing = append(missing, src.Value)
			}
		}
	})
	if err != nil {
		return sec, nil, err
	}
	if len(missing) > 0 {
		return sec, nil, fmt.Errorf("%s's command %q isn't approved on this Mac: the user approves its exact text in Sandbox › Secrets", name, missing[0])
	}
	return sec, approved, nil
}

func (a *App) keepRow(sp core.Space, row core.ApprovalItem, it toolItem) (core.ApprovalItem, error) {
	p := row.Params
	var was core.FrozenTool
	why := ""
	found := false
	t := &a.sbx.tools
	t.mu.Lock()
	for _, h := range t.held[sp.ID] {
		if h.Tool == it.Name {
			found, why = true, "the team's change to "+h.To+" lowers trust: "+h.Why
		}
	}
	for _, m := range t.moved[sp.ID] {
		if m.Tool == it.Name && !found {
			found, was = true, m.Was
			why = "a commit of the team's moved it to " + m.To + " from the same releaser"
			if m.By != "" {
				why += " (" + m.By + ")"
			}
		}
	}
	t.mu.Unlock()
	if !found {
		return row, fmt.Errorf("%s has no change of %s waiting or brought by the team: keep is for a tool whose team change lowered trust or a team commit moved; the user's agents have what space.yml says", sp.Name, it.Name)
	}
	if was.Version == "" {
		e, ok := a.toolLocks().Of(string(sp.ID))[it.Name]
		if !ok {
			return row, fmt.Errorf("this Mac has no files of %s to keep", it.Name)
		}
		was = e.Frozen()
	}
	if v := strings.TrimPrefix(it.Version, "v"); v != "" && v != "latest" && v != was.Version {
		return row, fmt.Errorf("%s's files before the team's change are %s, not %s: keep keeps those", it.Name, was.Version, v)
	}
	now := sp.Sandbox.Frozen[it.Name].Version
	b, _ := json.Marshal(was)
	facts := []core.ToolFact{
		{Name: "Keeps", Text: it.Name + " " + was.Version + " for you, as this Mac had it; the team's space.yml says " + cmpOr(now, "another version")},
		{Name: "Because", Text: why, Mark: core.FactWarn},
	}
	fb, _ := json.Marshal(facts)
	p[core.ToolParamSpec], p[core.ToolParamVersion], p[core.ToolParamFrozen], p[core.ToolParamFacts] = was.For, was.Version, string(b), string(fb)
	p[core.ToolParamBefore], p[core.ToolParamFile] = now, spacefile.Mine.Rel()
	row.Ref = "tool-keep:" + string(sp.ID) + ":" + it.Name
	row.Title = "Keep " + it.Name + " " + was.Version + " for you in " + sp.Name
	row.Detail = "only you, in " + spacefile.Mine.Rel() + ": your agents keep it from their next start"
	return row, nil
}

func (a *App) keepTool(root string, spaceID core.ID, name string, it core.ApprovalItem, ft core.FrozenTool) error {
	if err := spacefile.SetValue(a.Files, root, spacefile.Mine, spacefile.JoinPath("tools", name), yamlScalar(it.Param(core.ToolParamSpec))); err != nil {
		return err
	}
	if err := spacefile.SetFrozen(a.Files, root, spacefile.Mine, name, &ft); err != nil {
		return err
	}
	t := &a.sbx.tools
	t.mu.Lock()
	if t.held != nil {
		t.held[spaceID] = slices.DeleteFunc(slices.Clone(t.held[spaceID]), func(h tools.Held) bool { return h.Tool == name })
	}
	if t.moved != nil {
		t.moved[spaceID] = slices.DeleteFunc(slices.Clone(t.moved[spaceID]), func(m tools.Moved) bool { return m.Tool == name })
	}
	t.mu.Unlock()
	return nil
}

func toolSecretsWords(sp core.Space) string {
	var forTools []string
	for _, s := range sp.Sandbox.Secrets {
		if s.Delivery == core.DeliverTools {
			forTools = append(forTools, s.Name)
		}
	}
	if len(forTools) == 0 {
		return "it has none for bento's downloads: the user makes one in Sandbox › Secrets, Who gets it: Only bento's downloads of the space's own tools"
	}
	return "its secrets for bento's downloads are " + strings.Join(forTools, ", ")
}
