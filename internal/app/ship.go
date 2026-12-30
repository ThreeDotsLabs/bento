package app

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/analytics"
	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/concierge"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/git"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/oswords"
	"github.com/ThreeDotsLabs/bento/internal/review"
	"github.com/ThreeDotsLabs/bento/internal/secrets"
)

type shipArgs struct {
	Commit *shipCommitArg `json:"commit"`
	Push   *struct {
		Remote         string `json:"remote"`
		Branch         string `json:"branch"`
		ForceWithLease string `json:"force_with_lease"`
	} `json:"push"`
	OpenPR *openPRArg `json:"open_pr"`
	Merge  *struct {
		When   string `json:"when"`
		Bypass bool   `json:"bypass"`
		Method string `json:"method"`
	} `json:"merge"`
	Replies []struct {
		Note string `json:"note"`
		Text string `json:"text"`
	} `json:"replies"`
	Comment  []commentArg `json:"comment"`
	LeaveOut []struct {
		Path string `json:"path"`
		Why  string `json:"why"`
	} `json:"leave_out"`
	noPush, noPR  string
	noShort       string
	step          stepArgs
	pullFirst     bool
	pushImportant []importantArg
}

type openPRArg struct {
	Title       string   `json:"title"`
	Body        string   `json:"body"`
	Base        string   `json:"base"`
	Draft       bool     `json:"draft"`
	HeadRepo    string   `json:"head_repo"`
	Reviewers   []string `json:"reviewers"`
	Attachments []string `json:"attachments"`
	NewBranch   string   `json:"new_branch"`
}

type shipCommitArg struct {
	Message string   `json:"message"`
	Files   []string `json:"files"`
	Hunks   []struct {
		Path  string `json:"path"`
		Lines string `json:"lines"`
	} `json:"hunks"`
	Generated []generatedArg `json:"generated"`
	Important []importantArg `json:"important"`
}

type generatedArg struct {
	Paths   []string `json:"paths"`
	Command string   `json:"command"`
	from    string
	team    bool
}

func (a shipArgs) leaveOut() map[string]string {
	if len(a.LeaveOut) == 0 {
		return nil
	}
	out := make(map[string]string, len(a.LeaveOut))
	for _, l := range a.LeaveOut {
		out[strings.TrimPrefix(strings.TrimSpace(l.Path), "./")] = strings.TrimSpace(l.Why)
	}
	return out
}

type shipSeen struct {
	sp         core.Space
	wt         core.Worktree
	dir, root  string
	caller     core.ID
	by         string
	replaces   core.ID
	edited     []string
	notSecrets []string
	userEdited []string
	agent      core.ID
	made       []core.MadeCommit
	target     gitdiff.Target
	token      string
	list       PRList
	listed     bool
	review     reviewSetup
	prBase     string
	parent     *parentOut
	drafts     []string
	place      gitPlace
	branchRow  *core.ApprovalItem
	work       string
	branches   []string
}

type shipRead struct {
	git                 git.Repo
	branch, head        string
	base                string
	baseRef, baseRemote string
	size                shipSize
	baseKnown           bool
	files               []gitdiff.File
	pins                []core.PinnedFile
	draft               []string
	commits             []gitdiff.AgentCommit
	merges              map[string]gitdiff.MergeFacts
	made                map[string]string
	mine                map[string]bool
	approved            map[string]time.Time
	mergeHead           string
	identity            string
	hooks               []string
	signs               bool
	commitFacts         []core.RowFact
	generated           []core.GeneratedLabel

	target                                    gitdiff.Target
	targets                                   []core.PushChoice
	remoteHead                                string
	remoteTip                                 string
	remoteAsked                               bool
	pushURL, fetchURL, resolvedRepo, plainURL string
	baseHost                                  string
	incoming                                  []gitdiff.OutCommit
	rewritten                                 bool
	pushFacts                                 []core.RowFact
	newBranch                                 *newBranch
	cannotPush, cannotPR                      string
	cannotShort                               string
	cannotNow, cannotMerge                    bool
	mergeUnread                               bool
	stopWay                                   core.StopWay
	pull                                      *core.PullCheck

	host        string
	baseRepo    forge.RepoFacts
	headRepo    forge.RepoFacts
	ghErr       error
	prFacts     []core.RowFact
	existing    forge.PR
	exists      bool
	rules       forge.BranchRules
	detail      forge.Detail
	replies     []core.ApprovalItem
	attachments []string
}

func (a *App) ship(ctx context.Context, caller concierge.Caller, raw json.RawMessage) (any, error) {
	var args shipArgs
	if err := decode(raw, &args); err != nil {
		return nil, err
	}
	if args.Commit == nil && args.Push == nil && args.OpenPR == nil && args.Merge == nil {
		return nil, errors.New("give at least one step: commit, push, open_pr or merge")
	}
	if len(args.Comment) > 0 && args.Push == nil {
		return nil, errors.New("comment answers what the push sends and goes after it: give push too, or post with the comment tool")
	}
	if hasAttachments(args.Comment) {
		return nil, errors.New("comment: files go with the comment tool, which uploads them when its row runs")
	}
	for i, c := range args.Comment {
		if c.Review != nil {
			return nil, fmt.Errorf("comment %d: a review goes with the comment tool, not in this step", i+1)
		}
	}
	if args.Commit != nil && strings.TrimSpace(args.Commit.Message) == "" {
		return nil, errors.New("commit needs a message")
	}
	if args.Commit != nil {
		if err := checkGeneratedArgs(args.Commit.Generated); err != nil {
			return nil, err
		}
	}
	for i, l := range args.LeaveOut {
		if strings.TrimSpace(l.Path) == "" {
			return nil, fmt.Errorf("leave_out %d: give the path of the change you leave out", i+1)
		}
		if strings.TrimSpace(l.Why) == "" {
			return nil, fmt.Errorf("leave_out %d (%s): say why you leave it out, in a few words the user reads on the card", i+1, l.Path)
		}
	}
	if args.OpenPR != nil && strings.TrimSpace(args.OpenPR.Title) == "" {
		return nil, errors.New("open_pr needs a title")
	}
	if args.Merge != nil {
		switch core.MergeWhen(args.Merge.When) {
		case core.MergeReady, core.MergeNow:
		default:
			return nil, errors.New("merge.when is ready (auto-merge) or now")
		}
	}
	var seen shipSeen
	var refused error
	if err := a.onLoop(ctx, func() { seen, refused = a.shipSnapshot(caller, args) }); err != nil {
		return nil, err
	}
	if refused != nil {
		return nil, refused
	}
	read, err := a.shipReads(ctx, seen, args)
	if err != nil {
		return nil, err
	}
	var out any
	if err := a.onLoop(ctx, func() { out, err = a.stageShip(a.now(), caller, seen, args, read) }); err != nil {
		return nil, err
	}
	return out, err
}

func userDraftLeft(wt core.Worktree, card core.ApprovalCard) bool {
	if !card.Open() {
		return false
	}
	return card.Stale != "" || !slices.ContainsFunc(wt.Tabs, func(t core.Tab) bool { return t.Kind() == core.PaneShip })
}

func (a *App) shipSnapshot(caller concierge.Caller, args shipArgs) (shipSeen, error) {
	place, err := a.gitPlaceOf(a.scopeOf(caller.ID), args.step.Worktree)
	if err != nil {
		return shipSeen{}, err
	}
	sp, wt := place.sp, place.wt
	var replaces core.ID
	if other, ok := a.State.ShipCardOf(wt.ID); ok && other.Caller != caller.ID {
		switch {
		case core.IsShipCaller(other.Caller) && userDraftLeft(wt, other):
			replaces = other.Caller
		case core.IsShipCaller(other.Caller):
			return shipSeen{}, analytics.WrapFailure(fmt.Errorf("the user's own Ship… of %s is open in its Ship tab, drafted %s: wait for them to decide it, or work on without proposing yours", wt.Branch, other.Created.Format("2 Jan")),
				func(u *reportpb.Usage) { u.Shipping.StepRefused.UsersShipOpen++ })
		default:
			name := cmp.Or(other.CallerName, "another agent")
			return shipSeen{}, analytics.WrapFailure(fmt.Errorf("%s has a proposal open here: wait for the user to decide it, or work on without proposing yours", name),
				func(u *reportpb.Usage) { u.Shipping.StepRefused.OtherAgentsCardOpen++ })
		}
	}
	if card, ok := a.State.ProposalOf(caller.ID); ok && (card.Open() || card.State == core.CardRevising) {
		if ships := shipsOn(card); ships != "" && ships != wt.ID {
			_, other, _ := a.worktreeOf(ships)
			return shipSeen{}, analytics.WrapFailure(fmt.Errorf("your card holds %s's steps already, and a card holds one worktree's: call request_approval for it first, then stage %s's steps", other.DisplayName(), wt.DisplayName()),
				func(u *reportpb.Usage) { u.Shipping.StepRefused.CardHoldsOtherWorktree++ })
		}
	}
	seen := shipSeen{sp: sp, wt: wt, dir: expandHome(a.Files, wt.Path), root: expandHome(a.Files, sp.Path), caller: caller.ID, by: a.callerName(caller.ID),
		notSecrets: wt.Changes.NotSecrets, target: pushTarget(wt, wt.Branch), token: a.currentToken(), userEdited: slices.Clone(wt.UserEdited),
		review: a.reviewRules(), place: place, replaces: replaces}
	seen.made = slices.Clone(wt.Made)
	if parent := a.parentOf(wt); parent != nil && parent.PR > 0 {
		seen.parent = parent
	}
	if ag, ok := a.State.AgentForPane(caller.ID); ok {
		if !place.notIts {
			seen.edited = slices.Clone(ag.Edited)
		}
		seen.agent = ag.ID
	}
	if args.Push != nil {
		seen.target = gitdiff.Target{Remote: cmp.Or(strings.TrimSpace(args.Push.Remote), seen.target.Remote), Branch: cmp.Or(strings.TrimSpace(args.Push.Branch), seen.target.Branch)}
	} else if card, ok := a.State.ProposalOf(caller.ID); ok {
		for _, it := range slices.Concat(card.Items, card.Next) {
			if it.Kind == core.KindPush && it.Param("remote") != "" {
				seen.target = gitdiff.Target{Remote: it.Param("remote"), Branch: cmp.Or(it.Param("branch"), seen.target.Branch)}
			}
		}
	}
	if card, ok := a.State.ProposalOf(caller.ID); ok && args.OpenPR == nil {
		for _, it := range slices.Concat(card.Items, card.Next) {
			if it.Kind == core.KindOpenPR && it.Param("base") != "" {
				seen.prBase = it.Param("base")
			}
		}
	}
	if len(sp.Worktrees) > 0 {
		seen.list, seen.listed = a.PullRequests(sp.Worktrees[0].ID)
	}
	message := ""
	if card, ok := a.State.ProposalOf(caller.ID); ok {
		seen.drafts = draftPaths(card)
		seen.branchRow = branchRowOf(card)
		for _, it := range slices.Concat(card.Items, card.Next) {
			if it.Kind == core.KindCommit && message == "" {
				message = it.CommitMessage()
			}
		}
	}
	if args.OpenPR != nil {
		seen.work = a.workOf(wt, cmp.Or(message, args.OpenPR.Title))
		seen.branches = branchesOf(sp)
	}
	return seen, nil
}

