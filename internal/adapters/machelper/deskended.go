package machelper

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

const endedName = "ended-from-mark.json"

func keepEndedFromMark(dir string, ended []string) {
	if len(ended) == 0 {
		return
	}
	b, err := json.Marshal(ended)
	if err != nil {
		return
	}
	_ = os.WriteFile(filepath.Join(dir, endedName), b, 0o600)
}

func takeEndedFromMark(dir string) []string {
	p := filepath.Join(dir, endedName)
	b, err := os.ReadFile(p)
	if err != nil {
		return nil
	}
	_ = os.Remove(p)
	var ended []string
	if json.Unmarshal(b, &ended) != nil {
		return nil
	}
	return ended
}

func stateFolderWords(dir string) string {
	state := filepath.Dir(dir)
	home, err := os.UserHomeDir()
	if err != nil {
		return state
	}
	if state == filepath.Join(home, ".config", "bento") {
		return ""
	}
	if rest, ok := strings.CutPrefix(state, home+string(filepath.Separator)); ok {
		return "~/" + rest
	}
	return state
}
