package notify

import (
	"fmt"
	"slices"
	"strings"
	"time"
)

const GroupWindow = time.Second

const (
	GroupLines  = 3
	GroupCounts = 3
)

type Count struct{ One, Many, On string }

type Part struct {
	Key          string
	Asks         bool
	Count        Count
	Space        string
	Name, Detail string
	Plain        bool
}

func Join(parts []Part, p Part) []Part {
	if i := slices.IndexFunc(parts, func(q Part) bool { return q.Key == p.Key }); i >= 0 {
		parts = slices.Clone(parts)
		parts[i] = p
		return parts
	}
	return append(slices.Clone(parts), p)
}

func Ordered(parts []Part) []Part {
	out := slices.Clone(parts)
	slices.SortStableFunc(out, func(a, b Part) int {
		switch {
		case a.Asks == b.Asks:
			return 0
		case a.Asks:
			return -1
		}
		return 1
	})
	return out
}

func GroupWords(parts []Part) (title, subtitle, body string) {
	ordered := Ordered(parts)
	type counted struct {
		c Count
		n int
	}
	var counts []counted
	var spaces []string
	for _, p := range ordered {
		if i := slices.IndexFunc(counts, func(c counted) bool { return c.c == p.Count }); i >= 0 {
			counts[i].n++
		} else {
			counts = append(counts, counted{c: p.Count, n: 1})
		}
		if p.Space != "" && !slices.Contains(spaces, p.Space) {
			spaces = append(spaces, p.Space)
		}
	}
	if len(counts) == 1 && counts[0].c.On != "" {
		title = fmt.Sprintf("%s on %d %s", upperFirst(counts[0].c.One), counts[0].n, counts[0].c.On)
	} else {
		var said []string
		rest := 0
		for i, c := range counts {
			if i >= GroupCounts {
				rest += c.n
				continue
			}
			word := c.c.Many
			if c.n == 1 {
				word = c.c.One
			}
			said = append(said, fmt.Sprintf("%d %s", c.n, word))
		}
		if rest > 0 {
			said = append(said, fmt.Sprintf("+%d more", rest))
		}
		title = strings.Join(said, " · ")
	}
	subtitle = strings.Join(spaces, ", ")
	var lines []string
	for i, p := range ordered {
		if i == GroupLines {
			lines = append(lines, fmt.Sprintf("+%d more", len(ordered)-GroupLines))
			break
		}
		line := p.Name
		if p.Detail != "" && !(p.Plain && len(counts) == 1) {
			if line != "" {
				line += ": "
			}
			line += p.Detail
		}
		if len(spaces) > 1 && p.Space != "" {
			line = p.Space + " " + line
		}
		lines = append(lines, line)
	}
	return title, subtitle, strings.Join(lines, "\n")
}

func GroupToast(id string, parts []Part) Toast {
	title, subtitle, body := GroupWords(parts)
	return Toast{ID: id, Title: title, Subtitle: subtitle, Body: body}
}

func upperFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

type Replacer interface {
	Replaces() bool
}

func Replaces(t Toaster) bool {
	r, ok := t.(Replacer)
	return ok && r.Replaces()
}

type Withdrawer interface {
	Withdraw(id string)
}
