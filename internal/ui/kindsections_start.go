package ui

import (
	"fmt"
	"path/filepath"
	"strings"

	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/core"
)

func rowLabel(card core.ApprovalCard, it core.ApprovalItem) string {
	return "card:" + string(card.Caller) + ":row:" + string(it.ID)
}

var useSections = []rowSection{
	{name: "source", full: func(u *UI, gtx layout.Context, x *rowView) layout.Dimensions {
		return u.usePicker(gtx, x.card, x.it, x.r, x.id)
	}},
	{name: "runs", lines: func(u *UI, x *rowView) []mergeLine { return u.useRuns(x.it) }},
	{name: "borrows", lines: func(u *UI, x *rowView) []mergeLine { return u.useBorrows(x.it) }},
}

func (u *UI) useRuns(it core.ApprovalItem) []mergeLine {
	pick, _ := core.ParseUsePick(it.Param(core.UseParamPick))
	o, _ := it.PickedOption()
	switch {
	case pick.Clone:
		agentWords := "claude, as bento starts it"
		if g := it.Param(core.UseParamGuard); g != "" {
			agentWords = "its files name " + g + ": it starts only once you pick it or plain claude"
		}
		return []mergeLine{warnLine("trust", "Runs", "someone else's files: each of their scripts asks before it first runs on your Mac · its agent: "+agentWords)}
	case pick.Folder != "":
		f, ok := it.NewSpaceFactsOf(filepath.Clean(expandHomeUI(u.home(), pick.Folder)))
		if !ok {
			return []mergeLine{warnLine("trust", "Runs", "the folder's files: each of their scripts asks before it first runs on your Mac")}
		}
		where, _ := runsInWords(f.Sandbox, agent.SkipsPermissions(f.Command))
		return []mergeLine{warnLine("trust", "Runs", f.Command+" · "+where+" · its scripts ask before they first run on your Mac")}
	case pick.Space != "":
		sp, ok := u.state.Space(pick.Space)
		if !ok {
			return []mergeLine{warnLine("gone", "Runs", "the space is gone")}
		}
		cmd := cmpOr(cmpOr(o.Command, u.spaceConfigOf(sp, u.now).Agent.Command), string(core.AgentClaude))
		where, amber := runsInWords(sp.Sandbox, agent.SkipsPermissions(cmd))
		trust := "its scripts ask before they first run on your Mac"
		if n := allowedScripts(u.state.Sandboxing, sp.Repo()); n > 0 {
			trust = fmt.Sprintf("%d of its scripts allowed on your Mac", n)
		}
		line := factLine("trust", "Runs", sp.Name+" as it is set up: "+cmd+" · "+where+" · "+trust)
		if amber {
			line = warnLine("trust", "Runs", line.text)
		}
		return []mergeLine{line}
	}
	return []mergeLine{warnLine("pick", "Runs", "nothing until you pick where the work happens")}
}

func (u *UI) useBorrows(it core.ApprovalItem) []mergeLine {
	pick, _ := core.ParseUsePick(it.Param(core.UseParamPick))
	o, _ := it.PickedOption()
	switch {
	case pick.Clone:
		lenders := it.Lenders()
		if len(lenders) > 3 {
			lenders = lenders[:3]
		}
		if len(lenders) == 0 {
			return []mergeLine{factLine("borrows", "Borrows", "nothing: no checkout on this Mac has its objects, so the clone downloads everything")}
		}
		return []mergeLine{okLine("borrows", "Borrows", "the git objects of "+andWords(lenders)+", then fetches the rest; the clone stands alone after it")}
	case pick.Folder != "":
		return []mergeLine{factLine("borrows", "Borrows", "nothing: "+tildeUI(u.home(), pick.Folder)+" becomes a space as it is")}
	case pick.Space != "":
		return []mergeLine{factLine("borrows", "Borrows", "nothing: the work is a worktree beside "+cmpOr(o.Path, "its checkout"))}
	}
	return nil
}

