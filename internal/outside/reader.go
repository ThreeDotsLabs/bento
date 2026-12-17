package outside

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"io"
	"io/fs"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
)

type Source interface {
	Agent() core.AgentKind
	Folder() string
	ReadAll() Read
	ReadChanged(paths []string) Read
	Save() error
}

type Read struct {
	Answers    []core.CountOutsideTokens
	Missing    bool
	Unreadable bool
	Trouble    string
	SaveErr    error
}

const SaveEvery = 5 * time.Minute

const QuietAfter = 24 * time.Hour

const headLen = 64

func StateFileName(agent core.AgentKind) string {
	return "outside-read-" + AgentOf(agent).Name() + ".json"
}

type readerState struct {
	Since   time.Time            `json:"since"`
	Quiet   time.Time            `json:"quiet,omitzero"`
	Files   map[string]*place    `json:"files,omitempty"`
	Counted map[string]time.Time `json:"counted,omitempty"`
}

type place struct {
	At     int64     `json:"at"`
	Head   uint64    `json:"head,omitempty"`
	Model  string    `json:"model,omitempty"`
	Primed bool      `json:"primed,omitempty"`
	Grew   time.Time `json:"grew"`
}

type answer struct {
	id      string
	session string
	model   string
	tokens  core.Tokens
	at      time.Time
}

type format interface {
	belongs(rel string) bool
	skips(rel string) bool
	session(rel string) string
	line(b []byte, p *place) (answer, bool)
	primes() bool
}

type Reader struct {
	Now func() time.Time

	agent  core.AgentKind
	folder string
	path   string
	fsys   files.FS
	passed PassedOn
	format format

	mu       sync.Mutex
	loaded   bool
	st       readerState
	dirty    bool
	savedAt  time.Time
	troubles map[string]string
}

var _ Source = (*Reader)(nil)

func NewClaudeReader(fsys files.FS, folder, statePath string, passed PassedOn) *Reader {
	return &Reader{agent: core.AgentClaude, folder: folder, path: statePath, fsys: fsys, passed: passed, format: claudeFormat{}}
}

func NewCodexReader(fsys files.FS, folder, statePath string, passed PassedOn) *Reader {
	return &Reader{agent: core.AgentCodex, folder: folder, path: statePath, fsys: fsys, passed: passed, format: codexFormat{}}
}

func (r *Reader) Agent() core.AgentKind { return r.agent }
func (r *Reader) Folder() string        { return r.folder }

