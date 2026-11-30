package outside

import (
	"bytes"
	"encoding/json"
	"fmt"
	"path/filepath"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
)

const KeepIDs = 8 * 24 * time.Hour

type PassedOn interface {
	Pass(agent core.AgentKind, id string, at time.Time) error
	Passed(agent core.AgentKind, id string) bool
}

const IDsFileName = "answer-ids.jsonl"

type passedID struct {
	agent core.AgentKind
	id    string
}

type idLine struct {
	Agent core.AgentKind `json:"agent"`
	ID    string         `json:"id"`
	At    time.Time      `json:"at"`
}

type IDLog struct {
	Now func() time.Time

	fsys files.FS
	path string

	mu       sync.Mutex
	loaded   bool
	ids      map[passedID]time.Time
	lines    int
	prunedAt time.Time
}

var _ PassedOn = (*IDLog)(nil)

func NewIDLog(fsys files.FS, path string) *IDLog {
	return &IDLog{fsys: fsys, path: path}
}

func (l *IDLog) Path() string { return l.path }

func (l *IDLog) Pass(agent core.AgentKind, id string, at time.Time) error {
	if id == "" {
		return nil
	}
	key := passedID{agent: AgentOf(agent), id: id}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.load()
	if _, ok := l.ids[key]; ok {
		return nil
	}
	l.ids[key] = at
	line, err := json.Marshal(idLine{Agent: key.agent, ID: id, At: at})
	if err != nil {
		return fmt.Errorf("answer ids %s: %w", l.path, err)
	}
	if err := l.append(append(line, '\n')); err != nil {
		return err
	}
	l.lines++
	if l.now().Sub(l.prunedAt) >= 24*time.Hour {
		l.prune()
	}
	return nil
}

func (l *IDLog) Passed(agent core.AgentKind, id string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.load()
	_, ok := l.ids[passedID{agent: AgentOf(agent), id: id}]
	return ok
}

func (l *IDLog) load() {
	if l.loaded {
		return
	}
	l.loaded, l.ids, l.prunedAt = true, map[passedID]time.Time{}, l.now()
	data, err := l.fsys.ReadFile(l.path)
	if err != nil {
		return
	}
	oldest := l.now().Add(-KeepIDs)
	dropped := 0
	for line := range bytes.SplitSeq(data, []byte("\n")) {
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		l.lines++
		var e idLine
		if json.Unmarshal(line, &e) != nil || e.ID == "" || e.At.Before(oldest) {
			dropped++
			continue
		}
		l.ids[passedID{agent: AgentOf(e.Agent), id: e.ID}] = e.At
	}
	if dropped*10 > l.lines {
		l.rewrite()
	}
}

func (l *IDLog) prune() {
	l.prunedAt = l.now()
	oldest := l.now().Add(-KeepIDs)
	for k, at := range l.ids {
		if at.Before(oldest) {
			delete(l.ids, k)
		}
	}
	if (l.lines-len(l.ids))*10 > l.lines {
		l.rewrite()
	}
}

func (l *IDLog) append(line []byte) error {
	if err := l.fsys.MkdirAll(filepath.Dir(l.path), 0o755); err != nil {
		return fmt.Errorf("answer ids %s: making its folder: %w", l.path, err)
	}
	f, err := l.fsys.OpenFile(l.path, files.O_APPEND|files.O_CREATE|files.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("answer ids %s: %w", l.path, err)
	}
	if _, err := f.Write(line); err != nil {
		f.Close()
		return fmt.Errorf("answer ids %s: %w", l.path, err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("answer ids %s: %w", l.path, err)
	}
	return nil
}

func (l *IDLog) rewrite() {
	var out bytes.Buffer
	for k, at := range l.ids {
		line, err := json.Marshal(idLine{Agent: k.agent, ID: k.id, At: at})
		if err != nil {
			return
		}
		out.Write(line)
		out.WriteByte('\n')
	}
	if err := writeAtomic(l.fsys, l.path, out.Bytes()); err == nil {
		l.lines = len(l.ids)
	}
}

func (l *IDLog) now() time.Time {
	if l.Now != nil {
		return l.Now()
	}
	return time.Now()
}

func writeAtomic(fsys files.FS, path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := fsys.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := fsys.CreateTemp(dir, "."+filepath.Base(path)+"-*")
	if err != nil {
		return err
	}
	defer fsys.Remove(tmp.Name())
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return fsys.Rename(tmp.Name(), path)
}

type IDMemory struct {
	Err error

	mu  sync.Mutex
	ids map[passedID]time.Time
}

var _ PassedOn = (*IDMemory)(nil)

func (m *IDMemory) Pass(agent core.AgentKind, id string, at time.Time) error {
	if id == "" {
		return nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.ids == nil {
		m.ids = map[passedID]time.Time{}
	}
	m.ids[passedID{agent: AgentOf(agent), id: id}] = at
	return m.Err
}

func (m *IDMemory) Passed(agent core.AgentKind, id string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	_, ok := m.ids[passedID{agent: AgentOf(agent), id: id}]
	return ok
}

func AgentOf(kind core.AgentKind) core.AgentKind { return core.AgentKind(kind.Name()) }
