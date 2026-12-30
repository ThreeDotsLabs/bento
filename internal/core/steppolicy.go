package core

import "slices"

type StepClass string

const (
	ClassAlwaysCard  StepClass = ""
	ClassInBento     StepClass = "in_bento"
	ClassGitHubWrite StepClass = "github_write"
	ClassGit         StepClass = "git"
	ClassOtherServer StepClass = "other_server"
)

type CardWhy string

const (
	WhyUnlisted        CardWhy = "unlisted"
	WhyCantPutBack     CardWhy = "cant_put_back"
	WhyOutsideOwnSpace CardWhy = "outside_own_space"
	WhyWidensOwnReach  CardWhy = "widens_own_reach"
	WhyNotifies        CardWhy = "notifies"
)

func (w CardWhy) Words() string {
	switch w {
	case WhyCantPutBack:
		return "it can't be put back"
	case WhyOutsideOwnSpace:
		return "it is outside its own space"
	case WhyWidensOwnReach:
		return "it gives the agent more than it has"
	case WhyNotifies:
		return "it notifies people"
	}
	return "bento has no rule for it"
}

type StepRule struct {
	Class         StepClass
	Area          GitHubArea
	Why           CardWhy
	conciergeAsks bool
	leaves        bool
}

func inBento(conciergeAsks bool) StepRule {
	return StepRule{Class: ClassInBento, conciergeAsks: conciergeAsks}
}

func githubWrite(area GitHubArea, conciergeAsks, leaves bool) StepRule {
	return StepRule{Class: ClassGitHubWrite, Area: area, conciergeAsks: conciergeAsks, leaves: leaves}
}

func alwaysCard(why CardWhy, conciergeAsks, leaves bool) StepRule {
	return StepRule{Class: ClassAlwaysCard, Why: why, conciergeAsks: conciergeAsks, leaves: leaves}
}

var stepPolicy = map[ApprovalKind]StepRule{
	KindCreateWorktree: inBento(false),
	KindOpenTab:        inBento(false),
	KindSendPrompt:     inBento(false),
	KindRename:         inBento(false),
	KindCloseTab:       inBento(false),
	KindInterrupt:      inBento(false),
	KindSetSetting:     inBento(false),
	KindChangeSetting:  inBento(true),

	KindPush:          githubWrite(AreaCode, true, true),
	KindPull:          githubWrite(AreaCode, true, false),
	KindOpenPR:        githubWrite(AreaPullRequests, true, true),
	KindUpdatePR:      githubWrite(AreaPullRequests, false, true),
	KindReply:         githubWrite(AreaPullRequests, false, true),
	KindReview:        githubWrite(AreaPullRequests, false, true),
	KindComment:       githubWrite(AreaPullRequests, false, true),
	KindShipReply:     githubWrite(AreaPullRequests, false, true),
	KindRequestReview: githubWrite(AreaPullRequests, false, true),
	KindOpenIssue:     githubWrite(AreaIssues, false, true),
	KindUpdateIssue:   githubWrite(AreaIssues, false, true),
	KindRunCI:         githubWrite(AreaCI, false, true),
	KindMergePR:       githubWrite(AreaMerges, true, false),
	KindMergeOn:       githubWrite(AreaMerges, false, true),

	KindCommit:         {Class: ClassGit, conciergeAsks: true},
	KindNewBranch:      {Class: ClassGit, conciergeAsks: true},
	KindTrackFiles:     {Class: ClassGit},
	KindUpdateWorktree: {Class: ClassGit},

	KindRemoveWorktree: alwaysCard(WhyCantPutBack, true, false),
	KindKillAgent:      alwaysCard(WhyCantPutBack, true, false),
	KindRollback:       alwaysCard(WhyCantPutBack, true, false),
	KindRewriteCommits: alwaysCard(WhyCantPutBack, true, false),
	KindCloseSpace:     alwaysCard(WhyCantPutBack, true, false),
	KindTakeBack:       alwaysCard(WhyCantPutBack, true, false),

	KindUseSpace:      alwaysCard(WhyOutsideOwnSpace, true, false),
	KindRestore:       alwaysCard(WhyOutsideOwnSpace, false, false),
	KindMark:          alwaysCard(WhyWidensOwnReach, false, false),
	KindStarBento:     alwaysCard(WhyOutsideOwnSpace, false, true),
	KindShareFeedback: alwaysCard(WhyOutsideOwnSpace, true, false),

	KindPermission:         alwaysCard(WhyWidensOwnReach, true, false),
	KindSpaceFile:          alwaysCard(WhyWidensOwnReach, true, false),
	KindTool:               alwaysCard(WhyWidensOwnReach, true, false),
	KindRunOnMac:           alwaysCard(WhyWidensOwnReach, true, false),
	KindFolderRead:         alwaysCard(WhyWidensOwnReach, true, false),
	KindSetBudget:          alwaysCard(WhyWidensOwnReach, true, false),
	KindMoveAccount:        alwaysCard(WhyWidensOwnReach, true, false),
	KindMoveAgent:          alwaysCard(WhyWidensOwnReach, true, false),
	KindRestartAgent:       alwaysCard(WhyWidensOwnReach, true, false),
	KindAddRemote:          alwaysCard(WhyWidensOwnReach, false, false),
	KindMoveChanges:        alwaysCard(WhyWidensOwnReach, false, false),
	KindFormatFile:         alwaysCard(WhyWidensOwnReach, false, false),
	KindReviewRule:         alwaysCard(WhyWidensOwnReach, false, false),
	KindAddRemEnv:          alwaysCard(WhyWidensOwnReach, true, false),
	KindRemoveRemEnv:       alwaysCard(WhyWidensOwnReach, true, false),
	KindUpdateRemEnv:       alwaysCard(WhyWidensOwnReach, true, false),
	KindSetRemEnvFolder:    alwaysCard(WhyWidensOwnReach, true, false),
	KindRemoveRemEnvServer: alwaysCard(WhyWidensOwnReach, true, false),

	KindMCPCall: {Class: ClassOtherServer, leaves: true},
}

