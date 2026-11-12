package app

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/github"
)

const (
	PRHotPoll   = 30 * time.Second
	PRWatchFor  = time.Hour
	PRAwayAfter = 10 * time.Minute
)

type prRead struct {
	now      time.Time
	viewer   string
	open     []github.PR
	activity map[int]github.Activity
	outcomes map[int]github.Outcome
	head     github.BranchHead
	branch   string
	repoURL  string
}

type prEvent struct {
	number       int
	title        string
	branch       string
	kind         core.NewsKind
	what, detail string
	quote        bool
	focus        string
	at           time.Time
	quiet        bool
	retract      bool
	push         bool
	url          string
}

func prPlan(mem core.PRSpaceMemory, open []github.PR, viewer string) (activity, outcomes []int) {
	isOpen := map[int]bool{}
	for _, pr := range open {
		isOpen[pr.Number] = true
		if m, ok := mem.Of(pr.Number); ok && m.Mine && pr.OwnedBy(viewer) && pr.Updated.After(m.Updated) {
			activity = append(activity, pr.Number)
		}
	}
	for _, m := range mem.PRs {
		if (m.Open && !isOpen[m.Number]) || m.Watched() {
			outcomes = append(outcomes, m.Number)
		}
	}
	return activity, outcomes
}

func prDetect(mem core.PRSpaceMemory, r prRead, st core.Settings) (core.PRSpaceMemory, []prEvent) {
	if r.viewer == "" {
		return mem, nil
	}
	next := core.PRSpaceMemory{SpaceID: mem.SpaceID, ReadAt: r.now}
	var events []prEvent
	first := mem.ReadAt.IsZero()
	isOpen := map[int]bool{}
	for _, pr := range r.open {
		isOpen[pr.Number] = true
		m, known := mem.Of(pr.Number)
		if pr.Author != r.viewer && pr.ViewerReviewReq && !m.ReviewAsked && !first && !st.PRReviewAskOff {
			events = append(events, prEvent{number: pr.Number, title: pr.Title, branch: pr.HeadRef, kind: core.NewsReviewAsked, at: r.now,
				what: "Your review is requested", detail: "Opened by " + pr.Author + "."})
		}
		if !pr.OwnedBy(r.viewer) {
			next.PRs = append(next.PRs, core.PRMemory{Number: pr.Number, Title: pr.Title, Open: true, ReviewAsked: pr.ViewerReviewReq})
			continue
		}
		if !known || !m.Mine {
			m = core.PRMemory{Number: pr.Number, Mine: true, Updated: pr.Updated, SeenAt: pr.Updated}
			if first || !pr.Updated.After(mem.ReadAt) {
				if failed := failedOf(pr, st); len(failed) > 0 {
					m.FailedOID, m.Failed = pr.HeadOID, failed
				}
				if checksPassed(pr, st) {
					m.PassedOID = pr.HeadOID
				}
			}
		}
		m.Title, m.Open, m.ReviewAsked = pr.Title, true, pr.ViewerReviewReq
		if act, ok := r.activity[pr.Number]; ok {
			ev, seen := conversationNews(pr, act, m.SeenAt, r.viewer, st)
			if ev != nil {
				events = append(events, *ev)
			}
			m.SeenAt, m.Updated = seen, pr.Updated
		}
		failure := checksNews(&m, pr, st)
		if failure != nil {
			events = append(events, *failure)
		}
		if failure != nil && failure.kind == core.NewsPassed {
			m.PassedOID = pr.HeadOID
		} else if ev := passNews(&m, pr, st); ev != nil {
			events = append(events, *ev)
		}
		next.PRs = append(next.PRs, m)
	}
	for _, m := range mem.PRs {
		if isOpen[m.Number] {
			continue
		}
		o, answered := r.outcomes[m.Number]
		if !answered {
			next.PRs = append(next.PRs, m)
			continue
		}
		if m.Open {
			m.Open = false
			if ev := outcomeNews(&m, o, r, st); ev != nil {
				events = append(events, *ev)
			}
		}
		if m.Open {
			next.PRs = append(next.PRs, m)
			continue
		}
		if !m.Watched() {
			continue
		}
		ev, done := mergeNews(&m, o, r, st)
		if ev != nil {
			events = append(events, *ev)
		}
		if !done {
			next.PRs = append(next.PRs, m)
		}
	}
	var ev *prEvent
	next.Head, next.Push, ev = pushNews(mem, r, st)
	if ev != nil {
		events = append(events, *ev)
	}
	return next, events
}

