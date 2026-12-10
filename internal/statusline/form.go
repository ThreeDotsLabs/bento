package statusline

import (
	"strings"
)

type Line struct {
	Command string
	Space   string
	On      string
	Need    []string
}

const HelperArg = "statusline"

func SandboxCommand(helper string, l Line) string {
	out := helper + " " + HelperArg
	if l.Space != "" {
		out += " --space " + Quote(l.Space)
	}
	if l.On != "" {
		out += " --on " + Quote(l.On)
	}
	if l.Command != "" {
		for _, p := range l.Need {
			out += " --need " + Quote(p)
		}
		out += " -- " + Quote(l.Command)
	}
	return out
}

func ParseArgs(args []string) Line {
	var l Line
	for i := 0; i < len(args); i++ {
		switch {
		case args[i] == "--space" && i+1 < len(args):
			i++
			l.Space = args[i]
		case args[i] == "--on" && i+1 < len(args):
			i++
			l.On = args[i]
		case args[i] == "--need" && i+1 < len(args):
			i++
			l.Need = append(l.Need, args[i])
		case args[i] == "--":
			l.Command = strings.Join(args[i+1:], " ")
			return l
		}
	}
	return l
}

func Parse(cmd string) (helper string, l Line, ok bool) {
	w := split(cmd)
	if len(w) < 2 || w[1] != HelperArg || !strings.HasPrefix(cmd, w[0]+" "+HelperArg) {
		return "", Line{}, false
	}
	return w[0], ParseArgs(w[2:]), true
}

func WithUser(sandbox, cmd string) (string, bool) {
	helper, l, ok := Parse(sandbox)
	if !ok {
		return sandbox, false
	}
	l.Command, l.Need = cmd, nil
	return SandboxCommand(helper, l), true
}

func Quote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func Rewrite(cmd, home, claude, there string) string {
	if claude == "" || there == "" || claude == there {
		return cmd
	}
	out := strings.ReplaceAll(cmd, claude+"/", there+"/")
	if rel := under(home, claude); rel != "" && rel != ".claude" {
		for _, h := range []string{"~/", "$HOME/", "${HOME}/"} {
			out = strings.ReplaceAll(out, h+rel+"/", there+"/")
		}
	}
	return out
}

func Needs(scripts []Script, there string) []string {
	var out []string
	for _, s := range scripts {
		if !s.Exists() || !s.Regular {
			continue
		}
		switch {
		case there == "":
			out = append(out, s.Path)
		case s.Rel != "":
			out = append(out, there+"/"+s.Rel)
		default:
			out = append(out, s.Tilde)
		}
	}
	return out
}

func Had(scripts []Script) []Script {
	var out []Script
	for _, s := range scripts {
		if s.Exists() && s.Regular {
			out = append(out, s)
		}
	}
	return out
}
