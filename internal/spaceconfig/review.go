package spaceconfig

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/review"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
)

type ReviewPattern struct {
	Glob    string
	Is      string
	Command string
	Layer   Layer
	Older   bool
}

func (p ReviewPattern) Team() bool { return p.Layer != LayerLocal || p.Older }

type ReviewDisabled struct {
	Glob  string
	Layer Layer
}

type ReviewRule struct {
	Effect string
	Points int
	Layer  Layer
}

type Review struct {
	Patterns []ReviewPattern
	Disabled []ReviewDisabled
	Rules    map[string]ReviewRule
}

type fileReview struct {
	Disabled []string       `toml:"disabled"`
	Pattern  []filePattern  `toml:"pattern"`
	Rules    map[string]any `toml:"rules"`
}

type filePattern struct {
	Glob    string `toml:"glob"`
	Is      string `toml:"is"`
	Command string `toml:"command"`
}

type reviewDoc struct {
	disabled []string
	patterns []filePattern
	rules    map[string]ReviewRule
	older    bool
}

func parseReview(rel string, b []byte, f fileReview) (reviewDoc, error) {
	var d reviewDoc
	fail := func(needle, msg string) error {
		return &FileError{Path: rel, Line: lineOf(b, needle), Msg: msg}
	}
	for _, g := range f.Disabled {
		d.disabled = append(d.disabled, strings.TrimPrefix(strings.TrimSpace(g), "!"))
	}
	for _, p := range f.Pattern {
		g, err := review.ParseGlob(p.Glob)
		if err != nil {
			return d, fail(p.Glob, err.Error())
		}
		is := p.Is
		if g.Always {
			is = string(review.IsAlways)
		}
		if !slices.Contains(review.Kinds, review.Is(is)) {
			return d, fail(p.Glob, fmt.Sprintf("pattern %q: is must be one of generated, vendored, lock, fixture, always-review", p.Glob))
		}
		command := strings.TrimSpace(p.Command)
		if command != "" && is != string(review.IsGenerated) {
			return d, fail(p.Glob, fmt.Sprintf("pattern %q: a command goes with is: generated only", p.Glob))
		}
		d.patterns = append(d.patterns, filePattern{Glob: g.Text, Is: is, Command: command})
	}
	for name, v := range f.Rules {
		if !slices.Contains(review.Rules, review.Rule(name)) {
			return d, fail(name, fmt.Sprintf("unknown rule %q", name))
		}
		var r ReviewRule
		switch v := v.(type) {
		case string:
			r.Effect = v
		case map[string]any:
			for k, x := range v {
				switch k {
				case "effect":
					s, _ := x.(string)
					r.Effect = s
				case "points":
					n, ok := x.(int64)
					if !ok {
						return d, fail(name, fmt.Sprintf("rule %s: points must be a whole number", name))
					}
					r.Points = int(n)
				default:
					return d, fail(name, fmt.Sprintf("rule %s: unknown key %q", name, k))
				}
			}
		default:
			return d, fail(name, fmt.Sprintf("rule %s: write it as \"fold\", \"lower\", \"off\" or { effect = …, points = … }", name))
		}
		if err := checkRule(name, r.Effect, r.Points); err != nil {
			return d, fail(name, err.Error())
		}
		if d.rules == nil {
			d.rules = map[string]ReviewRule{}
		}
		d.rules[name] = r
	}
	return d, nil
}

func checkRule(name, effect string, points int) error {
	if !slices.Contains(review.Rules, review.Rule(name)) {
		return fmt.Errorf("unknown rule %q", name)
	}
	if !slices.Contains(review.Effects, review.Effect(effect)) {
		return fmt.Errorf("rule %s: effect must be fold, lower or off", name)
	}
	if points > 0 || points < review.MinPoints {
		return fmt.Errorf("rule %s: points must be between %d and 0", name, review.MinPoints)
	}
	return nil
}

func lineOf(b []byte, needle string) int {
	if needle == "" {
		return 0
	}
	for i, l := range splitLines(string(b)) {
		if strings.Contains(l, needle) {
			return i + 1
		}
	}
	return 0
}

