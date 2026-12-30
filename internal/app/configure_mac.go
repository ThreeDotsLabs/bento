package app

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/concierge"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/detect"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
	"github.com/ThreeDotsLabs/bento/internal/spacesettings"
	"github.com/ThreeDotsLabs/bento/internal/worktree"
)

type draftRows struct {
	typed, root string
	runs        core.SandboxType
	git         bool
	missing     bool
	set         *spacesettings.Space
}

func (a *App) readDraftRows(ctx context.Context, caller concierge.Caller, raw json.RawMessage) (*draftRows, error) {
	var args struct {
		Folder string `json:"folder"`
		Runs   string `json:"runs"`
	}
	if err := decode(raw, &args); err != nil {
		return nil, err
	}
	typed := placeTyped(args.Folder)
	if caller.Agent() && (typed != "" || strings.TrimSpace(args.Runs) != "") {
		return nil, errors.New("folder is the Concierge's: pass space for your space's rows")
	}
	if typed == "" {
		if strings.TrimSpace(args.Runs) != "" {
			return nil, errors.New("runs goes with folder: the rows of a space not made yet")
		}
		return nil, nil
	}
	runs, named := core.SandboxType(""), strings.TrimSpace(args.Runs) != ""
	if named {
		var ok bool
		if runs, ok = sandboxOfRuns(strings.TrimSpace(args.Runs)); !ok {
			return nil, fmt.Errorf("runs is one of %s, not %q", strings.Join(concierge.RunsWords, ", "), args.Runs)
		}
		if !sandbox.OnThisOS(runs) {
			return nil, macSandboxOffThisOS()
		}
	}
	var seen newSpaceSeen
	var dest string
	var linkErr error
	if err := a.onLoop(ctx, func() {
		seen = a.newSpaceSeen()
		if isLink(typed) {
			dest, _, linkErr = a.cloneDest(typed)
		}
	}); err != nil {
		return nil, err
	}
	if linkErr != nil {
		return nil, linkErr
	}
	root, typed, err := a.macFolder(typed)
	if err != nil {
		return nil, err
	}
	d := &draftRows{typed: typed, root: root, git: true}
	if isLink(typed) {
		d.root = filepath.Clean(expandPath(a.Files, dest))
	}
	var team, you []byte
	if a.onDisk(d.root) {
		r, err := a.Worktrees.Inspect(d.root)
		switch {
		case errors.Is(err, worktree.ErrMissing):
			return nil, errors.New(core.FolderMissing(typed))
		case errors.Is(err, worktree.ErrNotFolder):
			return nil, errors.New(core.FolderIsFile(typed))
		case err != nil:
			return nil, err
		}
		d.root, d.git = r.Root, r.Git
		team, _ = spacefile.ReadIn(a.Files, d.root, filepath.Join(d.root, spacefile.Project.Rel()))
		if a.askGitLocal(d.root).verdict == spacefile.LocalMine {
			you, _ = spacefile.ReadIn(a.Files, d.root, filepath.Join(d.root, spacefile.Mine.Rel()))
		}
	} else if !isLink(typed) {
		d.git, d.missing = false, true
	}
	st := seen.settings
	var sb core.Sandbox
	switch {
	case named:
		st.DefaultType = runs
		if runs != core.SandboxNone {
			sb = sandbox.NewSpaceSandbox(st, func(core.SandboxType) bool { return true })
		}
	default:
		det := seen.det
		if !seen.detected && st.DefaultType != core.SandboxNone {
			det = a.sandboxDetect()(ctx)
		}
		sb = sandbox.NewSpaceSandbox(st, func(t core.SandboxType) bool { return det.Runs(t, st.Engine) })
		if f, err := spacefile.FromText(team, you); err == nil && f.HasSandbox {
			sb = f.Sandbox
		}
	}
	d.runs = sb.Type
	d.set = spacesettings.FromTexts(d.root, team, spacesettings.NewSpaceYou(team, you, sb), nil)
	return d, nil
}

type macOut struct {
	Sandboxes    []macSandboxOut `json:"sandboxes"`
	NewSpacesRun string          `json:"new_spaces_run"`
	Agents       []macAgentOut   `json:"agents"`
	GitHub       macGitHubOut    `json:"github"`
	GitLab       []macGitLabOut  `json:"gitlab"`
	Concierge    string          `json:"concierge"`
	Where        string          `json:"where"`
	Next         string          `json:"next,omitempty"`
	Folders      []macFolderOut  `json:"folders"`
}

type macFolderOut struct {
	Path  string `json:"path"`
	Agent string `json:"agent"`
	Last  string `json:"last_ran"`
}

type macSandboxOut struct {
	Runs      string `json:"runs"`
	Name      string `json:"name"`
	Available bool   `json:"available"`
	Detail    string `json:"detail,omitempty"`
}

type macAgentOut struct {
	Name      string `json:"name"`
	Program   string `json:"program"`
	Installed bool   `json:"installed"`
	Path      string `json:"path,omitempty"`
	Version   string `json:"version,omitempty"`
}

