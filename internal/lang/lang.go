package lang

import (
	"path"
	"path/filepath"
	"strings"
	"sync"

	"github.com/ThreeDotsLabs/bento/internal/lang/docs"
	"github.com/ThreeDotsLabs/bento/internal/lang/server"
)

type (
	ServerAdapter = server.Adapter
	Env           = server.Env
	Binary        = server.Binary
	Capabilities  = server.Capabilities
	Needs         = server.Needs
)

var ErrNotFound = server.ErrNotFound

var regMu sync.RWMutex

type Language struct {
	ID           string
	Name         string
	Extensions   []string
	Filenames    []string
	LineComment  string
	BlockComment [2]string
	Server       ServerAdapter
	Group        string
	ServerOff    bool
	ServerOffWhy string
}

func (l Language) HasServer() bool { return l.Server != nil }

func ForPath(p string) Language {
	regMu.RLock()
	defer regMu.RUnlock()
	base := filepath.Base(p)
	for _, l := range languages {
		for _, f := range l.Filenames {
			if f == base {
				return l
			}
		}
	}
	for _, l := range languages {
		for _, f := range l.Filenames {
			if strings.ContainsAny(f, "*?[") {
				if ok, _ := path.Match(f, base); ok {
					return l
				}
			}
		}
	}
	ext := strings.ToLower(filepath.Ext(base))
	if ext != "" {
		for _, l := range languages {
			for _, e := range l.Extensions {
				if e == ext {
					return l
				}
			}
		}
	}
	return Plain
}

func ByID(id string) (Language, bool) {
	regMu.RLock()
	defer regMu.RUnlock()
	for _, l := range languages {
		if l.ID == id {
			return l, true
		}
	}
	return Language{}, false
}

func ServerGroup(l Language) string {
	if l.Server == nil {
		return ""
	}
	return Head(l).ID
}

func Head(l Language) Language {
	if l.Server == nil {
		return l
	}
	regMu.RLock()
	defer regMu.RUnlock()
	for _, x := range languages {
		if x.Server != nil && x.Server.Name() == l.Server.Name() {
			return x
		}
	}
	return l
}

func GroupName(l Language) string {
	h := Head(l)
	if h.Group != "" {
		return h.Group
	}
	return h.Name
}

func OffByDefault(l Language) bool { return Head(l).ServerOff }

func ServerOn(servers map[string]string, l Language) bool {
	switch servers[ServerGroup(l)] {
	case "off":
		return false
	case "on":
		return true
	}
	return !OffByDefault(l)
}

func SetServerOn(servers map[string]string, l Language, on bool) map[string]string {
	out := map[string]string{}
	for k, v := range servers {
		out[k] = v
	}
	group := ServerGroup(l)
	delete(out, group)
	if on == OffByDefault(l) {
		out[group] = map[bool]string{true: "on", false: "off"}[on]
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func SamplePath(l Language) string {
	if len(l.Extensions) > 0 {
		return "settings" + l.Extensions[0]
	}
	if len(l.Filenames) > 0 {
		return "settings/" + l.Filenames[0]
	}
	return "settings"
}

func PinnedOf(a ServerAdapter) string {
	if p, ok := a.(server.Pinner); ok {
		return p.Pinned()
	}
	return ""
}

func FormatterOf(a ServerAdapter) (string, bool) {
	if f, ok := a.(server.Formatter); ok {
		return f.Formatter(), true
	}
	return "", false
}

func ReadDocs(a ServerAdapter, text string, plain bool) docs.Docs {
	switch r, ok := a.(server.DocsReader); {
	case plain:
		return docs.Docs{Read: true, Text: text}
	case ok:
		d := r.ReadDocs(text)
		d.Read = true
		return d
	}
	return docs.Fallback(text)
}

func FormatterNoteOf(a ServerAdapter) string {
	if f, ok := a.(server.FormatterNoter); ok {
		return f.FormatterNote()
	}
	return ""
}

func TitleOf(a ServerAdapter) string {
	if p, ok := a.(server.Titler); ok {
		return p.Title()
	}
	return a.Name()
}

func InstallNoteOf(a ServerAdapter) string {
	if p, ok := a.(server.InstallNoter); ok {
		return p.InstallNote()
	}
	return ""
}

func ServerGroups() []Language {
	regMu.RLock()
	defer regMu.RUnlock()
	var out []Language
	seen := map[string]bool{}
	for _, l := range languages {
		if l.Server == nil || seen[l.Server.Name()] {
			continue
		}
		seen[l.Server.Name()] = true
		out = append(out, l)
	}
	return out
}

func All() []Language {
	regMu.RLock()
	defer regMu.RUnlock()
	return append([]Language(nil), languages...)
}

func RegisterForTest(l Language) func() {
	regMu.Lock()
	languages = append(languages, l)
	regMu.Unlock()
	return func() {
		regMu.Lock()
		defer regMu.Unlock()
		out := make([]Language, 0, len(languages))
		for _, x := range languages {
			if x.ID != l.ID {
				out = append(out, x)
			}
		}
		languages = out
	}
}