func (a *App) checkPull(ctx context.Context, dir, head, onto string, paths []string) *core.PullCheck {
	v, err := a.realAt(dir).RebaseCheck(ctx, git.RebaseCheck{Onto: git.Oid(onto), Upstream: git.Oid(onto), Tip: git.Oid(head), Paths: paths})
	return checkVerdict(onto, v.Conflicts, err)
}

func pullRow(wt core.Worktree, r shipRead, byBento, heard bool, callee string) core.ApprovalItem {
	t := r.target
	check := *r.pull
	check.ByBento = byBento
	check.Heard = heard && check.Verdict == core.PullConflicts
	in := foldIncoming(r.incoming)
	row := core.ApprovalItem{Ref: core.RefPull, Kind: core.KindPull, Verb: "Pull",
		Title:  "Pull " + pullCount(in) + " from " + t.String(),
		Detail: "rebases onto them, then the push sends the branch",
		Step: &core.ShipStep{Worktree: wt.ID, Target: core.PushTarget{Remote: t.Remote, Branch: t.Branch}, Sha: r.head, RemoteHead: r.remoteHead, Pull: &check, Overwrites: in,
			HeadRepo: r.headRepo.Name, RemoteTip: r.remoteTip, RemoteAsked: r.remoteAsked,
			PushURL: r.pushURL, FetchURL: r.fetchURL, ResolvedRepo: r.resolvedRepo, HeadRef: core.CanonRepo(cmp.Or(r.host, core.DefaultCodeHost), r.headRepo.Name)}}
	row.Problem = core.PullProblem(&check, callee)
	return row
}

func foldIncoming(incoming []gitdiff.OutCommit) []core.OriginCommit {
	byOID := map[string]gitdiff.OutCommit{}
	for _, c := range incoming {
		byOID[c.OID] = c
	}
	reach := func(from string) map[string]bool {
		seen := map[string]bool{}
		stack := []string{from}
		for len(stack) > 0 {
			oid := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			c, ok := byOID[oid]
			if !ok || seen[oid] {
				continue
			}
			seen[oid] = true
			stack = append(stack, c.Parents...)
		}
		return seen
	}
	brought := map[string]bool{}
	nested := map[string][]core.OriginCommit{}
	for _, c := range incoming {
		if len(c.Parents) < 2 || brought[c.OID] {
			continue
		}
		first := reach(c.Parents[0])
		mine := map[string]bool{}
		for _, p := range c.Parents[1:] {
			for oid := range reach(p) {
				if !first[oid] && !brought[oid] {
					mine[oid] = true
				}
			}
		}
		for _, o := range incoming {
			if mine[o.OID] {
				brought[o.OID] = true
				nested[c.OID] = append(nested[c.OID], originOf(o))
			}
		}
	}
	var out []core.OriginCommit
	for _, c := range incoming {
		if brought[c.OID] {
			continue
		}
		oc := originOf(c)
		if len(c.Parents) > 1 {
			oc.Merge, oc.Brings = true, nested[c.OID]
		}
		out = append(out, oc)
	}
	return out
}

func originOf(c gitdiff.OutCommit) core.OriginCommit {
	return core.OriginCommit{Short: c.Short, Subject: c.Subject, Author: c.Author, When: c.When}
}

func pullCount(in []core.OriginCommit) string {
	var merges []core.OriginCommit
	plain := 0
	for _, c := range in {
		if c.Merge {
			merges = append(merges, c)
		} else {
			plain++
		}
	}
	if len(merges) == 0 {
		return plural(plain, "commit", "commits")
	}
	var brings []core.OriginCommit
	for _, m := range merges {
		brings = append(brings, m.Brings...)
	}
	what := plural(len(brings), "commit", "commits")
	if prs := core.BringsPRs(brings); prs == len(brings) && prs > 0 {
		what = plural(prs, "PR", "PRs")
	}
	s := plural(len(merges), "merge", "merges")
	if len(merges) == 1 {
		if name := mergedName(merges[0].Subject); name != "" {
			s += " of " + name
		}
	}
	s += " (" + what + ")"
	if plain > 0 {
		s += " and " + plural(plain, "commit", "commits")
	}
	return s
}

func mergedName(subject string) string {
	for _, kind := range []string{"Merge remote-tracking branch '", "Merge branch '"} {
		if _, after, ok := strings.Cut(subject, kind); ok {
			if name, _, ok := strings.Cut(after, "'"); ok {
				if _, short, ok := strings.Cut(name, "/"); ok && kind == "Merge remote-tracking branch '" {
					return short
				}
				return name
			}
		}
	}
	return ""
}

func flatIncoming(in []core.OriginCommit) []core.OriginCommit {
	var out []core.OriginCommit
	for _, c := range in {
		out = append(out, c)
		out = append(out, c.Brings...)
	}
	return out
}

func draftPaths(card core.ApprovalCard) []string {
	var paths []string
	for _, it := range slices.Concat(card.Items, card.Next) {
		if it.Kind != core.KindCommit || it.Off || it.Result == core.ResultDone || it.Step == nil {
			continue
		}
		for _, f := range it.Step.Files {
			if it.CommitDraft().Ticked(f, true) && !slices.Contains(paths, f) {
				paths = append(paths, f)
			}
		}
	}
	return paths
}

const shipNetworkFor = 30 * time.Second

func (a *App) shipReads(ctx context.Context, s shipSeen, args shipArgs) (shipRead, error) {
	net, cancel := context.WithTimeout(ctx, shipNetworkFor)
	defer cancel()
	r := shipRead{target: s.target, git: a.gitAt(s.dir), cannotPush: args.noPush, cannotPR: args.noPR, cannotShort: args.noShort}
	if args.OpenPR != nil && len(args.OpenPR.Attachments) > 0 {
		paths, err := checkAttachments(a.Files, s.dir, args.OpenPR.Attachments, a.forgeForSpace(s.sp.ID).CheckAttachment)
		if err != nil {
			return r, fmt.Errorf("open_pr: %w", err)
		}
		r.attachments = paths
	}
	ch, err := gitdiff.Status(ctx, r.git)
	if err != nil {
		return r, gitReadFailed("Could not read the worktree's changes", err)
	}
	if r.head = ch.Head; r.head == "" && args.Commit == nil && len(s.drafts) == 0 {
		return r, fmt.Errorf("%w: its first commit comes before anything else", git.ErrNoCommits)
	}
	r.branch = s.wt.Branch
	if ch.Branch != "" {
		r.branch = ch.Branch
	}
	r.files = ch.Files
	merging := false
	if ch.Open != "" && args.Commit != nil {
		if ch.Open != gitdiff.OpenMerge {
			return r, fmt.Errorf("a %s is open in the worktree: finish or abort it before you commit", ch.Open)
		}
		if files := conflicted(ch); len(files) > 0 {
			if core.IsShipCaller(s.caller) {
				return r, fmt.Errorf("the merge in progress has conflicts in %s. Resolve them, add them with git add, then press Ship… again", strings.Join(files, ", "))
			}
			return r, fmt.Errorf("the merge in progress has conflicts in %s: resolve them and git add them, then stage the commit", strings.Join(files, ", "))
		}
		r.mergeHead, merging = gitdiff.RefHead(ctx, r.git, "MERGE_HEAD"), true
		for _, f := range ch.Files {
			r.draft = append(r.draft, f.Path)
		}
	}
	r.base, r.baseKnown = s.wt.PR.Branch.BaseBranch(), s.wt.PR.Branch.Base != ""
	if r.base == "" && s.parent != nil {
		r.base, r.baseKnown = s.parent.Branch, true
	}
	if r.base == "" {
		r.base = cmp.Or(s.list.Info.DefaultBranch, a.defaultBranchOf(s.dir), "main")
	}
	if args.Push != nil || args.OpenPR != nil || args.Merge != nil {
		if err := checkHasRemote(ctx, r.git); err != nil {
			return r, err
		}
	}
	if args.Push != nil && strings.TrimSpace(args.Push.Remote) != "" {
		if err := checkPushTarget(ctx, r.git, s.target); err != nil {
			return r, err
		}
	}
	if args.Push != nil || args.OpenPR != nil || args.Merge != nil {
		_ = gitdiff.FetchBranch(net, r.git, s.target)
	}
	r.readCommits(s)
	if args.Commit != nil && !merging {
		if err := a.shipCommitReads(s, args, &r); err != nil {
			return r, err
		}
	}
	if args.Push != nil {
		if push, fetch, err := r.git.RemoteURLs(ctx, s.target.Remote); err == nil && push != "" && !strings.Contains(push, "\n") {
			r.pushURL, r.fetchURL = push, fetch
			r.resolvedRepo = a.resolvedRepo(s.dir, push, fetch)
			if tip, err := r.git.RemoteHead(net, push, s.target.Branch); err == nil {
				r.remoteTip, r.remoteAsked = string(tip), true
			}
		}
		if c, err := r.git.Config(ctx); err == nil {
			for _, rm := range c.Remotes {
				if rm.Name == s.target.Remote {
					r.plainURL = rm.FetchURL
				}
			}
		}
	}
	if args.Push != nil || args.OpenPR != nil || args.Merge != nil {
		r.remoteHead = s.target.Head(ctx, r.git)
		r.incoming, r.rewritten, _ = gitdiff.Apart(ctx, r.git, r.branch, r.head, r.remoteHead)
		if len(r.incoming) > 0 && !r.rewritten && args.Push != nil && args.Push.ForceWithLease == "" {
			paths := slices.Clone(s.drafts)
			for _, f := range r.draft {
				if !slices.Contains(paths, f) {
					paths = append(paths, f)
				}
			}
			r.pull = a.checkPull(ctx, s.dir, r.head, r.remoteHead, paths)
		}
	}
	if args.Push != nil || args.OpenPR != nil || args.Merge != nil {
		if err := a.shipGitHubReads(net, s, args, &r); err != nil {
			return r, err
		}
		if err := a.firstBranchReads(net, s, args, &r); err != nil {
			return r, err
		}
		a.shipBase(ctx, net, s, &r)
		a.firstPushReads(ctx, net, args, &r)
	}
	if err := a.newBranchReads(ctx, s, args, &r); err != nil {
		return r, err
	}
	if args.Push != nil && r.cannotPush == "" {
		r.targets = a.pushChoices(net, s, &r, r.branch)
		if n := r.newBranch; n != nil {
			n.here, n.there = r.targets, a.pushChoices(net, s, &r, n.name)
			if s.branchRow != nil && !s.branchRow.Off {
				r.targets = n.there
			}
		}
	}
	if r.newBranch != nil && (s.branchRow == nil || !s.branchRow.Off) {
		r.incoming, r.rewritten, r.pull = nil, false, nil
	}
	if err := checkImportantPaths(ctx, &r, args); err != nil {
		return r, err
	}
	r.size = readShipSize(a.Files, ctx, r.git, s.dir, s.review.withSpace(a.Files, s.root).patterns(loadGitattributes(a.Files, ctx, r.git, s.dir)), &r)
	if len(args.Comment) > 0 {
		repo, _ := a.linkRepo(r.baseRepo.Name)
		for i, c := range args.Comment {
			c.Space = string(s.sp.ID)
			row, err := a.commentRow(ctx, s.token, c, commentSeen{space: s.sp, repo: repo})
			if err != nil {
				return r, fmt.Errorf("comment %d: %w", i+1, err)
			}
			r.replies = append(r.replies, row)
		}
	}
	return r, nil
}

