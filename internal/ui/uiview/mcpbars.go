package uiview

import (
	"strconv"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

func JoinNonEmpty(sep string, parts ...string) string {
	var out []string
	for _, p := range parts {
		if p != "" {
			out = append(out, p)
		}
	}
	return strings.Join(out, sep)
}

func ReadWords(r core.GitHubRead) string {
	return "Read " + r.Area.Reading() + " of " + r.What
}

func ReadFacts(r core.GitHubRead) string {
	if !r.Seen {
		return ""
	}
	w := "public"
	if r.Private {
		w = "private"
	}
	if r.SameOwner() {
		w += " · same owner as this space"
	}
	return w
}

func LeakWords(r core.GitHubRead) string {
	return "private · could reach a public PR (" + r.Target + ")"
}

func AgoWords(d time.Duration) string {
	switch {
	case d < 10*time.Second:
		return "just now"
	case d < time.Minute:
		return strconv.Itoa(int(d/(10*time.Second))*10) + " s ago"
	case d < time.Hour:
		return strconv.Itoa(int(d/time.Minute)) + " min ago"
	}
	return strconv.Itoa(int(d/time.Hour)) + " h ago"
}
