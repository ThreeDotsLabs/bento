package keymap

import (
	"maps"
	"strings"
	"sync"

	"gioui.org/io/key"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

func init() {
	core.PrintKeysWith(printKey)
	core.NameReturnWith(func() string { return KeyWord(key.NameReturn) })
}

var lastPrinted struct {
	mu        sync.Mutex
	set       bool
	platform  Platform
	preset    string
	overrides map[string]string
	keymap    Keymap
}

func printKey(preset string, overrides map[string]string, action string) string {
	l := &lastPrinted
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.set || l.platform != Current() || l.preset != preset || !maps.Equal(l.overrides, overrides) {
		l.set, l.platform, l.preset, l.overrides = true, Current(), preset, maps.Clone(overrides)
		l.keymap = Resolve(preset, overrides)
	}
	if hint := l.keymap.Hint(Action(action)); hint != "" {
		return hint
	}
	if info, ok := Lookup(Action(action)); ok {
		return strings.TrimSuffix(info.Label, "…")
	}
	return ""
}
