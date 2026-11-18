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
	RunParamWhen     = "when"
)

const (
	RunWhatRun     = "run"
	RunWhatStop    = "stop"
	RunWhatCompose = "compose"
	RunWhatAgain   = "run_again"
	RunWhatGit     = "git"
	RunWhatServer  = "language_server"
	RunWhatBento   = "bento"
)

var RunWhats = []string{RunWhatRun, RunWhatStop, RunWhatCompose, RunWhatAgain, RunWhatGit, RunWhatServer, RunWhatBento}

const (
	RunAfterTurns = "turn_end"
	RunNow        = "now"
)

const AsYouOnTheMac = "on your Mac, as you, outside every sandbox"
