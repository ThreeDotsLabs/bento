package core

import (
	"slices"
	"strconv"
	"strings"
	"time"
)

type ShellGrant struct {
	AgentID ID        `json:"agentId"`
	PaneID  ID        `json:"paneId"`
	Seq     int       `json:"seq"`
	Line    string    `json:"line,omitempty"`
	End     time.Time `json:"end,omitzero"`
	At      time.Time `json:"at,omitzero"`
}

type (
	GrantShellOutput struct{ Grant ShellGrant }
	RevokeShellGrant struct {
		AgentID, PaneID ID
		Seq             int
		AtOnce          bool
		Why             string
	}
	RestoreShellGrant struct{ Grant ShellGrant }
)

func (GrantShellOutput) isCommand()  {}
func (RevokeShellGrant) isCommand()  {}
func (RestoreShellGrant) isCommand() {}

type ShellGrantsChanged struct{}

func (ShellGrantsChanged) isEvent() {}

func (a *applier) applyShellGrant(cmd Command) error {
	switch c := cmd.(type) {
	case GrantShellOutput:
		g := c.Grant
		if a.s.agent(g.AgentID) == nil {
			return NotFoundError{"agent", g.AgentID}
		}
		if a.s.pane(g.PaneID) == nil {
			return NotFoundError{"pane", g.PaneID}
		}
		if a.s.ShellGranted(g.PaneID, g.Seq, g.AgentID) {
			return nil
		}
		g.At = a.now
		a.s.ShellGrants = append(slices.Clone(a.s.ShellGrants), g)
		a.made(a.s.shellChange(g, true, "with Send to "+cmpOr(a.s.agent(g.AgentID).Name, "the agent")+"…"))
		a.emit(ShellGrantsChanged{})
		return nil
	case RevokeShellGrant:
		var gone []ShellGrant
		for _, g := range a.s.ShellGrants {
			if g.AgentID == c.AgentID && g.PaneID == c.PaneID && g.Seq == c.Seq {
				a.made(a.s.shellChange(g, false, takeBackOn(false)))
				gone = append(gone, g)
			}
		}
		if len(gone) == 0 {
			return nil
		}
		g := gone[0]
		title := a.shellGrantWho(g) + " may no longer read the output of " + g.Line
		a.s.ShellGrants = slices.DeleteFunc(slices.Clone(a.s.ShellGrants), func(g ShellGrant) bool {
			return g.AgentID == c.AgentID && g.PaneID == c.PaneID && g.Seq == c.Seq
		})
		a.emit(ShellGrantsChanged{})
		if c.AtOnce {
			sp, _, _, _ := a.s.Pane(g.PaneID)
			return a.noteTakeBack(TookBack{Line: title, Why: c.Why, Space: sp.ID, Holds: "From its next read.", Restore: RestoreShellGrant{Grant: g}})
		}
		return a.apply(AddNotice{Notice: Notice{Title: title, Body: "From its next read.", Info: true,
			Until: a.now.Add(AnswerUndoFor), Actions: []NoticeAction{{Label: "Undo", Cmd: RestoreShellGrant{Grant: g}, Plain: true}}}})
	case RestoreShellGrant:
		g := c.Grant
		if a.s.agent(g.AgentID) == nil {
			return NotFoundError{"agent", g.AgentID}
		}
		if a.s.pane(g.PaneID) == nil {
			return NotFoundError{"pane", g.PaneID}
		}
		if a.s.ShellGranted(g.PaneID, g.Seq, g.AgentID) {
			return nil
		}
		a.s.ShellGrants = append(slices.Clone(a.s.ShellGrants), g)
		a.made(a.s.shellChange(g, true, onBalloonUndo))
		a.emit(ShellGrantsChanged{})
		return nil
	}
	return ErrUnknownCommand
}

func (a *applier) shellGrantWho(g ShellGrant) string {
	who := "The agent"
	if ag := a.s.agent(g.AgentID); ag != nil && ag.Name != "" {
		who = ag.Name
	}
	if _, wt, _, ok := a.s.Pane(g.PaneID); ok {
		who += " in " + wt.DisplayName()
	}
	return who
}

func (s *State) ShellGranted(paneID ID, seq int, agentID ...ID) bool {
	return slices.ContainsFunc(s.ShellGrants, func(g ShellGrant) bool {
		return g.PaneID == paneID && g.Seq == seq && (len(agentID) == 0 || g.AgentID == agentID[0])
	})
}

func (s *State) GrantsOf(agentID ID) []ShellGrant {
	var out []ShellGrant
	for _, g := range s.ShellGrants {
		if g.AgentID == agentID {
			out = append(out, g)
		}
	}
	return out
}

func (s *State) shellReaders(paneID ID, names []string) []string {
	for _, g := range s.ShellGrants {
		if ag := s.agent(g.AgentID); g.PaneID == paneID && ag != nil && !slices.Contains(names, ag.Name) {
			names = append(names, ag.Name)
		}
	}
	return names
}

func (a *applier) settleShellGrants() {
	if len(a.s.ShellGrants) == 0 {
		return
	}
	gone := func(g ShellGrant) bool { return a.s.pane(g.PaneID) == nil || a.s.agent(g.AgentID) == nil }
	if slices.ContainsFunc(a.s.ShellGrants, gone) {
		a.s.ShellGrants = slices.DeleteFunc(slices.Clone(a.s.ShellGrants), gone)
		a.emit(ShellGrantsChanged{})
	}
}

func ShellPingID(paneID ID) ID { return "shell:" + paneID }

func (n ShellNews) Where() string {
	who := n.Shell
	if who == "" {
		who = "Run"
	}
	if n.Sandbox != "" {
		place := n.Sandbox
		if place == "Docker" {
			place = "Docker sandbox"
		}
		return who + " in " + n.Worktree + "'s " + place
	}
	return who + " in " + n.Worktree
}

func ShellOutputCall(paneID ID, seq int) string {
	return `read_shell_output(shell: "` + string(paneID) + `", command: ` + strconv.Itoa(seq) + `)`
}

func ShellGrantLine(agent, worktree, line string, end time.Time, shell string) string {
	if shell == "" {
		shell = "Run"
	}
	return agent + " in " + worktree + " may read the output of this " + line + " (" + end.Local().Format("15:04") + "), read-only, until you close the " + shell +
		" tab. It can't type into the shell or read other commands. Get Info › Allowed revokes it."
}

func ShellSendText(paneID ID, n ShellNews, readable bool) string {
	e := n.End
	var b strings.Builder
	if e.WhileClosed {
		b.WriteString("`" + e.Line + "` " + e.Word() + " in " + n.Where() + " while bento was closed: it began at " + e.Start.Local().Format("15:04") + ", and bento saw its end at " + e.End.Local().Format("15:04") + ".\n")
	} else {
		b.WriteString("`" + e.Line + "` " + e.Word() + " in " + n.Where() + " at " + e.End.Local().Format("15:04") + ", after " + e.Ran().Round(time.Second).String() + ".\n")
	}
	if len(e.Rows) > 0 {
		b.WriteString("\n```\n")
		for _, r := range e.Rows {
			b.WriteString(r + "\n")
		}
		b.WriteString("```\n")
	}
	switch {
	case !readable:
	case e.Lines > 0:
		b.WriteString("\nThe whole output (" + strconv.Itoa(e.Lines) + " lines): " + ShellOutputCall(paneID, e.Seq) + "\n")
	default:
		b.WriteString("\nThe whole output: " + ShellOutputCall(paneID, e.Seq) + "\n")
	}
	return b.String()
}
