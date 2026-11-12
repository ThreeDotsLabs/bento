package vim

import (
	"strings"
	"unicode"
)

type Key struct {
	Name  string
	Rune  rune
	Ctrl  bool
	Alt   bool
	Shift bool
}

var nameTokens = map[string]string{
	"Escape":    "<Esc>",
	"Return":    "<CR>",
	"Backspace": "<BS>",
	"Delete":    "<Del>",
	"Tab":       "<Tab>",
	"Up":        "<Up>",
	"Down":      "<Down>",
	"Left":      "<Left>",
	"Right":     "<Right>",
	"Home":      "<Home>",
	"End":       "<End>",
}

func (k Key) token() string {
	r := k.Rune
	if k.Name == "Space" {
		r = ' '
	}
	if r != 0 {
		if k.Ctrl {
			return "<C-" + string(unicode.ToLower(r)) + ">"
		}
		return string(r)
	}
	if t, ok := nameTokens[k.Name]; ok {
		if k.Ctrl {
			return "<C-" + t[1:]
		}
		return t
	}
	return "<" + k.Name + ">"
}

func (k Key) char() rune {
	if k.Ctrl || k.Alt {
		return 0
	}
	switch {
	case k.Rune != 0:
		return k.Rune
	case k.Name == "Space":
		return ' '
	case k.Name == "Tab":
		return '\t'
	}
	return 0
}

func (k Key) isEscape() bool { return k.Name == "Escape" && !k.Alt }

func ParseKeys(s string) []Key {
	var out []Key
	rs := []rune(s)
	for i := 0; i < len(rs); i++ {
		if rs[i] == '<' {
			if j := indexRune(rs[i:], '>'); j > 1 {
				if k, ok := parseNamed(string(rs[i+1 : i+j])); ok {
					out = append(out, k)
					i += j
					continue
				}
			}
		}
		out = append(out, Key{Rune: rs[i]})
	}
	return out
}

func indexRune(rs []rune, r rune) int {
	for i, c := range rs {
		if c == r {
			return i
		}
	}
	return -1
}

func parseNamed(n string) (Key, bool) {
	low := strings.ToLower(n)
	if strings.HasPrefix(low, "c-") && len([]rune(n)) >= 3 {
		rest := string([]rune(n)[2:])
		if len([]rune(rest)) == 1 {
			return Key{Rune: unicode.ToLower([]rune(rest)[0]), Ctrl: true}, true
		}
		k, ok := parseNamed(rest)
		k.Ctrl = true
		return k, ok
	}
	switch low {
	case "esc":
		return Key{Name: "Escape"}, true
	case "cr", "enter", "return":
		return Key{Name: "Return"}, true
	case "bs":
		return Key{Name: "Backspace"}, true
	case "del":
		return Key{Name: "Delete"}, true
	case "tab":
		return Key{Name: "Tab"}, true
	case "space":
		return Key{Name: "Space"}, true
	case "lt":
		return Key{Rune: '<'}, true
	case "up", "down", "left", "right", "home", "end":
		return Key{Name: strings.ToUpper(low[:1]) + low[1:]}, true
	}
	return Key{}, false
}

func splitTokens(s string) []string {
	var out []string
	rs := []rune(s)
	for i := 0; i < len(rs); i++ {
		if rs[i] == '<' && len(rs) > i+1 {
			if j := indexRune(rs[i:], '>'); j > 2 {
				out = append(out, string(rs[i:i+j+1]))
				i += j
				continue
			}
		}
		out = append(out, string(rs[i]))
	}
	return out
}

func displayToken(t string) string {
	switch t {
	case "<Esc>":
		return "Esc"
	case "<CR>":
		return "⏎"
	case "<BS>":
		return "⌫"
	case "<Del>":
		return "⌦"
	case "<Tab>":
		return "Tab"
	case "<Up>":
		return "↑"
	case "<Down>":
		return "↓"
	case "<Left>":
		return "←"
	case "<Right>":
		return "→"
	case "<Home>":
		return "Home"
	case "<End>":
		return "End"
	case " ":
		return "Space"
	}
	if strings.HasPrefix(t, "<C-") && strings.HasSuffix(t, ">") {
		return "⌃" + t[3:len(t)-1]
	}
	return t
}

func displayTokens(ts []string) string {
	var b strings.Builder
	for _, t := range ts {
		b.WriteString(displayToken(t))
	}
	return b.String()
}
