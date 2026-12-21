package core

import (
	"cmp"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/said"
)

type FeedbackFacts struct {
	Release, Commit, System, Arch string
	Mac                           bool
	Screen                        FeedbackScreen
	Agent                         *FeedbackAgent
	Failure                       *FeedbackFailure
	Crash, Crashed                string
	Feature                       string
	Home                          string
	Names                         []PrivateName
}

type FeedbackScreen struct {
	Tab     []PaneKind
	Windows []string
	Dialog  string
}

type FeedbackAgent struct {
	Program      AgentKind
	Version      string
	Sandbox      SandboxType
	Engine       string
	Remote       bool
	Account      AccountKind
	RemoteSignIn bool
}

type FeedbackFailure struct {
	Kind           FailureKind
	Sentence       string
	Said           string
	By             string
	Output         string
	At             time.Time
	Crash, Crashed string
}

func (f *FeedbackFacts) WithFailure(fl FeedbackFailure) {
	if fl.Crash != "" {
		f.Crash, f.Crashed = fl.Crash, cmp.Or(fl.Crashed, "A part")
		return
	}
	f.Failure = &fl
}

const FeedbackFailureLines = 50

func FeedbackRows(f FeedbackFacts) []FeedbackRow {
	rows := []FeedbackRow{
		{Kind: FeedbackRowSystem, Name: "bento and system", Words: f.systemWords(), Ticked: true},
		{Kind: FeedbackRowWhere, Name: "Where you were", Words: f.Screen.words(), Ticked: true},
	}
	if f.Agent != nil {
		rows = append(rows, FeedbackRow{Kind: FeedbackRowSetup, Name: "The agent's setup", Words: f.Agent.words(f.Mac), Ticked: true})
	}
	if fl := f.Failure; fl != nil {
		rows = append(rows, FeedbackRow{Kind: FeedbackRowFailure, Name: "The failure", Words: joined(f.clean(fl.Sentence)), Lines: f.failureLines(fl), Ticked: true})
	}
	if f.Crash != "" {
		rows = append(rows, FeedbackRow{Kind: FeedbackRowCrash, Name: "The crash report", Words: cmp.Or(f.Crashed, "A part") + " couldn't be drawn", Lines: f.clean(strings.TrimRight(f.Crash, "\n")), Ticked: true})
	}
	if f.Feature != "" {
		rows = append(rows, FeedbackRow{Kind: FeedbackRowFeature, Name: "The feature", Words: f.Feature, Ticked: true})
	}
	return rows
}

func FeedbackRowsNow(rows []FeedbackRow, began, now string) []FeedbackRow {
	if began == "" || now == "" || began == now {
		return rows
	}
	out := slices.Clone(rows)
	for i, r := range out {
		if r.Kind != FeedbackRowSystem {
			continue
		}
		_, rest, _ := strings.Cut(r.Words, " · ")
		out[i].Words = "bento " + began + " then, " + now + " now"
		if rest != "" {
			out[i].Words += " · " + rest
		}
	}
	return out
}

func (f FeedbackFacts) systemWords() string {
	b := "bento " + cmp.Or(f.Release, "built from source")
	if f.Commit != "" {
		b += " (" + f.Commit + ")"
	}
	parts := []string{b}
	for _, p := range []string{f.System, f.Arch} {
		if p != "" {
			parts = append(parts, p)
		}
	}
	return strings.Join(parts, " · ")
}

var paneKindWords = map[PaneKind]string{
	PaneAgent:     "an agent tab",
	PaneShell:     "a shell tab",
	PaneTask:      "a new task's tab",
	PaneConcierge: "the Concierge's tab",
	PaneDiff:      "a diff tab",
	PaneEditor:    "an editor tab",
	PaneGitHub:    "a code-host tab",
	PaneCommit:    "a commit tab",
	PanePR:        "a pull request tab",
	PaneLogs:      "a logs tab",
	PaneRemEnv:    "a remote environment's tab",
	PanePerf:      "the Performance tab",
	PanePushed:    "a pushed tab",
	PaneSandboxes: "the Sandboxes tab",
	PaneRun:       "a Run tab",
	PaneSignIn:    "a sign-in tab",
	PaneShip:      "a Ship tab",
	PaneUsage:     "the Usage tab",
	PaneWhatsNew:  "the What's New tab",
	PaneFeedback:  "the Share Feedback tab",
}

