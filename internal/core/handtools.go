package core

const (
	KindOpenTab    ApprovalKind = "open_tab"
	KindInterrupt  ApprovalKind = "interrupt_agent"
	KindCloseSpace ApprovalKind = "close_space"
	KindRestore    ApprovalKind = "restore"
)

const RestoreParamItem = "item"

const (
	HandParamWhere       = "where"
	HandParamWhy         = "why"
	TabParamWhat         = "what"
	TabParamWorktree     = "worktree"
	TabParamDir          = "dir"
	TabParamCommand      = "command"
	TabParamAgent        = "agent"
	TabParamSandbox      = "sandbox"
	TabParamInSandbox    = "in_sandbox"
	TabParamRecent       = "recent"
	TabParamRemEnv       = "environment"
	TabParamTerminal     = "terminal"
	TabParamConversation = "conversation"
	TabParamFork         = "fork"
	TabParamOpen         = "open"
	TabParamCommit       = "commit"
	TabParamSpace        = "space"
	TabParamPR           = "pr"
	TabParamShows        = "shows"
	TabParamShownName    = "shown_name"
	CommitParamShort     = "commit_short"
	CommitParamSubject   = "commit_subject"
	CommitParamAuthor    = "commit_author"
	CommitParamWhen      = "commit_when"
	CommitParamStat      = "commit_stat"
	ShowParamPRTitle     = "pr_title"
	ShowParamPRState     = "pr_state"
	InterruptParamAgent  = "agent"
	CloseSpaceParam      = "space"
)

const FactAgents FactKind = "agents"

const (
	TabShell              = "shell"
	TabAgent              = "agent"
	TabRecent             = "recent"
	TabRemEnvAgent        = "remote_agent"
	TabRemEnvConversation = "conversation"
	TabCommit             = "commit"
	TabShow               = "show"
	TabWhatsNew           = "whats_new"
)

const (
	ShowSpace    = "space"
	ShowWorktree = "worktree"
	ShowAgent    = "agent"
	ShowPR       = "pr"
)

const OpenTabsMax = 5

var CommitParamsOfBento = []string{CommitParamBy, ShowParamAsks, CommitParamShort, CommitParamSubject, CommitParamAuthor, CommitParamWhen, CommitParamStat, ShowParamPRTitle, ShowParamPRState, TabParamShows, TabParamShownName}

func ShowsCommit(it ApprovalItem) bool {
	return it.Kind == KindOpenTab && it.Param(TabParamWhat) == TabCommit
}

func ShowsOnly(it ApprovalItem) bool {
	w := it.Param(TabParamWhat)
	return it.Kind == KindOpenTab && (w == TabCommit || w == TabShow)
}

func ShowsInBackground(it ApprovalItem) bool {
	if it.Kind != KindOpenTab || it.Param(TabParamOpen) == "true" {
		return false
	}
	switch it.Param(TabParamWhat) {
	case TabCommit:
		return true
	case TabShow:
		return it.Param(TabParamShows) == ShowPR
	}
	return false
}

func HandToolKind(k ApprovalKind) bool {
	switch k {
	case KindOpenTab, KindInterrupt, KindCloseSpace, KindMark, KindRunOnMac, KindRestore, KindAddRemEnv, KindRemoveRemEnv, KindUpdateRemEnv, KindSetRemEnvFolder, KindRemoveRemEnvServer:
		return true
	}
	return false
}