type macGitHubOut struct {
	SignedIn bool   `json:"signed_in"`
	Login    string `json:"login,omitempty"`
	Note     string `json:"note"`
}

type macGitLabOut struct {
	Host     string `json:"host"`
	SignedIn bool   `json:"signed_in"`
	Login    string `json:"login,omitempty"`
	Note     string `json:"note"`
}

func (a *App) checkMac(ctx context.Context, caller concierge.Caller) (any, error) {
	var seen newSpaceSeen
	var candidates []core.FoundAgent
	var runsOn, next string
	var auth AuthState
	var gitlabs []forge.HostSignIn
	var spaces []core.Space
	if err := a.onLoop(ctx, func() {
		spaces = slices.Clone(a.State.Spaces)
		auth = a.GitHubAuth()
		gitlabs = a.GitLabSignIns()
		seen = a.newSpaceSeen()
		candidates = a.State.AgentCandidates()
		runsOn = a.State.ConciergeKind().Display()
		if !caller.Agent() {
			next = a.macStep()
		}
	}); err != nil {
		return nil, err
	}
	det := seen.det
	if !seen.detected {
		det = a.sandboxDetect()(ctx)
	}
	out := macOut{NewSpacesRun: runsWord(seen.settings.DefaultType), Next: next, Concierge: runsOn + " (the program this conversation runs on)",
		Where: "Settings › Sandboxing (sandboxes, and what new spaces run in), Settings › Accounts (agent programs and their sign-ins), Settings › GitHub (the sign-in), Settings › GitLab (a sign-in per GitLab)"}
	for _, t := range []core.SandboxType{core.SandboxNone, core.SandboxMac, core.SandboxDocker, core.SandboxVM} {
		s := macSandboxOut{Runs: runsWord(t), Name: sandbox.PresetOf(t).Name(), Available: det.Runs(t, seen.settings.Engine)}
		s.Detail = sandboxDetail(det, t, seen.settings.Engine)
		out.Sandboxes = append(out.Sandboxes, s)
	}
	find := a.FindProgram
	if find == nil {
		find = a.findProgram
	}
	for _, c := range candidates {
		if !c.BuiltIn {
			continue
		}
		ag := macAgentOut{Name: c.Name, Program: c.Word, Path: find(c.Word)}
		ag.Installed = ag.Path != ""
		if ag.Installed {
			ag.Version = a.programVersion(core.AgentKindOf(c.Word), ag.Path)
		}
		out.Agents = append(out.Agents, ag)
	}
	out.GitHub = macGitHubOut{SignedIn: auth.LoggedIn, Login: auth.Login,
		Note: "only the user signs in, by hand: Settings › GitHub › " + core.GitHubSignInLabel}
	if !out.GitHub.SignedIn {
		out.GitHub.Note = "not signed in: " + out.GitHub.Note
	}
	out.GitLab = []macGitLabOut{}
	for _, h := range gitlabs {
		g := macGitLabOut{Host: h.Host, SignedIn: h.Auth.LoggedIn, Login: h.Auth.Login,
			Note: "only the user signs in, by hand: Settings › GitLab › " + core.GitLabSignInLabel}
		if !g.SignedIn {
			g.Note = "not signed in: " + g.Note
		}
		out.GitLab = append(out.GitLab, g)
	}
	out.Folders = a.macFolders(spaces)
	return out, nil
}

func (a *App) macFolders(spaces []core.Space) []macFolderOut {
	skip := a.ranFoldersSkip()
	found := agent.RanFolders(agent.FolderReading{Files: a.Files, Query: a.sqliteQuery})
	out := []macFolderOut{}
	for _, f := range core.RanFoldersShown(core.RanFoldersThere(found, a.projectPlace, skip), spaces) {
		out = append(out, macFolderOut{Path: f.Path, Agent: string(f.Agent), Last: f.At.UTC().Format(time.RFC3339)})
	}
	return out
}

func sandboxDetail(det detect.Detection, t core.SandboxType, engine string) string {
	switch t {
	case core.SandboxNone:
		return "no sandbox: agents run as the user, with their files and keys"
	case core.SandboxMac:
		if det.Mac.Available {
			return "built into macOS"
		}
		return cmp.Or(det.Mac.Detail, "not available on this Mac")
	case core.SandboxDocker:
		if e, ok := det.Engine(engine); ok {
			return strings.TrimSpace(e.Name + " " + e.Version + " is running")
		}
		for _, e := range det.Engines {
			if e.Err != "" {
				return e.Name + ": " + e.Err
			}
			if e.TooOld {
				return e.Name + " is too old"
			}
			if !e.Running {
				return e.Name + " is installed, not running"
			}
		}
		return "no Docker engine found"
	case core.SandboxVM:
		if det.Lima.Installed {
			return "Lima is installed (Private VM, Beta)"
		}
		return "Lima is not installed (Private VM, Beta)"
	}
	return ""
}

func (a *App) programVersion(kind core.AgentKind, path string) string {
	check := a.CheckClaude
	if check == nil {
		check = func(command string) agent.CheckResult { return agent.CheckProvider(a.Files, kind, command) }
	}
	return check(path).Version
}
