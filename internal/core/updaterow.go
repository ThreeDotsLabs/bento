package core

import (
	"cmp"
	"fmt"
	"strings"
	"time"
)

type UpdateAct string

const (
	UpdateActNone        UpdateAct = ""
	UpdateActFastForward UpdateAct = "fast-forward"
	UpdateActRebase      UpdateAct = "rebase"
	UpdateActMerge       UpdateAct = "merge"
	UpdateActAgent       UpdateAct = "agent"
)

const updateRowFiles = 3

type UpdateRowIn struct {
	Fresh   Freshness
	Branch  string
	Agent   string
	Working WorkingAgent
	Works   bool
	Now     time.Time
}

type UpdateRow struct {
	Label    string
	Ellipsis bool
	Line     string
	Working  string
	Act      UpdateAct
	Greyed   bool
	Ref      string
	Rebase   bool
	Files    []string
}

func (r UpdateRow) FullLine() string {
	if r.Working == "" {
		return r.Line
	}
	return r.Line + " · " + r.Working
}

func UpdateRef(f Freshness) string {
	return cmp.Or(f.Ref, "origin/"+cmp.Or(f.Base, "main"))
}

func PushPin(f Freshness, upstream string) string {
	if upstream == UpdateRef(f) {
		return ""
	}
	return upstream
}

func UpdateRowOf(in UpdateRowIn) UpdateRow {
	f := in.Fresh
	r := UpdateRow{Ref: UpdateRef(f), Rebase: !f.UpdateMerges()}
	r.Label = "Update from " + r.Ref
	newCommits := fmt.Sprintf("%d new %s", f.Behind, plural(f.Behind, "commit"))
	switch due := f.UpdateDue(); {
	case !f.Known:
		r.Greyed, r.Line = true, "bento is still reading how "+in.Branch+" stands"
	case f.Err != "":
		r.Greyed, r.Line = true, "bento could not read how "+in.Branch+" stands: "+f.Err
	case f.NoCommits:
		r.Greyed, r.Line = true, in.Branch+" has no commits yet"
	case f.Open != "":
		r.Greyed, r.Line = true, lowerFirst(strings.TrimSuffix(f.OpenWhy, "."))
	case due == "":
		r.Greyed, r.Line = true, in.Branch+" has every commit of "+r.Ref
		if !f.FetchedAt.IsZero() && r.Ref != f.Base {
			r.Line += " · fetched " + FormatAge(f.FetchedAt, in.Now)
		}
	case due == UpdatePull || due == UpdateFastForward:
		r.Act, r.Line = UpdateActFastForward, newCommits
	case due == UpdateRebase && len(f.Uncommitted) > 0:
		r.Greyed, r.Files = true, f.Uncommitted
		r.Line = "uncommitted changes in " + SomeFiles(f.Uncommitted) + ": git won't put commits on top over them"
	default:
		r.Act = UpdateActRebase
		if due == UpdateMerge {
			r.Act = UpdateActMerge
		}
		r.Line = newCommits + " · " + checkWords(f, in.Branch)
		if f.Check != nil && f.Check.Verdict == PullConflicts {
			r.Act, r.Ellipsis, r.Files = UpdateActAgent, true, f.Check.Files
			r.Label += "…"
			n := len(f.Check.Files)
			r.Line = fmt.Sprintf("conflicts in %d %s · %s fixes them, you see its task first", n, plural(n, "file"), cmp.Or(in.Agent, string(AgentClaude)))
		}
	}
	if f.StackNote != "" {
		if r.Line != "" {
			r.Line += " · "
		}
		r.Line += f.StackNote
	}
	if in.Works && !r.Greyed {
		r.Working = in.Working.Here()
	}
	return r
}

func UncheckedWords(c *PullCheck) string {
	switch {
	case c.Verdict == PullFailed:
		return "couldn't check: " + c.Why
	case c.Git == "":
		return "this git can't check before (2.44 can)"
	}
	return "git " + c.Git + " can't check before (2.44 can)"
}

func checkWords(f Freshness, branch string) string {
	c := f.Check
	switch {
	case c == nil || c.Verdict == PullChecking:
		return "checking…"
	case c.Verdict == PullUnchecked || c.Verdict == PullFailed:
		return UncheckedWords(c)
	case f.UpdateMerges():
		return "merged into " + branch + " · no conflicts"
	case f.Ahead == 1:
		return "yours goes on top · no conflicts"
	}
	return fmt.Sprintf("your %d go on top · no conflicts", f.Ahead)
}

func SomeFiles(files []string) string {
	if len(files) <= updateRowFiles {
		return strings.Join(files, ", ")
	}
	return strings.Join(files[:updateRowFiles], ", ") + fmt.Sprintf(" and %d more", len(files)-updateRowFiles)
}
