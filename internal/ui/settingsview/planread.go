package settingsview

import (
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type sandboxPlan struct {
	Figures  []planFigure
	Facts    []planFact
	Sees     []planSees
	SeesText []string
	Env      []string
	Secrets  []planSecret
	Command  string
	Notes    []string
}

type planFigure struct{ Value, Label, Line string }

type planFact struct {
	Label, Value, Line string
	Mono               bool
}

type planSees struct {
	What        string
	Path, Words string
	Access      string
	Whole       string
}

type planSecret struct{ Name, Goes string }

const (
	planWrites = "Read and write"
	planReads  = "Read-only"
	planHidden = "Hidden"
)

var planFactLine = regexp.MustCompile(`^([A-Z][A-Za-z' ]{0,18}?)\s{2,}(\S.*)?$`)

func readPlan(text string) (p sandboxPlan, ok bool) {
	list := ""
	for _, line := range strings.Split(strings.TrimRight(text, "\n"), "\n") {
		under, trimmed := strings.HasPrefix(line, " "), strings.TrimSpace(line)
		switch {
		case trimmed == "":
		case under && list == "Mounts":
			p.SeesText = append(p.SeesText, trimmed)
			p.Sees = append(p.Sees, readSees(trimmed))
		case under && list == "Environment":
			p.Env = append(p.Env, trimmed)
		case under && list == "Secrets":
			name, goes, _ := strings.Cut(trimmed, " → ")
			p.Secrets = append(p.Secrets, planSecret{Name: name, Goes: uiview.UpperFirst(goes)})
		case under && len(p.Facts) > 0:
			p.Facts = append(p.Facts, readUnder(trimmed)...)
		case strings.HasPrefix(line, "Note: "):
			list = ""
			p.Notes = append(p.Notes, strings.TrimPrefix(line, "Note: "))
		case line == "Mounts", line == "Environment":
			list = line
		case strings.HasPrefix(line, "Secrets ("):
			list = "Secrets"
		case planFactLine.MatchString(line):
			list = ""
			m := planFactLine.FindStringSubmatch(line)
			if m[1] == "Runs" {
				p.Command = strings.TrimSpace(m[2])
				continue
			}
			if m[2] == "" {
				continue
			}
			p.Facts = append(p.Facts, readFact(m[1], strings.TrimSpace(m[2]))...)
		default:
			return sandboxPlan{}, false
		}
	}
	slices.SortStableFunc(p.Sees, func(a, b planSees) int { return a.rank() - b.rank() })
	p.Figures, p.Facts = planFigures(p.Facts)
	return p, len(p.Facts)+len(p.Figures) > 0
}

var planLarge = []string{"Network", "Runs as", "Memory", "Processes"}

func planFigures(facts []planFact) (figures []planFigure, rest []planFact) {
	for _, name := range planLarge {
		for _, f := range facts {
			if f.Label == name {
				figures = append(figures, planFigure{Value: f.Value, Label: f.Label, Line: f.Line})
			}
		}
	}
	for _, f := range facts {
		if !slices.Contains(planLarge, f.Label) {
			rest = append(rest, f)
		}
	}
	return figures, rest
}

func (s planSees) rank() int {
	switch {
	case s.What == "The worktree":
		return 0
	case s.Path == "":
		return 4
	case s.Access == planWrites:
		return 1
	case s.Access == planReads:
		return 2
	}
	return 3
}

type planGroup struct {
	Key, Title string
	Sees       []planSees
}

func planGroups(sees []planSees) []planGroup {
	groups := []planGroup{
		{Key: "writes", Title: "Reads and writes"},
		{Key: "reads", Title: "Only reads"},
		{Key: "hidden", Title: "Hidden from it"},
		{Key: "own", Title: "The container's own"},
	}
	for _, s := range sees {
		at := max(s.rank()-1, 0)
		groups[at].Sees = append(groups[at].Sees, s)
	}
	return slices.DeleteFunc(groups, func(g planGroup) bool { return len(g.Sees) == 0 })
}

func (s planSees) program() (core.AgentKind, bool) {
	i := slices.IndexFunc(core.BuiltInAgents, func(k core.AgentKind) bool { return k.Display() == s.What })
	if i < 0 {
		return "", false
	}
	return core.BuiltInAgents[i], true
}

func (s planSees) icon() string {
	what := strings.ToLower(s.What)
	has := func(words ...string) bool {
		return slices.ContainsFunc(words, func(w string) bool { return strings.Contains(what, w) })
	}
	switch {
	case s.Access == planHidden:
		return "eye-slash"
	case has("conversation"):
		return "chat-text"
	case has("image"):
		return "image"
	case has("git", "commit", "reflog", "hooks"):
		return "git-branch"
	case has("hook", "shell", "bento-agent", "command"):
		return "terminal-window"
	case has("setting", "config", "snapshot", "state"):
		return "gear-six"
	case s.Path == "":
		return "hard-drive"
	}
	return "folder"
}

func readFact(name, value string) []planFact {
	short, detail := value, ""
	if head, rest, ok := strings.Cut(value, " ("); ok && strings.HasSuffix(rest, ")") {
		short, detail = strings.TrimSpace(head), strings.TrimSuffix(rest, ")")
	}
	switch name {
	case "User":
		sudo, had := "sudo off", strings.HasPrefix(detail, "sudo works: ")
		if had {
			sudo = "sudo works"
		}
		detail = strings.TrimSuffix(strings.TrimPrefix(detail, "sudo works: "), "; init")
		detail = strings.TrimSuffix(detail, ", init")
		return []planFact{{Label: "Runs as", Value: short + ", " + sudo, Line: planLine(detail)}}
	case "Network":
		detail = strings.TrimPrefix(detail, "a firewall installed from outside the container: ")
		return []planFact{{Label: name, Value: uiview.UpperFirst(short), Line: planLine(detail)}}
	case "GPU":
		return []planFact{{Label: name, Value: uiview.UpperFirst(short), Line: planLine(detail), Mono: strings.HasPrefix(short, "/")}}
	case "Limits":
		var out []planFact
		for _, l := range strings.Split(value, ", ") {
			if mb, ok := strings.CutPrefix(l, "memory "); ok {
				if n, err := strconv.Atoi(strings.TrimSuffix(mb, " MB")); err == nil {
					out = append(out, planFact{Label: "Memory", Value: MemoryText(n), Line: "Stopped past it"})
					continue
				}
			}
			if n, ok := strings.CutSuffix(l, " processes"); ok {
				out = append(out, planFact{Label: "Processes", Value: n, Line: "At most"})
				continue
			}
			out = append(out, planFact{Label: name, Value: uiview.UpperFirst(l)})
		}
		return out
	}
	return []planFact{{Label: name, Value: value, Mono: true}}
}

func readUnder(line string) []planFact {
	if from, ok := strings.CutPrefix(line, "built from "); ok {
		file, folder, _ := strings.Cut(strings.TrimSuffix(from, ")"), " (folder ")
		out := []planFact{{Label: "Built from", Value: file, Mono: true}}
		if folder != "" && folder != path.Dir(file) {
			out = append(out, planFact{Label: "With the files of", Value: folder, Mono: true})
		}
		return out
	}
	if let, ok := strings.CutPrefix(line, "allowed: "); ok {
		words := strings.Fields(let)
		n := min(3, len(words))
		return []planFact{{Label: "Let through", Value: strings.Join(append([]string{strings.Join(words[:n], " ")}, words[n:]...), ", ")}}
	}
	if at, ok := strings.CutPrefix(line, "your Mac, also at: "); ok {
		return []planFact{{Label: "The Mac's addresses", Value: strings.Join(strings.Fields(at), ", "), Mono: true}}
	}
	return []planFact{{Value: line, Mono: true}}
}

func planLine(s string) string { return uiview.UpperFirst(strings.ReplaceAll(s, "; ", ", ")) }

func readSees(line string) planSees {
	s := planSees{Whole: line, What: line}
	kind, rest, _ := strings.Cut(line, " ")
	mode, rest, _ := strings.Cut(strings.TrimSpace(rest), " ")
	from, rest, ok := strings.Cut(rest, " → ")
	if !ok {
		return s
	}
	at, why, _ := strings.Cut(rest, "   ")
	s.What = planWhat(why)
	s.Access = planWrites
	if mode == "ro" {
		s.Access = planReads
	}
	switch {
	case strings.HasSuffix(why, "hidden"):
		s.Path, s.Access = at, planHidden
	case kind == "volume":
		s.Words = "a Docker volume"
		if mode == "ro" {
			s.Words += ", read-only"
		}
	case kind == "tmpfs":
		s.Words = "an empty folder of its own"
	default:
		s.Path = from
	}
	return s
}

func planWhat(why string) string {
	why = strings.TrimPrefix(strings.TrimSpace(why), "pinned: ")
	for _, cut := range []string{", ", ": ", " ("} {
		why, _, _ = strings.Cut(why, cut)
	}
	if strings.HasPrefix(why, "bento") {
		return why
	}
	return uiview.UpperFirst(why)
}

func planCommandLines(cmd string, width int) string {
	var parts []string
	for _, w := range strings.Fields(cmd) {
		if len(parts) == 0 || strings.HasPrefix(w, "-") {
			parts = append(parts, w)
			continue
		}
		parts[len(parts)-1] += " " + w
	}
	var lines []string
	for _, p := range parts {
		last := len(lines) - 1
		if last >= 0 && len([]rune(lines[last]))+1+len([]rune(p)) <= width {
			lines[last] += " " + p
			continue
		}
		if last >= 0 {
			lines[last] += " \\"
			p = "    " + p
		}
		lines = append(lines, p)
	}
	return strings.Join(lines, "\n")
}