func checkHasRemote(ctx context.Context, repo git.Facts) error {
	c, err := repo.Config(ctx)
	if err != nil {
		return gitReadFailed("Could not read the repository's remotes", err)
	}
	if len(c.Remotes) > 0 {
		return nil
	}
	return analytics.WrapFailure(errors.New("this repository has no remote, so there is nowhere to push and no pull request to open or merge: propose the commit alone, and tell the user the rest needs a remote"),
		func(u *reportpb.Usage) { u.Shipping.StepRefused.NoRemote++ })
}

func checkPushTarget(ctx context.Context, repo git.Facts, t gitdiff.Target) error {
	if strings.HasPrefix(t.Remote, "-") || strings.HasPrefix(t.Branch, "-") {
		return fmt.Errorf("push.remote %q and push.branch %q: neither can start with -", t.Remote, t.Branch)
	}
	c, err := repo.Config(ctx)
	if err != nil {
		return gitReadFailed("Could not read the repository's remotes", err)
	}
	var names []string
	for _, rm := range c.Remotes {
		if rm.Name == t.Remote {
			return nil
		}
		names = append(names, rm.Name)
	}
	return analytics.WrapFailure(fmt.Errorf("push.remote %q is no remote of this repository: its remotes are %s", t.Remote, strings.Join(names, ", ")),
		func(u *reportpb.Usage) { u.Shipping.StepRefused.UnknownRemote++ })
}

func (a *App) shipBase(ctx, net context.Context, s shipSeen, r *shipRead) {
	before := r.baseRef
	at := gitdiff.RefHead(ctx, r.git, before)
	r.baseRemote = a.baseRemote(s.dir, r.baseRepo)
	_ = gitdiff.FetchBranch(net, r.git, gitdiff.Target{Remote: r.baseRemote, Branch: r.base})
	if ref := r.baseRefIn(ctx, r.git); ref != before || gitdiff.RefHead(ctx, r.git, ref) != at {
		r.readCommits(s)
	}
}

func (a *App) baseRemote(dir string, repo forge.RepoFacts) string {
	if repo.Name == "" {
		return "origin"
	}
	for _, rf := range a.remotesOf(dir) {
		if rf.Host == "" && strings.EqualFold(rf.Repo, repo.Name) {
			return rf.Name
		}
	}
	return "origin"
}

func (r *shipRead) baseRefIn(ctx context.Context, repo git.Facts) string {
	ref := "refs/remotes/" + cmp.Or(r.baseRemote, "origin") + "/" + r.base
	if gitdiff.RefHead(ctx, repo, ref) == "" {
		return r.base
	}
	return ref
}

func (r *shipRead) readCommits(s shipSeen) {
	ctx := context.Background()
	baseRef := r.baseRefIn(ctx, r.git)
	r.baseRef = baseRef
	r.commits, _ = gitdiff.BranchCommits(ctx, r.git, r.head, baseRef, s.target)
	for _, m := range s.made {
		if r.made == nil {
			r.made, r.mine = map[string]string{}, map[string]bool{}
		}
		r.made[m.OID] = m.By
		r.mine[m.OID] = m.Agent != "" && m.Agent == s.agent
		if !m.Approved.IsZero() {
			if r.approved == nil {
				r.approved = map[string]time.Time{}
			}
			r.approved[m.OID] = m.Approved
		}
	}
	for _, c := range r.commits {
		if c.Pushed || !c.Merge() {
			continue
		}
		if m, err := gitdiff.MergeFactsOf(ctx, realOf(r.git), c.OID); err == nil {
			if r.merges == nil {
				r.merges = map[string]gitdiff.MergeFacts{}
			}
			r.merges[c.OID] = m
		}
	}
}

func (a *App) shipCommitReads(s shipSeen, args shipArgs, r *shipRead) error {
	byPath := map[string]gitdiff.File{}
	for _, f := range r.files {
		byPath[f.Path] = f
	}
	want := args.Commit.Files
	leave := args.leaveOut()
	var held []string
	for _, p := range want {
		p = strings.TrimPrefix(strings.TrimSpace(p), "./")
		if _, out := leave[p]; out {
			return fmt.Errorf("%s is in commit.files and in leave_out: take it, or leave it out", p)
		}
	}
	for p := range leave {
		if _, ok := byPath[p]; !ok {
			return fmt.Errorf("leave_out: %s has no uncommitted change (get_changes lists them)", p)
		}
	}
	if len(want) == 0 {
		for _, f := range r.files {
			if _, out := leave[f.Path]; out {
				continue
			}
			if f.Kind == gitdiff.Untracked && review.HoldBack(f.Path, f.Size, f.Binary, f.NewMode) != "" {
				held = append(held, f.Path)
				continue
			}
			want = append(want, f.Path)
		}
	}
	if !core.IsShipCaller(s.caller) {
		want = slices.DeleteFunc(want, func(p string) bool {
			return slices.Contains(s.userEdited, strings.TrimPrefix(strings.TrimSpace(p), "./"))
		})
	}
	hunks := map[string]map[string]bool{}
	for _, h := range args.Commit.Hunks {
		f, ok := byPath[strings.TrimPrefix(h.Path, "./")]
		if !ok {
			return fmt.Errorf("hunks: %s has no uncommitted change", h.Path)
		}
		ids, err := hunksOnLines(r.git, f.Path, h.Lines)
		if err != nil {
			return err
		}
		if hunks[f.Path] == nil {
			hunks[f.Path] = map[string]bool{}
		}
		for id := range ids {
			hunks[f.Path][id] = true
		}
		if !slices.Contains(want, f.Path) && !(!core.IsShipCaller(s.caller) && slices.Contains(s.userEdited, f.Path)) {
			want = append(want, f.Path)
		}
	}
	if !core.IsShipCaller(s.caller) {
		for p := range hunks {
			if slices.Contains(s.userEdited, p) {
				delete(hunks, p)
			}
		}
	}
	var whole []string
	for _, p := range want {
		p = strings.TrimPrefix(strings.TrimSpace(p), "./")
		f, ok := byPath[p]
		if !ok && core.IsShipCaller(s.caller) {
			continue
		}
		if !ok {
			return fmt.Errorf("files: %s has no uncommitted change (get_changes lists them)", p)
		}
		r.draft = append(r.draft, p)
		if f.OldPath != "" && !slices.Contains(r.draft, f.OldPath) {
			r.draft = append(r.draft, f.OldPath)
		}
		if hunks[p] == nil {
			whole = append(whole, p)
		}
		if f.OldPath != "" && !slices.Contains(whole, f.OldPath) {
			whole = append(whole, f.OldPath)
		}
	}
	if len(r.draft) == 0 && len(r.commits) == 0 {
		if core.IsShipCaller(s.caller) {
			return fmt.Errorf("nothing to ship in %s: its changes were undone while bento read them", s.wt.Branch)
		}
		if len(r.files) > 0 {
			return errors.New("there is nothing to commit: every change is left out, or the user's own (they changed it by hand, and tick it in themselves)")
		}
		return errors.New("there is nothing to commit: the worktree has no change")
	}
	ctx := context.Background()
	pins, err := gitdiff.PinFiles(a.Files, ctx, r.git, s.dir, whole)
	if err != nil {
		return gitReadFailed("Could not read the files", err)
	}
	for p, ids := range hunks {
		pin, err := gitdiff.PinHunks(ctx, r.git, p, ids)
		if err != nil {
			return err
		}
		pins = append(pins, pin)
	}
	for _, p := range pins {
		r.pins = append(r.pins, core.PinnedFile{Path: p.Path, Blob: p.Blob, Mode: p.Mode, Gone: p.Gone})
	}
	slices.SortFunc(r.pins, func(x, y core.PinnedFile) int { return strings.Compare(x.Path, y.Path) })
	for _, p := range held {
		r.commitFacts = append(r.commitFacts, core.RowFact{Kind: core.FactHeldBack, Text: "Left out: " + p + " " + string(review.HoldBack(p, byPath[p].Size, byPath[p].Binary, byPath[p].NewMode)), Path: p})
	}
	if r.head == "" {
		r.commitFacts = append(r.commitFacts, a.firstCommitFacts(ctx, s)...)
	}
	who, whoErr := a.commitsAs(ctx, r.git, s.dir)
	r.identity = who
	r.hooks = gitdiff.CommitHooks(a.Files, ctx, r.git)
	r.signs = gitdiff.Signs(ctx, r.git)
	if whoErr == nil {
		r.commitFacts = append(r.commitFacts, core.IdentityFact(who))
	}
	if waits := commitWaits(r.hooks, r.signs); waits != "" {
		r.commitFacts = append(r.commitFacts, core.RowFact{Kind: core.FactWaits, Text: waits})
	}
	r.commitFacts = append(r.commitFacts, a.shipFileFacts(s, r)...)
	if labels := append(slices.Clone(args.Commit.Generated), spaceGenerated(a.Files, s.root)...); len(labels) > 0 {
		r.generated = checkGenerated(a.Files, ctx, r.git, s.dir, labels, generatedCandidates(ctx, r.git, r))
		if f, ok := generatedFact(s.by, r.generated); ok {
			r.commitFacts = append(r.commitFacts, f)
		}
	}
	return nil
}

func commitWaits(hooks []string, signs bool) string {
	var parts []string
	if len(hooks) > 0 {
		parts = append(parts, "runs "+strings.Join(hooks, ", "))
	}
	if signs {
		parts = append(parts, "signs the commit (your key may ask)")
	}
	if len(parts) == 0 {
		return ""
	}
	return "The commit " + strings.Join(parts, " and ") + ": it waits as long as they do."
}

