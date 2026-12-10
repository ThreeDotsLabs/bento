package app

import (
	"cmp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/perf"
)

type rowLine struct {
	what, who, place, op string
}

func rowOp(it core.ApprovalItem) string {
	op := "row/" + string(it.Kind)
	switch it.Kind {
	case core.KindMergeOn, core.KindMergePR:
		if mergesLater(it) {
			op += "/auto"
		}
	case core.KindUpdateWorktree, core.KindRewriteCommits, core.KindRunCI, core.KindUpdatePR:
		if a := it.Param(core.GitParamAction); a != "" {
			op += "/" + a
		}
	}
	return op
}

func mergesLater(it core.ApprovalItem) bool {
	return it.Kind == core.KindMergeOn && core.MergeWhen(it.Param("when")) == core.MergeReady
}

func (a *App) rowPlace(it core.ApprovalItem) (place, who string) {
	id := core.ID(it.Param(core.GitParamWorktree))
	if it.Step != nil {
		id = it.Step.Worktree
	}
	if _, wt, ok := a.worktreeOf(id); ok && wt.RemEnv != "" {
		return string(wt.RemEnv), a.remoteOf(wt).Name
	}
	return perf.ThisMac, "git"
}

func (a *App) rowSite(card core.ApprovalCard, it core.ApprovalItem) core.PRWords {
	if w := it.PRWords(); w.Site != "" {
		return w
	}
	if it.Step != nil {
		return coreWords(a.Host(it.Step.Worktree).Words)
	}
	if sp := core.ID(it.Param("space")); sp != "" {
		return coreWords(a.spaceWords(sp))
	}
	if wt := card.ShipFor(); wt != "" {
		return coreWords(a.Host(wt).Words)
	}
	return core.GitHubPRWords
}

func rowRef(card core.ApprovalCard, it core.ApprovalItem, w core.PRWords) string {
	n, _ := strconv.Atoi(it.Param("number"))
	if n == 0 && it.Step != nil {
		n = card.ShipPR()
	}
	if n == 0 {
		return "the " + w.PR()
	}
	return cmp.Or(w.Mark, core.GitHubPRWords.Mark) + strconv.Itoa(n)
}

func (a *App) rowLineOf(card core.ApprovalCard, it core.ApprovalItem) (rowLine, bool) {
	l := rowLine{place: perf.ThisMac, op: rowOp(it)}
	site := a.rowSite(card, it)
	host := func(doing string) (rowLine, bool) {
		l.who = site.SiteName()
		l.what = l.who + " is " + doing
		return l, true
	}
	git := func(doing string) (rowLine, bool) {
		place, who := a.rowPlace(it)
		l.place, l.who, l.what = place, who, who+" is "+doing
		return l, true
	}
	ref := rowRef(card, it, site)
	branch := "the branch"
	if _, wt, ok := a.worktreeOf(core.ID(it.Param(core.GitParamWorktree))); ok && wt.Branch != "" {
		branch = wt.Branch
	}
	switch it.Kind {
	case core.KindMergePR, core.KindMergeOn:
		if it.Kind == core.KindMergeOn && core.MergeWhen(it.Param("when")) == core.MergeLeave {
			return rowLine{}, false
		}
		if it.Param("auto_merge") == "off" {
			return host("turning auto-merge off for " + ref)
		}
		if mergesLater(it) {
			return host("turning auto-merge on for " + ref)
		}
		return host("merging " + ref)
	case core.KindRunCI:
		switch it.Param(core.GitParamAction) {
		case core.CIWordCancel:
			return host("cancelling the run")
		case core.CIWordRunWorkflow:
			return host("starting " + cmp.Or(it.Param(core.CIParamWorkflow), "the workflow"))
		}
		return host("re-running the checks")
	case core.KindUpdatePR:
		return host("updating " + ref)
	case core.KindOpenPR:
		return host("opening the " + site.PR())
	case core.KindComment:
		return host("posting the comment on " + ref)
	case core.KindReply:
		return host("posting the reply on " + ref)
	case core.KindReview:
		return host("posting the review on " + ref)
	case core.KindUpdateWorktree:
		switch it.Param(core.GitParamAction) {
		case core.UpdateFetch:
			return git("fetching from origin")
		case core.UpdateWordMergeIntoBase, core.UpdateWordFastForwardBase:
			return git("putting " + branch + " on its base")
		}
		return git("updating " + branch)
	case core.KindRewriteCommits:
		switch it.Param(core.GitParamAction) {
		case core.RewriteAmend:
			return git("amending the last commit of " + branch)
		case core.RewriteReword:
			return git("rewording a commit of " + branch)
		case core.RewriteUndo:
			return git("undoing the last commit of " + branch)
		}
		return git("rewriting the commits of " + branch)
	case core.KindRollback:
		return git("rolling back " + plural(len(core.GitPaths(it)), "file", "files") + " in " + branch)
	case core.KindRestore:
		l.what = "bento is bringing back " + restoreWhat(it.Param(core.RestoreParamItem))
		return l, true
	case core.KindAddRemEnv:
		dest := it.Param(core.RemEnvParamDest)
		l.place, l.who, l.what = usualConnectPlace(dest), "ssh", "ssh is connecting to "+dest
		return l, true
	case core.KindUpdateRemEnv:
		if h, ok := a.State.RemEnv(core.ID(it.Param(core.RemEnvParamID))); ok {
			l.place, l.who, l.what = string(h.ID), h.Name, "This Mac is updating bento's server on "+h.Name
			return l, true
		}
	case core.KindRemoveRemEnvServer:
		if h, ok := a.State.RemEnv(core.ID(it.Param(core.RemEnvParamID))); ok {
			l.place, l.who, l.what = string(h.ID), h.Name, "This Mac is removing bento's server from "+h.Name
			return l, true
		}
	}
	return rowLine{}, false
}

