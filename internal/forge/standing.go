package forge

import (
	"fmt"
	"strings"
)

type Tone int

const (
	ToneQuiet Tone = iota
	ToneReady
	ToneWaiting
	ToneBlocked
	ToneAuto
)

type StepState int

const (
	StepInfo StepState = iota
	StepOK
	StepTodo
	StepRunning
	StepFailed
)

type Step struct {
	State  StepState
	Name   string
	Strong string
	Detail string
}

type ChecksTally struct {
	Failed, Running, Passed, Skipped, Cancelled int
}

func (t ChecksTally) Total() int {
	return t.Failed + t.Running + t.Passed + t.Skipped + t.Cancelled
}

type Standing struct {
	Line                   string
	Tone                   Tone
	Review, Checks, Branch Step
	Tally                  ChecksTally
	CanMerge               bool
	Unsettled              bool
	Approvals, Checking    int
	Update                 bool
	Blocked                []string
}

func TallyOf(cs []Check) ChecksTally {
	var t ChecksTally
	for _, c := range cs {
		switch CheckOutcome(c) {
		case "FAILURE":
			t.Failed++
		case "PENDING":
			t.Running++
		case "SUCCESS":
			t.Passed++
		case "CANCELLED":
			t.Cancelled++
		default:
			t.Skipped++
		}
	}
	return t
}

func StandingOf(d Detail) Standing { return StandingWith(d, GitHubWords) }

func StandingWith(d Detail, w Words) Standing {
	pr := d.PR
	s := Standing{Tally: TallyOf(d.Checks)}
	approvals, objectors := opinions(d)
	need := max(d.ApprovalsRequired-len(approvals), 0)
	if pr.ReviewDecision == "REVIEW_REQUIRED" && need == 0 {
		need = 1
	}
	reqFailed, reqRunning, weak := 0, 0, 0
	for _, c := range d.Checks {
		switch out := CheckOutcome(c); {
		case c.Required && (out == "FAILURE" || out == "CANCELLED"):
			reqFailed++
		case c.Required && out == "PENDING":
			reqRunning++
		case out == "FAILURE":
			weak++
		}
	}
	conflicts := pr.Mergeable == "CONFLICTING" || pr.MergeState == "DIRTY"
	updateNeeded := pr.MergeState == "BEHIND" || (d.StrictChecks && d.Behind > 0)
	undecided := pr.Mergeable == "UNKNOWN" || pr.MergeState == "UNKNOWN"

	s.Review = reviewStep(d, approvals, objectors)
	s.Checks = checksStep(s.Tally)
	s.Branch = branchStep(d, conflicts, updateNeeded, undecided)
	s.Unsettled = pr.Open() && (s.Tally.Running > 0 || undecided)

	switch {
	case pr.State == "MERGED":
		s.Line = "This " + w.PR + " was merged."
		return s
	case pr.State == "CLOSED":
		s.Line = "This " + w.PR + " is closed."
		return s
	case pr.Draft:
		s.Line = "Draft"
		return s
	}

	if pr.MergeState == "CLEAN" || pr.MergeState == "UNSTABLE" || pr.MergeState == "HAS_HOOKS" {
		s.ready(pr.ReviewDecision == "CHANGES_REQUESTED", reqFailed+weak, reqFailed == 0)
		return s
	}

	var blocked, waiting []string
	if conflicts {
		blocked = append(blocked, "conflicts with "+pr.BaseRef)
	}
	if pr.ReviewDecision == "CHANGES_REQUESTED" {
		blocked = append(blocked, "changes requested")
	}
	if reqFailed > 0 {
		blocked = append(blocked, fmt.Sprintf("%s failed", count(reqFailed, "required check")))
	}
	if pr.ReviewDecision == "REVIEW_REQUIRED" {
		waiting = append(waiting, count(need, "approval"))
	}
	if reqRunning > 0 {
		waiting = append(waiting, count(reqRunning, "required check"))
	}
	if updateNeeded && !conflicts {
		waiting = append(waiting, "a branch update")
	}

	if pr.ReviewDecision == "REVIEW_REQUIRED" {
		s.Approvals = need
	}
	s.Checking, s.Update, s.Blocked = reqRunning, updateNeeded && !conflicts, blocked
	switch {
	case len(blocked) > 0:
		s.Line, s.Tone = "Blocked: "+strings.Join(blocked, ", "), ToneBlocked
	case len(waiting) > 0 && d.AutoMerge != nil:
		s.Line, s.Tone = "Auto-merge is on · waiting for "+and(waiting), ToneAuto
	case len(waiting) > 0:
		s.Line, s.Tone = "Waiting for "+and(waiting), ToneWaiting
	case undecided:
		s.Line = w.Site + " is still checking whether this can merge"
	case pr.MergeState == "BLOCKED" && pr.Blocked != "":
		s.Line, s.Tone = "Blocked: "+pr.Blocked, ToneBlocked
	case pr.MergeState == "BLOCKED":
		s.Line, s.Tone = "Blocked by a rule of the branch that bento does not read", ToneBlocked
	default:
		s.ready(false, weak, true)
	}
	return s
}

