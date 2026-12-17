package core

const KindRunOnMac ApprovalKind = "run_on_mac"

const (
	RunParamWhat     = "what"
	RunParamCommand  = "command"
	RunParamWorktree = "worktree"
	RunParamFile     = "file"
	RunParamService  = "service"
	RunParamOp       = "op"
	RunParamShell    = "shell"
	RunParamNotice   = "notice"
	RunParamLanguage = "language"
	RunParamPath     = "path"
	RunParamRuntime  = "runtime"
	RunParamWhen     = "when"
	RunParamIn       = "in"
	RunParamAlso     = "also"
	RunParamDanger   = "danger"
)

const (
	RunWhatRun     = "run"
	RunWhatStop    = "stop"
	RunWhatCompose = "compose"
	RunWhatAgain   = "run_again"
	RunWhatGit     = "git"
	RunWhatServer  = "language_server"
	RunWhatBento   = "bento"
	RunWhatCommand = "command"
)

var RunWhats = []string{RunWhatRun, RunWhatStop, RunWhatCompose, RunWhatAgain, RunWhatGit, RunWhatServer, RunWhatBento, RunWhatCommand}

const (
	RunAfterTurns = "turn_end"
	RunNow        = "now"
)

func IsCommand(it ApprovalItem) bool {
	return it.Kind == KindRunOnMac && it.Param(RunParamWhat) == RunWhatCommand
}

const AsYouOnTheMac = "on your Mac, as you, outside every sandbox"
