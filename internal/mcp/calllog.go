package mcp

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/files"
)

const Keep = 500

const (
	ViaProxy = "proxy"
	ViaAsk   = "ask"
)

type Entry struct {
	At       time.Time `json:"at"`
	Agent    string    `json:"agent"`
	Server   string    `json:"server"`
	Tool     string    `json:"tool"`
	Args     string    `json:"args,omitempty"`
	OK       bool      `json:"ok"`
	Error    string    `json:"error,omitempty"`
	Write    bool      `json:"write,omitempty"`
	Decision string    `json:"decision,omitempty"`
	Card     string    `json:"card,omitempty"`
	Via      string    `json:"via"`
}

const (
	DecisionApproved      = "approved"
	DecisionEdited        = "approved with your edits"
	DecisionSentBack      = "sent back"
	DecisionRejected      = "rejected"
	DecisionWithdrawn     = "withdrawn"
	DecisionNoHold        = "went through: hold-writes is off"
	DecisionThroughTab    = "went through: allowed in this tab"
	DecisionThroughAlways = "went through: allowed always"
	DecisionOff           = "refused: turned off"
	DecisionCallEnded     = "its call ended first: the answer goes as a message"
	DecisionAllowed       = "allowed"
	DecisionDenied        = "denied"
	DecisionInTerminal    = "answered in the terminal"
)

func WentThrough(why string) string {
	if why == "" {
		return "went through"
	}
	return "went through: " + why
}

type Log struct {
	Files  files.FS
	Dir    string
	mu     sync.Mutex
	counts map[string]map[string]int
}

func (l *Log) path(worktree string) string {
	return filepath.Join(l.Dir, safeName(worktree)+".jsonl")
}

const slack = Keep / 10

func (l *Log) Append(worktree string, e Entry) error {
	if l == nil || l.Dir == "" {
		return nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if err := l.Files.MkdirAll(l.Dir, 0o700); err != nil {
		return err
	}
	counts, err := l.countsOf(worktree)
	if err != nil {
		return err
	}
	if counts[e.Agent] < Keep+slack {
		b, err := json.Marshal(e)
		if err != nil {
			return err
		}
		f, err := l.Files.OpenFile(l.path(worktree), os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600)
		if err != nil {
			return err
		}
		_, err = f.Write(append(b, '\n'))
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		if err == nil {
			counts[e.Agent]++
		}
		return err
	}
	all, err := l.read(worktree)
	if err != nil {
		return err
	}
	kept := lastOfEach(append(all, e))
	var buf bytes.Buffer
	for k := range counts {
		delete(counts, k)
	}
	for _, x := range kept {
		b, _ := json.Marshal(x)
		buf.Write(append(b, '\n'))
		counts[x.Agent]++
	}
	tmp := l.path(worktree) + ".tmp"
	if err := l.Files.WriteFile(tmp, buf.Bytes(), 0o600); err != nil {
		return err
	}
	return l.Files.Rename(tmp, l.path(worktree))
}

func (l *Log) countsOf(worktree string) (map[string]int, error) {
	if c, ok := l.counts[worktree]; ok {
		return c, nil
	}
	all, err := l.read(worktree)
	if err != nil {
		return nil, err
	}
	c := map[string]int{}
	for _, x := range all {
		c[x.Agent]++
	}
	if l.counts == nil {
		l.counts = map[string]map[string]int{}
	}
	l.counts[worktree] = c
	return c, nil
}

func lastOfEach(all []Entry) []Entry {
	n := map[string]int{}
	for _, x := range all {
		n[x.Agent]++
	}
	var out []Entry
	for _, x := range all {
		if n[x.Agent] > Keep {
			n[x.Agent]--
			continue
		}
		out = append(out, x)
	}
	return out
}

func (l *Log) Read(worktree string) ([]Entry, error) {
	if l == nil || l.Dir == "" {
		return nil, nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	all, err := l.read(worktree)
	return lastOfEach(all), err
}

func (l *Log) read(worktree string) ([]Entry, error) {
	f, err := l.Files.Open(l.path(worktree))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var out []Entry
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64<<10), 1<<20)
	for sc.Scan() {
		var e Entry
		if json.Unmarshal(sc.Bytes(), &e) == nil {
			out = append(out, e)
		}
	}
	return out, sc.Err()
}

func (l *Log) Remove(worktree string) error {
	if l == nil || l.Dir == "" {
		return nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.counts, worktree)
	err := l.Files.Remove(l.path(worktree))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

func safeName(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_' {
			return r
		}
		return '_'
	}, s)
}