func (a *App) shipFileFacts(s shipSeen, r *shipRead) []core.RowFact {
	var facts []core.RowFact
	byPath := map[string]gitdiff.File{}
	for _, f := range r.files {
		byPath[f.Path] = f
	}
	ctx := context.Background()
	filters, _ := gitdiff.Filters(ctx, r.git, r.draft)
	var scanned []string
	for _, p := range r.draft {
		if f := byPath[p]; f.Kind != gitdiff.Deleted && !f.Binary {
			scanned = append(scanned, p)
		}
	}
	diffs, diffsErr := gitdiff.Diffs(ctx, r.git, scanned)
	scan := secrets.Default()
	total := 0
	for _, p := range r.draft {
		if f := byPath[p]; f.Kind != gitdiff.Deleted && !f.Binary {
			total += max(f.Added, 0)
		}
	}
	rf := a.forgeForHost(r.host)
	if !rf.Kind.Known() {
		rf = a.forgeForSpace(s.sp.ID)
	}
	maxFile := rf.Limits().MaxFileBytes
	site := rf.Words().Site
	progress := a.scanProgress(s.wt.ID, s.caller, total)
	defer progress.end()
	for _, p := range r.draft {
		f := byPath[p]
		if len(s.edited) > 0 && !wroteIt(s.edited, s.dir, p) {
			facts = append(facts, core.RowFact{Kind: core.FactNotTheirs, Text: p + " was not written by " + s.by, Path: p})
		}
		if filters[p] == "lfs" {
			facts = append(facts, core.RowFact{Kind: core.FactLFS, Text: p + " goes through Git LFS: the pre-push hook uploads it", Path: p})
		}
		if f.NewMode == "160000" || f.OldMode == "160000" {
			facts = append(facts, core.RowFact{Kind: core.FactSubmodule, Text: p + " is a submodule: the commit moves it to another commit", Warn: true, Path: p})
		}
		if maxFile > 0 && f.Size > maxFile {
			facts = append(facts, core.RowFact{Kind: core.FactBigFile, Text: fmt.Sprintf("%s is %d MB: %s refuses files over %d MB", p, f.Size>>20, site, maxFile>>20), Warn: true, Path: p})
		}
		if f.Kind == gitdiff.Deleted || f.Binary {
			continue
		}
		d, ok := diffs[p]
		if diffsErr != nil || !ok {
			continue
		}
		var lines []secrets.Line
		for _, h := range d.Hunks {
			for _, l := range h.Lines {
				if l.Kind == gitdiff.AddedLine {
					lines = append(lines, secrets.Line{N: l.NewNo, Text: l.Text})
				}
			}
		}
		hits := scan.Scan(p, lines)
		progress.read(max(f.Added, 0))
		for _, hit := range hits {
			if slices.Contains(s.notSecrets, hit.Fingerprint) {
				continue
			}
			where := p
			if hit.Line > 0 {
				where += ":" + strconv.Itoa(hit.Line)
			}
			facts = append(facts, core.RowFact{Kind: core.FactSecret, Text: secrets.Words(hit) + ": " + where, Warn: true, Path: p, Line: hit.Line, Key: hit.Fingerprint, Offer: core.OfferNotASecret})
		}
	}
	return facts
}

func wroteIt(edited []string, dir, p string) bool {
	for _, e := range edited {
		if e == p || strings.HasSuffix(e, "/"+p) || path.Join(dir, p) == e {
			return true
		}
	}
	return false
}

func hunksOnLines(g git.Changes, p, lines string) (map[string]bool, error) {
	from, to, err := lineRange(lines)
	if err != nil {
		return nil, fmt.Errorf("hunks: %s: %w", p, err)
	}
	d, err := gitdiff.Diff(context.Background(), g, p, gitdiff.AgainstHead)
	if err != nil {
		return nil, err
	}
	ids := map[string]bool{}
	for _, h := range d.Hunks {
		end := h.NewStart + max(h.NewLines, 1) - 1
		if h.NewStart <= to && end >= from {
			ids[h.ID] = true
		}
	}
	if len(ids) == 0 {
		return nil, fmt.Errorf("hunks: %s has no change on lines %s", p, lines)
	}
	return ids, nil
}

func lineRange(s string) (int, int, error) {
	a, b, ok := strings.Cut(strings.TrimSpace(s), "-")
	from, err := strconv.Atoi(strings.TrimSpace(a))
	if err != nil {
		return 0, 0, errors.New("lines is \"10-20\" or one line, \"12\"")
	}
	to := from
	if ok {
		if to, err = strconv.Atoi(strings.TrimSpace(b)); err != nil || to < from {
			return 0, 0, errors.New("lines is \"10-20\" or one line, \"12\"")
		}
	}
	return from, to, nil
}

func (a *App) shipGitHubReads(ctx context.Context, s shipSeen, args shipArgs, r *shipRead) error {
	targetRepo, err := a.remoteRepo(s.dir, s.target.Remote)
	if err != nil {
		if args.OpenPR != nil || args.Merge != nil {
			return errors.New(noPRsThere(s.sp.Name, a.pushesTo(ctx, r.git, s.dir, s.target.Remote)) + " Commit and push there; a pull request is the user's to open")
		}
		return nil
	}
	r.host = targetRepo.Host
	tf := a.forgeFor(targetRepo)
	if r.host != "" && !tf.Supported() {
		if r.cannotPR == "" {
			r.pushFacts = append(r.pushFacts, core.RowFact{Kind: core.FactRemEnv, Text: noPRsThere(s.sp.Name, r.host)})
		}
		if args.OpenPR != nil || args.Merge != nil {
			return errors.New(noPRsThere(s.sp.Name, r.host) + " Commit and push there; a pull request is the user's to open")
		}
		return nil
	}
	s.token = tf.TokenOr(s.token)
	fromGit := func() error {
		r.headRepo = forge.RepoFacts{Name: targetRepo.String(), Owner: targetRepo.Owner}
		if args.OpenPR != nil {
			r.baseHost = targetRepo.Host
			r.baseRepo = r.headRepo
			r.base = cmp.Or(strings.TrimSpace(args.OpenPR.Base), r.base)
			r.mergeUnread = true
		}
		return nil
	}
	waits := core.IsShipCaller(s.caller) && args.OpenPR != nil
	if s.token == "" && (args.Merge != nil && !waits || args.OpenPR != nil && !a.pushesToOrigin(s, targetRepo)) {
		if s.token = a.tokenOnceLooked(ctx, tf); s.token == "" {
			return errors.New(a.signInWhy(targetRepo.Host))
		}
	}
	if s.token == "" {
		return fromGit()
	}
	w := tf.Words()
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	c, err := tf.ClientWithToken(s.token)
	if err != nil {
		return err
	}
	baseRepo, err := a.repoOf(s.root)
	if err != nil {
		return fmt.Errorf("the space's origin is not a %s repository: %w", w.Site, err)
	}
	r.baseHost = baseRepo.Host
	if r.baseRepo, err = c.Repository(ctx, baseRepo); err != nil {
		r.ghErr = err
		switch mine := core.IsShipCaller(s.caller); {
		case mine && errors.Is(err, forge.ErrUnauthorized) && a.pushesToOrigin(s, targetRepo):
			a.forgetSignIn(tf)
			r.cannotMerge = args.OpenPR == nil
			return fromGit()
		case mine:
			a.shipHostSilent(r, args, baseRepo, w.Site, err)
			return nil
		}
		return hostFailedAs("Could not read "+baseRepo.String()+" on "+w.Site, err)
	}
	if d := r.baseRepo.DefaultBranch; !r.baseKnown && d != "" && d != r.base {
		r.base = d
	}
	r.headRepo = r.baseRepo
	if targetRepo.Owner != baseRepo.Owner || targetRepo.Name != baseRepo.Name {
		if r.headRepo, err = c.Repository(ctx, targetRepo); err != nil {
			if core.IsShipCaller(s.caller) {
				a.shipHostSilent(r, args, targetRepo, w.Site, err)
				return nil
			}
			return hostFailedAs("Could not read "+targetRepo.String()+" on "+w.Site, err)
		}
	}
	if args.OpenPR != nil && args.OpenPR.HeadRepo != "" && !strings.EqualFold(args.OpenPR.HeadRepo, r.headRepo.Name) {
		return fmt.Errorf("open_pr.head_repo is %s, but the push goes to %s (%s): push to a remote of %s", args.OpenPR.HeadRepo, s.target.Remote, r.headRepo.Name, args.OpenPR.HeadRepo)
	}
	list := s.list
	mine := core.IsShipCaller(s.caller) && args.OpenPR != nil
	if !s.listed || list.Err != "" || mine {
		if info, prs, _, err := c.ListPRs(ctx, baseRepo); err == nil {
			list = PRList{Info: info, PRs: prs}
		}
	}
	for _, pr := range list.PRs {
		if args.OpenPR != nil && pr.HeadRef == cmp.Or(strings.TrimSpace(args.OpenPR.Base), r.base) {
			continue
		}
		if pr.HeadIs(s.target.Branch, r.headRepo.Owner) {
			r.existing, r.exists = pr, true
		}
	}
	if r.exists {
		if d, err := c.PRDetail(ctx, baseRepo, r.existing.Number); err == nil {
			r.detail = d
		}
	}
	if args.Push != nil && !r.headRepo.CanPush {
		if !(r.exists && r.detail.MaintainerCanModify && r.baseRepo.CanPush) {
			if core.IsShipCaller(s.caller) {
				r.cannotPush, r.cannotShort = noWriteAccess(w.Site, r.headRepo.Name), core.NeedsWriteAccess
				if args.OpenPR != nil {
					r.cannotPR = r.cannotPush
				}
				return nil
			}
			return fmt.Errorf("you cannot push to %s (%s/%s): %s gives you no write access there. Push to a fork of yours and open the %s from it", r.headRepo.Name, s.target.Remote, s.target.Branch, w.Site, w.PR)
		}
	}
	if r.exists && !r.existing.OwnedBy(r.baseRepo.Viewer) {
		r.pushFacts = append(r.pushFacts, core.RowFact{Kind: core.FactOthersPR, Text: fmt.Sprintf("Changes %s's %s %s", r.existing.Author, w.PR, w.Ref(r.existing.Number)), Warn: true})
	}
	if mine && r.exists {
		args.OpenPR = nil
	}
	if args.OpenPR != nil && r.exists {
		return fmt.Errorf("%s %s is open for %s already (pr_for_head): leave open_pr out, the push updates it", w.PR, w.Ref(r.existing.Number), s.target)
	}
	if args.OpenPR == nil && s.prBase != "" {
		r.base = s.prBase
	}
	if r.exists && r.existing.BaseRef != "" {
		r.base = r.existing.BaseRef
	}
	if args.Merge != nil || args.OpenPR != nil {
		base := r.base
		if args.OpenPR != nil && args.OpenPR.Base != "" {
			base = args.OpenPR.Base
		}
		if r.exists {
			base = r.existing.BaseRef
		}
		r.base = base
		if rules, err := c.Rules(ctx, baseRepo, base, r.baseRepo.CanAdmin); err == nil {
			r.rules = rules
		}
		if r.exists {
			r.rules.Bypass = r.detail.CanMergeAsAdmin && len(r.rules.Required) > 0
		}
		if args.Merge != nil && core.MergeWhen(args.Merge.When) == core.MergeNow && len(r.rules.Required) > 0 && !r.rules.Bypass {
			return fmt.Errorf("you cannot bypass %s's rules (%s wants %s): propose merge with when: ready, or leave merge out", base, base, strings.Join(r.rules.Required, " and "))
		}
	}
	return nil
}

func (a *App) shipHostSilent(r *shipRead, args shipArgs, repo forge.Repo, site string, err error) {
	host := cmp.Or(repo.Host, "github.com")
	var why string
	r.cannotShort = "needs " + host
	var fe *forge.Error
	var gone *forge.Unreached
	switch {
	case errors.Is(err, context.DeadlineExceeded) || errors.As(err, &gone) && gone.TimedOut():
		why = host + " didn't answer in time. Try again in a moment."
	case gone != nil || unreachableHost(err):
		why = oswords.Say("This Mac can't reach " + host + ". Try again when the network is back.")
		r.cannotShort = core.NeedsNetwork
	default:
		why = hostSentence("Could not read "+repo.String()+" on "+site, err)
	}
	if errors.As(err, &fe) && fe.SAML {
		r.stopWay = core.StopWaySSO
	}
	r.cannotNow = true
	if args.Push != nil {
		r.cannotPush = why
	}
	if args.OpenPR != nil {
		r.cannotPR = why
	}
	r.cannotMerge = true
	r.baseHost, r.baseRepo = repo.Host, forge.RepoFacts{Name: repo.String(), Owner: repo.Owner}
	r.headRepo = r.baseRepo
}

