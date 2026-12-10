package concierge

import "time"

type State string

const (
	Off      State = "off"
	Checking State = "checking"
	NotFound State = "not-found"
	TooOld   State = "too-old"
	NoSignIn State = "no-sign-in"
	NoAgent  State = "no-agent"
	Running  State = "running"
	Exited   State = "exited"
	Failed   State = "failed"
)

type Status struct {
	Provider                       string
	Program                        string
	Account                        string
	Model                          string
	Effort                         string
	ContextUsed                    int
	Cost                           float64
	CostKnown                      bool
	APIDuration                    time.Duration
	State                          State
	Version                        string
	Checked, Missing               bool
	Detail                         string
	ExitCode                       int
	Line                           string
	Dir                            string
	ManagedMCP                     bool
	SignInAccount, SignInAccountID string
	NewAgentsToo                   bool
}