func (r *Review) merge(d reviewDoc, layer Layer) {
	for _, p := range d.patterns {
		r.Patterns = append(r.Patterns, ReviewPattern{Glob: p.Glob, Is: p.Is, Command: p.Command, Layer: layer, Older: d.older})
	}
	for _, g := range d.disabled {
		i := slices.IndexFunc(r.Disabled, func(x ReviewDisabled) bool { return x.Glob == g })
		if i >= 0 {
			r.Disabled[i].Layer = layer
			continue
		}
		r.Disabled = append(r.Disabled, ReviewDisabled{Glob: g, Layer: layer})
	}
	for name, rule := range d.rules {
		if r.Rules == nil {
			r.Rules = map[string]ReviewRule{}
		}
		rule.Layer = layer
		r.Rules[name] = rule
	}
}

func (d reviewDoc) render() string {
	var parts []string
	if len(d.disabled) > 0 {
		q := make([]string, len(d.disabled))
		for i, g := range d.disabled {
			q[i] = quote(g)
		}
		parts = append(parts, "[review]\ndisabled = ["+strings.Join(q, ", ")+"]\n")
	}
	for _, p := range d.patterns {
		pattern := "[[review.pattern]]\nglob = " + quote(p.Glob) + "\nis = " + quote(p.Is) + "\n"
		if p.Command != "" {
			pattern += "command = " + quote(p.Command) + "\n"
		}
		parts = append(parts, pattern)
	}
	if len(d.rules) > 0 {
		var b strings.Builder
		b.WriteString("[review.rules]\n")
		for _, rule := range review.Rules {
			r, ok := d.rules[string(rule)]
			if !ok {
				continue
			}
			if r.Points != 0 {
				fmt.Fprintf(&b, "%s = { effect = %s, points = %d }\n", rule, quote(r.Effect), r.Points)
			} else {
				fmt.Fprintf(&b, "%s = %s\n", rule, quote(r.Effect))
			}
		}
		parts = append(parts, b.String())
	}
	return strings.Join(parts, "\n")
}

func AddReviewPattern(fsys files.FS, root string, layer Layer, glob, is string) error {
	g, err := review.ParseGlob(glob)
	if err != nil {
		return err
	}
	if g.Always {
		is = string(review.IsAlways)
	}
	if !slices.Contains(review.Kinds, review.Is(is)) {
		return fmt.Errorf("unknown kind %q", is)
	}
	return editReview(fsys, root, layer, func(d *reviewDoc) {
		for i, p := range d.patterns {
			if p.Glob == g.Text {
				d.patterns[i].Is = is
				if is != string(review.IsGenerated) {
					d.patterns[i].Command = ""
				}
				return
			}
		}
		d.patterns = append(d.patterns, filePattern{Glob: g.Text, Is: is})
	})
}

func AddGeneratedPattern(fsys files.FS, root string, layer Layer, glob, command string) error {
	g, err := review.ParseGlob(glob)
	if err != nil {
		return err
	}
	if g.Always {
		return errors.New("an exception (!) is reviewed: it has no command")
	}
	command = strings.TrimSpace(command)
	return editReview(fsys, root, layer, func(d *reviewDoc) {
		for i, p := range d.patterns {
			if p.Glob == g.Text {
				d.patterns[i].Is, d.patterns[i].Command = string(review.IsGenerated), command
				return
			}
		}
		d.patterns = append(d.patterns, filePattern{Glob: g.Text, Is: string(review.IsGenerated), Command: command})
	})
}

func RemoveReviewPattern(fsys files.FS, root string, layer Layer, glob string) error {
	glob = strings.TrimPrefix(strings.TrimSpace(glob), "!")
	return editReview(fsys, root, layer, func(d *reviewDoc) {
		d.patterns = slices.DeleteFunc(d.patterns, func(p filePattern) bool { return p.Glob == glob })
	})
}

