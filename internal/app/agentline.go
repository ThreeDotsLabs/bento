package app

import (
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/localcmd"
)

const saidLineMax = 90

func (a *App) readVerdict(now time.Time, message string) (verdict, line string) {
	line = saidLine(message)
	if a.State.Sidebar.AgentsHideSaid || strings.TrimSpace(message) == "" {
		return "", line
	}
	if a.verdicts == nil {
		r, err := localcmd.NewVerdictReader()
		if err != nil {
			a.PerfEvent(now, "last messages are not read", err.Error())
			return "", line
		}
		a.verdicts = r
	}
	kind, sure := a.verdicts.Read(message)
	if sure < a.verdicts.Sure(kind) {
		return "", line
	}
	if kind == localcmd.VerdictAsks {
		if q := questionLine(message); q != "" {
			line = q
		}
	}
	return kind, line
}

func saidLine(message string) string {
	for _, l := range plainLines(message) {
		return cut(l)
	}
	return ""
}

func questionLine(message string) string {
	lines := plainLines(message)
	for i := len(lines) - 1; i >= 0; i-- {
		l := lines[i]
		q := strings.LastIndex(l, "?")
		if q < 0 {
			continue
		}
		l = l[:q+1]
		if s := strings.LastIndexAny(l[:q], ".!"); s >= 0 && s+1 < q {
			l = strings.TrimSpace(l[s+1:])
		}
		return cut(l)
	}
	return ""
}

func plainLines(message string) []string {
	var out []string
	for _, l := range strings.Split(message, "\n") {
		l = strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(l), "#>-*• "))
		l = strings.TrimSpace(strings.NewReplacer("**", "", "`", "").Replace(l))
		if l != "" {
			out = append(out, l)
		}
	}
	return out
}

func cut(l string) string {
	if r := []rune(l); len(r) > saidLineMax {
		return strings.TrimSpace(string(r[:saidLineMax-1])) + "…"
	}
	return l
}
