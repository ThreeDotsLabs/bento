package core

const (
	KindOpenTab    ApprovalKind = "open_tab"
	KindInterrupt  ApprovalKind = "interrupt_agent"
	KindCloseSpace ApprovalKind = "close_space"
	KindRestore    ApprovalKind = "restore"
)

const RestoreParamItem = "item"

const (
	HandParamWhere      = "where"
	HandParamWhy        = "why"
	TabParamWhat        = "what"
	TabParamWorktree    = "worktree"
	TabParamDir         = "dir"
	TabParamCommand     = "command"
	TabParamAgent       = "agent"
	TabParamSandbox     = "sandbox"
	TabParamRecent      = "recent"
	TabParamFork        = "fork"
	InterruptParamAgent = "agent"
	CloseSpaceParam     = "space"
)

const FactAgents FactKind = "agents"

const (
	TabShell  = "shell"
	TabAgent  = "agent"
	TabRecent = "recent"
)

func HandToolKind(k ApprovalKind) bool {
	switch k {
	case KindOpenTab, KindInterrupt, KindCloseSpace, KindMark, KindRunOnMac, KindRestore:
		return true
	}
	return false
}
