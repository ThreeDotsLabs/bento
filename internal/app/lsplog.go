package app

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/osdirs"
)

const langLogMax = 10_000

const langLogFileMax = 4 << 20

type langEntry struct {
	At    time.Time `json:"at"`
	Kind  string    `json:"kind"`
	Level string    `json:"level,omitempty"`
	Text  string    `json:"text"`
}

type langLog struct {
	mu      sync.Mutex
	entries []langEntry
	fsys    files.FS
	path    string
	file    files.File
	opened  bool
	size    int64
	shown   int64
}

func newLangLog(fsys files.FS, path string) *langLog {
	return &langLog{fsys: fsys, path: path}
}

func (l *langLog) add(e langEntry) {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.entries = append(l.entries, e)
	if over := len(l.entries) - langLogMax; over > 0 {
		l.entries = append(l.entries[:0], l.entries[over:]...)
	}
	if l.path == "" {
		return
	}
	if !l.opened {
		l.opened = true
		l.file = l.openLocked()
	}
	if l.file == nil {
		return
	}
	n, _ := l.file.Write([]byte(langLogLine(e)))
	if l.size += int64(n); l.size > langLogFileMax {
		_ = l.file.Close()
		l.file = l.openLocked()
	}
}

func (l *langLog) openLocked() files.File {
	if l.fsys.MkdirAll(filepath.Dir(l.path), 0o755) != nil {
		return nil
	}
	l.size, l.shown = 0, -1
	if st, err := l.fsys.Stat(l.path); err == nil {
		l.size = st.Size()
		if l.size > langLogFileMax {
			ext := filepath.Ext(l.path)
			_ = l.fsys.Rename(l.path, strings.TrimSuffix(l.path, ext)+".1"+ext)
			l.size = 0
		}
	}
	f, err := l.fsys.OpenFile(l.path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return nil
	}
	return f
}

func (l *langLog) said() []langEntry {
	if l == nil {
		return nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]langEntry(nil), l.entries...)
}

func (l *langLog) grew() bool {
	if l == nil || l.path == "" {
		return false
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.shown == l.size {
		return false
	}
	l.shown = l.size
	return true
}

func langLogLine(e langEntry) string {
	head := e.At.Format("15:04:05.000") + "  " + e.Kind
	if e.Level != "" {
		head += " · " + e.Level
	}
	lines := strings.Split(strings.TrimRight(e.Text, "\n"), "\n")
	var b strings.Builder
	fmt.Fprintf(&b, "%-30s %s\n", head, lines[0])
	for _, l := range lines[1:] {
		b.WriteString(strings.Repeat(" ", 31) + l + "\n")
	}
	return b.String()
}

func DefaultLSPLogDir(fsys files.FS) string {
	home, err := fsys.UserHomeDir()
	if err != nil {
		return ""
	}
	return osdirs.Log(home, "lsp")
}

func langLevel(typ int) string {
	switch typ {
	case 1:
		return "error"
	case 2:
		return "warning"
	case 3:
		return "info"
	}
	return "log"
}

var langLogFileName = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

func langLogPath(dir, space, server, remEnv string) string {
	if dir == "" {
		return ""
	}
	name := space + "-" + server
	if remEnv != "" {
		name += "-" + remEnv
	}
	return filepath.Join(dir, strings.Trim(langLogFileName.ReplaceAllString(name, "-"), "-")+".log")
}

func langSaidText(method string, params json.RawMessage) (kind, text string) {
	switch method {
	case "language/status":
		var p struct{ Type, Message string }
		if json.Unmarshal(params, &p) == nil {
			return "status", p.Type + ": " + p.Message
		}
	case "experimental/serverStatus":
		var p struct {
			Health    string `json:"health"`
			Quiescent bool   `json:"quiescent"`
			Message   string `json:"message"`
		}
		if json.Unmarshal(params, &p) == nil {
			text := "health " + p.Health
			if p.Message != "" {
				text += ": " + p.Message
			}
			return "status", text
		}
	case "intellij/importLog":
		var p struct {
			Message string `json:"message"`
		}
		if json.Unmarshal(params, &p) == nil {
			return "import", p.Message
		}
	}
	return method, string(params)
}
