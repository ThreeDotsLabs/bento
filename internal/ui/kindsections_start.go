package ui

import (
	"fmt"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"path/filepath"
	"strings"

	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/settingsview"
	"github.com/ThreeDotsLabs/bento/internal/ui/shipview"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

var useSections = []rowSection{
	{name: "source", full: func(u *UI, gtx layout.Context, x *uiview.RowView) layout.Dimensions {
		return u.usePicker(gtx, x.Card, x.It, x.R, x.Id)
	}},
	{name: "runs", lines: func(u *UI, x *uiview.RowView) []uiview.MergeLine { return u.useRunsSeen(x.It) }},
	{name: "borrows", lines: func(u *UI, x *uiview.RowView) []uiview.MergeLine { return u.UseBorrows(x.It) }},
}

func (u *UI) useRunsSeen(it core.ApprovalItem) []uiview.MergeLine {
	lines := u.useRuns(it)
	if pick, _ := core.ParseUsePick(it.Param(core.UseParamPick)); pick.Space == "" {
		if seen := u.state.NewSpaceSeenBy(useNewName(it)); seen != "" {
			lines = append(lines, uiview.FactLine("seenby", "Seen by", seen))
		}
	}
	return lines
}

func useNewName(it core.ApprovalItem) string {
	if n := it.Param(core.UseParamName); n != "" {
		return n
	}
	_, name, _ := strings.Cut(it.Param(core.UseParamRepo), "/")
	if name == "" {
		name = filepath.Base(it.Param(core.UseParamPath))
	}
	return name
}

func (u *UI) useRuns(it core.ApprovalItem) []uiview.MergeLine {
	pick, _ := core.ParseUsePick(it.Param(core.UseParamPick))
	o, _ := it.PickedOption()
	switch {
	case pick.Clone:
		agentWords := "claude, as bento starts it"
		if g := it.Param(core.UseParamGuard); g != "" {
			agentWords = "its files name " + g + ": it starts only once you pick it or plain claude"
		}
		return []uiview.MergeLine{uiview.WarnLine("trust", "Runs", "someone else's files: each of their scripts asks before it first runs on your Mac · its agent: "+agentWords),
			uiview.WarnLine("file", "space.yml", core.CloneWaitsWords)}
	case pick.Folder != "":
		f, ok := it.NewSpaceFactsOf(filepath.Clean(uiview.ExpandHomeUI(u.Home(), pick.Folder)))
		if !ok {
			return []uiview.MergeLine{uiview.WarnLine("trust", "Runs", "the folder's files: each of their scripts asks before it first runs on your Mac")}
		}
		where, _ := shipview.RunsInWords(f.Sandbox, agent.SkipsPermissions(f.Command))
		lines := []uiview.MergeLine{uiview.WarnLine("trust", "Runs", f.Command+" · "+where+" · its scripts ask before they first run on your Mac")}
		if w := f.WaitsWords(); w != "" {
			lines = append(lines, uiview.WarnLine("file", "space.yml", w))
		}
		return lines
	case pick.Space != "":
		sp, ok := u.state.Space(pick.Space)
		if !ok {
			return []uiview.MergeLine{uiview.WarnLine("gone", "Runs", "the space is gone")}
		}
		cmd := kit.CmpOr(kit.CmpOr(o.Command, u.SpaceConfigOf(sp, u.now).Agent.Command), string(core.AgentClaude))
		where, amber := shipview.RunsInWords(sp.Sandbox, agent.SkipsPermissions(cmd))
		trust := "its scripts ask before they first run on your Mac"
		if n := settingsview.AllowedScripts(u.state.Sandboxing, sp.Repo()); n > 0 {
			trust = fmt.Sprintf("%d of its scripts allowed on your Mac", n)
		}
		line := uiview.FactLine("trust", "Runs", sp.Name+" as it is set up: "+cmd+" · "+where+" · "+trust)
		if amber {
			line = uiview.WarnLine("trust", "Runs", line.Text)
		}
		return []uiview.MergeLine{line}
	}
	return []uiview.MergeLine{uiview.WarnLine("pick", "Runs", "nothing until you pick where the work happens")}
}

func (u *UI) UseBorrows(it core.ApprovalItem) []uiview.MergeLine {
	pick, _ := core.ParseUsePick(it.Param(core.UseParamPick))
	o, _ := it.PickedOption()
	switch {
	case pick.Clone:
		lenders := it.Lenders()
		if len(lenders) > 3 {
			lenders = lenders[:3]
		}
		if len(lenders) == 0 {
			return []uiview.MergeLine{uiview.FactLine("borrows", "Borrows", "nothing: no checkout on this Mac has its objects, so the clone downloads everything")}
		}
		return []uiview.MergeLine{uiview.OkLine("borrows", "Borrows", "the git objects of "+uiview.AndWords(lenders)+", then fetches the rest; the clone stands alone after it")}
	case pick.Folder != "":
		return []uiview.MergeLine{uiview.FactLine("borrows", "Borrows", "nothing: "+uiview.TildeUI(u.Home(), pick.Folder)+" becomes a space as it is")}
	case pick.Space != "":
		return []uiview.MergeLine{uiview.FactLine("borrows", "Borrows", "nothing: the work is a worktree beside "+kit.CmpOr(o.Path, "its checkout"))}
	}
	return nil
}

var remoteSections = []rowSection{
	{name: "url", lines: func(u *UI, x *uiview.RowView) []uiview.MergeLine {
		url := x.It.Param(core.AddRemoteParamURL)
		if url == "" {
			return []uiview.MergeLine{uiview.FactLine("url", "Writes", "reading which address origin uses…")}
		}
		kind := "HTTPS"
		if remoteIsSSH(url) {
			kind = "SSH"
		}
		u.NoteDrawn(x.Card.ID, x.It.ID, core.AddRemoteParamURL, url)
		return []uiview.MergeLine{uiview.FactLine("url", "Writes", url+" · "+kind+", as origin is · into the repository's git config, as remote "+x.It.Param("name"))}
	}},
	{name: "for", lines: func(u *UI, x *uiview.RowView) []uiview.MergeLine {
		if why := strings.TrimSpace(x.It.Param("why")); why != "" {
			return []uiview.MergeLine{uiview.FactLine("for", "For", u.CardCallee(x.Card)+": “"+why+"”")}
		}
		for _, other := range x.Card.Items {
			if other.Kind == core.KindCreateWorktree && other.ID != x.It.ID {
				return []uiview.MergeLine{uiview.FactLine("for", "For", "the work below: a push to "+x.It.Param("remote")+" is one of the places it could go")}
			}
		}
		return []uiview.MergeLine{uiview.FactLine("for", "For", "fetching and pushing "+x.It.Param("remote")+" by the name "+x.It.Param("name"))}
	}},
	{name: "remotes", lines: func(u *UI, x *uiview.RowView) []uiview.MergeLine {
		have := strings.TrimSpace(x.It.Param(core.AddRemoteParamHave))
		switch {
		case have == "" && x.It.Param(core.AddRemoteParamURL) == "":
			return []uiview.MergeLine{uiview.FactLine("remotes", "Has", "reading the repository's remotes…")}
		case have == "":
			return []uiview.MergeLine{uiview.FactLine("remotes", "Has", "no remote yet")}
		}
		return []uiview.MergeLine{uiview.FactLine("remotes", "Has", strings.ReplaceAll(have, "\n", " · "))}
	}},
}

func remoteIsSSH(url string) bool {
	return strings.HasPrefix(url, "ssh://") || !strings.Contains(url, "://") && strings.Contains(url, "@") && strings.Contains(url, ":")
}

var worktreeSections = []rowSection{
	{name: "message", whole: true, shows: func(_ *UI, _ core.ApprovalCard, it core.ApprovalItem) bool { return !core.NoAgent(it) }},
	{name: "agent", lines: func(u *UI, x *uiview.RowView) []uiview.MergeLine {
		return []uiview.MergeLine{u.worktreeAgentLine(x.Card, x.It)}
	}, shows: continueNotShows},
	{name: "model", lines: func(_ *UI, x *uiview.RowView) []uiview.MergeLine {
		return []uiview.MergeLine{uiview.FactLine("model", "Model", startModelWords(x.It))}
	}, shows: func(u *UI, card core.ApprovalCard, it core.ApprovalItem) bool {
		return continueNotShows(u, card, it) && !core.NoAgent(it) && startModelWords(it) != ""
	}},
	{name: "images", lines: imageLines, whole: true, shows: func(_ *UI, _ core.ApprovalCard, it core.ApprovalItem) bool { return it.Param(core.ParamImages) != "" }},
	{name: "who", full: (*UI).continueWho, shows: continueShows},
	{name: "files", full: (*UI).continueFiles, shows: continueShows, whole: true},
	{name: "open", full: (*UI).continueOpen, shows: continueShows, whole: true},
	{name: "grants", full: (*UI).continueGrants, shows: continueShows, whole: true},
	{name: "kept", lines: keptLines, shows: func(_ *UI, _ core.ApprovalCard, it core.ApprovalItem) bool { return core.InWorktree(it) }},
	{name: "reads", whole: true, shows: func(u *UI, _ core.ApprovalCard, it core.ApprovalItem) bool {
		return !core.NoAgent(it) && kit.CmpOr(it.Param(core.ParamReads), shipview.ReadLine(it)) != ""
	}},
	{name: "where", whole: true, shows: func(u *UI, _ core.ApprovalCard, it core.ApprovalItem) bool {
		words, _ := pushesWords(it, false)
		return words != ""
	}},
}

func imageLines(_ *UI, x *uiview.RowView) []uiview.MergeLine {
	var names []string
	for i, path := range strings.Split(x.It.Param(core.ParamImages), "\n") {
		names = append(names, core.ImageToken(i+1)+" "+filepath.Base(path))
	}
	return []uiview.MergeLine{uiview.FactLine("images", "Images", strings.Join(names, " · "))}
}

func keptLines(_ *UI, x *uiview.RowView) []uiview.MergeLine {
	kept := core.KeptFiles(x.It)
	who, left := "no agent in it", "as you left them"
	if others := x.It.Param(core.ParamBeside); others != "" {
		who, left = others+" works in it: both work on its files", "as they are"
	}
	where := uiview.FactLine("worktree", "Worktree", x.It.Param("branch")+" at "+x.It.Param(core.ParamInWorktree)+" · "+who)
	if len(kept) == 0 {
		return []uiview.MergeLine{where, uiview.FactLine("files", "Keeps", "nothing uncommitted: no file is touched")}
	}
	return []uiview.MergeLine{where, uiview.FactLine("files", "Keeps", strings.Join(kept, ", ")+" · uncommitted, "+left)}
}

func startModelWords(it core.ApprovalItem) string {
	var words []string
	if m := it.Param("model"); m != "" {
		words = append(words, m)
	}
	if e := it.Param("effort"); e != "" {
		words = append(words, "effort "+e)
	}
	return strings.Join(words, " · ")
}

func (u *UI) worktreeAgentLine(card core.ApprovalCard, it core.ApprovalItem) uiview.MergeLine {
	if core.NoAgent(it) {
		return uiview.FactLine("agent", "Agent", "none · nothing starts in it and nothing is typed")
	}
	mode := "default mode"
	if it.Param("mode") == "plan" {
		mode = "plan mode"
	}
	if b := core.StartBudgetWords(it.Param("budget")); b != "" {
		mode += " · " + b
	}
	name := uiview.FirstMessageAgent(card, it)
	if place := core.RowPlace(it); place != "" {
		where := "Docker on " + place
		if sp, ok := u.state.Space(core.ID(it.Param("space"))); ok {
			where += remEnvRuleWords(sp.Sandbox)
		}
		line := uiview.FactLine("agent", "Agent", name+" · "+mode+" · "+where)
		if it.Param("budget") == core.BudgetParamUnlimited {
			line = uiview.WarnLine("agent", "Agent", line.Text)
		}
		return line
	}
	sb := core.Sandbox{Type: u.state.Sandboxing.DefaultType}
	cmd := name
	if use, ok := card.UseRow(); ok {
		if words, amber, note := u.startRunsIn(use, cmd); words != "" {
			line := uiview.FactLine("agent", "Agent", name+" · "+mode+" · "+words+" ("+note+")")
			if amber || it.Param("budget") == core.BudgetParamUnlimited {
				line = uiview.WarnLine("agent", "Agent", line.Text)
			}
			return line
		}
	} else if sp, ok := u.state.Space(core.ID(it.Param("space"))); ok {
		sb = sp.Sandbox
		if it.Param("agent") == "" {
			cmd = kit.CmpOr(u.SpaceConfigOf(sp, u.now).Agent.Command, name)
		}
		if t, picked := core.SandboxTypeByKey(it.Param("sandbox")); picked && it.Param("sandbox") != "" {
			if sandbox.LooserPick(sp.Sandbox, t) && it.Param(core.ParamLooserThan) != "" {
				return uiview.FactLine("agent", "Agent", name+" · "+mode+" · later tabs in this worktree run in "+sp.Sandbox.Type.Name())
			}
			if sandbox.LooserPick(sp.Sandbox, t) {
				return uiview.WarnLine("agent", "Agent", name+" · "+mode+" · "+uiview.SandboxPickWords(name, sp.Name, sp.Sandbox.Type, t))
			}
			sb = sandbox.Pick(sp.Sandbox, t, core.NetOpen)
			mode += " · its tab in " + t.Name()
		}
	}
	words, amber := shipview.RunsInWords(sb, agent.SkipsPermissions(cmd))
	line := uiview.FactLine("agent", "Agent", name+" · "+mode+" · "+words)
	if amber || it.Param("budget") == core.BudgetParamUnlimited {
		line = uiview.WarnLine("agent", "Agent", line.Text)
	}
	return line
}

func (u *UI) worktreeOnCard(gtx layout.Context, card core.ApprovalCard, it core.ApprovalItem, large bool) layout.Dimensions {
	if shipview.StartsFromLink(it) && shipview.IsPlan(card) && !(u.CardWidgets(card.ID).Look && card.Open()) {
		return u.PlanRow(gtx, card, it, large)
	}
	if shipview.StartsFromLink(it) && !(u.CardWidgets(card.ID).Look && card.Open()) {
		return u.startOnCard(gtx, card, it, large)
	}
	if u.CardWidgets(card.ID).Look && card.Open() {
		return u.worktreeOnCardLook(gtx, card, it, large)
	}
	return u.ApprovalRow(gtx, card, it, large)
}

func remEnvRuleWords(sb core.Sandbox) string {
	switch sb.Network {
	case core.NetUnset:
		return ""
	case core.NetOpen, core.NetHost:
		return " · Docker's own network"
	}
	return " · " + sandbox.NetworkName(sb.Network)
}