func (a *App) pushChoices(ctx context.Context, s shipSeen, r *shipRead, branch string) []core.PushChoice {
	facts := map[string]forge.RepoFacts{}
	for _, f := range []forge.RepoFacts{r.baseRepo, r.headRepo} {
		if f.Name != "" {
			facts[strings.ToLower(f.Name)] = f
		}
	}
	factsOf := func(repo forge.Repo) (forge.RepoFacts, bool) {
		key := strings.ToLower(repo.String())
		if f, ok := facts[key]; ok {
			return f, true
		}
		rf := a.forgeFor(repo)
		token := rf.TokenOr(s.token)
		if token == "" {
			return forge.RepoFacts{}, false
		}
		c, err := rf.ClientWithToken(token)
		if err != nil {
			return forge.RepoFacts{}, false
		}
		ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		f, err := c.Repository(ctx, repo)
		if err != nil {
			return forge.RepoFacts{}, false
		}
		facts[key] = f
		return f, true
	}
	w := a.spaceWords(s.sp.ID)
	var out []core.PushChoice
	for _, rf := range a.remotesOf(s.dir) {
		ch := core.PushChoice{Remote: rf.Name, Branch: branch}
		exists := gitdiff.Target{Remote: rf.Name, Branch: branch}.Head(ctx, r.git) != ""
		switch f, ok := factsOf(rf.repo); {
		case rf.Host != "":
			ch.Tag, ch.Words = rf.Host, "Not GitHub or GitLab: bento commits and pushes there, without a pull request or a merge."
		case !ok:
			ch.Words = rf.Repo + ": " + a.forgeFor(rf.repo).Words().Site + "'s facts about it could not be read."
		case !f.CanPush:
			ch.Off = "you can't push to " + f.Name
		case f.IsFork && strings.EqualFold(f.Owner, f.Viewer):
			ch.Tag, ch.Words = "your fork", "A new branch on your fork. The "+w.PR+" comes from the fork."
			if exists {
				ch.Tag, ch.Words = "your fork", "Updates "+branch+" on your fork."
			}
		case exists:
			ch.Words = "Updates " + branch + " on " + f.Name + "."
			if r.exists && strings.EqualFold(f.Name, r.headRepo.Name) && r.existing.HeadRef == branch {
				ch.Words = fmt.Sprintf("Updates %s on %s, and %s %s with it.", branch, f.Name, w.PR, w.Ref(r.existing.Number))
			}
		default:
			ch.Tag, ch.Words = "new branch", f.Name+". Nobody else's work changes."
		}
		out = append(out, ch)
	}
	if from := s.wt.From; from != nil && from.Number > 0 && from.Head != "" {
		headRepo := from.HeadRepo
		if headRepo == "" {
			headRepo = from.Repo
		}
		for _, rf := range a.remotesOf(s.dir) {
			if !strings.EqualFold(rf.Repo, headRepo) {
				continue
			}
			ch := core.PushChoice{Remote: rf.Name, Branch: from.Head, Tag: "changes " + w.Ref(from.Number), Warn: true,
				Words: upperFirst(w.PR) + " " + w.Ref(from.Number) + "'s own branch: your commits land on it."}
			if f, ok := factsOf(rf.repo); ok && !f.CanPush {
				ch.Off = "you can't push to " + f.Name + " unless its author lets maintainers edit the " + w.PR
			}
			if i := slices.IndexFunc(out, func(x core.PushChoice) bool { return x.Target() == ch.Target() }); i >= 0 {
				out[i] = ch
			} else {
				out = append(out, ch)
			}
			break
		}
	}
	cur := core.PushTarget{Remote: r.target.Remote, Branch: r.target.Branch}
	slices.SortStableFunc(out, func(x, y core.PushChoice) int {
		return boolRank(x.Target() != cur) - boolRank(y.Target() != cur)
	})
	return out
}

func (a *App) remoteRepo(dir, remote string) (forge.Repo, error) {
	if a.GitHub.RemoteRepo != nil {
		return a.GitHub.RemoteRepo(dir, remote)
	}
	if remote == "origin" {
		return a.repoOf(dir)
	}
	u, err := gitdiff.RemoteURL(context.Background(), a.gitAt(dir), remote)
	if err != nil {
		return forge.Repo{}, err
	}
	return a.parseRemoteIn(dir, u)
}

func (a *App) stageShip(now time.Time, caller concierge.Caller, s shipSeen, args shipArgs, r shipRead) (any, error) {
	sp, wt, ok := a.worktreeOf(s.wt.ID)
	if !ok {
		return nil, errors.New("the worktree is gone")
	}
	if core.IsShipCaller(s.caller) && r.exists {
		args.OpenPR = nil
	}
	var rows []core.ApprovalItem
	if r.newBranch != nil {
		rows = append(rows, newBranchRow(wt, r))
	}
	hasCommit := args.Commit != nil
	unpushed := 0
	commits := shipCommitsOf(r)
	for _, c := range r.commits {
		if !c.Pushed {
			unpushed++
		}
	}
	hasCommit = hasCommit && len(r.draft) > 0
	if hasCommit {
		n := len(r.draft)
		seen := make([]string, 0, len(r.files))
		for _, f := range r.files {
			seen = append(seen, f.Path)
		}
		row := core.ApprovalItem{Ref: core.RefCommit, Kind: core.KindCommit, Facts: r.commitFacts,
			Title:    "Commit " + plural(n, "file", "files"),
			Detail:   firstLine(args.Commit.Message),
			Verb:     "Commit " + plural(n, "File", "Files"),
			Params:   map[string]string{core.ParamMessage: strings.TrimSpace(args.Commit.Message)},
			Editable: []string{core.ParamMessage},
			Step: &core.ShipStep{Worktree: wt.ID, Head: r.head, Seen: seen, Files: r.draft, Pins: r.pins, Message: strings.TrimSpace(args.Commit.Message),
				Identity: r.identity, Hooks: r.hooks, Signs: r.signs, Generated: r.generated, MergeHead: r.mergeHead,
				Important: importantFiles(args.Commit.Important)}}
		if r.mergeHead != "" {
			row.Title, row.Verb = "Conclude the merge of "+short7(r.mergeHead), "Commit"
			row.Detail = "the index as resolved · " + firstLine(args.Commit.Message)
		}
		if args.Push == nil || r.cannotPush != "" {
			row.Step.Commits, row.Step.CommitsBase, row.Step.CommitsOn = commits, r.baseRef, r.target.Remote
		}
		rows = append(rows, row)
	}
	target := r.target
	tgt := core.PushTarget{Remote: target.Remote, Branch: target.Branch}
	if r.cannotPush != "" {
		row := cannotRow(wt, core.RefPush, core.KindPush, "Push", r.cannotPush)
		row.CannotNow, row.CannotShort, row.Way, row.Step.BaseRepo = r.cannotNow, r.cannotShort, r.stopWay, r.baseRepo.Name
		rows = append(rows, row)
	} else if args.Push != nil {
		row := a.pushRow(wt, r, args, hasCommit, unpushed)
		if r.newBranch != nil && r.newBranch.from == core.DetachedHead {
			row.Needs = append(row.Needs, core.NeedOfNewBranch(core.DetachedHead, ""))
		}
		if row.Step.Moved == core.MovedRemote && r.pull != nil {
			rows = append(rows, pullRow(wt, r, !args.pullFirst, true, s.by))
		}
		rows = append(rows, row)
	}
	var prDraft *core.PRDraft
	if r.cannotPR != "" {
		w := a.spaceWords(s.sp.ID)
		row := cannotRow(wt, core.RefOpenPR, core.KindOpenPR, "Open "+w.Short, r.cannotPR)
		putWords(row.Params, w)
		row.CannotNow, row.CannotShort, row.Way, row.Step.BaseRepo = r.cannotNow, r.cannotShort, r.stopWay, r.baseRepo.Name
		if r.cannotPush != "" && r.cannotPR != r.cannotPush {
			row.CannotShort = ""
		}
		rows = append(rows, row)
	} else if args.OpenPR != nil {
		base := cmp.Or(strings.TrimSpace(args.OpenPR.Base), r.base)
		w := a.spaceWords(s.sp.ID)
		if r.newBranch != nil && core.IsShipCaller(s.caller) && args.OpenPR.Title == wt.Branch {
			args.OpenPR.Title = cmp.Or(firstLine(s.work), r.newBranch.name)
		}
		row := core.ApprovalItem{Ref: core.RefOpenPR, Kind: core.KindOpenPR, Verb: "Open " + w.Short,
			Title:  "Open " + w.Short + " into " + base + ": " + strings.TrimSpace(args.OpenPR.Title),
			Detail: r.headRepo.Name + " · " + target.Branch,
			Params: map[string]string{"title": strings.TrimSpace(args.OpenPR.Title), "body": args.OpenPR.Body, "base": base, "draft": strconv.FormatBool(args.OpenPR.Draft),
				"reviewers": strings.Join(core.Logins(strings.Join(args.OpenPR.Reviewers, ",")), ", ")},
			Editable: []string{"title", "body", "base", "draft", "reviewers", "stack", core.ParamAttachments},
			Needs:    []core.RowNeed{{Ref: core.RefPush, Met: r.remoteHead != "", Why: core.NotOnRemoteWhy(target.Branch, target.Remote)}},
			Step:     &core.ShipStep{Worktree: wt.ID, Target: tgt, Base: base, Sha: r.head, BaseRepo: r.baseRepo.Name, BaseRef: core.CanonRepo(cmp.Or(r.baseHost, core.DefaultCodeHost), r.baseRepo.Name)}}
		putWords(row.Params, w)
		if r.newBranch != nil {
			row.Needs = append(row.Needs, core.NeedOfNewBranch(r.newBranch.from, base))
		}
		if r.headRepo.ID != "" && r.headRepo.ID != r.baseRepo.ID {
			row.Step.HeadRepo, row.Step.HeadRepoID = r.headRepo.Name, r.headRepo.ID
		}
		if s.parent != nil && base == s.parent.Branch {
			row.Params["stack"] = "true"
		}
		if args.OpenPR.Draft {
			row.Facts = append(row.Facts, core.RowFact{Kind: core.FactDraftPR, Text: "Opens as a draft: it does not auto-merge"})
		}
		if len(r.attachments) > 0 {
			row.Params[core.ParamAttachments] = core.JoinAttachments(r.attachments)
		}
		rows = append(rows, row)
		prDraft = &core.PRDraft{Title: row.Params["title"], Body: row.Params["body"], Base: base, Draft: args.OpenPR.Draft, Reviewers: core.Logins(row.Params["reviewers"]), Attachments: r.attachments, By: s.by, At: now, Commits: len(r.commits)}
	}
	if len(r.replies) > 0 {
		rows = append(rows, replyRow(wt, r.replies))
	}
	if args.Merge != nil && r.cannotPR == "" && r.cannotPush == "" && !r.cannotMerge {
		rows = append(rows, a.mergeRow(wt, r, args))
	}
	if left := shipLeftOut(s, r, args, a.stagedCommitFiles(caller.ID, wt.ID, args.step.Ref)); len(left) > 0 && len(rows) > 0 && rows[0].Step != nil {
		rows[0].Step.LeftOut = left
	}
	if len(rows) > 0 {
		s.place.pin(rows, stepNoun(rows[0]))
	}
	a.stepRowsOf(caller.ID, args, rows)
	if caller.Agent() && len(rows) > 0 {
		switch ans := a.stepAnswerOf(caller.ID, "", rows, r.baseRepo.Name); {
		case ans.Verdict == core.StepRefused:
			return nil, refusedErr(ans)
		case ans.RunsAtOnce() && r.newBranch == nil && !a.pendingOnCard(caller.ID, rows):
			return a.runAgentAtOnce(a.scopeOf(caller.ID), now, caller, rows, ans), nil
		}
	}
	if s.replaces != "" {
		if other, ok := a.State.ShipCardOf(wt.ID); ok && other.Caller == s.replaces && userDraftLeft(wt, other) {
			a.apply(now, core.WithdrawCard{Caller: s.replaces, Why: s.by + " proposed its own: " + cmp.Or(other.Stale, "your draft's Ship tab was closed"), At: now})
		}
	}
	if err := a.Dispatch(now, core.StageApproval{Caller: caller.ID, CallerName: s.by, WorktreeID: wt.ID, Items: rows, At: now}); err != nil {
		return nil, err
	}
	card, ok := a.State.ProposalOf(caller.ID)
	if !ok {
		return nil, errors.New("the proposal was refused")
	}
	if card.ShipFor() != wt.ID {
		return nil, errors.New("another agent has a proposal open here")
	}
	if args.Push == nil && (args.OpenPR != nil || args.Merge != nil) && r.baseRef != "" {
		for _, it := range slices.Concat(card.Items, card.Next) {
			if it.Kind == core.KindPush && it.Step != nil && it.Step.CommitsBase != r.baseRef {
				a.apply(now, core.ShipCommitsListed{CardID: card.ID, Commits: shipCommitsOf(r), Base: r.baseRef, On: r.target.Remote})
				break
			}
		}
	}
	if prDraft != nil {
		if it, ok := card.ItemByRef(core.RefOpenPR); ok {
			d := core.PRDraftOf(it)
			d.By, d.At, d.Commits = prDraft.By, prDraft.At, prDraft.Commits
			prDraft = &d
		}
		a.apply(now, core.PRWritten{WorktreeID: wt.ID, Draft: *prDraft})
	}
	for _, rep := range args.Replies {
		if strings.TrimSpace(rep.Text) == "" {
			continue
		}
		if err := a.Dispatch(now, core.ReplyThread{WorktreeID: wt.ID, ThreadID: core.ID(rep.Note), Body: rep.Text, Author: s.by}); err != nil {
			return nil, fmt.Errorf("replies: note %s: %w", rep.Note, err)
		}
	}
	a.shipSeenFor(card.ID, args)
	return a.shipStaged(sp, wt, card, r), nil
}

