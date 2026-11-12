package review

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"sync"
)

type Glob struct {
	Text   string
	Always bool
	re     *regexp.Regexp
}

var parsed = struct {
	sync.Mutex
	m map[string]Glob
}{m: map[string]Glob{}}

const parsedMax = 4096

func ParseGlob(text string) (Glob, error) {
	parsed.Lock()
	g, ok := parsed.m[text]
	parsed.Unlock()
	if ok {
		return g, nil
	}
	g, err := parseGlob(text)
	if err != nil {
		return Glob{}, err
	}
	parsed.Lock()
	if len(parsed.m) >= parsedMax {
		clear(parsed.m)
	}
	parsed.m[text] = g
	parsed.Unlock()
	return g, nil
}

func parseGlob(text string) (Glob, error) {
	text = strings.TrimSpace(text)
	g := Glob{}
	if rest, ok := strings.CutPrefix(text, "!"); ok {
		g.Always, text = true, strings.TrimSpace(rest)
	}
	g.Text = text
	body := strings.TrimPrefix(text, "/")
	dir := strings.HasSuffix(body, "/")
	body = strings.TrimSuffix(body, "/")
	if body == "" {
		return Glob{}, errors.New("empty pattern")
	}
	anchored := strings.Contains(strings.TrimSuffix(text, "/"), "/")
	if !anchored {
		body = "**/" + body
	}
	if dir {
		body += "/**"
	}
	expr, err := globRegexp(body)
	if err != nil {
		return Glob{}, fmt.Errorf("pattern %q: %w", text, err)
	}
	g.re, err = regexp.Compile("^" + expr + "$")
	if err != nil {
		return Glob{}, fmt.Errorf("pattern %q: %w", text, err)
	}
	return g, nil
}

func MustGlob(text string) Glob {
	g, err := ParseGlob(text)
	if err != nil {
		panic(err)
	}
	return g
}

func (g Glob) Match(p string) bool {
	return g.re != nil && g.re.MatchString(p)
}

func (g Glob) String() string {
	if g.Always {
		return "!" + g.Text
	}
	return g.Text
}

func globRegexp(glob string) (string, error) {
	var b strings.Builder
	for i := 0; i < len(glob); i++ {
		c := glob[i]
		switch {
		case strings.HasPrefix(glob[i:], "**/"):
			b.WriteString("(?:.*/)?")
			i += 2
		case strings.HasPrefix(glob[i:], "**"):
			b.WriteString(".*")
			i++
		case c == '*':
			b.WriteString("[^/]*")
		case c == '?':
			b.WriteString("[^/]")
		case c == '[':
			end := strings.IndexByte(glob[i+1:], ']')
			if end < 0 {
				return "", errors.New("unclosed [")
			}
			class := glob[i+1 : i+1+end]
			if rest, ok := strings.CutPrefix(class, "!"); ok {
				class = "^" + rest
			}
			if class == "" || class == "^" {
				return "", errors.New("empty []")
			}
			b.WriteString("[" + strings.ReplaceAll(class, `\`, `\\`) + "]")
			i += end + 1
		default:
			b.WriteString(regexp.QuoteMeta(string(c)))
		}
	}
	return b.String(), nil
}
