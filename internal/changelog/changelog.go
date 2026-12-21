package changelog

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

const (
	New     = "New"
	Changed = "Changed"
	Fixed   = "Fixed"
)

var Kinds = []string{New, Changed, Fixed}

const Highlights = "Highlights"

const MaxHeadline = 80

type Line struct {
	Kind     string   `json:"kind,omitempty"`
	Headline string   `json:"headline"`
	Detail   string   `json:"detail,omitempty"`
	Shot     *Shot    `json:"shot,omitempty"`
	Authors  []string `json:"authors,omitempty"`
	Issues   []int    `json:"issues,omitempty"`
	Version  string   `json:"version,omitempty"`
}

type Shot struct {
	Test string `json:"test"`
	Name string `json:"name"`
}

func (s Shot) String() string { return s.Test + "/" + s.Name }

func (s Shot) File(theme string) string { return "changelog-" + s.Name + "-" + theme + ".png" }

type Release struct {
	Version    string `json:"version"`
	Date       string `json:"date"`
	TLDR       string `json:"tldr"`
	Highlights []Line `json:"highlights,omitempty"`
	New        []Line `json:"new,omitempty"`
	Changed    []Line `json:"changed,omitempty"`
	Fixed      []Line `json:"fixed,omitempty"`
}

func (r Release) Group(kind string) []Line {
	switch kind {
	case New:
		return r.New
	case Changed:
		return r.Changed
	case Fixed:
		return r.Fixed
	}
	return nil
}

func (r *Release) add(group string, l Line) {
	switch group {
	case Highlights:
		r.Highlights = append(r.Highlights, l)
	case New:
		r.New = append(r.New, l)
	case Changed:
		r.Changed = append(r.Changed, l)
	case Fixed:
		r.Fixed = append(r.Fixed, l)
	}
}

func (r Release) Empty() bool {
	return len(r.Highlights)+len(r.New)+len(r.Changed)+len(r.Fixed) == 0
}

var authorsAtEnd = regexp.MustCompile(`\s*\(((?:#[1-9][0-9]*, ?)*)(@[A-Za-z0-9-]+(?:, ?@[A-Za-z0-9-]+)*)\)\s*$`)