func restoreWhat(item string) string {
	kind, _, _ := strings.Cut(item, ":")
	switch kind {
	case "tab":
		return "the closed tab"
	case "space":
		return "the closed space"
	case "worktree":
		return "the removed worktree"
	case "move":
		return "the moved changes"
	case "rollback":
		return "the rolled back changes"
	case "update":
		return "the branch as it was before the update"
	}
	return "what was undone"
}

func (a *App) startRowLine(now time.Time, card core.ApprovalCard, it core.ApprovalItem) {
	l, ok := a.rowLineOf(card, it)
	if !ok {
		return
	}
	since := it.Began
	if since.IsZero() {
		since = now
	}
	w := core.StepWait{What: l.what, Who: l.who, Since: since, Typical: a.usual().Typical(l.place, l.op), Forecast: a.usual().Forecast(l.place, l.op, now)}
	a.apply(now, core.SetRowProgress{CardID: card.ID, ItemID: it.ID, Progress: core.RowProgress{Doing: it.Title, Started: since, Waits: []core.StepWait{w}}})
}

func (a *App) rowWait(cardID, itemID core.ID, w core.StepWait, again bool) {
	card, ok := a.State.Card(cardID)
	if !ok {
		return
	}
	it, ok := card.Item(itemID)
	if !ok || it.Result != core.ResultRunning {
		return
	}
	now := a.now()
	var p core.RowProgress
	if it.Progress != nil {
		p = *it.Progress
	}
	p.Started = cmp.Or(p.Started, it.Began)
	if p.Doing == "" {
		p.Doing = it.Title
	}
	waits := slices.Clone(p.Waits)
	last := len(waits) - 1
	if again && last >= 0 && waits[last].Ended.IsZero() {
		waits[last] = w
	} else {
		for i := range waits {
			if waits[i].Ended.IsZero() {
				waits[i].Ended = now
			}
		}
		waits = append(waits, w)
	}
	p.Waits = waits
	a.apply(now, core.SetRowProgress{CardID: cardID, ItemID: itemID, Progress: p})
}

func (a *App) rowWaitAgain(cardID, itemID core.ID) {
	card, ok := a.State.Card(cardID)
	if !ok {
		return
	}
	it, ok := card.Item(itemID)
	if !ok || it.Progress == nil || len(it.Progress.Waits) == 0 {
		return
	}
	first := it.Progress.Waits[0]
	a.rowWait(cardID, itemID, core.StepWait{What: first.What, Since: a.now(), Typical: first.Typical}, false)
}

func (a *App) rowTook(card core.ApprovalCard, it core.ApprovalItem, at time.Time) {
	if it.Began.IsZero() {
		return
	}
	place := perf.ThisMac
	if l, ok := a.rowLineOf(card, it); ok {
		place = l.place
	} else if p, _ := a.rowPlace(it); p != "" {
		place = p
	}
	a.usual().Add(place, rowOp(it), at.Sub(it.Began), at)
}