var remoteSections = []rowSection{
	{name: "url", lines: func(u *UI, x *rowView) []mergeLine {
		url := x.it.Param(core.AddRemoteParamURL)
		if url == "" {
			return []mergeLine{factLine("url", "Writes", "reading which address origin uses…")}
		}
		kind := "HTTPS"
		if remoteIsSSH(url) {
			kind = "SSH"
		}
		u.noteDrawn(x.card.ID, x.it.ID, core.AddRemoteParamURL, url)
		return []mergeLine{factLine("url", "Writes", url+" · "+kind+", as origin is · into the repository's git config, as remote "+x.it.Param("name"))}
	}},
	{name: "for", lines: func(u *UI, x *rowView) []mergeLine {
		if why := strings.TrimSpace(x.it.Param("why")); why != "" {
			return []mergeLine{factLine("for", "For", u.cardCallee(x.card)+": “"+why+"”")}
		}
		for _, other := range x.card.Items {
			if other.Kind == core.KindCreateWorktree && other.ID != x.it.ID {
				return []mergeLine{factLine("for", "For", "the work below: a push to "+x.it.Param("remote")+" is one of the places it could go")}
			}
		}
		return []mergeLine{factLine("for", "For", "fetching and pushing "+x.it.Param("remote")+" by the name "+x.it.Param("name"))}
	}},
	{name: "remotes", lines: func(u *UI, x *rowView) []mergeLine {
		have := strings.TrimSpace(x.it.Param(core.AddRemoteParamHave))
		switch {
		case have == "" && x.it.Param(core.AddRemoteParamURL) == "":
			return []mergeLine{factLine("remotes", "Has", "reading the repository's remotes…")}
		case have == "":
			return []mergeLine{factLine("remotes", "Has", "no remote yet")}
		}
		return []mergeLine{factLine("remotes", "Has", strings.ReplaceAll(have, "\n", " · "))}
	}},
}

func remoteIsSSH(url string) bool {
	return strings.HasPrefix(url, "ssh://") || !strings.Contains(url, "://") && strings.Contains(url, "@") && strings.Contains(url, ":")
}

var worktreeSections = []rowSection{
	{name: "message"},
	{name: "agent", lines: func(u *UI, x *rowView) []mergeLine { return []mergeLine{u.worktreeAgentLine(x.card, x.it)} }, shows: continueNotShows},
	{name: "who", full: (*UI).continueWho, shows: continueShows},
	{name: "files", full: (*UI).continueFiles, shows: continueShows},
	{name: "open", full: (*UI).continueOpen, shows: continueShows},
	{name: "grants", full: (*UI).continueGrants, shows: continueShows},
	{name: "kept", lines: keptLines, shows: func(_ *UI, _ core.ApprovalCard, it core.ApprovalItem) bool { return core.InWorktree(it) }},
	{name: "reads", shows: func(u *UI, _ core.ApprovalCard, it core.ApprovalItem) bool {
		return cmpOr(it.Param(core.ParamReads), readLine(it)) != ""
	}},
	{name: "where", shows: func(u *UI, _ core.ApprovalCard, it core.ApprovalItem) bool { return len(it.Facts) > 0 }},
}

func keptLines(_ *UI, x *rowView) []mergeLine {
	kept := core.KeptFiles(x.it)
	where := factLine("worktree", "Worktree", x.it.Param("branch")+" at "+x.it.Param(core.ParamInWorktree)+" · no agent in it")
	if len(kept) == 0 {
		return []mergeLine{where, factLine("files", "Keeps", "nothing uncommitted: no file is touched")}
	}
	return []mergeLine{where, factLine("files", "Keeps", strings.Join(kept, ", ")+" · uncommitted, as you left them")}
}

func (u *UI) worktreeAgentLine(card core.ApprovalCard, it core.ApprovalItem) mergeLine {
	mode := "default mode"
	if it.Param("mode") == "plan" {
		mode = "plan mode"
	}
	if e := it.Param("effort"); e != "" {
		mode += " · effort " + e
	}
	name := firstMessageAgent(card, it)
	sb := core.Sandbox{Type: u.state.Sandboxing.DefaultType}
	cmd := name
	if use, ok := card.UseRow(); ok {
		if words, amber, note := u.startRunsIn(use, cmd); words != "" {
			line := factLine("agent", "Agent", name+" · "+mode+" · "+words+" ("+note+")")
			if amber {
				line = warnLine("agent", "Agent", line.text)
			}
			return line
		}
	} else if sp, ok := u.state.Space(core.ID(it.Param("space"))); ok {
		sb = sp.Sandbox
		cmd = cmpOr(u.spaceConfigOf(sp, u.now).Agent.Command, name)
	}
	words, amber := runsInWords(sb, agent.SkipsPermissions(cmd))
	line := factLine("agent", "Agent", name+" · "+mode+" · "+words)
	if amber {
		line = warnLine("agent", "Agent", line.text)
	}
	return line
}

func (u *UI) worktreeOnCard(gtx layout.Context, card core.ApprovalCard, it core.ApprovalItem, large bool) layout.Dimensions {
	if startsFromLink(it) && isPlan(card) {
		return u.planRow(gtx, card, it, large)
	}
	if startsFromLink(it) {
		return u.startOnCard(gtx, card, it, large)
	}
	return u.approvalRow(gtx, card, it, large)
}