func SetReviewDisabled(fsys files.FS, root string, layer Layer, glob string, disabled bool) error {
	glob = strings.TrimPrefix(strings.TrimSpace(glob), "!")
	if glob == "" {
		return errors.New("empty pattern")
	}
	return editReview(fsys, root, layer, func(d *reviewDoc) {
		d.disabled = slices.DeleteFunc(d.disabled, func(g string) bool { return g == glob })
		if disabled {
			d.disabled = append(d.disabled, glob)
		}
	})
}

func SetReviewRule(fsys files.FS, root string, layer Layer, rule, effect string, points int) error {
	if effect != "" {
		if err := checkRule(rule, effect, points); err != nil {
			return err
		}
	}
	return editReview(fsys, root, layer, func(d *reviewDoc) {
		if effect == "" {
			delete(d.rules, rule)
			return
		}
		if d.rules == nil {
			d.rules = map[string]ReviewRule{}
		}
		if effect != string(review.EffectLower) {
			points = 0
		}
		d.rules[rule] = ReviewRule{Effect: effect, Points: points}
	})
}

func yamlLayer(layer Layer) (spacefile.Layer, error) {
	switch layer {
	case LayerShared:
		return spacefile.Project, nil
	case LayerLocal:
		return spacefile.Mine, nil
	}
	return 0, errors.New("review patterns are saved for the project or only me")
}

func readReview(fsys files.FS, root string, layer Layer, rel string, b []byte, f fileReview, inUse bool) (reviewDoc, error) {
	y, err := yamlLayer(layer)
	if err != nil {
		return reviewDoc{}, err
	}
	var yb []byte
	err = os.ErrNotExist
	if path := spacefile.LayerPath(fsys, root, y); path != "" {
		yb, err = spacefile.ReadIn(fsys, root, path)
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return reviewDoc{}, &FileError{Path: y.Rel(), Msg: err.Error()}
	}
	if err == nil {
		if inUse && y == spacefile.Project {
			yb, _ = spacefile.InUseText(root, yb)
		}
		c, err := spacefile.Parse(y.Rel(), yb)
		if err != nil {
			return reviewDoc{}, err
		}
		if c.Review.Set {
			return parseReview(y.Rel(), yb, fromYAML(c.Review))
		}
	}
	d, err := parseReview(rel, b, f)
	d.older = true
	return d, err
}

func fromYAML(r spacefile.Review) fileReview {
	var f fileReview
	for _, d := range r.Disabled {
		f.Disabled = append(f.Disabled, d.Glob)
	}
	for _, p := range r.Patterns {
		f.Pattern = append(f.Pattern, filePattern{Glob: p.Glob, Is: p.Is, Command: p.Command})
	}
	for _, rule := range r.Rules {
		if f.Rules == nil {
			f.Rules = map[string]any{}
		}
		if rule.Points != 0 {
			f.Rules[rule.Name] = map[string]any{"effect": rule.Effect, "points": int64(rule.Points)}
		} else {
			f.Rules[rule.Name] = rule.Effect
		}
	}
	return f
}

func (d reviewDoc) yamlTexts() map[string]string {
	out := map[string]string{"review.disabled": "", "review.patterns": ""}
	text := func(n *yaml.Node) string {
		b, err := yaml.Marshal(n)
		if err != nil {
			return ""
		}
		return string(b)
	}
	str := func(s string) *yaml.Node { return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: s} }
	if len(d.disabled) > 0 {
		n := &yaml.Node{Kind: yaml.SequenceNode, Style: yaml.FlowStyle}
		for _, g := range d.disabled {
			n.Content = append(n.Content, str(g))
		}
		out["review.disabled"] = text(n)
	}
	if len(d.patterns) > 0 {
		n := &yaml.Node{Kind: yaml.SequenceNode}
		for _, p := range d.patterns {
			pair := []*yaml.Node{str("glob"), str(p.Glob), str("is"), str(p.Is)}
			if p.Command != "" {
				pair = append(pair, str("command"), str(p.Command))
			}
			n.Content = append(n.Content, &yaml.Node{Kind: yaml.MappingNode, Style: yaml.FlowStyle, Content: pair})
		}
		out["review.patterns"] = text(n)
	}
	for _, rule := range review.Rules {
		key := "review.rules." + string(rule)
		r, ok := d.rules[string(rule)]
		switch {
		case !ok:
			out[key] = ""
		case r.Points != 0:
			out[key] = fmt.Sprintf("{effect: %s, points: %d}", r.Effect, r.Points)
		default:
			out[key] = text(str(r.Effect))
		}
	}
	return out
}