func StepPolicy(k ApprovalKind) StepRule {
	if r, ok := stepPolicy[k]; ok {
		return r
	}
	return alwaysCard(WhyUnlisted, true, false)
}

func StepPolicyListed(k ApprovalKind) bool {
	_, ok := stepPolicy[k]
	return ok
}

func InBentoKinds() []ApprovalKind {
	var out []ApprovalKind
	for k, r := range stepPolicy {
		if r.Class == ClassInBento {
			out = append(out, k)
		}
	}
	slices.Sort(out)
	return out
}

const PRRetarget PRActionKind = "retarget"

var prActionPolicy = map[PRActionKind]StepRule{
	PRComment:        githubWrite(AreaPullRequests, false, true),
	PRReply:          githubWrite(AreaPullRequests, false, true),
	PRResolve:        githubWrite(AreaPullRequests, false, true),
	PRSubmitComment:  githubWrite(AreaPullRequests, false, true),
	PRStartReview:    githubWrite(AreaPullRequests, false, true),
	PRRequestReview:  githubWrite(AreaPullRequests, false, true),
	PRToDraft:        githubWrite(AreaPullRequests, false, true),
	PREdit:           githubWrite(AreaPullRequests, false, true),
	PRReopen:         githubWrite(AreaPullRequests, false, true),
	PRMerge:          githubWrite(AreaMerges, true, false),
	PRAutoMerge:      githubWrite(AreaMerges, false, true),
	PRAutoMergeOff:   githubWrite(AreaMerges, false, true),
	PRApprove:        alwaysCard(WhyWidensOwnReach, false, true),
	PRRequestChanges: alwaysCard(WhyWidensOwnReach, false, true),
	PRUpdateBranch:   alwaysCard(WhyCantPutBack, false, true),
	PRRebaseStack:    alwaysCard(WhyCantPutBack, false, true),
	PRStackWith:      alwaysCard(WhyOutsideOwnSpace, false, true),
	PRUnstack:        alwaysCard(WhyOutsideOwnSpace, false, true),
	PRRetarget:       alwaysCard(WhyOutsideOwnSpace, false, true),
	PRClose:          alwaysCard(WhyCantPutBack, false, true),
	PRReady:          alwaysCard(WhyNotifies, false, true),
}

var ciActionPolicy = map[CIActionKind]StepRule{
	CIRerunFailed: githubWrite(AreaCI, false, true),
	CIRerunAll:    githubWrite(AreaCI, false, true),
	CIRerunJob:    githubWrite(AreaCI, false, true),
	CICancel:      githubWrite(AreaCI, false, true),
	CIRunWorkflow: alwaysCard(WhyCantPutBack, false, true),
}

func CIActionPolicy(k CIActionKind) StepRule {
	if r, ok := ciActionPolicy[k]; ok {
		return r
	}
	return alwaysCard(WhyUnlisted, true, true)
}

func CIActionListed(k CIActionKind) bool { _, ok := ciActionPolicy[k]; return ok }

var issueActionPolicy = map[IssueActionKind]StepRule{
	IssueEdit:      githubWrite(AreaIssues, false, true),
	IssueLabels:    githubWrite(AreaIssues, false, true),
	IssueAssignees: githubWrite(AreaIssues, false, true),
	IssueMilestone: githubWrite(AreaIssues, false, true),
	IssueComment:   githubWrite(AreaIssues, false, true),
	IssueReopen:    githubWrite(AreaIssues, false, true),
	IssueClose:     alwaysCard(WhyCantPutBack, false, true),
}

func PRActionPolicy(k PRActionKind) StepRule {
	if r, ok := prActionPolicy[k]; ok {
		return r
	}
	return alwaysCard(WhyUnlisted, true, true)
}

func PRActionListed(k PRActionKind) bool { _, ok := prActionPolicy[k]; return ok }

func IssueActionListed(k IssueActionKind) bool { _, ok := issueActionPolicy[k]; return ok }

func IssueActionPolicy(k IssueActionKind) StepRule {
	if r, ok := issueActionPolicy[k]; ok {
		return r
	}
	return alwaysCard(WhyUnlisted, true, true)
}

func actionKind(k ApprovalKind) bool {
	return k == KindUpdatePR || k == KindUpdateIssue || k == KindReview || k == KindRunCI
}
