package cmdresult

import (
	"regexp"
	"strings"
)

type Pick struct {
	Rows   []string
	Picked []int
	Line   string
	Rule   string
}

const (
	rowsBefore = 1
	rowsShown  = 5
	lastShown  = 4
)

type rule struct {
	name     string
	tools    []string
	first    *regexp.Regexp
	next     *regexp.Regexp
	nextLast bool
	noise    bool
}

var rules = []rule{
	{name: "go test", tools: []string{"go"}, first: regexp.MustCompile(`^\s*--- FAIL: `), next: regexp.MustCompile(`^\s+\S+_test\.go:\d+: `), nextLast: true},
	{name: "go panic", tools: []string{"go"}, first: regexp.MustCompile(`^panic: `)},
	{name: "go build", tools: []string{"go"}, first: regexp.MustCompile(`^\S+\.go:\d+:\d+: `)},
	{name: "pytest", tools: []string{"pytest", "py.test", "python", "python3", "uv", "poetry", "tox"}, first: regexp.MustCompile(`^(FAILED|ERROR) \S+::`)},
	{name: "pytest assert", tools: []string{"pytest", "py.test", "python", "python3"}, first: regexp.MustCompile(`^E\s+\S`)},
	{name: "jest", tools: []string{"jest"}, first: regexp.MustCompile(`^\s*● `)},
	{name: "vitest", tools: []string{"vitest"}, first: regexp.MustCompile(`^\s*FAIL\s+\S+.* > `), next: regexp.MustCompile(`^\S*(Error|Exception)\b.*:`)},
	{name: "cargo panic", tools: []string{"cargo"}, first: regexp.MustCompile(`^thread '.*' panicked at `), next: regexp.MustCompile(`^\S`)},
	{name: "cargo", tools: []string{"cargo", "rustc"}, first: regexp.MustCompile(`^error(\[E\d+\])?: `), next: regexp.MustCompile(`^\s*--> \S`)},
	{name: "tsc", tools: []string{"tsc"}, first: regexp.MustCompile(`error TS\d+: `)},
	{name: "eslint", tools: []string{"eslint"}, first: regexp.MustCompile(`^\s+\d+:\d+\s+error\s`)},
	{name: "docker", tools: []string{"docker", "docker-compose"}, first: regexp.MustCompile(`^(#\d+ )?ERROR[: ]|^Error response from daemon: |^Error: `)},
	{name: "npm", tools: []string{"npm", "npx"}, first: regexp.MustCompile(`^npm (ERR!|error) \S`)},
	{name: "pnpm", tools: []string{"pnpm"}, first: regexp.MustCompile(`^\s*ERR_PNPM_\S|^\s*ELIFECYCLE\s`), noise: true},
	{name: "make", tools: []string{"make", "gmake"}, first: regexp.MustCompile(`^g?make(\[\d+\])?: \*\*\* `), noise: true},
}

func PickRows(line string, lines []string, failed bool) Pick {
	lines = trimBlankEnd(lines)
	if failed {
		if p, ok := pickByRules(Programs(line), lines); ok {
			return p
		}
	}
	return lastRows(lines)
}

func pickByRules(progs []string, lines []string) (Pick, bool) {
	tried := make([]bool, len(rules))
	try := func(i int) (Pick, bool) {
		tried[i] = true
		return pickWith(rules[i], lines)
	}
	var noise Pick
	var noisy bool
	for _, prog := range progs {
		for i, r := range rules {
			if tried[i] || !has(r.tools, prog) {
				continue
			}
			if p, ok := try(i); ok {
				if !r.noise {
					return p, true
				}
				if !noisy {
					noise, noisy = p, true
				}
			}
		}
	}
	for i, r := range rules {
		if tried[i] {
			continue
		}
		if p, ok := try(i); ok {
			if !r.noise {
				return p, true
			}
			if !noisy {
				noise, noisy = p, true
			}
		}
	}
	return noise, noisy
}

func has(xs []string, x string) bool {
	for _, y := range xs {
		if y == x {
			return true
		}
	}
	return false
}

func pickWith(r rule, lines []string) (Pick, bool) {
	at := -1
	for i, l := range lines {
		if r.first.MatchString(l) {
			at = i
			break
		}
	}
	if at < 0 {
		return Pick{}, false
	}
	picked := []int{at}
	if r.next != nil {
		found := -1
		for j := at + 1; j < len(lines) && j <= at+4; j++ {
			if strings.TrimSpace(lines[j]) == "" && found < 0 {
				continue
			}
			if !r.next.MatchString(lines[j]) {
				break
			}
			found = j
			if !r.nextLast {
				break
			}
		}
		if found >= 0 {
			picked = append(picked, found)
		}
	}
	from := max(0, at-rowsBefore)
	to := min(len(lines), from+rowsShown)
	if last := picked[len(picked)-1]; last >= to {
		to = min(len(lines), last+1)
		from = max(0, to-rowsShown)
	}
	p := Pick{Rows: lines[from:to], Line: strings.TrimSpace(lines[at]), Rule: r.name}
	for _, i := range picked {
		p.Picked = append(p.Picked, i-from)
	}
	return p, true
}

func lastRows(lines []string) Pick {
	from := max(0, len(lines)-lastShown)
	p := Pick{Rows: lines[from:]}
	for i := len(lines) - 1; i >= 0; i-- {
		if t := strings.TrimSpace(lines[i]); t != "" {
			p.Line = t
			break
		}
	}
	return p
}

func trimBlankEnd(lines []string) []string {
	for len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1]) == "" {
		lines = lines[:len(lines)-1]
	}
	for len(lines) > 0 && strings.TrimSpace(lines[0]) == "" {
		lines = lines[1:]
	}
	return lines
}