func (sc FeedbackScreen) words() string {
	var parts []string
	switch kinds := sc.Tab; {
	case len(kinds) == 0:
		parts = append(parts, "no tab open")
	case len(kinds) == 1:
		parts = append(parts, cmp.Or(paneKindWords[kinds[0]], "a tab"))
	default:
		var ws []string
		for _, k := range kinds {
			w := cmp.Or(paneKindWords[k], "a tab")
			ws = append(ws, strings.TrimSuffix(w, " tab"))
		}
		parts = append(parts, "a tab split in "+fmt.Sprint(len(kinds))+": "+andList(ws))
	}
	if len(sc.Windows) > 0 {
		parts = append(parts, andList(sc.Windows)+" open")
	}
	if sc.Dialog != "" {
		parts = append(parts, sc.Dialog)
	}
	parts[0] = upperFirst(parts[0])
	return strings.Join(parts, " · ")
}

var knownEngines = []string{"OrbStack", "Docker Desktop", "Colima", "Rancher Desktop", "Podman Desktop", "Lima"}

func (ag FeedbackAgent) words(mac bool) string {
	prog := ag.Program.Display()
	if ag.Version != "" {
		prog += " " + ag.Version
	}
	var where string
	switch ag.Sandbox {
	case SandboxMac:
		where = "the Mac's sandbox"
	case SandboxDocker:
		where = "Docker sandbox"
		if slices.Contains(knownEngines, ag.Engine) && !ag.Remote {
			where += " on " + ag.Engine
		}
	case SandboxVM:
		where = "Private VM sandbox"
	default:
		where = "no sandbox"
	}
	if ag.Remote {
		if ag.Sandbox == SandboxNone {
			where = "on a remote environment"
		} else {
			where += " on a remote environment"
		}
	}
	return prog + " · " + upperFirst(where) + " · " + ag.accountWords(mac)
}

func (ag FeedbackAgent) accountWords(mac bool) string {
	switch {
	case ag.RemoteSignIn:
		return "the remote environment's own sign-in"
	case ag.Account == AccountPlan:
		switch ag.Program {
		case AgentClaude, "":
			return "a Claude plan"
		case AgentCodex:
			return "a ChatGPT plan"
		}
		return "a plan"
	case ag.Account == AccountAPIKey:
		return "an API key"
	case ag.Account == AccountGateway:
		return "a gateway"
	}
	if mac {
		return "this Mac's sign-in"
	}
	return "this computer's sign-in"
}

func (f FeedbackFacts) failureLines(fl *FeedbackFailure) string {
	var out []string
	if fl.Said != "" {
		by := cmp.Or(fl.By, "It")
		out = append(out, by+" said: "+fl.Said)
	}
	lines := said.Lines(KeepOutput(fl.Output))
	if cut := len(lines) - FeedbackFailureLines; cut > 0 {
		out = append(out, fmt.Sprintf("… the first %d lines aren't kept", cut))
		lines = lines[cut:]
	}
	out = append(out, lines...)
	return f.clean(strings.Join(out, "\n"))
}

func (f FeedbackFacts) clean(s string) string {
	return CleanForFeedback(s, f.Home, f.Names)
}

type NameKind string

const (
	NameSpace    NameKind = "space"
	NameWorktree NameKind = "worktree"
	NameBranch   NameKind = "branch"
	NameTab      NameKind = "tab"
	NameAgent    NameKind = "agent"
	NameRemEnv   NameKind = "remote environment"
	NameAddress  NameKind = "address"
	NameKey      NameKind = "key"
)

var NameKinds = []NameKind{NameSpace, NameWorktree, NameBranch, NameTab, NameAgent, NameRemEnv, NameAddress, NameKey}

func (k NameKind) Hidden() string { return "‹" + string(k) + "›" }

