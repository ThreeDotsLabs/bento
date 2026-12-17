package mcp

import (
	"bytes"
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"unicode/utf8"
)

func RepoPlugins(files []File, user []byte) (off []string, unread bool) {
	mine := map[string]bool{}
	for name, on := range enabledPlugins(user) {
		mine[name] = on
	}
	seen := map[string]bool{}
	for _, f := range files {
		if f.Unread {
			return nil, true
		}
		b := bytes.TrimPrefix(f.Data, []byte("\xef\xbb\xbf"))
		if !utf8.Valid(b) || loneSurrogate(b) {
			return nil, true
		}
		var top map[string]json.RawMessage
		if err := json.Unmarshal(b, &top); err != nil {
			if strings.Contains(err.Error(), "exceeded max depth") {
				return nil, true
			}
			continue
		}
		for name, on := range enabledPlugins(b) {
			if on && !mine[name] {
				seen[name] = true
			}
		}
	}
	return slices.Sorted(maps.Keys(seen)), false
}

func enabledPlugins(b []byte) map[string]bool {
	var top map[string]json.RawMessage
	if json.Unmarshal(bytes.TrimPrefix(b, []byte("\xef\xbb\xbf")), &top) != nil {
		return nil
	}
	ms, ok := members(top["enabledPlugins"])
	if !ok {
		return nil
	}
	out := map[string]bool{}
	for _, m := range ms {
		out[m.name] = strings.TrimSpace(string(m.value)) != "false"
	}
	return out
}