func (r *Reader) ReadAll() Read {
	r.mu.Lock()
	defer r.mu.Unlock()
	first := r.load()
	r.troubles = map[string]string{}
	root, err := r.fsys.EvalSymlinks(r.folder)
	if errors.Is(err, fs.ErrNotExist) {
		return r.firstLookWithout(first, Read{Missing: true})
	}
	if err != nil {
		return r.firstLookWithout(first, Read{Unreadable: true, Trouble: troubleWords(err)})
	}
	found := map[string]fs.FileInfo{}
	err = r.fsys.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		rel := slashed(root, p)
		if err != nil {
			if p == root {
				return err
			}
			r.troubles[rel] = troubleWords(err)
			return nil
		}
		if d.IsDir() {
			if p != root && r.format.skips(rel) {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() || !r.format.belongs(rel) {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		found[rel] = info
		return nil
	})
	if err != nil {
		return r.firstLookWithout(first, Read{Unreadable: true, Trouble: troubleWords(err)})
	}
	var read Read
	if first {
		r.begin()
	} else {
		dir, err := openFenced(r.fsys, root)
		if err != nil {
			return Read{Unreadable: true, Trouble: troubleWords(err)}
		}
		defer dir.Close()
		for _, rel := range sortedKeys(found) {
			r.readFile(dir, rel, found[rel], &read)
		}
		for rel := range r.st.Files {
			if _, ok := found[rel]; !ok {
				delete(r.st.Files, rel)
				r.dirty = true
			}
		}
	}
	r.forget()
	r.finish(&read)
	return read
}

func (r *Reader) firstLookWithout(first bool, read Read) Read {
	if first {
		r.begin()
		read.SaveErr = r.save()
	}
	return read
}

func (r *Reader) begin() {
	now := r.now()
	r.st.Since, r.st.Quiet, r.dirty = now, now, true
}

func (r *Reader) ReadChanged(paths []string) Read {
	r.mu.Lock()
	if !r.loaded || r.st.Since.IsZero() {
		r.mu.Unlock()
		return r.ReadAll()
	}
	defer r.mu.Unlock()
	root, err := r.fsys.EvalSymlinks(r.folder)
	if err != nil {
		missing := errors.Is(err, fs.ErrNotExist)
		return Read{Missing: missing, Unreadable: !missing, Trouble: troubleWordsUnlessMissing(err)}
	}
	dir, err := openFenced(r.fsys, root)
	if err != nil {
		missing := errors.Is(err, fs.ErrNotExist)
		return Read{Missing: missing, Unreadable: !missing, Trouble: troubleWordsUnlessMissing(err)}
	}
	defer dir.Close()
	var read Read
	seen := map[string]bool{}
	for _, p := range paths {
		rel := slashed(root, p)
		if seen[rel] || rel == "" || strings.HasPrefix(rel, "../") || !r.format.belongs(rel) {
			continue
		}
		seen[rel] = true
		info, err := dir.Lstat(filepath.FromSlash(rel))
		if errors.Is(err, fs.ErrNotExist) {
			if _, ok := r.st.Files[rel]; ok {
				delete(r.st.Files, rel)
				r.dirty = true
			}
			delete(r.troubles, rel)
			continue
		}
		if err != nil {
			r.troubles[rel] = troubleWords(err)
			continue
		}
		if !info.Mode().IsRegular() {
			continue
		}
		r.readFile(dir, rel, info, &read)
	}
	r.finish(&read)
	return read
}

func (r *Reader) Save() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.save()
}

func (r *Reader) load() bool {
	if r.loaded {
		return r.st.Since.IsZero()
	}
	r.loaded = true
	r.troubles = map[string]string{}
	r.st = readerState{Files: map[string]*place{}, Counted: map[string]time.Time{}}
	data, err := r.fsys.ReadFile(r.path)
	if err != nil {
		return true
	}
	var st readerState
	if json.Unmarshal(data, &st) != nil || st.Since.IsZero() {
		return true
	}
	if st.Files == nil {
		st.Files = map[string]*place{}
	}
	if st.Counted == nil {
		st.Counted = map[string]time.Time{}
	}
	r.st, r.savedAt = st, r.now()
	return false
}

func openFenced(fsys files.FS, root string) (files.Root, error) {
	r, err := fsys.OpenRoot(root)
	if err != nil {
		return nil, err
	}
	f, err := files.Fence(r)
	if err != nil {
		r.Close()
		return nil, err
	}
	return f, nil
}

func (r *Reader) readFile(dir files.Root, rel string, info fs.FileInfo, read *Read) {
	now := r.now()
	size := info.Size()
	p := r.st.Files[rel]
	if p == nil {
		if info.ModTime().Before(r.st.Quiet) || info.ModTime().Before(now.Add(-KeepIDs)) {
			return
		}
		p = &place{}
		r.st.Files[rel] = p
		r.dirty = true
	}
	if size < p.At {
		*p = place{}
	}
	if size == p.At {
		delete(r.troubles, rel)
		return
	}
	f, err := dir.Open(filepath.FromSlash(rel))
	if err != nil {
		r.troubles[rel] = troubleWords(err)
		return
	}
	defer f.Close()
	delete(r.troubles, rel)
	if p.Head != 0 && headOf(f, size) != p.Head {
		*p = place{}
	}
	if r.format.primes() && !p.Primed && p.At > 0 {
		r.prime(f, p)
	}
	p.Primed = true
	if _, err := f.Seek(p.At, io.SeekStart); err != nil {
		r.troubles[rel] = troubleWords(err)
		return
	}
	br := bufio.NewReaderSize(io.LimitReader(f, size-p.At), 64<<10)
	for {
		line, err := br.ReadSlice('\n')
		if errors.Is(err, bufio.ErrBufferFull) {
			start := append([]byte(nil), line...)
			rest, rerr := br.ReadBytes('\n')
			line, err = append(start, rest...), rerr
		}
		if err != nil {
			break
		}
		p.At += int64(len(line))
		if a, ok := r.format.line(line, p); ok {
			if a.session == "" {
				a.session = r.format.session(rel)
			}
			r.take(a, read)
		}
	}
	if p.Head == 0 && size >= headLen {
		p.Head = headOf(f, size)
	}
	p.Grew = now
	r.dirty = true
}

