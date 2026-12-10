package core

import (
	"strconv"
	"strings"
)

type MoveReadOf string

const (
	MoveReadFiles  MoveReadOf = "files"
	MoveReadStayed MoveReadOf = "stayed"
	MoveReadFolder MoveReadOf = "folder"
	MoveReadBranch MoveReadOf = "branch"
)

type MoveRead struct {
	Of   MoveReadOf
	What string
	Wait StepWait
	Done bool
}

func (f MoveFacts) ReadRuns(of MoveReadOf) bool {
	for _, r := range f.Reads {
		if r.Of == of {
			return !r.Done
		}
	}
	return !f.Ready && len(f.Reads) == 0
}

func (f MoveFacts) ReadOf(of MoveReadOf) (MoveRead, bool) {
	for _, r := range f.Reads {
		if r.Of == of {
			return r, true
		}
	}
	return MoveRead{}, false
}

func (f MoveFacts) ReadsUnderWay() (done, all int, first MoveRead, ok bool) {
	for _, r := range f.Reads {
		all++
		switch {
		case r.Done:
			done++
		case !ok:
			first, ok = r, true
		}
	}
	return done, all, first, ok
}

func RowsReadFoot(button string, rows []string) string {
	switch n := len(rows); {
	case n == 0:
		return ""
	case n == 1:
		return button + " waits for the " + rows[0] + " row."
	case n <= 3:
		return button + " waits for " + strconv.Itoa(n) + " rows: " + strings.Join(rows, ", ") + "."
	default:
		return button + " waits for " + strconv.Itoa(n) + " rows."
	}
}

func MoveReadStep(step, steps int, words string) string {
	if steps <= 1 {
		return words
	}
	return "step " + strconv.Itoa(step) + " of " + strconv.Itoa(steps) + ": " + words
}

const MoveThereCap = 50

func MoveThereWords(commits []MoveCommit, capped bool, branch, to, agent string) (count, kinds string) {
	n := strconv.Itoa(len(commits))
	switch {
	case capped:
		count = n + " or more commits on " + branch + " on " + to + " aren't in " + agent + "'s branch"
	case len(commits) == 1:
		count = "1 commit on " + branch + " on " + to + " isn't in " + agent + "'s branch"
	default:
		count = n + " commits on " + branch + " on " + to + " aren't in " + agent + "'s branch"
	}
	earlier := 0
	for _, c := range commits {
		if c.LooksEarlier {
			earlier++
		}
	}
	has := " " + agent + "'s branch has (same title and time)."
	switch {
	case earlier == 0:
		return count, ""
	case earlier == len(commits) && len(commits) == 1:
		return count, "It looks like an earlier version of a commit" + has
	case earlier == len(commits) && capped:
		return count, "All " + n + " listed look like earlier versions of commits" + has
	case earlier == len(commits):
		return count, "All " + n + " look like earlier versions of commits" + has
	}
	rest := len(commits) - earlier
	kinds = pluralWord(earlier, "looks like an earlier version of a commit", "look like earlier versions of commits") + " " + agent + "'s branch has (same title and time); "
	if rest == 1 {
		return count, kinds + "1 doesn't."
	}
	return count, kinds + strconv.Itoa(rest) + " don't."
}

func MoveReplaceWords(n int, capped bool, branch, to, whose string) string {
	kept, them := "Its "+strconv.Itoa(n)+" commits are", "them"
	switch {
	case capped:
		kept = "Its commits are"
	case n == 1:
		kept, them = "Its commit is", "it"
	}
	return branch + " on " + to + " becomes " + whose + ". " + kept + " kept on " + to + ": Undo, on the balloon when the move ends, puts " + branch + " back to " + them + "."
}

func MoveThereLines(commits []MoveCommit, capped bool, short func(string, int) string) []string {
	const shown = 10
	var out []string
	for i, c := range commits {
		if i == shown {
			more := "and " + strconv.Itoa(len(commits)-shown) + " more"
			if capped {
				more += " of the first " + strconv.Itoa(MoveThereCap)
			}
			return append(out, more)
		}
		where := c.Elsewhere
		switch {
		case c.LooksEarlier:
			where = "looks like an earlier version"
		case where == "":
			where = "only there"
		}
		out = append(out, c.Oid+" "+short(c.Subject, 34)+" · "+where)
	}
	return out
}
