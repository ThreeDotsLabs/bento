package ui

import (
	"maps"
	"slices"
	"strconv"
	"strings"

	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/provenance"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type toolAsk struct {
	title, task string
}

func (u *UI) openToolAsk(p *spacePage, from *toolsPanel, title, task string) {
	u.openPanel(&toolsPanel{kind: panelAsk, space: p.sp.ID, name: from.name, ask: &toolAsk{title: title, task: task}, back: from})
}

func (u *UI) askAgentWord(sp core.Space) string {
	word, _ := u.spaceAgent(sp)
	if word == "" {
		return "claude"
	}
	return word
}

func (u *UI) toolAskPanel(gtx layout.Context, p *spacePage, pn *toolsPanel) layout.Dimensions {
	w := &u.settings.win.sp
	back, start := w.click("btn:ask-back"), w.click("btn:ask-start")
	if back.Clicked(gtx) {
		u.closeToolsPanel()
		return layout.Dimensions{}
	}
	agent := u.askAgentWord(p.sp)
	wt := mainWorktree(p.sp)
	if start.Clicked(gtx) && wt.ID != "" {
		task := pn.ask.task
		u.leaveSettings(func() {
			u.sink.Push(core.NewTab{WorktreeID: wt.ID, Kind: core.PaneAgent, Prompt: task})
		})
		return layout.Dimensions{}
	}
	where := "bento opens a new " + agent + " tab in " + wt.DisplayName() + " of " + p.sp.Name + " with this task, and Settings closes. Nothing is frozen or installed: " + agent + " reads and tells you."
	if wt.ID == "" {
		where = p.sp.Name + " has no checkout to open an agent in."
	}
	body := []layout.Widget{
		u.area("ask-where", u.says(where, theme.TextDim)),
		u.panelRow("task", "The task "+agent+" gets", func(gtx layout.Context) layout.Dimensions {
			return u.codeBox(gtx, u.area("ask-task", u.says(pn.ask.task, theme.Text)))
		}),
	}
	return u.panelFrame(gtx, pn, "ask", pn.ask.title, body, "",
		func(gtx layout.Context) layout.Dimensions {
			return u.button(gtx, back, "btn:ask-back", "Back", false)
		},
		func(gtx layout.Context) layout.Dimensions {
			if wt.ID == "" {
				return u.disabledButton(gtx, "btn:ask-start", "Start "+agent, where)
			}
			return u.button(gtx, start, "btn:ask-start", "Start "+agent, true)
		},
	)
}

func askReadLabel(agent, commit string) string {
	return "Ask " + agent + " to Read " + shortCommit(commit) + "…"
}

func readCommitTask(tool, version string, b provenance.Build) string {
	repo := strings.TrimPrefix(b.Repository, "https://github.com/")
	return "Read the source of " + repo + " at commit " + b.Commit + " (https://github.com/" + repo + "/tree/" + b.Commit + "): " +
		tool + " " + version + "'s file was built from it by " + b.Workflow + ". " +
		"Report what the tool does when it runs: what it downloads, what it executes, what it reads or sends off this machine, " +
		"and anything that looks out of place for a " + tool + " release. Read only: don't install or run it."
}

func askReviewLabel(agent string, n int) string {
	if n <= 0 {
		return "Ask " + agent + " to Review the Commits…"
	}
	if n == 1 {
		return "Ask " + agent + " to Review the Commit…"
	}
	return "Ask " + agent + " to Review the " + strconv.Itoa(n) + " Commits…"
}

func reviewCommitsTask(tool, from, to, repo, a, b string, n int) string {
	count := "the commits"
	if n > 0 {
		count = plural(n, "commit", "commits")
	}
	return "Review " + count + " between " + a + " and " + b + " in " + repo + " (https://github.com/" + repo + "/compare/" + a + "..." + b + "): " +
		tool + " " + from + " → " + to + ". Report what changed that matters for running it on our machines: new downloads, network calls, " +
		"install scripts, what it reads or writes, anything that looks out of place. Read only: don't install or run either version."
}

func askCompareLabel(agent string) string {
	return "Ask " + agent + " to Compare the Two Builds…"
}

func compareBuildsTask(tool, from, to, why string, a, b core.FrozenTool) string {
	files := func(ft core.FrozenTool) string {
		var out []string
		for _, pl := range sortedFileKeys(ft.Files) {
			f := ft.Files[pl]
			out = append(out, pl+" "+f.URL+" (sha256 "+fullHash(f.Checksum)+")")
		}
		return strings.Join(out, "; ")
	}
	return "Compare two builds of " + tool + ". " + from + ": " + files(a) + ". " + to + ": " + files(b) + ". " +
		"space.yml asks for " + to + ", and bento held it because " + why + ". " +
		"Find out who publishes " + to + ", whether its source is the same project's, and what differs between the two. " +
		"Report whether it is safe to take " + to + " and why. Read only: don't install or run either file."
}

func sortedFileKeys(m map[string]core.FrozenFile) []string {
	return slices.Sorted(maps.Keys(m))
}