func shipCommitsOf(r shipRead) []core.ShipCommit {
	var commits []core.ShipCommit
	for _, c := range r.commits {
		sc := core.ShipCommit{OID: c.OID, Short: c.Short, Subject: c.Subject, Message: c.Message, Author: c.Author, Pushed: c.Pushed,
			By: r.made[c.OID], Caller: r.mine[c.OID], Approved: r.approved[c.OID]}
		if m, ok := r.merges[c.OID]; ok {
			sc.Merge = &core.ShipMerge{Read: m.Read, Resolved: m.Resolved, Conflicts: m.Conflicts, From: m.From, Brings: m.Brings}
		} else if c.Merge() {
			sc.Merge = &core.ShipMerge{}
		}
		commits = append(commits, sc)
	}
	return commits
}

func shipLeftOut(s shipSeen, r shipRead, args shipArgs, staged []string) []core.LeftOutFile {
	if core.IsShipCaller(s.caller) {
		return nil
	}
	leave := args.leaveOut()
	inDraft := make(map[string]bool, len(r.draft)+len(staged))
	for _, p := range slices.Concat(r.draft, staged) {
		inDraft[p] = true
	}
	wt := s.wt
	wt.UserEdited = s.userEdited
	agentEdited := func(p string) bool { return wroteIt(s.edited, s.dir, p) }
	var out []core.LeftOutFile
	for _, f := range r.files {
		if inDraft[f.Path] {
			continue
		}
		l := core.LeftOutFile{Path: f.Path, By: core.ChangedByOf(wt, agentEdited, f.Path)}
		switch why, said := leave[f.Path]; {
		case said:
			l.Why = why
		case slices.Contains(s.userEdited, f.Path):
			l.Why, l.Bento = core.LeftOutYours, true
		case f.Kind == gitdiff.Untracked && review.HoldBack(f.Path, f.Size, f.Binary, f.NewMode) != "":
			l.Why, l.Bento = string(review.HoldBack(f.Path, f.Size, f.Binary, f.NewMode)), true
		}
		out = append(out, l)
	}
	return out
}

func (a *App) stagedCommitFiles(caller, wt core.ID, ref string) []string {
	card, ok := a.State.ProposalOf(caller)
	if !ok {
		return nil
	}
	held := card.Items
	if card.Waiting || card.State == core.CardRevising || card.Revising() {
		held = card.Next
	}
	var out []string
	for _, it := range held {
		if it.Kind != core.KindCommit || it.Step == nil || it.Step.Worktree != wt || ref != "" && it.CallerRef() == ref {
			continue
		}
		d := it.CommitDraft()
		for _, p := range it.Step.Files {
			if d.Ticked(p, false) {
				out = append(out, p)
			}
		}
	}
	return out
}

func replyRow(wt core.Worktree, lines []core.ApprovalItem) core.ApprovalItem {
	p, editable := core.ShipReplyParams(lines)
	row := core.ApprovalItem{Ref: core.RefReply, Kind: core.KindShipReply, Verb: "Reply", Params: p, Editable: editable,
		Needs: []core.RowNeed{{Ref: core.RefPush, Why: "they answer what the push sends"}},
		Step:  &core.ShipStep{Worktree: wt.ID}}
	w := lines[0].PRWords()
	w.Put(p)
	row.Title = plural(len(lines), "reply", "replies")
	if n := row.ShipReplyNumber(); n > 0 {
		row.Title += " on " + w.Ref(n)
	}
	row.Detail = "posted as you after the push"
	return row
}

func prSourceFact(w forge.Words, from core.PRSource, t core.PushTarget, to string) core.RowFact {
	of := ""
	if from.Repo != "" {
		of = " of " + from.Repo
	}
	pr := w.Ref(from.Number)
	if from.Head == "" {
		return core.RowFact{Kind: core.FactOthersPR, Text: fmt.Sprintf("This worktree came from %s%s: pushing to %s updates %s only if that is its branch", pr, of, t, pr)}
	}
	head := from.Head
	if !from.SameRepo() {
		head = from.HeadRepo + ":" + from.Head
	}
	onRepo := from.HeadRepo == "" || to == "" || strings.EqualFold(to, from.HeadRepo)
	if t.Branch == from.Head && onRepo {
		return core.RowFact{Kind: core.FactOthersPR, Text: fmt.Sprintf("Pushing to %s updates %s%s, whose branch it is", t, pr, of)}
	}
	return core.RowFact{Kind: core.FactOthersPR, Text: fmt.Sprintf("Pushing to %s doesn't update %s%s: its branch is %s", t, pr, of, head), Warn: true}
}

func (a *App) pushRow(wt core.Worktree, r shipRead, args shipArgs, hasCommit bool, unpushed int) core.ApprovalItem {
	t := r.target
	row := core.ApprovalItem{Ref: core.RefPush, Kind: core.KindPush, Verb: "Push",
		Title:    "Push to " + t.String(),
		Params:   map[string]string{"remote": t.Remote, "branch": t.Branch},
		Editable: []string{"remote", "branch", "pull_first"},
		Facts:    slices.Clone(r.pushFacts),
		Step: &core.ShipStep{Worktree: wt.ID, Target: core.PushTarget{Remote: t.Remote, Branch: t.Branch}, Targets: r.targets, Sha: r.head, RemoteHead: r.remoteHead,
			HeadRepo: r.headRepo.Name, Important: importantFiles(args.pushImportant), RemoteTip: r.remoteTip, RemoteAsked: r.remoteAsked,
			PushURL: r.pushURL, FetchURL: r.fetchURL, ResolvedRepo: r.resolvedRepo, HeadRef: core.CanonRepo(cmp.Or(r.host, core.DefaultCodeHost), r.headRepo.Name)}}
	if r.pushURL != "" && r.plainURL != "" && r.pushURL != r.plainURL {
		row.Facts = append(row.Facts, core.RowFact{Kind: core.FactPush, Text: "Pushes to " + r.pushURL + " (the remote's push URL)", Warn: true})
	}
	if hasCommit {
		row.Needs = []core.RowNeed{{Ref: core.RefCommit, Met: unpushed > 0, Why: "nothing else to push"}}
	}
	row.Step.Commits = shipCommitsOf(r)
	row.Step.CommitsBase, row.Step.CommitsOn = r.baseRef, r.target.Remote
	if r.remoteHead == "" {
		row.Detail = "new branch on " + t.Remote
	}
	if from := wt.From; from != nil && from.Number > 0 {
		row.Facts = append(row.Facts, prSourceFact(a.Host(wt.ID).Words, *from, core.PushTarget{Remote: t.Remote, Branch: t.Branch}, r.headRepo.Name))
	}
	if len(r.incoming) == 0 {
		if args.Push.ForceWithLease != "" {
			row.Params["force_with_lease"] = args.Push.ForceWithLease
			row.Facts = append(row.Facts, core.RowFact{Kind: core.FactAsked, Text: "The agent asked for a forced push; nothing on " + t.String() + " needs it, so it pushes plainly"})
		}
		return row
	}
	n := len(r.incoming)
	for _, c := range r.incoming {
		row.Step.Overwrites = append(row.Step.Overwrites, core.OriginCommit{Short: c.Short, Subject: c.Subject, Author: c.Author, When: c.When})
	}
	lease := args.Push.ForceWithLease
	if lease != "" {
		row.Params["force_with_lease"] = lease
	}
	switch {
	case lease != "" && (lease == r.remoteHead || strings.HasPrefix(r.remoteHead, lease)):
		row.Step.Force, row.Danger = true, true
		row.Verb = forcePushVerb
		row.TickWhy = fmt.Sprintf("overwrites %s on %s", plural(n, "commit", "commits"), t)
		row.Title = "Force push to " + t.String()
		row.Facts = append(row.Facts, core.RowFact{Kind: core.FactOverwrite, Text: fmt.Sprintf("Overwrites %s on %s", plural(n, "commit", "commits"), t), Warn: true})
		if r.rewritten {
			row.Step.Moved = core.MovedRewritten
		} else {
			row.Step.Moved = core.MovedRemote
			row.Facts = append(row.Facts, core.RowFact{Kind: core.FactMoved, Text: "Someone else pushed them: a forced push loses their work", Warn: true})
		}
	case lease != "":
		row.Problem = fmt.Sprintf("%s is at %s, not at %s the force_with_lease names: read it again", t, short7(r.remoteHead), lease)
	case r.rewritten:
		row.Step.Moved = core.MovedRewritten
		row.Problem = fmt.Sprintf("history was rewritten here: %s on %s are no longer on the branch, and only a forced push (force_with_lease) sends it", plural(n, "commit", "commits"), t)
		row.Facts = append(row.Facts, core.RowFact{Kind: core.FactMoved, Text: "History rewritten here: " + plural(n, "commit", "commits") + " on " + t.String() + " are no longer on the branch", Warn: true})
	default:
		row.Step.Moved = core.MovedRemote
		row.Facts = append(row.Facts, core.RowFact{Kind: core.FactMoved, Text: "Someone else pushed " + plural(n, "commit", "commits") + " to " + t.String() + ": the Pull step before this one takes them first"})
		row.Needs = append(row.Needs, core.RowNeed{Ref: core.RefPull, Why: t.String() + " has " + plural(n, "commit", "commits") + " not on this branch"})
	}
	return row
}

