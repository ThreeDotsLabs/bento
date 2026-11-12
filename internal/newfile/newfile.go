package newfile

import (
	"errors"
	"path"
	"regexp"
	"sort"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/editor/highlight"
)

type Kind struct {
	Ext   string
	Label string
	Tier  int
	Count int
}

const (
	Here = iota + 1
	Near
	Repo
)

const MaxKinds = 8

const plain = "Plain text"

var (
	names    = map[string]string{".txt": "Text", ".sql": "SQL", ".h": "C Header", ".tmpl": "Template", ".svg": "SVG"}
	notKinds = map[string]bool{".mod": true}
)

func language(ext string) string {
	if notKinds[ext] {
		return ""
	}
	if n, ok := names[ext]; ok {
		return n
	}
	if n := highlight.Language("x" + ext); n != plain {
		return n
	}
	return ""
}

func extOf(p string) string {
	base := path.Base(p)
	ext := path.Ext(base)
	if ext == "" || ext == base || ext == "." {
		return ""
	}
	return ext
}

func tierOf(d, dir string) int {
	switch {
	case d == dir:
		return Here
	case dir == "" || strings.HasPrefix(d, dir+"/"):
		return Near
	}
	parent := parentOf(dir)
	if d == parent || parentOf(d) == parent {
		return Near
	}
	return Repo
}

func parentOf(dir string) string {
	if i := strings.LastIndexByte(dir, '/'); i >= 0 {
		return dir[:i]
	}
	return ""
}

func Kinds(paths []string, dir string) []Kind {
	type tally struct {
		tiers [Repo + 1]int
		total int
	}
	found := map[string]*tally{}
	for _, p := range paths {
		ext := extOf(p)
		if ext == "" {
			continue
		}
		t := found[ext]
		if t == nil {
			t = &tally{}
			found[ext] = t
		}
		d := ""
		if i := strings.LastIndexByte(p, '/'); i >= 0 {
			d = p[:i]
		}
		t.tiers[tierOf(d, dir)]++
		t.total++
	}
	totals := map[string]int{}
	var kinds []Kind
	for ext, t := range found {
		lang := language(ext)
		if lang == "" {
			continue
		}
		k := Kind{Ext: ext, Label: lang + " File"}
		for tier := Here; tier <= Repo; tier++ {
			if t.tiers[tier] > 0 {
				k.Tier, k.Count = tier, t.tiers[tier]
				break
			}
		}
		totals[ext] = t.total
		kinds = append(kinds, k)
	}
	sort.Slice(kinds, func(i, j int) bool {
		a, b := kinds[i], kinds[j]
		switch {
		case a.Tier != b.Tier:
			return a.Tier < b.Tier
		case a.Count != b.Count:
			return a.Count > b.Count
		case totals[a.Ext] != totals[b.Ext]:
			return totals[a.Ext] > totals[b.Ext]
		}
		return a.Ext < b.Ext
	})
	if len(kinds) > MaxKinds {
		kinds = kinds[:MaxKinds]
	}
	seen := map[string]int{}
	for _, k := range kinds {
		seen[k.Label]++
	}
	for i, k := range kinds {
		if seen[k.Label] > 1 {
			kinds[i].Label = k.Label + " (" + k.Ext + ")"
		}
	}
	return kinds
}

func Extensions(paths []string) []string {
	count := map[string]int{}
	for _, p := range paths {
		if ext := extOf(p); ext != "" {
			count[ext]++
		}
	}
	exts := make([]string, 0, len(count))
	for ext := range count {
		if language(ext) != "" {
			exts = append(exts, ext)
		}
	}
	sort.Slice(exts, func(i, j int) bool {
		if count[exts[i]] != count[exts[j]] {
			return count[exts[i]] > count[exts[j]]
		}
		return exts[i] < exts[j]
	})
	return exts
}

var Common = []string{".go", ".md", ".json", ".yaml", ".yml", ".toml", ".sh", ".txt", ".ts", ".tsx", ".js", ".py", ".sql", ".proto", ".html", ".css", ".rs", ".xml"}

func Complete(typed string, exts []string) string {
	base := typed[strings.LastIndexByte(typed, '/')+1:]
	i := strings.LastIndexByte(base, '.')
	if i <= 0 || i == len(base)-1 {
		return ""
	}
	part := base[i:]
	for _, ext := range exts {
		if len(ext) > len(part) && strings.HasPrefix(ext, part) {
			return ext[len(part):]
		}
	}
	return ""
}

type Request struct {
	Dir   string
	Typed string
	Ext   string
	Test  bool
	IsDir bool
}

var (
	ErrEmpty   = errors.New("no name")
	ErrOutside = errors.New("A new file must stay inside the worktree")
	ErrNoName  = errors.New("A file needs a name after the last /")
)

func (r Request) Path() (string, error) {
	t := strings.TrimSpace(r.Typed)
	if r.IsDir {
		t = strings.TrimRight(t, "/")
	}
	switch {
	case t == "":
		return "", ErrEmpty
	case strings.HasPrefix(t, "/"):
		return "", ErrOutside
	case strings.HasSuffix(t, "/"):
		return "", ErrNoName
	}
	if r.Ext != "" && !r.IsDir {
		t = strings.TrimSuffix(t, r.Ext)
		if r.Test {
			t = strings.TrimSuffix(t, "_test") + "_test"
		}
		if strings.HasSuffix(t, "/") || t == "" {
			return "", ErrNoName
		}
		t += r.Ext
	}
	p := path.Join(r.Dir, t)
	switch {
	case p == "." || p == "":
		return "", ErrEmpty
	case p == ".." || strings.HasPrefix(p, "../"):
		return "", ErrOutside
	}
	return p, nil
}

type Template struct {
	ID     string
	Label  string
	Detail string
}

const (
	GoTest = "go-test"
	GoMain = "go-main"
)

func Templates(ext string) []Template {
	if ext != ".go" {
		return nil
	}
	return []Template{
		{ID: "", Label: "Empty file", Detail: "package line"},
		{ID: GoTest, Label: "Test file", Detail: "_test.go"},
		{ID: GoMain, Label: "Simple application", Detail: "package main"},
	}
}

func Content(p, template, pkg string) string {
	switch {
	case path.Ext(p) != ".go":
		return ""
	case template == GoMain:
		return "package main\n\nfunc main() {\n}\n"
	}
	return "package " + pkg + "\n"
}

var packageLine = regexp.MustCompile(`(?m)^package[ \t]+([\p{L}_][\p{L}\p{N}_]*)`)

func GoPackage(src string) string {
	if m := packageLine.FindStringSubmatch(src); m != nil {
		return m[1]
	}
	return ""
}

func PackageOfDir(dir string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(path.Base(dir)) {
		switch {
		case r >= 'a' && r <= 'z', r == '_', r >= '0' && r <= '9' && b.Len() > 0:
			b.WriteRune(r)
		}
	}
	if b.Len() == 0 {
		return "main"
	}
	return b.String()
}
