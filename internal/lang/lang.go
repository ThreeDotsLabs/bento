package lang

import (
	"path"
	"path/filepath"
	"strings"
	"sync"

	"github.com/ThreeDotsLabs/bento/internal/lang/server"
)

type (
	ServerAdapter = server.Adapter
	Env           = server.Env
	Binary        = server.Binary
	Capabilities  = server.Capabilities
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
	regMu.RLock()
	defer regMu.RUnlock()
	for _, x := range languages {
		if x.Server != nil && x.Server.Name() == l.Server.Name() {
			return x.ID
		}
	}
	return l.ID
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