func (r *Reader) prime(f files.File, p *place) {
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return
	}
	br := bufio.NewReaderSize(io.LimitReader(f, p.At), 64<<10)
	for {
		line, err := br.ReadBytes('\n')
		if err != nil {
			return
		}
		r.format.line(line, p)
	}
}

func (r *Reader) take(a answer, read *Read) {
	if a.id == "" || a.at.IsZero() || a.at.Before(r.st.Since) || a.at.Before(r.now().Add(-KeepIDs)) {
		return
	}
	if _, ok := r.st.Counted[a.id]; ok {
		return
	}
	if r.passed != nil && r.passed.Passed(r.agent, a.id) {
		return
	}
	r.st.Counted[a.id] = a.at
	read.Answers = append(read.Answers, core.CountOutsideTokens{
		AccountID: core.TerminalAccountID(r.agent), Agent: r.agent, Session: a.session, Model: a.model, Tokens: a.tokens, At: a.at,
	})
}

func (r *Reader) forget() {
	now := r.now()
	if quiet := now.Add(-QuietAfter); len(r.troubles) == 0 && quiet.After(r.st.Quiet) {
		r.st.Quiet = quiet
	}
	kept := now.Add(-KeepIDs)
	if r.st.Quiet.After(kept) {
		kept = r.st.Quiet
	}
	for rel, p := range r.st.Files {
		if p.Grew.Before(kept) {
			delete(r.st.Files, rel)
			r.dirty = true
		}
	}
	oldest := now.Add(-KeepIDs)
	for id, at := range r.st.Counted {
		if at.Before(oldest) {
			delete(r.st.Counted, id)
			r.dirty = true
		}
	}
}

func (r *Reader) finish(read *Read) {
	if len(r.troubles) > 0 {
		rels := sortedKeys(r.troubles)
		read.Trouble = rels[0] + ": " + r.troubles[rels[0]]
		if len(rels) > 1 {
			read.Trouble = fmt.Sprintf("%s, and %d more files", read.Trouble, len(rels)-1)
		}
	}
	if r.dirty && (len(read.Answers) > 0 || r.now().Sub(r.savedAt) >= SaveEvery) {
		r.forget()
		read.SaveErr = r.save()
	}
}

func (r *Reader) save() error {
	if !r.dirty {
		return nil
	}
	data, err := json.Marshal(r.st)
	if err != nil {
		return fmt.Errorf("outside reader %s: %w", r.path, err)
	}
	if err := writeAtomic(r.fsys, r.path, data); err != nil {
		return fmt.Errorf("outside reader %s: %w", r.path, err)
	}
	r.dirty, r.savedAt = false, r.now()
	return nil
}

func headOf(f files.File, size int64) uint64 {
	if size < headLen {
		return 0
	}
	buf := make([]byte, headLen)
	if _, err := f.ReadAt(buf, 0); err != nil {
		return 0
	}
	h := fnv.New64a()
	h.Write(buf)
	return h.Sum64()
}

func (r *Reader) now() time.Time {
	if r.Now != nil {
		return r.Now()
	}
	return time.Now()
}

func slashed(root, p string) string {
	rel, err := filepath.Rel(root, p)
	if err != nil || rel == "." {
		return ""
	}
	return filepath.ToSlash(rel)
}

func troubleWords(err error) string {
	switch {
	case errors.Is(err, fs.ErrPermission):
		return "bento isn't allowed to read it"
	case errors.Is(err, fs.ErrNotExist):
		return "it isn't there"
	}
	var pe *fs.PathError
	if errors.As(err, &pe) {
		return pe.Err.Error()
	}
	return err.Error()
}

func troubleWordsUnlessMissing(err error) string {
	if errors.Is(err, fs.ErrNotExist) {
		return ""
	}
	return troubleWords(err)
}

func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
