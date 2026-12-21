package agent

import "github.com/ThreeDotsLabs/bento/internal/files"

type MacProgram struct {
	Path  string
	check func() CheckResult
}

func (p MacProgram) Check() CheckResult { return p.check() }

func MacClaude(fsys files.FS) MacProgram {
	return MacProgram{Path: ResolveClaude(fsys), check: func() CheckResult { return CheckClaude(fsys, "claude") }}
}

func MacOpencode(fsys files.FS) MacProgram {
	return MacProgram{Path: ResolveOpencode(fsys), check: func() CheckResult { return CheckOpencode(fsys, "opencode") }}
}