func movedRemoteProblem(n int, target string) string {
	return fmt.Sprintf("%s has %s not on this branch: press Pull, Then Push on the Push step (a plain push would be refused)", target, plural(n, "commit", "commits"))
}

func movedRemoteForAgent(it core.ApprovalItem) (string, bool) {
	if it.Kind != core.KindPull || it.Step == nil || it.Step.Pull == nil {
		return "", false
	}
	t := it.Step.Target.Remote + "/" + it.Step.Target.Branch
	flat := flatIncoming(it.Step.Overwrites)
	var each []string
	for i, c := range flat {
		if i == 10 {
			each = append(each, fmt.Sprintf("and %d more", len(flat)-i))
			break
		}
		each = append(each, fmt.Sprintf("%s %s (%s)", c.Short, c.Subject, c.Author))
	}
	head := fmt.Sprintf("%s has %s not on this branch (newest first: %s), so a plain push would be refused. ", t, plural(len(flat), "commit", "commits"), strings.Join(each, "; "))
	own := "rebase or merge onto " + t + " in your worktree (bento fetched it), check what they change for your work, and stage your steps again"
	c := it.Step.Pull
	switch c.Verdict {
	case core.PullClean:
		return head + "A Pull step before the push rebases onto them when the user approves: git expects no conflicts with your work. Nothing to do, or " + own + ".", true
	case core.PullConflicts:
		return head + "git expects conflicts with your work in " + strings.Join(c.Files, ", ") + ": " + own + " before request_approval. Asked as it is, the user sees the conflicts on the Pull step, with Ask claude to Resolve… and Pull Myself.", true
	}
	return head + "bento couldn't check the pull before Approve (" + c.Why + "): a Pull step rebases onto them when the user approves, and if it stops on conflicts the list stops there and you hear the files. Or " + own + ".", true
}

const forcePushVerb = "Force Push"

func short7(oid string) string {
	if len(oid) > 7 {
		return oid[:7]
	}
	return oid
}

func (a *App) mergeRow(wt core.Worktree, r shipRead, args shipArgs) core.ApprovalItem {
	w := a.Host(wt.ID).Words
	facts := core.MergeFacts{Base: r.base, Methods: r.baseRepo.Methods, AutoMerge: r.baseRepo.AutoMerge, Required: r.rules.Required,
		YouCanBypass: r.rules.Bypass, Queue: r.rules.Queue, Asked: core.MergeWhen(args.Merge.When), PRWords: coreWords(w), Unread: r.mergeUnread}
	if args.OpenPR != nil {
		facts.Draft = args.OpenPR.Draft
	} else if r.exists {
		facts.Draft = r.existing.Draft
	}
	method := strings.ToUpper(strings.TrimSpace(args.Merge.Method))
	open := core.MergeWhen(args.Merge.When) == core.MergeLeave
	if method == "" || !slices.Contains(facts.Methods, method) {
		method = "SQUASH"
		if len(facts.Methods) > 0 && !slices.Contains(facts.Methods, method) {
			method = facts.Methods[0]
		}
	}
	when := core.MergeReady
	if _, ok := facts.Option(core.MergeReady); !ok {
		when = core.MergeLeave
	}
	if facts.Asked == core.MergeNow && len(facts.Required) == 0 {
		when = core.MergeNow
	}
	if open {
		when = core.MergeLeave
	}
	row := core.ApprovalItem{Ref: core.RefMerge, Kind: core.KindMergeOn,
		Params:   map[string]string{"when": string(when), "method": method},
		Editable: []string{"when", "method", "title", "body"},
		Step:     &core.ShipStep{Worktree: wt.ID, Merge: &facts, Existing: r.existing.Number, PRHead: cmp.Or(r.detail.PR.HeadOID, r.existing.HeadOID), Base: r.base, BaseRepo: r.baseRepo.Name, BaseRef: core.CanonRepo(cmp.Or(r.baseHost, core.DefaultCodeHost), r.baseRepo.Name)}}
	putWords(row.Params, w)
	if r.exists {
		if text, ok := r.detail.CommitTextFor(method); ok {
			row.Params["title"], row.Params["body"] = text.Headline, text.Body
		}
		row.Needs = []core.RowNeed{{Ref: core.RefOpenPR, Met: true}, {Ref: core.RefPush, Met: true}}
	} else {
		row.Needs = []core.RowNeed{{Ref: core.RefOpenPR, Why: "no " + w.PR + " is open for the branch"}}
	}
	if facts.Asked == core.MergeNow && when != core.MergeNow {
		text := "The agent asked to merge now, bypassing " + r.base + "'s rules: pick it below if you mean to"
		if !facts.YouCanBypass {
			text = "The agent asked to merge now, bypassing " + r.base + "'s rules, which you cannot bypass"
		}
		row.Facts = append(row.Facts, core.RowFact{Kind: core.FactAsked, Text: text, Warn: true})
	}
	if facts.Queue {
		row.Facts = append(row.Facts, core.RowFact{Kind: core.FactQueue, Text: r.base + " merges through a merge queue"})
	}
	if len(facts.Required) > 0 {
		row.Facts = append(row.Facts, core.RowFact{Kind: core.FactBypass, Text: r.base + " wants " + strings.Join(facts.Required, " and ")})
	}
	describeMerge(&row)
	return row
}

func describeMerge(it *core.ApprovalItem) {
	facts := core.MergeFacts{}
	if it.Step != nil && it.Step.Merge != nil {
		facts = *it.Step.Merge
	}
	when := core.MergeWhen(it.Param("when"))
	opt, ok := facts.Option(when)
	it.Problem = ""
	switch {
	case opt.When == "":
		it.Problem = "pick when to merge: open, ready or now"
	case !ok:
		it.Problem = opt.Off
	}
	it.Title, it.Detail = opt.Label, strings.ToLower(it.Param("method"))
	switch when {
	case core.MergeReady:
		it.Verb = "Enable Auto-Merge"
	case core.MergeNow:
		it.Verb = "Merge"
		if opt.Warn {
			it.Verb = "Merge Now, Bypassing Rules"
		}
	default:
		it.Verb = ""
	}
}

func (a *App) shipStaged(sp core.Space, wt core.Worktree, card core.ApprovalCard, r shipRead) any {
	type stepOut struct {
		Step    string   `json:"step"`
		Title   string   `json:"title"`
		Ticked  bool     `json:"ticked"`
		Facts   []string `json:"facts,omitempty"`
		Problem string   `json:"waits_for,omitempty"`
	}
	type leftOut struct {
		Path      string `json:"path"`
		ChangedBy string `json:"changed_by"`
		Why       string `json:"why,omitempty"`
	}
	type generatedOut struct {
		Confirmed   int      `json:"confirmed"`
		Unconfirmed []string `json:"no_header,omitempty"`
		Why         string   `json:"why,omitempty"`
	}
	out := struct {
		Proposal    int           `json:"proposal"`
		Steps       []stepOut     `json:"steps"`
		LeftOut     []leftOut     `json:"left_out,omitempty"`
		LeftOutMore int           `json:"left_out_more,omitempty"`
		Generated   *generatedOut `json:"generated,omitempty"`
		Size        *shipSizeOut  `json:"size,omitempty"`
		Merges      []string      `json:"merges,omitempty"`
		PR          int           `json:"pr_for_head,omitempty"`
		NotFinished string        `json:"agents_not_finished,omitempty"`
		Unmarked    string        `json:"not_marked,omitempty"`
		Marked      string        `json:"marked,omitempty"`
		Next        string        `json:"next"`
	}{Proposal: card.Proposal, Next: "Call request_approval: the user reviews the proposal in bento, may edit it, and approves it or sends notes back."}
	var asking core.ID
	if ag, ok := a.State.AgentForPane(card.Caller); ok {
		asking = ag.ID
	}
	out.NotFinished = a.State.NotFinished(wt, a.now(), asking)
	if r.size.Files > 0 {
		rf := a.forgeForHost(r.host)
		if !rf.Kind.Known() {
			rf = a.forgeForSpace(sp.ID)
		}
		out.Size = sizeOut(r.size, rf)
	}
	if len(r.generated) > 0 {
		g := &generatedOut{Unconfirmed: unconfirmedGenerated(r.generated)}
		for _, l := range r.generated {
			for _, f := range l.Files {
				if f.Confirmed() {
					g.Confirmed++
				}
			}
		}
		if len(g.Unconfirmed) > 0 {
			g.Why = "bento found no generated header (\"Code generated … DO NOT EDIT\") nor a .gitattributes linguist-generated line in these: the user reviews them as written by hand, first. Add the header or the mark, or take them out of commit.generated."
		}
		out.Generated = g
	}
	for _, c := range card.ShipCommits() {
		if c.Merge != nil && !c.Pushed {
			out.Merges = append(out.Merges, shipMergeWords(c))
		}
	}
	out.Unmarked = unmarkedPushWords(card)
	if out.Unmarked == "" {
		out.Marked = markedShareWords(len(card.ShipImportant()), r.size.readFiles())
	}
	named, rest := cutLeftOut(card.ShipLeftOut())
	var unsaid []string
	for _, l := range named {
		out.LeftOut = append(out.LeftOut, leftOut{Path: l.Path, ChangedBy: changedByWords(l.By, card.CallerName), Why: l.Why})
		if l.Why == "" {
			unsaid = append(unsaid, l.Path)
		}
	}
	out.LeftOutMore = len(rest)
	if more := unexplained(rest); len(unsaid) > 0 || more > 0 {
		if more > 0 {
			unsaid = append(unsaid, "and "+strconv.Itoa(more)+" more you didn't change")
		}
		out.Next = "Left out, not explained: " + strings.Join(unsaid, ", ") + ". Take each in a commit's files, or say why it stays out with leave_out [{path, why}] on commit or request_approval. " + out.Next
	}
	for _, it := range card.Items {
		if !it.Kind.Ships() {
			continue
		}
		s := stepOut{Step: string(it.Kind), Title: it.Title, Ticked: !it.Off, Problem: it.Problem}
		for _, f := range it.Facts {
			s.Facts = append(s.Facts, f.Text)
		}
		if words, ok := movedRemoteForAgent(it); ok {
			s.Problem = words
			out.Next = words + " " + out.Next
		}
		if it.Kind == core.KindMergeOn && it.Step != nil && it.Step.Existing > 0 {
			out.PR = it.Step.Existing
		}
		out.Steps = append(out.Steps, s)
	}
	if out.PR == 0 {
		list, _ := a.KnownPullRequests(wt.ID)
		pr, _ := list.OfWork(wt.Branch, wt.PushTo().Here())
		out.PR = pr.Number
	}
	_ = sp
	return out
}

