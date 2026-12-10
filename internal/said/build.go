package said

import "regexp"

var buildSignOffs = []signOff{
	{name: "go test's FAIL", line: regexp.MustCompile(`^FAIL(\s+\S+\s+(\d+\.\d+s|\[(build|setup) failed\]))?$`)},
	{name: "go test's ok", line: regexp.MustCompile(`^ok\s+\S+\s+(\d+\.\d+s|\(cached\))`)},
	{name: "go test's progress", line: regexp.MustCompile(`^(=== (RUN|PAUSE|CONT|NAME)\s+\S+|--- (PASS|SKIP): \S+ \(\d+\.\d+s\))$`)},
	{name: "go test's failed test", line: regexp.MustCompile(`^--- FAIL: \S+ \(\d+\.\d+s\)$`), fact: true},
	{name: "Go's trace", line: regexp.MustCompile(`^(goroutine \d+ \[[^\]]*\]:|[\w./-]+\.\S*\((|\.\.\.|\{?0x.*)\)|created by \S+( in goroutine \d+)?|\S+\.(go|s):\d+ \+0x[0-9a-f]+)$`)},
	{name: "go's package header", line: regexp.MustCompile(`^# \S+( \[\S+\])?$`)},
	{name: "go's downloading", line: regexp.MustCompile(`^go: downloading `)},
	{name: "make's Error", line: regexp.MustCompile(`^g?make(\[\d+\])?: \*\*\* \[.*\] Error \d+`)},
	{name: "make's wait", line: regexp.MustCompile(`^g?make(\[\d+\])?: (\*\*\* Waiting for unfinished jobs|(Entering|Leaving) directory )`)},
	{name: "npm's log line", line: regexp.MustCompile(`^npm (ERR!|error) A complete log of this run can be found in`)},
	{name: "npm's path line", line: regexp.MustCompile(`^npm (ERR!|error)\s+[/~]\S+$`)},
	{name: "npm's blank line", line: regexp.MustCompile(`^npm (ERR!|error)$`)},
	{name: "npm's report line", line: regexp.MustCompile(`^npm (ERR!|error) For a full report see:$`)},
	{name: "npm's fields", line: regexp.MustCompile(`^npm (ERR!|error) (code|syscall|path|errno) \S+$`), fact: true},
	{name: "npm's notice", line: regexp.MustCompile(`^npm notice `)},
	{name: "husky's exit", line: regexp.MustCompile(`^husky - \S+ (script failed \(code \d+\)|hook exited with code \d+.*)$`)},
	{name: "eslint's count", line: regexp.MustCompile(`^✖ \d+ problems? \(\d+ errors?, \d+ warnings?\)$`), fact: true},
	{name: "commitlint's input", line: regexp.MustCompile(`^⧗\s+input: `)},
	{name: "commitlint's count", line: regexp.MustCompile(`^✖\s+found \d+ problems?, \d+ warnings?$`), fact: true},
	{name: "commitlint's help", line: regexp.MustCompile(`^ⓘ\s+Get help: `)},
}

var buildMarks = []mark{
	{name: "npm's error", line: regexp.MustCompile(`^npm (ERR!|error) `), rank: marked},
	{name: "eslint's error", line: regexp.MustCompile(`^\d+:\d+\s+error\s`), rank: marked},
	{name: "commitlint's error", line: regexp.MustCompile(`^✖\s{2,}\S`), rank: marked},
}
