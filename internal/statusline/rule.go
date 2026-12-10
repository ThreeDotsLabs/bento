package statusline

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/files"
)

func Command(settings []byte) string {
	return commandOf(settings, "statusLine")
}

func FileSuggestionCommand(settings []byte) string {
	return commandOf(settings, "fileSuggestion")
}

func commandOf(settings []byte, key string) string {
	var s map[string]json.RawMessage
	if json.Unmarshal(settings, &s) != nil {
		return ""
	}
	var c struct {
		Type    string `json:"type"`
		Command string `json:"command"`
	}
	if json.Unmarshal(s[key], &c) != nil || c.Type != "command" {
		return ""
	}
	return strings.TrimSpace(c.Command)
}

type Script struct {
	Path, Tilde string
	Rel         string
	Source      string
	Regular     bool
	Never       bool
}

func (s Script) Exists() bool { return s.Source != "" }

var neverNames = []string{".credentials.json", ".claude.json", "history.jsonl"}

var neverFolders = []string{"projects", "sessions"}

type Mac struct {
	FS           files.FS
	Home, Claude string
	TooOpen      func(p string) bool
}

func (m Mac) Read(cmd string) []Script {
	if cmd == "" || m.Home == "" || m.FS == nil {
		return nil
	}
	realClaude, err := m.FS.EvalSymlinks(m.Claude)
	if err != nil {
		realClaude = m.Claude
	}
	var out []Script
	for _, p := range Paths(cmd, m.Home) {
		if slices.ContainsFunc(out, func(s Script) bool { return s.Path == p }) {
			continue
		}
		s := Script{Path: p, Tilde: tilde(m.Home, p), Rel: under(m.Claude, p)}
		s.Never = never(p, s.Rel)
		if real, err := m.FS.EvalSymlinks(p); err == nil {
			s.Source = real
			if st, err := m.FS.Stat(real); err == nil && st.Mode().IsRegular() {
				s.Regular = true
			}
			if never(real, under(realClaude, real)) || never(real, under(m.Claude, real)) || m.TooOpen == nil || m.TooOpen(real) {
				s.Never = true
			}
		}
		out = append(out, s)
	}
	return out
}

func tilde(home, p string) string {
	if p == home {
		return "~"
	}
	if rel := under(home, p); rel != "" {
		return "~/" + rel
	}
	return p
}

func never(p, rel string) bool {
	if slices.Contains(neverNames, filepath.Base(p)) {
		return true
	}
	first, _, _ := strings.Cut(filepath.ToSlash(rel), "/")
	return slices.Contains(neverFolders, first)
}

func under(dir, p string) string {
	if dir == "" {
		return ""
	}
	rel, err := filepath.Rel(filepath.Clean(dir), p)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return ""
	}
	return filepath.ToSlash(rel)
}

type Brought struct {
	Mount  []Script
	Got    []Script
	There  []Script
	Out    *Script
	OutDir string
}

func Pick(scripts []Script, parts, extra []string) Brought {
	var b Brought
	for _, s := range scripts {
		if !s.Exists() {
			continue
		}
		first, _, _ := strings.Cut(s.Rel, "/")
		switch {
		case inAny(extra, s.Path) || inAny(extra, s.Source):
			b.There, b.Got = append(b.There, s), append(b.Got, s)
		case s.Rel != "" && !s.Never && slices.Contains(parts, first):
			b.There, b.Got = append(b.There, s), append(b.Got, s)
		case s.Rel != "" && !s.Never && s.Regular:
			b.Mount, b.Got = append(b.Mount, s), append(b.Got, s)
		case b.Out == nil && (s.Regular || s.Never):
			o := s
			b.Out, b.OutDir = &o, filepath.Dir(s.Tilde)
		}
	}
	return b
}

func (m Mac) Bring(cmd string, parts, extra []string) Brought {
	return Pick(m.Read(cmd), parts, extra)
}

func inAny(dirs []string, p string) bool {
	if p == "" {
		return false
	}
	for _, d := range dirs {
		if d != "" && (filepath.Clean(d) == p || under(d, p) != "") {
			return true
		}
	}
	return false
}

type Facts struct {
	Command           string
	Scripts           []Script
	Suggestion        string
	SuggestionScripts []Script
}

func (m Mac) Facts(settings []byte) Facts {
	f := Facts{Command: Command(settings), Suggestion: FileSuggestionCommand(settings)}
	f.Scripts, f.SuggestionScripts = m.Read(f.Command), m.Read(f.Suggestion)
	return f
}

func Both(line, suggestion string) string {
	switch {
	case line == "":
		return suggestion
	case suggestion == "":
		return line
	}
	return line + "\n" + suggestion
}