func shipMergeWords(c core.ShipCommit) string {
	m := c.Merge
	name := c.Short + " (" + c.Subject + ")"
	brings := ""
	if m.Brings > 0 {
		brings = fmt.Sprintf(" It brings %s from %s, which the user sees folded, not as yours.", plural(m.Brings, "file", "files"), cmp.Or(m.From, "its other parent"))
	}
	if !m.Read {
		return name + " is a merge git here cannot read by what it adds (git 2.36 or newer can): the user reads its whole change against its first parent." + brings
	}
	if len(m.Resolved) == 0 {
		return name + " is clean: it adds nothing of its own over git's merge of its parents." + brings
	}
	var words []string
	if n := len(m.Conflicts); n > 0 {
		what := "a conflict in 1 file"
		if n > 1 {
			what = fmt.Sprintf("conflicts in %d files", n)
		}
		words = append(words, "resolves "+what+": "+strings.Join(m.Conflicts, ", "))
	}
	var edited []string
	for _, p := range m.Resolved {
		if !slices.Contains(m.Conflicts, p) {
			edited = append(edited, p)
		}
	}
	if len(edited) > 0 {
		words = append(words, "changes "+plural(len(edited), "file", "files")+" git merged cleanly: "+strings.Join(edited, ", "))
	}
	return name + " " + strings.Join(words, ", and ") + ". The user reviews these in the merge." + brings
}

const leftOutNamed = 5

func cutLeftOut(files []core.LeftOutFile) (named, rest []core.LeftOutFile) {
	others := 0
	for _, l := range files {
		switch {
		case l.By == core.ChangedByAgent || l.By == core.ChangedByBoth:
			named = append(named, l)
		case others < leftOutNamed:
			named = append(named, l)
			others++
		default:
			rest = append(rest, l)
		}
	}
	return named, rest
}

func unexplained(files []core.LeftOutFile) int {
	n := 0
	for _, l := range files {
		if l.Why == "" {
			n++
		}
	}
	return n
}

func changedByWords(by core.ChangedBy, agent string) string {
	switch by {
	case core.ChangedByAgent:
		return "you (" + cmp.Or(agent, "the agent") + ")"
	case core.ChangedByYou:
		return "the user, by hand in bento: it stays out unless they tick it"
	case core.ChangedByBoth:
		return "you and the user, by hand in bento: it stays out unless they tick it"
	}
	return "unknown: not you in this session, nor the user in bento"
}

func (a *App) shipSeenFor(cardID core.ID, args shipArgs) {
	if a.conc.shipArgs == nil {
		a.conc.shipArgs = map[core.ID]shipArgs{}
	}
	a.conc.shipArgs[cardID] = args
}

func (a *App) draftShip(wtID core.ID) {
	sp, wt, ok := a.worktreeOf(wtID)
	if !ok {
		return
	}
	caller := core.ShipCaller(wt.ID)
	seen := shipSeen{sp: sp, wt: wt, dir: expandHome(a.Files, wt.Path), root: expandHome(a.Files, sp.Path), caller: caller, by: "you",
		notSecrets: wt.Changes.NotSecrets, target: pushTarget(wt, wt.Branch), token: a.currentToken(), review: a.reviewRules(),
		work: a.workOf(wt, wt.Changes.Message), branches: branchesOf(sp)}
	if len(sp.Worktrees) > 0 {
		seen.list, seen.listed = a.PullRequests(sp.Worktrees[0].ID)
	}
	known, _ := a.KnownPullRequests(wt.ID)
	_, hasPR := known.OfWork(wt.Branch, wt.PushTo().Here())
	draft := wt.Changes
	if card, open := a.State.ShipCardOf(wt.ID); open && card.CannotNow() {
		if it, ok := card.ItemByRef(core.RefCommit); ok {
			draft = it.CommitDraft()
			seen.work = a.workOf(wt, draft.Message)
		}
		seen.branchRow = branchRowOf(card)
	}
	a.background(func() {
		args, err := a.userShipArgs(seen, draft, hasPR)
		var r shipRead
		if err == nil {
			r, err = a.shipReads(context.Background(), seen, args)
		}
		if err == nil && len(r.draft) == 0 && r.remoteHead != "" && !slices.ContainsFunc(r.commits, func(c gitdiff.AgentCommit) bool { return !c.Pushed }) {
			err = fmt.Errorf("nothing to ship in %s: no uncommitted changes, and no commits ahead of %s", wt.Branch, seen.target)
			if _, out := toCommit(draft, r.files); len(out) > 0 {
				err = errors.New(review.OnlyLeftOut(out, wt.WorkPlace()))
			}
		}
		if err == nil && r.cannotPush != "" && len(r.draft) == 0 {
			err = errors.New(r.cannotPush)
		}
		a.post(func() {
			now := a.now()
			if err == nil {
				_, err = a.stageShip(now, concierge.Caller{ID: caller}, seen, args, r)
			}
			if err != nil {
				a.apply(now, core.ShipDraftFailed{WorktreeID: wtID, Err: err.Error()})
				return
			}
			a.readMergesUnread(now, sp.ID)
		})
	})
}

func toCommit(draft core.Changes, changed []gitdiff.File) (files []string, out []review.Out) {
	list, held := review.Counted(changed)
	out = review.NotTaken(draft, core.Dirty{List: list, Held: held})
	for _, f := range changed {
		if review.Ticked(draft, f) {
			files = append(files, f.Path)
		}
	}
	return files, out
}

func (a *App) userShipArgs(s shipSeen, draft core.Changes, prOpen bool) (shipArgs, error) {
	var args shipArgs
	ctx, g := context.Background(), a.gitAt(s.dir)
	ch, err := gitdiff.Status(ctx, g)
	if err != nil {
		return args, gitReadFailed("Could not read the worktree's changes", err)
	}
	files, out := toCommit(draft, ch.Files)
	if len(files) > 0 {
		args.Commit = &shipCommitArg{Message: strings.TrimSpace(draft.Message), Files: files}
	}
	if ch.Head == "" && args.Commit == nil {
		return args, fmt.Errorf("nothing to ship in %s: %s has no commits yet, and no file is ticked for its first one", s.wt.Branch, s.sp.Name)
	}
	if checkHasRemote(ctx, g) != nil {
		args.noPush = s.sp.Name + " has no remote to push to."
		args.noPR, args.noShort = args.noPush, core.NeedsRemote
		if args.Commit == nil && len(out) > 0 {
			return args, errors.New(review.OnlyLeftOut(out, s.wt.WorkPlace()))
		}
		if args.Commit == nil {
			return args, fmt.Errorf("nothing to ship in %s: no change to commit, and the repository has no remote to push to", s.wt.Branch)
		}
		return args, nil
	}
	args.Push = &struct {
		Remote         string `json:"remote"`
		Branch         string `json:"branch"`
		ForceWithLease string `json:"force_with_lease"`
	}{}
	repo, err := a.remoteRepo(s.dir, s.target.Remote)
	rf := a.forgeFor(repo)
	if err != nil || !rf.Supported() {
		args.noPR = noPRsThere(s.sp.Name, cmp.Or(repo.Host, a.pushesTo(ctx, g, s.dir, s.target.Remote)))
		return args, nil
	}
	signedIn := rf.TokenOr(s.token) != ""
	if !signedIn && !a.pushesToOrigin(s, repo) {
		return args, nil
	}
	if !prOpen {
		title := firstLine(draft.Message)
		var subjects []string
		if head := ch.Head; head != "" {
			if commits, err := gitdiff.BranchCommits(ctx, g, head, "refs/remotes/origin/"+cmp.Or(s.list.Info.DefaultBranch, a.defaultBranchOf(s.dir), "main"), s.target); err == nil {
				for _, c := range commits[:min(len(commits), 20)] {
					subjects = append(subjects, c.Subject)
				}
			}
		}
		if title == "" && len(subjects) > 0 {
			title = subjects[0]
		}
		body := ""
		if len(subjects) > 1 {
			body = "- " + strings.Join(subjects, "\n- ")
		}
		args.OpenPR = &openPRArg{Title: cmp.Or(title, s.wt.Branch), Body: body}
	}
	if !signedIn && args.OpenPR == nil {
		return args, nil
	}
	args.Merge = &struct {
		When   string `json:"when"`
		Bypass bool   `json:"bypass"`
		Method string `json:"method"`
	}{When: string(core.MergeLeave)}
	return args, nil
}

func (a *App) readMergesUnread(now time.Time, spaceID core.ID) {
	if in, _ := a.spaceSignedIn(spaceID); !in {
		return
	}
	for _, card := range slices.Clone(a.State.Approvals) {
		if sp, _, ok := a.worktreeOf(card.ShipFor()); ok && sp.ID == spaceID && card.MergeUnread() {
			a.readShipAgain(now, card.ID)
		}
	}
}

func noWriteAccess(site, repo string) string {
	return site + " gives you no write access to " + repo + "."
}

func noPRsThere(space, where string) string {
	return "bento opens pull requests on GitHub and GitLab. " + space + " pushes to " + where + "."
}

func (a *App) pushesTo(ctx context.Context, g git.Facts, dir, remote string) string {
	u, err := gitdiff.RemoteURL(ctx, g, remote)
	if err != nil {
		return remote
	}
	if repo, err := a.parseRemoteIn(dir, u); err == nil && repo.Host != "" {
		return repo.Host
	}
	if parsed, err := url.Parse(u); err == nil && parsed.Host != "" {
		return parsed.Hostname()
	}
	if at := strings.IndexByte(u, ':'); at > 0 && !strings.Contains(u[:at], "/") && !strings.Contains(u, "://") {
		return u[strings.IndexByte(u[:at], '@')+1 : at]
	}
	return strings.TrimPrefix(u, "file://")
}

func cannotRow(wt core.Worktree, ref string, kind core.ApprovalKind, title, why string) core.ApprovalItem {
	return core.ApprovalItem{Ref: ref, Kind: kind, Title: title, Cannot: why, Params: map[string]string{}, Step: &core.ShipStep{Worktree: wt.ID}}
}

func (a *App) signedInRow(host string) core.ID {
	var found core.ID
	want := a.forgeForHost(host)
	for _, card := range a.State.Approvals {
		it, ok := card.ItemByRef(core.RefOpenPR)
		ok = ok && card.Open() && !it.Off
		if f, failed := card.Failed(); failed && f.Item.Way == core.StopWaySignIn {
			it, ok = f.Item, true
		}
		if !ok {
			continue
		}
		sp, known := a.spaceOfRow(it)
		if f := a.forgeForSpace(sp); !known || f.isOther() != want.isOther() || f.isOther() && f.Host != want.Host {
			continue
		}
		if card.ShipFor() == a.State.ActiveWorktreeID {
			return it.ID
		}
		found = cmp.Or(found, it.ID)
	}
	return found
}

func (a *App) pushesToOrigin(s shipSeen, repo forge.Repo) bool {
	base, err := a.repoOf(s.root)
	return err == nil && strings.EqualFold(base.String(), repo.String()) && base.Host == repo.Host
}

func conflicted(ch gitdiff.Changes) []string {
	var files []string
	for _, f := range ch.Files {
		if f.Kind == gitdiff.Unmerged {
			files = append(files, f.Path)
		}
	}
	return files
}
