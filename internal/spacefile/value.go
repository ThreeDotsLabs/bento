package spacefile

import (
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

func ValueOf(text string) (v any, ok bool) {
	if strings.TrimSpace(text) == "" {
		return nil, true
	}
	var doc yaml.Node
	if yaml.Unmarshal([]byte(text), &doc) != nil {
		return nil, false
	}
	if len(doc.Content) == 0 {
		return nil, true
	}
	return nodeValue(doc.Content[0])
}

func NetworkOf(text string) (core.NetworkMode, bool) {
	if strings.TrimSpace(text) == "" {
		return core.NetUnset, false
	}
	var doc yaml.Node
	if yaml.Unmarshal([]byte(text), &doc) != nil || len(doc.Content) == 0 {
		return core.NetUnset, false
	}
	m, err := decoder{}.network(doc.Content[0])
	return m, err == nil
}

func NetworkWord(m core.NetworkMode) string {
	if m == core.NetUnset {
		return ""
	}
	return NetworkText(m)
}

func NetworkText(m core.NetworkMode) string {
	out, err := yaml.Marshal(networkNode(m))
	if err != nil {
		return string(m)
	}
	return strings.TrimSpace(string(out))
}

func nodeValue(n *yaml.Node) (any, bool) {
	switch n.Kind {
	case yaml.ScalarNode:
		if n.Tag == "!!null" {
			return nil, true
		}
		return n.Value, true
	case yaml.SequenceNode:
		out := make([]any, 0, len(n.Content))
		for _, c := range n.Content {
			v, ok := nodeValue(c)
			if !ok {
				return nil, false
			}
			out = append(out, v)
		}
		return out, true
	case yaml.MappingNode:
		out := make(map[string]any, len(n.Content)/2)
		for i := 0; i+1 < len(n.Content); i += 2 {
			k := n.Content[i]
			if k.Kind != yaml.ScalarNode {
				return nil, false
			}
			if _, twice := out[k.Value]; twice {
				return nil, false
			}
			v, ok := nodeValue(n.Content[i+1])
			if !ok {
				return nil, false
			}
			out[k.Value] = v
		}
		return out, true
	}
	return nil, false
}

func BoolWord(s string) (on, ok bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "true", "yes", "on":
		return true, true
	case "false", "no", "off", "":
		return false, true
	}
	return false, false
}

func BoolOf(v any) (on, ok bool) {
	switch v := v.(type) {
	case nil:
		return false, true
	case string:
		return BoolWord(v)
	}
	return false, false
}
