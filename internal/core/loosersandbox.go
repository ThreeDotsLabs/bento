package core

const (
	ParamLooserRuns  = "looser_runs"
	ParamLooserThan  = "looser_than"
	ParamLooserUntil = "looser_until"
)

const (
	LooserUntilTabCloses = "until you close its tab"
	LooserUntilRestart   = "until it is restarted in its sandbox"
)

func MarkLooserSandbox(p map[string]string, space string, of, picked SandboxType, until string) {
	p[ParamLooserRuns] = "in the " + picked.Name()
	if picked == SandboxNone {
		p[ParamLooserRuns] = "on your Mac as you"
	}
	p[ParamLooserThan] = space + "'s " + of.Name() + " sandbox"
	p[ParamLooserUntil] = until
}

func UnmarkLooserSandbox(p map[string]string) {
	delete(p, ParamLooserRuns)
	delete(p, ParamLooserThan)
	delete(p, ParamLooserUntil)
}

type CardNotice struct {
	Item       ID
	Lead, Text string
}

func (s *State) CardNotices(c ApprovalCard) []CardNotice {
	ticked := 0
	for _, it := range c.Items {
		if !it.Off {
			ticked++
		}
	}
	var out []CardNotice
	for _, it := range c.Items {
		if it.Off || it.Param(ParamLooserThan) == "" {
			continue
		}
		lead := "No sandbox for its agent."
		switch {
		case it.Param(ParamLooserRuns) != "on your Mac as you":
			lead = "A looser sandbox for its agent."
		case it.Kind == KindRestartAgent:
			lead = "No sandbox for this agent."
		}
		if name := noticeRow(it); ticked > 1 && name != "" {
			lead = name + ": " + lowerFirst(lead)
		}
		text := "It runs " + it.Param(ParamLooserRuns) + ", outside " + it.Param(ParamLooserThan)
		if until := it.Param(ParamLooserUntil); until != "" {
			text += ", " + until
		}
		out = append(out, CardNotice{Item: it.ID, Lead: lead, Text: text + "."})
	}
	return out
}

func noticeRow(it ApprovalItem) string {
	if b := it.Param("branch"); it.Kind == KindCreateWorktree && b != "" {
		return b
	}
	return it.Title
}

func framed(it ApprovalItem) bool {
	return it.Param(ParamLooserThan) != "" && it.Param(ParamReach) == "" && it.Param(ParamAskedBy) == ""
}

func (s *State) RowMarked(it ApprovalItem) bool {
	return s.RowWidens(it) && !framed(it)
}

func (s *State) TitleWidens(c ApprovalCard) bool {
	for _, it := range c.Items {
		if !it.Off && s.RowMarked(it) {
			return true
		}
	}
	return false
}