func failedOf(pr github.PR, st core.Settings) []string {
	failed := slices.Clone(pr.Failed)
	if st.PRWeakChecks {
		failed = append(failed, pr.FailedWeak...)
	}
	return failed
}

func checksNews(m *core.PRMemory, pr github.PR, st core.Settings) *prEvent {
	failed := failedOf(pr, st)
	ev := &prEvent{number: pr.Number, title: pr.Title, branch: pr.HeadRef, kind: core.NewsFailed, focus: core.PRFocusChecks, what: "Checks failed"}
	switch {
	case len(failed) > 0 && m.FailedOID != pr.HeadOID:
		m.FailedOID, m.Failed, m.FailureTold = pr.HeadOID, failed, !st.PRChecksOff
	case len(failed) > 0 && !sameNames(failed, m.Failed):
		m.Failed = failed
		ev.quiet = true
	case len(failed) == 0 && m.FailedOID != "" && m.FailedOID != pr.HeadOID:
		told := m.FailureTold
		m.FailedOID, m.Failed, m.FailureTold = "", nil, false
		if !told {
			return nil
		}
		ev.retract = true
		return ev
	case len(failed) == 0 && m.FailureTold && checksPassed(pr, st):
		m.FailedOID, m.Failed, m.FailureTold = "", nil, false
		ev.kind, ev.what, ev.quiet = core.NewsPassed, "Checks pass again", true
		return ev
	default:
		return nil
	}
	if !m.FailureTold {
		return nil
	}
	ev.detail = failedDetail(pr, failed)
	return ev
}

func checksPassed(pr github.PR, st core.Settings) bool {
	if len(failedOf(pr, st)) > 0 {
		return false
	}
	switch pr.Checks {
	case "SUCCESS":
		return true
	case "FAILURE", "ERROR":
		return pr.ChecksSummary.Known && pr.ChecksSummary.Pending == 0
	}
	return false
}

func passNews(m *core.PRMemory, pr github.PR, st core.Settings) *prEvent {
	if !checksPassed(pr, st) || m.PassedOID == pr.HeadOID {
		return nil
	}
	m.PassedOID = pr.HeadOID
	if st.PRChecksPassOff {
		return nil
	}
	ev := &prEvent{number: pr.Number, title: pr.Title, branch: pr.HeadRef, kind: core.NewsChecksPassed, focus: core.PRFocusChecks, what: "Checks passed"}
	if len(pr.FailedWeak) > 0 {
		ev.detail = nameList(pr.FailedWeak) + " failed · does not block the merge."
	}
	return ev
}

func failedDetail(pr github.PR, failed []string) string {
	s := nameList(failed)
	if len(pr.Failed) > 0 {
		s += " · blocks the merge"
	}
	if n := pr.ChecksSummary.Pending; n > 0 {
		s += fmt.Sprintf(". %d still running", n)
	}
	return s + "."
}

func nameList(names []string) string {
	if len(names) > 3 {
		return strings.Join(names[:3], ", ") + fmt.Sprintf(" and %d more", len(names)-3)
	}
	return strings.Join(names, ", ")
}

func sameNames(a, b []string) bool {
	a, b = slices.Clone(a), slices.Clone(b)
	slices.Sort(a)
	slices.Sort(b)
	return slices.Equal(a, b)
}