func (s *Standing) ready(changesRequested bool, failed int, noneRequired bool) {
	s.Line, s.Tone, s.CanMerge = "Ready to merge", ToneReady, true
	if changesRequested {
		s.Line += " · changes were requested"
	}
	switch {
	case failed == 1 && noneRequired:
		s.Line += " · 1 check failed that is not required"
	case failed > 1 && noneRequired:
		s.Line += fmt.Sprintf(" · %d checks failed that are not required", failed)
	case failed > 0:
		s.Line += " · " + count(failed, "check") + " failed"
	}
}

func opinions(d Detail) (approvals, objectors []string) {
	for _, o := range d.Opinions {
		switch o.State {
		case "APPROVED":
			approvals = append(approvals, o.Login)
		case "CHANGES_REQUESTED":
			objectors = append(objectors, o.Login)
		}
	}
	return approvals, objectors
}

func reviewStep(d Detail, approvals, objectors []string) Step {
	required := max(d.ApprovalsRequired, 0)
	of := ""
	if required > 0 {
		of = fmt.Sprintf("%d of %d", len(approvals), required)
	}
	asked := "nobody is asked yet"
	if len(d.Reviewers) == 1 {
		asked = d.Reviewers[0] + " is asked"
	} else if len(d.Reviewers) > 1 {
		asked = strings.Join(d.Reviewers, ", ") + " are asked"
	}
	switch {
	case d.PR.ReviewDecision == "CHANGES_REQUESTED":
		var parts []string
		if len(objectors) > 0 {
			parts = append(parts, "by "+strings.Join(objectors, ", "))
		}
		if of != "" {
			tally := of + " approvals"
			if len(approvals) > 0 {
				tally += " (" + strings.Join(approvals, ", ") + ")"
			}
			parts = append(parts, tally)
		}
		if len(d.Reviewers) > 0 {
			parts = append(parts, asked)
		}
		return Step{State: StepFailed, Name: "Changes requested", Detail: strings.Join(parts, " · ")}
	case d.PR.ReviewDecision == "APPROVED" || (d.PR.ReviewDecision == "" && len(approvals) > 0):
		var parts []string
		if len(approvals) > 0 {
			parts = append(parts, "by "+strings.Join(approvals, ", "))
		}
		if of != "" {
			parts = append(parts, of+" approvals")
		}
		return Step{State: StepOK, Name: "Approved", Detail: strings.Join(parts, " · ")}
	case d.PR.Draft && len(d.Reviewers) == 0:
		return Step{State: StepInfo, Name: "Review", Detail: "nobody is asked while it is a draft"}
	case d.PR.ReviewDecision == "REVIEW_REQUIRED":
		if of == "" {
			return Step{State: StepTodo, Name: "Review required", Detail: asked}
		}
		return Step{State: StepTodo, Name: "Review required", Strong: of, Detail: "approvals · " + asked}
	}
	if len(d.Reviewers) > 0 {
		return Step{State: StepInfo, Name: "Review", Detail: "not required · " + asked}
	}
	return Step{State: StepInfo, Name: "Review", Detail: "not required"}
}

func checksStep(t ChecksTally) Step {
	switch {
	case t.Total() == 0:
		return Step{State: StepInfo, Name: "Checks", Detail: "none started yet"}
	case t.Failed > 0:
		return Step{State: StepFailed, Name: "Checks"}
	case t.Running > 0:
		return Step{State: StepRunning, Name: "Checks"}
	}
	return Step{State: StepOK, Name: "Checks"}
}

func branchStep(d Detail, conflicts, updateNeeded, undecided bool) Step {
	base := d.PR.BaseRef
	behind := count(d.Behind, "commit") + " behind"
	switch {
	case conflicts:
		detail := "with " + base
		if d.Behind > 0 {
			detail += " · " + behind
		}
		return Step{State: StepFailed, Name: "Branch", Strong: "conflicts", Detail: detail}
	case undecided && !d.BehindKnown:
		return Step{State: StepInfo, Name: "Branch", Detail: "not known yet"}
	case d.Behind > 0 && updateNeeded:
		return Step{State: StepTodo, Name: "Branch", Strong: behind, Detail: base + " · no conflicts · an update is required"}
	case d.Behind > 0:
		return Step{State: StepInfo, Name: "Branch", Strong: behind, Detail: base + " · no conflicts · an update is not required"}
	case updateNeeded:
		return Step{State: StepTodo, Name: "Branch", Strong: "behind", Detail: base + " · no conflicts · an update is required"}
	case !d.BehindKnown:
		return Step{State: StepOK, Name: "Branch", Detail: "no conflicts with " + base}
	}
	return Step{State: StepOK, Name: "Branch", Detail: "up to date with " + base + " · no conflicts"}
}

func count(n int, one string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %ss", n, one)
}

func and(parts []string) string {
	if len(parts) < 2 {
		return strings.Join(parts, "")
	}
	return strings.Join(parts[:len(parts)-1], ", ") + " and " + parts[len(parts)-1]
}