func Parse(text string) (Release, error) {
	var r Release
	text = strings.TrimLeft(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	first, rest, _ := strings.Cut(text, "\n")
	const prefix = "tl;dr:"
	if !strings.HasPrefix(strings.ToLower(first), prefix) {
		return r, fmt.Errorf("the first line must be \"tl;dr: <sentence>\", not %q", first)
	}
	r.TLDR = strings.TrimSpace(first[len(prefix):])
	if r.TLDR == "" {
		return r, fmt.Errorf("the tl;dr line is empty")
	}
	group := ""
	seen := map[string]bool{}
	var bullet []string
	closeBullet := func() error {
		if bullet == nil {
			return nil
		}
		l, err := parseBullet(group, bullet)
		bullet = nil
		if err != nil {
			return err
		}
		r.add(group, l)
		return nil
	}
	for _, line := range strings.Split(rest, "\n") {
		trimmed := strings.TrimSpace(line)
		switch {
		case trimmed == "":
			if err := closeBullet(); err != nil {
				return r, err
			}
		case strings.HasPrefix(line, "- "):
			if group == "" {
				return r, fmt.Errorf("a bullet before any group: %q", trimmed)
			}
			if err := closeBullet(); err != nil {
				return r, err
			}
			bullet = []string{trimmed[2:]}
		case strings.HasPrefix(line, "  ") && bullet != nil:
			bullet = append(bullet, trimmed)
		default:
			if err := closeBullet(); err != nil {
				return r, err
			}
			if trimmed != Highlights && !isKind(trimmed) {
				return r, fmt.Errorf("a line that is no group (Highlights, New, Changed, Fixed) and no bullet: %q", trimmed)
			}
			if seen[trimmed] {
				return r, fmt.Errorf("the group %s twice", trimmed)
			}
			if trimmed == Highlights && len(seen) > 0 {
				return r, fmt.Errorf("Highlights must come first, before New, Changed and Fixed")
			}
			if order(trimmed) < order(group) {
				return r, fmt.Errorf("the group %s after %s: the order is Highlights, New, Changed, Fixed", trimmed, group)
			}
			seen[trimmed] = true
			group = trimmed
		}
	}
	if err := closeBullet(); err != nil {
		return r, err
	}
	return r, nil
}

func parseBullet(group string, lines []string) (Line, error) {
	var l Line
	var head, detail []string
	inHead := true
	for _, s := range lines {
		if name, ok := strings.CutPrefix(s, "shot:"); ok && !inHead {
			shot, err := parseShot(strings.TrimSpace(name))
			if err != nil {
				return l, err
			}
			l.Shot = &shot
			continue
		}
		if inHead {
			if m := authorsAtEnd.FindStringSubmatchIndex(s); m != nil {
				head = append(head, s[:m[0]])
				for _, ref := range strings.Split(s[m[2]:m[3]], ",") {
					if n, err := strconv.Atoi(strings.TrimPrefix(strings.TrimSpace(ref), "#")); err == nil {
						l.Issues = append(l.Issues, n)
					}
				}
				for _, h := range strings.Split(s[m[4]:m[5]], ",") {
					l.Authors = append(l.Authors, strings.TrimPrefix(strings.TrimSpace(h), "@"))
				}
				inHead = false
				continue
			}
			head = append(head, s)
			continue
		}
		detail = append(detail, s)
	}
	if inHead {
		return l, fmt.Errorf("a bullet without (@handle) at the end of its headline: %q", strings.Join(lines, " "))
	}
	l.Headline = strings.Join(head, " ")
	l.Detail = strings.Join(detail, " ")
	if group == Highlights {
		kind, headline, ok := strings.Cut(l.Headline, ": ")
		if !ok || !isKind(kind) {
			return l, fmt.Errorf("a highlight must start with its kind (New: , Changed: , Fixed: ): %q", l.Headline)
		}
		l.Kind, l.Headline = kind, headline
		if l.Shot == nil {
			return l, fmt.Errorf("a highlight without a shot: %q", l.Headline)
		}
	}
	if l.Headline == "" {
		return l, fmt.Errorf("a bullet with an empty headline")
	}
	return l, nil
}

func parseShot(s string) (Shot, error) {
	test, name, ok := strings.Cut(s, "/")
	test = strings.TrimPrefix(test, "TestScreenshots_")
	if !ok || test == "" || name == "" || strings.ContainsAny(name, "/ ") || strings.ContainsAny(test, " ") {
		return Shot{}, fmt.Errorf("a shot must be <Test>/<name>, as in LanguageProblems/1106-code-problems: %q", s)
	}
	return Shot{Test: test, Name: strings.TrimSuffix(name, ".png")}, nil
}

func isKind(s string) bool {
	for _, k := range Kinds {
		if s == k {
			return true
		}
	}
	return false
}

func order(group string) int {
	switch group {
	case "":
		return -1
	case Highlights:
		return 0
	case New:
		return 1
	case Changed:
		return 2
	case Fixed:
		return 3
	}
	return 4
}

func (r Release) Long() []string {
	var out []string
	each := func(ls []Line) {
		for _, l := range ls {
			if n := len([]rune(l.Headline)); n > MaxHeadline {
				out = append(out, fmt.Sprintf("%q is %d characters, over %d: put the rest in its detail", l.Headline, n, MaxHeadline))
			}
		}
	}
	each(r.Highlights)
	for _, k := range Kinds {
		each(r.Group(k))
	}
	return out
}

func (r Release) Shots() []Shot {
	var out []Shot
	each := func(ls []Line) {
		for _, l := range ls {
			if l.Shot != nil {
				out = append(out, *l.Shot)
			}
		}
	}
	each(r.Highlights)
	for _, k := range Kinds {
		each(r.Group(k))
	}
	return out
}