func editReview(fsys files.FS, root string, layer Layer, change func(*reviewDoc)) error {
	y, err := yamlLayer(layer)
	if err != nil {
		return err
	}
	name := LocalFile
	if layer == LayerShared {
		name = SharedFile
	}
	rel := filepath.Join(Dir, name)
	path := filepath.Join(root, rel)
	b, err := spacefile.ReadIn(fsys, root, path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return &FileError{Path: rel, Msg: err.Error()}
	}
	doc, err := readDoc(fsys, root, name)
	if err != nil {
		return err
	}
	d, err := readReview(fsys, root, layer, rel, b, doc.Review, false)
	if err != nil {
		return err
	}
	before := d.yamlTexts()
	change(&d)
	after := d.yamlTexts()
	yb, _ := spacefile.ReadLayer(fsys, root, y)
	have := spacefile.Lookup(yb, "review.*")
	maps.Copy(have, spacefile.Lookup(yb, "review.rules.*"))
	keys := slices.Sorted(maps.Keys(after))
	for _, k := range keys {
		cur, set := have[k]
		if !set && after[k] == "" || set && after[k] != "" && spacefile.SameValue(cur.Text, after[k]) {
			continue
		}
		w := fsys
		fromTOML := before[k] != "" && !(set && spacefile.SameValue(cur.Text, before[k]))
		if fromTOML {
			w = spacefile.Carried(fsys)
		}
		if err := spacefile.SetValue(w, root, y, k, after[k]); err != nil {
			return err
		}
	}
	src := string(b)
	out := replaceReview(src, "")
	if out == src {
		return nil
	}
	if strings.TrimSpace(out) == "" {
		if err := spacefile.RemoveIn(fsys, root, path); err != nil {
			return &FileError{Path: rel, Msg: err.Error()}
		}
		return nil
	}
	if err := spacefile.ReplaceIn(fsys, root, path, []byte(out)); err != nil {
		return &FileError{Path: rel, Msg: err.Error()}
	}
	return nil
}

func replaceReview(src, block string) string {
	lines := splitLines(src)
	var out, section []string
	at := -1
	inReview := false
	leave := func() {
		i := len(section)
		for i > 0 && isCommentOrBlank(section[i-1]) {
			i--
		}
		for i < len(section) && strings.TrimSpace(section[i]) == "" {
			i++
		}
		out = append(out, section[i:]...)
		section = nil
	}
	for _, l := range lines {
		if name, ok := header(l); ok {
			review := name == "review" || strings.HasPrefix(name, "review.")
			if inReview && !review {
				leave()
			}
			inReview = review
			if inReview && at < 0 {
				at = len(out)
			}
		}
		if inReview {
			section = append(section, l)
		} else {
			out = append(out, l)
		}
	}
	if inReview {
		leave()
	}
	if block == "" {
		return strings.Join(out, "\n")
	}
	if at < 0 {
		s := strings.Join(out, "\n")
		switch {
		case strings.TrimSpace(s) == "":
			return block
		case !strings.HasSuffix(s, "\n"):
			s += "\n"
		}
		if !strings.HasSuffix(s, "\n\n") {
			s += "\n"
		}
		return s + block
	}
	blockLines := splitLines(block)
	if at == len(out) {
		return strings.Join(append(out, blockLines...), "\n")
	}
	return strings.Join(slices.Insert(out, at, blockLines...), "\n")
}

func isCommentOrBlank(l string) bool {
	t := strings.TrimSpace(l)
	return t == "" || strings.HasPrefix(t, "#")
}
