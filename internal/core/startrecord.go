package core

type StartRecord struct {
	Kind    AgentKind
	Dir     string
	Account ID
	Command []CommandLine
	Sandbox string
	MCP     []MCPServerUse
}

func (p Pane) StartRecord() (StartRecord, bool) {
	if p.Kind != PaneAgent || p.Started == nil {
		return StartRecord{}, false
	}
	if ph := p.Sandbox.Phase; ph != PhaseNone && ph != PhaseRunning {
		return StartRecord{}, false
	}
	r := StartRecord{Kind: p.AgentRan, Dir: p.AgentDir, Account: p.AccountRan, Command: p.Started, MCP: p.MCP}
	if !p.Sandbox.Unsandboxed {
		r.Sandbox = p.Sandbox.Key
	}
	return r, true
}