type PrivateName struct {
	Text string
	Kind NameKind
}

func CleanForFeedback(s, home string, names []PrivateName) string {
	if s == "" {
		return s
	}
	ns := slices.Clone(names)
	slices.SortStableFunc(ns, func(a, b PrivateName) int { return cmp.Compare(len(b.Text), len(a.Text)) })
	for _, n := range ns {
		if strings.HasPrefix(n.Text, "/") || strings.HasPrefix(n.Text, "~/") {
			s = strings.ReplaceAll(s, n.Text, n.Kind.Hidden())
			continue
		}
		if !privateName(n.Text) || !strings.Contains(s, n.Text) {
			continue
		}
		s = wordRe(n.Text).ReplaceAllString(s, "${1}"+n.Kind.Hidden()+"${2}")
	}
	if home != "" && home != "/" {
		s = strings.ReplaceAll(s, strings.TrimSuffix(home, "/"), "~")
	}
	return said.Scrub(s)
}

func privateName(n string) bool {
	if len([]rune(n)) < 3 {
		return false
	}
	switch strings.ToLower(n) {
	case "main", "master", "trunk", "develop", "dev", "default", "bento":
		return false
	}
	return !AgentKind(strings.ToLower(n)).BuiltIn()
}

func wordRe(n string) *regexp.Regexp {
	return regexp.MustCompile(`(^|[^\p{L}\p{N}_])` + regexp.QuoteMeta(n) + `($|[^\p{L}\p{N}_])`)
}

func joined(s string) string { return strings.Join(strings.Fields(s), " ") }

func (s *State) PrivateNames() []PrivateName {
	kinds := map[string]NameKind{}
	var order []string
	add := func(k NameKind, xs ...string) {
		for _, x := range xs {
			x = strings.TrimSpace(x)
			if x == "" {
				continue
			}
			had, ok := kinds[x]
			if !ok {
				order = append(order, x)
			}
			if !ok || slices.Index(NameKinds, k) < slices.Index(NameKinds, had) {
				kinds[x] = k
			}
		}
	}
	for i := range s.Spaces {
		sp := &s.Spaces[i]
		add(NameSpace, sp.Name, sp.Path, sp.RepoPath)
		for j := range sp.Worktrees {
			wt := &sp.Worktrees[j]
			add(NameWorktree, wt.Name, wt.Path)
			add(NameWorktree, wt.Earlier...)
			add(NameBranch, wt.Branch)
			for k := range wt.Tabs {
				add(NameTab, wt.Tabs[k].Title)
			}
		}
	}
	for _, ag := range s.Agents {
		add(NameAgent, ag.Name)
	}
	for _, r := range s.Settings.RemEnvs {
		add(NameRemEnv, r.Name)
		add(NameAddress, r.Target.Dest)
		add(NameAddress, strings.Split(r.Target.Jump, ",")...)
		add(NameKey, r.Target.Key)
	}
	out := make([]PrivateName, 0, len(order))
	for _, x := range order {
		out = append(out, PrivateName{Text: x, Kind: kinds[x]})
	}
	return out
}

func (s *State) FeedbackAgentOf(paneID ID) *FeedbackAgent {
	p := s.pane(paneID)
	if p == nil || p.Kind != PaneAgent {
		return nil
	}
	kind := s.paneKind(paneID)
	ag := &FeedbackAgent{Program: kind, Sandbox: p.Sandbox.Type}
	for _, f := range s.AgentsFound {
		if AgentKind(f.Word) == kind {
			ag.Version = f.Version
		}
	}
	if pl, ok := s.PlaceOfPane(paneID); ok {
		ag.Remote = pl.remote()
	}
	if ag.Sandbox == SandboxDocker && !ag.Remote {
		for _, e := range s.Engines {
			if e.OnThisMac() && slices.Contains(knownEngines, e.Name) {
				ag.Engine = e.Name
				break
			}
		}
	}
	if _, own := s.OwnSignIn(paneID); own {
		ag.RemoteSignIn = true
	} else if a, ok := s.PaneAccount(paneID); ok {
		ag.Account = a.Kind
	}
	return ag
}
