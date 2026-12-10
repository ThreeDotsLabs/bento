package settingsback

import (
	"crypto/sha256"
	"encoding/hex"
	"path/filepath"
	"sync"
	"time"
)

type Seen struct {
	mu    sync.Mutex
	files map[string]*Record
}

type Record struct {
	Values Values               `json:"values"`
	At     map[string]time.Time `json:"at"`
	Since  time.Time            `json:"since"`
	Mtime  time.Time            `json:"mtime"`
	Noted  time.Time            `json:"noted"`
}

func (r Record) Of(key string) time.Time {
	if v, ok := r.At[key]; ok {
		return v
	}
	return r.Since
}

func (s *Seen) Restore(file string, r Record) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.files == nil {
		s.files = map[string]*Record{}
	}
	if _, ok := s.files[file]; ok {
		return
	}
	if r.At == nil {
		r.At = map[string]time.Time{}
	}
	s.files[file] = &r
}

func (s *Seen) Note(file string, v Values, mtime, now time.Time) (changed bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.files == nil {
		s.files = map[string]*Record{}
	}
	f, ok := s.files[file]
	if !ok {
		s.files[file] = &Record{Values: v, At: map[string]time.Time{}, Since: mtime, Mtime: mtime, Noted: now}
		return true
	}
	at := now
	if mtime.After(f.Mtime) {
		at = clamp(mtime, f.Noted, now)
	}
	for k := range union(f.Values, v) {
		if !sameIn(f.Values, v, k) {
			f.At[k] = at
			changed = true
		}
	}
	f.Values, f.Mtime, f.Noted = v, mtime, now
	return changed
}

func (s *Seen) Wrote(file string, v Values, mtime time.Time, keys map[string]time.Time, now time.Time) {
	_ = s.Note(file, v, mtime, now)
	s.mu.Lock()
	defer s.mu.Unlock()
	f := s.files[file]
	for k, t := range keys {
		f.At[k] = t
	}
}

func (s *Seen) At(file, key string) time.Time {
	r, _ := s.Record(file)
	return r.Of(key)
}

func (s *Seen) Record(file string) (Record, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	f, ok := s.files[file]
	if !ok {
		return Record{}, false
	}
	r := *f
	r.At = make(map[string]time.Time, len(f.At))
	for k, v := range f.At {
		r.At[k] = v
	}
	return r, true
}

func (s *Seen) Mtime(file string) (time.Time, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	f, ok := s.files[file]
	if !ok {
		return time.Time{}, false
	}
	return f.Mtime, true
}

func clamp(t, lo, hi time.Time) time.Time {
	if t.Before(lo) {
		return lo
	}
	if t.After(hi) {
		return hi
	}
	return t
}

func union(a, b Values) map[string]bool {
	out := map[string]bool{}
	for k := range a {
		out[k] = true
	}
	for k := range b {
		out[k] = true
	}
	return out
}

func sameIn(a, b Values, k string) bool {
	x, xok := a[k]
	y, yok := b[k]
	return same(x, xok, y, yok)
}

func RecordFile(dir, real string) string {
	sum := sha256.Sum256([]byte(real))
	return filepath.Join(dir, "seen-"+hex.EncodeToString(sum[:12])+".json")
}
