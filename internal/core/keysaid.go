package core

const (
	KeyNewTab         = "tab.new"
	KeyNewWorktree    = "worktree.new"
	KeyCloseTab       = "tab.close"
	KeyTerminalWindow = "tw.terminalWindow"
	KeyTerminalPaste  = "term.paste"
	KeyRollback       = "commit.rollback"
)

var keysWritten = map[string]string{
	KeyNewTab:         "⌘T",
	KeyNewWorktree:    "⌘N",
	KeyCloseTab:       "⌘W",
	KeyTerminalWindow: "⌘7",
	KeyTerminalPaste:  "⌘V",
	KeyRollback:       "⌥⌘Z",
}

func KeysWritten() map[string]string {
	out := make(map[string]string, len(keysWritten))
	for a, k := range keysWritten {
		out[a] = k
	}
	return out
}

var keyPrinter func(preset string, overrides map[string]string, action string) string

func PrintKeysWith(print func(preset string, overrides map[string]string, action string) string) {
	keyPrinter = print
}

func (s *State) KeyOf(action string) string {
	if keyPrinter != nil {
		if k := keyPrinter(s.Settings.KeymapPreset, s.Settings.Keybindings, action); k != "" {
			return k
		}
	}
	return keysWritten[action]
}

var returnNamer func() string

func NameReturnWith(name func() string) { returnNamer = name }

func ReturnKey() string {
	if returnNamer != nil {
		return returnNamer()
	}
	return "Return"
}

func (s *State) KeyBound(action string) (key string, ok bool) {
	if chord, set := s.Settings.Keybindings[action]; set && chord == "" {
		return "", false
	}
	key = s.KeyOf(action)
	return key, key != ""
}

func KeyByDefault(action string) string {
	if keyPrinter != nil {
		if k := keyPrinter("", nil, action); k != "" {
			return k
		}
	}
	return keysWritten[action]
}