func conversationNews(pr github.PR, act github.Activity, since time.Time, viewer string, st core.Settings) (*prEvent, time.Time) {
	seen := since
	var fresh []github.ActivityItem
	for _, it := range act.Items {
		if !it.At.After(since) {
			continue
		}
		if it.At.After(seen) {
			seen = it.At
		}
		verdict := it.Review && (it.State == "APPROVED" || it.State == "CHANGES_REQUESTED")
		switch {
		case it.Author == viewer, it.Bot && !st.PRBots, it.Review && it.State == "DISMISSED":
		case verdict && st.PRReviewsOff, !verdict && st.PRCommentsOff:
		default:
			fresh = append(fresh, it)
		}
	}
	if len(fresh) == 0 {
		return nil, seen
	}
	ev := &prEvent{number: pr.Number, title: pr.Title, branch: pr.HeadRef, kind: core.NewsComment, at: fresh[0].At}
	for _, it := range fresh {
		if it.ThreadID != "" && ev.focus == "" {
			ev.focus = it.ThreadID
		}
	}
	lead, verdict := fresh[0], false
	for _, it := range fresh {
		if it.Review && (it.State == "APPROVED" || it.State == "CHANGES_REQUESTED") {
			lead, verdict = it, true
		}
	}
	switch {
	case verdict && lead.State == "APPROVED":
		ev.kind, ev.what, ev.detail = core.NewsApproved, lead.Author+" approved", readiness(pr, act)
	case verdict:
		ev.kind, ev.what = core.NewsChanges, lead.Author+" requested changes"+commentCount(lead.Comments)
		ev.detail, ev.quote = quoteOf(lead), strings.TrimSpace(lead.Body) != ""
	case len(fresh) == 1 && lead.Review && lead.Comments > 1:
		ev.what = lead.Author + " reviewed" + commentCount(lead.Comments)
		ev.detail, ev.quote = quoteOf(lead), true
	case len(fresh) == 1:
		ev.what = lead.Author + " commented"
		ev.detail, ev.quote = quoteOf(lead), true
	default:
		n := 0
		authors := map[string]bool{}
		for _, it := range fresh {
			n += max(it.Comments, 1)
			authors[it.Author] = true
		}
		ev.what = fmt.Sprintf("%d new comments", n)
		if len(authors) == 1 {
			ev.what = fmt.Sprintf("%s left %d comments", lead.Author, n)
		}
		ev.detail, ev.quote = quoteOf(lead), true
	}
	return ev, seen
}

func commentCount(n int) string {
	switch n {
	case 0:
		return ""
	case 1:
		return " · 1 comment"
	}
	return fmt.Sprintf(" · %d comments", n)
}

func quoteOf(it github.ActivityItem) string {
	body := firstLine(it.Body)
	if it.Path == "" {
		return body
	}
	at := it.Path
	if i := strings.LastIndexByte(at, '/'); i >= 0 {
		at = at[i+1:]
	}
	if it.Line > 0 {
		at += fmt.Sprintf(":%d", it.Line)
	}
	if body == "" {
		return at
	}
	return at + " · " + body
}

func readiness(pr github.PR, act github.Activity) string {
	var missing []string
	switch {
	case act.Needed > 0 && act.Approvals < act.Needed:
		if n := act.Needed - act.Approvals; n == 1 {
			missing = append(missing, "1 more approval needed")
		} else {
			missing = append(missing, fmt.Sprintf("%d more approvals needed", n))
		}
	case pr.ReviewDecision == "CHANGES_REQUESTED":
		missing = append(missing, "changes are still requested")
	}
	switch {
	case len(pr.Failed) > 0 || pr.ChecksSummary.Blocking():
		missing = append(missing, "checks are failing")
	case pr.Checks == "PENDING" || pr.Checks == "EXPECTED" || pr.ChecksSummary.Pending > 0:
		missing = append(missing, "checks are running")
	}
	if pr.Mergeable == "CONFLICTING" {
		missing = append(missing, "it conflicts with "+pr.BaseRef)
	}
	if pr.Draft {
		missing = append(missing, "it is a draft")
	}
	if len(missing) == 0 {
		return "Ready to merge."
	}
	return "Not yet: " + strings.Join(missing, ", ") + "."
}

func outcomeNews(m *core.PRMemory, o github.Outcome, r prRead, st core.Settings) *prEvent {
	if o.Title != "" {
		m.Title = o.Title
	}
	ev := &prEvent{number: m.Number, title: m.Title, branch: o.BaseRef, at: r.now}
	switch o.State {
	case "MERGED":
		if (m.Mine || o.MergedBy == r.viewer) && o.MergeOID != "" && !st.PRAfterMergeOff && r.now.Before(o.MergedAt.Add(PRWatchFor)) {
			m.MergeOID, m.MergedBy, m.MergedAt, m.BaseRef, m.WatchUntil = o.MergeOID, o.MergedBy, o.MergedAt, o.BaseRef, o.MergedAt.Add(PRWatchFor)
		}
		if !m.Mine || o.MergedBy == r.viewer || o.MergedBy == "" || st.PRReviewsOff {
			return nil
		}
		ev.kind, ev.what, ev.detail = core.NewsMerged, o.MergedBy+" merged it", "Into "+o.BaseRef+"."
	case "CLOSED":
		if !m.Mine || o.ClosedBy == r.viewer || o.ClosedBy == "" || st.PRReviewsOff {
			return nil
		}
		ev.kind, ev.what = core.NewsClosed, o.ClosedBy+" closed it"
	default:
		m.Open = true
		return nil
	}
	return ev
}

