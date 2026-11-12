package sandbox

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

var freshValueRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._+:@/-]{0,127}$`)

func FreshValue(out string) (string, error) {
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if !freshValueRe.MatchString(line) {
			return "", fmt.Errorf("the check printed something that isn't a version: %q", short(line))
		}
		return line, nil
	}
	return "", errors.New("the check printed nothing")
}

func FreshPeriod(every string) time.Duration {
	if every == "" {
		return 6 * time.Hour
	}
	d, err := time.ParseDuration(every)
	if err != nil || d < 0 {
		return 6 * time.Hour
	}
	return d
}

func short(s string) string {
	if len(s) > 60 {
		return s[:60] + "…"
	}
	return s
}

func FreshLines(fresh []core.ImageFresh) string {
	var lines []string
	for _, f := range fresh {
		lines = append(lines, f.Arg+"="+f.Run)
	}
	return strings.Join(lines, "\n")
}

func ParseFreshLines(text string, was []core.ImageFresh) []core.ImageFresh {
	var out []core.ImageFresh
	for _, line := range strings.Split(text, "\n") {
		arg, run, ok := strings.Cut(strings.TrimSpace(line), "=")
		arg, run = strings.TrimSpace(arg), strings.TrimSpace(run)
		if !ok || arg == "" || run == "" {
			continue
		}
		f := core.ImageFresh{Arg: arg, Run: run}
		for _, w := range was {
			if w.Arg == arg {
				f.Every = w.Every
				break
			}
		}
		out = append(out, f)
	}
	return out
}

func FreshArgs(fresh []core.ImageFresh) string {
	var names []string
	for _, f := range fresh {
		if f.Arg != "" {
			names = append(names, f.Arg)
		}
	}
	return strings.Join(names, ", ")
}
