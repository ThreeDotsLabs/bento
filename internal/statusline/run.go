package statusline

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

type Run struct {
	Line
	Home     string
	Report   func(body []byte, out io.Writer)
	Stat     func(string) (fs.FileInfo, error)
	LookPath func(string) (string, error)
	Shell    string
}

func (r Run) Do(in io.Reader, out io.Writer) {
	body, _ := io.ReadAll(io.LimitReader(in, 4<<20))
	if r.Report != nil {
		r.Report(body, out)
	}
	if r.Command == "" {
		return
	}
	for _, n := range r.Need {
		p := r.expand(n)
		if _, err := r.Stat(p); err != nil {
			io.WriteString(out, ScriptMissing(tilde(r.Home, p), r.Line))
			return
		}
	}
	if prog := r.program(); prog != "" {
		io.WriteString(out, ProgramMissing(prog, r.Line))
		return
	}
	cmd := exec.Command(r.Shell, "-c", r.Command)
	cmd.Stdin = bytes.NewReader(body)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	var exit *exec.ExitError
	switch {
	case err == nil:
		_, _ = out.Write(stdout.Bytes())
	case errors.As(err, &exit) && exit.ExitCode() == 127:
		if name := notFound(stderr.String()); name != "" {
			io.WriteString(out, ProgramMissing(name, r.Line))
		}
	}
}

func (r Run) expand(p string) string {
	for _, h := range []string{"~/", "$HOME/", "${HOME}/"} {
		if rest, ok := strings.CutPrefix(p, h); ok {
			return filepath.Join(r.Home, rest)
		}
	}
	return p
}

func (r Run) program() string {
	prog := Program(r.Command)
	switch {
	case prog == "":
		return ""
	case strings.Contains(prog, "/"):
		if _, ok := homePath(prog, r.Home); ok {
			return ""
		}
		if _, err := r.Stat(prog); err != nil {
			return prog
		}
	default:
		if _, err := r.LookPath(prog); err != nil {
			return prog
		}
	}
	return ""
}

var notFoundRe = []*regexp.Regexp{
	regexp.MustCompile(`(?m)(?:^|: )([^\s:]+): (?:command )?not found`),
	regexp.MustCompile(`(?m)command not found: (\S+)`),
	regexp.MustCompile(`(?m)^env: ['\x{2018}]?([^'\x{2019}:\s]+)['\x{2019}]?: No such file or directory`),
}

func notFound(stderr string) string {
	for _, re := range notFoundRe {
		if m := re.FindStringSubmatch(stderr); m != nil {
			return filepath.Base(m[1])
		}
	}
	return ""
}

func ScriptMissing(tilde string, l Line) string {
	return dim("status line: "+tilde+" isn't "+where(l), "  "+settingsPath(l)+" › Home config says how to bring it")
}

func ProgramMissing(name string, l Line) string {
	return dim("status line: "+name+" isn't "+where(l), "  add it in "+settingsPath(l)+" › Tools")
}

func where(l Line) string {
	if l.On != "" {
		return "on " + l.On
	}
	return "in this sandbox"
}

func settingsPath(l Line) string {
	if l.Space == "" {
		return "Settings › Sandbox"
	}
	return "Settings › " + l.Space + " › Sandbox"
}

func dim(rows ...string) string {
	var b strings.Builder
	for i, r := range rows {
		if i > 0 {
			b.WriteString("\n")
		}
		b.WriteString("\x1b[2m" + r + "\x1b[0m")
	}
	return b.String()
}
