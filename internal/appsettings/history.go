package appsettings

import (
	"maps"
	"reflect"
	"slices"
	"strings"
	"sync"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
)

func Values(s *core.State) map[string]string {
	out := make(map[string]string, len(Rows))
	for _, r := range Rows {
		if r.each != nil {
			for k, v := range r.each(s) {
				out[k] = v
			}
			continue
		}
		out[r.Key] = r.get(s, r.Key)
	}
	return out
}

func Cleared(s *core.State, key string) (string, bool) {
	r, ok := Find(key)
	if !ok || r.Key != codeHostKindKey {
		return "", false
	}
	return r.get(s, key), true
}

func Writes(cmd core.Command) bool {
	return writes()[reflect.TypeOf(cmd)]
}

var writes = sync.OnceValue(func() map[reflect.Type]bool {
	out := map[reflect.Type]bool{}
	for _, c := range slices.Concat(usageWrites, accountWrites, remEnvWrites, codeHostWrites) {
		out[reflect.TypeOf(c)] = true
	}
	for _, r := range Rows {
		key := r.Key
		values := r.Values()
		if r.Type == Shortcut {
			key = strings.Replace(key, "*", string(keymap.Actions[0].ID), 1)
			values = append(values, "default", "cmd+shift+t")
		}
		s := core.NewState()
		if r.each != nil && r.Type != Shortcut {
			if keys := slices.Sorted(maps.Keys(r.each(s))); len(keys) > 0 {
				key = keys[0]
				values = r.ValuesOn(s, key)
			}
		}
		for _, v := range append(values, r.get(s, key)) {
			if cmd, err := r.Set(s, key, v); err == nil {
				out[reflect.TypeOf(cmd)] = true
			}
		}
	}
	return out
})

func Name(key string) string {
	r, ok := Find(key)
	if !ok {
		return key
	}
	switch r.Key {
	case defaultAccountKey:
		return pageAccounts + " › " + newAgentsOf(nil, key)
	case offerKey:
		return pageAccounts + " › " + offerOf(nil, key)
	}
	label := r.Label
	if r.Key == codeHostKindKey && key != r.Key {
		label += ": " + name(r.Key, key)
	}
	if r.Type == Shortcut {
		if info, ok := keymap.Lookup(keymap.Action(name(r.Key, key))); ok {
			label += ": " + info.Label
		}
	}
	if r.Group != "" {
		label = r.Group + " › " + label
	}
	return r.Page + " › " + label
}
