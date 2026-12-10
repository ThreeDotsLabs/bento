package said

import "regexp"

var runtimeSignOffs = []signOff{
	{name: "a runtime's version", line: regexp.MustCompile(`^(Node\.js|Bun) v\d+\.\d+\.\d+( \(.*\))?$`)},
	{name: "a stack frame", line: regexp.MustCompile(`^at ((async )?\S+ \(.*\)|\S+:\d+:\d+|[\w.$/<>]+\(.*\))$`)},
	{name: "Rust's backtrace advice", line: regexp.MustCompile("^note: run with `RUST_BACKTRACE=1` environment variable to display a backtrace$")},
	{name: "Codex's PATH warning", line: regexp.MustCompile(`^WARNING: proceeding, even though we could not update PATH`)},
	{name: "a source pointer", line: regexp.MustCompile(`^[ ~^-]*\^[ ~^-]*$`)},
	{name: "a box's border", line: regexp.MustCompile(`^[╭╮╰╯─│┌┐└┘ ]+$`)},
}

var runtimeMarks = []mark{
	{name: "Go's panic", line: regexp.MustCompile(`^panic: `), rank: crash},
	{name: "Go's fatal error", line: regexp.MustCompile(`^fatal error: `), rank: crash},
	{name: "Rust's panic", line: regexp.MustCompile(`^thread '.*' panicked at `), rank: crash, next: true},
	{name: "Java's exception", line: regexp.MustCompile(`^Exception in thread "`), rank: crash},
	{name: "a parser's expectation", line: regexp.MustCompile(`^Expecting .*\bgot `), rank: specific, last: true},
}