func mergeNews(m *core.PRMemory, o github.Outcome, r prRead, st core.Settings) (ev *prEvent, done bool) {
	failed, pending := o.Failed()
	finished := len(o.Checks) > 0 && !pending
	done = !r.now.Before(m.WatchUntil) || finished
	if st.PRAfterMergeOff {
		return nil, done
	}
	who := m.MergedBy + " merged"
	if m.MergedBy == r.viewer {
		who = "you merged"
	}
	after := fmt.Sprintf("%s after %s.", agoText(r.now.Sub(m.MergedAt)), who)
	ev = &prEvent{number: m.Number, title: m.Title, branch: m.BaseRef, focus: core.PRFocusChecks, at: r.now}
	switch {
	case len(failed) > 0 && !sameNames(failed, m.MergeFailed):
		ev.kind, ev.what, ev.quiet = core.NewsAfterMerge, "Failed on "+m.BaseRef+" after the merge", len(m.MergeFailed) > 0
		ev.detail = nameList(failed) + " · " + after
		m.MergeFailed = failed
	case finished && len(failed) == 0 && len(m.MergeFailed) == 0 && !st.PRAfterMergePassOff:
		ev.kind, ev.what = core.NewsMergePassed, "Passed on "+m.BaseRef+" after the merge"
		ev.detail = checkCount(o.Checks) + " · " + after
	default:
		return nil, done
	}
	return ev, done
}

func pushNews(mem core.PRSpaceMemory, r prRead, st core.Settings) (head string, w *core.PushWatch, ev *prEvent) {
	h := r.head
	if h.OID == "" {
		return mem.Head, mem.Push, nil
	}
	w = mem.Push
	if mem.Head != "" && h.OID != mem.Head {
		old := w
		w = nil
		pushedAt := h.Committed
		if mem.ReadAt.After(pushedAt) {
			pushedAt = mem.ReadAt
		}
		if h.By == r.viewer && !h.FromPR && !st.PRAfterPushOff && r.now.Before(pushedAt.Add(PRWatchFor)) {
			w = &core.PushWatch{OID: h.OID, Branch: r.branch, Headline: h.Headline, URL: r.repoURL + "/commit/" + h.OID + "/checks",
				PushedAt: pushedAt, WatchUntil: pushedAt.Add(PRWatchFor)}
			if old != nil && len(old.Failed) > 0 {
				ev = &prEvent{push: true, retract: true}
			}
		}
	}
	if w == nil || w.OID != h.OID {
		return h.OID, nil, ev
	}
	if ev != nil {
		return h.OID, w, ev
	}
	watch := *w
	w = &watch
	failed, pending := h.Failed()
	finished := len(h.Checks) > 0 && !pending
	done := !r.now.Before(w.WatchUntil) || finished
	after := agoText(r.now.Sub(w.PushedAt)) + " after your push."
	ev = &prEvent{push: true, title: w.Headline, branch: w.Branch, url: w.URL, at: r.now}
	switch {
	case st.PRAfterPushOff:
		ev = nil
	case len(failed) > 0 && !sameNames(failed, w.Failed):
		ev.kind, ev.what, ev.quiet = core.NewsPushFailed, "Failed on "+w.Branch+" after your push", len(w.Failed) > 0
		ev.detail = nameList(failed) + " · " + after
		w.Failed = failed
	case finished && len(failed) == 0 && len(w.Failed) == 0:
		ev.kind, ev.what = core.NewsPushPassed, "Passed on "+w.Branch+" after your push"
		ev.detail = checkCount(h.Checks) + " · " + after
	default:
		ev = nil
	}
	if done {
		w = nil
	}
	return h.OID, w, ev
}

func checkCount(cs []github.Check) string {
	n := 0
	for _, c := range cs {
		if github.CheckOutcome(c) == "SUCCESS" {
			n++
		}
	}
	if n == 1 {
		return "1 check"
	}
	return fmt.Sprintf("%d checks", n)
}

func agoText(d time.Duration) string {
	switch {
	case d < time.Minute:
		return "moments"
	case d < time.Hour:
		return fmt.Sprintf("%d min", int(d/time.Minute))
	case d < 48*time.Hour:
		return fmt.Sprintf("%d h", int(d/time.Hour))
	}
	return fmt.Sprintf("%d days", int(d/(24*time.Hour)))
}
