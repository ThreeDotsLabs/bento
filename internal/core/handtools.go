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
)

func HandToolKind(k ApprovalKind) bool {
	switch k {
	case KindOpenTab, KindInterrupt, KindCloseSpace, KindMark, KindRunOnMac, KindRestore, KindAddRemEnv, KindRemoveRemEnv, KindUpdateRemEnv, KindSetRemEnvFolder, KindRemoveRemEnvServer:
		return true
	}
	return false
}
