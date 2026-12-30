package forge

import "time"

type HostSource string

const (
	HostSourceUnknown  HostSource = ""
	HostSourceBuiltin  HostSource = "builtin"
	HostSourceUser     HostSource = "user"
	HostSourceCLI      HostSource = "cli"
	HostSourceDetected HostSource = "detected"
)

type HostState struct {
	Host         string
	Kind         Kind
	Source       HostSource
	Probing      bool
	ProbingSince time.Time
	ProbeErr     string
	Nowhere      bool
}

func (s HostState) NoPRs() bool { return s.Nowhere || s.Host != "" && !s.Kind.Supported() }

type CodeHost struct {
	HostState
	SignIn HostSignIn
	CLI    string
}

type GitLabAdd struct {
	Host     string
	Checking bool
	Err      string
}

func BuiltinKind(host string) (Kind, bool) {
	switch host {
	case "github.com", "www.github.com":
		return KindGitHub, true
	case "gitlab.com", "www.gitlab.com":
		return KindGitLab, true
	}
	return KindUnknown, false
}
