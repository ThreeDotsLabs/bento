package app

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"path/filepath"
	"slices"
	"sync"

	"github.com/ThreeDotsLabs/bento/internal/files"
)

func recordKey(fsys files.FS, path string) []byte {
	if b, err := fsys.ReadFile(path); err == nil && len(b) >= 32 {
		return b
	}
	key := make([]byte, 32)
	_, _ = rand.Read(key)
	if err := keepRecordKey(fsys, path, key); err != nil {
		log.Printf("bento's record key: %v: this run's records won't be read after it", err)
		return key
	}
	if b, err := fsys.ReadFile(path); err == nil && len(b) >= 32 {
		return b
	}
	return key
}

func keepRecordKey(fsys files.FS, path string, key []byte) error {
	if err := fsys.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	r, err := files.OpenFenced(fsys, filepath.Dir(path))
	if err != nil {
		return err
	}
	defer r.Close()
	return files.Replace(r, filepath.Base(path), key, 0o600)
}

const maxLiveRecords = 256

type recordLedger struct {
	fsys files.FS
	path string
	mu   sync.Mutex
}

func (l *recordLedger) read() []string {
	b, err := l.fsys.ReadFile(l.path)
	if err != nil {
		return nil
	}
	var live []string
	_ = json.Unmarshal(b, &live)
	return live
}

func (l *recordLedger) write(live []string) error {
	b, err := json.Marshal(live)
	if err != nil {
		return err
	}
	return keepRecordKey(l.fsys, l.path, b)
}

func (l *recordLedger) Keep(nonce string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	live := append(l.read(), nonce)
	if len(live) > maxLiveRecords {
		live = live[len(live)-maxLiveRecords:]
	}
	return l.write(live)
}

func (l *recordLedger) Live(nonce string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return nonce != "" && slices.Contains(l.read(), nonce)
}

func (l *recordLedger) Drop(nonce string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	live := l.read()
	if i := slices.Index(live, nonce); i >= 0 {
		if err := l.write(slices.Delete(live, i, i+1)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			log.Printf("bento's live records: %v", err)
		}
	}
}
