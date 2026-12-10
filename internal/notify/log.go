package notify

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/osdirs"
)

type Entry struct {
	At           time.Time `json:"at"`
	Event        string    `json:"event"`
	Key          string    `json:"key,omitempty"`
	Kind         string    `json:"kind,omitempty"`
	Hook         string    `json:"hook,omitempty"`
	Notification string    `json:"notification,omitempty"`
	Tool         string    `json:"tool,omitempty"`
	Session      string    `json:"session,omitempty"`
	Subagent     string    `json:"subagent,omitempty"`
	From         string    `json:"from,omitempty"`
	Status       string    `json:"status,omitempty"`
	Waiting      string    `json:"waiting,omitempty"`
	Visible      bool      `json:"visible,omitempty"`
	Focused      bool      `json:"focused,omitempty"`
	Tab          string    `json:"tab,omitempty"`
	Active       string    `json:"active,omitempty"`
	Result       string    `json:"result,omitempty"`
	Title        string    `json:"title,omitempty"`
	Where        string    `json:"where,omitempty"`
	Sound        string    `json:"sound,omitempty"`
	Toast        string    `json:"toast,omitempty"`
	Notice       string    `json:"notice,omitempty"`
	Pulse        string    `json:"pulse,omitempty"`
	Test         bool      `json:"test,omitempty"`
	Error        string    `json:"error,omitempty"`
}

type Detail struct {
	Title, Where, Waiting, Tab, Active string
}

type Log struct {
	fsys  files.FS
	mu    sync.Mutex
	path  string
	err   error
	queue []byte
	idle  chan struct{}
}

const MaxLogBytes = 4 << 20

func NewLog(fsys files.FS, path string) *Log {
	if path == "" {
		return nil
	}
	return &Log{fsys: fsys, path: path}
}

func DefaultLogPath(fsys files.FS) string {
	home, err := fsys.UserHomeDir()
	if err != nil {
		return ""
	}
	return osdirs.Log(home, "notifications.jsonl")
}

func (l *Log) Path() string {
	if l == nil {
		return ""
	}
	return l.path
}

func (l *Log) Record(e Entry) {
	if l == nil {
		return
	}
	b, err := json.Marshal(e)
	if err != nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.queue = append(append(l.queue, b...), '\n')
	if l.idle == nil {
		l.idle = make(chan struct{})
		crash.Go("writing the notifications log", l.write)
	}
}

func (l *Log) write() {
	for {
		l.mu.Lock()
		lines := l.queue
		l.queue = nil
		if len(lines) == 0 {
			close(l.idle)
			l.idle = nil
			l.mu.Unlock()
			return
		}
		l.mu.Unlock()
		err := l.append(lines)
		l.mu.Lock()
		l.err = err
		l.mu.Unlock()
	}
}

func (l *Log) Err() error {
	if l == nil {
		return nil
	}
	l.mu.Lock()
	idle := l.idle
	l.mu.Unlock()
	if idle != nil {
		<-idle
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.err
}

func (l *Log) append(line []byte) error {
	if err := l.fsys.MkdirAll(filepath.Dir(l.path), 0o755); err != nil {
		return err
	}
	f, err := l.fsys.OpenFile(l.path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	if _, err := f.Write(line); err != nil {
		f.Close()
		return err
	}
	info, err := f.Stat()
	f.Close()
	if err != nil || info.Size() <= MaxLogBytes {
		return err
	}
	return l.trim()
}

func (l *Log) trim() error {
	b, err := l.fsys.ReadFile(l.path)
	if err != nil {
		return err
	}
	keep := b[len(b)/2:]
	if i := bytes.IndexByte(keep, '\n'); i >= 0 {
		keep = keep[i+1:]
	}
	return l.fsys.WriteFile(l.path, keep, 0o644)
}

func ReadLog(fsys files.FS, path string) ([]Entry, error) {
	b, err := fsys.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var out []Entry
	for line := range bytes.SplitSeq(bytes.TrimSpace(b), []byte("\n")) {
		if len(line) == 0 {
			continue
		}
		var e Entry
		if json.Unmarshal(line, &e) == nil {
			out = append(out, e)
		}
	}
	return out, nil
}
